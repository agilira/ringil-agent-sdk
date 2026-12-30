// sheet.go: the results of a workbook's formulas, worked out and written
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package sheet works out the formulas of an Excel workbook and writes
// their results in it, so that a total is never empty nor old, and says
// which ones it could not, or found different: no number goes wrong unsaid.
package sheet

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	stderrors "errors"
	"io"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	spreadsheets "github.com/agilira/go-spreadsheets"
)

const (
	// MaxFile is the largest workbook worked out.
	MaxFile = 20 << 20
	// maxUnzipped bounds what one unzips to.
	maxUnzipped = 256 << 20
	// maxTime bounds the work on one.
	maxTime = 20 * time.Second
	// maxCheck bounds the check of the results a file had: it is the lesser
	// work, and takes nothing from the time of the other.
	maxCheck = 5 * time.Second
	// maxNamed is how many cells of a kind are named; the others are counted.
	maxNamed = 10
)

var (
	aFormula = regexp.MustCompile(`<(\w+:)?f[\s/>]`)
	noResult = regexp.MustCompile(`(</(\w+:)?f>|<(\w+:)?f\s[^<>]*/>)\s*(<(\w+:)?v(\s[^<>]*)?></(\w+:)?v>|<(\w+:)?v(\s[^<>]*)?/>)?\s*</(\w+:)?c>`)
	// one at a time: a large one takes hundreds of MB
	one = make(chan struct{}, 1)
)

// turn waits for the one place, no longer than ctx.
func turn(ctx context.Context) (func(), error) {
	select {
	case one <- struct{}{}:
		return func() { <-one }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Is: the file at path is a workbook this package works out.
func Is(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".xlsx", ".xlsm":
		return true
	}
	return false
}

// Lacks: a formula of the workbook data has no result in it.
func Lacks(data []byte) bool { return inSheets(data, noResult) }

// inSheets: what is in a worksheet of the workbook data.
func inSheets(data []byte, what *regexp.Regexp) bool {
	if len(data) > MaxFile {
		return false
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return false
	}
	left := int64(maxUnzipped)
	for _, part := range z.File {
		if !strings.HasPrefix(part.Name, "xl/worksheets/") || !strings.HasSuffix(part.Name, ".xml") {
			continue
		}
		r, err := part.Open()
		if err != nil {
			return false
		}
		in := &io.LimitedReader{R: r, N: left}
		found := what.MatchReader(bufio.NewReader(in))
		left = in.N
		_ = r.Close()
		if found || left <= 0 {
			return found
		}
	}
	return false
}

// Report is what is to be known of a workbook worked out: cells, each with
// its formula.
type Report struct {
	Unknown []string // no result could be worked out: as they were
	Errors  []string // the result is an error, #DIV/0! and its like
	Differ  []string // before the change, the result here was not the file's
	Pivots  bool     // it has pivot tables, which are not made again here

	circular []string // of the unknown, those that need their own result
}

// Calculate gives the workbook data with the results of its formulas
// written; nil when there is nothing to write: it has none, or it is new
// and those in it are right. before is the workbook as it was, nil for a
// new one: the results it had are checked against those worked out here.
func Calculate(ctx context.Context, data, before []byte) ([]byte, Report, error) {
	var r Report
	if !inSheets(data, aFormula) {
		return nil, r, nil
	}
	done, err := turn(ctx)
	if err != nil {
		return nil, r, err
	}
	defer done()
	if !stale(ctx, data, before, &r) {
		return nil, r, nil
	}
	f, err := open(data)
	if err != nil {
		return nil, r, err
	}
	defer func() { _ = f.Close() }()
	out, err := finish(ctx, f, &r, func() error { return nil })
	return out, r, err
}

// stale checks the results the workbook had, and says whether those in it are
// to be written again: always, but for a new one that has them all right.
func stale(ctx context.Context, data, before []byte, r *Report) bool {
	had := before
	if had == nil && !Lacks(data) {
		had = data
	}
	if had == nil || len(had) > MaxFile {
		return true
	}
	var old, checked bool
	r.Differ, old, _, checked = differ(ctx, had)
	return before != nil || !checked || old
}

// finish writes the results of f's formulas, does what is to be done with
// them there, and gives f as a file.
func finish(ctx context.Context, f *spreadsheets.File, r *Report, then func() error) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, maxTime)
	defer cancel()
	issues, err := f.Recalculate(ctx)
	if err != nil {
		return nil, err
	}
	for _, i := range issues {
		r.Unknown = append(r.Unknown, named(i))
		if stderrors.Is(i.Err, spreadsheets.ErrFormulaCircular) {
			r.circular = append(r.circular, named(i))
		}
	}
	r.Errors = errorCells(f)
	f.Pkg.Range(func(name, _ any) bool {
		r.Pivots = strings.HasPrefix(name.(string), "xl/pivotTables/pivotTable")
		return !r.Pivots
	})
	if err := then(); err != nil {
		return nil, err
	}
	out, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// readDay is how a day of no written order is read here.
