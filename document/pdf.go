// pdf.go: the text of PDF files
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package document

import (
	stderrors "errors"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/agilira/go-errors"
	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/enums"
	pdfiumerrors "github.com/klippa-app/go-pdfium/errors"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
)

// PDF is read by PDFium, Chrome's PDF engine (10/12: the Go library of
// before was a fork we had to keep), built to WebAssembly and run by
// wazero: no cgo, the same on every system; a damaged or hostile file
// runs with no folder of the computer, its memory bounded and its time
// cut by Limits.Time.

const (
	// maxPages bounds the pages read; past it the text ends with a note.
	maxPages = 2000
	// pdfMemoryPages bounds one PDFium instance's memory, in WebAssembly
	// pages of 64 KiB: 256 MiB. The host holds about twice that while it
	// grows (audit 10/12: a 25 KiB PDF filled 1 GiB, 2.4 GiB on the host).
	pdfMemoryPages = 4096
	// pdfInstances is the most PDFs read at once.
	pdfInstances = 2
)

var (
	pdfMu   sync.Mutex
	pdfPool pdfium.Pool
)

// pdfEngine is the PDFium pool, started on the first PDF: compiling the
// engine takes a moment that a run reading no PDF never pays. A start that
// fails is tried again on the next PDF, not kept (audit 10/12).
func pdfEngine() (pdfium.Pool, error) {
	pdfMu.Lock()
	defer pdfMu.Unlock()
	if pdfPool != nil {
		return pdfPool, nil
	}
	cache := engineCacheDir()
	pool, err := startEngine(cache)
	if err != nil && cache != "" {
		// a cache that cannot be written, or a damaged file in it: it is
		// emptied, and the engine compiled again without it
		_ = os.RemoveAll(cache)
		pool, err = startEngine("")
	}
	if err != nil {
		return nil, errors.Wrap(err, ErrFormat, "the PDF reader could not start")
	}
	pdfPool = pool
	return pool, nil
}

// startEngine starts the pool, its compiled engine kept in cache ("" none).
func startEngine(cache string) (pdfium.Pool, error) {
	c := wazero.NewRuntimeConfig().
		// the exception handling the engine is built with; a cut read
		// stops the engine mid-call; memory bounded
		WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesExceptionHandling).
		WithCloseOnContextDone(true).
		WithMemoryLimitPages(pdfMemoryPages)
	if cache != "" {
		cc, err := wazero.NewCompilationCacheWithDir(cache)
		if err != nil {
			return nil, err
		}
		c = c.WithCompilationCache(cc)
	}
	return webassembly.Init(webassembly.Config{
		MinIdle: 0, MaxIdle: 1, MaxTotal: pdfInstances,
		RuntimeConfig: c,
		// no folder of the computer: the file comes through a reader
		// (audit 10/12: the default mounts the whole disk)
		FSConfig: wazero.NewFSConfig(),
	})
}

// engineCacheDir keeps the compiled engine in the user's cache folder:
// compiling it takes some five seconds, reading it back a fraction (10/12).
// "" when there is none. The cache of another wazero's version is removed.
func engineCacheDir() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	dir = filepath.Join(dir, "ringil", "pdfium")
	if !writable(dir) {
		return "" // compiled, then refused at the write: five seconds twice (audit 10/12)
	}
	version := wazeroVersion()
	if version == "" {
		return dir
	}
	own := "wazero-" + version + "-"
	if old, err := os.ReadDir(dir); err == nil {
		for _, e := range old {
			if strings.HasPrefix(e.Name(), "wazero-") && !strings.HasPrefix(e.Name(), own) {
				_ = os.RemoveAll(filepath.Join(dir, e.Name()))
			}
		}
	}
	return dir
}

// writable says whether files can be written in dir, made if missing.
func writable(dir string) bool {
	if os.MkdirAll(dir, 0o700) != nil {
		return false
	}
	f, err := os.CreateTemp(dir, ".probe-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	return os.Remove(name) == nil
}

// wazeroVersion is the version wazero names its cache with.
func wazeroVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, m := range info.Deps {
			if m.Path == "github.com/tetratelabs/wazero" {
				return m.Version
			}
		}
	}
	return ""
}

// Prepare starts the PDF engine in the background, so that the first PDF
// read does not wait for it: a host calls it when it starts.
func Prepare() {
	go func() { _, _ = pdfEngine() }()
}

