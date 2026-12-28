// Package picture decodes, turns and shrinks pictures: the gallery's
// copies and the pictures a model is shown (21/12, Antonio: a picture
// from outside, a phone's 4000 pixels, is shown at 1600, as the gallery
// makes its medium size; never enlarged), without what the file says
// besides its pixels.
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package picture

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif" // the pictures read: a GIF's first frame
	"image/jpeg"
	"image/png"
	"runtime/debug"

	"github.com/agilira/go-errors"
	_ "github.com/gen2brain/webp" // a WebP read

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
)

// Error codes.
const (
	// ErrInput: not a picture read here, or damaged.
	ErrInput errors.ErrorCode = "PICTURE_INPUT"
	// ErrTooLarge: a picture past what is decoded (ModelPixels).
	ErrTooLarge errors.ErrorCode = "PICTURE_TOO_LARGE"
	// ErrEncode: the picture could not be written again.
	ErrEncode errors.ErrorCode = "PICTURE_ENCODE"
)

const (
	// MaxPixels bounds a picture decoded: past it (a hundred megapixels,
	// a bomb) it is not read.
	MaxPixels = 64 << 20
	// ModelPixels bounds a picture decoded to be shown to a model: a
	// phone's 48 megapixels are read, never a bomb of a few kilobytes
	// that takes a gigabyte (audit 21/12: a PNG of 261 KB said 8192 x
	// 8192 and took 400 MB).
	ModelPixels = 50 << 20
	// ModelSide is the long side, in pixels, of a picture shown to a
	// model: the gallery's medium size, more than a model looks at.
	ModelSide = 1600
	// EditSide is the long side of a picture an image model starts from
	// (Antonio 20/12: at the model's largest, never more): 4K, the
	// largest it makes.
	EditSide = 4096
	// Quality is a JPEG's made here.
	Quality = 85
	// sharpBytes is the most a PNG shown to a model takes, else it is a
	// JPEG: a chat's pictures go up again at each call, and a page's four
	// of 3 MB made each step last 17 seconds on a home line (28/12).
	sharpBytes = 256 << 10
)

// slot lets one picture be decoded for a model at a time: each takes up
// to some 300 MB at ModelPixels, and a context's save or the agent's
// looks may ask several at once.
var slot = make(chan struct{}, 1)

// Bounded says whether a picture of c's size is one decoded here.
func Bounded(c image.Config) bool {
	return c.Width > 0 && c.Height > 0 && int64(c.Width)*int64(c.Height) <= MaxPixels
}

// Orientation is the EXIF orientation of a picture's head (1 to 8; 0
// for none, and for all but a JPEG).
func Orientation(head []byte, format string) int {
	if format != "jpeg" {
		return 0
	}
	return artifact.JPEGOrientation(head)
}

// ForModel is data as a model is shown it: within ModelSide on its long
// side (never enlarged) and MaxImageBytes, upright, and its media type.
// It is decoded whole (a damaged picture refused by a model would stay
// in the chat) and always written again: what a file carries besides its
// pixels (a phone's EXIF and where it was taken, a comment, a second
// picture after its end: audit 21/12) never goes to a model's provider.
// A PNG within sharpBytes stays one, its text sharp; a GIF is its first frame.
func ForModel(data []byte) ([]byte, string, error) { return within(data, ModelSide, sharpBytes) }

// ForEdit is data as an image model starts from it: as ForModel, within
// EditSide (21/12: a 2K image made here, a PNG of 12 MB, was refused as
// past MaxImageBytes, and the agent made another instead of the edit).
func ForEdit(data []byte) ([]byte, string, error) {
	return within(data, EditSide, agent.MaxImageBytes)
}

