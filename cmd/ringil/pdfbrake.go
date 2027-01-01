// pdfbrake.go: a command that would open a PDF the terminal has not
//
// A chat took 35 steps to look for a PDF in the terminal, where there is none:
// its folder showed it, Python did not find it, and each answer read as a small
// mistake to try again (Antonio, 1/1/2027). It is stopped before the first.
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/agilira/ringil-agent-sdk/pathsec"
)

const (
	pdfQuoted = `[rRbBfF]{0,2}(?:"([^"\n]*\.(?i:pdf))"|'([^'\n]*\.(?i:pdf))')`
	// opensIn are the calls of Python that read the file they are given first.
	opensIn = `(?:\b(?:open|ZipFile|PdfReader|PdfFileReader|Document|copy|copy2|copyfile|Path|FileIO)\s*\(\s*)`
)

var (
	// pdfPython finds the libraries that only read or change PDFs.
	pdfPython = regexp.MustCompile(`(?m)^\s*(?:import|from)\s+(?:fitz|pymupdf|pypdf\w*|PyPDF2|pdfplumber|pikepdf|pdfminer)\b`)
	pdfOpened = regexp.MustCompile(opensIn + pdfQuoted + `(\s*,\s*["'][wax])?`)
	pdfNamed  = regexp.MustCompile(`(?:\b(\w+)\s*=\s*)?` + pdfQuoted)
	varOpened = regexp.MustCompile(opensIn + `(\w+)\s*[),]`)
	// pdfCommand finds the commands that read the files they name, and what
	// comes with them.
	pdfCommand = regexp.MustCompile(`(?m)(?:^|[;|&(])\s*(?:cat|head|tail|wc|strings|cp|xxd|od|hexdump|file|unzip|qpdf|mutool|pdf\w+|ocrmypdf)\s([^;|&\n]*)`)
	pdfWord    = regexp.MustCompile(pdfQuoted + `|((?:\\.|[^\s"'\\;|&()<>=])+\.(?i:pdf))(?:\s|$)`)
)

// pdfsOpened are the PDFs that a command, or code of Python, would read: one
// only said, as in a list, is not.
func pdfsOpened(line string) []string {
	names := openedInPython(line)
	for _, c := range pdfCommand.FindAllStringSubmatch(line, -1) {
		for _, m := range pdfWord.FindAllStringSubmatch(c[1], -1) {
			names = append(names, m[1]+m[2]+strings.ReplaceAll(m[3], `\`, "")) // one of them alone
		}
	}
	return names
}

func openedInPython(line string) (names []string) {
	library, held := pdfPython.MatchString(line), map[string]bool{}
	for _, m := range varOpened.FindAllStringSubmatch(line, -1) {
		held[m[1]] = true
	}
	for _, m := range pdfNamed.FindAllStringSubmatch(line, -1) {
		if library || held[m[1]] {
			names = append(names, m[2]+m[3])
		}
	}
	for _, m := range pdfOpened.FindAllStringSubmatch(line, -1) {
		if m[3] == "" { // else it is written
			names = append(names, m[1]+m[2])
		}
	}
	return names
}

// noPDFHere is what is said of a command that would open a PDF of the user's
// which the terminal, open for another job, has not; "" for any other.
func (c *cli) noPDFHere(o *openTo, line string) string {
	if o.asked || o.shows(kindPDF) {
		return ""
	}
	start := pathsec.Real(c.terminalStart())
	for _, n := range pdfsOpened(line) {
		at := n
		if !filepath.IsAbs(at) {
			at = filepath.Join(start, filepath.FromSlash(n))
		}
		real := pathsec.Real(at)
		if !there(real) || kindOfFile(real) != kindPDF || c.closed(real) != nil || o.hasPDF(start, real) {
			continue
		}
		return filepath.Base(real) + " is not worked on in the terminal, and is not in its folder: do not look for it there. " + kindTools[kindPDF] + ". " + c.instead(real)
	}
	return ""
}

// hasPDF: commands made the file at real, or were given it.
func (o *openTo) hasPDF(start, real string) bool {
	if o.tried[real] {
		return true
	}
	rel, err := filepath.Rel(start, real)
	if err != nil || o.bench == nil || !filepath.IsLocal(rel) {
		return false
	}
	_, err = os.Lstat(filepath.Join(o.bench.dir, rel))
	return err == nil
}

// instead is what to do when it is the text of the PDF at real that is to change.
func (c *cli) instead(real string) string {
	const no = "No program rewrites the text of a PDF. "
	if c.press == nil {
		return no + "If that is what was asked, answer the user now: say so, and offer to make the document again."
	}
	if page, _ := c.printedFrom(context.Background(), real); page != "" && there(page) {
		return no + "This one was printed from the page " + said(page) + ": correct that, and print it again with edit_pdf."
	}
	return no + "If that is what was asked, answer the user now: say so, and offer to make it again as a page (HTML), that edit_pdf makes a PDF of. It will not look quite the same."
}
