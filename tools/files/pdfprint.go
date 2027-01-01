// pdfprint.go: the pages edit_pdf makes a PDF of
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"bytes"
	"context"
	"path/filepath"
	"slices"
	"strings"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
)

// Printed is a page as a PDF, and what the model is told of it: above all what
// of the page is not in the PDF.
type Printed struct {
	PDF  []byte
	Said string
}

// printTold is what edit_pdf says of pages, where they can be printed.
const printTold = "To make a PDF of something new, or of a page there already, write it as one HTML page and give that in from: it is printed as it is, with the pictures, styles and typefaces of its folder, its text real text and its links live. " +
	"The page says its paper: @page { size: A4; margin: 15mm }, and each part that begins a sheet has break-before: page. An SVG is printed on paper of its own size. " +
	"To correct what it says or how it looks, change the page and call this again with the same path. "

// isPage: path is of a page or a drawing, which is printed.
func isPage(path string) bool {
	kind, _ := artifact.KindOf(path, "")
	return kind == artifact.HTML || kind == artifact.SVG
}

// printAll makes PDFs of those of sources that are pages. Its errors are not
// ErrCannot: no command prints a page that a browser does not.
func (w *workspace) printAll(ctx context.Context, sources []source) error {
	total := 0
	for i := range sources {
		s := &sources[i]
		if isPage(s.Path) {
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
