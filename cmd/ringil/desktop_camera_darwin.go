//go:build desktop && cgo

// desktop_camera_darwin.go: a page's picture by WKWebView, never shown
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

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

// windowCamera takes pages' pictures with the window's browser.
func windowCamera() shooter { return windowShot }

// windowShot takes a page's picture (shooter).
func windowShot(ctx context.Context, s shot) (image.Image, string, error) {
	img, said, err := awaitShot(ctx, func(id uint64) {
		application.InvokeAsync(func() {
			link, ready := C.CString(s.Link), C.CString(s.Ready)
			defer C.free(unsafe.Pointer(link))
			defer C.free(unsafe.Pointer(ready))
			C.ringil_shot_start(C.uint64_t(id), link, ready, C.int(s.Width), C.int(s.Height), C.int(maxTall))
		})
	}, func(id uint64) {
		application.InvokeAsync(func() { C.ringil_shot_end(C.uint64_t(id)) })
	})
	if err != nil {
		return nil, "", err
	}
	return img, said, nil
}
