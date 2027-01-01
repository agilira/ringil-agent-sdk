//go:build desktop && cgo && (darwin || (linux && !gtk3 && !purego))

// browser_cgo.go: a page's picture as the system's WebKit gives it
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package camera

// #include <stdint.h>
import "C"

import (
	"context"
	"image"
	"sync"
	"unsafe"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
)

// taken is a picture as WebKit gave it, or why it did not.
type taken struct {
	img  *image.NRGBA
	said string
	err  error
	// links are those of a page printed, as it says them (Sheet.Mark)
	links string
}

// shots are who waits for a picture, by its number.
var shots struct {
	sync.Mutex
	last    uint32
	waiting map[uint64]chan taken
}

// ringilShot is told the picture id, or why there is none. The page has a
// background of its own: its pixels are opaque.
//
//export ringilShot
func ringilShot(id C.uint64_t, said *C.char, pixels unsafe.Pointer, width, height C.int, failed *C.char) {
	to := whoAwaits(uint64(id))
	if to == nil {
		return
	}
	if failed != nil {
		to <- taken{err: errors.New(clierr.Usage, C.GoString(failed))}
		return
	}
	if width <= 0 || height <= 0 || pixels == nil {
		to <- taken{err: errors.New(clierr.Usage, "no picture")}
		return
	}
	img := image.NewNRGBA(image.Rect(0, 0, int(width), int(height)))
	copy(img.Pix, unsafe.Slice((*byte)(pixels), len(img.Pix)))
	to <- taken{img: img, said: C.GoString(said)}
}

// ringilPrinted is told that the page id is in its files.
//
//export ringilPrinted
func ringilPrinted(id C.uint64_t, said, links *C.char) {
	if to := whoAwaits(uint64(id)); to != nil {
		to <- taken{said: C.GoString(said), links: C.GoString(links)}
	}
}

// whoAwaits is who waits for the picture id, no longer: nil for none.
func whoAwaits(id uint64) chan taken {
	shots.Lock()
	defer shots.Unlock()
	to := shots.waiting[id]
	delete(shots.waiting, id)
	return to
}

// awaitShot has start take a picture, given its number, and waits for it;
// end is told once it is there, or no longer waited for.
func awaitShot(ctx context.Context, start, end func(id uint64)) taken {
	got := make(chan taken, 1)
	shots.Lock()
	shots.last++
	id := uint64(shots.last)
	if shots.waiting == nil {
		shots.waiting = map[uint64]chan taken{}
	}
	shots.waiting[id] = got
	shots.Unlock()
	start(id)
	defer end(id)
	select {
	case t := <-got:
		return t
	case <-ctx.Done():
		shots.Lock()
		delete(shots.waiting, id)
		shots.Unlock()
		return taken{err: ctx.Err()}
	}
}
