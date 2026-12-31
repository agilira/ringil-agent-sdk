// numbered.go: a page's picture with the numbers of its blanks on it
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"context"
	"image"
	"image/color"
	"image/draw"
	"io"
	"strings"
	"sync"

	"github.com/klippa-app/go-pdfium/requests"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// labels is the face of the numbers: as large as lies between two lines.
var labels = sync.OnceValues(func() (font.Face, error) {
	f, err := opentype.Parse(gobold.TTF)
	if err != nil {
		return nil, err
	}
	return opentype.NewFace(f, &opentype.FaceOptions{Size: 19, DPI: 72, Hinting: font.HintingFull})
})

// labeling: a face draws one text at a time.
var labeling sync.Mutex

var (
	labelInk   = color.RGBA{200, 0, 0, 255}
	labelPaper = color.RGBA{255, 240, 120, 255}
)

// Numbered are the pages of the PDF r numbered in pages, each drawn within
// wide by high pixels, with the number ReadBlanks gives each blank at its
// beginning: on a scan it is all there is to tell them by.
func Numbered(ctx context.Context, r io.ReaderAt, size int64, pages []int, wide, high int) ([]image.Image, error) {
	return with(ctx, r, size, func(s *session) ([]image.Image, error) {
		var out []image.Image
		for _, n := range pages {
			m, err := s.numbered(n, wide, high)
			if err != nil {
				return nil, err
			}
			out = append(out, m)
		}
		return out, nil
	})
}

func (s *session) numbered(n, wide, high int) (m *image.RGBA, err error) {
	face, err := labels()
	if err != nil {
		return nil, err
	}
	err = s.open(n, func(page requests.Page) error {
		l, err := s.layoutOf(page, n)
		if err != nil {
			return err
		}
		if m, err = s.drawnAt(page, wide, high); err != nil {
			return err
		}
		labeling.Lock()
		defer labeling.Unlock()
		x, y := float64(m.Rect.Dx())/l.wide, float64(m.Rect.Dy())/l.high
		var last image.Rectangle
		for i, b := range l.blanks() {
			name, _, _ := strings.Cut(strings.Trim(b.name(n, i), "{}?"), ":")
			last = label(m, face, name, image.Pt(int(b.x0*x), int((l.high-b.y0)*y)), last)
		}
		return nil
	})
	return m, err
}

// label writes text on m, its bottom left at p, or at the right of last, the
// one written before, when it would hide it.
func label(m *image.RGBA, face font.Face, text string, p image.Point, last image.Rectangle) image.Rectangle {
	d := font.Drawer{Dst: m, Src: image.NewUniform(labelInk), Face: face}
	at := image.Rect(0, -18, 4+d.MeasureString(text).Ceil(), 0)
	if at.Add(p).Overlaps(last) {
		p.X = last.Max.X + 2
	}
	at, d.Dot = at.Add(p), fixed.P(p.X+2, p.Y-3)
	draw.Draw(m, at, image.NewUniform(labelPaper), image.Point{}, draw.Src)
	d.DrawString(text)
	return at
}
