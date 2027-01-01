// taken_test.go: the page as the browser is given it, and what is told of it
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package camera

import (
	"context"
	"image"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// nowhere is no library of Office files.
func nowhere() string { return "" }

// asked is what link answers.
func asked(t *testing.T, link string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, link, nil)
	if err != nil {
		t.Fatal(err)
	}
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Body.Close() }()
	b, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatal(err)
	}
	return r, string(b)
}

// answers checks that link answers code.
func answers(t *testing.T, link string, code int) string {
	t.Helper()
	r, body := asked(t, link)
	if r.StatusCode != code {
		t.Errorf("%s: %d, want %d", link, r.StatusCode, code)
	}
	return body
}

// shutIn checks the page at link has no right on the computer.
func shutIn(t *testing.T, link string) {
	t.Helper()
	r, body := asked(t, link)
	if r.StatusCode != http.StatusOK || !strings.Contains(body, "<p>hello") || !strings.Contains(body, "the script") {
		t.Errorf("%d %q", r.StatusCode, body)
	}
	for name, want := range map[string]string{
		"Content-Security-Policy": "sandbox", "Permissions-Policy": "microphone=(), camera=(), geolocation=()", "X-Content-Type-Options": "nosniff",
		"X-DNS-Prefetch-Control": "off", "Referrer-Policy": "no-referrer", "Cache-Control": "no-store", "Content-Type": "text/html",
	} {
		if got := r.Header.Get(name); !strings.Contains(got, want) {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

// The page is given once, at an address nobody else knows, with no right
// on the computer; and it is there only while its picture is taken.
func TestSecurityThePageIsGivenOnceAndShutIn(t *testing.T) {
	var link string
	shoot := func(_ context.Context, s Shot) (image.Image, string, error) {
		link = s.Link
		shutIn(t, link)
		if body := answers(t, link+"/quiet", http.StatusOK); body != "" {
			t.Errorf("quiet: %q", body)
		}
		for _, none := range []string{link + "/office/none.js", link + "/office/../x", link + "/other", link[:strings.LastIndex(link, "/")]} {
			answers(t, none, http.StatusNotFound)
		}
		return image.NewNRGBA(image.Rect(0, 0, 10, 10)), "10 10 0 0 0 0 0", nil
	}
	file := serve.ToDraw{Kind: artifact.HTML, Path: filepath.Join(t.TempDir(), "p.html"), Data: []byte("<p>hello"), Script: "/* the script */"}
	_, page, err := Take(t.Context(), shoot, nowhere, WindowOf(artifact.HTML, 0), file)
	if err != nil || page.again || page.Fontless || page.tall != 10 {
		t.Fatalf("%+v %v", page, err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, link, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := http.DefaultClient.Do(req); err == nil {
		_ = r.Body.Close()
		t.Error("still there once its picture is taken")
	}
}

// A page that opens itself anew stays as it was, and it is told.
func TestOpenedAnew(t *testing.T) {
	shoot := func(_ context.Context, s Shot) (image.Image, string, error) {
		asked(t, s.Link)
		if r, _ := asked(t, s.Link); r.StatusCode != http.StatusNoContent {
			t.Errorf("the second time: %d", r.StatusCode)
		}
		return image.NewNRGBA(image.Rect(0, 0, 10, 10)), "", nil
	}
	_, page, err := Take(t.Context(), shoot, nowhere, Shot{Width: 10}, serve.ToDraw{Kind: artifact.HTML})
	if err != nil || !strings.Contains(page.faults(10, 10), "opened anew") {
		t.Errorf("%+v %v", page, err)
	}
}

// One waiting for its turn ends with its caller; why one ended is told.
func TestTakeEndsWithItsCaller(t *testing.T) {
	why := context.DeadlineExceeded
	ctx, cancel := context.WithCancelCause(t.Context())
	shoot := func(in context.Context, s Shot) (image.Image, string, error) {
		waiting, end := context.WithCancel(t.Context())
		end()
		if _, _, err := Take(waiting, nil, nowhere, s, serve.ToDraw{}); err != context.Canceled {
			t.Errorf("waiting: %v", err)
		}
		cancel(why)
		<-in.Done()
		return nil, "", io.ErrUnexpectedEOF
	}
	if _, _, err := Take(ctx, shoot, nowhere, Shot{}, serve.ToDraw{}); err != error(why) {
		t.Errorf("%v", err)
	}
	fails := func(context.Context, Shot) (image.Image, string, error) { return nil, "", io.ErrUnexpectedEOF }
	if _, _, err := Take(t.Context(), fails, nowhere, Shot{}, serve.ToDraw{}); err != io.ErrUnexpectedEOF {
		t.Errorf("its own failure: %v", err)
	}
}

// What scrolls by itself is seen whole, in a window as tall, once; not in
// one past any screen, nor after a failure.
func TestTakeWhole(t *testing.T) {
	for _, c := range []struct {
		said   string
		err    error
		height []int
	}{
		{"10 10 0 500 0 0 0", nil, []int{720, 1220}},
		{"10 10 0 0 0 0 0", nil, []int{720}},
		{"10 10 0 7280 0 0 0", nil, []int{720, 8000}},
		{"10 10 0 7281 0 0 0", nil, []int{720}},
		{"10 10 0 500 0 0 0", io.ErrUnexpectedEOF, []int{720}},
	} {
		var taken []int
		s := Shot{Width: 1280, Height: 720}
		_, _, err := TakeWhole(t.Context(), func(_ context.Context, s Shot) (image.Image, string, error) {
			taken = append(taken, s.Height)
			return nil, c.said, c.err
		}, nowhere, &s, serve.ToDraw{})
		if err != c.err || len(taken) != len(c.height) || s.Height != c.height[len(c.height)-1] || taken[len(taken)-1] != s.Height {
			t.Errorf("%s: %v, window %d, %v", c.said, taken, s.Height, err)
		}
	}
}

func TestWindowOf(t *testing.T) {
	ready := map[string]bool{}
	for _, c := range []struct {
		kind                string
		asks, width, height int
	}{
		{artifact.HTML, 0, 1280, 720}, {artifact.HTML, 500, 500, 844}, {artifact.HTML, 501, 501, 720}, {artifact.HTML, 3, 16, 844},
		{artifact.HTML, 9000, 2560, 720}, {artifact.SVG, 0, 1280, 16}, {artifact.SVG, 400, 400, 16},
	} {
		s := WindowOf(c.kind, c.asks)
		if s.Width != c.width || s.Height != c.height || len(s.Ready) < 20 || ready[s.Ready] {
			t.Errorf("%s %d: %+v", c.kind, c.asks, s)
		}
		ready[s.Ready] = true
	}
}

// What the user does is data in the script: it ends none.
func TestSecurityScriptKeepsTheSteps(t *testing.T) {
	got := Script("WORD", []Step{{Do: "type", On: "#a", Value: "</script><b>"}})
	if !strings.Contains(got, `"WORD", 12000, 33554432, [{"do":"type","on":"#a","value":"\u003c/script\u003e\u003cb\u003e"}]`) || strings.Contains(got, "</script><b>") {
		t.Error(got[len(got)-min(len(got), 300):])
	}
	if got := Script("WORD", nil); !strings.Contains(got, "33554432, [], ") {
		t.Error("no steps are not an empty list")
	}
}

// A tall page comes in parts, four at a look, and what is left is told.
func TestShownInParts(t *testing.T) {
	shown := func(height, density, part int) (string, int, error) {
		out, err := Shown("p.html", nil, Shot{Width: 100}, Page{tall: height}, image.NewNRGBA(image.Rect(0, 0, 100*density, height*density)), part)
		return out.Content, len(out.Images), err
	}
	for _, c := range []struct {
		height, density, part, images int
		want                          string
	}{
		{1600, 1, 1, 1, "p.html: drawn 100 pixels wide, 1600 tall, shown to you below."},
		{1601, 1, 1, 2, "1601 tall, shown to you below, whole, in 2 pictures from the top down."},
		{6400, 1, 1, 4, "whole, in 4 pictures from the top down."},
		{6401, 1, 1, 4, "from 0 to 6400, parts 1 to 4 of 5."},
		{6401, 1, 5, 1, "from 6400 to 6401, parts 5 to 5 of 5."},
		{3000, 2, 1, 2, "3000 tall, shown to you below, whole, in 2 pictures"},
	} {
		if got, n, err := shown(c.height, c.density, c.part); err != nil || n != c.images || !strings.Contains(got, c.want) {
			t.Errorf("%+v: %d pictures, %q, %v", c, n, got, err)
		}
	}
	if _, _, err := shown(1601, 1, 3); err == nil || !strings.Contains(err.Error(), "has 2 parts, there is no part 3") {
		t.Error(err)
	}
}

// A drawing a browser does not read is told, with no picture of it.
func TestShownBrokenDrawing(t *testing.T) {
	out, err := Shown("a.svg", nil, Shot{Width: 100}, Page{Broken: -1}, nil, 1)
	if err != nil || !strings.Contains(out.Content, "a.svg is not a valid SVG") || out.Images != nil {
		t.Errorf("%+v %v", out, err)
	}
}

// What the browser answers is read, and each fault has its words; a page
// with none is given none.
func TestFaults(t *testing.T) {
	for said, want := range map[string]string{
		"":                                          "",
		"100 100 0 0 0 0 0":                         "",
		"101 100 0 0 0 101 0":                       "", // a pixel is rounding
		"102 100 0 0 0 0 0":                         " Past 100 it is not drawn.",
		"100 100 2 0 0 0 0":                         " Pictures that do not show: 2 (",
		"100 100 0 7 0 0 0":                         " A part of it scrolls by itself, and has 7 pixels more",
		"100 100 0 0 1 0 0":                         " What moves inside a frame (iframe)",
		"100 100 0 0 0 150 0":                       " It is wider than its window, 150 pixels",
		"100 100 0 0 0 0 1":                         " It is heavy to draw",
		`1 1 0 0 0 0 0 {"Errors":["e1","e2"]}`:      "\nErrors of its scripts:\n- e1\n- e2",
		`1 1 0 0 0 0 0 {"Asked":["http://a"]}`:      "\nIt asks for what it does not get here",
		`1 1 0 0 0 0 0 {"Seems":["small letters"]}`: "\nTo look at:\n- small letters",
		`1 1 0 0 0 0 0 {"Errors":broken`:            "",
	} {
		got := readPage(said).faults(100, 100)
		if want == "" && got != "" || !strings.HasPrefix(got, want) {
			t.Errorf("%q: %q, want %q", said, got, want)
		}
	}
}

// Each step says what came of it; those not reached are told.
func TestDid(t *testing.T) {
	steps := []Step{{Do: "click", On: "Save"}, {Do: "type", On: "#a", Value: "b"}, {Do: "wait", Value: "5"}, {Do: "scroll"}, {Do: "press", Value: "Tab"}}
	found := pageFound{Did: []stepDid{
		{Now: []string{"Saved", "1"}, Gone: []string{"Save"}, More: 3, Told: "focus on #b", Errors: []string{"x is null"}},
		{Failed: "no #a", Errors: []string{"y"}},
		{}, {Failed: "nowhere"},
	}}
	want := "\nThe steps, and what each changed in the page:" +
		"\n1. click on \"Save\": now Saved | 1 (and 3 more lines); no more Save; focus on #b; ERROR x is null" +
		"\n2. type on \"#a\" \"b\": NOT DONE, no #a; ERROR y" +
		"\n3. wait \"5\": no words changed" +
		"\n4. scroll: NOT DONE, nowhere" +
		"\nThe steps from 5 on were not done."
	if got := found.did(steps); got != want {
		t.Errorf("%q\nwant %q", got, want)
	}
	if got := found.did(nil); got != "" {
		t.Errorf("no steps: %q", got)
	}
	if got := found.did(steps[:1]); strings.Contains(got, "\n2.") || strings.Contains(got, "not done") {
		t.Errorf("more answers than steps: %q", got)
	}
}

// A page may answer for its script: what it says is bounded.
func TestSecurityWhatAPageSaysIsBounded(t *testing.T) {
	long := strings.Repeat("è", 5000)
	many := make([]string, 100)
	for i := range many {
		many[i] = long
	}
	most := maxSaid*405 + 2000
	found := pageFound{Errors: many, Did: []stepDid{{Failed: long, Errors: many}, {Now: many}, {Told: long}}}
	for what, got := range map[string]string{"wrong": found.wrong(), "did": found.did([]Step{{Do: "click", On: long, Value: long}, {}, {}})} {
		if n := len([]rune(got)); n > 2*most+2000 || n < maxSaid*400 || !strings.Contains(got, "è…") {
			t.Errorf("%s: %d letters", what, n)
		}
	}
	for what, c := range map[string]struct {
		did  stepDid
		most int
	}{"failed": {stepDid{Failed: long}, 1200}, "told": {stepDid{Told: long}, 600}} {
		if n := strings.Count(c.did.String(), "è"); n != c.most {
			t.Errorf("%s: %d letters, want %d", what, n, c.most)
		}
	}
	if got := clipped("èè", 2); got != "èè" {
		t.Errorf("%q", got)
	}
}
