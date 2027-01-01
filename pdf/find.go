// find.go: words of a page found, highlighted, and noted
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"crypto/rand"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/agilira/go-errors"
	"github.com/klippa-app/go-pdfium/requests"
)

// found is where some words are: a box for each line they are on.
type found struct {
	page  int
	lines []box
}

// same is a letter as it is looked for: neither its case nor the kind of a
// quote or a dash tells it from another.
func same(r rune) rune {
	switch r {
	case '’', '‘', '`', '´':
		return '\''
	case '“', '”', '«', '»':
		return '"'
	case '–', '—', '‐', '‑':
		return '-'
	}
	return unicode.ToLower(r)
}

// sought are the letters of words, as they are looked for.
func sought(words string, as func(rune) rune) []rune {
	var out []rune
	for _, r := range words {
		if !unicode.IsSpace(r) {
			out = append(out, as(r))
		}
	}
	return out
}

// find finds words on the pages said, or on all; spaces and lines do not
// count.
func (s *session) find(words, pages string) ([]found, error) {
	if strings.TrimSpace(words) == "" {
		return nil, errors.New(ErrInput, "Say the words of the page, in find.")
	}
	if pages == "" {
		pages = "all"
	}
	list, err := listed(pages, s.count)
	if err != nil {
		return nil, err
	}
	var out []found
	for _, n := range list {
		l, err := s.layoutAt(n)
		if err != nil {
			return nil, err
		}
		for _, lines := range l.find(words) {
			out = append(out, found{n, lines})
		}
	}
	if len(out) == 0 {
		return nil, errors.New(ErrInput, strconv.Quote(words)+" is not on "+onPages(pages)+". Give the words exactly as the document has them; a scanned page has none to find: read it with read_document and form true, and fill in the blanks by the numbers drawn on its picture.")
	}
	return out, nil
}

func onPages(pages string) string {
	if pages == "all" {
		return "any page"
	}
	return "pages " + pages
}

// only is the one place where words are; more than one is an error.
func (s *session) only(words, pages string) (found, error) {
	all, err := s.find(words, pages)
	if err != nil {
		return found{}, err
	}
	if len(all) > 1 {
		return found{}, errors.New(ErrInput, strconv.Quote(words)+" is in "+strconv.Itoa(len(all))+" places, the first on page "+strconv.Itoa(all[0].page)+": give more of the words around, or the page.")
	}
	return all[0], nil
}

// find are the lines of each place on the page where words are: as whole
// words, then as parts of others; just so, then but for capitals and the like.
func (l *layout) find(words string) [][]box {
	just := func(r rune) rune { return r }
	for _, whole := range []bool{true, false} {
		for _, as := range []func(rune) rune{just, same} {
			if out := l.match(sought(words, as), as, whole); len(out) > 0 {
				return out
			}
		}
	}
	return nil
}

func (l *layout) match(want []rune, as func(rune) rune, whole bool) [][]box {
	var out [][]box
	for i := 0; i+len(want) <= len(l.glyphs); i++ {
		end := i + len(want)
		run := l.glyphs[i:end]
		if slices.EqualFunc(run, want, func(g glyph, r rune) bool { return as(g.r) == r }) && (!whole || l.parted(i) && l.parted(end)) {
			out = append(out, rows(run))
			i = end - 1
		}
	}
	return out
}

// parted: no word goes on from the letter before the i-th to it.
func (l *layout) parted(i int) bool {
	if i == 0 || i == len(l.glyphs) {
		return true
	}
	a, b := l.glyphs[i-1], l.glyphs[i]
	letter := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	return b.spaced || !letter(a.r) || !letter(b.r) || math.Abs(a.base-b.base) > 3
}

// rows are the boxes of the letters, one a line.
func rows(run []glyph) []box {
	var out []box
	base := math.Inf(1)
	for _, g := range run {
		b := box{g.x0, g.base - 0.22*g.high(), g.x1, max(g.y1, g.base+0.7*g.size)}
		if n := len(out) - 1; n >= 0 && math.Abs(g.base-base) < 3 {
			out[n] = box{min(out[n].x0, b.x0), min(out[n].y0, b.y0), max(out[n].x1, b.x1), max(out[n].y1, b.y1)}
			continue
		}
		base = g.base
		out = append(out, b)
	}
	return out
}

// highlight marks words wherever they are.
func (s *session) highlight(c Change) error {
	all, err := s.find(c.Find, c.Pages)
	if err != nil {
		return err
	}
	if len(all) > 1 {
		s.notes = append(s.notes, strconv.Quote(c.Find)+" was in "+strconv.Itoa(len(all))+" places: all are highlighted.")
	}
	for _, f := range all {
		if err := s.mark(f, c.Text); err != nil {
			return err
		}
	}
	return nil
}

// comment marks words with a note.
func (s *session) comment(c Change) error {
	if strings.TrimSpace(c.Text) == "" {
		return errors.New(ErrInput, "Say the comment, in text.")
	}
	f, err := s.only(c.Find, c.Pages)
	if err != nil {
		return err
	}
	return s.mark(f, c.Text)
}

// mark puts on f a note that says text, one as the user's (Annotate).
func (s *session) mark(f found, text string) error {
	return s.open(f.page, func(page requests.Page) error {
		view, err := s.viewOf(page, f.page)
		if err != nil {
			return err
		}
		n := Note{ID: noteName + strings.ToLower(rand.Text()), Kind: Highlight, Text: text, Author: "Ringil"}
		for _, b := range f.lines {
			n.Quads = append(n.Quads, view.seen(b))
		}
		return s.putOn(page, view, f.page, []Note{n})
	})
}
