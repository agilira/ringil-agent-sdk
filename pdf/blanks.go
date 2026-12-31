// blanks.go: the places to fill in of a form with no fields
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

// Kinds of blank.
const (
	blankLine = iota // dots, or a line to write on
	blankTick        // a small box to tick
	blankComb        // boxes in a row, a letter in each
)

const (
	// shortest is the least a line to write on is long, highest the most
	// a line of writing takes.
	shortest = 20
	highest  = 14
	// tightest is the least height one writes in.
	tightest = 8
)

// blank is a place to write in: its base is where the writing stands.
type blank struct {
	box
	base  float64
	kind  int
	cells []box // of a comb
}

// blanks finds the places to fill in, from the top of the page down.
func (l *layout) blanks() []blank {
	across, down := linked(l.across, false), linked(l.down, true)
	combs, squares := inRows(l.squares)
	out := combs
	for _, b := range squares {
		if !l.written(b) && !l.inWord(b) {
			out = append(out, blank{box: b, base: b.y0 + 0.2*b.high(), kind: blankTick})
		}
	}
	for _, a := range across {
		out = append(out, l.onLine(a, across, down)...)
	}
	out = apart(append(out, l.dots()...))
	slices.SortStableFunc(out, func(a, b blank) int {
		if math.Abs(a.base-b.base) > 4 {
			return cmp.Compare(b.base, a.base)
		}
		return cmp.Compare(a.x0, b.x0)
	})
	for i := range out {
		out[i] = out[i].askew(l.slope)
	}
	return out
}

// inWord: the box b of a scan is a letter, such as an n, that others stand
// right by.
func (l *layout) inWord(b box) bool {
	const near = 1
	side := box{b.x0 - near, b.y0 + 0.2*b.high(), b.x1 + near, b.y1 - 0.2*b.high()}
	return slices.ContainsFunc(l.glyphs, func(g glyph) bool { return g.r == 0 && side.touches(g.box) })
}

// askew is b where it is on a scan of that slope.
func (b blank) askew(slope float64) blank {
	down := -slope * b.x0
	b.box, b.base = b.moved(down), b.base+down
	b.cells = slices.Clone(b.cells)
	for i, c := range b.cells {
		b.cells[i] = c.moved(-slope * c.x0)
	}
	return b
}

// linked makes one line of those that go on from one another, or lie on one
// another; upright ones when up.
func linked(rules []box, up bool) []box {
	all := make([]box, len(rules))
	for i, b := range rules {
		all[i] = b.laid(up)
	}
	slices.SortFunc(all, func(a, b box) int {
		return cmp.Or(cmp.Compare(math.Round(a.y0), math.Round(b.y0)), cmp.Compare(a.x0, b.x0))
	})
	var out []box
	for _, b := range all {
		if n := len(out) - 1; n >= 0 && out[n].goesOn(b) {
			out[n].x1 = max(out[n].x1, b.x1)
			continue
		}
		out = append(out, b)
	}
	for i, b := range out {
		out[i] = b.laid(up)
	}
	return out
}

// laid is an upright line laid down, or put up again.
func (b box) laid(up bool) box {
	if up {
		return box{b.y0, b.x0, b.y1, b.x1}
	}
	return b
}

// goesOn: the line b starts on a, or right after it.
func (a box) goesOn(b box) bool {
	return math.Abs(a.y0-b.y0) < 1.2 && b.x0 >= a.x0-1.5 && b.x0 <= a.x1+1.5
}

// inRows tells the small boxes that make a row, a letter in each, from those
// that stand alone.
func inRows(squares []box) ([]blank, []box) {
	all := slices.Clone(squares)
	slices.SortFunc(all, func(a, b box) int {
		if d := cmp.Compare(math.Round(a.y0/2), math.Round(b.y0/2)); d != 0 {
			return d
		}
		return cmp.Compare(a.x0, b.x0)
	})
	all = slices.CompactFunc(all, func(a, b box) bool { return math.Abs(a.x0-b.x0) < 1 && math.Abs(a.y0-b.y0) < 1 })
	var combs []blank
	var alone []box
	for i := 0; i < len(all); {
		j := i + 1
		for j < len(all) && math.Abs(all[j].y0-all[i].y0) < 1.5 && all[j].x0-all[j-1].x1 < 4 {
			j++
		}
		if j-i >= 4 {
			combs = append(combs, comb(all[i:j]))
		} else {
			alone = append(alone, all[i:j]...)
		}
		i = j
	}
	return combs, alone
}

