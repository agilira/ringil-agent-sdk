//go:build desktop && cgo

// browser_darwin.go: a page's picture by WKWebView, never shown
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package camera

/*
#cgo CFLAGS: -mmacosx-version-min=10.15
#cgo LDFLAGS: -framework Cocoa -framework WebKit -framework Network
#include <stdint.h>
#include <stdlib.h>

void ringil_shot_start(uint64_t id, const char *link, const char *ready, int width, int height, int tallest);
void ringil_shot_end(uint64_t id);
*/
import "C"

import (
	"context"
	"image"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Browser takes pages' pictures with the window's browser.
func Browser() Shooter { return windowShot }

// Press prints none yet: WebKit's print for the Mac is still to come.
func Press() Printer { return nil }

// windowShot takes a page's picture (shooter).
func windowShot(ctx context.Context, s Shot) (image.Image, string, error) {
	t := awaitShot(ctx, func(id uint64) {
		application.InvokeAsync(func() {
			link, ready := C.CString(s.Link), C.CString(s.Ready)
			defer C.free(unsafe.Pointer(link))
			defer C.free(unsafe.Pointer(ready))
			C.ringil_shot_start(C.uint64_t(id), link, ready, C.int(s.Width), C.int(s.Height), C.int(MaxTall))
		})
	}, func(id uint64) {
		application.InvokeAsync(func() { C.ringil_shot_end(C.uint64_t(id)) })
	})
	if t.err != nil {
		return nil, "", t.err
	}
	return t.img, t.said, nil
}
