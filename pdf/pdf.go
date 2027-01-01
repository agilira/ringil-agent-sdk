// pdf.go: a PDF changed: its pages, its form
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package pdf changes PDF files: it turns, moves and removes pages, puts
// PDFs together, fills in forms, those with only lines drawn too, and puts
// texts, pictures, highlights and notes on pages. What it is given is never
// written: the PDF changed is a new one. In doubt it stops and says why, in
// words the user acts on.
package pdf

import (
	"bytes"
	"context"
	stderrors "errors"
	"io"
	"reflect"
	"slices"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/agilira/go-errors"
	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"

	"github.com/agilira/ringil-agent-sdk/internal/pdfengine"
)

// Error codes.
const (
	// ErrInput: a change that cannot be made as asked.
	ErrInput errors.ErrorCode = "PDF_INPUT"
	// ErrSigned: the change would undo a digital signature.
	ErrSigned errors.ErrorCode = "PDF_SIGNED"
	// ErrLocked: the author does not allow the change.
	ErrLocked errors.ErrorCode = "PDF_LOCKED"
)

const (
	// maxTime is the most the work on a PDF takes.
	maxTime = 3 * time.Minute
	// maxOut bounds the PDF made.
	maxOut = 256 << 20
)

// Change is one change to a PDF.
type Change struct {
	Action string  `json:"action" enum:"fill,write,picture,watermark,highlight,comment,rotate,move,remove,keep,lighten" desc:"fill: write in the form's fields or numbered blanks; write: put a text on a page; picture: put a picture on a page, such as a logo or a signature; watermark: a large faint text across the page, such as DRAFT; highlight or comment words of the page; rotate, move or remove pages; keep: only those pages stay; lighten: make the file weigh less, to send it or put it online"`
	Fields []Value `json:"fields,omitempty" desc:"fill: what to write, and where"`
	Text   string  `json:"text,omitempty" desc:"write, watermark: the text; comment, highlight: what the note says"`
	Path   string  `json:"path,omitempty" desc:"picture: the image to put there, PNG or JPEG"`
	Find   string  `json:"find,omitempty" desc:"highlight, comment: the words of the page, exactly; write, picture: words of the page to go next to"`
	Blank  string  `json:"blank,omitempty" desc:"picture: the number of the blank to go on, such as 1.24: a signature goes on its line"`
	At     string  `json:"at,omitempty" enum:"top-left,top,top-right,left,center,right,bottom-left,bottom,bottom-right,above,below,beside" desc:"write, picture: where on the page; with find: right, left, above or below those words; without it, right, left, above, below or beside what the change before put there"`
	Size   float64 `json:"size,omitempty" desc:"write: points, default 11; picture: its width in millimetres, default 40"`
	Pages  string  `json:"pages,omitempty" desc:"The pages, such as 1,3-5 or all. rotate, move, remove, keep, and write or picture with no find or blank: needed; highlight, comment, find: only there; watermark: default all"`
	Turn   int     `json:"turn,omitempty" desc:"rotate: degrees clockwise: 90, 180 or 270; default 90"`
	After  *int    `json:"after,omitempty" desc:"move: the page they go after; 0 puts them first"`
	Under  int     `json:"under,omitempty" min:"0" max:"200000" desc:"lighten: the most the file may weigh, in KB, when the user said so"`

	// Image is the picture at Picture, read by who calls.
	Image []byte `json:"-"`
}

// Value is what goes in a field of the form.
type Value struct {
	Name  string `json:"name" desc:"The field's whole name, or the number of a blank such as 1.5, as read"`
	Value string `json:"value" desc:"The text; yes or no for a box; for a choice, one of its options"`
}

// Options say how Edit works.
type Options struct {
	// Made: the PDF is a new one, of pages of others: it is given also when
	// it cannot be made lighter.
	Made bool
	// Unsign lets a change undo the digital signatures: the user said so.
	Unsign bool
}

// Result is a PDF changed.
type Result struct {
	Data  []byte
	Pages []int    // those changed, as they are numbered now
	Count int      // the pages it has
	Notes []string // what the user is to know
}

