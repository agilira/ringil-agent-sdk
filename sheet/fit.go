// fit.go: what can be seen only when the formulas have their results
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package sheet

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	spreadsheets "github.com/agilira/go-spreadsheets"
)

// noCircles refuses formulas that need their own result: Excel stops at them
// with a warning, and shows 0. A model gave a table of loans so, and said
// that Excel would fill it in (audit 29/12).
func noCircles(r Report) error {
	if len(r.circular) == 0 {
		return nil
	}
	return bad("Formulas that need their own result, by themselves or by way of others, so nothing was written: ", firstOf(r.circular, maxNamed), ". Look at the cells they take: a column or a row is likely wrong.")
}

// maxNumber is how wide a column gets for a number, in letters.
const maxNumber = 40

// fitNumbers widens the columns where a number has no room: a program shows
// ### in its place. pad is the room at its sides, in letters; had is what the
// sheet was before.
func fitNumbers(f *spreadsheets.File, name string, pad int, had *room) error {
	shown, err := f.GetRows(name)
	if err != nil {
		return err
	}
	raw, err := f.GetRows(name, spreadsheets.Options{RawCellValue: true})
	if err != nil {
		return err
	}
	for c, w := range numberWidths(shown, raw) {
		if w == 0 || had.enough(f, name, c, w) {
			continue
		}
		if err := widen(f, name, c+1, float64(min(maxNumber, w+pad))); err != nil {
			return err
		}
	}
	return nil
}

// room is how wide the columns of a sheet were before it was changed, and the
// letters of the widest number in each.
type room struct {
	numbers []int
	columns []float64
}

func roomOf(f *spreadsheets.File, name string) *room {
	shown, _ := f.GetRows(name)
	raw, _ := f.GetRows(name, spreadsheets.Options{RawCellValue: true})
	r := &room{numbers: numberWidths(shown, raw)}
	for c := range r.numbers {
		r.columns = append(r.columns, columnWidth(f, name, c+1))
	}
	return r
}

func columnWidth(f *spreadsheets.File, name string, col int) float64 {
	letter, _ := spreadsheets.ColumnNumberToName(col)
	w, _ := f.GetColWidth(name, letter)
	return w
}

// enough: a column no wider than this one is now had a number as long: how
// wide the letters are here is a guess, there it was seen to.
func (r *room) enough(f *spreadsheets.File, name string, c, wide int) bool {
	if r == nil {
		return false
	}
	now := columnWidth(f, name, c+1)
	for i, letters := range r.numbers {
		if letters >= wide && r.columns[i] <= now {
			return true
		}
	}
	return false
}

// numberWidths is how many letters the widest number of each column has.
func numberWidths(shown, raw [][]string) (widths []int) {
	for r := range min(len(shown), len(raw)) {
		for c := range min(len(shown[r]), len(raw[r])) {
			for len(widths) <= c {
				widths = append(widths, 0)
			}
			if _, err := strconv.ParseFloat(raw[r][c], 64); err == nil {
				widths[c] = max(widths[c], utf8.RuneCountInString(shown[r][c]))
			}
		}
	}
	return widths
}

// fitAll makes a new workbook fit its results.
func fitAll(f *spreadsheets.File, tables []Table, r Report) error {
	if err := noCircles(r); err != nil {
		return err
	}
	for _, t := range tables {
		if err := byResults(f, t); err != nil {
			return err
		}
		if err := fitNumbers(f, t.Name, 4, nil); err != nil {
			return err
		}
		if err := wordsLeft(f, t); err != nil {
			return err
		}
	}
	return nil
}

// byResults gives a format to the formulas that have none, or a guess, by
// what they give: 843.204808245 is nothing to read, nor is 0.05 for 5 clicks
// in 100.
func byResults(f *spreadsheets.File, t Table) error {
	rows, err := f.GetRows(t.Name, spreadsheets.Options{RawCellValue: true})
	if err != nil || len(rows) < 2 {
		return err
	}
	columns := t.shown()
	for i, c := range t.Columns {
		if c.Format != "" || t.formulaOf(i) == "" {
			continue
		}
		code := formatCode(resultShown(rows[1:], i, t.formulaOf(i), columns))
		if err := formatRows(f, t.Name, i+1, len(rows), code); err != nil {
			return err
		}
	}
	return nil
}

