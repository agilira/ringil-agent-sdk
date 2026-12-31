// books.go: the workbooks a command makes or changes, their results written
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/internal/atomicfile"
	"github.com/agilira/ringil-agent-sdk/sheet"
)

// ErrBookChanged: a workbook was saved by someone else meanwhile.
const ErrBookChanged errors.ErrorCode = "BOOK_CHANGED"

// ErrBookApart: a command would open a workbook as an archive.
const ErrBookApart errors.ErrorCode = "BOOK_APART"

// aBook is a workbook's path on a command line.
const aBook = `(?:"[^"\n]*\.xls[xm]"|'[^'\n]*\.xls[xm]'|[^\s"';|&()]*\.xls[xm](?:$|[\s"';|&()]))`

var (
	// bookOpened: an archive tool that takes from a workbook, or makes one.
	bookOpened = regexp.MustCompile(`(?i)\b(?:unzip|zipinfo)\s+(?:-\S+\s+)*` + aBook + `|\bzipgrep\s+(?:-\S+\s+)*\S+\s+` + aBook + `|\bbsdtar\s+-?\w*f\s+` + aBook + `|(?:^|[\s;&|(])zip\s+(?:-\S+\s+)*` + aBook + `|\b7za?\s+\w+\s+(?:-\S+\s+)*` + aBook)
	bookNamed  = regexp.MustCompile(`(?i)\.xls[xm]\b`)
	zipNamed   = regexp.MustCompile(`(?i)\.zip\b`)
	// bookMedia: the pictures in a workbook are taken out so, nothing else
	// gives them.
	bookMedia = regexp.MustCompile(`\bxl/media\b`)
)

// takesBookApart says whether bash's input opens a workbook as the archive
// it is: a model that wrote its parts by hand took 57 files and lost the
// dates (29/12, Antonio). It guides, it is no wall: what it does not see is
// run.
func takesBookApart(input json.RawMessage) bool {
	var in struct {
		Command string `json:"command"`
	}
	_ = json.Unmarshal(input, &in)
	if bookMedia.MatchString(in.Command) {
		return false
	}
	return bookOpened.MatchString(in.Command) ||
		strings.Contains(in.Command, "zipfile") && bookNamed.MatchString(in.Command) && !zipNamed.MatchString(in.Command)
}

// ErrPDFApart: a command would work on a PDF with other programs.
const ErrPDFApart errors.ErrorCode = "PDF_APART"

// started comes before the name of a program where a command or a script runs it.
const started = `(?i)(?:^|[;&|({!\n"']|\b(?:sudo|xargs|nice|time|env|exec|run|do|then|else|if|while|timeout\s+\S+)\s)` +
	`\s*(?:-\S+\s+(?:\d+\s+)?)*(?:\w+=\S*\s+)*(?:[\w.~-]*/)*`

// pdfPrograms are those that take a PDF apart, or put one together, where a
// command or a script runs them: only their name is nothing.
var pdfPrograms = regexp.MustCompile(started + `(?:` +
	`(?:qpdf|pdftk|pdfseparate|pdfunite|pdftotext|mutool|ps2pdf|pdfjam|pdfcpu|ocrmypdf|cpdf|pdfsizeopt)(?:[\s"']|$)` +
	`|(?:gs|ghostscript|mogrify)[\s"'][^;&|\n]*\.pdf\b` +
	`|(?:gs|ghostscript)\s[^;&|\n]*pdfwrite` +
	`|pdftocairo[\s"'][^;&|\n]*-pdf\b` +
	`|(?:convert|magick)[\s"'][^;&|\n]*\.pdf\b[^;&|\n]*\.pdf\b)` +
	`|(?:\b(?:import|from|install)|\s-m)\s[^;&|\n]*\b(?:pypdf2?|pikepdf|pymupdf|pdfplumber|pdfminer|ocrmypdf|fitz)(?:[\s.,;"'=\[]|$)`)

// takesPDFApart says whether bash's input works on a PDF with them: a model
// split one with twenty scripts, and tried to open another without its
// password (30/12). It guides, it is no wall.
func takesPDFApart(input json.RawMessage) bool {
	var in struct {
		Command string `json:"command"`
	}
	_ = json.Unmarshal(input, &in)
	parts, seps, _ := commandsIn(unheard.ReplaceAllString(strings.ReplaceAll(in.Command, "\\\n", " "), ""))
	var kept []string
	for i, one := range parts {
		if strings.ContainsAny(one, "`>") || strings.Contains(one, "$(") || !onlySays.MatchString(one) || (seps[i] == "|" && echoOrPrintf.MatchString(one)) {
			kept = append(kept, one)
		}
	}
	return pdfPrograms.MatchString(strings.Join(kept, "\n"))
}

