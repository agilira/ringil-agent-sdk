// table.go: rows and columns added to a table of a sheet, wherever it is
//
// A model that adds a column a cell at a time gets lost in it (29/12): here
// it says the name and what is in it, and the rest follows.
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package sheet

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"

	spreadsheets "github.com/agilira/go-spreadsheets"
)

// outsideTables refuses an empty column in the middle of the first table: a
// model that made one put it on the wrong side, and filled it a cell at a
// time (29/12).
func (e *editor) outsideTables(name, letter string) error {
	col, err := spreadsheets.ColumnNameToNumber(letter)
	if err != nil {
		return err
	}
	all, err := e.grids(name)
	if err != nil || len(all) != 1 {
		return err // there is no table, or add_column may not do
	}
	g := all[0]
	if col <= g.left || col > g.right || e.clear(name, g) != nil {
		return nil
	}
	return bad("Column ", letter, " is in a table: ", strings.Join(g.names, ", "), ". Use add_column, with name, the column it goes after in column (", strconv.Quote(g.names[col-1-g.left]), " for this place) and its values.")
}

// addRows adds rows after the table's last, before its totals; first in the
// rows it has still to be filled in.
func (e *editor) addRows(c Change) error {
	if err := checkValues(c); err != nil {
		return err
	}
	g, err := e.table(c.Sheet, c.Cell)
	if err != nil {
		return err
	}
	if err := g.takes(c.Values); err != nil {
		return err
	}
	n := min(g.free, len(c.Values))
	if err := e.fillIn(c, g, g.last-g.free+1, n); err != nil || n == len(c.Values) {
		return err
	}
	if err := e.alone(c.Sheet, g, func(o grid) bool { return o.head <= g.last && o.end > g.last }); err != nil {
		return err
	}
	c.Values = c.Values[n:]
	return e.append(c, g)
}

// append puts rows in after the last of the table.
func (e *editor) append(c Change, g grid) error {
	placed := make([][]Cell, len(c.Values))
	for i, values := range c.Values {
		placed[i] = append(make([]Cell, g.left-1), values...)
	}
	c.Row, c.Values = g.last+1, placed
	if err := e.insertRows(c); err != nil {
		return err
	}
	e.leftOut(c.Sheet, g, area{g.left, c.Row, g.right, g.last + len(placed)})
	return nil
}

// takes refuses rows that are not of the table's data.
func (g grid) takes(rows [][]Cell) error {
	wide := g.right - g.left + 1
	for _, values := range rows {
		if len(values) > wide {
			return bad("A row has ", strconv.Itoa(len(values)), " values and the table ", strconv.Itoa(wide), " columns: ", strings.Join(g.names, ", "), ".")
		}
		if g.total > 0 && slices.ContainsFunc(values, isTotalName) {
			return bad("The table has its total already, in row ", strconv.Itoa(g.total), ", and it counts the new rows by itself: give the rows of data alone. If it is a row of data with that name, use insert_rows.")
		}
	}
	return nil
}

// fillIn writes the first n rows of values in the empty ones from row on.
func (e *editor) fillIn(c Change, g grid, row, n int) error {
	if n == 0 {
		return nil
	}
	for i, values := range c.Values[:n] {
		for j, raw := range values {
			if err := e.put(c.Sheet, g.left+j, row+i, raw); err != nil {
				return err
			}
		}
	}
	e.notes = append(e.notes, "Written in rows "+strconv.Itoa(row)+"-"+strconv.Itoa(row+n-1)+", which were empty.")
	return nil
}

// isToFill: the row has nothing, or formulas after an empty first cell.
func isToFill(cells []string) bool {
	return at1(cells, 1) == "" && !slices.ContainsFunc(cells, func(s string) bool { return s != "" && !strings.HasPrefix(s, "=") })
}

// emptyBelow is how many rows right below the table are empty and look as
// its own, with lines and a ground: made to be filled in.
func (e *editor) emptyBelow(name string, g grid) int {
	n := 0
	for row := g.last + 1; row <= g.last+maxAtOnce; row++ {
		cells, err := e.ofTable(name, &g, row)
		if err != nil || slices.ContainsFunc(cells, func(s string) bool { return s != "" }) || !e.framed(name, cellAt(g.left, row)) {
			break
		}
		n++
	}
	return n
}

