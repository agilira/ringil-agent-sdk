// camera_test.go: tests of camera.go
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/agilira/ringil-agent-sdk/tools/files"
)

// fakeCamera asks the page as a browser would, and gives a picture tall
// as said.
type fakeCamera struct {
	shot         shot
	page, policy string
	tall, broken int
	wide, inner  int
}

func (f *fakeCamera) take(ctx context.Context, s shot) (image.Image, string, error) {
	f.shot = s
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, s.Link, nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	f.page, f.policy = string(b), res.Header.Get("Content-Security-Policy")
	return image.NewNRGBA(image.Rect(0, 0, s.Width, min(f.tall, maxTall))), fmt.Sprint(f.tall, " ", max(f.wide, s.Width), " ", f.broken, " ", f.inner, " 0 ", f.wide, " 0"), nil
}

func TestViewMediaDrawsAPage(t *testing.T) {
	c, work := showingCli(t)
	cam := &fakeCamera{tall: 4000}
	c.camera = cam.take
	at := written(t, work, "p.html", []byte("<!doctype html><p>ciao"))
	out, err := c.viewMedia(t.Context(), viewIn{Path: at}, seeing{images: true})
	if err != nil || len(out.Images) != 3 || !strings.Contains(out.Content, "1280 pixels wide, 4000 tall") || !strings.Contains(out.Content, "whole, in 3 pictures") {
		t.Fatalf("%q %d %v", out.Content, len(out.Images), err)
	}
	if !strings.Contains(cam.page, cam.shot.Ready) || !strings.Contains(cam.page, "<p>ciao") || !strings.HasPrefix(cam.policy, "sandbox") {
		t.Errorf("%q %q", cam.page, cam.policy)
	}
	if _, err := http.Get(cam.shot.Link); err == nil { // #nosec G107 -- the test's own
		t.Error("the page is still given once its picture is taken")
	}
}

// What is asked is what is drawn, and what is wrong with the page is said.
func TestViewMediaSaysOfThePage(t *testing.T) {
	c, work := showingCli(t)
	cam := &fakeCamera{tall: 4000}
	c.camera = cam.take
	at := written(t, work, "p.html", []byte("<!doctype html><p>ciao"))
	if _, err := c.viewMedia(t.Context(), viewIn{Path: at, Part: 4}, seeing{images: true}); err == nil || !strings.Contains(err.Error(), "3 parts") {
		t.Errorf("a part past the last: %v", err)
	}
	if _, err := c.viewMedia(t.Context(), viewIn{Path: at, drawnIn: drawnIn{Width: 390}}, seeing{images: true}); err != nil || cam.shot.Width != 390 || cam.shot.Height != 844 {
		t.Errorf("a phone: %+v %v", cam.shot, err)
	}
	cam.tall, cam.broken, cam.wide = 90000, 2, 1643
	out, err := c.viewMedia(t.Context(), viewIn{Path: at}, seeing{images: true})
	for _, said := range []string{"Past 12000", "do not show: 2", "wider than its window, 1643"} {
		if err != nil || !strings.Contains(out.Content, said) {
			t.Errorf("%q not in %q %v", said, out.Content, err)
		}
	}
}

func TestViewMediaBrokenSVG(t *testing.T) {
	c, work := showingCli(t)
	c.camera = (&fakeCamera{tall: 20, broken: -1}).take
	out, err := c.viewMedia(t.Context(), viewIn{Path: written(t, work, "l.svg", []byte("<svg><g></svg>"))}, seeing{images: true})
	if err != nil || len(out.Images) != 0 || !strings.Contains(out.Content, "not a valid SVG") {
		t.Fatalf("%q %v", out.Content, err)
	}
}

// Without the app's window, or a model that sees, no picture: said, and no
// program is looked for.
func TestViewMediaNoCamera(t *testing.T) {
	c, work := showingCli(t)
	at := written(t, work, "l.svg", []byte("<svg/>"))
	if _, err := c.viewMedia(t.Context(), viewIn{Path: at}, seeing{images: true}); err == nil || !strings.Contains(err.Error(), "do not look for a program") {
		t.Errorf("%v", err)
	}
	says := func(s seeing) bool {
		return strings.Contains(c.viewToolFor(t.Context(), s)[0].Spec().Description, "SVG")
	}
	if says(seeing{images: true}) {
		t.Error("pages are said to be drawn with no camera")
	}
	cam := &fakeCamera{tall: 10}
	c.camera = cam.take
	if !says(seeing{images: true}) || says(seeing{videos: true}) {
		t.Error("pages are to be said drawn to a model that sees, and to no other")
	}
	if _, err := c.viewMedia(t.Context(), viewIn{Path: at}, seeing{videos: true}); err == nil || cam.page != "" {
		t.Errorf("drawn for a model that does not see: %v", err)
	}
}

