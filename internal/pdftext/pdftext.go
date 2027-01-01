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
	"strings"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/responses"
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
	all = (&reader{in: in, page: page}).rows(all)
	// what is asked of an engine stopped meanwhile has no answer
	return all, stop()
}

type reader struct {
	in   pdfium.Pdfium
	page references.FPDF_TEXTPAGE
	last [4]known // the last places asked for: each is weighed with its neighbours
}

// known is the place of the character at, from 1: 0 for none yet.
type known struct {
	at int
	place
	ok bool
}

// rows is all with each row in one piece, and each on its own.
func (r *reader) rows(all []Char) []Char {
	out := make([]Char, 0, len(all))
	for i := 0; i < len(all); {
		is, n := r.next(all, i)
		out = append(out, is...)
		i += n
	}
	return out
}

// next is what is read at i, and how many characters it stands for.
func (r *reader) next(all []Char, i int) ([]Char, int) {
	switch {
	case all[i].R == hyphen && r.between(all, i, i+1) == touching:
		return []Char{{'-', all[i].At}}, 1
	case r.below(all, i):
		return []Char{{'\n', -1}}, 1
	}
	if by := r.parted(all, i); by != 0 {
		is := all[i]
		if is.R == hyphen {
			is.R = '-'
		}
		return []Char{{by, -1}, is}, 1
	}
	switch r.broken(all, i) {
	case touching:
		return nil, 2
	case spaced:
		return []Char{{' ', -1}}, 2
	}
	return all[i : i+1], 1
}