// framed: a cell has a line under it.
func (e *editor) framed(name, cell string) bool {
	id, err := e.f.GetCellStyle(name, cell)
	if err != nil || id == 0 {
		return false
	}
	s, err := e.f.GetStyle(id)
	return err == nil && sideOf(s, "bottom") >= 0
}

// addColumn puts a column in the table, after the one named, with the look
// of the one beside it.
func (e *editor) addColumn(c Change) error {
	g, err := e.table(c.Sheet, c.Cell)
	if err != nil {
		return err
	}
	if strings.TrimSpace(c.Name) == "" {
		return bad("add_column needs name, the new column's head, column, the head it goes after, and each, the value or formula of all its rows, or values, one for each row of data. The heads are: ", strings.Join(g.names, ", "), ".")
	}
	after, err := g.after(c.Column)
	if err != nil {
		return err
	}
	values, err := g.valuesOf(c, after)
	if err != nil {
		return err
	}
	c.Values = values
	if err := e.newColumn(c, g, after); err != nil {
		return err
	}
	for i, v := range values {
		if err := e.put(c.Sheet, after+1, g.head+1+i, v[0]); err != nil {
			return err
		}
	}
	total, err := e.sum(c, g, after+1)
	if err != nil {
		return err
	}
	letter, _ := spreadsheets.ColumnNumberToName(after + 1)
	e.notes = append(e.notes, "Column "+letter+", "+c.Name+", is right after "+g.names[after-g.left]+", in rows "+strconv.Itoa(g.head+1)+"-"+strconv.Itoa(g.last)+total+".")
	e.leftOut(c.Sheet, g, area{after + 1, g.head, after + 1, g.last})
	return nil
}

// sum adds the column up in the table's row of totals, and says so.
func (e *editor) sum(c Change, g grid, col int) (string, error) {
	if !c.Sum {
		return ", with no total", nil
	}
	if g.total > 0 {
		at := cellAt(col, g.total)
		return ", added up in " + at, e.f.SetCellFormula(c.Sheet, at, "SUM("+cellAt(col, g.head+1)+":"+cellAt(col, g.last)+")")
	}
	return "", bad("The table has no row of totals: leave sum out, and set the total where it is to be.")
}

// newColumn makes the column after that one, with its head and nothing else.
func (e *editor) newColumn(c Change, g grid, after int) error {
	if err := e.roomBeside(c.Sheet, g, after); err != nil {
		return err
	}
	if err := e.likeBeside(c.Sheet, g, after, c); err != nil {
		return err
	}
	if err := e.f.SetCellStr(c.Sheet, cellAt(after+1, g.head), c.Name); err != nil {
		return err
	}
	if g.excel != "" && after == g.right {
		return e.f.ResizeTable(c.Sheet, g.excel, cellAt(g.left, g.head)+":"+cellAt(g.right+1, g.end))
	}
	return nil
}

// oneEach is what is given for the new column, for each row of data.
func (g grid) oneEach(c Change) ([][]Cell, error) {
	rows := g.last - g.head
	values := c.Values
	if len(values) == 0 && c.Each != nil {
		values = [][]Cell{{c.Each}}
	}
	if len(values) == 1 {
		values = slices.Repeat(values, rows)
	}
	if n := len(values); n > 0 && n == rows-g.free { // those that are filled in
		values = append(slices.Clone(values), slices.Repeat([][]Cell{{nil}}, g.free)...)
	}
	if n := len(values); n != 0 && n != rows || slices.ContainsFunc(values, func(v []Cell) bool { return len(v) != 1 }) {
		return nil, bad("Give each, the value or formula all the rows have, or values with one for each of the ", strconv.Itoa(rows), " rows of data: [[1], [2]]. The total is asked for with sum.")
	}
	return values, nil
}

