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