// Shown is the part cut of a picture made here, as a model is shown it: a
// PNG within sharpBytes, its text sharp, else a JPEG.
func Shown(m image.Image, cut image.Rectangle) ([]byte, string, error) {
	cut = cut.Intersect(m.Bounds())
	if cut.Empty() {
		return nil, "", errors.New(ErrInput, "no such part of the picture")
	}
	part := image.NewNRGBA(image.Rect(0, 0, cut.Dx(), cut.Dy()))
	draw.Draw(part, part.Rect, m, cut.Min, draw.Src)
	return encodeLimit(Fit(part, ModelSide), sharpBytes, agent.MaxImageBytes, ModelSide)
}

// knownFormats are the image formats decoded and re-encoded here.
var knownFormats = map[string]bool{"jpeg": true, "png": true, "gif": true, "webp": true}

// within is data within side on its long side, as ForModel says, a PNG
// within sharp bytes.
func within(data []byte, side, sharp int) ([]byte, string, error) {
	c, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || !knownFormats[format] {
		if err != nil {
			return nil, "", errors.Wrap(err, ErrInput, "not a picture read here")
		}
		return nil, "", errors.New(ErrInput, "not a picture read here")
	}
	if !forModel(c) {
		return nil, "", errors.New(ErrTooLarge, "the picture is too large to read")
	}
	slot <- struct{}{}
	defer release(c)
	m, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", errors.Wrap(err, ErrInput, "the picture is damaged")
	}
	if m.Bounds().Empty() {
		return nil, "", errors.New(ErrInput, "the picture is damaged")
	}
	shown := Upright(Fit(NRGBA(m), side), Orientation(data, format))
	if format != "png" && shown.Opaque() {
		sharp = 0
	}
	return encodeLimit(shown, sharp, agent.MaxImageBytes, ModelSide)
}

// release frees the slot of a picture of c's size decoded; a large one's
// memory given back first (audit 21/12: the next decodes, one after the
// other, stacked to 537 MB before a collection).
func release(c image.Config) {
	if int64(c.Width)*int64(c.Height) > largePixels {
		debug.FreeOSMemory()
	}
	<-slot
}

// largePixels is the size past which a picture's memory is given back.
const largePixels = 16 << 20

// forModel says whether a picture of c's size is decoded for a model.
func forModel(c image.Config) bool {
	return c.Width > 0 && c.Height > 0 && int64(c.Width)*int64(c.Height) <= ModelPixels
}

// Fit is src shrunk for its long side to be side at most; src where it
// is already.
func Fit(src *image.NRGBA, side int) *image.NRGBA {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	long := max(w, h)
	if long <= side {
		return src
	}
	return Shrink(src, max(1, int(int64(w)*int64(side)/int64(long))), max(1, int(int64(h)*int64(side)/int64(long))))
}

// encodeLimit is m as a PNG of at most sharp bytes (0 none), else as a
// JPEG within limit; and its media type. One with clear pixels is a PNG up to
// limit: laid on white, a white logo is gone.
func encodeLimit(m *image.NRGBA, sharp, limit, fallbackSide int) ([]byte, string, error) {
	if !m.Opaque() {
		sharp = limit
	}
	if sharp > 0 {
		var b bytes.Buffer
		if err := png.Encode(&b, m); err != nil {
			return nil, "", errors.Wrap(err, ErrEncode, "cannot write the picture")
		}
		if b.Len() <= sharp {
			return b.Bytes(), "image/png", nil
		}
	}
	if !m.Opaque() {
		m = onWhite(m)
	}
	data, err := encodeJPEG(m, limit)
	if errors.HasCode(err, ErrEncode) && max(m.Rect.Dx(), m.Rect.Dy()) > fallbackSide {
		data, err = encodeJPEG(Fit(m, fallbackSide), limit)
	}
	if err != nil {
		return nil, "", err
	}
	return data, "image/jpeg", nil
}