// onlySays finds a command to which a program's name is a text, or that asks
// it for no work.
var (
	onlySays     = regexp.MustCompile(`^\s*(?:(?:echo|printf|grep|rg|git|which|man)\s|\S+\s+(?:--version|--help)\s*$)`)
	echoOrPrintf = regexp.MustCompile(`^\s*(?:echo|printf)\s`)
)

// commandsIn are the commands of a line, the separator after each, and the line
// with what is quoted blanked.
func commandsIn(line string) (parts, seps []string, bare string) {
	bare = blanked(line)
	from := 0
	for _, at := range betweenCommands.FindAllStringIndex(bare, -1) {
		parts = append(parts, line[from:at[0]])
		seps = append(seps, strings.TrimSpace(bare[at[0]:at[1]]))
		from = at[1]
	}
	return append(parts, line[from:]), append(seps, ""), bare
}

// blanked is line with what is quoted blanked, as long as it was; quotes that
// do not close quote nothing.
func blanked(line string) string {
	blank := []byte(line)
	quote := byte(0)
	for i := 0; i < len(line); i++ {
		switch c := line[i]; {
		case escapes(c, quote, line[i+1:]):
			if quote != 0 || line[i+1] != '\n' {
				blank[i], blank[i+1] = '_', '_'
			}
			i++
		case c == quote:
			quote = 0
		case quote != 0:
			blank[i] = '_'
		case strings.IndexByte(`"'`, c) >= 0:
			quote = c
		}
	}
	if quote != 0 {
		return line
	}
	return string(blank)
}

// escapes: c, between those quotes and with rest after it, is a backslash that does.
func escapes(c, quote byte, rest string) bool { return c == '\\' && quote != '\'' && rest != "" }

// handled finds a command that only lists, moves, packs or removes files,
// and betweenCommands parts those of one line.
var (
	handled         = regexp.MustCompile(`^\s*(?:ls|rm|mv|cp|stat|du|mkdir|cd|echo|zip|file|open|xdg-open|cat|head|tail|cut|grep|awk|wc|sort|true|pdfinfo|sha256sum|md5sum|ln|touch|chmod|tar|rsync|test|basename|dirname|realpath|printf|find|\[)(?:\s|$)`)
	finds           = regexp.MustCompile(`^\s*find\s.*\s-(?:exec|ok|delete|fprint)`)
	betweenCommands = regexp.MustCompile(`[;|&\n]+`)
)

// unheard is what a command says sent nowhere, or with the rest: no file is
// written by it.
var unheard = regexp.MustCompile(`2>&1|[12&]?>\s*/dev/null\b`)

// onlyHandles says whether all that a line runs is so.
func onlyHandles(command string) bool {
	clean := unheard.ReplaceAllString(strings.ReplaceAll(command, "\\\n", " "), "")
	parts, _, bare := commandsIn(clean)
	if strings.ContainsAny(bare, "<>") || strings.Contains(clean, "`") || strings.Contains(clean, "$(") {
		return false
	}
	return !slices.ContainsFunc(parts, func(one string) bool {
		return strings.TrimSpace(one) != "" && (!handled.MatchString(one) || finds.MatchString(one))
	})
}

// shutPDF is the PDF that cannot be opened that a command works on, "" for
// none: told to stop, a model still took one apart in fifteen scripts (31/12).
func (c *cli) shutPDF(command string) string {
	if c.ws == nil || onlyHandles(command) {
		return ""
	}
	for _, p := range c.ws.Shut() {
		name := filepath.Base(p)
		if mentionsToken(command, name) {
			return name
		}
	}
	return ""
}

// settledPDF says whether a command works on a PDF that its run was told is
// not made lighter: told in words to stop, a model wrote twelve scripts to do
// it all the same (31/12).
func (c *cli) settledPDF(run, command string) bool {
	return c.ws != nil && !onlyHandles(command) &&
		slices.ContainsFunc(c.ws.Settled(run), func(name string) bool { return mentionsToken(command, name) })
}

func isTokenRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '.' || r == '-'
}

// mentionsToken reports whether command contains name bounded by non-token
// runes, without compiling a regexp per file.
func mentionsToken(command, name string) bool {
	if name == "" {
		return false
	}
	for from := 0; ; {
		i := strings.Index(command[from:], name)
		if i < 0 {
			return false
		}
		start := from + i
		end := start + len(name)
		leftOK := true
		if start > 0 {
			r, _ := utf8.DecodeLastRuneInString(command[:start])
			leftOK = !isTokenRune(r)
		}
		rightOK := true
		if end < len(command) {
			r, _ := utf8.DecodeRuneInString(command[end:])
			rightOK = !isTokenRune(r)
		}
		if leftOK && rightOK {
			return true
		}
		from = start + len(name)
	}
}

