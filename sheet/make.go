// make.go: a new workbook, from its rows
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package sheet

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/agilira/go-errors"
	spreadsheets "github.com/agilira/go-spreadsheets"
)

// ErrInput is of a workbook that cannot be made or changed as asked: its
// message is for the model.
const ErrInput errors.ErrorCode = "SHEET_INPUT"

// Bounds of what one call writes.
const (
	maxColumns = 200
	maxCells   = 200_000
)

func bad(parts ...string) error { return errors.New(ErrInput, strings.Join(parts, "")) }

// Column is a column of a new sheet.
type Column struct {
	Name    string `json:"name" desc:"The head of the column"`
	Format  string `json:"format,omitempty" desc:"How its values are shown: text, number, decimal, euro, dollar, pound, percent (0.22 is shown as 22%), date (values as 2026-12-31), or an Excel number format such as 0.000"`
	Formula string `json:"formula,omitempty" desc:"The formula of each row of the column, with the heads in braces, ={Price}*{Quantity}, or {row} for the row's number, =B{row}*C{row}. Leave the column's values null"`
}

// Table is a new sheet: its heads in row 1, its rows from row 2, then its
// totals.
type Table struct {
	Name    string   `json:"name" desc:"The sheet's name"`
	Columns []Column `json:"columns" min:"1" desc:"The columns, from A. Their heads go in row 1"`
	Rows    [][]Cell `json:"rows,omitempty" desc:"The rows of data, from row 2: in each a value for each column, that is text, a number, true, false, null, or a formula that begins with ="`
	// RowsFrom is for who reads the file (Table.Take).
	RowsFrom string   `json:"rows_from,omitempty" desc:"In place of rows, when they are many or a script worked them out: the path of a CSV file with them, its first line the columns' heads, as pandas' to_csv(index=False) writes it"`
	fromCSV  bool     // rows loaded from CSV data are literal text, never formulas
	Blank    bool     `json:"blank,omitempty" desc:"True only when the user asked for an empty table to fill in: leave rows out and it has 20 to fill in, with the columns' formulas and the totals. Give each column its format"`
	Totals   [][]Cell `json:"totals,omitempty" desc:"The rows of totals, right below the data, written in bold. In their formulas {first} and {last} are the first and the last row of data and {row} is the row itself; {row-1} is the one above. Such as [\"Total\", null, \"=SUM(C{first}:C{last})\"]"`
	Charts   []Chart  `json:"charts,omitempty" desc:"Charts of this table, put at its right: only when the user asks for one, or for a report or a dashboard. Rows added to the table go in them too; edit_sheet says which charts are left behind"`
}

// Make gives a new workbook with tables as its sheets, in a plain style that
// is always the same, and the results of its formulas.
func Make(ctx context.Context, tables []Table) ([]byte, Report, error) {
	var r Report
	if len(tables) == 0 {
		return nil, r, bad("Give at least one sheet.")
	}
	done, err := turn(ctx)
	if err != nil {
		return nil, r, err
	}
	defer done()
	f := spreadsheets.NewFile(spreadsheets.Options{ShortDatePattern: readDay})
	defer func() { _ = f.Close() }()
	chk := newFormulaCheck()
	defer chk.close()
	for i, t := range tables {
		if i == 0 && strings.TrimSpace(t.Name) != "" {
			err = f.SetSheetName("Sheet1", t.Name)
			if err != nil {
				return nil, r, sheetName(t.Name, err)
			}
		}
		if err := addTable(f, t, i > 0, chk); err != nil {
			return nil, r, err
		}
	}
	if err := noSheet(f, nil, tables...); err != nil {
		return nil, r, err
	}
	out, err := finish(ctx, f, &r, func() error {
		return fitAll(f, tables, r)
	})
	return out, r, err
}

func sheetName(name string, err error) error {
	return bad("The sheet name ", strconv.Quote(name), " cannot be used: ", err.Error(), ".")
}

