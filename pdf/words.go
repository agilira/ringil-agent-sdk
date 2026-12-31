// words.go: a page's words as one reads them, its blanks numbered
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"cmp"
	"context"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agilira/go-errors"
	"github.com/klippa-app/go-pdfium/requests"
)

// maxReading bounds the time blanks are looked for: 700 pages or so.
const maxReading = 20 * time.Second

// ReadBlanks is the text of the pages said, each blank to fill in numbered
// where it is: {1.5} to write on, {1.5:16} for 16 letters, {1.5?} to tick;
// with how many blanks there are.
func ReadBlanks(ctx context.Context, r io.ReaderAt, size int64, pages string) (string, int, error) {
	count := 0
	text, err := with(ctx, r, size, func(s *session) (string, error) {
		list, err := listed(pages, s.count)
		if err != nil {
			return "", err
		}
		var out strings.Builder
		scans, began := 0, time.Now()
		for _, n := range list {
			if scans == maxScanned {
				out.WriteString("[From page " + strconv.Itoa(n) + " on, not looked at: too many scanned pages. Take those pages in a PDF of their own.]\n")
				break
			}
			if time.Since(began) > maxReading {
				out.WriteString("[From page " + strconv.Itoa(n) + " on, not looked at: the PDF is too long. Take the pages of the form in a PDF of their own.]\n")
				break
			}
			l, err := s.layoutAt(n)
			if err != nil {
				return "", err
			}
			if l.scan {
				scans++
			}
			blanks := l.blanks()
			count += len(blanks)
			out.WriteString("## Page " + strconv.Itoa(n) + "\n" + l.words(n, blanks) + "\n")
		}
		return out.String(), nil
	})
	return text, count, err
}

// layoutAt is the layout of page n.
func (s *session) layoutAt(n int) (l *layout, err error) {
	err = s.open(n, func(page requests.Page) error {
		l, err = s.layoutOf(page, n)
		return err
	})
	return l, err
}

// open gives do page n.
func (s *session) open(n int, do func(requests.Page) error) (err error) {
	if err := s.ctx.Err(); err != nil {
		return err
	}
	got, err := s.in.FPDF_LoadPage(&requests.FPDF_LoadPage{Document: s.doc, Index: n - 1})
	if err != nil {
		return err
	}
	defer s.after(&err, func() error {
		_, err := s.in.FPDF_ClosePage(&requests.FPDF_ClosePage{Page: got.Page})
		return err
	})
	return do(requests.Page{ByReference: &got.Page})
}

// piece is something in a row: letters, or a blank.
type piece struct {
	box
	base float64
	text string
	hole bool // a blank
	far  bool // a space comes before it
}

// words are the rows of page n, from the top, its blanks in them.
func (l *layout) words(n int, blanks []blank) string {
	all, aside := l.letters(blanks)
	if aside {
		return "[This page is seen on its side: turn it first, and read it again.]\n"
	}
	if l.scan && len(all) == 0 && len(blanks) > 0 {
		return "[A scan: " + strconv.Itoa(len(blanks)) + " blanks, from " + blanks[0].name(n, 0) + " to " + blanks[len(blanks)-1].name(n, len(blanks)-1) + ". Their numbers are drawn on its picture, in red on yellow, each where the writing begins: look at which is by the words you want, and give it as the name to fill. They are found by sight: a number on printed words is no place to write on, and a place with no number cannot be filled in here: tell the user which.]\n"
	}
	for i, b := range blanks {
		all = append(all, piece{box: b.box, base: b.base, text: b.name(n, i), hole: true})
	}
	slices.SortStableFunc(all, func(a, b piece) int { return cmp.Compare(b.base, a.base) })
	var out strings.Builder
	for i := 0; i < len(all); {
		j := i + 1
		for j < len(all) && all[i].base-all[j].base < 4 {
			j++
		}
		row := all[i:j]
		slices.SortStableFunc(row, func(a, b piece) int { return cmp.Compare(a.x0, b.x0) })
		out.WriteString(line(row) + "\n")
		i = j
	}
	return out.String()
}

// letters are those of the page but for the dots of its blanks; aside, most
// of them do not stand upright.
func (l *layout) letters(blanks []blank) (all []piece, aside bool) {
	turned := 0
	for _, g := range l.glyphs {
		switch {
		case g.aside:
			turned++
		case g.r != 0 && !slices.ContainsFunc(blanks, func(b blank) bool { return b.over(g) }):
			all = append(all, piece{box: g.box, base: g.base, text: string(g.r), far: g.spaced})
		}
	}
	return all, 2*turned > len(l.glyphs)
}

// over: g is one of the dots b is made of.
func (b blank) over(g glyph) bool {
	x := (g.x0 + g.x1) / 2
	return dotted(g.r) && math.Abs(g.base-b.base) < 3 && x > b.x0 && x < b.x1
}

func (b blank) name(page, i int) string {
	id := "{" + strconv.Itoa(page) + "." + strconv.Itoa(i+1)
	switch b.kind {
	case blankTick:
		return id + "?}"
	case blankComb:
		return id + ":" + strconv.Itoa(len(b.cells)) + "}"
	}
	return id + "}"
}

// line is a row of pieces, spaced as they are.
func line(row []piece) string {
	var out strings.Builder
	for i, p := range row {
		if i > 0 {
			gap := p.x0 - row[i-1].x1
			switch {
			case gap > 12:
				out.WriteString("   ")
			case p.far || p.hole || row[i-1].hole || gap > 4:
				out.WriteString(" ")
			}
		}
		out.WriteString(p.text)
	}
	return out.String()
}

// IsBlank: name is the number of a blank, as ReadBlanks gives them.
func IsBlank(name string) bool {
	_, _, ok := blankNumber(name)
	return ok
}

// blankNumber takes "1.5" apart.
func blankNumber(name string) (page, at int, ok bool) {
	a, b, _ := strings.Cut(strings.Trim(name, "{}? "), ".")
	b, _, _ = strings.Cut(b, ":")
	page, err := strconv.Atoi(a)
	at, err2 := strconv.Atoi(b)
	return page, at, err == nil && err2 == nil && page > 0 && at > 0
}

// blankAt is the blank called name, and its page. All are numbered as the
// page was before anything was written on it.
func (s *session) blankAt(name string) (blank, int, error) {
	n, at, ok := blankNumber(name)
	if !ok || n > s.count {
		return blank{}, 0, errors.New(ErrInput, "There is no blank "+strconv.Quote(name)+".")
	}
	if s.paged {
		return blank{}, 0, errors.New(ErrInput, "Fill in the blanks first, and turn or move the pages after: their numbers are of the pages as read.")
	}
	all, ok := s.blanks[n]
	if !ok {
		l, err := s.layoutAt(n)
		if err != nil {
			return blank{}, 0, err
		}
		if s.blanks == nil {
			s.blanks = map[int][]blank{}
		}
		all = l.blanks()
		s.blanks[n] = all
	}
	if at > len(all) {
		return blank{}, 0, errors.New(ErrInput, "There is no blank "+strconv.Quote(name)+": page "+strconv.Itoa(n)+" has "+strconv.Itoa(len(all))+".")
	}
	return all[at-1], n, nil
}