// valuesOf are the new column's values, one for each row of data; none when
// none is given.
func (g grid) valuesOf(c Change, after int) ([][]Cell, error) {
	values, err := g.oneEach(c)
	if err != nil {
		return nil, err
	}
	out := make([][]Cell, len(values))
	for i, v := range values {
		cell, err := g.cellInRow(v[0], i, len(c.Values) < 2, after)
		if err != nil {
			return nil, err
		}
		out[i] = []Cell{cell}
	}
	return out, nil
}

// cellInRow is a value, or a formula placed in the ith row of data.
func (g grid) cellInRow(raw Cell, i int, forAll bool, after int) (Cell, error) {
	said, err := readValue(raw)
	if err != nil || said.kind != formula {
		return raw, err
	}
	written, err := g.inRow(said.text, i, forAll, after)
	if err != nil {
		return nil, err
	}
	out, err := json.Marshal(written)
	return (*json.RawMessage)(&out), err
}

var (
	aCell = regexp.MustCompile(`(^|[^\w.!'$])(\$?)([A-Za-z]{1,3})(\$?)(\d+)\b`)
)

// inRow is the formula in the ith row of data of the new column, after that
// one. The heads in braces are its cells there. One given for all, written
// for the first row, follows down as in Excel.
func (g grid) inRow(written string, i int, forAll bool, after int) (string, error) {
	row, first := strconv.Itoa(g.head+1+i), strconv.Itoa(g.head+1)
	var wrong error
	cells := func(part string) string {
		return aCell.ReplaceAllStringFunc(part, func(ref string) string {
			m := aCell.FindStringSubmatch(ref)
			col, err := spreadsheets.ColumnNameToNumber(strings.ToUpper(m[3]))
			if err == nil && col > after && after < g.right {
				wrong = bad("In the formula ", written, ", ", m[3]+m[5], " is at the right of the new column, and moves: write the heads in braces, such as ={", g.names[0], "}.")
			}
			if forAll && m[4] == "" && m[5] == first {
				m[5] = row
			}
			return strings.Join(m[1:], "")
		})
	}
	out, err := withHeads(strings.ReplaceAll(written, "{row}", row), g.names, func(at int) string {
		col := g.left + at
		if col > after {
			col++
		}
		return cellAt(col, g.head+1+i)
	}, cells)
	if err != nil {
		return "", err
	}
	return out, wrong
}

func sameName(a, b string) bool { return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b)) }

// after is the column asked for, by its head or its letter. It is always to
// be said: a model that forgot it told the user it was where asked (29/12).
func (g grid) after(column string) (int, error) {
	column = strings.TrimSpace(column)
	if column == "" {
		return 0, bad("add_column needs column, the head of the column the new one goes after: ", strings.Join(g.names, ", "), ".")
	}
	for i, n := range g.names {
		if sameName(n, column) {
			return g.left + i, nil
		}
	}
	if col, err := spreadsheets.ColumnNameToNumber(strings.ToUpper(column)); err == nil && col >= g.left && col <= g.right {
		return col, nil
	}
	return 0, bad("The table has no column ", strconv.Quote(column), ". It has: ", strings.Join(g.names, ", "), ".")
}

// roomBeside puts an empty column after that one, unless it is the last and
// has one already. One right beside a chart is used only when none can be put in.
func (e *editor) roomBeside(name string, g grid, after int) error {
	free, near, err := e.freeBeside(name, g, after)
	if err != nil || free && !near {
		return err
	}
	if err := e.alone(name, g, func(o grid) bool { return (o.end < g.head || o.head > g.last) && o.left <= after && o.right > after }); err != nil {
		if free {
			return nil
		}
		return err
	}
	letter, _ := spreadsheets.ColumnNumberToName(after + 1)
	return e.f.InsertCols(name, letter, 1)
}

// freeBeside: the column after that one, the table's last, is empty; near when a
// chart is right after it.
func (e *editor) freeBeside(name string, g grid, after int) (free, near bool, err error) {
	if after != g.right {
		return false, false, nil
	}
	to := max(g.end, g.last+1)
	if free, err = e.empty(name, after+1, g.head, to); err != nil || !free {
		return false, false, err
	}
	near, err = e.underDrawn(name, area{after + 2, g.head, after + 2, to})
	return free, near, err
}

