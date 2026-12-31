// near.go: the words printed by a place, that say what it is for
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"unicode"
)

// maxNear bounds the words said of a place, each side.
const maxNear = 60

// near is what is printed by b, seen on the page: at the side of a box to
// tick; before a field, or over it. Many forms name their fields with codes
// that say nothing: a model guessed them, and got the address wrong (31/12).
func (l *layout) near(b box, tick bool) string {
	middle := (b.y0 + b.y1) / 2
	row := l.row(func(g glyph) bool { return g.y0 < middle && g.y1 > middle })
	if tick {
		return cmp.Or(after(row, b.x1), before(row, b.x0))
	}
	return cmp.Or(before(row, b.x0), l.over(b))
}

// over are the words right over b: whole, though they begin before it.
func (l *layout) over(b box) string {
	base := math.Inf(1)
	for _, g := range l.row(func(g glyph) bool { return g.base > b.y1-6 && g.base < b.y1+16 }) {
		if g.x0 > b.x0-15 && g.x0 < b.x1 {
			base = min(base, g.base)
		}
	}
	row := l.row(func(g glyph) bool { return math.Abs(g.base-base) < 3 })
	i := slices.IndexFunc(row, func(p piece) bool { return p.x0 > b.x0-15 })
	if i < 0 {
		return ""
	}
	for from := i; i > 0 && from-i < maxNear/2 && row[i].x0-row[i-1].x1 < columns; {
		i--
	}
	return after(row, row[i].x0)
}

// row are the upright letters that are in, from left to right.
func (l *layout) row(in func(glyph) bool) []piece {
	var out []piece
	for _, g := range l.glyphs {
		if !g.aside && g.r != 0 && !unicode.IsSpace(g.r) && !dotted(g.r) && in(g) {
			out = append(out, piece{box: g.box, base: g.base, text: string(g.r), far: g.spaced})
		}
	}
	slices.SortStableFunc(out, func(a, b piece) int { return cmp.Compare(a.x0, b.x0) })
	return out
}

const (
	// reach is how far from a place its words begin, apart the gap that ends
	// them.
	reach   = 25
	columns = 12
)

// after are the words of row that begin by x, to its right.
func after(row []piece, x float64) string {
	i := slices.IndexFunc(row, func(p piece) bool { return p.x0 > x-2 })
	if i < 0 || row[i].x0 > x+reach {
		return ""
	}
	j := i + 1
	for j < len(row) && j-i < maxNear && row[j].x0-row[j-1].x1 < columns {
		j++
	}
	return spoken(line(row[i:j]))
}

// before are those that end by x, to its left.
func before(row []piece, x float64) string {
	j := 0
	for j < len(row) && row[j].x1 < x+2 {
		j++
	}
	if j == 0 || row[j-1].x1 < x-reach {
		return ""
	}
	i := j - 1
	for i > 0 && j-i < maxNear && row[i].x0-row[i-1].x1 < columns {
		i--
	}
	return spoken(line(row[i:j]))
}

// spoken is s when it has a word in it.
func spoken(s string) string {
	if strings.IndexFunc(s, unicode.IsLetter) < 0 {
		return ""
	}
	return strings.TrimSpace(s)
}

// lineBy is the line to write on by the words at w: that they are over, or
// that begins after them. A signature «below FIRMA» goes on it.
func (l *layout) lineBy(w box, at string) (blank, bool) {
	all := l.blanks()
	i := slices.IndexFunc(all, func(b blank) bool {
		return b.kind == blankLine && (at != "right" && b.under(w) || at != "below" && b.beside(w))
	})
	if i < 0 {
		return blank{}, false
	}
	return all[i], true
}

func (b blank) under(w box) bool {
	middle := (w.x0 + w.x1) / 2
	return b.base < w.y0+2 && b.base > w.y0-50 && b.x0 < middle && b.x1 > middle
}

func (b blank) beside(w box) bool {
	return math.Abs(b.base-w.y0) < 10 && b.x0 > w.x1-5 && b.x0 < w.x1+60
}