func comb(cells []box) blank {
	first, last := cells[0], cells[len(cells)-1]
	b := box{first.x0, first.y0, last.x1, first.y1}
	return blank{box: b, base: b.y0 + 0.25*min(b.high(), highest), kind: blankComb, cells: slices.Clone(cells)}
}

// written: something is written in b.
func (l *layout) written(b box) bool {
	return slices.ContainsFunc(l.glyphs, func(g glyph) bool {
		x, y := (g.x0+g.x1)/2, (g.y0+g.y1)/2
		return x > b.x0 && x < b.x1 && y > b.y0 && y < b.y1
	})
}

// onLine are the places to write on the line a: between the lines that
// come down on it, and what is written there already.
func (l *layout) onLine(a box, across, down []box) []blank {
	var spans []box
	cuts := cutsOf(a, down)
	for i := 1; i < len(cuts); i++ {
		if cuts[i]-cuts[i-1] > 3 {
			spans = append(spans, box{cuts[i-1], a.y1, cuts[i], a.y1})
		}
	}
	return l.inSpans(spans, across)
}

// cutsOf are the ends of the line a, and where upright lines come down on
// it; none for the top of a box.
func cutsOf(a box, down []box) []float64 {
	cuts, rises, falls := []float64{a.x0, a.x1}, false, false
	down = slices.DeleteFunc(slices.Clone(down), func(d box) bool { return !d.meets(a) })
	for _, d := range down {
		up := d.y1 > a.y0+2.5
		if up {
			cuts = append(cuts, d.x0)
		}
		if d.x0 < a.x0+2 || d.x0 > a.x1-2 { // at an end
			falls, rises = falls || d.y0 < a.y0-3, rises || up
		}
	}
	if falls && !rises {
		return nil
	}
	slices.Sort(cuts)
	return cuts
}

// meets: the upright line d touches the line a.
func (d box) meets(a box) bool {
	return d.x0 >= a.x0-2 && d.x0 <= a.x1+2 && d.y0 <= a.y1+2 && d.y1 >= a.y0-2
}

// inSpans are the places to write over the spans of a line: a row of small
// ones, all alike, is one.
func (l *layout) inSpans(spans, across []box) []blank {
	var out []blank
	for len(spans) > 0 {
		n := alike(spans)
		if c, ok := l.combOver(spans[:n], across); ok {
			out = append(out, c)
		} else if n < 4 {
			for _, s := range spans[:n] {
				out = append(out, l.free(s, across)...)
			}
		}
		spans = spans[n:]
	}
	return out
}

// alike is how many of the first spans are as wide as one another.
func alike(spans []box) int {
	n := 1
	for n < len(spans) && spans[0].wide() < 26 && math.Abs(spans[n].wide()-spans[0].wide()) < 1.5 {
		n++
	}
	return n
}

// combOver is a row of boxes, a letter in each, over spans; two or three are
// one when no more than a letter fits in them.
func (l *layout) combOver(spans, across []box) (blank, bool) {
	if one := spans[0].wide(); len(spans) < 2 || len(spans) < 4 && (one < 9 || one > shortest) {
		return blank{}, false
	}
	cells := slices.Clone(spans)
	for i := range cells {
		cells[i].y1 = cells[i].y0 + l.room(cells[i], across)
	}
	c := comb(cells)
	low := c.box // what the boxes are for may be said small at their top
	low.y1 -= 0.4 * low.high()
	return c, c.high() >= tightest && !l.written(low)
}

// room is the height free over the span s of a line, up to the next one.
func (l *layout) room(s box, across []box) float64 {
	high := float64(highest)
	for _, a := range across {
		if over := a.y0 - s.y0; over > 2 && over < high && min(a.x1, s.x1)-max(a.x0, s.x0) > 0.3*s.wide() {
			high = over
		}
	}
	return high
}