// pdfDoc is Read for a PDF.
func pdfDoc(r io.ReaderAt, size int64, limits Limits) (Doc, error) {
	limits = limits.withDefaults()
	return withPDF(r, size, limits, func(inst pdfium.Pdfium, src *dropReader, stopped *atomic.Bool) (Doc, error) {
		return readOpen(inst, src, size, limits, stopped)
	})
}

// withPDF gives do an engine and the file r. Limits.Time is the whole
// work's, the wait for a free engine included.
func withPDF[T any](r io.ReaderAt, size int64, limits Limits, do func(pdfium.Pdfium, *dropReader, *atomic.Bool) (T, error)) (T, error) {
	var none T
	pool, err := pdfEngine()
	if err != nil {
		return none, err
	}
	start := time.Now()
	inst, err := pool.GetInstance(limits.Time)
	if err != nil {
		if time.Since(start) >= limits.Time {
			return none, errors.New(ErrTooLarge, "the PDF reader is busy with other files: read it again in a moment")
		}
		return none, errors.Wrap(err, ErrFormat, "the PDF reader could not start")
	}
	if time.Since(start) >= limits.Time { // no time left: said, not a race with the timer
		_ = inst.Close()
		return none, openError(nil, true, limits.Time)
	}
	// past the time, the engine is stopped wherever it is; the reader it
	// was given is let go (go-pdfium keeps it after a Kill)
	src := &dropReader{r: io.NewSectionReader(r, 0, size)}
	var stopped atomic.Bool
	timer := time.AfterFunc(limits.Time-time.Since(start), func() {
		stopped.Store(true)
		_ = inst.Kill()
		src.drop()
	})
	defer func() {
		if timer.Stop() {
			_ = inst.Close()
		}
		src.drop()
	}()
	return do(inst, src, &stopped)
}

// readOpen reads the PDF src with inst.
func readOpen(inst pdfium.Pdfium, src *dropReader, size int64, limits Limits, stopped *atomic.Bool) (Doc, error) {
	out := &writer{max: limits.Text}
	doc, err := inst.OpenDocument(&requests.OpenDocument{FileReader: src, FileReaderSize: size})
	if err != nil {
		return Doc{}, openError(err, stopped.Load(), limits.Time)
	}
	defer func() {
		if !stopped.Load() {
			_, _ = inst.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
		}
	}()
	pages, err := inst.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: doc.Document})
	if err != nil {
		return Doc{}, openError(err, stopped.Load(), limits.Time)
	}
	p := pdfPages{inst: inst, doc: doc.Document, pages: pages.PageCount, stopped: stopped, after: limits.Time}
	scans, err := p.write(out)
	if err != nil && !errors.HasCode(err, errFull) {
		return Doc{}, err
	}
	return Doc{Kind: PDF, Text: out.String(), Cut: out.cut, Scans: scans, Pages: p.pages}, nil
}

// dropReader is the file given to the engine, let go of when the read is
// cut: a Kill leaves go-pdfium holding it (audit 10/12: 50 MiB a read).
type dropReader struct {
	mu sync.Mutex
	r  *io.SectionReader
}

func (d *dropReader) Read(b []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.r == nil {
		return 0, io.ErrClosedPipe
	}
	return d.r.Read(b)
}

func (d *dropReader) Seek(off int64, whence int) (int64, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.r == nil {
		return 0, io.ErrClosedPipe
	}
	return d.r.Seek(off, whence)
}

func (d *dropReader) drop() {
	d.mu.Lock()
	d.r = nil
	d.mu.Unlock()
}

// openError is why a PDF could not be opened, in words a person acts on.
func openError(err error, stopped bool, after time.Duration) error {
	switch {
	case stopped:
		return errors.New(ErrTooLarge, "the PDF takes more than "+after.String()+" to open")
	case stderrors.Is(err, pdfiumerrors.ErrPassword):
		return errors.New(ErrFormat, "a password-protected PDF: open it, remove the password, and read it again")
	}
	return errors.New(ErrFormat, "not a valid PDF")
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
		text, err := p.page(n)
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

// page is page n's text, its lines ended by \n; a page the engine cannot
// read is an error, not the end of the document.
func (p pdfPages) page(n int) (string, error) {
	res, err := p.inst.GetPageText(&requests.GetPageText{Page: requests.Page{ByIndex: &requests.PageByIndex{Document: p.doc, Index: n - 1}}})
	if err != nil {
		return "", err
	}
	return pdfNewlines.Replace(res.Text), nil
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
