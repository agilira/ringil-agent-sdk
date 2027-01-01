// edit.go: changes to a workbook there is, all else left as it was
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package sheet

import (
	"bytes"
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	spreadsheets "github.com/agilira/go-spreadsheets"
)

// maxAtOnce bounds the rows or columns one change puts in or takes out.
const maxAtOnce = 1000

// maxEditing bounds the time of all the changes, before the formulas.
const maxEditing = 40 * time.Second

// Change is one change to a workbook. Do says which, and what the other
// fields mean.
type Change struct {
	Do     string   `json:"do" enum:"add_rows,add_column,set,insert_rows,delete_rows,insert_columns,delete_columns,format,add_sheet,rename_sheet,delete_sheet,add_chart,delete_chart" desc:"add_rows: add values as new rows at the end of a table, before its totals. add_column: add a column to a table: name, column (the one it goes after), each (what all its rows have) and sum. set: write values from cell on, over what is there; never to make room for a new row, which is add_rows. insert_rows: put values in as new rows, above row. delete_rows, delete_columns: take out count of them from row or column on. insert_columns: put count empty columns in, before column, out of any table. format: change how the cells in range look. add_sheet: a new sheet, from sheet, columns, rows and totals. rename_sheet: give sheet the name in name. delete_sheet: take sheet out. add_chart: a chart of a table, at its right; what it is goes in chart. delete_chart: take a chart out; to change one, take it out and add it as it is to be"`
	Sheet  string   `json:"sheet,omitempty" desc:"The sheet's name. Leave it out for the first sheet"`
	Cell   string   `json:"cell,omitempty" desc:"add_rows, add_column, add_chart: a head of the table, such as A3; leave it out for the first table. delete_chart: the chart's first corner, as read_document says it. set: the cell to write, such as B8; the first one, at the top left, when there are more values"`
	Row    int      `json:"row,omitempty" min:"1" desc:"insert_rows: the row the new ones go above; to add a row to a table, the row right after its last, where the total often is. delete_rows: the first to take out"`
	Column string   `json:"column,omitempty" desc:"insert_columns, delete_columns: the column's letter. add_column: the head of the column the new one goes after, such as Price; always say it"`
	Count  int      `json:"count,omitempty" min:"1" max:"1000" desc:"How many rows or columns; 1 when left out"`
	Values [][]Cell `json:"values,omitempty" desc:"set, insert_rows, add_rows: rows of values, from the first column on (add_rows: from the table's first, one for each head). add_column, only when its rows differ: [[1], [2]], one for each row of data. A value is text, a number, true, false, or a formula that begins with =, in which {row} is its own row. In set, null leaves the cell as it is and an empty text empties it. In insert_rows and add_rows, null takes the formula of the row beside it, when it has one"`
	Each   Cell     `json:"each,omitempty" desc:"add_column: the value or the formula all its rows have. In a formula, a head in braces is that column's cell in the row: ={Price}*{Quantity}"`
	Sum    bool     `json:"sum,omitempty" desc:"add_column: add it up in the table's row of totals too"`
	Range  string   `json:"range,omitempty" desc:"format: the cells, such as A1:D1"`
	Format string   `json:"format,omitempty" desc:"add_column: how its values are shown, as in write_sheet: euro, percent, number, decimal, date"`
	Style  *Look    `json:"style,omitempty" desc:"format: what to change, the rest stays. add_column: its look, if it is to be other than that of the column beside"`
	Name   string   `json:"name,omitempty" desc:"rename_sheet: the new name. add_column: the new column's head"`

	Columns []Column `json:"columns,omitempty" desc:"add_sheet: as in write_sheet"`
	Rows    [][]Cell `json:"rows,omitempty" desc:"add_sheet: as in write_sheet"`
	Totals  [][]Cell `json:"totals,omitempty" desc:"add_sheet: as in write_sheet"`
	Blank   bool     `json:"blank,omitempty" desc:"add_sheet: as in write_sheet"`
	Charts  []Chart  `json:"charts,omitempty" desc:"add_sheet: as in write_sheet"`
	Chart   *Chart   `json:"chart,omitempty" desc:"add_chart: the chart, as one of charts in write_sheet"`
}

