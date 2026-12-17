//go:build desktop && !(linux && cgo && !gtk3 && !purego)

// desktop_frame_other.go: the window's frame on Windows and the Mac (and
// on a Linux build without GTK 4 through cgo: the system's title bar)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// framelessOption: on Windows a frameless window keeps the system's
// shadow and rounded corners; the Mac keeps its own frame, its titlebar
// hidden under the app's (MacTitleBarHiddenInset).
const framelessOption = runtime.GOOS == "windows"

// ownTitleBar: nothing to do here, the options did it.
func ownTitleBar(*application.WebviewWindow) bool { return true }

// spellAsked, spellWindow: the system's spell checker and menu are the
// window's own here (the Mac's, WebView2's): nothing to do.
func spellAsked(string) {}

func spellWindow(*application.WebviewWindow) bool { return true }