// addTable writes t in f, in a sheet of its own.
func addTable(f *spreadsheets.File, t Table, add bool, chk *formulaCheck) error {
	if strings.TrimSpace(t.Name) == "" {
		return bad("Each sheet needs a name.")
	}
	if add {
		if i, err := f.GetSheetIndex(t.Name); err != nil || i >= 0 {
			return bad("There is a sheet ", strconv.Quote(t.Name), " already, or its name cannot be used.")
		}
		if _, err := f.NewSheet(t.Name); err != nil {
			return sheetName(t.Name, err)
		}
	}
	if err := t.sized(); err != nil {
		return err
	}
	t, err := t.tidy().headed()
	if err != nil {
		return err
	}
	if err := t.filled(); err != nil {
		return err
	}
	t.Columns = t.shown()
	w := &tableWriter{f: f, t: t, widths: make([]int, len(t.Columns)), wraps: make([]bool, len(t.Columns)), lines: make([]int, 2+len(t.Rows)+len(t.Totals)), chk: chk}
	return w.write()
}

// blankRows is how many rows a table to fill in has, when it is not said.
const blankRows = 20

// tidy leaves out the empty rows at the end, and puts with the totals the
// one that is named so and was given with the data.
func (t Table) tidy() Table {
	t.Totals = slices.DeleteFunc(slices.Clone(t.Totals), isEmpty)
	if n := len(t.Rows); t.Blank && (n < 2 || !slices.ContainsFunc(t.Rows, isEmpty)) {
		t.Rows = append(slices.Clone(t.Rows), make([][]Cell, max(0, blankRows-n))...)
	}
	n := len(t.Rows)
	for !t.Blank && n > 0 && isEmpty(t.Rows[n-1]) {
		n--
	}
	if n > 1 && t.isTotal(n-1) {
		n--
		t.Totals = t.totalsWith(t.Rows[n])
	}
	t.Rows = t.Rows[:n]
	return t
}

// totalsWith are the totals with row, a total given with the data, if they have
// none named so.
func (t Table) totalsWith(row []Cell) [][]Cell {
	if slices.ContainsFunc(t.Totals, func(r []Cell) bool { return slices.ContainsFunc(r, isTotalName) }) {
		return t.Totals
	}
	return append([][]Cell{t.withFormulas(row)}, t.Totals...)
}

// endsInTotal: the last of the n rows is named as a total.
func (t Table) endsInTotal(n int) bool {
	return n > 1 && slices.ContainsFunc(t.Rows[n-1], isTotalName)
}

// isTotal: the ith row is the total of those above, by its name or its formulas.
func (t Table) isTotal(i int) bool {
	rows := make([][]string, i+1)
	for r := range rows {
		for _, c := range t.withFormulas(t.Rows[r]) {
			v, _ := readValue(c)
			rows[r] = append(rows[r], v.text)
		}
	}
	g := grid{head: 1}
	return g.isTotal(rows, i)
}

// withFormulas is the row, with the columns' formulas where it has nothing.
func (t Table) withFormulas(row []Cell) []Cell {
	out := make([]Cell, max(len(row), len(t.Columns)))
	copy(out, row)
	for i, c := range t.Columns {
		if out[i] == nil && c.Formula != "" {
			out[i] = quotedCell(c.Formula)
		}
	}
	return out
}

func quotedCell(s string) Cell {
	raw, _ := json.Marshal(s)
	return (*json.RawMessage)(&raw)
}

func isEmpty(row []Cell) bool {
	return !slices.ContainsFunc(row, func(c Cell) bool { return c != nil && string(*c) != `""` })
}

func isTotalName(c Cell) bool {
	v, err := readValue(c)
	return err == nil && v.kind == text && aTotal.MatchString(v.text)
}

// sized refuses a table with no columns, or too large.
func (t Table) sized() error {
	switch {
	case len(t.Columns) == 0:
		return bad("Sheet ", t.Name, " has no columns.")
	case len(t.Columns) > maxColumns:
		return bad("Sheet ", t.Name, " has more than ", strconv.Itoa(maxColumns), " columns.")
	case len(t.Columns)*(len(t.Rows)+len(t.Totals)) > maxCells:
		return bad("Sheet ", t.Name, " is too large to write in one call: at most ", strconv.Itoa(maxCells), " cells.")
	}
	for _, c := range t.Columns {
		if err := checkFormat(c.Format); err != nil {
			return bad("Column ", strconv.Quote(c.Name), ": ", message(err))
		}
	}
	return nil
}

