// pdfengine.go: PDFium, the engine PDFs are read and changed with
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package pdfengine runs PDFium for the packages that read and change PDFs.
package pdfengine

import (
	stderrors "errors"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/agilira/go-errors"
	"github.com/klippa-app/go-pdfium"
	pdfiumerrors "github.com/klippa-app/go-pdfium/errors"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
)

// Error codes, those package document has always answered with.
const (
	// ErrFormat: not a PDF, or a damaged one.
	ErrFormat errors.ErrorCode = "DOCUMENT_FORMAT"
	// ErrTooLarge: the PDF is past a limit.
	ErrTooLarge errors.ErrorCode = "DOCUMENT_TOO_LARGE"
)

// PDF is read by PDFium, Chrome's PDF engine (10/12: the Go library of
// before was a fork we had to keep), built to WebAssembly and run by
// wazero: no cgo, the same on every system; a damaged or hostile file
// runs with no folder of the computer, its memory bounded and its time
// cut by limit.

const (
	// memoryPages bounds one PDFium instance's memory, in WebAssembly
	// pages of 64 KiB: 256 MiB. The host holds about twice that while it
	// grows (audit 10/12: a 25 KiB PDF filled 1 GiB, 2.4 GiB on the host).
	memoryPages = 4096
	// instances is the most PDFs read at once.
	instances = 2
)

var (
	mu     sync.Mutex
	shared pdfium.Pool
)

// Start is the PDFium pool, started on the first PDF: compiling the
// engine takes a moment that a run reading no PDF never pays. A start that
// fails is tried again on the next PDF, not kept (audit 10/12).
func Start() (pdfium.Pool, error) {
	mu.Lock()
	defer mu.Unlock()
	if shared != nil {
		return shared, nil
	}
	cache := cacheDir()
	pool, err := startPool(cache)
	if err != nil && cache != "" {
		// a cache that cannot be written, or a damaged file in it: it is
		// emptied, and the engine compiled again without it
		_ = os.RemoveAll(cache)
		pool, err = startPool("")
	}
	if err != nil {
		return nil, errors.Wrap(err, ErrFormat, "the PDF reader could not start")
	}
	shared = pool
	return pool, nil
}

// startPool starts the pool, its compiled engine kept in cache ("" none).
func startPool(cache string) (pdfium.Pool, error) {
	c := wazero.NewRuntimeConfig().
		// the exception handling the engine is built with; a cut read
		// stops the engine mid-call; memory bounded
		WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesExceptionHandling).
		WithCloseOnContextDone(true).
		WithMemoryLimitPages(memoryPages)
	if cache != "" {
		cc, err := wazero.NewCompilationCacheWithDir(cache)
		if err != nil {
			return nil, err
		}
		c = c.WithCompilationCache(cc)
	}
	return webassembly.Init(webassembly.Config{
		MinIdle: 0, MaxIdle: 1, MaxTotal: instances,
		RuntimeConfig: c,
		// no folder of the computer: the file comes through a reader
		// (audit 10/12: the default mounts the whole disk)
		FSConfig: wazero.NewFSConfig(),
	})
}

// cacheDir keeps the compiled engine in the user's cache folder:
// compiling it takes some five seconds, reading it back a fraction (10/12).
// "" when there is none. The cache of another wazero's version is removed.
func cacheDir() string {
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

// With gives do an engine and the file r. limit is the whole
// work's, the wait for a free engine included.
func With[T any](r io.ReaderAt, size int64, limit time.Duration, do func(pdfium.Pdfium, *Reader, *atomic.Bool) (T, error)) (T, error) {
	var none T
	pool, err := Start()
	if err != nil {
		return none, err
	}
	start := time.Now()
	inst, err := pool.GetInstance(limit)
	if err != nil {
		if time.Since(start) >= limit {
			return none, errors.New(ErrTooLarge, "the PDF reader is busy with other files: read it again in a moment")
		}
		return none, errors.Wrap(err, ErrFormat, "the PDF reader could not start")
	}
	if time.Since(start) >= limit { // no time left: said, not a race with the timer
		_ = inst.Close()
		return none, OpenError(nil, true, limit)
	}
	// past the time, the engine is stopped wherever it is; the reader it
	// was given is let go (go-pdfium keeps it after a Kill)
	src := &Reader{r: io.NewSectionReader(r, 0, size)}
	var stopped atomic.Bool
	timer := time.AfterFunc(limit-time.Since(start), func() {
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

// Reader is the file given to the engine, let go of when the read is
// cut: a Kill leaves go-pdfium holding it (audit 10/12: 50 MiB a read).
type Reader struct {
	mu sync.Mutex
	r  *io.SectionReader
}

func (d *Reader) Read(b []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.r == nil {
		return 0, io.ErrClosedPipe
	}
	return d.r.Read(b)
}

func (d *Reader) Seek(off int64, whence int) (int64, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.r == nil {
		return 0, io.ErrClosedPipe
	}
	return d.r.Seek(off, whence)
}

func (d *Reader) drop() {
	d.mu.Lock()
	d.r = nil
	d.mu.Unlock()
}

// OpenError is why a PDF could not be opened, in words a person acts on.
func OpenError(err error, stopped bool, after time.Duration) error {
	switch {
	case stopped:
		return errors.New(ErrTooLarge, "the PDF takes more than "+after.String()+" to open")
	case stderrors.Is(err, pdfiumerrors.ErrPassword):
		return errors.Wrap(err, ErrFormat, "a PDF closed with a password: only a copy without it can be opened")
	}
	return errors.New(ErrFormat, "not a valid PDF: it is damaged, or not whole. Only a good copy of it can be opened")
}
