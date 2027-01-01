// print.go: a page the agent made, as a PDF
//
// It is the browser of the app's window that prints it, as the camera takes
// its picture: a page of no origin and with no network, never shown, one at a
// time with the pictures. All that is the same on every system is here; each
// system's part (browser_*.go) opens the page, prints it in a file, and no
// more.
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package camera

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/pdf"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// Sheet is a page to print: the page is opened as for its picture (Shot), and
// once it says it is ready is printed on Paper, its backgrounds too, nothing
// written around it, in the file Plain. A browser that writes no links in what
// it prints then runs Mark, whose answer is Printout.Links, and when that is
// not "[]" prints the page again in the file Marked.
type Sheet struct {
	Shot
	Paper         Paper
	Plain, Marked string
	Mark          string
}

// Printout is what a page printed said of itself, and its links as Mark gave
// them: "" from a browser that wrote them in the PDF.
type Printout struct{ Said, Links string }

// Printer prints a page. Nil where there is no window.
type Printer func(ctx context.Context, s Sheet) (Printout, error)

const (
	// printTime bounds a print, from when the page is asked for.
	printTime = time.Minute
	// maxPrinted bounds the PDF a browser writes.
	maxPrinted = 200 << 20
)

//go:embed camera_print.js
var cameraPrintJS string

//go:embed camera_filter.js
var cameraFilterJS string

var errPrintSlow = errors.New(clierr.Usage, "it took over a minute: a script of the page does not end, or there is too much in it")

// PrintedPage is a page as a PDF.
type PrintedPage struct {
	PDF   []byte
	Paper Paper
	// Lost are the links that do not work in it: their address is no
	// address, or they are not on the paper.
	Lost int
	Page Page
}

// Print has press print the file (Take).
func Print(ctx context.Context, press Printer, office func() string, file serve.ToDraw) (out PrintedPage, err error) {
	folder, err := os.MkdirTemp("", "ringil-print-")
	if err != nil {
		return out, errors.Wrap(err, clierr.Usage, "no room to print the page")
	}
	defer func() { _ = os.RemoveAll(folder) }()
	s := Sheet{Plain: filepath.Join(folder, "plain.pdf"), Marked: filepath.Join(folder, "marked.pdf"), Paper: PaperOf(file.Draw().Page)}
	s.Ready = rand.Text()
	s.Mark = fmt.Sprintf("window[%q](%d)", s.Ready+"mark", pdf.MaxMarks)
	wide, high := s.Paper.inside()
	s.Width, s.Height = int(math.Round(wide*96/perInch)), int(math.Ceil(high*96/perInch))
	file.Script, file.Nonce = script(s.Ready, nil, fmt.Sprintf("%s(%.3f, %.3f, %s)", strings.TrimSpace(cameraPrintJS), wide*96/perInch, high*96/perInch, strings.TrimSpace(cameraFilterJS))), rand.Text()
	var did Printout
	out.Paper = s.Paper
	out.Page, err = given(ctx, office, s.Shot, file, printTime, errPrintSlow, func(ctx context.Context, shot Shot) (string, error) {
		s.Shot = shot
		did, err = press(ctx, s)
		return did.Said, err
	})
	if err != nil {
		return out, err
	}
	out.PDF, out.Lost, err = s.finished(ctx, did.Links, out.Page.Pages)
	return out, err
}

// inside is what the margins leave.
func (p Paper) inside() (wide, high float64) {
	return p.Wide - p.Left - p.Right, p.High - p.Top - p.Bottom
}

// rounded is the paper WebKit is given for p. It lays a page out as wide as
// the paper, in whole pixels, and as tall as the paper's shape makes that, the
// rest left out: 297 mm, 1122.5 pixels, were 1122, and what is as tall as its
// page went on another. This high, a page is the pixels that it takes, whole
// (12 papers measured, 1/1); pdf.Printed gives it its own size back.
func (p Paper) rounded() float64 {
	wide, high := p.inside()
	return p.Top + p.Bottom + (math.Ceil(high*96/perInch)+0.5)*wide/math.Round(wide*96/perInch)
}

// finished is the PDF of the page, from the files it was printed in.
func (s Sheet) finished(ctx context.Context, links string, pages int) (data []byte, lost int, err error) {
	const pt = 72 / perInch
	p := pdf.Printed{Wide: s.Paper.Wide * pt, High: s.Paper.High * pt, Pages: pages,
		Margins: [4]float64{s.Paper.Top * pt, s.Paper.Right * pt, s.Paper.Bottom * pt, s.Paper.Left * pt}, Own: s.Link[:strings.LastIndex(s.Link, "/")]}
	if p.Plain, err = printedIn(s.Plain); err != nil {
		return nil, 0, err
	}
	if json.Unmarshal([]byte(links), &p.Links) == nil && len(p.Links) > 0 {
		if p.Marked, err = printedIn(s.Marked); err != nil {
			return nil, 0, err
		}
	}
	data, lost, err = p.Finish(ctx)
	if err != nil && ctx.Err() == nil {
		err = errors.Wrap(err, clierr.Usage, "the page was not printed well")
	}
	return data, lost, err
}

func printedIn(file string) ([]byte, error) {
	is, err := os.Stat(file)
	if err != nil || is.Size() == 0 {
		return nil, errors.New(clierr.Usage, "nothing was printed")
	}
	if is.Size() > maxPrinted {
		return nil, errors.New(clierr.Usage, "its PDF is too large, over 200 MB: make its pictures smaller")
	}
	return os.ReadFile(file) // #nosec G304 -- a file of ours
}
