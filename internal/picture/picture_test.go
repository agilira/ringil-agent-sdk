// picture_test.go: pictures turned, shrunk, and as a model is shown them
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package picture

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/agilira/go-errors"
	"github.com/gen2brain/webp"

	agent "github.com/agilira/ringil-agent-sdk"
)

// filled is a w x h picture of one colour (transparent: a = 0).
func filled(w, h int, a uint8) *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(m.Pix); i += 4 {
		m.Pix[i], m.Pix[i+1], m.Pix[i+2], m.Pix[i+3] = 200, 100, 50, a
	}
	return m
}

func encoded(t *testing.T, m image.Image, format string) []byte {
	t.Helper()
	var b bytes.Buffer
	var err error
	switch format {
	case "jpeg":
		err = jpeg.Encode(&b, m, nil)
	case "png":
		err = png.Encode(&b, m)
	case "gif":
		err = gif.Encode(&b, m, nil)
	case "webp":
		err = webp.Encode(&b, m, webp.Options{Quality: 80})
	}
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// withOrientation is data, a JPEG, with an EXIF that says orientation o.
func withOrientation(data []byte, o uint16) []byte {
	bo := binary.LittleEndian
	tiff := []byte{'I', 'I', 42, 0}
	tiff = bo.AppendUint32(tiff, 8)
	tiff = bo.AppendUint16(tiff, 1)      // one entry
	tiff = bo.AppendUint16(tiff, 0x0112) // orientation
	tiff = bo.AppendUint16(tiff, 3)      // SHORT
	tiff = bo.AppendUint32(tiff, 1)
	tiff = append(bo.AppendUint16(tiff, o), 0, 0, 0, 0, 0, 0)
	seg := append([]byte("Exif\x00\x00"), tiff...)
	app1 := append([]byte{0xFF, 0xE1}, binary.BigEndian.AppendUint16(nil, uint16(len(seg)+2))...)
	app1 = append(app1, seg...)
	return append(append(append([]byte{}, data[:2]...), app1...), data[2:]...)
}

func sizeOf(t *testing.T, data []byte) (image.Config, string) {
	t.Helper()
	c, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return c, format
}

// Each orientation puts each pixel where the browser shows it.
func TestUpright(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 3)) // marked at its top left
	src.SetNRGBA(0, 0, color.NRGBA{255, 0, 0, 255})
	for o, want := range map[int][2]int{1: {0, 0}, 2: {1, 0}, 3: {1, 2}, 4: {0, 2}, 5: {0, 0}, 6: {2, 0}, 7: {2, 1}, 8: {0, 1}} {
		m := Upright(src, o)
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
	m := Shrink(filled(1000, 10, 255), 480, 4)
	if m.Rect.Dx() != 480 || m.Rect.Dy() != 4 || m.NRGBAAt(100, 2) != (color.NRGBA{200, 100, 50, 255}) {
		t.Fatalf("%v %v", m.Rect, m.NRGBAAt(100, 2))
	}
}

// A transparent pixel's colour darkens nothing: the mean of clear black
// and opaque red is red, half opaque.
func TestShrinkTransparent(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(1, 0, color.NRGBA{255, 0, 0, 255})
	if got := Shrink(src, 1, 1).NRGBAAt(0, 0); got != (color.NRGBA{255, 0, 0, 128}) {
		t.Fatalf("%v", got)
	}
}

// Fit keeps the proportions, never enlarges, and is exact at the bound.
func TestFit(t *testing.T) {
	for _, c := range []struct{ w, h, side, ww, wh int }{
		{4000, 3000, 1600, 1600, 1200},
		{3000, 4000, 1600, 1200, 1600},
		{1600, 900, 1600, 1600, 900}, // at the bound: as it is
		{800, 600, 1600, 800, 600},   // smaller: never enlarged
		{5000, 2, 1600, 1600, 1},     // a line stays one pixel high
	} {
		got := Fit(filled(c.w, c.h, 255), c.side)
		if got.Rect.Dx() != c.ww || got.Rect.Dy() != c.wh {
			t.Errorf("%+v: %v", c, got.Rect)
		}
	}
}

// A picture already within the bounds keeps its size and its kind's
// format (a PNG stays one: a screenshot's text sharp), written again.
func TestForModelKeepsItsSize(t *testing.T) {
	for _, c := range []struct {
		format, mime, out string
		w, h              int
	}{
		{"jpeg", "image/jpeg", "jpeg", 1600, 900},
		{"png", "image/png", "png", 800, 800},
		{"webp", "image/jpeg", "jpeg", 1200, 1600},
	} {
		got, mime, err := ForModel(encoded(t, filled(c.w, c.h, 255), c.format))
		if err != nil || mime != c.mime {
			t.Fatalf("%s: %q %v", c.format, mime, err)
		}
		if size, f := sizeOf(t, got); size.Width != c.w || size.Height != c.h || f != c.out {
			t.Errorf("%s: %dx%d %s", c.format, size.Width, size.Height, f)
		}
	}
}

