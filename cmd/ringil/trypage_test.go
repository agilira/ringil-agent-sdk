// trypage_test.go: tests of trypage.go
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"image"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/camera"
)

// saying is a camera whose page says what is told.
func saying(cam *fakeCamera, told string) camera.Shooter {
	return func(ctx context.Context, s camera.Shot) (image.Image, string, error) {
		img, said, err := cam.take(ctx, s)
		return img, said + " " + told, err
	}
}

// step is one thing done in a page.
func step(do, on, value string) camera.Step { return camera.Step{Do: do, On: on, Value: value} }

func TestTryPageTellsWhatCame(t *testing.T) {
	c, work := showingCli(t)
	cam := &fakeCamera{tall: 700}
	c.camera = saying(cam, `{"errors":["TypeError: x (line 3)"],"asked":["https://cdn.example/x.js"],"seems":["\"Ciao\" is cut"],"did":[{"now":["Conto: 1"],"more":2},{"gone":["Avviso"],"told":"slow","errors":["TypeError: x"]},{},{"failed":"there is no \"Boh\""}]}`)
	at := written(t, work, "p.html", []byte("<!doctype html><p>ciao"))
	steps := []camera.Step{step("click", "</script>Più", ""), step("press", "", "Enter"), step("wait", "", "10"), step("click", "Boh", ""), step("click", "Mai", "")}
	out, err := c.tryPage(t.Context(), tryIn{Path: at, Steps: steps, Width: 390}, seeing{images: true})
	if err != nil || len(out.Images) != 1 || cam.shot.Width != 390 {
		t.Fatalf("%+v %v", out, err)
	}
	saysAll(t, out.Content, []string{"- TypeError: x (line 3)", "- https://cdn.example/x.js", `- "Ciao" is cut`, "now Conto: 1 (and 2 more lines)", "2. press \"Enter\": no more Avviso; slow; ERROR TypeError: x", "3. wait \"10\": no words changed", `NOT DONE, there is no "Boh"`, "from 5 on were not done"}, nil)
	saysAll(t, cam.page, []string{`"on":"\u003c/script\u003ePi`}, []string{`"</script>Più`}) // a step ends no script
	// a model that sees no picture is told the same, and given none
	if out, err = c.tryPage(t.Context(), tryIn{Path: at, Steps: steps}, seeing{}); err != nil || len(out.Images) != 0 || strings.Contains(out.Content, "shown to you") || !strings.Contains(out.Content, "Conto: 1") {
		t.Errorf("%+v %v", out, err)
	}
}

// A page after other steps is another look, that takes no other's place
// (audit 28/12: the menu open took away the page as it opens).
func TestEachStateOfAPageIsItsOwnLook(t *testing.T) {
	c, work := showingCli(t)
	c.camera = saying(&fakeCamera{tall: 700}, `{}`)
	at := written(t, work, "p.html", []byte("<!doctype html><p>ciao"))
	seen := map[string]int{}
	for _, steps := range [][]camera.Step{nil, {step("click", "Menu", "")}, {step("click", "Carrello", "")}, {step("click", "Menu", "")}} {
		out, err := c.tryPage(t.Context(), tryIn{Path: at, Steps: steps}, seeing{images: true})
		if err != nil {
			t.Fatal(err)
		}
		seen[out.Shows]++
	}
	if len(seen) != 3 || seen[""] != 0 {
		t.Errorf("%v", seen)
	}
}

// A page that answers in the place of what looks at it does not flood the model.
func TestTryPageBoundsWhatAPageSays(t *testing.T) {
	c, work := showingCli(t)
	long := strings.Repeat("è", 90000)
	list := strings.TrimSuffix(strings.Repeat(`"`+long+`",`, 40), ",")
	c.camera = saying(&fakeCamera{tall: 10}, `{"errors":[`+list+`],"asked":[`+list+`],"seems":[`+list+`],"did":[{"now":[`+list+`],"told":"`+long+`","errors":[`+list+`]},{"failed":"`+long+`"}]}`)
	at := written(t, work, "p.html", []byte("<p>ciao"))
	out, err := c.tryPage(t.Context(), tryIn{Path: at, Steps: []camera.Step{step("type", long, long), step("click", "x", "")}}, seeing{})
	if n := len([]rune(out.Content)); err != nil || n > 40000 {
		t.Errorf("%d letters, %v", n, err)
	}
}

// A page is given once: one that opens itself anew stays as it was, and
// that is said.
func TestTryPageOpenedAnew(t *testing.T) {
	c, work := showingCli(t)
	cam := &fakeCamera{tall: 10}
	c.camera = func(ctx context.Context, s camera.Shot) (image.Image, string, error) {
		if _, _, err := cam.take(ctx, s); err != nil {
			return nil, "", err
		}
		return cam.take(ctx, s)
	}
	out, err := c.tryPage(t.Context(), tryIn{Path: written(t, work, "p.html", []byte("<p>ciao"))}, seeing{})
	if err != nil || cam.page != "" || !strings.Contains(out.Content, "opened anew") {
		t.Errorf("%q %q %v", cam.page, out.Content, err)
	}
}

func TestTryPageRefuses(t *testing.T) {
	c, work := showingCli(t)
	if c.tryTools(seeing{images: true}) != nil {
		t.Error("a page is tried where none is drawn")
	}
	c.camera = (&fakeCamera{tall: 10}).take
	if got := c.tryTools(seeing{}); len(got) != 1 || got[0].Spec().Name != tryPageTool || !got[0].Spec().Annotations.ReadOnly {
		t.Fatalf("%v", got)
	}
	at := written(t, work, "p.html", []byte("<p>ciao"))
	for says, in := range map[string]tryIn{
		"at most 40":     {Path: at, Steps: make([]camera.Step, maxSteps+1)},
		"not a web page": {Path: written(t, work, "l.svg", []byte("<svg/>"))},
		"No such file":   {Path: "manca.html"},
	} {
		if _, err := c.tryPage(t.Context(), in, seeing{}); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%s: %v", says, err)
		}
	}
}
