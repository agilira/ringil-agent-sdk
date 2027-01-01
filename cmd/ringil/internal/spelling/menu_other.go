//go:build desktop && !(linux && cgo && !gtk3 && !purego)

// menu_other.go: the system's own spell checker, on Windows and the
// Mac (and on a Linux build without GTK 4 through cgo)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package spelling

import "github.com/wailsapp/wails/v3/pkg/application"

// Asked, Window: the system's spell checker and menu are the
// window's own here (the Mac's, WebView2's): nothing to do.
func Asked(string) {}

func Window(*application.WebviewWindow) bool { return true }