const readDay = "yyyy-mm-dd"

func open(data []byte) (*spreadsheets.File, error) {
	return spreadsheets.OpenReader(bytes.NewReader(data), spreadsheets.Options{UnzipSizeLimit: maxUnzipped, ShortDatePattern: readDay})
}

// differ are the formulas of the workbook whose result is not the one worked
// out here; old, that some result is to be written again. ok is false for one
// that cannot be read, or in time; circular, that some formula needs its own. A result that is none, or the 0 some
// programs write in its place, is no result to tell of.
func differ(ctx context.Context, data []byte) (out []string, old, circular, ok bool) {
	ctx, cancel := context.WithTimeout(ctx, maxCheck)
	defer cancel()
	f, err := open(data)
	if err != nil {
		return nil, false, false, false
	}
	defer func() { _ = f.Close() }()
	issues, err := f.CheckFormulas(ctx)
	if err != nil {
		return nil, false, false, false
	}
	for _, i := range issues {
		if i.Err != nil {
			circular = circular || stderrors.Is(i.Err, spreadsheets.ErrFormulaCircular)
			continue
		}
		old = true
		if i.Stored != "" && i.Stored != "0" {
			out = append(out, named(i)+": "+i.Stored+" in the file, "+i.Calculated+" now")
		}
	}
	return out, old, circular, true
}

func named(i spreadsheets.FormulaIssue) string {
	formula := []rune(i.Formula)
	if len(formula) > 80 {
		formula = append(formula[:80], '…')
	}
	return i.Sheet + "!" + i.Cell + " =" + strings.TrimPrefix(string(formula), "=")
}

// errorCells are the cells that hold an error.
func errorCells(f *spreadsheets.File) []string {
	var out []string
	for _, name := range f.GetSheetList() {
		cells, err := f.SearchSheet(name, `^#(DIV/0!|REF!|NAME\?|VALUE!|N/A|NUM!|NULL!|SPILL!|CALC!)$`, true)
		if err != nil {
			continue // a chart's sheet
		}
		for _, cell := range cells {
			formula, _ := f.GetCellFormula(name, cell)
			if formula == "" {
				continue // a word the person wrote
			}
			value, _ := f.GetCellValue(name, cell)
			out = append(out, named(spreadsheets.FormulaIssue{Sheet: name, Cell: cell, Formula: formula})+": "+value)
		}
	}
	return out
}

// String says the report to the agent; "" when all went well.
func (r Report) String() string {
	var b strings.Builder
	say := func(what string, cells []string) {
		if len(cells) == 0 {
			return
		}
		for _, part := range []string{"\n", what, " (", strconv.Itoa(len(cells)), "): ", strings.Join(cells[:min(len(cells), maxNamed)], "; ")} {
			b.WriteString(part)
		}
		if len(cells) > maxNamed {
			b.WriteString("; ...")
		}
	}
	say("Formulas whose result is an error", r.Errors)
	say("Formulas left for Excel to work out", r.Unknown)
	if len(r.Unknown) > len(r.circular) {
		b.WriteString("\nExcel works them out as it opens the file; until then they show what they had. The change is made and there is nothing else to do for them: tell the user in a few words.")
	}
	if r.Pivots {
		b.WriteString("\nThe pivot tables, and their charts, still show the numbers of before: Excel makes them again when it opens the file. Say so to the user.")
	}
	say("Formulas whose result was different in the file before this change", r.Differ)
	return b.String()
}