// Look is what a format changes; what is left out stays.
type Look struct {
	Format     string  `json:"format,omitempty" desc:"text, number, decimal, euro, dollar, pound, percent, date, or an Excel number format"`
	Bold       *bool   `json:"bold,omitempty"`
	Italic     *bool   `json:"italic,omitempty"`
	Size       float64 `json:"size,omitempty" min:"6" max:"96" desc:"The size of the letters, in points"`
	Color      string  `json:"color,omitempty" desc:"The letters' color, such as #1F3864"`
	Background string  `json:"background,omitempty" desc:"The cells' color, such as #F2F2F2, or none"`
	Align      string  `json:"align,omitempty" enum:"left,center,right"`
	Wrap       *bool   `json:"wrap,omitempty" desc:"Long text goes on more lines"`
	Width      float64 `json:"width,omitempty" min:"2" max:"200" desc:"The columns' width, in letters"`
}

// Edit makes changes to the workbook data, in order, all or none, and works
// its formulas out again. notes say what was done beyond the letter of them.
func Edit(ctx context.Context, data []byte, changes []Change) (out []byte, r Report, notes []string, err error) {
	if len(changes) == 0 {
		return nil, r, nil, bad("Give at least one change.")
	}
	if len(data) > MaxFile {
		return nil, r, nil, bad("The workbook is larger than ", strconv.Itoa(MaxFile>>20), " MB.")
	}
	done, err := turn(ctx)
	if err != nil {
		return nil, r, nil, err
	}
	defer done()
	var circular bool
	r.Differ, _, circular, _ = differ(ctx, data)
	f, err := open(data)
	if err != nil {
		return nil, r, nil, notOpened(data, err)
	}
	defer func() { _ = f.Close() }()
	if len(f.GetSheetList()) == 0 {
		return nil, r, nil, bad("The workbook has no sheets.")
	}
	ctx, cancel := context.WithTimeout(ctx, maxEditing)
	defer cancel()
	e := &editor{f: f, ctx: ctx, touched: map[string]bool{}, had: map[string]*room{}, chk: newFormulaCheck()}
	defer e.chk.close()
	if err := e.all(changes); err != nil {
		return nil, r, nil, err
	}
	out, err = finish(ctx, f, &r, func() error {
		if !circular { // a file that had some may be made so
			if err := noCircles(r); err != nil {
				return err
			}
		}
		return e.fit()
	})
	return out, r, e.notes, err
}

// notOpened says why a workbook is not: one with a password is no archive,
// but the kind of file Office had before.
func notOpened(data []byte, err error) error {
	if bytes.HasPrefix(data, []byte{0xD0, 0xCF, 0x11, 0xE0}) {
		return bad("The workbook has a password, or is of the old .xls kind: ask the user to save it as .xlsx with no password.")
	}
	return bad("The workbook cannot be opened: ", err.Error(), ".")
}

func (e *editor) all(changes []Change) error {
	had, was := e.f.GetSheetList(), stateOf(chartsOf(e.f))
	for i, c := range changes {
		err := e.change(c)
		if e.ctx.Err() != nil {
			return e.ctx.Err()
		}
		if err == nil {
			continue
		}
		said := strings.TrimSuffix(message(err), ".") + "."
		if len(changes) > 1 {
			said = "Change " + strconv.Itoa(i+1) + " of " + strconv.Itoa(len(changes)) + ", so none was made: " + said
		}
		return bad(said)
	}
	if len(e.over) > 0 {
		e.notes = append(e.notes, "Values written over formulas, which no longer follow their cells ("+strconv.Itoa(len(e.over))+"): "+firstOf(e.over, maxNamed)+". If the user did not ask for that, put the formulas back: they take the change by themselves.")
	}
	e.saysCharts(was)
	if err := e.dressBeside(); err != nil {
		return err
	}
	written := make([]Table, len(changes))
	for i, c := range changes {
		written[i] = Table{Columns: c.Columns, Rows: append(slices.Clone(c.Rows), c.Values...), Totals: append(slices.Clone(c.Totals), []Cell{c.Each})}
	}
	return noSheet(e.f, had, written...)
}

type editor struct {
	f     *spreadsheets.File
	ctx   context.Context // of the one call it is made for
	notes []string
	// under are the merged cells of each sheet, for the change at hand
	under   map[string][]area
	touched map[string]bool  // the sheets changed
	had     map[string]*room // what they were
	words   []words          // the texts written
	over    []string         // the formulas values were written over
	// read are the rows read already, kept while no value changes; nil
	// before.
	read   map[rowOf][]string
	chk    *formulaCheck
	behind []string // the parts of the charts that do not show what was added to their table
}