// empty: a column has nothing in those rows, nor over them.
func (e *editor) empty(name string, col, from, to int) (bool, error) {
	for row := from; row <= to; row++ {
		cells, err := e.row(name, row)
		if err != nil || at1(cells, col) != "" {
			return false, err
		}
	}
	under, err := e.underDrawn(name, area{col, from, col, to})
	return !under, err
}

// likeBeside gives the new column the looks of the one before it, and its
// own number format in the rows of data.
func (e *editor) likeBeside(name string, g grid, after int, c Change) error {
	own, err := e.columnLook(name, g, after, c)
	if err != nil {
		return err
	}
	head := Look{}
	if side := e.sideOfNew(name, g, after, own.Format, c.Values); side != "" && own.Align == "" {
		own.Align, head.Align = side, side
	}
	made := map[int]int{}
	for row := g.head; row <= g.end; row++ {
		if err := e.sideMoved(name, g, after, row); err != nil {
			return err
		}
		if row != g.head {
			if err := e.look(name, cellAt(after+1, row), own, made); err != nil {
				return err
			}
		}
	}
	if err := e.look(name, cellAt(after+1, g.head), head, map[int]int{}); err != nil {
		return err
	}
	letter, _ := spreadsheets.ColumnNumberToName(after + 1)
	return e.f.SetColWidth(name, letter, letter, own.Width)
}

// sideMoved gives the cell of the new column the style of the one before; the
// line at the side of the table alone goes with the side.
func (e *editor) sideMoved(name string, g grid, after, row int) error {
	was, is := cellAt(after, row), cellAt(after+1, row)
	id, err := e.f.GetCellStyle(name, was)
	if err != nil {
		return err
	}
	s, err := e.f.GetStyle(id)
	if err != nil {
		return err
	}
	left, right := sideOf(s, "left"), sideOf(s, "right")
	switch {
	case right >= 0 && left < 0 && after == g.right:
		s.Border = slices.Delete(s.Border, right, right+1)
		return e.styled(name, s, was, id, is)
	case left >= 0 && right < 0 && after == g.left:
		s.Border = slices.Delete(s.Border, left, left+1)
		return e.styled(name, s, is, id, was)
	}
	return e.f.SetCellStyle(name, is, is, id)
}

// styled gives one cell the style s, the other the one with that id.
func (e *editor) styled(name string, s *spreadsheets.Style, cell string, id int, other string) error {
	next, err := e.f.NewStyle(s)
	if err != nil {
		return err
	}
	if err := e.f.SetCellStyle(name, cell, cell, next); err != nil {
		return err
	}
	return e.f.SetCellStyle(name, other, other, id)
}

func sideOf(s *spreadsheets.Style, side string) int {
	return slices.IndexFunc(s.Border, func(b spreadsheets.Border) bool { return b.Type == side && b.Style > 0 })
}

// dressBeside gives the columns written right beside a table, with a head of
// their own, the table's look: they are its new columns, however a model
// wrote them.
func (e *editor) dressBeside() error {
	for _, w := range slices.Clone(e.words) {
		col, row, err := spreadsheets.CellNameToCoordinates(w.cell)
		if err != nil {
			return err
		}
		if col < 2 || e.hasLook(w.sheet, w.cell) || !e.hasLook(w.sheet, cellAt(col-1, row)) {
			continue
		}
		g, ok := e.headedAt(w.sheet, col, row)
		if !ok {
			continue
		}
		if err := e.dressColumn(w.sheet, g, col); err != nil {
			return err
		}
	}
	return nil
}

// headedAt is the table that cell is a new head of: the last of its heads,
// or right after them where the table is one of Excel's.
func (e *editor) headedAt(name string, col, row int) (grid, bool) {
	all, err := e.grids(name)
	if err != nil {
		return grid{}, false // a sheet since renamed, or gone
	}
	for _, g := range all {
		if g.head == row && (g.has(col, row) && col > g.left || g.excel != "" && g.right == col-1) {
			return g, true
		}
	}
	return grid{}, false
}

