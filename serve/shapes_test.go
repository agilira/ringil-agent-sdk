// shapes_test.go: the media artifacts' shapes
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/agilira/ringil-agent-sdk/artifact"
)

// writePNG writes a w x h PNG at p.
func writePNG(t *testing.T, p string, w, h int) {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A shape is read once per version: the file changed, read again; none
// for a file gone; the cache started over past maxShapes.
func TestShapeCache(t *testing.T) {
	p := filepath.Join(realTemp(t), "a.png")
	writePNG(t, p, 30, 20)
	a := artifact.Artifact{ID: "a", Path: p, Kind: artifact.Image, MediaType: "image/png"}
	var c shapeCache
	if got := c.of(a, "v1"); got.Width != 30 || got.Height != 20 {
		t.Fatalf("%+v", got)
	}
	writePNG(t, p, 40, 10)
	if got := c.of(a, "v1"); got.Width != 30 {
		t.Fatalf("read again at the same version: %+v", got)
	}
	if got := c.of(a, "v2"); got.Width != 40 {
		t.Fatalf("not read again at a new version: %+v", got)
	}
	if got := c.of(a, ""); got != (artifact.Shape{}) {
		t.Fatalf("a file gone: %+v", got)
	}
	for i := range maxShapes {
		c.of(artifact.Artifact{ID: strconv.Itoa(i), Path: p, Kind: artifact.Image, MediaType: "image/png"}, "v")
	}
	if len(c.kept) > maxShapes {
		t.Fatalf("%d kept", len(c.kept))
	}
	var pages shapeCache
	pages.of(artifact.Artifact{ID: "p", Path: p, Kind: artifact.HTML}, "v")
	if len(pages.kept) != 0 {
		t.Fatal("a page kept")
	}
}

// realTemp is a temporary directory at its real path (macOS: /var is a
// link; Windows: a short name): an artifact opens only there.
func realTemp(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// A document's look is read once per version too (14/12); a picture has
// none, and is never kept.
func TestLookCache(t *testing.T) {
	dir := realTemp(t)
	p := filepath.Join(dir, "a.md")
	if err := os.WriteFile(p, []byte("# Uno\nriga"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := artifact.Artifact{ID: "a", Path: p, Kind: artifact.Markdown}
	var c lookCache
	if got := c.of(a, "v1", ""); got.Heading != "Uno" {
		t.Fatalf("%+v", got)
	}
	if err := os.WriteFile(p, []byte("# Due"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := c.of(a, "v1", ""); got.Heading != "Uno" {
		t.Fatalf("read again at the same version: %+v", got)
	}
	if got := c.of(a, "v2", ""); got.Heading != "Due" {
		t.Fatalf("not read again at a new version: %+v", got)
	}
	png := filepath.Join(dir, "b.png")
	writePNG(t, png, 2, 2)
	c.of(artifact.Artifact{ID: "b", Path: png, Kind: artifact.Image}, "v", "")
	if len(c.kept) != 2 {
		t.Fatalf("kept %d: a picture kept", len(c.kept))
	}
}

// A page's look reads the stylesheet beside it, as it is shown (audit
// 14/12: the Café's CSS was a file of its own, its card white); never one
// out of its folder.
func TestLookOfAPageWithItsStyles(t *testing.T) {
	dir := realTemp(t)
	sub := filepath.Join(dir, "site")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(p, s string) {
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(sub, "index.html"), `<link rel="stylesheet" href="styles.css"><link rel="stylesheet" href="../out.css">`)
	write(filepath.Join(sub, "styles.css"), `body{background:#0a0a0a;color:#f0e6d2}`)
	write(filepath.Join(dir, "out.css"), `body{background:#ff0000}`)
	var c lookCache
	got := c.of(artifact.Artifact{ID: "p", Path: filepath.Join(sub, "index.html"), Kind: artifact.HTML}, "v", "")
	if got.Paper != "#0a0a0a" || got.Ink != "#f0e6d2" {
		t.Errorf("%+v", got)
	}
}