func (e *editor) change(c Change) error {
	if c.Do == "add_sheet" {
		t := Table{Name: c.Sheet, Columns: c.Columns, Rows: c.Rows, Totals: c.Totals, Blank: c.Blank, Charts: c.Charts}
		e.touched[c.Sheet] = true
		return addTable(e.f, t, true, e.chk)
	}
	c.place()
	name, err := e.sheet(c.Sheet)
	if err != nil {
		return err
	}
	c.Sheet, c.Count, e.under = name, max(1, c.Count), nil
	if c.Count > maxAtOnce {
		return bad("At most ", strconv.Itoa(maxAtOnce), " rows or columns at once.")
	}
	do, ok := map[string]func(Change) error{
		"add_rows": e.addRows, "add_column": e.addColumn, "set": e.set, "insert_rows": e.insertRows, "delete_rows": e.deleteRows, "insert_columns": e.columns, "delete_columns": e.columns,
		"format": e.format, "rename_sheet": e.renameSheet, "delete_sheet": e.deleteSheet, "add_chart": e.addChart, "delete_chart": e.deleteChart,
	}[c.Do]
	if !ok {
		return bad("Unknown change ", strconv.Quote(c.Do), ".")
	}
	if c.Do != "rename_sheet" && c.Do != "delete_sheet" {
		e.touched[name] = true
		if e.had[name] == nil {
			e.had[name] = roomOf(e.f, name)
		}
	}
	return do(c)
}

// place takes the sheet out of a cell, B!F2, as read_document says where things are.
func (c *Change) place() {
	i := strings.LastIndex(c.Cell, "!")
	if i < 0 {
		return
	}
	if sheet := unquoted(c.Cell[:i]); c.Sheet == "" || strings.EqualFold(c.Sheet, sheet) {
		c.Sheet, c.Cell = sheet, c.Cell[i+1:]
	}
}

// unquoted is the name of a sheet as a reference writes it.
func unquoted(sheet string) string {
	return strings.ReplaceAll(strings.Trim(strings.TrimSpace(sheet), "'"), "''", "'")
}

func (e *editor) renameSheet(c Change) error {
	if i, err := e.f.GetSheetIndex(c.Name); err != nil || i >= 0 && !strings.EqualFold(c.Name, c.Sheet) {
		return bad("name must be a sheet name Excel takes, that no other sheet has.")
	}
	if err := e.f.SetSheetName(c.Sheet, c.Name); err != nil {
		return err
	}
	if e.touched[c.Sheet] {
		delete(e.touched, c.Sheet)
		e.touched[c.Name] = true
	}
	if had, ok := e.had[c.Sheet]; ok {
		delete(e.had, c.Sheet)
		e.had[c.Name] = had
	}
	for i := range e.words {
		if e.words[i].sheet == c.Sheet {
			e.words[i].sheet = c.Name
		}
	}
	return nil
}

func (e *editor) deleteSheet(c Change) error {
	if len(e.f.GetSheetList()) == 1 {
		return bad("It is the only sheet: a workbook has at least one.")
	}
	if err := e.f.DeleteSheet(c.Sheet); err != nil {
		return err
	}
	delete(e.touched, c.Sheet)
	delete(e.had, c.Sheet)
	e.forget()
	return nil
}

// sheet is the sheet of that name as the workbook writes it, the first for
// none.
func (e *editor) sheet(name string) (string, error) {
	list := e.f.GetSheetList()
	if name == "" {
		return list[0], nil
	}
	i := slices.IndexFunc(list, func(s string) bool { return strings.EqualFold(s, name) })
	if i < 0 {
		return "", bad("There is no sheet ", strconv.Quote(name), ". The sheets are: ", strings.Join(list, ", "), ".")
	}
	return list[i], nil
}

func checkValues(c Change) error {
	n := 0
	for _, row := range c.Values {
		n += len(row)
	}
	if n == 0 {
		return bad(c.Do, " needs values, as rows: [[1, 2], [3, 4]].")
	}
	if n > maxCells {
		return bad("Too many values in one change: at most ", strconv.Itoa(maxCells), ".")
	}
	return nil
}

