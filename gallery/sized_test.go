// sized_test.go: a picture at another size, or as a WebP
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package gallery

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/artifact"
)

// sizedOfSaved reads the item's copy at size, as a WebP or not: its type
// and shape; "" where it has none (the item's own file is the one).
func sizedOfSaved(t *testing.T, g *Local, it Item, size string, webp bool) (string, image.Config) {
	t.Helper()
	f, kind, ok, err := g.Sized(context.Background(), it, size, webp)
	if err != nil {
		t.Fatalf("%s %v: %v", size, webp, err)
	}
	if !ok {
		return "", image.Config{}
	}
	defer closeFile(f)
	b, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	c, got, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || "image/"+got != kind {
		t.Fatalf("%s %v: %s as %s, %v", size, webp, got, kind, err)
	}
	return kind, c
}

func saved(t *testing.T, g *Local, name string, data []byte, mediaType string) Item {
	t.Helper()
	it, _, err := g.Save(context.Background(), made(t, name, data, artifact.Image, mediaType), Meta{})
	if err != nil {
		t.Fatal(err)
	}
	return it
}

// A picture at a size has its long side that long, in proportion, in its
// own format or as a WebP (15/12, Antonio: a 4K for a site weighs a
// ton); at its own size as a WebP it is only converted. Its own size and
// format, or a size as large as it or larger, is its own file.
func TestSized(t *testing.T) {
	g := newGallery(t)
	wide := saved(t, g, "wide.jpg", jpegOf(t, 2600, 1300), "image/jpeg")
	tall := saved(t, g, "story.jpg", jpegOf(t, 1080, 1920), "image/jpeg")
	tiny := saved(t, g, "tiny.jpg", jpegOf(t, 400, 300), "image/jpeg")
	var b bytes.Buffer
	if err := png.Encode(&b, filled(1000, 500, 0)); err != nil {
		t.Fatal(err)
	}
	clear := saved(t, g, "clear.png", b.Bytes(), "image/png")
	for _, c := range []struct {
		it   Item
		size string
		webp bool
		kind string
		w, h int
	}{
		{wide, "medium", false, "image/jpeg", 1600, 800},
		{wide, "small", true, "image/webp", 800, 400},
		{wide, "large", false, "image/jpeg", 2560, 1280},
		{tiny, "original", true, "image/webp", 400, 300},
		{tall, "medium", false, "image/jpeg", 900, 1600},
		{tall, "large", false, "", 0, 0},
		{tall, "original", false, "", 0, 0},
		{clear, "small", false, "image/png", 800, 400},
	} {
		kind, cfg := sizedOfSaved(t, g, c.it, c.size, c.webp)
		if kind != c.kind || cfg.Width != c.w || cfg.Height != c.h {
			t.Errorf("%s %s %v: %s %dx%d", c.it.Name, c.size, c.webp, kind, cfg.Width, cfg.Height)
		}
	}
}

// A size not known is refused; a GIF (its frames) has no other size; the
// copies go with their item.
func TestSizedRefusedAndRemoved(t *testing.T) {
	g := newGallery(t)
	it := saved(t, g, "wide.jpg", jpegOf(t, 900, 500), "image/jpeg")
	if _, _, _, err := g.Sized(context.Background(), it, "huge", false); !errors.HasCode(err, ErrInput) {
		t.Errorf("huge: %v", err)
	}
	moving := saved(t, g, "moving.gif", gifOf(t, 900, 500), "image/gif")
	if _, _, ok, err := g.Sized(context.Background(), moving, "small", true); ok || err != nil {
		t.Errorf("a GIF: %v %v", ok, err)
	}
	sizedOfSaved(t, g, it, "small", true)
	sizedOfSaved(t, g, it, "small", false)
	copies, _ := filepath.Glob(filepath.Join(g.dir, thumbsDir, it.ID+".s*"))
	if len(copies) != 2 {
		t.Fatalf("copies %v", copies)
	}
	if err := g.Remove(context.Background(), it.ID); err != nil {
		t.Fatal(err)
	}
	for _, c := range copies {
		if _, err := os.Stat(c); !os.IsNotExist(err) {
			t.Errorf("%s outlived its item: %v", c, err)
		}
	}
}

// A sized copy is made apart from the grid's small copies: a large one
// (seconds) never holds them up (audit 15/12: 30 s).
func TestSizedApart(t *testing.T) {
	g := newGallery(t)
	held := make(chan struct{})
	begun := make(chan struct{})
	go func() {
		_ = g.sized.made(context.Background(), "slow", func() error { close(begun); <-held; return nil })
	}()
	defer close(held)
	<-begun
	it := saved(t, g, "wide.jpg", jpegOf(t, 1600, 900), "image/jpeg")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	f, _, ok, err := g.Thumb(ctx, it)
	if err != nil || !ok {
		t.Fatalf("the small copy waited: %v %v", ok, err)
	}
	closeFile(f)
}
