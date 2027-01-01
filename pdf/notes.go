// notes.go: the notes on the pages of a PDF, read
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agilira/go-errors"
	"github.com/klippa-app/go-pdfium/enums"
	pdfiumerrors "github.com/klippa-app/go-pdfium/errors"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"github.com/agilira/ringil-agent-sdk/internal/pdfengine"
)

// The kinds of a note.
const (
	Highlight = "highlight" // words marked
	Area      = "area"      // a place of the page
	Ink       = "ink"       // drawn by hand
)

// Rect is a place on a page as it is seen, turned and cut: left, top, right,
// bottom, in points from its top left.
type Rect [4]float64

// UnmarshalJSON takes four numbers, no fewer and no more.
func (r *Rect) UnmarshalJSON(data []byte) error {
	var all []float64
	if err := json.Unmarshal(data, &all); err != nil {
		return err
	}
	if len(all) != len(r) {
		return stderrors.New("a place is four numbers")
	}
	copy(r[:], all)
	return nil
}

// Note is one on a page: an annotation of the PDF, that other programs show
// too.
type Note struct {
	ID    string `json:"id"`
	Page  int    `json:"page"`
	Kind  string `json:"kind"`
	Quads []Rect `json:"quads,omitempty"` // a highlight's, one a line
	Rect  Rect   `json:"rect"`
	// Lines are those drawn by hand: x, y, x, y...
	Lines  [][]float64 `json:"lines,omitempty"`
	Words  string      `json:"words"` // of the page, under it
	Text   string      `json:"text"`
	Author string      `json:"author"`
	At     time.Time   `json:"at,omitzero"`
	Color  string      `json:"color"`
	// Mine: made here, and so changed here; another program's is only read.
	Mine bool `json:"mine"`

	// As is the kind it has in the file, such as StrikeOut; Wide and High
	// are the page's.
	As         string  `json:"-"`
	Wide, High float64 `json:"-"`
}

// noteName begins the names of the notes made here.
const noteName = "ringil-"

// The reasons why notes cannot be put on a PDF, "" for none.
const (
	WhySigned   = "signed"
	WhyLocked   = "locked"
	WhyPassword = "password"
	WhyBroken   = "broken"
	WhyTooLarge = "too_large"
)

// maxNoted is the largest PDF notes are put on: the engine has to hold it
// whole, twice while it writes: of 120 MB it does, of 190 it does not.
const maxNoted = 120 << 20

// maxNotesRead bounds the total notes read across a PDF.
const maxNotesRead = 2000

// WhyNot is the reason err, of a PDF of that size, says it cannot be read or
// changed; "" when it is not of the PDF.
func WhyNot(err error, size int64) string {
	if err == nil {
		return ""
	}
	switch {
	case stderrors.Is(err, pdfiumerrors.ErrPassword):
		return WhyPassword
	case errors.HasCode(err, ErrSigned):
		return WhySigned
	case errors.HasCode(err, ErrLocked):
		return WhyLocked
	case errors.HasCode(err, pdfengine.ErrTooLarge):
		return WhyTooLarge
	case errors.HasCode(err, pdfengine.ErrFormat):
		return WhyBroken
	}
	return whyStopped(err, size)
}

// whyStopped is WhyNot for an error that does not say.
func whyStopped(err error, size int64) string {
	var cause *errors.Error
	switch {
	case stderrors.As(err, &cause) && cause.Cause == nil:
		return "" // said of what was asked
	case size > maxNoted/4: // the engine ran out of memory
		return WhyTooLarge
	}
	return WhyBroken
}

// Notes are those on the pages of a PDF, and why it takes no others, "" when it
// does. One that cannot be opened has none: err is nil for it too.
func Notes(ctx context.Context, r io.ReaderAt, size int64) (all []Note, why string, err error) {
	all, err = with(ctx, r, size, func(s *session) ([]Note, error) {
		got, err := s.noted()
		if err != nil {
			return nil, err
		}
		out := make([]Note, len(got))
		for i, n := range got {
			out[i] = n.Note
		}
		if err := s.allowed([]Change{{Action: "comment"}}, Options{}); err != nil {
			if why = WhyNot(err, size); why == "" {
				return nil, err
			}
		}
		return out, nil
	})
	if size > maxNoted {
		why = WhyTooLarge
	}
	if reason := WhyNot(err, size); reason != "" && ctx.Err() == nil {
		return nil, reason, nil
	}
	return all, why, err
}

// noteAt is a note, and its number among the annotations of its page.
type noteAt struct {
	Note
	index int
}