func (e *editor) set(c Change) error {
	if at, err := areaOf(c.Range); err == nil && strings.TrimSpace(c.Cell) == "" {
		c.Cell = cellAt(at.c1, at.r1) // said so by a model (29/12)
	}
	col, row, err := spreadsheets.CellNameToCoordinates(strings.ToUpper(strings.TrimSpace(c.Cell)))
	if err != nil {
		return bad("set needs cell, such as B8, the first one to write.")
	}
	if err := e.putAll(c, col, row); err != nil || c.Style == nil {
		return err
	}
	if c.Range == "" {
		wide := 1
		for _, values := range c.Values {
			wide = max(wide, len(values))
		}
		c.Range = cellAt(col, row) + ":" + cellAt(col+wide-1, row+max(1, len(c.Values))-1)
	}
	return e.format(c)
}

func (e *editor) putAll(c Change, col, row int) error {
	if len(c.Values) == 0 && c.Style != nil {
		return nil // its look alone
	}
	if err := checkValues(c); err != nil {
		return err
	}
	if err := e.overTotals(c.Sheet, col, row, c.Values); err != nil {
		return err
	}
	if err := e.hiddenBelow(c.Sheet, col, row, c.Values); err != nil {
		return err
	}
	for i, values := range c.Values {
		for j, raw := range values {
			if err := e.put(c.Sheet, col+j, row+i, raw); err != nil {
				return err
			}
		}
	}
	return nil
}

// hiddenBelow says when values are written where a chart or a picture is.
func (e *editor) hiddenBelow(sheet string, col, row int, values [][]Cell) error {
	wide := 1
	for _, v := range values {
		wide = max(wide, len(v))
	}
	under, err := e.underDrawn(sheet, area{col, row, col + wide - 1, row + len(values) - 1})
	if under {
		e.notes = append(e.notes, "Some of what was written from "+cellAt(col, row)+" on is under a chart or a picture, and is not seen.")
	}
	return err
}

// overTotals refuses rows of data written over the names of a table's
// totals: a model that made room for one so, a cell at a time, left the
// totals without their look (29/12).
func (e *editor) overTotals(sheet string, col, row int, values [][]Cell) error {
	var all []grid
	for i, given := range values {
		was, is, err := e.renamed(sheet, col, row+i, given)
		if err != nil {
			return err
		}
		if is == "" {
			continue
		}
		if all == nil {
			if all, err = e.grids(sheet); err != nil {
				return err
			}
		}
		if e.isRowOver(sheet, all, col, row+i, len(given) > 1, is) {
			return bad(cellAt(col, row+i), " is ", strconv.Quote(was), ", one of the rows below the table's data. To add rows to the table use add_rows: it puts them before the totals, which move down and count them.")
		}
	}
	return nil
}

// isRowOver: the name at a cell below a table's data begins a row of data:
// more is written beside it, or a row of the table has that name.
func (e *editor) isRowOver(sheet string, all []grid, col, row int, more bool, name string) bool {
	return slices.ContainsFunc(all, func(g grid) bool {
		return g.left == col && g.belowData(row) && (more || e.named(sheet, g, name))
	})
}

func (g grid) belowData(row int) bool { return g.total > 0 && row >= g.total && row <= g.end }

// renamed is the word in a cell and the one a row of values puts over it, ""
// when it is none, or the name of a total.
func (e *editor) renamed(sheet string, col, row int, given []Cell) (was, is string, err error) {
	if len(given) == 0 {
		return "", "", nil
	}
	v, err := readValue(given[0])
	if err != nil || v.kind != text || totalWord.MatchString(v.text) {
		return "", "", nil // what cannot be read is refused where it is written
	}
	cells, err := e.row(sheet, row)
	if was = at1(cells, col); was == "" || was == v.text || isFigure(was) {
		return "", "", err
	}
	return was, v.text, err
}

// named: a row of the table's data begins with that name.
func (e *editor) named(sheet string, g grid, name string) bool {
	for row := g.head + 1; row <= g.last; row++ {
		if cells, err := e.row(sheet, row); err == nil && sameName(at1(cells, g.left), name) {
			return true
		}
	}
	return false
}

// put writes raw in a cell; null leaves it, an empty text empties it. The
// cell's look stays.
func (e *editor) put(name string, col, row int, raw Cell) error {
	if err := e.ctx.Err(); err != nil {
		return err
	}
	cell, err := spreadsheets.CoordinatesToCellName(col, row)
	if err != nil {
		return bad("The values go past the end of the sheet.")
	}
	v, err := readValue(raw)
	if v.kind == formula {
		v.text = placed(v.text, row, 0)
	}
	if err == nil && v.kind != empty {
		if was, _ := e.f.GetCellFormula(name, cell); was != "" && v.kind != formula {
			e.over = append(e.over, named(spreadsheets.FormulaIssue{Sheet: name, Cell: cell, Formula: was}))
		}
		err = e.write(name, cell, v)
	}
	if err != nil {
		return bad(name, "!", cell, ": ", message(err))
	}
	return nil
}

