// asked_test.go: tests of asked.go
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package fonts

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestAskedIn(t *testing.T) {
	for address, want := range map[string][]Asked{
		"https://fonts.googleapis.com/css2?family=Lora:ital,wght@0,400;1,700&family=Inter&display=swap":  {{Family: "Lora", Styles: "ital,wght@0,400;1,700"}, {Family: "Inter", Styles: ""}},
		"//fonts.googleapis.com/css2?family=Playfair+Display:wght@700":                                   {{Family: "Playfair Display", Styles: "wght@700"}},
		"https://fonts.googleapis.com/css?family=Lora:700,400italic,bold,950,regular|Inter&subset=latin": {{Family: "Lora", Styles: "ital,wght@0,400;0,700;1,400"}, {Family: "Inter", Styles: ""}},
		"https://fonts.googleapis.com/css2?family=Source+Sans+Pro:wght@300":                              {{Family: "Source Sans Pro", Styles: "wght@300"}},
		"https://fonts.googleapis.com/css2?family=Lora:wght@400%26text=x":                                {{Family: "Lora", Styles: ""}},
		"https://fonts.googleapis.com/css2?family=Nessuno+Mai&family=Lora":                               {{Family: "Lora", Styles: ""}},
		"https://fonts.googleapis.com/icon?family=Material+Icons":                                        {{Family: "Material Icons"}},
		"https://fonts.googleapis.com.evil.example/css2?family=Lora":                                     nil,
		"https://fonts.googleapis.com":                                                                   nil,
		"https://fonts.googleapis.com/css2?family=Lora&\n\tfamily=Inter":                                 {{Family: "Lora"}, {Family: "Inter"}},
		"style.css":                             nil,
		"https://evil.example/css2?family=Lora": nil,
		"https://fonts.googleapis.com/css2?" + strings.Repeat("family=Lora&", 70): slices.Repeat([]Asked{{Family: "Lora", Styles: ""}}, maxAsked),
	} {
		if got := AskedIn(address); !slices.Equal(got, want) {
			t.Errorf("%s: %v, not %v", address, got, want)
		}
	}
}

// styledGoogle answers as Google does: a variable file for each weight
// asked, a file for each alphabet; refuses the weight 950.
type styledGoogle struct {
	*httptest.Server
	mu    sync.Mutex
	asked []string
	slow  chan struct{}
	down  bool
}

func newStyledGoogle(t *testing.T) (*styledGoogle, *Cache) {
	g := &styledGoogle{}
	g.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		g.asked = append(g.asked, r.URL.Path+" "+r.URL.Query().Get("family"))
		slow, down := g.slow, g.down
		g.mu.Unlock()
		if slow != nil {
			<-slow
		}
		if down {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		if strings.Contains(r.URL.RawQuery, "950") {
			http.Error(w, "no", http.StatusBadRequest)
			return
		}
		if r.URL.Path != "/css2" {
			_, _ = w.Write([]byte("wOF2" + r.URL.Path))
			return
		}
		for _, weight := range []string{"400", "700"} {
			for alphabet, letters := range map[string]string{"latin": "U+0000-00FF, U+0131", "greek": "U+03??", "cyrillic": "U+0400-045F"} {
				_, _ = fmt.Fprintf(w, "@font-face {\n  font-family: 'Lora';\n  font-style: normal;\n  font-weight: %s;\n  src: url(%s/s/%s.woff2) format('woff2');\n  unicode-range: %s;\n}\n", weight, g.URL, alphabet, letters)
			}
		}
	}))
	t.Cleanup(g.Close)
	return g, &Cache{Dir: t.TempDir(), API: g.URL + "/css2", Files: g.URL + "/s/", Route: "/v1/fonts/file"}
}

func (g *styledGoogle) times(part string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	n := 0
	for _, a := range g.asked {
		if strings.Contains(a, part) {
			n++
		}
	}
	return n
}

func (g *styledGoogle) set(slow chan struct{}, down bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.slow, g.down = slow, down
}

// A page's families in the styles asked, their files given here, are read
// from the computer the next time.
func TestSheet(t *testing.T) {
	g, c := newStyledGoogle(t)
	asked := []Asked{{Family: "Lora", Styles: "wght@400;700"}}
	css, whole := c.Sheet(t.Context(), asked)
	if !whole || strings.Count(css, "@font-face") != 6 || strings.Count(css, "url(/v1/fonts/file/lora/") != 6 || strings.Contains(css, "http") || g.times("Lora:wght@400;700") != 1 || g.times("/s/") != 0 {
		t.Fatalf("%v %v\n%s", whole, g.asked, css)
	}
	g.set(nil, true)
	if again, whole := c.Sheet(t.Context(), asked); again != css || !whole {
		t.Errorf("not from the computer: %v %s", whole, again)
	}
}

