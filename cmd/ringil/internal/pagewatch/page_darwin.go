//go:build desktop && darwin && cgo

// page_darwin.go: the window's page watched on the Mac
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pagewatch

/*
#cgo CFLAGS: -mmacosx-version-min=10.15
#cgo LDFLAGS: -framework Cocoa -framework WebKit
int ringil_page_process(void *window);
*/
import "C"

import (
	"sync/atomic"
	"syscall"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

var window atomic.Pointer[application.WebviewWindow]

// Watch has fell told when the process of the window's page ends. Wails
// tells of it, then loads the page's own address again: what fell opens
// comes after, and takes its place.
func Watch(w *application.WebviewWindow, fell func()) {
	window.Store(w)
	w.OnWindowEvent(events.Mac.WebViewWebContentProcessDidTerminate, func(*application.WindowEvent) { fell() })
}

// End ends the page's process: fell follows.
func End() {
	pid := 0
	application.InvokeSync(func() {
		if p := window.Load().NativeWindow(); p != nil {
			pid = int(C.ringil_page_process(unsafe.Pointer(p)))
		}
	})
	if pid > 1 {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
}

// Ask has f called on the window's thread, as soon as it answers, and
// returns at once.
func Ask(f func()) { application.InvokeAsync(f) }