func TestViewMediaCannotDraw(t *testing.T) {
	c, work := showingCli(t)
	c.camera = (&fakeCamera{tall: 10}).take
	at := written(t, work, "l.svg", []byte("<svg/>"))
	if out, err := c.viewMedia(t.Context(), viewIn{Path: written(t, work, "e.html", []byte(" \n"))}, seeing{images: true}); err != nil || !strings.Contains(out.Content, "is empty") {
		t.Errorf("%q %v", out.Content, err)
	}
	c.camera = func(context.Context, shot) (image.Image, string, error) { return nil, "", errors.New("no luck") }
	if _, err := c.viewMedia(t.Context(), viewIn{Path: at}, seeing{images: true}); err == nil || !strings.Contains(err.Error(), "could not be drawn: no luck") {
		t.Errorf("%v", err)
	}
}

// A page does not show the files of its folder the chat may not see.
func TestViewMediaPageShowsOnlyWhatTheChatSees(t *testing.T) {
	c, work := showingCli(t)
	written(t, work, "mio.png", []byte("mio"))
	written(t, work, "altrui.png", []byte("altrui"))
	ws, err := files.New(files.Config{Dirs: []string{work}, Closed: func(abs string) error {
		if filepath.Base(abs) == "altrui.png" {
			return errors.New("closed")
		}
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	c.ws = ws
	cam := &fakeCamera{tall: 10}
	c.camera = cam.take
	at := written(t, work, "p.html", []byte(`<img src="mio.png"><img src="altrui.png">`))
	if _, err := c.viewMedia(t.Context(), viewIn{Path: at}, seeing{images: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cam.page, "base64,bWlv\"") || !strings.Contains(cam.page, `src="altrui.png"`) {
		t.Errorf("%q", cam.page[max(0, len(cam.page)-200):])
	}
}

// One waiting behind another's picture does not wait past its own time.
func TestViewMediaWaitsItsOwnTime(t *testing.T) {
	c, work := showingCli(t)
	c.camera = (&fakeCamera{tall: 10}).take
	at := written(t, work, "p.html", []byte("<p>ciao"))
	oneShot <- struct{}{}
	defer func() { <-oneShot }()
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	began := time.Now()
	if _, err := c.viewMedia(ctx, viewIn{Path: at}, seeing{images: true}); err == nil || time.Since(began) > 5*time.Second {
		t.Errorf("%v after %v", err, time.Since(began))
	}
}

// A very tall page is given from the part asked on; what scrolls by itself
// is drawn again in a window as tall as all of it.
func TestViewMediaTallAndInner(t *testing.T) {
	c, work := showingCli(t)
	cam := &fakeCamera{tall: 11000, inner: 500}
	c.camera = cam.take
	at := written(t, work, "p.html", []byte("<p>ciao"))
	out, err := c.viewMedia(t.Context(), viewIn{Path: at, Part: 4}, seeing{images: true})
	if err != nil || len(out.Images) != 4 || !strings.Contains(out.Content, "from 4800 to 11000, parts 4 to 7 of 7") {
		t.Errorf("%q %d %v", out.Content, len(out.Images), err)
	}
	if cam.shot.Height != drawnHeight+500 {
		t.Errorf("a window %d tall", cam.shot.Height)
	}
}

func TestShownDrawnRejectsEmptyImage(t *testing.T) {
	if _, err := shownDrawn("p.html", nil, shot{Width: 1280, Height: 720}, drawnPage{tall: 720, wide: 1280}, image.NewNRGBA(image.Rectangle{}), 1); err == nil {
		t.Fatal("expected error for empty image")
	}
}

// The page is told its typefaces are all there once none is on its way.
func TestQuietFonts(t *testing.T) {
	came := make(chan struct{})
	q := &quietFonts{said: "/quiet", fonts: http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-came })}
	ask := func(path string) chan struct{} {
		done := make(chan struct{})
		go func() {
			q.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
			close(done)
		}()
		return done
	}
	font := ask("/lora")
	for q.going.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	quiet := ask("/quiet")
	select {
	case <-quiet:
		t.Fatal("quiet while a font was on its way")
	case <-time.After(120 * time.Millisecond):
	}
	close(came)
	<-font
	<-quiet
}

// The browser's opening is not the page's time (CI, 28/12: its first on
// Windows took all of it, and the page was blamed).
func TestTheBrowsersOpeningIsNotThePagesTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, asked, stop := shotClock(t.Context(), time.Minute, 20*time.Second)
		defer stop()
		time.Sleep(50 * time.Second)
		asked()
		time.Sleep(19 * time.Second)
		if ctx.Err() != nil {
			t.Fatal("its opening was counted:", context.Cause(ctx))
		}
		time.Sleep(2 * time.Second)
		if context.Cause(ctx) != error(errPageSlow) {
			t.Error(context.Cause(ctx))
		}
		never, _, end := shotClock(t.Context(), time.Minute, 20*time.Second)
		defer end()
		time.Sleep(61 * time.Second)
		if context.Cause(never) != error(errBrowserSlow) {
			t.Error(context.Cause(never))
		}
	})
}