// What a file says besides its pixels never goes on: a phone's EXIF and
// GPS, a comment, a second picture after its end, a PNG's text (audit
// 21/12: each kept by a check of what a file carries; now none is
// kept, as each picture is written again).
func TestForModelDropsWhatTheFileSays(t *testing.T) {
	jpg := encoded(t, filled(400, 300, 255), "jpeg")
	pngData := encoded(t, filled(400, 300, 255), "png")
	for name, data := range map[string][]byte{
		"exif":    withSegment(jpg, 0xE1, []byte("Exif\x00\x00GPS 45N")),
		"comment": withSegment(jpg, 0xFE, []byte("GPS 45N comment")),
		"trailer": append(append([]byte{}, jpg...), withSegment(jpg, 0xE1, []byte("Exif\x00\x00GPS 45N"))...),
		"ztxt":    withChunk(pngData, "zTXt", []byte("Raw profile type exif\x00\x00GPS 45N")),
		"text":    withChunk(pngData, "tEXt", []byte("Comment\x00GPS 45N")),
	} {
		got, _, err := ForModel(data)
		if err != nil || bytes.Contains(got, []byte("GPS 45N")) || bytes.Contains(got, []byte("Exif")) {
			t.Errorf("%s: kept (%v)", name, err)
		}
	}
}

// withSegment is data, a JPEG, with a segment of marker after its start.
func withSegment(data []byte, marker byte, body []byte) []byte {
	seg := append([]byte{0xFF, marker}, binary.BigEndian.AppendUint16(nil, uint16(len(body)+2))...)
	seg = append(seg, body...)
	return append(append(append([]byte{}, data[:2]...), seg...), data[2:]...)
}

// withChunk is data, a PNG, with a chunk of name after its header.
func withChunk(data []byte, name string, body []byte) []byte {
	c := binary.BigEndian.AppendUint32(nil, uint32(len(body)))
	c = append(append(c, name...), body...)
	c = binary.BigEndian.AppendUint32(c, crc32.ChecksumIEEE(c[4:]))
	at := 8 + 25 // the signature, then IHDR whole
	return append(append(append([]byte{}, data[:at]...), c...), data[at:]...)
}

// A picture past ModelPixels is refused before it is decoded, said too
// large (audit 21/12: a PNG of 261 KB said 8192 x 8192 and took 400
// MB); one within MaxPixels, the gallery's bound, all the same.
func TestForModelRefusesTooManyPixels(t *testing.T) {
	huge := encoded(t, filled(1, 1, 255), "png")
	binary.BigEndian.PutUint32(huge[16:], 8192)
	binary.BigEndian.PutUint32(huge[20:], 8192)
	binary.BigEndian.PutUint32(huge[29:], crc32.ChecksumIEEE(huge[12:29])) // its header whole, as a real one
	if c, _, err := image.DecodeConfig(bytes.NewReader(huge)); err != nil || !Bounded(c) {
		t.Fatalf("not a header within MaxPixels: %+v %v", c, err)
	}
	if _, _, err := ForModel(huge); !errors.HasCode(err, ErrTooLarge) || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("%v", err)
	}
}

// A GIF is shown by its first frame, written again: its other frames
// are neither checked nor taken by every model.
func TestForModelGIF(t *testing.T) {
	got, mime, err := ForModel(encoded(t, filled(300, 200, 255), "gif"))
	if err != nil || mime != "image/jpeg" {
		t.Fatalf("%q %v", mime, err)
	}
	if c, f := sizeOf(t, got); c.Width != 300 || f != "jpeg" {
		t.Fatalf("%d %s", c.Width, f)
	}
}

// A phone's photo is shrunk to ModelSide on its long side: a PNG as a
// PNG, the others as a JPEG.
func TestForModelShrinks(t *testing.T) {
	for format, want := range map[string]string{"jpeg": "jpeg", "png": "png", "webp": "jpeg", "gif": "jpeg"} {
		got, mime, err := ForModel(encoded(t, filled(2000, 1500, 255), format))
		if err != nil || mime != "image/"+want {
			t.Fatalf("%s: %q %v", format, mime, err)
		}
		if c, f := sizeOf(t, got); c.Width != ModelSide || c.Height != 1200 || f != want {
			t.Errorf("%s: %dx%d %s", format, c.Width, c.Height, f)
		}
		if err := agent.CheckImage(mime, got); err != nil {
			t.Errorf("%s: a model would refuse it: %v", format, err)
		}
	}
}