// broken is how the characters parted by a line break at i stand.
func (r *reader) broken(all []Char, i int) seam {
	if all[i].R != '\r' || i+1 == len(all) || all[i+1].R != '\n' {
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
	a.digit, b.digit = digit(all[i].R), digit(all[j].R)
	return a.to(b)
}

func digit(r rune) bool { return r >= '0' && r <= '9' }

// numerals: one of the two is a digit, and the other too, or what an empty
// cell of a table may hold, that would change the number next to it.
func numerals(a, b rune) bool {
	sign := func(c rune) bool { return c == hyphen || strings.ContainsRune("-−–—+.,:/%€$£'’", c) }
	return digit(a) && (digit(b) || sign(b)) || digit(b) && sign(a)
}

// parted is what goes before the i-th character where the engine put nothing,
// and two numbers, or a number and a sign, are not one: a line break in a
// column, a space in a row; 0 for nothing.
func (r *reader) parted(all []Char, i int) rune {
	if i == 0 || !numerals(all[i-1].R, all[i].R) {
		return 0
	}
	a, b, ok := r.pair(all, i-1)
	switch {
	case !ok:
		return 0
	case a.over(b) || math.Abs(a.up-b.up) > fullRow*max(a.size, b.size):
		return '\n'
	case digit(all[i-1].R) && digit(all[i].R) && r.strays(all, i, b.along-a.along-a.wide):
		return ' '
	}
	return 0
}

// pair is where the i-th character and the next are; not ok when they do not
// go the same way.
func (r *reader) pair(all []Char, i int) (a, b place, ok bool) {
	a, ok = r.place(all[i].At)
	b, good := r.place(all[i+1].At)
	return a, b, ok && good && a.turn == b.turn
}

// strays: the digit at i is as far from the one before, gap, as those of its
// number are not from each other: it is of the next cell.
func (r *reader) strays(all []Char, i int, gap float64) bool {
	for _, n := range []int{i - 2, i} { // the pair before, or the one after
		if n < 0 || n+1 >= len(all) || !digit(all[n].R) || !digit(all[n+1].R) {
			continue
		}
		if a, b, ok := r.pair(all, n); ok && math.Abs(a.up-b.up) < a.size/10 {
			return gap > b.along-a.along-a.wide+room*min(a.size, b.size)
		}
	}
	return false
}

// below: there is a space at i, and it parts two rows, the second under the first.
func (r *reader) below(all []Char, i int) bool {
	return all[i].R == ' ' && i > 0 && i+1 < len(all) && all[i-1].R > ' ' && all[i+1].R > ' ' && r.parts(all, i-1, i+1)
}

// parts: the j-th character is on a row under that of the i-th, and not
// after it.
func (r *reader) parts(all []Char, i, j int) bool {
	a, ok := r.place(all[i].At)
	b, good := r.place(all[j].At)
	return ok && good && a.turn == b.turn && a.over(b)
}

// over: b is on a row under that of a, and not after it.
func (a place) over(b place) bool {
	return b.along <= a.along+a.wide/2 && a.up-b.up > min(a.high, b.high)/2
}

// place is where a character stands, seen as its line goes: along it, and up.
type place struct {
	along, up  float64
	wide, high float64 // the room it takes
	size       float64 // that of its font, as it is seen
	lean       float64 // how far its top is to the side, to its height
	digit      bool
	turn       int // the quarters of a turn its line makes
}

// room is the part of a letter's size past which the room after it is a
// space: a space is a fifth of it or more, and the letters of a word set wide
// leave less between them. Two digits must be nearer: the cells of a table may
// be as near as that, and two numbers are never to be read as one. fullRow is
// how far up or down a character is of another row, wherever it stands: a power
// goes half its size.
const (
	room       = 0.14
	roomDigits = 0.08
	fullRow    = 0.7
)

func (a place) to(b place) seam {
	gap := b.along - a.along - a.wide
	switch {
	case a.turn != b.turn || min(a.high, b.high) <= 0:
		return apart
	case math.Abs(a.up-b.up) > max(a.high, b.high)/2: // a small letter may stand well above a row
		return apart
	case b.along <= a.along || gap < -a.wide/2:
		return apart // it goes back: another line, or another column
	case gap > a.most(b):
		return spaced
	}
	return touching
}

// most is the widest room there may be between two characters of a word.
func (a place) most(b place) float64 {
	size := min(a.size, b.size)
	switch {
	case !a.digit || !b.digit:
		return room * size
	case math.Abs(a.up-b.up) > size/10 || max(a.size, b.size) > size*1.1:
		return math.Inf(-1) // a power, or the number of a note
	}
	return roomDigits * size
}

func (r *reader) origin(i int) (*responses.FPDFText_GetCharOrigin, error) {
	return r.in.FPDFText_GetCharOrigin(&requests.FPDFText_GetCharOrigin{TextPage: r.page, Index: i})
}

// place is the i-th character's; not ok for one askew, or with no place.
func (r *reader) place(i int) (place, bool) {
	if i < 0 {
		return place{}, false
	}
	k := &r.last[i%len(r.last)]
	if k.at != i+1 {
		p, ok := r.find(i)
		*k = known{i + 1, p, ok}
	}
	return k.place, k.ok
}

func (r *reader) find(i int) (place, bool) {
	o, err := r.origin(i)
	if err != nil {
		return place{}, false
	}
	l, err := r.in.FPDFText_GetLooseCharBox(&requests.FPDFText_GetLooseCharBox{TextPage: r.page, Index: i})
	if err != nil {
		return place{}, false
	}
	p, ok := r.shape(i)
	if !ok {
		return place{}, false
	}
	wide, high := math.Abs(float64(l.Rect.Right-l.Rect.Left)), math.Abs(float64(l.Rect.Top-l.Rect.Bottom))
	if p.turn%2 == 1 {
		wide, high = high, wide
	}
	p.wide, p.high = wide-high*p.lean, high
	switch p.turn { // as a clock turns
	case 0:
		p.along, p.up = o.X, o.Y
	case 1:
		p.along, p.up = -o.Y, o.X
	case 2:
		p.along, p.up = -o.X, -o.Y
	case 3:
		p.along, p.up = o.Y, -o.X
	}
	return p, true
}

// shape is a place with the size, the turn and the lean of the i-th
// character; not ok for a line askew.
func (r *reader) shape(i int) (place, bool) {
	z, err := r.in.FPDFText_GetFontSize(&requests.FPDFText_GetFontSize{TextPage: r.page, Index: i})
	if err != nil {
		return place{}, false
	}
	m, err := r.in.FPDFText_GetMatrix(&requests.FPDFText_GetMatrix{TextPage: r.page, Index: i})
	if err != nil {
		return place{}, false
	}
	a, b, c, d := float64(m.Matrix.A), float64(m.Matrix.B), float64(m.Matrix.C), float64(m.Matrix.D)
	across := math.Abs(a*d - b*c)
	quarters := -math.Atan2(b, a) / (math.Pi / 2)
	turn := math.Round(quarters)
	if across == 0 || math.Abs(quarters-turn) > 0.02 {
		return place{}, false
	}
	return place{
		size: math.Abs(z.FontSize) * math.Hypot(a, b),
		turn: (int(turn) + 4) % 4,
		lean: math.Abs(a*c+b*d) / across,
	}, true
}