// filled refuses a table with nothing in it that nobody asked for, and a
// formula in the first row alone: a model made both, and told the user to
// drag it down (29/12).
func (t Table) filled() error {
	if n := len(t.Rows); t.endsInTotal(n) {
		return bad("The last row is named as a total, and is not the sum of the rows above. Put the total in totals, as formulas such as =SUM(B{first}:B{last}). If it is a row of data, put it before another.")
	}
	some := t.Blank
	for i := range t.Columns {
		full := t.full(i)
		some = some || full > 0
		if err := t.lacking(i, full); err != nil {
			return err
		}
	}
	if !some {
		return bad("Sheet ", t.Name, " has no data: no rows, and no rows_from inside this sheet. If the user has not given it, ask for it before making the file. If they want an example, write example rows and say that they are examples. If they asked for an empty table to fill in, set blank.")
	}
	return nil
}

// lacking refuses a column with full values of which only its total speaks,
// or its first row.
func (t Table) lacking(i, full int) error {
	c := t.Columns[i]
	if c.Formula != "" || len(t.Rows) == 0 {
		return nil
	}
	name := strconv.Quote(c.Name)
	switch {
	case t.Blank && full == 0 && c.Format == "":
		return bad("Column ", name, " is to be filled in: give its format, text, number, euro, percent or date, so that what the user writes is shown well. Do so for each column.")
	case full == 1 && t.halfDone(i):
		return bad("Column ", name, " has a formula in its first row alone: put it in the column's formula, with {row}, and every row has it.")
	case t.addedUp(i):
		return t.addsNothing(i, full, name)
	}
	return nil
}

// addsNothing refuses a total of values it would leave out.
func (t Table) addsNothing(i, full int, name string) error {
	switch {
	case full == 0 && !t.Blank:
		return bad("Column ", name, " has a total and no values: give its values, or its formula with {row}.")
	case t.amountsInWords(i):
		return bad("Column ", name, " has amounts written as texts, that its total would leave out: write each as a JSON number, such as 1200.5, and the currency in the format.")
	case kindOf(formatCode(t.Columns[i].Format)) == text:
		return bad("Column ", name, " is of texts, and its total would be 0: give it the format of what it holds, number, euro, or h:mm for hours such as 8:30, and take them in formulas as they are, with no TIMEVALUE.")
	}
	return nil
}

// amountsInWords: the ith column has no format, and a text such as 1.200,50.
func (t Table) amountsInWords(i int) bool {
	return t.Columns[i].Format == "" && slices.ContainsFunc(t.Rows, func(row []Cell) bool {
		if i >= len(row) {
			return false
		}
		v, err := readValue(row[i])
		said := strings.TrimSpace(v.text)
		return err == nil && v.kind == text && anAmount.MatchString(said) && (!plainNumber.MatchString(said) || twoWays.MatchString(said))
	})
}

// halfDone: the first of more rows has a formula.
func (t Table) halfDone(i int) bool { return len(t.Rows) > 1 && t.formulaOf(i) != "" }

// full is how many rows have something in the ith column.
func (t Table) full(i int) (n int) {
	for _, row := range t.Rows {
		if i < len(row) && row[i] != nil && string(*row[i]) != `""` {
			n++
		}
	}
	return n
}

type tableWriter struct {
	f      *spreadsheets.File
	t      Table
	widths []int  // the letters of the widest value of each column
	wraps  []bool // whether a text of the column goes on more lines
	lines  []int  // how many each row has, from row 1
	chk    *formulaCheck
}

func (w *tableWriter) write() error {
	if err := w.heads(); err != nil {
		return err
	}
	if len(w.t.Rows) == 0 && len(w.t.Totals) > 0 {
		w.t.Rows = [][]Cell{nil} // a total needs a row to add up
	}
	last := 1 + len(w.t.Rows)
	for i, row := range w.t.Rows {
		if err := w.row(i+2, last, row, true); err != nil {
			return err
		}
	}
	for i, row := range w.t.Totals {
		if err := w.row(last+1+i, last, row, false); err != nil {
			return err
		}
	}
	if err := w.style(last); err != nil {
		return err
	}
	return w.charts(last)
}

