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
	"unicode"
	"unicode/utf16"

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
	n := max(min(count.Count, limit), 0)
	all := make([]Char, 0, min(n, 4096))
	for i := range n {
		if i%1000 == 0 {
			if err := stop(); err != nil {
				return nil, err
			}
		}
		u, err := in.FPDFText_GetUnicode(&requests.FPDFText_GetUnicode{TextPage: page, Index: i})
		if err != nil {
			return nil, err
		}
		all = whole(append(all, Char{rune(u.Unicode), i})) // #nosec G115 -- a character
	}
	all, err = (&reader{in: in, page: page, stop: stop}).rows(all)
	if err != nil {
		return nil, err
	}
	// what is asked of an engine stopped meanwhile has no answer
	return all, stop()
}

// whole is all with its last two one, when they are the halves the engine
// gives a character in, as those of emoji.
func whole(all []Char) []Char {
	n := len(all)
	if n < 2 {
		return all
	}
	if r := utf16.DecodeRune(all[n-2].R, all[n-1].R); r != unicode.ReplacementChar {
		all[n-2].R = r
		return all[:n-1]
	}
	return all
}

type reader struct {
	in     pdfium.Pdfium
	page   references.FPDF_TEXTPAGE
	stop   func() error
	last   [32]known // the last places asked for: each is weighed with its neighbours
	before step      // that of the two characters before
}

// known is the place of the character at, from 1: 0 for none yet.
type known struct {
	at int
	place
	ok bool
}

// rows is all with each row in one piece, and each on its own.
func (r *reader) rows(all []Char) ([]Char, error) {
	out := make([]Char, 0, len(all))
	asked := 0
	for i := 0; i < len(all); {
		if i >= asked {
			if err := r.stop(); err != nil {
				return nil, err
			}
			asked = i + 1000
		}
		is, n := r.next(all, i)
		out = append(out, is...)
		i += n
	}
	return out, nil
}

// next is what is read at i, and how many characters it stands for.
func (r *reader) next(all []Char, i int) ([]Char, int) {
	if by := r.parted(all, i); by != 0 {
		is := all[i]
		if is.R == hyphen {
			is.R = '-'
		}
		return []Char{{by, -1}, is}, 1
	}
	switch {
	case r.dash(all, i):
		return []Char{{'-', all[i].At}}, 1
	case r.below(all, i):
		return []Char{{'\n', -1}}, 1
	case r.inside(all, i):
		return nil, 1
	}
	switch r.broken(all, i) {
	case touching:
		return nil, 2
	case spaced:
		return []Char{{' ', -1}}, 2
	}
	return all[i : i+1], 1
}

// dash: what the engine takes for a hyphen at the end of a line, at i, has
// more of its row after it.
func (r *reader) dash(all []Char, i int) bool {
	return all[i].R == hyphen && (r.between(all, i, i+1) != apart || r.broken(all, i+1) != apart)
}

