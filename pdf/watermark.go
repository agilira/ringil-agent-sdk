// watermark.go: a large faint text across a page
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"cmp"
	"math"
	"strings"

	"github.com/agilira/go-errors"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/structs"
)

// faint is the color of a watermark: what is under it is read as before.
var faint = structs.FPDF_COLOR{R: 120, G: 120, B: 120, A: 70}

// watermark writes a text across the pages, from corner to corner.
func (s *session) watermark(c Change) error {
	text := strings.TrimSpace(c.Text)
	unit, err := s.lineWide(text)
	if err != nil {
		return err
	}
	pages, err := listed(cmp.Or(c.Pages, "all"), s.count)
	if err != nil {
		return err
	}
	once, err := s.once(text, unit, len(pages))
	if err != nil {
		return err
	}
	for _, n := range pages {
		if err := s.draw(n, func(p *pen) error { return p.over(n, text, unit/100, once) }); err != nil {
			return err
		}
	}
	return nil
}

// lineWide is how wide the text of a watermark is, at 100 points.
func (s *session) lineWide(text string) (float64, error) {
	unit := 0.0
	if text != "" && len([]rune(text)) <= 40 && !strings.ContainsAny(text, "\r\n") {
		var err error
		if unit, err = s.wide(text, 100); err != nil {
			return 0, err
		}
	}
	if unit <= 0 {
		return 0, errors.New(ErrInput, "The text of a watermark is one line of no more than 40 characters.")
	}
	return unit, nil
}

// once is the watermark as a stamp, nil when it goes on one page.
func (s *session) once(text string, unit float64, pages int) (*stamp, error) {
	many, err := s.many(pages)
	if err != nil || !many {
		return nil, err
	}
	return s.stamped(unit, 100, func(p *pen) error { return p.faint(text, 100, matrix{A: 1, D: 1}) })
}

// over puts text over page n, or once, that has it.
func (p *pen) over(n int, text string, unit float64, once *stamp) error {
	size, m := p.across(unit)
	if once == nil {
		return p.faint(text, size, m)
	}
	z := float32(size / 100)
	p.stamp(once, n, matrix{A: z, D: z}.then(m))
	return nil
}

// faint writes text at m, faintly.
func (p *pen) faint(text string, size float64, m matrix) error {
	o, err := p.s.textObject(text, size)
	if err != nil {
		return err
	}
	if _, err := p.s.in.FPDFPageObj_SetFillColor(&requests.FPDFPageObj_SetFillColor{PageObject: o, FillColor: faint}); err != nil {
		return err
	}
	return p.put(o, m)
}

// across is the size and the place of a text that goes over the page from
// corner to corner, unit being how wide it is at size 1.
func (p *pen) across(unit float64) (float64, matrix) {
	wide, high := p.view.wide, p.view.high
	size := min(0.7*math.Hypot(wide, high)/unit, 0.25*min(wide, high))
	sin, cos := math.Sincos(math.Atan2(high, wide))
	x, y := -unit*size/2, -0.36*size // the middle of the letters, on that of the page
	return size, matrix{
		A: float32(cos), B: float32(sin), C: float32(-sin), D: float32(cos),
		E: float32(wide/2 + x*cos - y*sin), F: float32(high/2 + x*sin + y*cos),
	}
}
