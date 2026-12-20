// thumb_test.go: the pictures' small copies
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package gallery

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/internal/eventually"
)

// filled is a w x h picture of one colour (transparent: a = 0).
func filled(w, h int, a uint8) *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(m.Pix); i += 4 {
		m.Pix[i], m.Pix[i+1], m.Pix[i+2], m.Pix[i+3] = 200, 100, 50, a
	}
	return m
}

func jpegOf(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, filled(w, h, 255), nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// thumbOfSaved saves data and reads its small copy: its type and shape;
// "" where it has none.
func thumbOfSaved(t *testing.T, g *Local, name string, data []byte, mediaType string) (Item, string, image.Config) {
	t.Helper()
	it, _, err := g.Save(context.Background(), made(t, name, data, artifact.Image, mediaType), Meta{})
	if err != nil {
		t.Fatal(err)
	}
	f, kind, ok, err := g.Thumb(context.Background(), it)
	if err != nil || !ok {
		return it, "", image.Config{}
	}
	defer closeFile(f)
	b, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	c, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return it, kind, c
}

// A wide picture has a small copy ThumbWidth wide, in proportion: a
// JPEG when opaque, a PNG keeping its transparency; made once, gone with
// its item. A small picture, or a sound, has none.
func TestThumb(t *testing.T) {
	g := newGallery(t)
	it, kind, c := thumbOfSaved(t, g, "wide.jpg", jpegOf(t, 1200, 600), "image/jpeg")
	if kind != "image/jpeg" || c.Width != ThumbWidth || c.Height != 240 {
		t.Fatalf("%s %+v", kind, c)
	}
	if _, kind, c = thumbOfSaved(t, g, "clear.png", pngOf(t, 960, 960), "image/png"); kind != "image/png" || c.Width != ThumbWidth || c.Height != ThumbWidth {
		t.Fatalf("transparent: %s %+v", kind, c)
	}
	if _, kind, _ = thumbOfSaved(t, g, "small.png", pngOf(t, 300, 200), "image/png"); kind != "" {
		t.Fatalf("a small picture: %s", kind)
	}
	if _, kind, _ = thumbOfSaved(t, g, "moving.gif", gifOf(t, 960, 480), "image/gif"); kind != "" {
		t.Fatalf("a GIF (its frames): %s", kind)
	}
	checkThumbRemoved(t, g, it)
}

// checkThumbRemoved: it's small copy is there, and gone with it.
func checkThumbRemoved(t *testing.T, g *Local, it Item) {
	t.Helper()
	thumb := filepath.Join(g.dir, thumbOf(it, "image/jpeg"))
	if _, err := os.Stat(thumb); err != nil {
		t.Fatal(err)
	}
	if err := g.Remove(context.Background(), it.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(thumb); !os.IsNotExist(err) {
		t.Fatalf("the small copy outlived its item: %v", err)
	}
}

// A picture the decoder cannot read has no copy, said as ErrInput.
func TestThumbDamaged(t *testing.T) {
	g := newGallery(t)
	data := jpegOf(t, 1200, 600)
	it, _, err := g.Save(context.Background(), made(t, "cut.jpg", data[:len(data)/2], artifact.Image, "image/jpeg"), Meta{})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok, err := g.Thumb(context.Background(), it); ok || !errors.HasCode(err, ErrInput) {
		t.Fatalf("%v %v", ok, err)
	}
}

// Each orientation puts each pixel where the browser shows it.
func TestUpright(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 3)) // marked at its top left
	src.SetNRGBA(0, 0, color.NRGBA{255, 0, 0, 255})
	for o, want := range map[int][2]int{1: {0, 0}, 2: {1, 0}, 3: {1, 2}, 4: {0, 2}, 5: {0, 0}, 6: {2, 0}, 7: {2, 1}, 8: {0, 1}} {
		m := upright(src, o)
		if got := m.NRGBAAt(want[0], want[1]); got.R != 255 {
			t.Errorf("orientation %d: its top left not at %v", o, want)
		}
		if turned := o >= 5; turned != (m.Rect.Dx() == 3) {
			t.Errorf("orientation %d: %v", o, m.Rect)
		}
	}
}

// The mean of a picture of one colour is that colour.
func TestShrink(t *testing.T) {
	m := shrink(filled(1000, 10, 255), 480, 4)
	if m.Rect.Dx() != 480 || m.Rect.Dy() != 4 || m.NRGBAAt(100, 2) != (color.NRGBA{200, 100, 50, 255}) {
		t.Fatalf("%v %v", m.Rect, m.NRGBAAt(100, 2))
	}
}

