// pdftext.go: the characters of a PDF page, in the order they are read
//
// Copyright (c) 2027 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package pdftext reads the characters of a PDF page.
//
// The engine takes a page for one written from top to bottom when its rows
// are short, and then, where each letter is drawn by itself, as web pages
// are printed, it puts a line break between two letters that touch. Here such
// a break is weighed by where the two letters stand, and so is a space: on such a page
// the engine puts one between two rows.
package pdftext

import (
	"math"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
)

// Char is a character: its number on the page, as the engine counts, or -1
// for a space or a line break put here.
type Char struct {
	R  rune
	At int
}

// hyphen is what the engine gives for one it takes for the end of a line.
const hyphen = 2

// Read gives the first limit characters of the page; stop, asked now and
// then, ends it with its error.
func Read(in pdfium.Pdfium, page references.FPDF_TEXTPAGE, limit int, stop func() error) ([]Char, error) {
	count, err := in.FPDFText_CountChars(&requests.FPDFText_CountChars{TextPage: page})
	if err != nil {
		return nil, err
	}
	all := make([]Char, 0, max(min(count.Count, limit), 0))
	for i := range min(count.Count, limit) {
		if i%1000 == 0 {
			if err := stop(); err != nil {
				return nil, err
			}
		}
		u, err := in.FPDFText_GetUnicode(&requests.FPDFText_GetUnicode{TextPage: page, Index: i})
		if err != nil {
			return nil, err
		}
		all = append(all, Char{rune(u.Unicode), i}) // #nosec G115 -- a character
	}
	return (&reader{in: in, page: page}).rows(all), nil
}

type reader struct {
	in   pdfium.Pdfium
	page references.FPDF_TEXTPAGE
}

// rows is all with each row in one piece, and each on its own.
func (r *reader) rows(all []Char) []Char {
	out := make([]Char, 0, len(all))
	for i := 0; i < len(all); i++ {
		c := all[i]
		switch {
		case c.R == hyphen && r.between(all, i, i+1) == touching:
			c.R = '-'
		case c.R == ' ' && r.below(all, i):
			c = Char{'\n', -1}
		case c.R == '\r':
			if how := r.broken(all, i); how != apart {
				i++ // its \n
				if how == touching {
					continue
				}
				c = Char{' ', -1}
			}
		}
		out = append(out, c)
	}
	return out
}

// broken is how the characters parted by the line break at i stand.
func (r *reader) broken(all []Char, i int) seam {
	if i+1 == len(all) || all[i+1].R != '\n' {
		return apart
	}
	return r.between(all, i-1, i+2)
}

// seam is how two characters stand.
type seam int

const (
	apart    seam = iota // on two lines, or not known
	touching             // one goes on from the other
	spaced               // on a line, with room between them
)

// between is how the i-th and the j-th of all stand.
func (r *reader) between(all []Char, i, j int) seam {
	if i < 0 || j >= len(all) || all[i].R == ' ' || all[j].R <= ' ' {
		return apart
	}
	a, ok := r.place(all[i].At)
	b, good := r.place(all[j].At)
	if !ok || !good {
		return apart
	}
	return a.to(b)
}

// below: the space at i parts two rows, the second under the first.
func (r *reader) below(all []Char, i int) bool {
	if i == 0 || i+1 == len(all) || all[i-1].R <= ' ' || all[i+1].R <= ' ' {
		return false
	}
	a, ok := r.place(all[i-1].At)
	b, good := r.place(all[i+1].At)
	return ok && good && a.turn == b.turn && b.along < a.along && a.up-b.up > min(a.high, b.high)/2
}

// place is where a character stands, seen as its line goes: along it, and up.
type place struct {
	along, up  float64
	wide, high float64 // the room it takes
	turn       int     // the quarters of a turn its line makes
}

// room is the part of a letter's height past which the room after it is a
// space: a space is a fourth of a letter or more, and the letters of a row
// leave less between them.
const room = 0.125

func (a place) to(b place) seam {
	gap := b.along - a.along - a.wide
	switch high := min(a.high, b.high); {
	case a.turn != b.turn || high <= 0 || math.Abs(a.up-b.up) > high/2:
		return apart
	case b.along <= a.along || gap < -a.wide/2:
		return apart // it goes back: another line, or another column
	case gap > room*max(a.high, b.high):
		return spaced
	}
	return touching
}

// place is the i-th character's; not ok for one askew, or with no place.
func (r *reader) place(i int) (place, bool) {
	o, err := r.in.FPDFText_GetCharOrigin(&requests.FPDFText_GetCharOrigin{TextPage: r.page, Index: i})
	if err != nil {
		return place{}, false
	}
	l, err := r.in.FPDFText_GetLooseCharBox(&requests.FPDFText_GetLooseCharBox{TextPage: r.page, Index: i})
	if err != nil {
		return place{}, false
	}
	a, err := r.in.FPDFText_GetCharAngle(&requests.FPDFText_GetCharAngle{TextPage: r.page, Index: i})
	if err != nil || a.CharAngle < 0 {
		return place{}, false
	}
	quarters := float64(a.CharAngle) / (math.Pi / 2)
	turn := math.Round(quarters)
	if math.Abs(quarters-turn) > 0.02 {
		return place{}, false
	}
	wide, high := math.Abs(float64(l.Rect.Right-l.Rect.Left)), math.Abs(float64(l.Rect.Top-l.Rect.Bottom))
	switch int(turn) % 4 { // it turns as a clock does
	case 1:
		return place{-o.Y, o.X, high, wide, 1}, true
	case 2:
		return place{-o.X, -o.Y, wide, high, 2}, true
	case 3:
		return place{o.Y, -o.X, high, wide, 3}, true
	}
	return place{o.X, o.Y, wide, high, 0}, true
}
