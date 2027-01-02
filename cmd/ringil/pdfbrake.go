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
	opensIn = `\b(?:open|ZipFile|PdfReader|PdfFileReader|Document|copy|copy2|copyfile|FileIO)\s*\(\s*`
	// writes is a file opened to be written.
	writes = `\s*,\s*(?:mode\s*=\s*)?["'][rb]?[wax]`
	// before is what may come before the name of a command.
	before = `(?:(?:if|then|do|while|until|else|!|time|env|nice|sudo|exec|timeout(?:\s+-\S+)*\s+\d\S*|\w+=[^\s;|&]*)\s+)*(?:[\w./~-]*/)?`
)

var (
	pdfOpened = regexp.MustCompile(opensIn + pdfQuoted + `(` + writes + `)?`)
	varOpened = regexp.MustCompile(opensIn + `(\w+)\s*(?:` + `(` + writes + `)|[),])`)
	pdfNamed  = regexp.MustCompile(`\b(\w+)\s*(?:=|\bin\b)\s*[\[(]?\s*` + pdfQuoted)
	// pdfCommand finds the commands that read the files they name, and what
	// comes with them.
	pdfCommand = regexp.MustCompile("(?m)(?:^|[;|&(`])\\s*" + before + "(?:cat|head|tail|wc|strings|cp|xxd|od|hexdump|file|unzip|qpdf|mutool|gs|pdf\\w+|ocrmypdf)\\s([^;|&\\n`]*)")
	pdfWord    = regexp.MustCompile(pdfQuoted + `|((?:\\.|[^\s"'\\;|&()<>=])+\.(?i:pdf))(?:\s|\)|$)`)
	// notRead is what a command writes in, and what it only says.
	notRead = regexp.MustCompile(`\d*>+\s*(?:"[^"\n]*"|'[^'\n]*'|(?:\\.|[^\s\\])+)|\s#.*`)
	hereIn  = regexp.MustCompile(`<<-?\s*["']?(\w+)`)
)

// pdfsOpened are the PDFs that a command, or code of Python, would read: one
// only said, as in a list, or written, is not. Not every way to open one is
// known here: the others end as any file that is not there.
func pdfsOpened(line string) []string {
	names := openedInPython(line)
	for _, c := range pdfCommand.FindAllStringSubmatch(withoutHere(line), -1) {
		for _, m := range pdfWord.FindAllStringSubmatch(notRead.ReplaceAllString(c[1], ""), -1) {
			names = append(names, m[1]+m[2]+strings.ReplaceAll(m[3], `\`, "")) // one of them alone
		}
	}
	return names
}

func openedInPython(line string) (names []string) {
	held := map[string]bool{}
	for _, m := range varOpened.FindAllStringSubmatch(line, -1) {
		if m[2] == "" { // else it is written
			held[m[1]] = true
		}
	}
	for _, m := range pdfNamed.FindAllStringSubmatch(line, -1) {
		if held[m[1]] {
			names = append(names, m[2]+m[3])
		}
	}
	for _, m := range pdfOpened.FindAllStringSubmatch(line, -1) {
		if m[3] == "" {
			names = append(names, m[1]+m[2])
		}
	}
	return names
}

// withoutHere is a command without the texts given in it (<<EOF).
func withoutHere(line string) string {
	var out []string
	end := ""
	for l := range strings.Lines(line) {
		if end != "" {
			if strings.TrimSpace(l) == end {
				end = ""
			}
			continue
		}
		out = append(out, l)
		if m := hereIn.FindStringSubmatch(l); m != nil {
			end = m[1]
		}
	}
	return strings.Join(out, "")
}

// noPDFHere is what is said of a command that would open a PDF of the user's
// which the terminal, open for another job, has not; "" for any other.
func (c *cli) noPDFHere(o *openTo, line string) string {
	if o.asked || o.shows(kindPDF) {
		return ""
	}
	start := pathsec.Real(c.terminalStart())
	if start == "" {
		return ""
	}
	for _, n := range pdfsOpened(line) {
		real := realFrom(start, n)
		if !there(real) || kindOfFile(real) != kindPDF || c.closed(real) != nil || o.hasPDF(start, real) {
			continue
		}
		return filepath.Base(real) + " is not worked on in the terminal, and is not in its folder: do not look for it there. " + kindTools[kindPDF] + ". " + c.instead(real)
	}
	return ""
}

// realFrom is the file that a command started in start calls name.
func realFrom(start, name string) string {
	if !filepath.IsAbs(name) {
		name = filepath.Join(start, filepath.FromSlash(name))
	}
	return pathsec.Real(name)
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