func (e *editor) write(name, cell string, v value) error {
	if err := e.covered(name, cell); err != nil {
		return err
	}
	if v.kind == text && v.text == "" {
		return e.f.SetCellValue(name, cell, nil)
	}
	if v.kind == text {
		e.words = append(e.words, words{sheet: name, cell: cell, wide: v.width()})
	}
	code := e.codeAt(name, cell)
	if v.kind == text && kindOf(code) == empty && overNumber.MatchString(strings.TrimSpace(v.text)) && e.hasNumber(name, cell) {
		code = "0" // to be read as in a cell of numbers; its look stays
	}
	return setValue(e.f, name, cell, v, code, e.chk)
}

// overNumber is a number written as a text; 00127 is a code.
var overNumber = regexp.MustCompile(`^[+-]?(0|[1-9]\d*)([.,]\d+)*$`)

func (e *editor) hasNumber(name, cell string) bool {
	kind, err := e.f.GetCellType(name, cell)
	if err != nil || kind != spreadsheets.CellTypeUnset && kind != spreadsheets.CellTypeNumber {
		return false
	}
	now, err := e.f.GetCellValue(name, cell, spreadsheets.Options{RawCellValue: true})
	return err == nil && now != ""
}

// covered refuses a cell hidden under a merged one: what is written there is
// never seen (29/12: a label written in B, under A:C).
func (e *editor) covered(name, cell string) error {
	areas, err := e.merged(name)
	if err != nil || len(areas) == 0 {
		return err
	}
	col, row, err := spreadsheets.CellNameToCoordinates(cell)
	if err != nil {
		return err
	}
	for _, a := range areas {
		if first := cellAt(a.c1, a.r1); a.has(col, row) && cell != first {
			return bad("it is under the merged cell ", first, ":", cellAt(a.c2, a.r2), ". Write in ", first, ".")
		}
	}
	return nil
}

// merged are the sheet's merged cells, read once for each change.
func (e *editor) merged(name string) ([]area, error) {
	if areas, ok := e.under[name]; ok {
		return areas, nil
	}
	list, err := e.f.GetMergeCells(name, true)
	if err != nil {
		return nil, err
	}
	var areas []area
	for _, m := range list {
		if a, err := areaOf(m.GetStartAxis() + ":" + m.GetEndAxis()); err == nil {
			areas = append(areas, a)
		}
	}
	e.under = map[string][]area{name: areas}
	return areas, nil
}

// area is a range of cells, its first and last column and row.
type area struct{ c1, r1, c2, r2 int }

func areaOf(cells string) (area, error) {
	from, to, ok := strings.Cut(strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(cells), "$", "")), ":")
	if !ok {
		to = from
	}
	c1, r1, err := spreadsheets.CellNameToCoordinates(from)
	if err != nil {
		return area{}, err
	}
	c2, r2, err := spreadsheets.CellNameToCoordinates(to)
	return area{min(c1, c2), min(r1, r2), max(c1, c2), max(r1, r2)}, err
}

func (a area) has(col, row int) bool {
	return col >= a.c1 && col <= a.c2 && row >= a.r1 && row <= a.r2
}

// kindAt is what the format of a cell is of.
func (e *editor) kindAt(name, cell string) valueKind { return kindOf(e.codeAt(name, cell)) }

// codeAt is the number format of a cell as Excel writes it, "" for none.
func (e *editor) codeAt(name, cell string) string { return codeAt(e.f, name, cell) }

func codeAt(f *spreadsheets.File, name, cell string) string {
	id, err := f.GetCellStyle(name, cell)
	if err != nil || id == 0 {
		return ""
	}
	s, err := f.GetStyle(id)
	if err != nil {
		return ""
	}
	return codeOf(s)
}

// builtinCodes are the formats Excel has by those numbers.
var builtinCodes = map[int]string{0: "", 1: "#,##0", 3: "#,##0", 9: "0%", 10: "0.00%", shortDayHourID: shortDayHour, 46: "[h]:mm", 49: "@"}

// builtinCode is the format Excel has by that number, or one of its kind.
func builtinCode(id int) string {
	if code, ok := builtinCodes[id]; ok {
		return code
	}
	switch {
	case within(hourFormats, id):
		return "h:mm"
	case within(dayFormats, id):
		return shortDay
	}
	return "#,##0.00"
}