// formatRows gives a column that format, from row 2 to the last; "" leaves it.
func formatRows(f *spreadsheets.File, name string, col, last int, code string) error {
	made := map[int]int{}
	for row := 2; row <= last && code != ""; row++ {
		if err := restyle(f, name, cellAt(col, row), made, func(s *spreadsheets.Style) { showAs(s, code) }); err != nil {
			return err
		}
	}
	return nil
}

// ofAll: a formula divides how many by how many: of money, 0.5 is what one
// euro gives, not a share.
func ofAll(written string, columns []Column) bool {
	above, below, divided := strings.Cut(outsideText(written), "/")
	over, okOver := partsOf(above, columns)
	under, okUnder := partsOf(below, columns)
	return divided && okOver && okUnder && over.counts() && under.counts() && !times.MatchString(written)
}

// counts: they are all whole numbers, of no money.
func (p parts) counts() bool { return p.whole && !p.decimals && p.money == "" }

// areShares: the numbers of the ith column go from 0 to 1, and some between.
func areShares(rows [][]string, i int) bool {
	some := false
	for _, row := range rows {
		if i >= len(row) {
			continue
		}
		n, err := strconv.ParseFloat(row[i], 64)
		if err == nil && (n < 0 || n > 1) {
			return false
		}
		some = some || err == nil && n > 0 && n < 1
	}
	return some
}

// resultShown is the format the results of the ith column ask for, "" for
// that it has.
func resultShown(rows [][]string, i int, formula string, columns []Column) string {
	switch {
	case ofAll(formula, columns) && areShares(rows, i):
		return "percent"
	case columns[i].Format == "" && areLong(rows, i):
		return "decimal"
	}
	return ""
}

// areLong: the ith column has numbers with more than two decimals, and none
// so small that two would hide it.
func areLong(rows [][]string, i int) bool {
	long := false
	for _, row := range rows {
		if i >= len(row) {
			continue
		}
		n, err := strconv.ParseFloat(row[i], 64)
		if err != nil {
			continue
		}
		if n != 0 && math.Abs(n) < 1 {
			return false
		}
		_, after, _ := strings.Cut(row[i], ".")
		long = long || len(after) > 2
	}
	return long
}

// wordsLeft puts at the left the columns whose formulas give words, such as
// Paid or Late, with their heads.
func wordsLeft(f *spreadsheets.File, t Table) error {
	rows, err := f.GetRows(t.Name, spreadsheets.Options{RawCellValue: true})
	if err != nil || len(rows) < 2 {
		return err
	}
	made := map[int]int{}
	for i := range t.Columns {
		if t.formulaOf(i) == "" || !areWords(rows[1:], i) {
			continue
		}
		for row := 1; row <= len(t.Rows)+1; row++ {
			if err := restyle(f, t.Name, cellAt(i+1, row), made, func(s *spreadsheets.Style) { s.Alignment.Horizontal = "left" }); err != nil {
				return err
			}
		}
	}
	return nil
}

// areWords: the first cell with something in the ith column is a word.
func areWords(rows [][]string, i int) bool {
	for _, row := range rows {
		if i < len(row) && row[i] != "" {
			return theWords.MatchString(row[i]) && !strings.HasPrefix(row[i], "#")
		}
	}
	return false
}

// restyle changes the style of a cell; made has those done already.
func restyle(f *spreadsheets.File, name, cell string, made map[int]int, change func(*spreadsheets.Style)) error {
	was, err := f.GetCellStyle(name, cell)
	if err != nil {
		return err
	}
	if made[was] == 0 {
		s, err := f.GetStyle(was)
		if err != nil || s.Alignment == nil {
			return err
		}
		change(s)
		if made[was], err = f.NewStyle(s); err != nil {
			return err
		}
	}
	return f.SetCellStyle(name, cell, cell, made[was])
}