// A photo stored on its side is shown upright, even small enough to be
// taken as it is: the model has no EXIF to turn it.
func TestForModelUpright(t *testing.T) {
	data := withOrientation(encoded(t, filled(400, 300, 255), "jpeg"), 6)
	got, mime, err := ForModel(data)
	if err != nil || mime != "image/jpeg" {
		t.Fatalf("%q %v", mime, err)
	}
	if c, _ := sizeOf(t, got); c.Width != 300 || c.Height != 400 {
		t.Fatalf("%dx%d: not turned upright", c.Width, c.Height)
	}
	big := withOrientation(encoded(t, filled(4000, 3000, 255), "jpeg"), 8)
	got, _, err = ForModel(big)
	if c, _ := sizeOf(t, got); err != nil || c.Width != 1200 || c.Height != ModelSide {
		t.Fatalf("%dx%d %v", c.Width, c.Height, err)
	}
}

// A transparent picture keeps its transparency, a PNG.
func TestForModelTransparent(t *testing.T) {
	got, mime, err := ForModel(encoded(t, filled(3200, 1600, 128), "png"))
	if err != nil || mime != "image/png" {
		t.Fatalf("%q %v", mime, err)
	}
	m, err := png.Decode(bytes.NewReader(got))
	if err != nil || m.Bounds().Dx() != ModelSide {
		t.Fatalf("%v %v", m.Bounds(), err)
	}
	if _, _, _, a := m.At(10, 10).RGBA(); a == 0xffff {
		t.Fatal("its transparency was lost")
	}
}

// noise is a side x side picture of random pixels, never opaque: a PNG
// that does not compress.
func noise(side int) *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, side, side))
	r := rand.New(rand.NewPCG(1, 2))
	for i := range m.Pix {
		m.Pix[i] = byte(r.Uint32())
	}
	m.Pix[3] = 0
	return m
}

// A transparent picture whose PNG is past MaxImageBytes (noise) becomes
// a JPEG on white, which a model takes.
func TestForModelTransparentTooLarge(t *testing.T) {
	m := noise(ModelSide)
	if b := encoded(t, m, "png"); len(b) <= agent.MaxImageBytes {
		t.Skipf("the noise compressed to %d bytes", len(b))
	}
	got, mime, err := encodeLimit(m, sharpBytes, agent.MaxImageBytes, ModelSide)
	if err != nil || mime != "image/jpeg" || len(got) > agent.MaxImageBytes {
		t.Fatalf("%q %d %v", mime, len(got), err)
	}
	if j, err := jpeg.Decode(bytes.NewReader(got)); err != nil || !white(j.At(0, 0)) {
		t.Fatalf("a clear pixel is not white: %v", err)
	}
}

// white says c is near white.
func white(c color.Color) bool {
	r, g, b, _ := c.RGBA()
	return r>>8 >= 0xf0 && g>>8 >= 0xf0 && b>>8 >= 0xf0
}

// A page's picture goes up again at each call of its chat: past
// sharpBytes it is a JPEG; an image to edit keeps all it has.
func TestAHeavyPNGIsShownLight(t *testing.T) {
	m := noise(600)
	for i := 3; i < len(m.Pix); i += 4 {
		m.Pix[i] = 255
	}
	heavy := encoded(t, m, "png")
	for name, x := range map[string]struct {
		show func() ([]byte, string, error)
		mime string
		most int
	}{
		"Shown":       {func() ([]byte, string, error) { return Shown(m, m.Rect) }, "image/jpeg", len(heavy) / 2},
		"ForModel":    {func() ([]byte, string, error) { return ForModel(heavy) }, "image/jpeg", len(heavy) / 2},
		"ForEdit":     {func() ([]byte, string, error) { return ForEdit(heavy) }, "image/png", len(heavy)},
		"a light one": {func() ([]byte, string, error) { return Shown(filled(600, 600, 255), image.Rect(0, 0, 600, 600)) }, "image/png", len(heavy) / 2},
	} {
		if got, mime, err := x.show(); err != nil || mime != x.mime || len(got) > x.most {
			t.Errorf("%s: %q, %d bytes of %d, %v", name, mime, len(got), len(heavy), err)
		}
	}
}

// A heavy picture with clear pixels stays a PNG: laid on white, a white
// logo was gone (audit 28/12).
func TestAClearPictureKeepsItsGround(t *testing.T) {
	m := noise(400)
	for i := range m.Pix {
		if i%4 != 3 {
			m.Pix[i] = 255
		}
	}
	data := encoded(t, m, "png")
	if len(data) <= sharpBytes/2 {
		t.Fatalf("a light one: %d bytes", len(data))
	}
	big := noise(600)
	for _, d := range [][]byte{data, encoded(t, big, "png")} {
		if _, mime, err := ForModel(d); err != nil || mime != "image/png" {
			t.Errorf("%d bytes: %q %v", len(d), mime, err)
		}
	}
}

