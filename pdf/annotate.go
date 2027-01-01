// annotate.go: notes put on the pages of a PDF, changed and taken off
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agilira/go-errors"
	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/structs"

	"github.com/agilira/ringil-agent-sdk/internal/pdfengine"
)

const (
	// maxNotes bounds the notes of one change, maxQuads the lines of one,
	// maxPoints the points of those drawn, maxSaid what it says.
	maxNotes  = 1000
	maxQuads  = 2000
	maxPoints = 100_000
	maxSaid   = 20_000
	// marker is the color of a note when none is given.
	marker = "#ffd400"
	// stroke is how thick a note's lines are; icon the side of the sign of
	// one that is at a point, in points.
	stroke = 2.0
	icon   = 18.0
)

// NotesChange is what is done to the notes of a PDF, all of it or nothing.
type NotesChange struct {
	Add    []Note       `json:"add"`
	Change []NoteChange `json:"change"`
	Remove []string     `json:"remove"`
}

// NoteChange changes the note ID names: what is nil stays.
type NoteChange struct {
	ID    string      `json:"id"`
	Text  *string     `json:"text"`
	Color *string     `json:"color"`
	Quads []Rect      `json:"quads"`
	Rect  *Rect       `json:"rect"`
	Lines [][]float64 `json:"lines"`
}

// Annotate makes the change c: the PDF with it, and its notes as they are then.
// What is not a note made here is never touched.
func Annotate(ctx context.Context, r io.ReaderAt, size int64, c NotesChange) (Result, error) {
	if len(c.Add)+len(c.Change)+len(c.Remove) == 0 {
		return Result{}, errors.New(ErrInput, "No change was given.")
	}
	if err := c.check(size); err != nil {
		return Result{}, err
	}
	// looked at, and then opened again to be written: to look at a form gives
	// its fields a look they had not
	pages, err := with(ctx, r, size, func(s *session) (map[int]*pageNotes, error) {
		if err := s.allowed([]Change{{Action: "comment"}}, Options{}); err != nil {
			return nil, err
		}
		all, err := s.noted()
		if err != nil {
			return nil, err
		}
		return c.byPage(all, s.count)
	})
	if err != nil {
		return Result{}, err
	}
	return with(ctx, r, size, func(s *session) (Result, error) {
		for n := 1; n <= s.count; n++ {
			if p := pages[n]; p != nil {
				if err := s.renote(n, p); err != nil {
					return Result{}, err
				}
			}
		}
		return s.result()
	})
}

// check is what is refused before a PDF of that size is opened.
func (c NotesChange) check(size int64) error {
	if len(c.Add)+len(c.Change)+len(c.Remove) > maxNotes {
		return errors.New(ErrInput, "Too many notes at once.")
	}
	if size > maxNoted {
		return errors.New(pdfengine.ErrTooLarge, "This PDF is too large for notes.")
	}
	return c.checkPoints()
}

// checkPoints rejects ink changes whose combined line or point count exceeds
// the per-request bounds, without concatenating slices.
func (c NotesChange) checkPoints() error {
	total, err := 0, error(nil)
	for _, n := range c.Add {
		if total, err = pointsOf(n.Lines, total); err != nil {
			return err
		}
	}
	for _, x := range c.Change {
		if total, err = pointsOf(x.Lines, total); err != nil {
			return err
		}
	}
	return nil
}

// pointsOf is total and the points of lines: an error when they are too many.
func pointsOf(lines [][]float64, total int) (int, error) {
	if len(lines) > maxQuads {
		return 0, errors.New(ErrInput, "What was drawn by hand is too long.")
	}
	for _, line := range lines {
		total += len(line) / 2
		if total > maxPoints {
			return 0, errors.New(ErrInput, "What was drawn by hand is too long.")
		}
	}
	return total, nil
}

// pageNotes is what is done to the notes of a page.
type pageNotes struct {
	put   []Note         // new
	off   []int          // the annotations that go, by number
	text  map[int]string // those that say something else, and no more
	again map[int]Note   // and those that look another way
}