// widen makes a column that wide, unless it is already, or hidden.
func widen(f *spreadsheets.File, name string, col int, to float64) error {
	letter, err := spreadsheets.ColumnNumberToName(col)
	if err != nil {
		return err
	}
	seen, err := f.GetColVisible(name, letter)
	if err != nil || !seen {
		return err
	}
	if now, err := f.GetColWidth(name, letter); err != nil || now >= to {
		return err
	}
	return f.SetColWidth(name, letter, letter, to)
}

// words are a text written in a cell, and the letters of its longest line.
type words struct {
	sheet, cell string
	wide        int
}

// roomForWords widens the columns of the tables where a text was written
// that has no room. One out of a table, as a title, goes over the cells
// beside it.
func (e *editor) roomForWords() error {
	tables := map[string][]grid{}
	for _, w := range e.words {
		all, ok := tables[w.sheet]
		if !ok {
			all, _ = e.grids(w.sheet) // none of a sheet since renamed or gone
			tables[w.sheet] = all
		}
		col, row, err := spreadsheets.CellNameToCoordinates(w.cell)
		if err != nil {
			return err
		}
		in := slices.ContainsFunc(all, func(g grid) bool { return g.has(col, row) })
		if !in || e.isNumber(w) || e.wraps(w.sheet, w.cell) || e.asLong(w, all, col, row) {
			continue
		}
		if err := widen(e.f, w.sheet, col, float64(min(maxWidth, w.wide+4))); err != nil {
			return err
		}
	}
	return nil
}

// isNumber: the text was a day or an amount, that fitNumbers sees to.
func (e *editor) isNumber(w words) bool {
	raw, err := e.f.GetCellValue(w.sheet, w.cell, spreadsheets.Options{RawCellValue: true})
	kind, _ := e.f.GetCellType(w.sheet, w.cell)
	_, not := strconv.ParseFloat(raw, 64)
	return err == nil && not == nil && kind != spreadsheets.CellTypeSharedString && kind != spreadsheets.CellTypeInlineString
}

// asLong: a text of the same table that was there before, in that column, is
// as long.
func (e *editor) asLong(w words, all []grid, col, row int) bool {
	g := all[slices.IndexFunc(all, func(g grid) bool { return g.has(col, row) })]
	for r := g.head; r <= g.end; r++ {
		cell := cellAt(col, r)
		if slices.ContainsFunc(e.words, func(o words) bool { return o.sheet == w.sheet && o.cell == cell }) {
			continue
		}
		cells, err := e.row(w.sheet, r)
		if err != nil {
			return false
		}
		if s := at1(cells, col); !strings.HasPrefix(s, "=") && utf8.RuneCountInString(s) >= w.wide {
			return !e.wraps(w.sheet, cell)
		}
	}
	return false
}

func (g grid) has(col, row int) bool {
	return col >= g.left && col <= g.right && row >= g.head && row <= g.end
}

func (e *editor) wraps(name, cell string) bool {
	id, err := e.f.GetCellStyle(name, cell)
	if err != nil {
		return false
	}
	s, err := e.f.GetStyle(id)
	return err == nil && s.Alignment != nil && s.Alignment.WrapText
}

// fit widens the columns of the sheets that were changed.
func (e *editor) fit() error {
	e.read = map[rowOf][]string{} // from here on only the columns change
	if err := e.roomForWords(); err != nil {
		return err
	}
	for _, name := range e.f.GetSheetList() {
		if e.touched[name] {
			if err := fitNumbers(e.f, name, 2, e.had[name]); err != nil {
				return err
			}
		}
	}
	return nil
}

// linesOf is how many lines a text takes in a column as wide as can be.
func linesOf(s string) int {
	n := 0
	for line := range strings.SplitSeq(s, "\n") {
		n += max(1, (utf8.RuneCountInString(line)+perLine-1)/perLine)
	}
	return n
}

// perLine is how many letters of a text go on a line of the widest column.
const perLine = maxWidth - 8
