//go:build desktop

// desktop_window.go: the app's window opened: when, how large, and what is
// seen until its page is there
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"os"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/agilira/ringil-agent-sdk/internal/atomicfile"
)

// openWindow makes the window (create), finishes it (dress) and shows it.
// Called once the app has started: Wails then makes the system's window
// before create returns, where a window asked for earlier is made in an
// order with that event that it does not promise (on Windows it stayed
// hidden, 1/1: shown before it was there). It is shown without waiting for
// its page: on a slow computer that takes long, and nothing promises it ends.
func openWindow[W interface{ Show() application.Window }](create func() W, dress func(W)) {
	w := create()
	dress(w)
	w.Show()
}

// fitWindow is the window's options on this screen, for Windows, which
// shrinks no window larger than the screen (its title bar would be out of
// reach) and paints it until its page is there.
func fitWindow(o application.WebviewWindowOptions, screen *application.Screen, dark bool) application.WebviewWindowOptions {
	// a screen said with no room is not known: nothing to fit in, or to centre on
	if screen != nil && screen.WorkArea.Width > 0 && screen.WorkArea.Height > 0 {
		o.Screen = screen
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
	if dir, err := t.dir(); err == nil && os.MkdirAll(dir, 0o700) == nil {
		if root, err := os.OpenRoot(dir); err == nil {
			defer func() { _ = root.Close() }()
			// not written, the window opens in the system's colour
			_ = atomicfile.WriteMode(root, themeFile, []byte(theme), 0o600)
		}
	}
}

func (t windowTheme) saved() string {
	dir, err := t.dir()
	if err != nil {
		return ""
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return ""
	}
	defer func() { _ = root.Close() }()
	b, _ := root.ReadFile(themeFile) // none at the first start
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
