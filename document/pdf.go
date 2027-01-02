// pdf.go: the text of PDF files
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package document

import (
	"io"
	"math"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/agilira/go-errors"
	"github.com/agilira/ringil-agent-sdk/internal/pdfengine"
	"github.com/agilira/ringil-agent-sdk/internal/pdftext"
	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
)

// maxPages bounds the pages read; past it the text ends with a note.
const maxPages = 2000

// Prepare starts the PDF engine in the background, so that the first PDF
// read does not wait for it: a host calls it when it starts.
func Prepare() {
	go func() { _, _ = pdfengine.Start() }()
}

// pdfDoc is Read for a PDF.
func pdfDoc(r io.ReaderAt, size int64, limits Limits) (Doc, error) {
	limits = limits.withDefaults()
	return pdfengine.With(r, size, limits.Time, func(inst pdfium.Pdfium, src *pdfengine.Reader, stopped *atomic.Bool) (Doc, error) {
		return readOpen(inst, src, size, limits, stopped)
	})
}

// readOpen reads the PDF src with inst.
func readOpen(inst pdfium.Pdfium, src *pdfengine.Reader, size int64, limits Limits, stopped *atomic.Bool) (Doc, error) {
	out := &writer{max: limits.Text}
	doc, err := inst.OpenDocument(&requests.OpenDocument{FileReader: src, FileReaderSize: size})
	if err != nil {
		return Doc{}, pdfengine.OpenError(err, stopped.Load(), limits.Time)
	}
	defer func() {
		if !stopped.Load() {
			_, _ = inst.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
		}
	}()
	pages, err := inst.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: doc.Document})
	if err != nil {
		return Doc{}, pdfengine.OpenError(err, stopped.Load(), limits.Time)
	}
	p := pdfPages{inst: inst, doc: doc.Document, pages: pages.PageCount, stopped: stopped, after: limits.Time}
	scans, err := p.write(out)
	if err != nil && !errors.HasCode(err, errFull) {
		return Doc{}, err
	}
	return Doc{Kind: PDF, Text: out.String(), Cut: out.cut, Scans: scans, Pages: p.pages}, nil
}

// pdfPages writes an open PDF's pages.
type pdfPages struct {
	inst    pdfium.Pdfium
	doc     references.FPDF_DOCUMENT
	pages   int
	stopped *atomic.Bool
	after   time.Duration
}

// write writes each page's text under "## Page N", at most maxPages, and
// gives the pages with little text or none: scanned, named for the host to
// show them to a model that reads images.
func (p pdfPages) write(out *writer) ([]Scan, error) {
	var empty []Scan
	blanks := 0
	for n := 1; n <= p.pages && n <= maxPages; n++ {
		text, err := p.page(n, charsFor(out.max-out.b.Len()))
		if err != nil && p.stopped.Load() { // a page read whole is kept, even at the bell
			return empty, out.write("[reading the PDF took more than " + p.after.String() + ": pages " + strconv.Itoa(n) + " to " + strconv.Itoa(p.pages) + " are not read]\n")
		}
		text, blank := pageNote(text, err)
		if blank {
			blanks++
		}
		if blank || p.isStamped(n, text) {
			empty = append(empty, Scan{Page: n, Line: out.lines + 1})
		}
		if err := out.write("## Page " + strconv.Itoa(n) + "\n" + strings.Trim(text, "\n") + "\n\n"); err != nil {
			return empty, err
		}
	}
	return empty, p.end(out, blanks)
}

// fewLetters is under how many a page with a picture is seen as one: a scan
// with its number or a stamp put on it.
const fewLetters = 80

// isStamped: page n has a picture, and little text beside it.
func (p pdfPages) isStamped(n int, text string) bool {
	if len(strings.TrimSpace(text)) >= fewLetters {
		return false
	}
	page := requests.Page{ByIndex: &requests.PageByIndex{Document: p.doc, Index: n - 1}}
	objects, err := p.inst.FPDFPage_CountObjects(&requests.FPDFPage_CountObjects{Page: page})
	if err != nil {
		return false
	}
	for i := range min(objects.Count, 100) {
		o, err := p.inst.FPDFPage_GetObject(&requests.FPDFPage_GetObject{Page: page, Index: i})
		if err != nil {
			return false
		}
		if kind, err := p.inst.FPDFPageObj_GetType(&requests.FPDFPageObj_GetType{PageObject: o.PageObject}); err == nil && kind.Type == enums.FPDF_PAGEOBJ_IMAGE {
			return true
		}
	}
	return false
}

// end is the note after the last page read: the pages past maxPages, or a
// PDF of scans only.
func (p pdfPages) end(out *writer, empty int) error {
	switch {
	case p.pages > maxPages:
		return out.write("[" + strconv.Itoa(p.pages-maxPages) + " more pages not read]\n")
	case p.pages > 0 && empty == p.pages:
		return out.write("[no page has text: the PDF is scanned]\n")
	}
	return nil
}

var pdfNewlines = strings.NewReplacer("\r\n", "\n", "\r", "\n")

// charsFor is how many characters of a page are read to fill room bytes: more
// than fit, as some are not written.
func charsFor(room int) int {
	room = max(room, 0)
	if room > (math.MaxInt-1024)/4 {
		return math.MaxInt
	}
	return room*4 + 1024
}

// page is page n's text, its lines ended by \n; a page the engine cannot
// read is an error, not the end of the document.
func (p pdfPages) page(n, limit int) (string, error) {
	t, err := p.inst.FPDFText_LoadPage(&requests.FPDFText_LoadPage{Page: requests.Page{ByIndex: &requests.PageByIndex{Document: p.doc, Index: n - 1}}})
	if err != nil {
		return "", err
	}
	defer func() {
		if !p.stopped.Load() {
			_, _ = p.inst.FPDFText_ClosePage(&requests.FPDFText_ClosePage{TextPage: t.TextPage})
		}
	}()
	all, err := pdftext.Read(p.inst, t.TextPage, limit, func() error {
		if p.stopped.Load() {
			return errors.New(errFull, "the time was up")
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	var text strings.Builder
	for _, c := range all {
		if c.R != 0 {
			text.WriteRune(c.R)
		}
	}
	return pdfNewlines.Replace(text.String()), nil
}

// pageNote is a page's text as written: a note for a page that could not
// be read, or has no text (blank).
func pageNote(text string, err error) (string, bool) {
	switch {
	case err != nil:
		return "[this page could not be read]", false
	case strings.TrimSpace(text) == "":
		return "[no text on this page: a scan or an image]", true
	}
	return text, false
}