func (w *tableWriter) heads() error {
	for i, c := range w.t.Columns {
		if c.Formula != "" && !strings.HasPrefix(c.Formula, "=") {
			return bad("The formula of column ", strconv.Quote(c.Name), " must begin with =.")
		}
		if err := w.f.SetCellStr(w.t.Name, cellAt(i+1, 1), c.Name); err != nil {
			return err
		}
		w.widths[i] = widest(c.Name)
	}
	return nil
}

// row writes the values of a row; one of data takes its column's formula
// where it has none.
func (w *tableWriter) row(at, last int, values []Cell, data bool) error {
	if len(values) > len(w.t.Columns) {
		return bad("Sheet ", w.t.Name, ", row ", strconv.Itoa(at), " has ", strconv.Itoa(len(values)), " values and the sheet ", strconv.Itoa(len(w.t.Columns)), " columns.")
	}
	all := make([]Cell, len(w.t.Columns)) // null for those left out
	copy(all, values)
	if data {
		all = w.t.withFormulas(values)
	}
	for i, c := range w.t.Columns {
		raw := all[i]
		cell := cellAt(i+1, at)
		v, err := readValue(raw)
		if err == nil {
			v = w.settled(v, c, at, last, data)
			err = setValue(w.f, w.t.Name, cell, v, formatCode(c.Format), w.chk)
		}
		if err != nil {
			return bad(w.t.Name, "!", cell, ": ", message(err))
		}
		w.measure(i, at, v)
		if !data { // in bold
			w.widths[i] = max(w.widths[i], min(maxWidth, v.width()*6/5+1))
		}
	}
	return nil
}

// settled is the value v of the row at in the column c: a formula with the
// numbers of its rows, what a CSV file has is a text and no formula.
func (w *tableWriter) settled(v value, c Column, at, last int, data bool) value {
	switch {
	case v.kind != formula:
	case data && w.t.fromCSV && c.Formula == "":
		v.kind = text
	default:
		v.text = placed(v.text, at, max(2, last))
	}
	return v
}

var place = regexp.MustCompile(`\{(row|first|last)(?:([+-]\d{1,6}))?\}`)

// placed is a formula with the numbers of its rows: {row-1} is the one
// above (29/12: the model wrote it so, unasked). last is 0 where there is no
// new table to have a first and a last.
func placed(formula string, row, last int) string {
	return place.ReplaceAllStringFunc(formula, func(s string) string {
		m := place.FindStringSubmatch(s)
		if last == 0 && m[1] != "row" {
			return s
		}
		n := map[string]int{"row": row, "first": 2, "last": last}[m[1]]
		by, _ := strconv.Atoi(m[2]) // none is 0
		return strconv.Itoa(n + by)
	})
}

// The look of a sheet made here, the same for all (29/12, Antonio's): airy
// rows, their text in the middle and a little off the sides, grey heads that
// stay in view, thin lines between the rows and none between the columns,
// the totals in bold.
const (
	rowHeight = 21 // points: 28 pixels
	// lineHeight is what each line after the first adds to a row.
	lineHeight = 15
	colWidth   = 14 // letters: some 104 pixels, of the columns with nothing
	minWidth   = 9
	maxWidth   = 60
	headFill   = "#F1F1F1"
	headText   = "#6B6B6B"
	bodyText   = "#262626"
	rowLine    = "#E9E9E9"
	frameLine  = "#D4D4D4"
)

// measure keeps the room a value takes in its column and its row.
func (w *tableWriter) measure(i, row int, v value) {
	w.widths[i] = max(w.widths[i], v.width())
	if v.kind == text && (v.width()+4 > maxWidth || strings.Contains(v.text, "\n")) {
		w.wraps[i], w.lines[row-1] = true, max(w.lines[row-1], linesOf(v.text))
	}
}

