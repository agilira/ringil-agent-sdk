// take.go: the rows of a new sheet, from a CSV file that a program wrote
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package sheet

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Take gives t its rows from data, a CSV file as programs write them: UTF-8,
// with commas, numbers with a point, and the columns' heads in the first line.
// Each of t's columns is found by its head; those with a formula of their own
// need none.
func (t *Table) Take(data []byte) error {
	if len(t.Rows) > 0 {
		return bad("Sheet ", t.Name, ": give rows or rows_from, not both.")
	}
	all, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))).ReadAll()
	switch {
	case err != nil:
		return bad("Sheet ", t.Name, ": the file of rows_from is no CSV with commas: ", err.Error(), ".")
	case len(all) < 2:
		return bad("Sheet ", t.Name, ": the file of rows_from has no rows under its heads.")
	case len(t.Columns)*len(all) > maxCells:
		return bad("Sheet ", t.Name, " is too large: at most ", strconv.Itoa(maxCells), " cells.")
	}
	from, err := t.places(all[0])
	if err != nil {
		return err
	}
	t.fromCSV = true
	t.fill(all[1:], from)
	return nil
}

// fill gives t a row for each of lines, its columns from the fields at from.
func (t *Table) fill(lines [][]string, from []int) {
	formats := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		formats[i] = formatOf(c, lines, from[i])
	}
	for _, line := range lines {
		row := make([]Cell, len(t.Columns))
		for i, at := range from {
			if at >= 0 {
				row[i] = fieldCell(line[at], formats[i])
			}
		}
		t.Rows = append(t.Rows, row)
	}
}

// places is where among heads each of t's columns is, -1 for one worked out.
func (t *Table) places(heads []string) ([]int, error) {
	from := make([]int, len(t.Columns))
	for i, c := range t.Columns {
		from[i] = -1
		if c.Formula != "" {
			continue
		}
		if from[i] = t.headOf(c.Name, heads); from[i] < 0 {
			return nil, bad("Sheet ", t.Name, ": which column of the file of rows_from is ", strconv.Quote(c.Name), "? Name each as its head, and each head once. The heads are: ", strings.Join(heads, ", "), ".")
		}
	}
	return from, nil
}

// headOf is where name is among heads: as written, or else but for its
// capitals and for what only one of the two has in parentheses, Speso (€) for
// speso. It is none when more than one column or head could be it: figures
// under another's head are worse than a question.
func (t *Table) headOf(name string, heads []string) int {
	names := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		names[i] = c.Name
	}
	for _, same := range []func(a, b string) bool{func(a, b string) bool { return a == b }, sameHead} {
		at, n := oneOf(heads, name, same)
		if n == 0 {
			continue
		}
		if _, asked := oneOf(names, heads[at], same); n > 1 || asked > 1 {
			return -1
		}
		return at
	}
	return -1
}

// oneOf is the first of list that is the same as name, and how many are.
func oneOf(list []string, name string, same func(a, b string) bool) (at, n int) {
	at = -1
	for i, x := range list {
		if same(x, name) {
			if n++; n == 1 {
				at = i
			}
		}
	}
	return at, n
}

func sameHead(a, b string) bool {
	bareA, inA := bareHead(a)
	bareB, inB := bareHead(b)
	return bareA == bareB && (inA == inB || inA == "" || inB == "")
}

// bareHead is a head without what it has in parentheses, and that.
func bareHead(h string) (bare, in string) {
	h = strings.ToLower(strings.TrimSpace(h))
	if i := strings.Index(h, "("); i > 0 {
		return strings.TrimSpace(h[:i]), h[i:]
	}
	return h, ""
}

// numberField is a number a cell holds as it is, as programs write them, with
// an exponent as 1e-05: 12E5 is a code, and so is one longer than the fifteen
// figures Excel keeps.
var numberField = regexp.MustCompile(`^-?(?:0|[1-9]\d{0,14})(?:\.\d+)?(?:e[+-]\d{2,3})?$`)

// zeroCode is a code that as a number would lose the zeros before it: 00185.
var zeroCode = regexp.MustCompile(`^0\d+$`)

// formatOf is the format the fields at from are read with: a column with no
// format that has codes is of codes, 20121 beside 00185.
func formatOf(c Column, lines [][]string, from int) string {
	if c.Format == "" && from >= 0 && slices.ContainsFunc(lines, func(l []string) bool { return zeroCode.MatchString(l[from]) }) {
		return "text"
	}
	return c.Format
}

// fieldCell is a field as a cell of a column of that format.
func fieldCell(field, format string) Cell {
	if field == "" {
		return nil
	}
	var out json.RawMessage
	bare := strings.TrimSpace(field)
	switch {
	case format != "text" && numberField.MatchString(bare):
		out = json.RawMessage(bare)
	case format != "text" && (field == "True" || field == "False"): // Python's
		out = json.RawMessage(strings.ToLower(field))
	default:
		out, _ = json.Marshal(field) // of a string: it does not fail
	}
	return &out
}