func gifOf(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := gif.Encode(&b, filled(w, h, 255), nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// A transparent pixel's colour darkens nothing: the mean of clear black
// and opaque red is red, half opaque.
func TestShrinkTransparent(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(1, 0, color.NRGBA{255, 0, 0, 255})
	if got := shrink(src, 1, 1).NRGBAAt(0, 0); got != (color.NRGBA{255, 0, 0, 128}) {
		t.Fatalf("%v", got)
	}
}

// Shrunk as stored, a copy is ThumbWidth wide once turned upright.
func TestSmallShape(t *testing.T) {
	for _, c := range []struct{ w, h, o, sw, sh int }{
		{1200, 600, 1, ThumbWidth, 240},
		{1200, 600, 0, ThumbWidth, 240},
		{4000, 3000, 6, 640, ThumbWidth}, // turned: 3000 wide, 4000 high
		{4000, 3000, 8, 640, ThumbWidth},
	} {
		if sw, sh := smallShape(c.w, c.h, c.o); sw != c.sw || sh != c.sh {
			t.Errorf("%+v: %d x %d", c, sw, sh)
		}
		if up := upright(image.NewNRGBA(image.Rect(0, 0, c.sw, c.sh)), c.o); up.Rect.Dx() != ThumbWidth {
			t.Errorf("%+v: upright %v", c, up.Rect)
		}
	}
}

// Asked at once by many tiles, a copy is made once, and given to each.
func TestThumbAskedAtOnce(t *testing.T) {
	g := newGallery(t)
	it, _, err := g.Save(context.Background(), made(t, "wide.jpg", jpegOf(t, 1200, 600), artifact.Image, "image/jpeg"), Meta{})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for range 8 {
		wg.Go(func() {
			f, _, ok, err := g.Thumb(context.Background(), it)
			if err == nil && !ok {
				err = errors.New(ErrIO, "none")
			}
			if f != nil {
				closeFile(f)
			}
			errs <- err
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
}

// No longer asked (the tile gone) while another copy is made: it is not
// waited for, nor made.
func TestThumbNoLongerAsked(t *testing.T) {
	g := newGallery(t)
	it, _, err := g.Save(context.Background(), made(t, "wide.jpg", jpegOf(t, 1200, 600), artifact.Image, "image/jpeg"), Meta{})
	if err != nil {
		t.Fatal(err)
	}
	g.thumbs.slot <- struct{}{} // another copy being made
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, ok, err := g.Thumb(ctx, it); ok || err == nil {
		t.Fatalf("%v %v", ok, err)
	}
	<-g.thumbs.slot
	if _, err := os.Stat(filepath.Join(g.dir, thumbOf(it, "image/jpeg"))); !os.IsNotExist(err) {
		t.Fatalf("made all the same: %v", err)
	}
}

// Opened again, the gallery keeps its items' copies and removes the
// rest: an item's removed while it was made, an older version's.
func TestSweepThumbs(t *testing.T) {
	g := newGallery(t)
	it, kind, _ := thumbOfSaved(t, g, "wide.jpg", jpegOf(t, 1200, 600), "image/jpeg")
	stale := []string{"aaaaaaaaaaaaaaaaaaaaaaaa.v1.jpg", it.ID + ".v0.jpg", it.ID + ".jpg"}
	for _, name := range stale {
		if err := os.WriteFile(filepath.Join(g.dir, thumbsDir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := NewLocal(g.dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(g.dir, thumbOf(it, kind))); err != nil {
		t.Fatalf("its own copy removed: %v", err)
	}
	for _, name := range stale {
		if _, err := os.Stat(filepath.Join(g.dir, thumbsDir, name)); !os.IsNotExist(err) {
			t.Errorf("%s kept: %v", name, err)
		}
	}
}

// The first to ask gone before the copy was made, another still asking
// has it made all the same: never the first's end.
func TestThumbFirstAskerGone(t *testing.T) {
	g := newGallery(t)
	it, _, err := g.Save(context.Background(), made(t, "wide.jpg", jpegOf(t, 1200, 600), artifact.Image, "image/jpeg"), Meta{})
	if err != nil {
		t.Fatal(err)
	}
	g.thumbs.slot <- struct{}{} // another copy being made
	ctx, cancel := context.WithCancel(context.Background())
	first := make(chan error, 1)
	go func() { _, _, _, err := g.Thumb(ctx, it); first <- err }()
	waitMaking(t, g, it.ID)
	second := make(chan error, 1)
	go func() {
		f, _, ok, err := g.Thumb(context.Background(), it)
		if f != nil {
			closeFile(f)
		}
		if err == nil && !ok {
			err = errors.New(ErrIO, "none")
		}
		second <- err
	}()
	cancel()
	if err := <-first; err == nil {
		t.Fatal("the first, gone, had its copy")
	}
	<-g.thumbs.slot
	if err := <-second; err != nil {
		t.Fatal(err)
	}
}

// waitMaking waits until the copy of id is being made.
func waitMaking(t *testing.T, g *Local, id string) {
	t.Helper()
	eventually.True(t, "never made", func() bool {
		g.thumbs.mu.Lock()
		defer g.thumbs.mu.Unlock()
		_, ok := g.thumbs.making[id]
		return ok
	})
}