// Excel's own formats of days, and of hours, from-to.
var (
	dayFormats  = [][2]int{{14, 17}, {27, 31}, {36, 36}, {50, 58}}
	hourFormats = [][2]int{{18, 21}, {32, 35}, {45, 47}}
)

func within(formats [][2]int, id int) bool {
	return slices.ContainsFunc(formats, func(r [2]int) bool { return id >= r[0] && id <= r[1] })
}

// insertRows puts rows in that are as the one beside them: its look, its
// formulas where no value is given; the totals beside take them in.
func (e *editor) insertRows(c Change) error {
	if _, row, err := spreadsheets.CellNameToCoordinates(strings.ToUpper(c.Cell)); err == nil && c.Row < 1 {
		c.Row = row // said so by a model (29/12)
	}
	if err := checkRows(c); err != nil {
		return err
	}
	above, err := e.width(c.Sheet, c.Row-1)
	if err != nil {
		return err
	}
	if err := e.makeRoom(c.Sheet, c.Row, len(c.Values)); err != nil {
		return err
	}
	made, err := e.rowTo(c.Sheet, c.Row, spreadsheets.MaxColumns)
	if err != nil {
		return err
	}
	var kept []string
	for i, values := range c.Values {
		formulas, err := e.fill(c.Sheet, c.Row+i, len(made), values, above > 0)
		if err != nil {
			return err
		}
		kept = append(kept, formulas...)
	}
	e.notes = append(e.notes, putIn(c, kept))
	return nil
}

func checkRows(c Change) error {
	if c.Row < 1 {
		return bad("insert_rows needs row, the row the new ones go above.")
	}
	if len(c.Values) > maxAtOnce {
		return bad("At most ", strconv.Itoa(maxAtOnce), " rows at once.")
	}
	return checkValues(c)
}

// makeRoom puts n rows in at row, each as the one beside them.
func (e *editor) makeRoom(name string, row, n int) error {
	like, err := e.beside(name, row)
	if err != nil {
		return err
	}
	if like == 0 {
		return e.f.InsertRows(name, row, n)
	}
	return e.f.InsertRowsLike(name, row, n, like)
}

// fill writes values in a row made as the one beside, and gives the formulas
// it keeps of that one, unless they are at the top of the sheet, where it has no value of its own.
func (e *editor) fill(name string, row, wide int, values []Cell, keep bool) (kept []string, err error) {
	for col := 1; col <= max(wide, len(values)); col++ {
		var raw Cell
		if col <= len(values) {
			raw = values[col-1]
		}
		if raw != nil {
			if err := e.put(name, col, row, raw); err != nil {
				return nil, err
			}
			continue
		}
		formula, err := e.leave(name, cellAt(col, row), keep)
		if err != nil {
			return nil, err
		}
		if formula != "" {
			kept = append(kept, formula)
		}
	}
	return kept, nil
}

// leave empties a cell of a new row, or keeps its formula and says it. What
// is under a merged cell reads as that one, which the row only goes through.
func (e *editor) leave(name, cell string, keep bool) (string, error) {
	if e.covered(name, cell) != nil {
		return "", nil
	}
	written, err := e.f.GetCellFormula(name, cell)
	if err != nil {
		return "", err
	}
	if written != "" && keep {
		return cell + " =" + written, nil
	}
	return "", e.f.SetCellValue(name, cell, nil)
}

// putIn says the rows c put in, and the formulas kept.
func putIn(c Change, kept []string) string {
	n, at := len(c.Values), "Row "+strconv.Itoa(c.Row)
	if n > 1 {
		at = "Rows " + strconv.Itoa(c.Row) + "-" + strconv.Itoa(c.Row+n-1)
	}
	note := at + " put in " + c.Sheet + ", those below moved down by " + strconv.Itoa(n) + "; ranges that ended or began there take them in."
	if len(kept) > 0 {
		note += " Formulas as in the row beside: " + firstOf(kept, maxNamed) + "."
	}
	return note
}

// firstOf names the first of a list, and says when there are more.
func firstOf(list []string, most int) string {
	if len(list) > most {
		return strings.Join(list[:most], "; ") + "; ..."
	}
	return strings.Join(list, "; ")
}

func (e *editor) width(name string, row int) (int, error) {
	cells, err := e.row(name, row)
	return len(cells), err
}