func (w *tableWriter) style(last int) error {
	name := w.t.Name
	high, wide, yes := float64(rowHeight), float64(colWidth), true
	if err := w.f.SetSheetProps(name, &spreadsheets.SheetPropsOptions{DefaultRowHeight: &high, DefaultColWidth: &wide, CustomHeight: &yes}); err != nil {
		return err
	}
	for i, c := range w.t.Columns {
		if err := w.styleColumn(i+1, last, formatCode(c.Format)); err != nil {
			return err
		}
		letter, _ := spreadsheets.ColumnNumberToName(i + 1)
		if err := w.f.SetColWidth(name, letter, letter, float64(min(maxWidth, max(minWidth, w.widths[i]+4)))); err != nil {
			return err
		}
	}
	if err := w.heights(last + len(w.t.Totals)); err != nil {
		return err
	}
	return w.f.SetPanes(name, &spreadsheets.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
}

func (w *tableWriter) styleColumn(col, last int, code string) error {
	head := w.cell(col, headFill, frameLine)
	head.Font = letters(headText, false)
	head.Alignment = beside(w.first(col, last, code)) // over its values
	head.Alignment.WrapText = true
	if err := w.styled(col, 1, 1, head); err != nil {
		return err
	}
	if err := w.data(col, last, w.toFillIn(col, code)); err != nil {
		return err
	}
	total := w.cell(col, "#FFFFFF", rowLine)
	total.Font = letters(bodyText, true)
	for row := last + 1; row <= last+len(w.t.Totals); row++ {
		showAs(total, ofTotal(code))
		if w.isDivisor(col, row, last) {
			showAs(total, formats["number"])
		}
		total.Alignment = beside(w.holds(col, row, code))
		if err := w.styled(col, row, row, total); err != nil {
			return err
		}
	}
	return nil
}

// toFillIn hides the zeros a column's formula gives in rows still empty.
func (w *tableWriter) toFillIn(col int, code string) string {
	kind := kindOf(code)
	if !w.t.Blank || w.t.Columns[col-1].Formula == "" || kind != number && kind != percent || strings.Contains(code, ";") {
		return code
	}
	return code + ";-" + code + ";"
}

// isDivisor: the cell, of the totals, has a whole number written by itself,
// that another divides by: the people a cost is divided by are no euros.
func (w *tableWriter) isDivisor(col, row, last int) bool {
	cell := cellAt(col, row)
	written, _ := w.f.GetCellValue(w.t.Name, cell, spreadsheets.Options{RawCellValue: true})
	if formula, _ := w.f.GetCellFormula(w.t.Name, cell); formula != "" || !wholeNumber.MatchString(written) {
		return false
	}
	by := regexp.MustCompile(`/\s*` + cell + `\b`)
	for r := last + 1; r <= last+len(w.t.Totals); r++ {
		if formula, _ := w.f.GetCellFormula(w.t.Name, cellAt(col, r)); by.MatchString(formula) {
			return true
		}
	}
	return false
}

var wholeNumber = regexp.MustCompile(`^\d+$`)

// ofTotal is the format of a column's total: hours that add up go past the
// day.
func ofTotal(code string) string {
	if kindOf(code) == date && !strings.ContainsAny(strings.ToLower(code), "dy[") {
		return "[h]:mm"
	}
	return code
}

// data is the look of a column's values. A column with no format holds what
// it may: a day has a format already, which stays, and numbers go right.
func (w *tableWriter) data(col, last int, code string) error {
	s := w.cell(col, "#FFFFFF", rowLine)
	s.Font, s.Alignment = letters(bodyText, false), beside(kindOf(code))
	s.Alignment.WrapText = w.wraps[col-1]
	if code != "" {
		showAs(s, code)
		return w.styled(col, 2, last, s)
	}
	for row := 2; row <= last; row++ {
		id, err := w.f.GetCellStyle(w.t.Name, cellAt(col, row))
		if err != nil {
			return err
		}
		had, err := w.f.GetStyle(id)
		if err != nil {
			return err
		}
		s.NumFmt, s.CustomNumFmt, s.Alignment = had.NumFmt, had.CustomNumFmt, beside(w.holds(col, row, ""))
		s.Alignment.WrapText = w.wraps[col-1]
		if err := w.styled(col, row, row, s); err != nil {
			return err
		}
	}
	return nil
}

// cell is the ground and the lines of a cell of col: the fill hides the
// sheet's grid, the frame is at the two sides of the table alone. The line
// under is the same for all rows, for those put in later to look alike.
func (w *tableWriter) cell(col int, fill, under string) *spreadsheets.Style {
	s := &spreadsheets.Style{
		Fill:   spreadsheets.Fill{Type: "pattern", Pattern: 1, Color: []string{fill}},
		Border: []spreadsheets.Border{{Type: "bottom", Color: under, Style: 1}},
	}
	if col == 1 {
		s.Border = append(s.Border, spreadsheets.Border{Type: "left", Color: frameLine, Style: 1})
	}
	if col == len(w.t.Columns) {
		s.Border = append(s.Border, spreadsheets.Border{Type: "right", Color: frameLine, Style: 1})
	}
	return s
}

// first is what the first cell of col with something in it holds; words for
// none, unless the column has a format.
func (w *tableWriter) first(col, last int, code string) valueKind {
	for row := 2; row <= last; row++ {
		cell := cellAt(col, row)
		value, _ := w.f.GetCellValue(w.t.Name, cell)
		formula, _ := w.f.GetCellFormula(w.t.Name, cell)
		if value+formula != "" {
			return w.holds(col, row, code)
		}
	}
	return kindOf(code)
}

// holds is what a cell of col has in it: words are words whatever the format
// of their column, as the name of a total.
func (w *tableWriter) holds(col, row int, code string) valueKind {
	switch t, _ := w.f.GetCellType(w.t.Name, cellAt(col, row)); {
	case t == spreadsheets.CellTypeSharedString || t == spreadsheets.CellTypeInlineString:
		return text
	case kindOf(code) != empty:
		return kindOf(code)
	case kindOf(w.format(col, row)) == date:
		return date
	}
	return number
}

// format is the number format a cell has already, a day's.
func (w *tableWriter) format(col, row int) string {
	id, err := w.f.GetCellStyle(w.t.Name, cellAt(col, row))
	if err != nil {
		return ""
	}
	s, err := w.f.GetStyle(id)
	if err != nil {
		return ""
	}
	return codeOf(s)
}

// beside is where such a value stands, a little off the side: numbers at the
// right, days and words at the left.
func beside(kind valueKind) *spreadsheets.Alignment {
	if kind == number || kind == percent {
		return &spreadsheets.Alignment{Vertical: "center", Horizontal: "right", Indent: 1}
	}
	return &spreadsheets.Alignment{Vertical: "center", Horizontal: "left", Indent: 1}
}

func letters(color string, bold bool) *spreadsheets.Font {
	return &spreadsheets.Font{Bold: bold, Size: 11, Color: color, Family: "Calibri"}
}

// heights writes the height of each row to the last: without one of its own
// a row with something in it is as low as its letters.
func (w *tableWriter) heights(last int) error {
	lines := 1 // of the heads, which wrap
	for _, c := range w.t.Columns {
		lines = max(lines, strings.Count(c.Name, "\n")+1, (widest(c.Name)+maxWidth-1)/maxWidth)
	}
	for row := 1; row <= last; row++ {
		high := rowHeight * lines
		if row > 1 {
			high = rowHeight + lineHeight*max(0, w.lines[row-1]-1)
		}
		if err := w.f.SetRowHeight(w.t.Name, row, float64(min(400, high))); err != nil {
			return err
		}
	}
	return nil
}

func (w *tableWriter) styled(col, r1, r2 int, s *spreadsheets.Style) error {
	if r2 < r1 {
		return nil
	}
	id, err := w.f.NewStyle(s)
	if err != nil {
		return bad("The format of column ", strconv.Quote(w.t.Columns[col-1].Name), " is not one Excel has: ", err.Error(), ".")
	}
	return w.f.SetCellStyle(w.t.Name, cellAt(col, r1), cellAt(col, r2), id)
}

func cellAt(col, row int) string {
	name, _ := spreadsheets.CoordinatesToCellName(col, row)
	return name
}

// widest is how many letters the longest line of s has.
func widest(s string) int {
	n := 0
	for line := range strings.Lines(s) {
		n = max(n, utf8.RuneCountInString(line))
	}
	return n
}

// message is what err says, without its code.
func message(err error) string {
	var e *errors.Error
	if stderrors.As(err, &e) {
		return e.Message
	}
	return err.Error()
}
