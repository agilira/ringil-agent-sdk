// find.go: words of a page found, highlighted, and noted
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/agilira/go-errors"
	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/structs"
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
		if err := s.annotate(f, enums.FPDF_ANNOT_SUBTYPE_HIGHLIGHT, c.Text); err != nil {
			return err
		}
	}
	return nil
}

// comment puts a note next to words, that are marked.
func (s *session) comment(c Change) error {
	if strings.TrimSpace(c.Text) == "" {
		return errors.New(ErrInput, "Say the comment, in text.")
	}
	f, err := s.only(c.Find, c.Pages)
	if err != nil {
		return err
	}
	if err := s.annotate(f, enums.FPDF_ANNOT_SUBTYPE_HIGHLIGHT, ""); err != nil {
		return err
	}
	first := f.lines[0]
	f.lines = []box{{max(first.x0-28, 2), first.y1 - 18, max(first.x0-8, 22), first.y1 + 2}}
	return s.annotate(f, enums.FPDF_ANNOT_SUBTYPE_TEXT, c.Text)
}

// annotate puts a note of a kind on f.
func (s *session) annotate(f found, kind enums.FPDF_ANNOTATION_SUBTYPE, text string) error {
	return s.open(f.page, func(page requests.Page) error {
		view, err := s.viewOf(page, f.page)
		if err != nil {
			return err
		}
		a, err := s.in.FPDFPage_CreateAnnot(&requests.FPDFPage_CreateAnnot{Page: page, Subtype: kind})
		if err != nil {
			return err
		}
		defer func() { _, _ = s.in.FPDFPage_CloseAnnot(&requests.FPDFPage_CloseAnnot{Annotation: a.Annotation}) }()
		s.marks[f.page-1] = true
		n := note{s, a.Annotation, view.up.back()}
		if err := n.look(f.lines, kind == enums.FPDF_ANNOT_SUBTYPE_HIGHLIGHT); err != nil {
			return err
		}
		return n.says(text)
	})
}

// note is one on a page; back turns what is seen into the page's own points.
type note struct {
	s    *session
	is   references.FPDF_ANNOTATION
	back matrix
}

// look places the note over lines, and colours it.
func (n note) look(lines []box, over bool) error {
	all := lines[0]
	for _, b := range lines {
		all = box{min(all.x0, b.x0), min(all.y0, b.y0), max(all.x1, b.x1), max(all.y1, b.y1)}
		if !over {
			continue
		}
		q := n.corners(b)
		if _, err := n.s.in.FPDFAnnot_AppendAttachmentPoints(&requests.FPDFAnnot_AppendAttachmentPoints{Annotation: n.is, AttachmentPoints: q}); err != nil {
			return err
		}
	}
	all = all.through(n.back)
	if _, err := n.s.in.FPDFAnnot_SetRect(&requests.FPDFAnnot_SetRect{Annotation: n.is, Rect: structs.FPDF_FS_RECTF{Left: float32(all.x0), Bottom: float32(all.y0), Right: float32(all.x1), Top: float32(all.y1)}}); err != nil {
		return err
	}
	if _, err := n.s.in.FPDFAnnot_SetFlags(&requests.FPDFAnnot_SetFlags{Annotation: n.is, Flags: enums.FPDF_ANNOT_FLAG_PRINT}); err != nil {
		return err
	}
	_, err := n.s.in.FPDFAnnot_SetColor(&requests.FPDFAnnot_SetColor{Annotation: n.is, ColorType: enums.FPDFANNOT_COLORTYPE_Color, R: 255, G: 212, B: 0, A: 255})
	return err
}

// corners are those of b, on the page: top left, top right, bottom left,
// bottom right.
func (n note) corners(b box) structs.FPDF_FS_QUADPOINTSF {
	at := func(x, y float64) (float32, float32) {
		x, y = n.back.of(x, y)
		return float32(x), float32(y)
	}
	var q structs.FPDF_FS_QUADPOINTSF
	q.X1, q.Y1 = at(b.x0, b.y1)
	q.X2, q.Y2 = at(b.x1, b.y1)
	q.X3, q.Y3 = at(b.x0, b.y0)
	q.X4, q.Y4 = at(b.x1, b.y0)
	return q
}

// says gives the note its text.
func (n note) says(text string) error {
	if text == "" {
		return nil
	}
	_, err := n.s.in.FPDFAnnot_SetStringValue(&requests.FPDFAnnot_SetStringValue{Annotation: n.is, Key: "Contents", Value: text})
	return err
}