// farApart is how many empty cells end a row.
const farApart = 100

// row are the cells of a row as they are written, up to the last with
// something in it.
func (e *editor) row(name string, row int) ([]string, error) {
	if e.read == nil {
		return e.rowTo(name, row, farApart)
	}
	at := rowOf{name, row}
	cells, ok := e.read[at]
	if ok {
		return slices.Clone(cells), nil
	}
	cells, err := e.rowTo(name, row, farApart)
	if err == nil {
		e.read[at] = cells
	}
	return slices.Clone(cells), err
}

// rowOf is a row of a sheet.
type rowOf struct {
	sheet string
	row   int
}

// rowTo is the row up to so many empty cells.
func (e *editor) rowTo(name string, row, apart int) ([]string, error) {
	var out []string
	last := 0
	for col := 1; row > 0 && col <= min(last+apart, spreadsheets.MaxColumns); col++ {
		cell := cellAt(col, row)
		written, err := e.f.GetCellFormula(name, cell)
		if err != nil {
			return nil, err
		}
		if written != "" {
			written = "=" + written
		} else if written, err = e.f.GetCellValue(name, cell, spreadsheets.Options{RawCellValue: true}); err != nil {
			return nil, err
		}
		if written != "" {
			last = col
		}
		out = append(out, written)
	}
	return out[:last], nil
}

// beside is the row the new ones are to be like: the one above, or the one
// there when that above is the heads, or empty; 0 for neither.
func (e *editor) beside(name string, row int) (int, error) {
	above, err := e.row(name, row-1)
	if err != nil {
		return 0, err
	}
	there, err := e.row(name, row)
	if err != nil {
		return 0, err
	}
	someAbove, numbersAbove := figures(above)
	someThere, numbersThere := figures(there)
	switch {
	case someAbove && (numbersAbove || !numbersThere):
		return row - 1, nil
	case someThere && e.toBeFilled(name, row-1):
		return row - 1, nil
	case someThere:
		return row, nil
	}
	return 0, nil
}

// toBeFilled: the row is one of the empty ones at the end of a table of Excel's.
func (e *editor) toBeFilled(name string, row int) bool {
	all, err := e.excelTables(name)
	return err == nil && slices.ContainsFunc(all, func(g grid) bool { return row > g.last-g.free && row <= g.last })
}

// figures says whether a row has something in it, and numbers or formulas.
func figures(cells []string) (some, numbers bool) {
	for _, c := range cells {
		_, err := strconv.ParseFloat(c, 64)
		some = some || c != ""
		numbers = numbers || err == nil || strings.HasPrefix(c, "=")
	}
	return some, numbers
}

func (e *editor) deleteRows(c Change) error {
	if c.Row < 1 {
		return bad("delete_rows needs row, the first to take out.")
	}
	for range c.Count { // each that follows takes its place
		if err := e.f.RemoveRow(c.Sheet, c.Row); err != nil {
			return err
		}
	}
	return nil
}

func (e *editor) columns(c Change) error {
	letter := strings.ToUpper(strings.TrimSpace(c.Column))
	if _, err := spreadsheets.ColumnNameToNumber(letter); err != nil {
		return bad(c.Do, " needs column, a letter such as C.")
	}
	if c.Do == "insert_columns" {
		if err := e.outsideTables(c.Sheet, letter); err != nil {
			return err
		}
		return e.f.InsertCols(c.Sheet, letter, c.Count)
	}
	for range c.Count {
		if err := e.f.RemoveCol(c.Sheet, letter); err != nil {
			return err
		}
	}
	return nil
}

var aColor = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// formatColumn is format for one column: its numbers keep their decimals.
func (e *editor) formatColumn(name string, col int, at area, look Look) error {
	if look.Format != "" {
		look.Format = figuresShown(look.Format, e.numbers(name, col, at.r1, at.r2), false)
	}
	made := map[int]int{} // each style there, as it is to be
	for row := at.r1; row <= at.r2; row++ {
		if err := e.ctx.Err(); err != nil {
			return err
		}
		if err := e.look(name, cellAt(col, row), look, made); err != nil {
			return err
		}
	}
	return nil
}

// numbers are those written in a column's rows, no results of formulas.
func (e *editor) numbers(name string, col, from, to int) (out []Cell) {
	for row := from; row <= to; row++ {
		cell := cellAt(col, row)
		written, err := e.f.GetCellValue(name, cell, spreadsheets.Options{RawCellValue: true})
		if err != nil || !aNumber.MatchString(written) {
			continue
		}
		if formula, err := e.f.GetCellFormula(name, cell); err == nil && formula == "" {
			raw := json.RawMessage(written)
			out = append(out, &raw)
		}
	}
	return out
}