// sortedOut is a change as it is sorted out, page by page; all are the notes
// there are, done those it has changed already.
type sortedOut struct {
	pages map[int]*pageNotes
	all   []noteAt
	done  map[string]bool
}

// byPage is the change page by page, all being the notes there are.
func (c NotesChange) byPage(all []noteAt, count int) (map[int]*pageNotes, error) {
	to := sortedOut{pages: map[int]*pageNotes{}, all: all, done: map[string]bool{}}
	for _, x := range c.Change {
		if err := to.change(x); err != nil {
			return nil, err
		}
	}
	for _, id := range c.Remove {
		was, err := to.take(id)
		if err != nil {
			return nil, err
		}
		p := to.on(was.Page)
		p.off = append(p.off, was.index)
	}
	for _, n := range c.Add {
		if n.Page < 1 || n.Page > count {
			return nil, errors.New(ErrInput, "There is no page "+strconv.Itoa(n.Page)+": the PDF has "+strconv.Itoa(count)+".")
		}
		n.ID = noteName + strings.ToLower(rand.Text())
		p := to.on(n.Page)
		p.put = append(p.put, n)
	}
	return to.pages, nil
}

func (to sortedOut) on(n int) *pageNotes {
	if to.pages[n] == nil {
		to.pages[n] = &pageNotes{text: map[int]string{}, again: map[int]Note{}}
	}
	return to.pages[n]
}

// take is the note id, to be changed: one of ours, and once.
func (to sortedOut) take(id string) (noteAt, error) {
	i := slices.IndexFunc(to.all, func(n noteAt) bool { return n.ID == id })
	switch {
	case i < 0:
		return noteAt{}, errors.New(ErrInput, "There is no note "+strconv.Quote(id)+".")
	case !to.all[i].Mine:
		return noteAt{}, errors.New(ErrInput, "The note "+strconv.Quote(id)+" was made with another program: it is not changed here.")
	case to.done[id]:
		return noteAt{}, errors.New(ErrInput, "The note "+strconv.Quote(id)+" is changed twice.")
	}
	to.done[id] = true
	return to.all[i], nil
}

// change sorts out x.
func (to sortedOut) change(x NoteChange) error {
	was, err := to.take(x.ID)
	if err != nil {
		return err
	}
	now, err := x.of(was.Note)
	if err != nil {
		return err
	}
	p := to.on(now.Page)
	if x.Color == nil && !x.moves() {
		p.text[was.index] = now.Text
		return nil
	}
	p.again[was.index] = now
	return nil
}

// moves: x puts the note in another place.
func (x NoteChange) moves() bool { return x.Quads != nil || x.Rect != nil || x.Lines != nil }

// placeOf: x gives the place a note of the kind has, or none.
func (x NoteChange) placeOf(kind string) bool {
	switch kind {
	case Highlight:
		return x.Lines == nil && (x.Rect == nil || x.Quads != nil)
	case Ink:
		return x.Quads == nil && (x.Rect == nil || x.Lines != nil)
	}
	return x.Quads == nil && x.Lines == nil
}

// of is the note n with the change x.
func (x NoteChange) of(n Note) (Note, error) {
	if !x.placeOf(n.Kind) {
		return n, errors.New(ErrInput, "That is not the place of a note of kind "+n.Kind+".")
	}
	if x.Text != nil {
		n.Text = *x.Text
	}
	if x.Color != nil {
		n.Color = *x.Color
	}
	if x.Quads != nil {
		n.Quads = x.Quads
	}
	if x.Lines != nil {
		n.Lines = x.Lines
	}
	if x.Rect != nil {
		n.Rect = *x.Rect
	}
	return n, nil
}

// renote does to the notes of page n what p says.
func (s *session) renote(n int, p *pageNotes) error {
	return s.open(n, func(page requests.Page) error {
		view, err := s.viewOf(page, n)
		if err != nil {
			return err
		}
		for i, text := range p.text {
			if err := s.retext(page, i, text); err != nil {
				return err
			}
		}
		for i, x := range p.again {
			if err := s.remake(page, view, i, x, p); err != nil {
				return err
			}
		}
		if err := s.takeOff(page, p.off); err != nil {
			return err
		}
		return s.putOn(page, view, n, p.put)
	})
}