// encodeJPEG encodes m as JPEG within limit bytes by stepping down quality.
func encodeJPEG(m *image.NRGBA, limit int) ([]byte, error) {
	for _, q := range []int{Quality, 75, 60, 45} {
		var b bytes.Buffer
		if err := jpeg.Encode(&b, m, &jpeg.Options{Quality: q}); err != nil {
			return nil, errors.Wrap(err, ErrEncode, "cannot write the picture")
		}
		if b.Len() <= limit {
			return b.Bytes(), nil
		}
	}
	return nil, errors.New(ErrEncode, "the picture is too large even as JPEG")
}

// onWhite is m laid on white, opaque.
func onWhite(m *image.NRGBA) *image.NRGBA {
	out := image.NewNRGBA(m.Rect)
	draw.Draw(out, out.Rect, image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(out, out.Rect, m, m.Rect.Min, draw.Over)
	return out
}

// NRGBA is m as NRGBA pixels, from (0, 0): m itself when it is (never a
// second copy of a large picture).
func NRGBA(m image.Image) *image.NRGBA {
	if n, ok := m.(*image.NRGBA); ok && n.Rect.Min == (image.Point{}) {
		return n
	}
	b := m.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), m, b.Min, draw.Src)
	return out
}

// Upright is src turned and mirrored as EXIF orientation o says (1 or
// unknown: as it is).
func Upright(src *image.NRGBA, o int) *image.NRGBA {
	if o < 2 || o > 8 {
		return src
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	dst := image.NewNRGBA(image.Rect(0, 0, dw, dh))
	for y := range h {
		for x := range w {
			dx, dy := placed(o, x, y, w, h)
			copy(dst.Pix[dst.PixOffset(dx, dy):dst.PixOffset(dx, dy)+4], src.Pix[src.PixOffset(x, y):])
		}
	}
	return dst
}

// placed is where pixel (x, y) of a w x h picture goes for orientation
// o (2 to 8): mirrored, turned half, mirrored upside down, transposed,
// turned a quarter clockwise, transversed, turned a quarter back.
func placed(o, x, y, w, h int) (int, int) {
	to := [9][2]int{
		2: {w - 1 - x, y}, 3: {w - 1 - x, h - 1 - y}, 4: {x, h - 1 - y},
		5: {y, x}, 6: {h - 1 - y, x}, 7: {h - 1 - y, w - 1 - x}, 8: {y, w - 1 - x},
	}[o]
	return to[0], to[1]
}

// Shrink is src width x height: each pixel the mean of those it covers
// (a box filter: sharp enough to shrink, no moiré from skipping pixels).
func Shrink(src *image.NRGBA, width, height int) *image.NRGBA {
	b := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		y0, y1 := y*b.Dy()/height, max((y+1)*b.Dy()/height, y*b.Dy()/height+1)
		for x := range width {
			x0, x1 := x*b.Dx()/width, max((x+1)*b.Dx()/width, x*b.Dx()/width+1)
			copy(dst.Pix[dst.PixOffset(x, y):], mean(src, x0, y0, x1, y1))
		}
	}
	return dst
}

// mean is the mean colour of src's pixels in [x0,x1) x [y0,y1), rounded:
// each colour weighed by its opacity (a transparent pixel's colour, most
// often black, never darkens an edge: audit 11/12).
func mean(src *image.NRGBA, x0, y0, x1, y1 int) []byte {
	var r, g, b, a int64
	for y := y0; y < y1; y++ {
		row := src.Pix[src.PixOffset(x0, y):src.PixOffset(x1, y)]
		for i := 0; i < len(row); i += 4 {
			al := int64(row[i+3])
			r += int64(row[i]) * al
			g += int64(row[i+1]) * al
			b += int64(row[i+2]) * al
			a += al
		}
	}
	if a == 0 {
		return []byte{0, 0, 0, 0}
	}
	n := int64(x1-x0) * int64(y1-y0)
	return []byte{byte((r + a/2) / a), byte((g + a/2) / a), byte((b + a/2) / a), byte((a + n/2) / n)} // #nosec G115 -- a mean of bytes is a byte
}