// format changes what the look says of each cell, and leaves the rest.
func (e *editor) format(c Change) error {
	at, err := areaOf(c.Range)
	if err != nil || c.Style == nil {
		return bad("format needs range, from a cell to a cell, such as A1:D20, not whole rows or columns, and style.")
	}
	if (at.c2-at.c1+1)*(at.r2-at.r1+1) > maxCells {
		return bad("The range is too large: at most ", strconv.Itoa(maxCells), " cells.")
	}
	if err := c.Style.check(); err != nil {
		return err
	}
	for col := at.c1; col <= at.c2; col++ {
		if err := e.formatColumn(c.Sheet, col, at, *c.Style); err != nil {
			return err
		}
	}
	if c.Style.Width > 0 {
		a, _ := spreadsheets.ColumnNumberToName(at.c1)
		b, _ := spreadsheets.ColumnNumberToName(at.c2)
		if err := e.f.SetColWidth(c.Sheet, a, b, c.Style.Width); err != nil {
			return err
		}
		return e.headsSeen(c.Sheet, at)
	}
	return nil
}

// headsSeen widens the columns just made narrow where a table's head would
// be cut: the height of its row is set.
func (e *editor) headsSeen(name string, at area) error {
	all, err := e.grids(name)
	if err != nil {
		return err
	}
	for _, g := range all {
		for col := max(at.c1, g.left); col <= min(at.c2, g.right); col++ {
			if err := widen(e.f, name, col, float64(min(maxWidth, widest(g.names[col-g.left])+4))); err != nil {
				return err
			}
		}
	}
	return nil
}

func (l Look) check() error {
	if l.Color != "" && !aColor.MatchString(l.Color) {
		return bad(strconv.Quote(l.Color), " is not a color: write it as #RRGGBB.")
	}
	if l.Background != "" && l.Background != "none" && !aColor.MatchString(l.Background) {
		return bad(strconv.Quote(l.Background), " is not a color: write it as #RRGGBB, or none.")
	}
	return checkFormat(l.Format)
}

// look gives a cell its style with what l changes; made are those done.
func (e *editor) look(name, cell string, l Look, made map[int]int) error {
	was, err := e.f.GetCellStyle(name, cell)
	if err != nil {
		return err
	}
	id, ok := made[was]
	if !ok {
		s, err := e.f.GetStyle(was)
		if err != nil {
			return err
		}
		l.change(s)
		if id, err = e.f.NewStyle(s); err != nil {
			return bad("That style is not one Excel has: ", err.Error(), ".")
		}
		made[was] = id
	}
	return e.f.SetCellStyle(name, cell, cell, id)
}

// change makes in s what the look says.
func (l Look) change(s *spreadsheets.Style) {
	if s.Font == nil {
		s.Font = &spreadsheets.Font{}
	}
	if s.Alignment == nil {
		s.Alignment = &spreadsheets.Alignment{}
	}
	l.letters(s.Font)
	switch {
	case l.Background == "none":
		s.Fill = spreadsheets.Fill{}
	case l.Background != "":
		s.Fill = spreadsheets.Fill{Type: "pattern", Pattern: 1, Color: []string{l.Background}}
	}
	if l.Align != "" {
		s.Alignment.Horizontal = l.Align
	}
	if l.Wrap != nil {
		s.Alignment.WrapText = *l.Wrap
	}
	if l.Format != "" {
		l.number(s)
	}
}

// number changes the number format: what was a text and is a number goes to
// the right.
func (l Look) number(s *spreadsheets.Style) {
	was, code := codeOf(s) == "@", formatCode(l.Format)
	showAs(s, code)
	if kind := kindOf(code); was && l.Align == "" && (kind == number || kind == percent) {
		s.Alignment.Horizontal = "right"
	}
}

func (l Look) letters(f *spreadsheets.Font) {
	if l.Bold != nil {
		f.Bold = *l.Bold
	}
	if l.Italic != nil {
		f.Italic = *l.Italic
	}
	if l.Size > 0 {
		f.Size = l.Size
	}
	if l.Color != "" {
		f.Color, f.ColorTheme, f.ColorTint, f.ColorIndexed = l.Color, nil, 0, 0
	}
}