// pdfDrawn finds a command that makes pictures of a PDF's pages.
var pdfDrawn = regexp.MustCompile(started + `(?:pdftoppm|pdftocairo|convert|magick)[\s"'][^;&|\n]*\.pdf\b`)

// drawsPDF says whether bash's input draws a PDF.
func drawsPDF(input json.RawMessage) bool { return pdfDrawn.MatchString(commandOf(input)) }

const (
	// maxBooks bounds the bytes of the workbooks kept as they were before a
	// command.
	maxBooks = 64 << 20
	// maxCalculated and maxCalculating bound the workbooks worked out after
	// a command, and the time of all.
	maxCalculated  = 50
	maxCalculating = 40 * time.Second
)

// bookThen is a workbook as it was before a command; data is nil past
// maxBooks.
type bookThen struct {
	data []byte
	at   time.Time
	size int64
}

// booksIn are the workbooks among the files listed, as they are now: a
// command may write one again with no result in it, and what the file said
// is to be checked against.
func booksIn(listed map[string]int64) map[string]bookThen {
	out, left := map[string]bookThen{}, int64(maxBooks)
	for path, size := range listed {
		if !sheet.Is(path) {
			continue
		}
		info, err := os.Lstat(path)
		if err != nil {
			continue
		}
		was := bookThen{at: info.ModTime(), size: size}
		if size <= sheet.MaxFile && size <= left {
			if data, err := readBook(path); err == nil {
				was.data = data
				left -= size
			}
		}
		out[path] = was
	}
	return out
}

// booksWritten are the workbooks among the files listed that a command
// wrote, new or changed; one it only moved, copied or touched is none.
func booksWritten(before map[string]bookThen, listed map[string]int64) []string {
	var out []string
	for path, size := range listed {
		if !sheet.Is(path) {
			continue
		}
		was, there := before[path]
		if there && was.size == size {
			if info, err := os.Lstat(path); err != nil || info.ModTime().Equal(was.at) {
				continue
			}
		}
		if !asBefore(before, path, size) {
			out = append(out, path)
		}
	}
	slices.Sort(out)
	return out
}

// asBefore: the file at path holds what a workbook held before.
func asBefore(before map[string]bookThen, path string, size int64) bool {
	var data []byte
	for _, was := range before {
		if was.data == nil || was.size != size {
			continue
		}
		if data == nil {
			var err error
			if data, err = readBook(path); err != nil {
				return false
			}
		}
		if bytes.Equal(data, was.data) {
			return true
		}
	}
	return false
}

func readBook(path string) ([]byte, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	return atomicfile.Read(root, filepath.Base(path), sheet.MaxFile)
}

// calculated writes the results of the formulas in the workbooks at paths,
// were as in before, and answers what the agent is to know of them. The
// tools that write a workbook leave its results out, and the person would
// see its totals empty, or old.
func calculated(ctx context.Context, paths []string, before map[string]bookThen) string {
	var b strings.Builder
	if n := len(paths) - maxCalculated; n > 0 {
		b.WriteString("\nThe formulas of " + strconv.Itoa(n) + " more workbooks were not calculated: too many at once. Their results may be missing or old: tell the user.")
		paths = paths[:maxCalculated]
	}
	ctx, cancel := context.WithTimeout(ctx, maxCalculating)
	defer cancel()
	for _, path := range paths {
		r, wrote, err := calculateBook(ctx, path, before[path].data)
		name := filepath.Base(path)
		switch {
		case err != nil:
			b.WriteString("\nThe formulas of " + name + " were not calculated: " + err.Error() + ". Their results may be missing or old: tell the user.")
		case wrote:
			b.WriteString("\nThe formulas of " + name + " were calculated and their results written in the file." + r.String())
		case r.String() != "":
			b.WriteString("\nIn " + name + ":" + r.String())
		}
	}
	return b.String()
}

// calculateBook writes the results in the workbook at path; false when it
// has no formula.
func calculateBook(ctx context.Context, path string, before []byte) (sheet.Report, bool, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return sheet.Report{}, false, err
	}
	defer func() { _ = root.Close() }()
	name := filepath.Base(path)
	info, err := root.Lstat(name)
	if err != nil {
		return sheet.Report{}, false, err
	}
	data, err := atomicfile.Read(root, name, sheet.MaxFile)
	if err != nil {
		return sheet.Report{}, false, err
	}
	out, r, err := sheet.Calculate(ctx, data, before)
	if err != nil || out == nil {
		return r, false, err
	}
	// the person may have saved it meanwhile: theirs stays
	if now, err := atomicfile.Read(root, name, sheet.MaxFile); err != nil || !bytes.Equal(now, data) {
		return r, false, errors.New(ErrBookChanged, "the file changed while they were being calculated")
	}
	return r, true, atomicfile.WriteMode(root, name, out, info.Mode().Perm())
}
