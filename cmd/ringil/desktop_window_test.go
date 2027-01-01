//go:build desktop

// desktop_window_test.go: the window shown before its page, its size on
// small screens, its colour
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The window is its own size where there is room, never larger than the
// screen without its taskbar: its title bar would be out of reach.
func TestWindowFitsTheScreen(t *testing.T) {
	for _, x := range []struct{ roomW, roomH, w, h int }{
		{1920, 1040, 1280, 820},
		{1366, 728, 1280, 728}, // a small laptop
		{1536, 824, 1280, 820}, // 1920x1080 at 125%
		{1280, 680, 1280, 680}, // 1920x1080 at 150%
		{911, 472, 911, 472},   // 1366x768 at 150%
	} {
		if w, h := fitted(1280, 820, application.Rect{Width: x.roomW, Height: x.roomH}); w != x.w || h != x.h {
			t.Errorf("%dx%d of room: %dx%d, not %dx%d", x.roomW, x.roomH, w, h, x.w, x.h)
		}
	}
}

// pagelessWindow is a window whose page never comes.
type pagelessWindow struct{ did *[]string }

func (w pagelessWindow) Show() application.Window {
	*w.did = append(*w.did, "show")
	return nil
}

// The window is shown with its page still to come, after its frame; who
// needs it has it before both.
func TestWindowShownBeforeItsPage(t *testing.T) {
	var did []string
	say := func(what string) func(pagelessWindow) {
		return func(pagelessWindow) { did = append(did, what) }
	}
	openWindow(func() pagelessWindow { did = append(did, "create"); return pagelessWindow{&did} }, say("ready"), say("dress"))
	if want := []string{"create", "ready", "dress", "show"}; !slices.Equal(did, want) {
		t.Errorf("%v, not %v", did, want)
	}
}

// Nothing else shows it: Wails, asked to, waits for the page.
func TestWindowHiddenUntilWeShowIt(t *testing.T) {
	for _, own := range []bool{true, false} {
		if !windowOptions(desktopRun{own: own}).Hidden {
			t.Errorf("own %v: the window is left to Wails to show", own)
		}
	}
}

// A link asked before there is a window is the first it goes to, once.
func TestFirstLinkKept(t *testing.T) {
	var f firstLink
	var went []string
	set := func(l string) { went = append(went, l) }
	f.open("a")
	f.open("b")
	f.to(set)
	f.open("c")
	f.to(set)
	if want := []string{"b", "c"}; !slices.Equal(went, want) {
		t.Errorf("went to %v, not %v", went, want)
	}
}

// The window opens in the theme the page said last, else the system's.
func TestWindowTheme(t *testing.T) {
	dir := t.TempDir()
	look := windowTheme{dir: func() (string, error) { return dir, nil }}
	for _, x := range []struct {
		said            string
		onLight, onDark bool
	}{
		{"", false, true},
		{"ringil:theme:dark", true, true},
		{"ringil:theme:pink", true, true}, // not a theme: the last one stays
		{"ringil:lang:it", true, true},
		{"ringil:theme:light", false, false},
		{"ringil:theme:system", false, true},
	} {
		look.asked(x.said)
		if l, d := look.dark(false), look.dark(true); l != x.onLight || d != x.onDark {
			t.Errorf("%q: dark %v on a light system, %v on a dark one", x.said, l, d)
		}
	}
}

// On a small screen the window is fitted to it, in the colour of the page.
func TestFitWindow(t *testing.T) {
	small := &application.Screen{WorkArea: application.Rect{Width: 1093, Height: 574}} // 1366x768 at 125%
	o := fitWindow(windowOptions(desktopRun{}), small, true)
	if o.Width != 1093 || o.Height != 574 || o.Screen != small || o.BackgroundColour != pageColour(true) {
		t.Errorf("%dx%d, screen %v, colour %v", o.Width, o.Height, o.Screen, o.BackgroundColour)
	}
	if o = fitWindow(windowOptions(desktopRun{}), nil, false); o.Width != 1280 || o.Height != 820 {
		t.Errorf("with no screen known: %dx%d", o.Width, o.Height)
	}
	empty := &application.Screen{WorkArea: application.Rect{}}
	if o = fitWindow(windowOptions(desktopRun{}), empty, false); o.Width != 1280 || o.Height != 820 {
		t.Errorf("with empty work area: %dx%d", o.Width, o.Height)
	}
}

// The theme is kept at the first start too, before the state's folder is there.
func TestWindowThemeFirstStart(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "state")
	fresh := windowTheme{dir: func() (string, error) { return missing, nil }}
	fresh.asked("ringil:theme:dark")
	if !fresh.dark(false) {
		t.Error("theme was not saved when state dir did not exist yet")
	}
}
