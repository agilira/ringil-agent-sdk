package fonts

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// google stands for Google Fonts: its css2 API and its files.
type google struct {
	srv        *httptest.Server
	css, files atomic.Int32
	down       atomic.Bool
}

func newGoogle(t *testing.T) *google {
	g := &google{}
	mux := http.NewServeMux()
	mux.HandleFunc("/css2", func(w http.ResponseWriter, r *http.Request) {
		g.css.Add(1)
		if g.down.Load() {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		fam := r.URL.Query().Get("family")
		if text := r.URL.Query().Get("text"); text != "" {
			_, _ = fmt.Fprintf(w, "@font-face {\n  font-family: 'Inter';\n  font-style: normal;\n  font-weight: 400;\n  src: url(%s/s/l/font?kit=abc&text=1) format('woff2');\n  unicode-range: U+49;\n}\n", g.srv.URL)
			return
		}
		// each family its own files, as Google's
		dir := slugOf(strings.SplitN(fam, ":", 2)[0])
		_, _ = fmt.Fprintf(w, "/* latin */\n@font-face {\n  font-family: 'Inter';\n  src: url(%[1]s/s/%[3]s/v1/latin.woff2) format('woff2');\n}\n/* latin-ext */\n@font-face {\n  font-family: 'Inter';\n  src: url(%[1]s/s/%[3]s/v1/ext.woff2) format('woff2');\n}\n/* asked: %[2]s */\n", g.srv.URL, fam, dir)
	})
	mux.HandleFunc("/s/", func(w http.ResponseWriter, r *http.Request) {
		g.files.Add(1)
		_, _ = w.Write([]byte("wOF2" + r.URL.Path))
	})
	g.srv = httptest.NewServer(mux)
	t.Cleanup(g.srv.Close)
	return g
}

func (g *google) cache(t *testing.T) *Cache {
	return &Cache{Dir: t.TempDir(), API: g.srv.URL + "/css2", Files: g.srv.URL + "/s/", Route: "/v1/fonts/file"}
}

// A family's CSS asks Google for a text's weights, points at this
// server, and is kept: asked again, it is read from the disk.
func TestAFamilysCSSIsFetchedOnceAndPointsHere(t *testing.T) {
	g := newGoogle(t)
	c := g.cache(t)
	css, err := c.CSS(context.Background(), "Inter")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(css, g.srv.URL) || !strings.Contains(css, "url(/v1/fonts/file/inter/") {
		t.Fatalf("not pointing here:\n%s", css)
	}
	if !strings.Contains(css, "asked: Inter:ital,wght@0,400..700;1,400..700") {
		t.Fatalf("the weights not asked:\n%s", css)
	}
	again, err := c.CSS(context.Background(), "Inter")
	if err != nil || again != css || g.css.Load() != 1 {
		t.Fatalf("fetched %d times: %v", g.css.Load(), err)
	}
	if g.files.Load() != 0 {
		t.Fatal("a file fetched before the page asked for it")
	}
}

// A file is fetched when the page asks for it, then read from the disk;
// only a file its family's CSS named is fetched.
func TestAFileIsFetchedWhenAskedAndKept(t *testing.T) {
	g := newGoogle(t)
	c := g.cache(t)
	css, err := c.CSS(context.Background(), "Inter")
	if err != nil {
		t.Fatal(err)
	}
	name := between(css, "url(/v1/fonts/file/inter/", ")")
	for range 2 {
		path, err := c.File(context.Background(), "inter", name)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(path)
		if !strings.HasPrefix(string(data), "wOF2/s/inter/v1/") {
			t.Fatalf("%q", data)
		}
	}
	if g.files.Load() != 1 {
		t.Fatalf("fetched %d times", g.files.Load())
	}
	for _, bad := range [][2]string{{"inter", "nothing.woff2"}, {"inter", "../files.json"}, {"..", name}, {"roboto", name}} {
		if _, err := c.File(context.Background(), bad[0], bad[1]); err == nil {
			t.Fatalf("%v served", bad)
		}
	}
}

// A preview is the family's name alone in itself: one small file,
// fetched with its CSS, under a family of its own, so that it never
// stands for the whole font on the page.
func TestAPreviewIsTheNameAloneUnderItsOwnFamily(t *testing.T) {
	g := newGoogle(t)
	c := g.cache(t)
	css, err := c.Preview(context.Background(), "Inter")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(css, "font-family: 'Inter preview'") || strings.Contains(css, "'Inter';") {
		t.Fatalf("%s", css)
	}
	if g.files.Load() != 1 {
		t.Fatalf("the preview's file fetched %d times", g.files.Load())
	}
	name := between(css, "url(/v1/fonts/file/inter/", ")")
	if _, err := c.File(context.Background(), "inter", name); err != nil || g.files.Load() != 1 {
		t.Fatalf("%v, fetched %d", err, g.files.Load())
	}
}

// Only Google's families are fetched; Google not answering is said, and
// nothing is kept, so that the next ask tries again.
func TestOnlyGooglesFamiliesAndAFailureIsNotKept(t *testing.T) {
	g := newGoogle(t)
	c := g.cache(t)
	if _, err := c.CSS(context.Background(), "Comic Sans MS"); err == nil {
		t.Fatal("a family not Google's fetched")
	}
	g.down.Store(true)
	if _, err := c.CSS(context.Background(), "Inter"); err == nil {
		t.Fatal("Google down, no error")
	}
	g.down.Store(false)
	if _, err := c.CSS(context.Background(), "Inter"); err != nil {
		t.Fatal(err)
	}
}

// A file whose address is not Google's files' is never fetched, whatever
// the CSS says.
func TestOnlyGooglesFilesAreFetched(t *testing.T) {
	g := newGoogle(t)
	c := g.cache(t)
	c.Files = "https://fonts.gstatic.com/"
	if _, err := c.CSS(context.Background(), "Inter"); err == nil {
		t.Fatal("a CSS naming files elsewhere kept")
	}
}

// Many previews asked at once (a picker's rows) fetch each once.
func TestPreviewsAtOnceFetchEachOnce(t *testing.T) {
	g := newGoogle(t)
	c := g.cache(t)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, err := c.Preview(context.Background(), "Roboto"); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if g.css.Load() != 1 || g.files.Load() != 1 {
		t.Fatalf("css %d, files %d", g.css.Load(), g.files.Load())
	}
}

func between(s, from, to string) string {
	_, rest, _ := strings.Cut(s, from)
	out, _, _ := strings.Cut(rest, to)
	return out
}

// Past its most the cache lets the families least lately used go, never
// the one just kept; one used lately stays.
func TestTheCacheKeepsItsMost(t *testing.T) {
	c := &Cache{Dir: t.TempDir(), Max: 1000}
	put := func(slug string, n int, ago time.Duration) {
		dir := filepath.Join(c.Dir, slug)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "a.woff2"), make([]byte, n), 0o600); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(-ago)
		if err := os.Chtimes(dir, at, at); err != nil {
			t.Fatal(err)
		}
	}
	put("old", 400, 3*time.Hour)
	put("lately", 400, 2*time.Hour)
	put("new", 400, time.Hour)
	used(filepath.Join(c.Dir, "lately"))
	c.kept(400, "new")
	for slug, want := range map[string]bool{"old": false, "lately": true, "new": true} {
		if _, err := os.Stat(filepath.Join(c.Dir, slug)); (err == nil) != want {
			t.Errorf("%s kept: %v, want %v", slug, err == nil, want)
		}
	}
}