// retext has the i-th annotation of the page say text.
func (s *session) retext(page requests.Page, i int, text string) error {
	if len(text) > maxSaid {
		return errLong
	}
	return s.annotation(page, i, func(a references.FPDF_ANNOTATION) error {
		return note{s: s, is: a}.resay(text)
	})
}

// remake has the i-th annotation of the page look as x. It stays the one it is,
// as others may have answered it; one that cannot goes, and another is put.
func (s *session) remake(page requests.Page, view *layout, i int, x Note, p *pageNotes) error {
	d, err := x.drawn(view)
	if err != nil {
		return err
	}
	return s.annotation(page, i, func(a references.FPDF_ANNOTATION) error {
		t := note{s, a, view.up.back()}
		if noteKinds[d.subtype][1] != x.As || t.quads() > len(d.quads) {
			p.off, p.put = append(p.off, i), append(p.put, x)
			return nil
		}
		// with a look it takes no color
		if _, err := s.in.FPDFAnnot_SetAP(&requests.FPDFAnnot_SetAP{Annotation: a, AppearanceMode: enums.FPDF_ANNOT_APPEARANCEMODE_NORMAL}); err != nil {
			return err
		}
		if d.subtype == enums.FPDF_ANNOT_SUBTYPE_INK {
			if _, err := s.in.FPDFAnnot_RemoveInkList(&requests.FPDFAnnot_RemoveInkList{Annotation: a}); err != nil {
				return err
			}
		}
		if err := t.resay(x.Text); err != nil {
			return err
		}
		return t.look(d)
	})
}

// windowOf is the number of the window a, the i-th of the page, opens in; -1
// for none. What a PDF made to deceive says is one, and is not, stays.
func (s *session) windowOf(page requests.Page, a references.FPDF_ANNOTATION) int {
	w, err := s.in.FPDFAnnot_GetLinkedAnnot(&requests.FPDFAnnot_GetLinkedAnnot{Annotation: a, Key: "Popup"})
	if err != nil {
		return -1
	}
	defer s.shut(w.LinkedAnnotation)
	kind, err := s.in.FPDFAnnot_GetSubtype(&requests.FPDFAnnot_GetSubtype{Annotation: w.LinkedAnnotation})
	if err != nil || kind.Subtype != enums.FPDF_ANNOT_SUBTYPE_POPUP || !s.parentIs(page, w.LinkedAnnotation, a) {
		return -1
	}
	return s.indexOf(page, w.LinkedAnnotation)
}

func (s *session) indexOf(page requests.Page, a references.FPDF_ANNOTATION) int {
	at, err := s.in.FPDFPage_GetAnnotIndex(&requests.FPDFPage_GetAnnotIndex{Page: page, Annotation: a})
	if err != nil {
		return -1
	}
	return at.Index
}

// parentIs: the window is a's, or does not say whose.
func (s *session) parentIs(page requests.Page, window, a references.FPDF_ANNOTATION) bool {
	of, err := s.in.FPDFAnnot_GetLinkedAnnot(&requests.FPDFAnnot_GetLinkedAnnot{Annotation: window, Key: "Parent"})
	if err != nil {
		return true
	}
	defer s.shut(of.LinkedAnnotation)
	return s.indexOf(page, of.LinkedAnnotation) == s.indexOf(page, a)
}

