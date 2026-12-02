// opaque_internal_test.go: which PNGs are looked at, and how far
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func encode(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// Only a PNG that can see through is decoded (audit 02/12: every PNG of
// the history was decoded at each turn), and never a huge one.
func TestWhichPNGsAreLookedAt(t *testing.T) {
	opaque := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for i := range opaque.Pix {
		opaque.Pix[i] = 255
	}
	pal := image.NewPaletted(image.Rect(0, 0, 2, 2), color.Palette{color.NRGBA{}, color.NRGBA{A: 255}})
	alpha := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for data, want := range map[string]bool{
		string(encode(t, opaque)): false,
		string(encode(t, pal)):    true, // a palette with a clear colour: tRNS
		string(encode(t, alpha)):  true,
		"not a png":               false,
		"\x89PNG\r\n\x1a\n\x00":   false,
	} {
		if got := mayBeSeeThrough([]byte(data)); got != want {
			t.Errorf("%q...: %v", data[:min(len(data), 12)], got)
		}
	}
	huge := image.NewNRGBA(image.Rect(0, 0, 4000, 2500)) // 10 Mpx, clear
	if flatten(encode(t, huge)) != nil {
		t.Fatal("a huge image was drawn")
	}
}
