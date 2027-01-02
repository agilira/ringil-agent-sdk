// camera_test.go: tests of camera.go
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package camera

import (
	"context"
	"image"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"
)

func TestShownDrawnRejectsEmptyImage(t *testing.T) {
	if _, err := Shown("p.html", nil, Shot{Width: 1280, Height: 720}, Page{tall: 720, wide: 1280}, image.NewNRGBA(image.Rectangle{}), 1); err == nil {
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
		ctx, asked, stop := shotClock(t.Context(), time.Minute, 20*time.Second, errPageSlow)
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
		never, _, end := shotClock(t.Context(), time.Minute, 20*time.Second, errPageSlow)
		defer end()
		time.Sleep(61 * time.Second)
		if context.Cause(never) != error(errBrowserSlow) {
			t.Error(context.Cause(never))
		}
	})
}