// What is not a picture, or is damaged, is refused as
// ErrInput.
func TestForModelRefused(t *testing.T) {
	cut := encoded(t, filled(4000, 3000, 255), "jpeg")
	cut = cut[:len(cut)/2]
	smallCut := encoded(t, filled(400, 300, 255), "jpeg") // small enough to be kept as it is
	smallCut = smallCut[:len(smallCut)/3]
	for name, data := range map[string][]byte{"text": []byte("hello"), "cut": cut, "small cut": smallCut, "empty": nil} {
		if _, _, err := ForModel(data); !errors.HasCode(err, ErrInput) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// An image made at 2K, a PNG past MaxImageBytes, is started from at its
// size, a JPEG within the bound; a larger one at EditSide.
func TestForEdit(t *testing.T) {
	m := noise(2048)
	for i := 3; i < len(m.Pix); i += 4 {
		m.Pix[i] = 255 // opaque, as a photo made
	}
	made := encoded(t, m, "png")
	if len(made) <= agent.MaxImageBytes {
		t.Skipf("the noise compressed to %d bytes", len(made))
	}
	got, mime, err := ForEdit(made)
	if err != nil || mime != "image/jpeg" || agent.CheckImage(mime, got) != nil {
		t.Fatalf("%q %d %v", mime, len(got), err)
	}
	if c, _ := sizeOf(t, got); c.Width != 2048 {
		t.Fatalf("%d: not at its size", c.Width)
	}
}

// One larger than EditSide is started from at EditSide, in its shape.
func TestForEditShrinks(t *testing.T) {
	big, _, err := ForEdit(encoded(t, filled(6000, 3000, 255), "jpeg"))
	if c, _ := sizeOf(t, big); err != nil || c.Width != EditSide || c.Height != 2048 {
		t.Fatalf("%dx%d %v", c.Width, c.Height, err)
	}
}

// Regression: JPEG encoding steps down quality to stay within limit and
// returns ErrEncode if even quality 45 cannot fit.
func TestEncodeJPEGRespectsLimit(t *testing.T) {
	m := noise(256)
	for i := 3; i < len(m.Pix); i += 4 {
		m.Pix[i] = 255
	}
	var hi, lo bytes.Buffer
	if err := jpeg.Encode(&hi, m, &jpeg.Options{Quality: Quality}); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&lo, m, &jpeg.Options{Quality: 45}); err != nil {
		t.Fatal(err)
	}
	limit := (hi.Len() + lo.Len()) / 2
	got, err := encodeJPEG(m, limit)
	if err != nil || len(got) > limit {
		t.Fatalf("expected JPEG <= %d bytes, got %d (%v)", limit, len(got), err)
	}
	if _, err := encodeJPEG(m, 10); !errors.HasCode(err, ErrEncode) {
		t.Fatalf("expected ErrEncode for tiny limit, got %v", err)
	}
}

// Regression: a valid high-entropy image whose JPEG exceeds limit even at
// quality 45 falls back to fallbackSide instead of failing with ErrEncode.
func TestForEditHighEntropy4K(t *testing.T) {
	const fallbackSide = 200
	m := noise(512)
	for i := 3; i < len(m.Pix); i += 4 {
		m.Pix[i] = 255
	}
	big, small := lowestJPEG(t, m), lowestJPEG(t, Fit(m, fallbackSide))
	if big <= small {
		t.Fatalf("expected full image Q45 (%d) > shrunk Q45 (%d)", big, small)
	}
	limit := (big + small) / 2
	got, mime, err := encodeLimit(m, 0, limit, fallbackSide)
	if err != nil || mime != "image/jpeg" || len(got) > limit {
		t.Fatalf("expected fallback JPEG <= %d bytes, got mime=%q len=%d err=%v", limit, mime, len(got), err)
	}
	if err := agent.CheckImage(mime, got); err != nil {
		t.Fatalf("model would refuse fallback JPEG: %v", err)
	}
	if c, _ := sizeOf(t, got); c.Width != fallbackSide || c.Height != fallbackSide {
		t.Fatalf("expected %dx%d fallback, got %dx%d", fallbackSide, fallbackSide, c.Width, c.Height)
	}
}

// lowestJPEG is m's size as a JPEG at the lowest quality encodeJPEG tries.
func lowestJPEG(t *testing.T, m *image.NRGBA) int {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, m, &jpeg.Options{Quality: 45}); err != nil {
		t.Fatal(err)
	}
	return b.Len()
}
