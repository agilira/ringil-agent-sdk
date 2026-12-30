// braces.go: the words in braces of a formula, and the names in it
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package sheet

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	spreadsheets "github.com/agilira/go-spreadsheets"
)

var (
	inBraces = regexp.MustCompile(`\{([^{}]+)\}`)
	rowAlone = regexp.MustCompile(`(?i)\bIS[A-Z]+\(\s*\{row\}\s*\)`)
	// ofSheet is a sheet's name in a reference: quoted, or as it is.
	ofSheet = regexp.MustCompile(`'((?:[^']|'')+)'!|([\pL_][\pL\pN_.]*)!`)
)

// withHeads puts, in place of each head in braces, the cell at says for it,
// counted from 0. A word in braces that is no head is refused; rest has the
// parts of the formula out of the braces and of the texts.
func withHeads(written string, names []string, at func(int) string, rest func(string) string) (string, error) {
	var wrong error
	parts := strings.Split(written, `"`)
	for n := 0; n < len(parts); n += 2 { // the texts are the odd ones
		var b strings.Builder
		from := 0
		for _, m := range inBraces.FindAllStringSubmatchIndex(parts[n], -1) {
			b.WriteString(rest(parts[n][from:m[0]]))
			from = m[1]
			word := parts[n][m[2]:m[3]]
			switch i := slices.IndexFunc(names, func(h string) bool { return sameName(h, word) }); {
			case i >= 0:
				b.WriteString(at(i))
			case place.MatchString(parts[n][m[0]:m[1]]) || constants(word):
				b.WriteString(parts[n][m[0]:m[1]])
			default:
				wrong = bad("The formula ", written, " has {", word, "}, and there is no such head. The heads are: ", strings.Join(names, ", "), ".")
			}
		}
		b.WriteString(rest(parts[n][from:]))
		parts[n] = b.String()
	}
	return strings.Join(parts, `"`), wrong
}

// constants: what is in braces is an array of values, as Excel has.
func constants(word string) bool {
	for _, v := range strings.FieldsFunc(word, func(r rune) bool { return r == ',' || r == ';' }) {
		v = strings.ToUpper(strings.TrimSpace(v))
		if _, err := strconv.ParseFloat(v, 64); err != nil && v != "" && v != "TRUE" && v != "FALSE" && v[0] != '#' {
			return false
		}
	}
	return true
}

// wordInBraces is the first thing in braces that is no array.
func wordInBraces(outside string) string {
	for _, m := range inBraces.FindAllStringSubmatch(outside, -1) {
		if !constants(m[1]) {
			return m[0]
		}
	}
	return ""
}

func asIs(s string) string { return s }

// headed is the table with the cells of the row in place of the heads its
// formulas have in braces, as edit_sheet takes them.
func (t Table) headed() (Table, error) {
	names := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		names[i] = c.Name
	}
	cellOf := func(i int) string {
		letter, _ := spreadsheets.ColumnNumberToName(i + 1)
		return letter + "{row}"
	}
	placed := func(written string) (string, error) {
		if rowAlone.MatchString(written) {
			return "", bad("In the formula ", written, " {row} is alone, the row's number: write a cell, such as B{row}.")
		}
		return withHeads(written, names, cellOf, asIs)
	}
	var err error
	t.Columns = slices.Clone(t.Columns)
	for i, c := range t.Columns {
		if t.Columns[i].Formula, err = placed(c.Formula); err != nil {
			return t, err
		}
	}
	if t.Rows, err = eachFormula(t.Rows, placed); err != nil {
		return t, err
	}
	t.Totals, err = eachFormula(t.Totals, placed)
	return t, err
}

// eachFormula is rows with their formulas changed.
func eachFormula(rows [][]Cell, change func(string) (string, error)) ([][]Cell, error) {
	out := make([][]Cell, len(rows))
	for i, row := range rows {
		out[i] = slices.Clone(row)
		for j, raw := range row {
			v, err := readValue(raw)
			if err != nil || v.kind != formula {
				continue // refused where it is written, with its cell
			}
			written, err := change(v.text)
			if err != nil {
				return nil, err
			}
			if written != v.text {
				out[i][j] = quotedCell(written)
			}
		}
	}
	return out, nil
}

// noSheet refuses formulas that take cells of a sheet there is not. had are
// the sheets there were before: one may have a new name since.
func noSheet(f *spreadsheets.File, had []string, tables ...Table) error {
	there := append(slices.Clone(had), f.GetSheetList()...)
	check := func(written string) (string, error) {
		for _, m := range ofSheet.FindAllStringSubmatch(outsideText(written), -1) {
			name := strings.ReplaceAll(m[1]+m[2], "''", "'")
			if strings.ContainsAny(name, "[]:") || slices.ContainsFunc(there, func(s string) bool { return strings.EqualFold(s, name) }) {
				continue // of another workbook, or of more sheets
			}
			return "", bad("The formula ", written, " takes cells of the sheet ", strconv.Quote(name), ", and there is none. The sheets are: ", strings.Join(f.GetSheetList(), ", "), ".")
		}
		return written, nil
	}
	for _, t := range tables {
		for _, c := range t.Columns {
			if _, err := check(c.Formula); err != nil {
				return err
			}
		}
		for _, rows := range [][][]Cell{t.Rows, t.Totals} {
			if _, err := eachFormula(rows, check); err != nil {
				return err
			}
		}
	}
	return nil
}