// session is a PDF open to be changed.
type session struct {
	ctx     context.Context
	in      pdfium.Pdfium
	doc     references.FPDF_DOCUMENT
	stopped *atomic.Bool
	given   *io.SectionReader // the file
	read    bool              // parsed read it, or tried to
	file    *model.Context
	count   int
	marks   []bool           // the pages changed, by their place now
	laid    [][]laid         // and what is laid on them once the engine is done; nil for nothing
	turned  []int            // the degrees each page turned was at before, -1 for those not turned; nil for none
	over    []int            // the pages where this change put something over what was there
	went    map[string][]int // what is said of things that went elsewhere than asked, and the pages
	room    string           // and where, on the first, there was place
	crowded map[int]bool     // the pages whose pictures the engine cannot all draw
	stuck   stuck            // the pictures that cannot be made lighter
	notes   []string
	shades  int             // the highlights made, that words are to be seen through
	removed bool            // some page was
	paged   bool            // some page was turned or moved: blanks are no longer where they were
	blanks  map[int][]blank // of the pages, by number
	fonts   map[string]references.FPDF_FONT
	put     map[int][]box    // where what was put on the pages lies, by number
	filled  map[int][]box    // and the blanks written in
	fields  map[int][]placed // the fields of the form to be written in, by page; nil when not looked for
}

// Edit makes the changes, in order, all or none; each counts the pages as
// they are after those before it.
func Edit(ctx context.Context, r io.ReaderAt, size int64, changes []Change, o Options) (Result, error) {
	if len(changes) == 0 {
		return Result{}, errors.New(ErrInput, "No change was given.")
	}
	rest, light := lightened(changes)
	if light == nil {
		return remake(ctx, r, size, changes, o)
	}
	var notes []string
	was := int(size)
	if len(rest) > 0 {
		out, err := remake(ctx, r, size, rest, o)
		if err != nil {
			return out, err
		}
		r, size, notes = bytes.NewReader(out.Data), int64(len(out.Data)), out.Notes
	}
	data, err := io.ReadAll(io.NewSectionReader(r, 0, size))
	if err != nil {
		return Result{}, err
	}
	out, err := lighten(ctx, data, was, *light, len(rest) == 0 && !o.Made, o)
	out.Notes = slices.Concat(notes, out.Notes)
	return out, err
}

// remake makes the changes to what the pages hold.
func remake(ctx context.Context, r io.ReaderAt, size int64, changes []Change, o Options) (Result, error) {
	var level []byte
	var notes []string
	out, err := with(ctx, r, size, func(s *session) (Result, error) {
		err := s.allowed(changes, o)
		if err == nil && slices.ContainsFunc(changes, func(c Change) bool { return c.puts() || c.Action == "fill" }) {
			level, err = s.levelled()
		}
		if notes = s.notes; err != nil || level != nil {
			return Result{}, err
		}
		return s.changed(changes)
	})
	if err != nil || level == nil {
		return out, err
	}
	return with(ctx, bytes.NewReader(level), int64(len(level)), func(s *session) (Result, error) {
		s.notes = notes
		return s.changed(changes)
	})
}

// changed is the PDF with the changes.
func (s *session) changed(changes []Change) (Result, error) {
	for i, c := range changes {
		if c.puts() && slices.ContainsFunc(changes[:i], func(x Change) bool { return reflect.DeepEqual(x, c) }) {
			continue // given twice: the same thing over itself
		}
		if err := s.change(c.plain()); err != nil {
			return Result{}, s.named(err, i, len(changes))
		}
		s.noteOver()
	}
	return s.result()
}

// puts: c adds something to a page.
func (c Change) puts() bool {
	switch c.Action {
	case "write", "picture", "watermark", "highlight", "comment":
		return true
	}
	return false
}

// with opens the PDF r and gives it to do.
func with[T any](ctx context.Context, r io.ReaderAt, size int64, do func(*session) (T, error)) (T, error) {
	var none T
	if err := ctx.Err(); err != nil {
		return none, err
	}
	limit := timeLeft(ctx)
	return pdfengine.With(r, size, limit, func(in pdfium.Pdfium, src *pdfengine.Reader, stopped *atomic.Bool) (T, error) {
		var none T
		within, done := context.WithTimeout(ctx, limit)
		defer done()
		doc, err := in.OpenDocument(&requests.OpenDocument{FileReader: src, FileReaderSize: size})
		if err != nil {
			return none, pdfengine.OpenError(err, stopped.Load(), limit)
		}
		defer func() {
			if !stopped.Load() {
				_, _ = in.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
			}
		}()
		s := &session{ctx: within, in: in, doc: doc.Document, stopped: stopped, given: io.NewSectionReader(r, 0, size)}
		if s.count, err = s.pages(); err != nil || s.count == 0 { // a table of pages lost: opened, with none
			return none, pdfengine.OpenError(err, stopped.Load(), limit)
		}
		s.marks = make([]bool, s.count)
		out, err := do(s)
		if err != nil && (stopped.Load() || ranOut(ctx, within)) {
			return none, errors.New(ErrInput, tooLong(s.count))
		}
		return out, inWords(ctx, err)
	})
}

// timeLeft is how long the work on a PDF may take.
func timeLeft(ctx context.Context) time.Duration {
	if end, ok := ctx.Deadline(); ok {
		return min(maxTime, time.Until(end))
	}
	return maxTime
}

