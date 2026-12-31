// remake.go: a picture at the size, the shape and in the format asked for
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package picture

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"math"

	"github.com/agilira/go-errors"
	"github.com/gen2brain/webp"
	"golang.org/x/image/draw"
)

// Remake is how a picture is made again. The zero value keeps its size.
type Remake struct {
	// Format is jpeg, png or webp.
	Format string
	// Turn is how many quarters it is turned clockwise, once upright.
	Turn int
	// Area is the part kept, once turned.
	Area Area
	// Ratio, width over height, cuts it to that shape around its centre;
	// zero keeps its own.
	Ratio float64
	// Width and Height bound it, never enlarged; zero for no bound.
	Width, Height int
	// Bytes is the most it may weigh, a JPEG or a WebP losing quality for
	// it; zero for no bound.
	Bytes int
}

// ErrHeavy: a picture cannot weigh so little at its size.
const ErrHeavy errors.ErrorCode = "PICTURE_HEAVY"

// Again is data made again as r says, upright, with its size. What the file
// says besides its pixels (where a photo was taken) is left out.
func (r Remake) Again(data []byte) ([]byte, image.Point, error) {
	c, format, err := image.DecodeConfig(bytes.NewReader(data))
	switch {
	case err != nil || !knownFormats[format]:
		return nil, image.Point{}, errors.New(ErrInput, "not a picture read here")
	case !forModel(c):
		return nil, image.Point{}, errors.New(ErrTooLarge, "the picture is too large to read")
	}
	slot <- struct{}{}
	defer release(c)
	m, _, err := image.Decode(bytes.NewReader(data))
	if err != nil || m.Bounds().Empty() {
		return nil, image.Point{}, errors.New(ErrInput, "the picture is damaged")
	}
	return r.Of(Upright(NRGBA(m), Orientation(data, format)))
}

// Of is m, a picture upright, made again as r says, with its size.
func (r Remake) Of(m *image.NRGBA) ([]byte, image.Point, error) {
	m = Turned(m, r.Turn)
	m = r.scaled(m, r.cut(r.Area.of(m.Rect)))
	data, err := r.encoded(m)
	return data, m.Rect.Size(), err
}

// Same: r asks nothing of the picture data but what it is already, of that size
// and format.
func (r Remake) Same(data []byte, size image.Point) bool {
	c, format, err := image.DecodeConfig(bytes.NewReader(data))
	return err == nil && format == r.Format && image.Pt(c.Width, c.Height) == size && r.Turn&3 == 0 && r.Area == (Area{})
}

// Turned is m turned clockwise by so many quarters.
func Turned(m *image.NRGBA, quarters int) *image.NRGBA {
	return Upright(m, [4]int{0, 6, 3, 8}[quarters&3])
}

// Area is a part of a picture, in hundredths of its sides from the top left;
// the zero value is all of it.
type Area struct{ Left, Top, Width, Height float64 }

// of is the part of b, never empty.
func (a Area) of(b image.Rectangle) image.Rectangle {
	if a == (Area{}) {
		return b
	}
	at := func(side int, percent float64) int { return int(math.Round(float64(side) * percent / 100)) }
	x, y := min(at(b.Dx(), a.Left), b.Dx()-1), min(at(b.Dy(), a.Top), b.Dy()-1)
	return image.Rect(x, y, max(x+1, min(b.Dx(), at(b.Dx(), a.Left+a.Width))), max(y+1, min(b.Dy(), at(b.Dy(), a.Top+a.Height))))
}

// cut is the part of b of the shape asked for, around its centre.
func (r Remake) cut(b image.Rectangle) image.Rectangle {
	if r.Ratio <= 0 {
		return b
	}
	w, h := b.Dx(), b.Dy()
	if wide := int(math.Round(float64(h) * r.Ratio)); wide <= w {
		w = max(1, wide)
	} else {
		h = min(h, max(1, int(math.Round(float64(w)/r.Ratio))))
	}
	at := b.Min.Add(image.Pt((b.Dx()-w)/2, (b.Dy()-h)/2))
	return image.Rectangle{Min: at, Max: at.Add(image.Pt(w, h))}
}

// scaled is the part of m within the bounds.
func (r Remake) scaled(m *image.NRGBA, part image.Rectangle) *image.NRGBA {
	by := 1.0
	if r.Width > 0 {
		by = min(by, float64(r.Width)/float64(part.Dx()))
	}
	if r.Height > 0 {
		by = min(by, float64(r.Height)/float64(part.Dy()))
	}
	if by == 1 && part == m.Rect {
		return m
	}
	side := func(n int) int { return max(1, int(math.Round(float64(n)*by))) }
	out := image.NewNRGBA(image.Rect(0, 0, side(part.Dx()), side(part.Dy())))
	if by == 1 {
		draw.Draw(out, out.Rect, m, part.Min, draw.Src)
	} else {
		draw.CatmullRom.Scale(out, out.Rect, m, part, draw.Src, nil)
	}
	return out
}

func (r Remake) encoded(m *image.NRGBA) ([]byte, error) {
	if r.Format == "jpeg" && !m.Opaque() {
		m = onWhite(m)
	}
	for _, q := range []int{Quality, 75, 65, 55, 45} {
		data, err := encodeIn(m, r.Format, q)
		if err != nil {
			return nil, errors.Wrap(err, ErrEncode, "cannot write the picture")
		}
		if r.Bytes <= 0 || len(data) <= r.Bytes {
			return data, nil
		}
		if r.Format == "png" {
			break
		}
	}
	return nil, errors.New(ErrHeavy, "the picture weighs more than that at this size")
}

func encodeIn(m *image.NRGBA, format string, quality int) ([]byte, error) {
	var b bytes.Buffer
	var err error
	switch format {
	case "jpeg":
		err = jpeg.Encode(&b, m, &jpeg.Options{Quality: quality})
	case "webp":
		err = webp.Encode(&b, m, webp.Options{Quality: quality, Method: webp.DefaultMethod})
	default:
		err = png.Encode(&b, m)
	}
	return b.Bytes(), err
}