// free are the parts of the span s of a line with nothing written over it.
func (l *layout) free(s box, across []box) []blank {
	high := l.room(s, across)
	least := float64(shortest)
	if l.scan { // a row of dashes, as a line is
		least = 14
	}
	if high < tightest || s.wide() < least {
		return nil
	}
	var out []blank
	from := s.x0
	for _, t := range append(l.taken(box{s.x0, s.y0 + 1, s.x1, s.y0 + 0.75*high}), box{s.x1, 0, s.x1, 0}) {
		if t.x0-from >= least || t.x0-from > 0.9*s.wide() { // else between words
			b := box{from, s.y0, t.x0, s.y0 + high}
			if from > s.x0 {
				b.x0 += 3
			}
			out = append(out, blank{box: b, base: s.y0 + 2})
		}
		from = max(from, t.x1)
	}
	return out
}

// taken are the letters in a band, from the left.
func (l *layout) taken(band box) []box {
	var out []box
	for _, g := range l.glyphs {
		if g.y1 > band.y0 && g.y0 < band.y1 && g.x1 > band.x0 && g.x0 < band.x1 {
			out = append(out, g.box)
		}
	}
	slices.SortFunc(out, func(a, b box) int { return cmp.Compare(a.x0, b.x0) })
	return out
}

// dots are the rows of dots and dashes to write over.
func (l *layout) dots() []blank {
	var out []blank
	for i := 0; i < len(l.glyphs); {
		run := dotsFrom(l.glyphs[i:])
		if i += len(run); len(run) == 0 {
			i++
			continue
		}
		if at := i - len(run); at > 0 && len(run) > 1 && ends(l.glyphs[at-1], run[0]) {
			run = run[1:]
		}
		if !enough(run) {
			continue
		}
		first, last := run[0], run[len(run)-1]
		base := first.base + 1
		if first.r != '_' { // over the dots, not through them
			base += 1.7
		}
		out = append(out, blank{box: box{first.x0, first.base, last.x1, base + max(first.size, tightest)}, base: base})
	}
	return out
}

// dotsFrom is the row of dots that all starts with.
func dotsFrom(all []glyph) []glyph {
	n := 0
	for n < len(all) && dotted(all[n].r) && !all[n].aside && (n == 0 || follows(all[n-1], all[n])) {
		n++
	}
	return all[:n]
}

// ends: dot is the end of the word that a is in, as in "n.".
func ends(a, dot glyph) bool {
	return dot.r == '.' && unicode.IsLetter(a.r) && math.Abs(a.base-dot.base) < 1.5 && dot.x0-a.x1 < 0.2*max(dot.size, tightest)
}

// enough: the dots are to write over, not the end of a sentence.
func enough(run []glyph) bool {
	count := 0
	for _, g := range run {
		switch g.r {
		case '…':
			count += 3
		default:
			count++
		}
	}
	least := 4
	if run[0].r == '_' {
		least = 3
	}
	return count >= least && run[len(run)-1].x1-run[0].x0 >= tightest
}

func dotted(r rune) bool { return strings.ContainsRune("._…·‥", r) }

// follows: b goes on the row of dots a is in; a dash and a dot are two rows.
func follows(a, b glyph) bool {
	return (a.r == '_') == (b.r == '_') && math.Abs(a.base-b.base) < 1.5 && b.x0 > a.x0 && b.x0-a.x1 < 8
}

// apart takes out the places that lie on another, the first staying.
func apart(all []blank) []blank {
	var out []blank
	for _, b := range all {
		if !slices.ContainsFunc(out, func(o blank) bool {
			wide := min(o.x1, b.x1) - max(o.x0, b.x0)
			high := min(o.y1, b.y1) - max(o.y0, b.y0)
			return wide > 0.3*min(o.wide(), b.wide()) && high > 0.4*min(o.high(), b.high())
		}) {
			out = append(out, b)
		}
	}
	return out
}