// ranOut: the time within gives is over, and who asked, by ctx, still waits.
func ranOut(ctx, within context.Context) bool { return within.Err() != nil && ctx.Err() == nil }

// tooLong says that the work on a PDF of count pages takes more than it may.
func tooLong(count int) string {
	says := "The PDF takes too long to change: nothing was written."
	if count > 100 {
		says += " Do it in parts: pages 1-100 first, then the others on the PDF that makes."
	}
	return says
}

// inWords gives an error of the engine's own words the user can act on; the
// most common is the memory it is let have, that a PDF of about 200 MiB
// takes whole.
func inWords(ctx context.Context, err error) error {
	var ours *errors.Error
	if err == nil || ctx.Err() != nil || stderrors.As(err, &ours) {
		return err
	}
	return errors.Wrap(err, ErrInput, "This PDF is too large, or too damaged, to be changed: nothing was written.")
}

func (s *session) pages() (int, error) {
	n, err := s.in.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: s.doc})
	if err != nil {
		return 0, err
	}
	return n.PageCount, nil
}

// named says which of many changes failed.
func (s *session) named(err error, i, of int) error {
	var e *errors.Error
	if of == 1 || !stderrors.As(err, &e) {
		return err
	}
	return errors.New(e.Code, "Change "+strconv.Itoa(i+1)+": "+e.Message+" Nothing was written.")
}

func (s *session) change(c Change) error {
	if err := s.ctx.Err(); err != nil {
		return err
	}
	do, ok := map[string]func(Change) error{
		"rotate": s.rotate, "move": s.move, "remove": s.remove, "keep": s.remove, "fill": s.fill,
		"write": s.write, "picture": s.picture, "watermark": s.watermark, "highlight": s.highlight, "comment": s.comment,
	}[c.Action]
	if ok {
		if !c.puts() && c.Action != "fill" {
			s.fields = nil // the pages move
		}
		return do(c)
	}
	return errors.New(ErrInput, "There is no such change: "+strconv.Quote(c.Action)+".")
}

// result is the PDF as it is now.
func (s *session) result() (Result, error) {
	out := &bounded{}
	if _, err := s.in.FPDF_SaveWithVersion(&requests.FPDF_SaveWithVersion{Document: s.doc, FileWriter: out, Flags: requests.SaveFlagNoIncremental, FileVersion: 17}); err != nil {
		if out.over {
			return Result{}, errors.New(ErrInput, "The PDF would be larger than 256 MiB: nothing was written.")
		}
		return Result{}, err
	}
	data, err := s.seenThrough(out.Bytes())
	if err != nil {
		return Result{}, err
	}
	if data, err = s.clean(data); err != nil {
		return Result{}, err
	}
	if err := s.reread(data); err != nil {
		return Result{}, err
	}
	if err := s.sayTurns(); err != nil {
		return Result{}, err
	}
	r := Result{Data: data, Count: s.count, Notes: s.notes}
	for i, m := range s.marks {
		if m {
			r.Pages = append(r.Pages, i+1)
		}
	}
	return r, nil
}

// clean is data, tidied when it has a form, or pages were removed or stamped. A PDF its
// author protected stays as the engine writes it, still protected: where it
// would need tidying, it is refused.
func (s *session) clean(data []byte) ([]byte, error) {
	kind, err := s.in.FPDF_GetFormType(&requests.FPDF_GetFormType{Document: s.doc})
	if err != nil || kind.FormType == enums.FPDF_FORMTYPE_NONE && !s.removed && s.laid == nil {
		return data, err
	}
	closed, err := s.protected()
	if err != nil {
		return nil, err
	}
	if !closed {
		return tidied(s.ctx, data, s.removed, s.laid)
	}
	if s.removed || kind.FormType != enums.FPDF_FORMTYPE_ACRO_FORM {
		return nil, errors.New(ErrLocked, "Whoever made this PDF protected it, and this change would leave in it what is not to be there: nothing was written. Tell the user: they can ask for one that is not protected.")
	}
	return data, nil
}

// protected: its author closed the PDF, even from no more than being copied.
func (s *session) protected() (bool, error) {
	r, err := s.in.FPDF_GetSecurityHandlerRevision(&requests.FPDF_GetSecurityHandlerRevision{Document: s.doc})
	return err == nil && r.SecurityHandlerRevision >= 0, err
}

// bounded is a buffer of maxOut at most.
type bounded struct {
	bytes.Buffer
	over bool
}

func (b *bounded) Write(p []byte) (int, error) {
	if b.Len()+len(p) > maxOut {
		b.over = true
		return 0, io.ErrShortWrite
	}
	return b.Buffer.Write(p)
}