// Red team 18/12: Google is believed only where it was asked. A
// redirect elsewhere is not followed; a CSS with more than fonts (an
// @import, a rule for the page) is refused; a link in the cache is never
// served.
func TestGoogleIsBelievedOnlyWhereAsked(t *testing.T) {
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("wOF2 secret"))
	}))
	t.Cleanup(evil.Close)
	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("/css2", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Query().Get("family"), "Roboto") {
			_, _ = fmt.Fprint(w, "@import \"https://elsewhere/x.css\";\n@font-face { src: url("+srv.URL+"/s/r.woff2); }\nbody { display: none }\n")
			return
		}
		_, _ = fmt.Fprint(w, "@font-face { src: url("+srv.URL+"/s/i.woff2); }\n")
	})
	mux.HandleFunc("/s/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, evil.URL+"/internal", http.StatusFound)
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := &Cache{Dir: t.TempDir(), API: srv.URL + "/css2", Files: srv.URL + "/s/", Route: "/v1/fonts/file"}
	if _, err := c.CSS(context.Background(), "Roboto"); err == nil {
		t.Fatal("a CSS with an @import and a page's rule kept")
	}
	css, err := c.CSS(context.Background(), "Inter")
	if err != nil {
		t.Fatal(err)
	}
	name := between(css, "url(/v1/fonts/file/inter/", ")")
	if _, err := c.File(context.Background(), "inter", name); err == nil {
		t.Fatal("a redirect to another host followed")
	}
	// a link put in the cache, where the file would be
	if err := os.Symlink("/etc/passwd", filepath.Join(c.Dir, "inter", name)); err != nil {
		t.Skip("no links here")
	}
	if p, err := c.File(context.Background(), "inter", name); err == nil {
		t.Fatalf("a link served: %s", p)
	}
}

// A family taken away from the cache (trim) while a page still holds
// its CSS (a day, in the browser's cache) has its files again.
func TestAFamilyTakenAwayIsFetchedAgain(t *testing.T) {
	g := newGoogle(t)
	c := g.cache(t)
	css, err := c.CSS(context.Background(), "Inter")
	if err != nil {
		t.Fatal(err)
	}
	name := between(css, "url(/v1/fonts/file/inter/", ")")
	if err := os.RemoveAll(filepath.Join(c.Dir, "inter")); err != nil {
		t.Fatal(err)
	}
	if _, err := c.File(context.Background(), "inter", name); err != nil {
		t.Fatal(err)
	}
}

// A family used or written lately is never taken away: a page asking
// for it, a fetch writing it.
func TestAFamilyInUseIsNotTakenAway(t *testing.T) {
	c := &Cache{Dir: t.TempDir(), Max: 100}
	dir := filepath.Join(c.Dir, "busy")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.woff2"), make([]byte, 500), 0o600); err != nil {
		t.Fatal(err)
	}
	c.kept(500, "other")
	if _, err := os.Stat(dir); err != nil {
		t.Fatal("a family written a moment ago taken away")
	}
}