// noted are the notes of all pages. Each has a name of its own: the second of
// a name, or one with none, is given one by its place.
func (s *session) noted() ([]noteAt, error) {
	var out []noteAt
	names := map[string]bool{}
	for _, n := range s.withNotes() {
		if len(out) >= maxNotesRead {
			break
		}
		err := s.open(n, func(page requests.Page) error {
			some, err := s.notesOn(page, n, maxNotesRead-len(out))
			for _, x := range some {
				if x.ID == "" || names[x.ID] {
					x.ID += "~" + strconv.Itoa(n) + "." + strconv.Itoa(x.index)
				}
				names[x.ID] = true
				out = append(out, x)
			}
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// withNotes are the pages that have notes, or may have: of two thousand, to
// open each took half a minute.
func (s *session) withNotes() []int {
	f := s.parsed()
	known := f != nil && f.EnsurePageCount() == nil && f.PageCount == s.count
	var out []int
	for n := 1; n <= s.count; n++ {
		if !known || s.mayHaveNotes(f, n) {
			out = append(out, n)
		}
	}
	return out
}

// mayHaveNotes: page n has an annotation that is a note, or is not understood.
func (s *session) mayHaveNotes(f *model.Context, n int) bool {
	page, _, _, err := f.PageDict(s.ctx, n, false)
	if err != nil || page == nil {
		return true
	}
	all, err := f.DereferenceArray(page["Annots"])
	return err != nil || slices.ContainsFunc(all, func(o types.Object) bool {
		a, err := f.DereferenceDict(o)
		if err != nil || a == nil {
			return true
		}
		kind := a.NameEntry("Subtype")
		return kind == nil || *kind != "Link" && *kind != "Widget" && *kind != "Popup"
	})
}

// notesOn are the notes of page n, up to limit.
func (s *session) notesOn(page requests.Page, n, limit int) ([]noteAt, error) {
	count, err := s.in.FPDFPage_GetAnnotCount(&requests.FPDFPage_GetAnnotCount{Page: page})
	if err != nil || count.Count == 0 {
		return nil, err
	}
	l, err := s.viewOf(page, n)
	if err != nil {
		return nil, err
	}
	out, err := s.notesAmong(page, l, n, count.Count, limit)
	if err != nil || len(out) == 0 {
		return nil, err
	}
	if err := s.glyphsOf(page, l); err != nil {
		return nil, err
	}
	for i := range out {
		if err := s.ctx.Err(); err != nil {
			return nil, err
		}
		out[i].Words = l.under(out[i].Note)
	}
	return out, nil
}

// notesAmong are the notes among the count annotations of page n, with no words.
func (s *session) notesAmong(page requests.Page, l *layout, n, count, limit int) ([]noteAt, error) {
	var out []noteAt
	for i := range count {
		if len(out) >= limit {
			break
		}
		err := s.annotation(page, i, func(a references.FPDF_ANNOTATION) error {
			if x, ok := s.noteOf(a, l); ok {
				x.Page = n
				out = append(out, noteAt{x, i})
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// annotation gives do the i-th of the page; one that is not there, in a PDF
// that says it is, is passed over.
func (s *session) annotation(page requests.Page, i int, do func(references.FPDF_ANNOTATION) error) error {
	if err := s.ctx.Err(); err != nil {
		return err
	}
	a, err := s.in.FPDFPage_GetAnnot(&requests.FPDFPage_GetAnnot{Page: page, Index: i})
	if err != nil {
		return s.ctx.Err()
	}
	defer s.shut(a.Annotation)
	return do(a.Annotation)
}

func (s *session) shut(a references.FPDF_ANNOTATION) {
	if !s.stopped.Load() {
		_, _ = s.in.FPDFPage_CloseAnnot(&requests.FPDFPage_CloseAnnot{Annotation: a})
	}
}

// noteKinds are the annotations that are notes, by the kind each is read as:
// not the links, the fields and the windows notes open in.
var noteKinds = map[enums.FPDF_ANNOTATION_SUBTYPE][2]string{
	enums.FPDF_ANNOT_SUBTYPE_TEXT:           {Area, "Text"},
	enums.FPDF_ANNOT_SUBTYPE_FREETEXT:       {Area, "FreeText"},
	enums.FPDF_ANNOT_SUBTYPE_LINE:           {Area, "Line"},
	enums.FPDF_ANNOT_SUBTYPE_SQUARE:         {Area, "Square"},
	enums.FPDF_ANNOT_SUBTYPE_CIRCLE:         {Area, "Circle"},
	enums.FPDF_ANNOT_SUBTYPE_POLYGON:        {Area, "Polygon"},
	enums.FPDF_ANNOT_SUBTYPE_POLYLINE:       {Area, "PolyLine"},
	enums.FPDF_ANNOT_SUBTYPE_HIGHLIGHT:      {Highlight, "Highlight"},
	enums.FPDF_ANNOT_SUBTYPE_UNDERLINE:      {Highlight, "Underline"},
	enums.FPDF_ANNOT_SUBTYPE_SQUIGGLY:       {Highlight, "Squiggly"},
	enums.FPDF_ANNOT_SUBTYPE_STRIKEOUT:      {Highlight, "StrikeOut"},
	enums.FPDF_ANNOT_SUBTYPE_STAMP:          {Area, "Stamp"},
	enums.FPDF_ANNOT_SUBTYPE_CARET:          {Area, "Caret"},
	enums.FPDF_ANNOT_SUBTYPE_INK:            {Ink, "Ink"},
	enums.FPDF_ANNOT_SUBTYPE_FILEATTACHMENT: {Area, "FileAttachment"},
}

// ours are the kinds of annotation made here.
var ours = map[string]bool{"Highlight": true, "Square": true, "Text": true, "Ink": true}

// noteOf is the annotation a as a note, its page being seen as l; not ok for
// one that is none.
func (s *session) noteOf(a references.FPDF_ANNOTATION, l *layout) (Note, bool) {
	kind, err := s.in.FPDFAnnot_GetSubtype(&requests.FPDFAnnot_GetSubtype{Annotation: a})
	if err != nil {
		return Note{}, false
	}
	is, ok := noteKinds[kind.Subtype]
	if !ok || s.says(a, "StateModel") != "" { // a mark of who looked at another note
		return Note{}, false
	}
	n := Note{ID: s.says(a, "NM"), Kind: is[0], As: is[1], Text: newlined(s.says(a, "Contents")), Author: s.says(a, "T"), Color: s.colorOf(a), Wide: l.wide, High: l.high}
	n.Mine = strings.HasPrefix(n.ID, noteName) && ours[n.As]
	n.At = s.madeAt(a)
	if r, err := s.in.FPDFAnnot_GetRect(&requests.FPDFAnnot_GetRect{Annotation: a}); err == nil {
		n.Rect = l.seen(around(float64(r.Rect.Left), float64(r.Rect.Bottom), float64(r.Rect.Right), float64(r.Rect.Top)).through(l.up))
	}
	switch n.Kind {
	case Highlight:
		n.Quads = s.quadsOf(a, l)
	case Ink:
		n.Lines = s.strokesOf(a, l)
	}
	return n, true
}

// madeAt is when a was last changed, or made; the zero of it when not said.
func (s *session) madeAt(a references.FPDF_ANNOTATION) (at time.Time) {
	for _, key := range []string{"M", "CreationDate"} {
		if at, ok := dateOf(s.says(a, key)); ok {
			return at
		}
	}
	return at
}

// newlined is a text with its lines ended by \n: a PDF ends them with \r.
func newlined(s string) string {
	return strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(s)
}

// says is what a has for key, "" for nothing.
func (s *session) says(a references.FPDF_ANNOTATION, key string) string {
	v, err := s.in.FPDFAnnot_GetStringValue(&requests.FPDFAnnot_GetStringValue{Annotation: a, Key: key})
	if err != nil {
		return ""
	}
	return strings.TrimRight(v.Value, "\x00")
}

// seen is b with its top left first, from the top of the page; placed is the
// way back.
func (l *layout) seen(b box) Rect {
	return Rect{hundredth(b.x0), hundredth(l.high - b.y1), hundredth(b.x1), hundredth(l.high - b.y0)}
}

func (l *layout) placed(r Rect) box { return around(r[0], l.high-r[1], r[2], l.high-r[3]) }

func hundredth(v float64) float64 { return math.Round(v*100) / 100 }

// quadsOf are the places a marks.
func (s *session) quadsOf(a references.FPDF_ANNOTATION, l *layout) []Rect {
	count, err := s.in.FPDFAnnot_CountAttachmentPoints(&requests.FPDFAnnot_CountAttachmentPoints{Annotation: a})
	if err != nil {
		return nil
	}
	var out []Rect
	for i := range min(count.Count, maxQuads) {
		q, err := s.in.FPDFAnnot_GetAttachmentPoints(&requests.FPDFAnnot_GetAttachmentPoints{Annotation: a, Index: i})
		if err != nil {
			continue
		}
		p := q.QuadPoints
		x0, x1 := min(p.X1, p.X2, p.X3, p.X4), max(p.X1, p.X2, p.X3, p.X4)
		y0, y1 := min(p.Y1, p.Y2, p.Y3, p.Y4), max(p.Y1, p.Y2, p.Y3, p.Y4)
		out = append(out, l.seen(box{float64(x0), float64(y0), float64(x1), float64(y1)}.through(l.up)))
	}
	return out
}

// strokesOf are the lines a draws.
func (s *session) strokesOf(a references.FPDF_ANNOTATION, l *layout) [][]float64 {
	count, err := s.in.FPDFAnnot_GetInkListCount(&requests.FPDFAnnot_GetInkListCount{Annotation: a})
	if err != nil {
		return nil
	}
	var out [][]float64
	total := 0
	for i := range min(count.Count, maxQuads) {
		if total >= maxPoints {
			break
		}
		p, err := s.in.FPDFAnnot_GetInkListPath(&requests.FPDFAnnot_GetInkListPath{Annotation: a, Index: i})
		if err != nil {
			continue
		}
		take := min(len(p.Path), maxPoints-total)
		line := make([]float64, 0, 2*take)
		for _, q := range p.Path[:take] {
			x, y := l.up.of(float64(q.X), float64(q.Y))
			line = append(line, hundredth(x), hundredth(l.high-y))
		}
		total += take
		out = append(out, line)
	}
	return out
}

// colorOf is the color of a, "" when not known. The engine says it of one with
// no look of its own; of the others, the look does.
func (s *session) colorOf(a references.FPDF_ANNOTATION) string {
	if c, err := s.in.FPDFAnnot_GetColor(&requests.FPDFAnnot_GetColor{Annotation: a, ColorType: enums.FPDFANNOT_COLORTYPE_Color}); err == nil {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	look, err := s.in.FPDFAnnot_GetAP(&requests.FPDFAnnot_GetAP{Annotation: a, AppearanceMode: enums.FPDF_ANNOT_APPEARANCEMODE_NORMAL})
	if err != nil {
		return ""
	}
	return colorIn(look.Value)
}

// colorIn is the first color the drawing look takes, "" for none.
func colorIn(look string) string {
	all := strings.Fields(look[:min(len(look), 4<<10)])
	for i, op := range all {
		if i < 3 || op != "rg" && op != "RG" {
			continue
		}
		out := "#"
		for _, v := range all[i-3 : i] {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil || f < 0 || f > 1 {
				return ""
			}
			out += fmt.Sprintf("%02x", int(math.Round(f*255)))
		}
		return out
	}
	return ""
}

// dateOf reads a date as a PDF writes them: D:20270101180000+01'00'.
func dateOf(s string) (time.Time, bool) {
	s = strings.ReplaceAll(strings.TrimPrefix(strings.TrimSpace(s), "D:"), "'", "")
	if strings.HasSuffix(s, "Z0000") {
		s = strings.TrimSuffix(s, "0000")
	}
	for _, form := range []string{"20060102150405Z0700", "20060102150405-0700", "20060102150405", "200601021504", "20060102"} {
		if at, err := time.Parse(form, s); err == nil {
			return at.UTC(), true
		}
	}
	return time.Time{}, false
}

// maxUnder bounds the words said to be under a note.
const maxUnder = 2000

// under are the words of the page under n, a space between those of two lines.
func (l *layout) under(n Note) string {
	places := n.Quads
	if n.Kind != Highlight || len(places) == 0 {
		places = []Rect{n.Rect}
	}
	var out strings.Builder
	for _, r := range places {
		if out.Len() > maxUnder {
			return out.String() + "…"
		}
		l.wordsIn(l.placed(r), &out)
	}
	return out.String()
}

func (b box) holds(x, y float64) bool { return x >= b.x0 && x <= b.x1 && y >= b.y0 && y <= b.y1 }

// below: g is on another line than what sits at base.
func (g glyph) below(base float64) bool { return !g.aside && math.Abs(g.base-base) > 3 }

// wordsIn adds to out the words in b, those before parted from them.
func (l *layout) wordsIn(b box, out *strings.Builder) {
	first, base := true, 0.0
	for _, g := range l.glyphs {
		if g.r == 0 || !b.holds((g.x0+g.x1)/2, (g.y0+g.y1)/2) {
			continue
		}
		if out.Len() > maxUnder {
			return
		}
		if out.Len() > 0 && (first || g.spaced || g.below(base)) {
			out.WriteByte(' ')
		}
		out.WriteRune(g.r)
		first, base = false, g.base
	}
}