func (e *editor) dressColumn(name string, g grid, col int) error {
	g.right = col - 1
	cells, err := e.row(name, g.head)
	if err != nil {
		return err
	}
	c := Change{Sheet: name, Name: at1(cells, col), Format: e.codeAt(name, cellAt(col, g.head+1))}
	for row := g.head + 1; row <= g.last; row++ {
		if cells, err = e.row(name, row); err != nil {
			return err
		}
		c.Values = append(c.Values, []Cell{writtenCell(at1(cells, col))})
	}
	if err := e.likeBeside(name, g, col-1, c); err != nil || g.excel == "" {
		return err
	}
	return e.f.ResizeTable(name, g.excel, cellAt(g.left, g.head)+":"+cellAt(col, g.end))
}

// writtenCell is a cell of the workbook as a model writes it.
func writtenCell(s string) Cell {
	switch {
	case s == "":
		return nil
	case isFigure(s):
		raw := json.RawMessage(s)
		return &raw
	}
	return quotedCell(s)
}

func (e *editor) hasLook(name, cell string) bool {
	id, err := e.f.GetCellStyle(name, cell)
	return err == nil && id != 0
}

// sideOfNew is where the values of a new column stand, and its head: by what
// they are, in a table where the column before does so. In others none is
// said, and it stands as that column.
func (e *editor) sideOfNew(name string, g grid, after int, format string, values [][]Cell) string {
	head, first := e.standsAt(name, cellAt(after, g.head)), e.standsAt(name, cellAt(after, g.head+1))
	if head != first || head != "left" && head != "right" {
		return ""
	}
	kind := kindOf(formatCode(format))
	if kind == empty && len(values) > 0 {
		if v, err := readValue(values[0][0]); err == nil {
			kind = v.kind
		}
	}
	switch kind {
	case empty, formula, logical:
		return ""
	}
	return beside(kind).Horizontal
}

func (e *editor) standsAt(name, cell string) string {
	id, err := e.f.GetCellStyle(name, cell)
	if err != nil {
		return ""
	}
	s, err := e.f.GetStyle(id)
	if err != nil || s.Alignment == nil {
		return ""
	}
	return s.Alignment.Horizontal
}

// columnLook is the look asked for the new column; its numbers are shown as
// in a new sheet when nothing is said.
func (e *editor) columnLook(name string, g grid, after int, c Change) (own Look, err error) {
	if c.Style != nil {
		own = *c.Style
	}
	if own.Format == "" {
		own.Format = c.Format
	}
	if err := own.check(); err != nil {
		return own, err
	}
	values := make([]Cell, len(c.Values))
	for i, v := range c.Values {
		values[i] = v[0]
	}
	if own.Format, err = e.shownBeside(name, g, after, own.Format, values, c.Sum); err != nil {
		return own, err
	}
	if own.Format == "" {
		own.Format = "general"
	}
	if own.Width == 0 {
		own.Width = float64(max(minWidth, widest(c.Name)+4))
	}
	return own, nil
}

// shownBeside is the format of the new column's values, from theirs and from
// those of the columns its formula is made from.
func (e *editor) shownBeside(name string, g grid, after int, said string, values []Cell, sum bool) (string, error) {
	if len(values) == 0 {
		return said, nil
	}
	first, err := readValue(values[0])
	switch {
	case err != nil:
		return "", err
	case first.kind != formula:
		return shownAs(said, first, values, sum), nil
	case said != "":
		return said, nil
	}
	columns := make([]Column, g.right+1)
	for i := range columns {
		if i != after {
			columns[i].Format = e.codeAt(name, cellAt(i+1, g.head+1))
		}
	}
	return madeFrom(first.text, columns), nil
}

func shownAs(said string, first value, values []Cell, sum bool) string {
	if said == "" && first.kind == text && isoDay.MatchString(strings.TrimSpace(first.text)) {
		return "date"
	}
	return figuresShown(said, values, sum)
}