// broken is how the characters parted by a line break at i stand.
func (r *reader) broken(all []Char, i int) seam {
	if i < 0 || i+1 >= len(all) || all[i].R != '\r' || all[i+1].R != '\n' {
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

// between is how the i-th and the j-th of all, that the engine parted, stand.
func (r *reader) between(all []Char, i, j int) seam {
	if i < 0 || j >= len(all) || (all[i].R <= ' ' && all[i].R != hyphen) || all[j].R <= ' ' {
		return apart
	}
	a, b, ok := r.pair(all, i, j)
	switch {
	case !ok || !r.on(all, i, a, b):
		return apart
	case r.cells(all, i, j, false):
		return spaced
	}
	return touching
}

// on: b goes on from the i-th character a: not on another line, nor back, in
// another column.
func (r *reader) on(all []Char, i int, a, b place) bool {
	return b.along > a.along+a.wide/2 && r.level(all, i, a, b) || r.hung(all, i, a, b)
}

func digit(r rune) bool { return r >= '0' && r <= '9' }

// signs are what there may be in a number, or alone in an empty cell of a
// table: it would change the number next to it.
const signs = "-−–—+.,:/%€$£'’"

func sign(r rune) bool { return r == hyphen || strings.ContainsRune(signs, r) }

// numerals: one of the two is a digit, and the other too, or a sign.
func numerals(a, b rune) bool {
	return digit(a) && (digit(b) || sign(b)) || digit(b) && sign(a)
}

// written: r stands on its row. What is drawn for formulas may hang from it.
func written(r rune) bool {
	return digit(r) || sign(r) || unicode.IsLetter(r) || strings.ContainsRune(";!?", r)
}

// step is how a pair of characters stands.
type step struct {
	x, y         float64 // from the first to the second
	size         float64 // font size of the second, when both are digits
	fine, digits bool    // on a row; two digits of one number
}

// follows: a pair that stands as now goes on from was, a fine one: for two
// digits, as far from each other as those and of like size; the others, the
// same way.
func (was step) follows(now step, number bool) bool {
	if !was.fine {
		return false
	}
	if number {
		return was.digits && now.digits && was.size > 0 && now.size > 0 &&
			max(was.size, now.size) <= min(was.size, now.size)*1.1 &&
			math.Abs(now.x-was.x)+math.Abs(now.y-was.y) < 0.01
	}
	across := math.Abs(now.x*was.y - now.y*was.x)
	return now.x*was.x+now.y*was.y > 0 && across < 0.01*math.Hypot(was.x, was.y)
}

// parted is what goes before the i-th character where the engine put nothing:
// a line break between two rows, a space between two numbers of a row, or a
// number and a sign, that are not one; 0 for nothing.
func (r *reader) parted(all []Char, i int) (by rune) {
	was := r.before
	r.before = step{}
	if i == 0 || !written(all[i-1].R) || !written(all[i].R) {
		return 0
	}
	a, err := r.origin(all[i-1].At)
	b, wrong := r.origin(all[i].At)
	if err != nil || wrong != nil {
		return 0
	}
	now := step{x: b.X - a.X, y: b.Y - a.Y, digits: digit(all[i-1].R) && digit(all[i].R)}
	if now.digits {
		now.size = r.fontSize(all[i].At)
	}
	if !was.follows(now, numerals(all[i-1].R, all[i].R)) {
		by = r.cut(all, i)
	}
	now.fine = by == 0
	r.before = now
	return by
}

// fontSize is what the i-th character's font says, 0 when it is not known.
func (r *reader) fontSize(i int) float64 {
	z, err := r.in.FPDFText_GetFontSize(&requests.FPDFText_GetFontSize{TextPage: r.page, Index: i})
	if err != nil || !finite(z.FontSize) {
		return 0
	}
	return math.Abs(z.FontSize)
}

// cut is what parts the i-th character from the one right before.
func (r *reader) cut(all []Char, i int) rune {
	a, b, ok := r.pair(all, i-1, i)
	switch {
	case !ok:
		return 0
	case !r.level(all, i-1, a, b):
		return '\n'
	case numerals(all[i-1].R, all[i].R) && r.cells(all, i-1, i, true):
		return ' '
	}
	return 0
}

// below: there is a space at i, and it parts two rows, the second under the first.
func (r *reader) below(all []Char, i int) bool {
	a, b, ok := r.around(all, i)
	return ok && a.over(b) && !r.level(all, i-1, a, b)
}

// around is what stands before and after a space at i.
func (r *reader) around(all []Char, i int) (a, b place, ok bool) {
	if all[i].R != ' ' || i == 0 || i+1 == len(all) || all[i-1].R <= ' ' || all[i+1].R <= ' ' {
		return a, b, false
	}
	return r.pair(all, i-1, i+1)
}

// inside: the engine put a space at i between two letters of a word set wide.
func (r *reader) inside(all []Char, i int) bool {
	a, b, ok := r.around(all, i)
	gap := a.gap(b)
	if !ok || gap <= 0 || gap > widest || !r.wide(all, i-1, i+1, gap) {
		return false
	}
	g, err := r.in.FPDFText_IsGenerated(&requests.FPDFText_IsGenerated{TextPage: r.page, Index: all[i].At})
	return err == nil && g.IsGenerated
}

// pair is where the i-th and the j-th of all are; not ok when they do not go
// the same way.
func (r *reader) pair(all []Char, i, j int) (a, b place, ok bool) {
	a, ok = r.place(all[i].At)
	b, good := r.place(all[j].At)
	return a, b, ok && good && a.turn == b.turn && min(a.size, b.size) > 0
}

// place is where a character stands, seen as its line goes: along it, and up.
type place struct {
	along, up float64
	wide      float64 // the room it takes
	size      float64 // that of its font, as it is seen
	turn      int     // the quarters of a turn its line makes
}

// over: b is on a row under that of a, and not after it.
func (a place) over(b place) bool {
	return b.along <= a.along+a.wide/2 && a.up-b.up > 0.55*min(a.size, b.size)
}

// gap is the room from a to b, in sizes of the smaller.
func (a place) gap(b place) float64 {
	return (b.along - a.along - a.wide) / min(a.size, b.size)
}

// beside: a and b are as high up, for half of the smaller at least. From under
// its line to its top a letter is a fifth and nine tenths of its size.
func (a place) beside(b place) bool {
	shared := min(a.up+0.9*a.size, b.up+0.9*b.size) - max(a.up-0.2*a.size, b.up-0.2*b.size)
	return shared >= 0.55*min(a.size, b.size)
}

// near is how many characters are looked at on each side of two, for what
// their row is like.
const near = 8

// level: b, after the i-th character a, is on its row. One raised and one
// lowered are on that of a larger one before them, unless they are two rows by
// themselves.
func (r *reader) level(all []Char, i int, a, b place) bool {
	if a.beside(b) && !a.over(b) {
		return true
	}
	return r.hung(all, i, a, b)
}

// hung: b, after the i-th character a, and a are both on the row of a larger
// one before them.
func (r *reader) hung(all []Char, i int, a, b place) bool {
	if math.Abs(a.up-b.up) >= 1.3*max(a.size, b.size) {
		return false
	}
	for k := i - 1; k >= max(0, i-near); k-- {
		c, ok := r.place(all[k].At)
		if all[k].R > ' ' && ok && c.turn == b.turn && c.size > 1.1*max(a.size, b.size) {
			return c.along < b.along && c.beside(a) && c.beside(b)
		}
	}
	return false
}

// room is the part of a letter's size past which the room after it is a
// space: a space is a fifth of it or more, and the letters of a word set wide
// leave less between them. Two digits must be nearer: the cells of a table may
// be as near as that, and two numbers are never to be read as one. widest is
// the most there is between letters set wide: past it, each is a word.
const (
	room       = 0.14
	roomDigits = 0.08
	widest     = 0.205
)

// cells: the room between the i-th and the j-th character, on a row, is that
// between two words, or two cells of a table. The engine put them together, or
// not.
func (r *reader) cells(all []Char, i, j int, together bool) bool {
	a, b, _ := r.pair(all, i, j)
	size, most := min(a.size, b.size), room
	if numerals(all[i].R, all[j].R) {
		most = roomDigits
	}
	if digit(all[i].R) && digit(all[j].R) && (math.Abs(a.up-b.up) > size/10 || max(a.size, b.size) > size*1.1) {
		return true // a power, the number of a note, or cents
	}
	gap := a.gap(b)
	return gap > most && (gap > widest && !together || !r.wide(all, i, j, gap))
}

// wide: gap is the room that the letters of the row are set with, each as far
// from the next. Digits alone may be the cells of a table, and nothing tells them
// from a number: they are as many as they are.
func (r *reader) wide(all []Char, i, j int, gap float64) bool {
	w := wideness{gap: gap}
	w.pair(all[i].R, all[j].R, gap)
	r.along(all, i, -1, &w)
	r.along(all, j, 1, &w)
	return !w.no && w.nearer < w.same && w.words && w.same > 1
}

// along weighs the pairs of characters near the one at i, that way.
func (r *reader) along(all []Char, i, by int, w *wideness) {
	for n := 0; n < near && !w.no; n++ {
		to := beyond(all, i, by)
		if to < 0 {
			return
		}
		first, second := min(i, to), max(i, to)
		a, b, ok := r.pair(all, first, second)
		if !ok || math.Abs(a.up-b.up) > a.size/10 {
			return
		}
		w.pair(all[first].R, all[second].R, a.gap(b))
		i = to
	}
}

// beyond is the character next to the one at i, that way, -1 for none.
func beyond(all []Char, i, by int) int {
	for i += by; i >= 0 && i < len(all); i += by {
		if all[i].R > ' ' || all[i].R == hyphen {
			return i
		}
	}
	return -1
}

// wideness is what is seen of the room between the characters of a row.
type wideness struct {
	gap       float64
	same      int  // pairs with that room
	nearer    int  // pairs with less than half, as those of a word
	words, no bool // not of digits alone; some of a number are nearer
}

func (w *wideness) pair(a, b rune, gap float64) {
	most := 0.03
	if a == '/' || b == '/' { // it leans out of its room
		most = 0.05
	}
	switch {
	case math.Abs(gap-w.gap) <= most:
		w.same++
		w.words = w.words || !plain(a) || !plain(b)
	case gap < w.gap && numerals(a, b):
		w.no = true
	case gap < w.gap/2:
		w.nearer++
	}
}

// plain: r may be by itself in the cell of a table.
func plain(r rune) bool { return digit(r) || r == hyphen || strings.ContainsRune("-−–—+", r) }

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
	if err != nil || !finite(o.X, o.Y) {
		return place{}, false
	}
	left, wide, high, boxed := r.loose(i)
	p, lean, ok := r.shape(i)
	if !boxed || !ok {
		return place{}, false
	}
	from := math.Abs(o.X - left)
	if p.turn%2 == 1 {
		wide, high, from = high, wide, 0
	}
	p.size = believed(p.size, wide, high)
	p.wide = max(wide-high*lean, 0)
	if p.turn == 0 && r.vertical(i, o, p.size, from, wide, high) {
		p.turn, p.wide = 1, high
	}
	p.along, p.up = upright(o.X, o.Y, p.turn)
	return p, true
}

// loose is the box the i-th character stands in: its left side, how wide and how
// high it is.
func (r *reader) loose(i int) (left, wide, high float64, ok bool) {
	l, err := r.in.FPDFText_GetLooseCharBox(&requests.FPDFText_GetLooseCharBox{TextPage: r.page, Index: i})
	if err != nil {
		return 0, 0, 0, false
	}
	left = float64(l.Rect.Left)
	wide, high = math.Abs(float64(l.Rect.Right)-left), math.Abs(float64(l.Rect.Top-l.Rect.Bottom))
	return left, wide, high, finite(left, wide, high)
}

// upright is x, y of a page turned by quarters, as a clock turns, seen with its
// lines flat.
func upright(x, y float64, quarters int) (along, up float64) {
	switch quarters {
	case 1:
		return -y, x
	case 2:
		return -x, -y
	case 3:
		return y, -x
	}
	return x, y
}

// believed is the size a font says, or that of its letters when it is far from
// theirs: the fonts made of pixels, as those of LaTeX, say that of a pixel.
func believed(said, wide, high float64) float64 {
	seen := max(wide, high)
	if seen > 3*said || high > 0 && said > 4*seen {
		return seen
	}
	return said
}

// vertical: the i-th character, of that size, is written from top to bottom: it
// begins at the middle of its box, or is as wide as it is high with another
// right above or under it.
func (r *reader) vertical(i int, o *responses.FPDFText_GetCharOrigin, size, from, wide, high float64) bool {
	return from > 0.3*size || wide > 0.95*size && r.down(i, o, high)
}

// down: the character before the i-th, or the next, is right above or under
// it, as far as it is high: they are written from top to bottom.
func (r *reader) down(i int, o *responses.FPDFText_GetCharOrigin, high float64) bool {
	for _, k := range []int{i - 1, i + 1} {
		if k < 0 {
			continue
		}
		n, err := r.origin(k)
		if err == nil && math.Abs(n.X-o.X) < 0.01*high && math.Abs(math.Abs(n.Y-o.Y)-high) < 0.01*high {
			return true
		}
	}
	return false
}

// shape is a place with the size and the turn of the i-th character, and its
// lean; not ok for a line askew.
func (r *reader) shape(i int) (p place, lean float64, ok bool) {
	z, err := r.in.FPDFText_GetFontSize(&requests.FPDFText_GetFontSize{TextPage: r.page, Index: i})
	if err != nil {
		return place{}, 0, false
	}
	m, err := r.in.FPDFText_GetMatrix(&requests.FPDFText_GetMatrix{TextPage: r.page, Index: i})
	if err != nil {
		return place{}, 0, false
	}
	a, b, c, d := float64(m.Matrix.A), float64(m.Matrix.B), float64(m.Matrix.C), float64(m.Matrix.D)
	across := math.Abs(a*d - b*c)
	quarters := -math.Atan2(b, a) / (math.Pi / 2)
	turn := math.Round(quarters)
	size := math.Abs(z.FontSize) * math.Hypot(a, b)
	if across == 0 {
		return place{}, 0, false
	}
	lean = math.Abs(a*c+b*d) / across
	if !finite(across, size, lean, quarters) || math.Abs(quarters-turn) > 0.02 {
		return place{}, 0, false
	}
	return place{size: size, turn: (int(turn) + 4) % 4}, lean, true
}

func finite(vs ...float64) bool {
	for _, v := range vs {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}
