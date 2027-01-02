//go:build desktop && !windows && !(darwin && cgo) && !(linux && cgo && !gtk3 && !purego)

// page_other.go: a build without the system's browser through cgo
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pagewatch

import "github.com/wailsapp/wails/v3/pkg/application"

// Watch does nothing here.
func Watch(*application.WebviewWindow, func()) {}

// End does nothing here.
func End() {}

// Ask has f called on the window's thread, as soon as it answers, and
// returns at once.
func Ask(f func()) { application.InvokeAsync(f) }