// takeOff takes the annotations off the page, with the windows they open in.
func (s *session) takeOff(page requests.Page, off []int) error {
	all := slices.Clone(off)
	for _, i := range off {
		err := s.annotation(page, i, func(a references.FPDF_ANNOTATION) error {
			if at := s.windowOf(page, a); at >= 0 {
				all = append(all, at)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	slices.Sort(all)
	for _, i := range slices.Backward(slices.Compact(all)) { // the last first: the others keep their numbers
		if _, err := s.in.FPDFPage_RemoveAnnot(&requests.FPDFPage_RemoveAnnot{Page: page, Index: i}); err != nil {
			return err
		}
	}
	return nil
}

// putOn puts notes on page n, open as page and seen as view.
func (s *session) putOn(page requests.Page, view *layout, n int, all []Note) error {
	for _, x := range all {
		d, err := x.drawn(view)
		if err != nil {
			return err
		}
		if err := s.make(page, view, x, d); err != nil {
			return err
		}
	}
	s.marks[n-1] = true
	return nil
}

// drawn is a note as it goes on the page: where, and what draws it.
type drawn struct {
	subtype enums.FPDF_ANNOTATION_SUBTYPE
	rect    box
	quads   []box
	lines   [][][2]float64
	rgb     [3]uint
	look    string
}

// drawn is how n goes on a page seen as view, an error when it cannot.
func (n Note) drawn(view *layout) (drawn, error) {
	var d drawn
	var err error
	if d.rgb, err = colored(n.Color); err != nil {
		return d, err
	}
	if len(n.Text) > maxSaid || len(n.Author) > maxSaid {
		return d, errLong
	}
	switch n.Kind {
	case Highlight:
		err = d.highlight(n, view)
	case Area:
		err = d.area(n, view)
	case Ink:
		err = d.ink(n, view)
	default:
		err = errors.New(ErrInput, "There is no note of kind "+strconv.Quote(n.Kind)+".")
	}
	return d, err
}

// colored reads #rrggbb.
func colored(s string) ([3]uint, error) {
	if s == "" {
		s = marker
	}
	v, err := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 32)
	if err != nil || len(s) != 7 || s[0] != '#' {
		return [3]uint{}, errors.New(ErrInput, "A color is written #rrggbb.")
	}
	return [3]uint{uint(v >> 16 & 255), uint(v >> 8 & 255), uint(v & 255)}, nil
}

var (
	errPlace = errors.New(ErrInput, "The note is not on the page.")
	errLong  = errors.New(ErrInput, "The text of a note is too long.")
)

// on is the part of r that is on the page; false for none, or for no place.
func (l *layout) on(r Rect) (box, bool) {
	for _, v := range r {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return box{}, false
		}
	}
	b := l.placed(r)
	if b.x1 < 0 || b.y1 < 0 || b.x0 > l.wide || b.y0 > l.high {
		return b, false
	}
	return box{max(b.x0, 0), max(b.y0, 0), min(b.x1, l.wide), min(b.y1, l.high)}, true
}

func (d *drawn) highlight(n Note, view *layout) error {
	d.subtype = enums.FPDF_ANNOT_SUBTYPE_HIGHLIGHT
	if len(n.Quads) > maxQuads {
		return errors.New(ErrInput, "A note marks too many lines.")
	}
	for _, r := range n.Quads {
		if b, ok := view.on(r); ok && b.wide() > 0.1 && b.high() > 0.1 {
			d.quads = append(d.quads, b)
		}
	}
	if len(d.quads) == 0 {
		return errPlace
	}
	d.rect = d.quads[0]
	var look strings.Builder
	look.WriteString(d.fill())
	for _, b := range d.quads {
		fmt.Fprintf(&look, "%.2f %.2f %.2f %.2f re ", b.x0, b.y0, b.wide(), b.high())
		d.rect = box{min(d.rect.x0, b.x0), min(d.rect.y0, b.y0), max(d.rect.x1, b.x1), max(d.rect.y1, b.y1)}
	}
	look.WriteByte('f')
	d.look = look.String()
	return nil
}

// area is a box around a place, or for a point, or what is no larger than the
// sign, a sign there.
func (d *drawn) area(n Note, view *layout) error {
	b, ok := view.on(n.Rect)
	if !ok || n.Rect == (Rect{}) { // none was given
		return errPlace
	}
	if b.wide() > icon+0.1 || b.high() > icon+0.1 {
		d.subtype = enums.FPDF_ANNOT_SUBTYPE_SQUARE
		if grow := stroke*2 - b.wide(); grow > 0 { // thinner than its own sides
			b.x0, b.x1 = b.x0-grow/2, b.x1+grow/2
		}
		if grow := stroke*2 - b.high(); grow > 0 {
			b.y0, b.y1 = b.y0-grow/2, b.y1+grow/2
		}
		d.rect = b
		d.look = d.pen() + fmt.Sprintf("%.2f %.2f %.2f %.2f re S", b.x0+stroke/2, b.y0+stroke/2, b.wide()-stroke, b.high()-stroke)
		return nil
	}
	d.subtype = enums.FPDF_ANNOT_SUBTYPE_TEXT
	x, y := max(0, min(b.x0, view.wide-icon)), min(view.high, max(b.y1, icon))
	d.rect = box{x, y - icon, x + icon, y}
	d.look = d.sign()
	return nil
}

// pen takes the color, and how thick it draws.
func (d *drawn) pen() string {
	return fmt.Sprintf("%.3f %.3f %.3f RG %.1f w 1 J 1 j ", float64(d.rgb[0])/255, float64(d.rgb[1])/255, float64(d.rgb[2])/255, stroke)
}

// fill takes the color, to fill with it.
func (d *drawn) fill() string {
	return fmt.Sprintf("%.3f %.3f %.3f rg ", float64(d.rgb[0])/255, float64(d.rgb[1])/255, float64(d.rgb[2])/255)
}

// sign draws what is said in a balloon: with three lines in it.
func (d *drawn) sign() string {
	x, y := d.rect.x0, d.rect.y0
	out := d.fill() + "0.25 0.25 0.25 RG 1 w 1 j "
	for i, p := range [][2]float64{{1, 5}, {1, 17}, {17, 17}, {17, 5}, {9, 5}, {5, 1}, {5, 5}} {
		out += fmt.Sprintf("%.2f %.2f %s ", x+p[0], y+p[1], map[bool]string{true: "m", false: "l"}[i == 0])
	}
	out += "h B "
	for _, h := range []float64{14, 11, 8} {
		out += fmt.Sprintf("%.2f %.2f m %.2f %.2f l S ", x+4, y+h, x+14, y+h)
	}
	return out
}

func (d *drawn) ink(n Note, view *layout) error {
	d.subtype = enums.FPDF_ANNOT_SUBTYPE_INK
	points, err := pointsOf(n.Lines, 0)
	if err != nil {
		return err
	}
	if points == 0 {
		return errPlace
	}
	out := box{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	var look strings.Builder
	look.WriteString(d.pen())
	seen := false
	for _, line := range n.Lines {
		at, err := view.path(line)
		if err != nil {
			return err
		}
		seen = seen || slices.ContainsFunc(at, view.inside)
		for i, p := range at {
			out = box{min(out.x0, p[0]), min(out.y0, p[1]), max(out.x1, p[0]), max(out.y1, p[1])}
			op := 'l'
			if i == 0 {
				op = 'm'
			}
			fmt.Fprintf(&look, "%.2f %.2f %c ", p[0], p[1], op)
		}
		look.WriteString("S ")
		d.lines = append(d.lines, at)
	}
	if !seen {
		return errPlace
	}
	d.look, d.rect = look.String(), box{out.x0 - stroke, out.y0 - stroke, out.x1 + stroke, out.y1 + stroke}
	return nil
}

// inside: p is on the page, and not at its side, where what is out of it ends.
func (l *layout) inside(p [2]float64) bool {
	return p[0] > 0 && p[1] > 0 && p[0] < l.wide && p[1] < l.high
}

// path is a line drawn by hand, x, y, x, y..., where it is on the page: a hand
// that goes out of it stops at its side.
func (l *layout) path(line []float64) ([][2]float64, error) {
	if len(line) < 2 || len(line)%2 != 0 {
		return nil, errors.New(ErrInput, "A line is x, y, x, y...")
	}
	for _, v := range line {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, errPlace
		}
	}
	at := make([][2]float64, 0, len(line)/2)
	for i := 0; i < len(line); i += 2 {
		at = append(at, [2]float64{min(max(line[i], 0), l.wide), min(max(l.high-line[i+1], 0), l.high)})
	}
	if len(at) == 1 { // a dot
		at = append(at, at[0])
	}
	return at, nil
}

// make makes the note n on the page, as d.
func (s *session) make(page requests.Page, view *layout, n Note, d drawn) error {
	made, err := s.in.FPDFPage_CreateAnnot(&requests.FPDFPage_CreateAnnot{Page: page, Subtype: d.subtype})
	if err != nil {
		return err
	}
	defer s.shut(made.Annotation)
	t := note{s, made.Annotation, view.up.back()}
	if _, err := s.in.FPDFAnnot_SetFlags(&requests.FPDFAnnot_SetFlags{Annotation: t.is, Flags: enums.FPDF_ANNOT_FLAG_PRINT}); err != nil {
		return err
	}
	if err := t.say(n); err != nil {
		return err
	}
	return t.look(d)
}

// look has the note, that has no look yet, be as d.
func (t note) look(d drawn) error {
	if err := t.place(d); err != nil {
		return err
	}
	opaque := uint(255)
	if d.subtype == enums.FPDF_ANNOT_SUBTYPE_HIGHLIGHT {
		opaque = seeThrough
	}
	// the color before the look: the engine takes none after
	if _, err := t.s.in.FPDFAnnot_SetColor(&requests.FPDFAnnot_SetColor{Annotation: t.is, ColorType: enums.FPDFANNOT_COLORTYPE_Color, R: d.rgb[0], G: d.rgb[1], B: d.rgb[2], A: opaque}); err != nil {
		return err
	}
	m := t.back
	if opaque == seeThrough {
		d.look = "/GS gs " + d.look
	}
	look := fmt.Sprintf("q %g %g %g %g %.2f %.2f cm %s Q", m.A, m.B, m.C, m.D, m.E, m.F, d.look)
	_, err := t.s.in.FPDFAnnot_SetAP(&requests.FPDFAnnot_SetAP{Annotation: t.is, AppearanceMode: enums.FPDF_ANNOT_APPEARANCEMODE_NORMAL, Value: &look})
	if err == nil && opaque == seeThrough {
		t.s.shades++
	}
	return err
}

// note is one on a page; back turns what is seen into the page's own points.
type note struct {
	s    *session
	is   references.FPDF_ANNOTATION
	back matrix
}

// place puts the note where d says.
func (t note) place(d drawn) error {
	b := d.rect.through(t.back)
	if _, err := t.s.in.FPDFAnnot_SetRect(&requests.FPDFAnnot_SetRect{Annotation: t.is, Rect: structs.FPDF_FS_RECTF{Left: float32(b.x0), Bottom: float32(b.y0), Right: float32(b.x1), Top: float32(b.y1)}}); err != nil {
		return err
	}
	if err := t.mark(d.quads); err != nil {
		return err
	}
	for _, line := range d.lines {
		at := make([]structs.FPDF_FS_POINTF, len(line))
		for i, p := range line {
			x, y := t.back.of(p[0], p[1])
			at[i] = structs.FPDF_FS_POINTF{X: float32(x), Y: float32(y)}
		}
		if _, err := t.s.in.FPDFAnnot_AddInkStroke(&requests.FPDFAnnot_AddInkStroke{Annotation: t.is, Points: at}); err != nil {
			return err
		}
	}
	if d.subtype == enums.FPDF_ANNOT_SUBTYPE_TEXT || d.subtype == enums.FPDF_ANNOT_SUBTYPE_HIGHLIGHT {
		return nil
	}
	_, err := t.s.in.FPDFAnnot_SetBorder(&requests.FPDFAnnot_SetBorder{Annotation: t.is, BorderWidth: stroke})
	return err
}

// mark has the note mark the places all, in the place of those it marks.
func (t note) mark(all []box) error {
	had := t.quads()
	for i, q := range all {
		var err error
		if i < had {
			_, err = t.s.in.FPDFAnnot_SetAttachmentPoints(&requests.FPDFAnnot_SetAttachmentPoints{Annotation: t.is, Index: uint64(i), AttachmentPoints: t.corners(q)}) // #nosec G115 -- i is no less than 0
		} else {
			_, err = t.s.in.FPDFAnnot_AppendAttachmentPoints(&requests.FPDFAnnot_AppendAttachmentPoints{Annotation: t.is, AttachmentPoints: t.corners(q)})
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// quads is how many places the note marks now.
func (t note) quads() int {
	c, err := t.s.in.FPDFAnnot_CountAttachmentPoints(&requests.FPDFAnnot_CountAttachmentPoints{Annotation: t.is})
	if err != nil {
		return 0
	}
	return int(min(c.Count, math.MaxInt32)) // #nosec G115 -- bounded
}

// corners are those of b, on the page: top left, top right, bottom left,
// bottom right.
func (t note) corners(b box) structs.FPDF_FS_QUADPOINTSF {
	at := func(x, y float64) (float32, float32) {
		x, y = t.back.of(x, y)
		return float32(x), float32(y)
	}
	var q structs.FPDF_FS_QUADPOINTSF
	q.X1, q.Y1 = at(b.x0, b.y1)
	q.X2, q.Y2 = at(b.x1, b.y1)
	q.X3, q.Y3 = at(b.x0, b.y0)
	q.X4, q.Y4 = at(b.x1, b.y0)
	return q
}

// say gives the note its name, its text, who wrote it and when.
func (t note) say(n Note) error {
	var all [][2]string
	for _, v := range [][2]string{{"NM", n.ID}, {"Contents", n.Text}, {"T", n.Author}, {"M", now()}} {
		if v[1] != "" {
			all = append(all, v)
		}
	}
	return t.write(all)
}

// now is the time as a PDF writes it.
func now() string { return time.Now().UTC().Format("D:20060102150405Z") }

// resay has the note, there already, say text: also in the form with styles
// another program may have given it, that it would show first.
func (t note) resay(text string) error {
	all := [][2]string{{"Contents", text}, {"M", now()}}
	if t.s.says(t.is, "RC") != "" {
		var b strings.Builder
		_ = xml.EscapeText(&b, []byte(text))
		all = append(all, [2]string{"RC", `<?xml version="1.0"?><body xmlns="http://www.w3.org/1999/xhtml"><p>` + b.String() + `</p></body>`})
	}
	return t.write(all)
}

func (t note) write(all [][2]string) error {
	for _, v := range all {
		if _, err := t.s.in.FPDFAnnot_SetStringValue(&requests.FPDFAnnot_SetStringValue{Annotation: t.is, Key: v[0], Value: strings.ReplaceAll(v[1], "\x00", "")}); err != nil {
			return err
		}
	}
	return nil
}

// A look we write has nothing of its own to draw with but what the engine gives
// it, and that lays a highlight over the words: it is asked for with an opacity
// no other has, faint by nothing the eye sees, and told by that in the file the
// engine writes. There it is made to darken what is under it, in as many
// letters: words are seen through it. The engine's own look for a highlight
// would do, but it gives one, asked or not, to every field of the page too
// (1/1/2027).
const seeThrough = 254

var (
	laidOver  = []byte("<</GS<</AIS false/BM/Normal/CA .99607843/Type/ExtGState/ca .99607843>>")
	laidUnder = bytes.Replace(laidOver, []byte("Normal"), []byte("Darken"), 1)
)

// seenThrough is data, as the engine wrote it, with the words seen through the
// highlights just made, the last of their kind: what is new is written last. An
// error when they would not be.
func (s *session) seenThrough(data []byte) ([]byte, error) {
	if s.shades == 0 {
		return data, nil
	}
	end := len(data)
	for range s.shades {
		if end = bytes.LastIndex(data[:end], laidOver); end < 0 {
			return nil, errors.New(ErrInput, "The words could not be highlighted: nothing was written.")
		}
		copy(data[end:], laidUnder)
	}
	return data, nil
}
