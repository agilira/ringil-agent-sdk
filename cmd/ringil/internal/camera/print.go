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

	"github.com/agilira/ringil-agent-sdk/artifact"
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
	// officeTime is for an Office file, whose pages are laid out first: 300
	// take most of a minute.
	officeTime = 3 * time.Minute
	// maxPrinted bounds the PDF a browser writes.
	maxPrinted = 200 << 20
)

//go:embed camera_print.js
var cameraPrintJS string

//go:embed camera_sheets.js
var cameraSheetsJS string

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

// Said is what the agent is told of the page as it was printed: on what, and
// all that is not in the PDF as it is on a screen.
func (p PrintedPage) Said() string {
	var said []string
	add := func(there bool, what string) {
		if there {
			said = append(said, what)
		}
	}
	on := fmt.Sprintf("Printed on paper of %g x %g mm", math.Round(p.Paper.Wide*10)/10, math.Round(p.Paper.High*10)/10)
	if p.Page.Sizes != nil {
		on = fmt.Sprintf("All %d pages, as they are in the file. What is wrong in the file too is told to the user, and the file changed only if they ask", p.Page.Pages)
	} else if !p.Paper.Asked {
		on += ", for the page asks for none (@page { size: ...; margin: ... })"
	}
	add(true, on+".")
	add(len(p.Page.Cut) > 0, "CUT OFF, past the edge of the paper, in a part that scrolls, or closed: "+few(p.Page.Cut, " | ")+". Correct the page before you say it is done: what is in it is as wide as the paper (width: 100%, smaller letters, or @page { size: A4 landscape }), nothing scrolls (no fixed height, no overflow: auto), and each <details> is open.")
	add(p.Lost > 0, fmt.Sprintf("Links that do not work in the PDF: %d. One goes to a whole address (https://...) or to a place of the page (#name), not to another file.", p.Lost))
	add(p.Page.Columns > 0, fmt.Sprintf("Texts in columns (CSS columns) that are in ONE column in the PDF: %d. To have them side by side, put the text in separate boxes of a row (display: flex or grid), each no taller than a page, and print again.", p.Page.Columns))
	add(p.Page.Softened > 0, fmt.Sprintf("Things whose filter (blur, shadow, black and white, ...) is not in the PDF: %d. They are there, without it.", p.Page.Softened))
	add(p.Paper.More, "What @page says of some pages alone, or puts in the margins (a page number), is not in the PDF.")
	add(p.Page.Broken > 0, fmt.Sprintf("Pictures that are not in the PDF: %d. A page has those of its own folder, nothing from the web.", p.Page.Broken))
	add(p.Page.Fontless, "A typeface it asks for could not be had: another is in its place.")
	return strings.Join(said, "\n") + p.Page.wrong()
}

// Print has press print the file (Take).
func Print(ctx context.Context, press Printer, office func() string, file serve.ToDraw) (out PrintedPage, err error) {
	folder, err := os.MkdirTemp("", "ringil-print-")
	if err != nil {
		return out, errors.Wrap(err, clierr.Usage, "no room to print the page")
	}
	defer func() { _ = os.RemoveAll(folder) }()
	s := Sheet{Plain: filepath.Join(folder, "plain.pdf"), Marked: filepath.Join(folder, "marked.pdf")}
	file.Print = true
	s.Paper = paperFor(file)
	s.Ready = rand.Text()
	s.Mark = fmt.Sprintf("window[%q](%d)", s.Ready+"mark", pdf.MaxMarks)
	wide, high := s.Paper.inside()
	s.Width, s.Height = int(math.Round(wide*96/perInch)), int(math.Ceil(high*96/perInch))
	limit, does := printTime, fmt.Sprintf("%s(%.3f, %.3f, %s, %t)", strings.TrimSpace(cameraPrintJS), wide*96/perInch, high*96/perInch, strings.TrimSpace(cameraFilterJS), file.Kind == artifact.SVG)
	if file.Kind == artifact.Office {
		limit, does = officeTime, strings.TrimSpace(cameraSheetsJS)
	}
	file.Script, file.Nonce = script(s.Ready, nil, does), rand.Text()
	var did Printout
	out.Paper = s.Paper
	out.Page, err = given(ctx, office, s.Shot, file, limit, errPrintSlow, func(ctx context.Context, shot Shot) (string, error) {
		s.Shot = shot
		did, err = press(ctx, s)
		return did.Said, err
	})
	if err != nil {
		return out, err
	}
	if out.Page.Broken < 0 {
		return out, errors.New(clierr.Usage, "it is not a valid SVG. Check its XML (every element closed, quotes, & written &amp;, the xmlns)")
	}
	if file.Kind == artifact.Office {
		if err := s.Paper.holds(out.Page.Sizes); err != nil {
			return out, err
		}
	}
	out.PDF, out.Lost, err = s.finished(ctx, did.Links, out.Page)
	return out, err
}

// paperFor is the paper that the file is printed on.
func paperFor(file serve.ToDraw) Paper {
	switch file.Kind {
	case artifact.SVG:
		return drawingPaper(file.Data)
	case artifact.Office:
		return officePaper(file.Path, file.Data)
	}
	return PaperOf(file.Draw().Page)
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
func (s Sheet) finished(ctx context.Context, links string, page Page) (data []byte, lost int, err error) {
	const pt = 72 / perInch
	p := pdf.Printed{Wide: s.Paper.Wide * pt, High: s.Paper.High * pt, Pages: page.Pages, Sizes: page.Sizes,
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