func TestSheetWithoutWhatGoogleRefuses(t *testing.T) {
	g, c := newStyledGoogle(t)
	if css, whole := c.Sheet(t.Context(), []Asked{{Family: "Lora", Styles: "wght@950"}}); !whole || !strings.Contains(css, "'Lora'") {
		t.Errorf("a weight it does not have: %v %s", whole, css)
	}
	g.set(nil, true)
	for range 3 {
		if css, whole := c.Sheet(t.Context(), []Asked{{Family: "Inter", Styles: "wght@400"}, {Family: "Lora", Styles: ""}}); whole || !strings.Contains(css, "'Lora'") {
			t.Errorf("no network: %v %s", whole, css)
		}
	}
	if n := g.times("Inter"); n != 2 {
		t.Errorf("asked %d times with no network, not once for each address", n)
	}
	if css, whole := c.Sheet(t.Context(), []Asked{{Family: "Nessuno", Styles: ""}}); whole || css != "" {
		t.Error("a family that is not Google's")
	}
}

// A slow network: the page is shown without, and has them later.
func TestSheetGoesOnFetching(t *testing.T) {
	g, c := newStyledGoogle(t)
	slow := make(chan struct{})
	g.set(slow, false)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if css, whole := c.Sheet(ctx, []Asked{{Family: "Lora", Styles: ""}}); css != "" || whole {
		t.Fatalf("%v %s", whole, css)
	}
	close(slow)
	if css, whole := c.Sheet(t.Context(), []Asked{{Family: "Lora", Styles: ""}}); css == "" || !whole {
		t.Error("not there after")
	}
	if n := g.times("/css2"); n != 1 {
		t.Errorf("asked %d times", n)
	}
}

// hangsOnce is a network whose first connection says nothing.
type hangsOnce struct{ asked atomic.Int32 }

func (h *hangsOnce) RoundTrip(r *http.Request) (*http.Response, error) {
	if h.asked.Add(1) == 1 {
		return nil, context.DeadlineExceeded
	}
	return http.DefaultTransport.RoundTrip(r)
}

func TestAHungConnectionIsAskedAgain(t *testing.T) {
	_, c := newStyledGoogle(t)
	h := &hangsOnce{}
	c.Client = &http.Client{Transport: h}
	if css, err := c.CSS(t.Context(), "Lora"); err != nil || css == "" || h.asked.Load() != 2 {
		t.Errorf("%d times: %v", h.asked.Load(), err)
	}
}

// An icon family comes with its class, ours: of Google's CSS, the font.
func TestSheetIcons(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/css2" {
			_, _ = fmt.Fprintf(w, "/* fallback */\n@font-face {\n  font-family: 'Material Icons';\n  src: url(%s/s/i.woff2) format('woff2');\n}\n\n.material-icons {\n  color: red;\n}\nbody{display:none}", srv.URL)
			return
		}
		_, _ = w.Write([]byte("wOF2"))
	}))
	defer srv.Close()
	c := &Cache{Dir: t.TempDir(), API: srv.URL + "/css2", Files: srv.URL + "/s/", Route: "/f"}
	css, whole := c.Sheet(t.Context(), []Asked{{Family: "Material Icons"}})
	if !whole || !strings.Contains(css, ".material-icons{font-family:'Material Icons';") || !strings.Contains(css, "url(/f/material-icons/") || strings.Contains(css, "red") || strings.Contains(css, "body") {
		t.Errorf("%v %s", whole, css)
	}
}

// A script that makes up styles does not have Google asked for each.
func TestSheetBoundsWhatIsNew(t *testing.T) {
	g, c := newStyledGoogle(t)
	if _, whole := c.Sheet(t.Context(), []Asked{{Family: "Lora", Styles: "wght@400"}}); !whole {
		t.Fatal("the first is not there")
	}
	for n := range mostNew + 50 {
		c.Sheet(t.Context(), []Asked{{Family: "Lora", Styles: fmt.Sprintf("wght@%d", 401+n)}})
	}
	if n := g.times("/css2"); n > mostNew {
		t.Errorf("asked %d times", n)
	}
	if css, whole := c.Sheet(t.Context(), []Asked{{Family: "Lora", Styles: "wght@400"}}); css == "" || !whole {
		t.Error("one kept is not given")
	}
}
