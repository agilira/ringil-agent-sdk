//go:build desktop && cgo

// browser_darwin.go: a page's picture and its print by WKWebView, never shown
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
void ringil_print_start(uint64_t id, const char *link, const char *ready, int width, int height, const char *to,
	double wide, double high, double top, double right, double bottom, double left);
void ringil_shot_end(uint64_t id);
*/
import "C"

import (
	"context"
	"image"
	"math"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Browser takes pages' pictures with the window's browser.
func Browser() Shooter { return windowShot }

// Press prints pages with the window's browser.
func Press() Printer { return windowPrint }

// windowPrint prints a page (Printer): this browser writes the links itself.
func windowPrint(ctx context.Context, s Sheet) (Printout, error) {
	p := s.Paper
	// what is printed is cut at whole points: the paper is as wide as some, and
	// pdf.Printed gives it its own size back
	wide := p.Wide * 72 / perInch
	point := func(mm float64) C.double { return C.double(mm * 72 / perInch * math.Round(wide) / wide) }
	t := awaitShot(ctx, func(id uint64) {
		application.InvokeAsync(func() {
			link, ready, to := C.CString(s.Link), C.CString(s.Ready), C.CString(s.Plain)
			defer C.free(unsafe.Pointer(link))
			defer C.free(unsafe.Pointer(ready))
			defer C.free(unsafe.Pointer(to))
			C.ringil_print_start(C.uint64_t(id), link, ready, C.int(s.Width), C.int(s.Height), to,
				point(p.Wide), point(p.rounded()), point(p.Top), point(p.Right), point(p.Bottom), point(p.Left))
		})
	}, func(id uint64) {
		application.InvokeAsync(func() { C.ringil_shot_end(C.uint64_t(id)) })
	})
	return Printout{Said: t.said}, t.err
}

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
