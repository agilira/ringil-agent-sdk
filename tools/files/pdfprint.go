// pdfprint.go: the pages edit_pdf makes a PDF of
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/sheet"
)

// Printed is a page as a PDF, and what the model is told of it: above all what
// of the page is not in the PDF.
type Printed struct {
	PDF  []byte
	Said string
}

// printTold is what edit_pdf says of pages, where they can be printed.
const printTold = "To make a PDF of something new, or of a page there already, write it as one HTML page and give that in from: the PDF is that design as it is on a screen, with the pictures, styles and typefaces of its folder, its text real text and its links live. What @media print says counts for nothing, but for its paper. " +
	"The page says its paper: @page { size: A4; margin: 15mm }, and each part that begins a sheet has break-before: page; slides are @page { size: 1280px 720px; margin: 0 }, each as large as that. An SVG has paper of its own size. " +
	"A Word or PowerPoint file (.docx, .pptx) in from becomes a PDF as it is, all its pages, with no program to look for; an Excel file does not. " +
	"To correct what it says or how it looks, change the page and call this again with the same path. "

// Prints: edit_pdf makes a PDF of what is at path, a page, a drawing, or a file
// of Word or PowerPoint. Of Excel it does not: a sheet has no pages.
func Prints(path string) bool {
	switch kind, _ := artifact.KindOf(path, ""); kind {
	case artifact.HTML, artifact.SVG:
		return true
	case artifact.Office:
		return !sheet.Is(path)
	}
	return false
}

// printAll makes PDFs of those of sources that are pages. Its errors are not
// ErrCannot: no command prints a page that a browser does not.
func (w *workspace) printAll(ctx context.Context, sources []source) error {
	total := 0
	for i := range sources {
		s := &sources[i]
		if Prints(s.Path) {
			if w.print == nil {
				return agent.ToolError(ErrInput, filepath.Base(s.Path)+" cannot be printed here: only the Ringil app, with its window, makes a PDF of a page. Tell the user, and do not look for a program that does it.")
			}
			if len(bytes.TrimSpace(s.Data)) == 0 {
				return agent.ToolError(ErrInput, filepath.Base(s.Path)+" is empty: there is nothing to print.")
			}
			p, err := w.print(ctx, s.Path, s.Data)
			if err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				return agent.ToolError(ErrInput, filepath.Base(s.Path)+" was not printed: "+strings.TrimSuffix(err.Error(), ".")+". No PDF was written.")
			}
			s.Data, s.printed, s.said = p.PDF, true, p.Said
		}
		if total += len(s.Data); total > maxSave {
			return tooLarge()
		}
	}
	return nil
}

func tooLarge() error {
	return agent.ToolError(ErrCannot, "Together the PDFs are larger than 256 MiB.")
}

// saidOf is what is told of the pages printed among sources.
func saidOf(sources []source) (said []string) {
	for _, s := range sources {
		if s.printed {
			said = append(said, filepath.Base(s.Path)+": "+s.said)
		}
	}
	return said
}

// fresh are the pages to be looked at in a PDF just made: those the changes
// touched, and those printed, unless a change gave them other numbers.
func fresh(printed, changed []int, in editPDFIn) []int {
	for _, c := range in.Changes {
		if slices.Contains([]string{"move", "remove", "keep"}, c.Action) {
			return changed
		}
	}
	out := slices.Concat(printed, changed)
	slices.Sort(out)
	return slices.Compact(out)
}

// upTo are the numbers from 1 to n.
func upTo(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i + 1
	}
	return out
}

// origin is the page that the PDF at real was printed from, "" for none.
func (w *workspace) origin(ctx context.Context, real string) (page string, reworked bool) {
	if w.printedFrom == nil || w.print == nil {
		return "", false
	}
	return w.printedFrom(ctx, real)
}

// goesOver: what is made of sources may take the place of the PDF at real, of an
// earlier work, with nothing of it lost; goesOn, that PDF is one of them.
func (w *workspace) goesOver(ctx context.Context, sources []source, real string, goesOn bool) bool {
	return goesOn && whole(sources) || w.printsAgain(ctx, sources, real)
}

// printsAgain: sources are the page that the PDF at real was printed from, and
// nothing that was done to the PDF since would be lost.
func (w *workspace) printsAgain(ctx context.Context, sources []source, real string) bool {
	if !whole(sources) || !Prints(sources[0].Path) {
		return false
	}
	page, reworked := w.origin(ctx, real)
	return page != "" && !reworked && pathsec.Real(page) == pathsec.Real(sources[0].Path)
}

// originText says what page the PDF at real was printed from: to correct it, it
// is that page that is changed.
func (w *workspace) originText(ctx context.Context, real string) string {
	page, reworked := w.origin(ctx, real)
	if page == "" {
		return ""
	}
	if _, err := os.Stat(page); err != nil {
		return "[It was printed from a page that is no longer there, " + w.display(page) + ". To change its text, make the page again and a new PDF of it, and tell the user.]\n\n"
	}
	said := "[It was printed from the page " + w.display(page) + ". To change what it says or how it looks, correct that page and print it again: edit_pdf with the page in from, and in path "
	if reworked {
		return said + "a new name: this PDF was changed itself since, and that would be lost. Make those changes again, if they are still wanted.]\n\n"
	}
	return said + "this same PDF.]\n\n"
}
