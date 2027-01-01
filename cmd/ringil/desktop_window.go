//go:build desktop

// desktop_window.go: the app's window opened: when, how large, and what is
// seen until its page is there
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// openWindow makes the window (create), gives it to who needs it (ready),
// finishes its frame (dress) and shows it. Called once the app has started:
// Wails then makes the system's window before create returns, where a window
// asked for earlier is made in an order with that event that it does not
// promise (on Windows it stayed hidden, 1/1: shown before it was there). It
// is shown without waiting for its page: on a slow computer that takes long,
// and nothing promises it ends.
func openWindow[W interface{ Show() application.Window }](create func() W, ready, dress func(W)) {
	w := create()
	ready(w)
	dress(w)
	w.Show()
}

// fitWindow is the window's options on this screen: on Windows, which
// shrinks no window larger than the screen (its title bar would be out of
// reach) and paints it until its page is there.
func fitWindow(o application.WebviewWindowOptions, screen *application.Screen, dark bool) application.WebviewWindowOptions {
	if runtime.GOOS != "windows" {
		return o
	}
	if o.Screen = screen; screen != nil {
		o.Width, o.Height = fitted(o.Width, o.Height, screen.WorkArea)
	}
	o.BackgroundColour = pageColour(dark)
	return o
}

// fitted is a window's size, no larger than the room there is.
func fitted(width, height int, room application.Rect) (int, int) {
	return min(width, room.Width), min(height, room.Height)
}

// pageColour is the app's background (style.css, --bg).
func pageColour(dark bool) application.RGBA {
	if dark {
		return application.NewRGB(0x19, 0x19, 0x19)
	}
	return application.NewRGB(0xff, 0xff, 0xff)
}

// firstLink brings the window to a link, kept until there is a window.
type firstLink struct {
	mu   sync.Mutex
	set  func(link string)
	kept string
}

func (f *firstLink) open(link string) {
	f.mu.Lock()
	set := f.set
	if set == nil {
		f.kept = link
	}
	f.mu.Unlock()
	if set != nil {
		set(link)
	}
}

// to says how the window goes to a link, and sends it to the one kept.
func (f *firstLink) to(set func(link string)) {
	f.mu.Lock()
	kept := f.kept
	f.set, f.kept = set, ""
	f.mu.Unlock()
	if kept != "" {
		set(kept)
	}
}

// windowTheme keeps the app's theme, which the page alone knows, for the
// window's colour at the next start.
type windowTheme struct{ dir func() (string, error) }

// themePrefix starts the page's message that says its theme.
const themePrefix = "ringil:theme:"

// themeFile holds it, in the state's folder.
const themeFile = "window-theme"

// asked takes the theme from the page's message: light, dark or system.
func (t windowTheme) asked(m string) {
	theme, ok := strings.CutPrefix(m, themePrefix)
	if !ok || (theme != "light" && theme != "dark" && theme != "system") || theme == t.saved() {
		return
	}
	if dir, err := t.dir(); err == nil {
		// not written, the window opens in the system's colour
		_ = os.WriteFile(filepath.Join(dir, themeFile), []byte(theme), 0o600)
	}
}

func (t windowTheme) saved() string {
	dir, err := t.dir()
	if err != nil {
		return ""
	}
	b, _ := os.ReadFile(filepath.Join(dir, themeFile)) // none at the first start
	return string(b)
}

// dark says the colour the page will have, on a system that is dark or not.
func (t windowTheme) dark(system bool) bool {
	switch t.saved() {
	case "dark":
		return true
	case "light":
		return false
	}
	return system
}
