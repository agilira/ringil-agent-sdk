// grid.go: where the tables of a sheet are
//
// A table is found when it is clear where it begins and ends; when it is
// not, the model is told to say it. A guess that is wrong leaves rows empty
// or splits another table, and nobody sees it (audit 29/12).
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package sheet

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	spreadsheets "github.com/agilira/go-spreadsheets"
)

// grid is where a table is: its heads in row head, from column left to
// right, its data down to row last, its totals from row total to end.
type grid struct {
	head, last, left, right int
	total, end              int // total is 0 for none
	free                    int // how many of its last rows are to be filled in
	names                   []string
	excel                   string // the name of the table Excel knows it as
}

const (
	// maxLooked is how many rows are looked in for the next table's heads.
	maxLooked = 100
	// maxTotals is how many rows of totals a table may have.
	maxTotals = 4
)

// table is the table whose heads are at that cell, or, when at is "", the
// sheet's only one, or the only one Excel knows of.
func (e *editor) table(name, at string) (grid, error) {
	all, err := e.grids(name)
	if err != nil {
		return grid{}, err
	}
	if at = strings.TrimSpace(at); at != "" {
		return e.tableAt(name, at, all)
	}
	switch len(all) {
	case 0:
		return grid{}, bad("No table was found in ", name, ". Say one of its heads in cell, such as A3, or use insert_rows, insert_columns and set, with the cells' places.")
	case 1:
		return all[0], e.clear(name, all[0])
	}
	var known []grid // to Excel: what else looks like one is not
	said := make([]string, len(all))
	for i, g := range all {
		if g.excel != "" {
			known = append(known, g)
		}
		said[i] = cellAt(g.left, g.head) + " (" + short(strings.Join(g.names[:min(3, len(g.names))], ", ")) + ")"
	}
	if len(known) == 1 {
		return known[0], e.clear(name, known[0])
	}
	return grid{}, bad("There is more than one table in ", name, ", with heads at ", firstOf(said, maxNamed), ". Say in cell which one.")
}

// short is the start of a long text.
func short(s string) string {
	if r := []rune(s); len(r) > 60 {
		return string(r[:60]) + "…"
	}
	return s
}

func (e *editor) tableAt(name, at string, all []grid) (grid, error) {
	col, row, err := spreadsheets.CellNameToCoordinates(strings.ToUpper(at))
	if err != nil {
		return grid{}, bad("cell must be one of the table's heads, such as A3.")
	}
	here, err := e.saidAt(name, row, all)
	if err != nil {
		return grid{}, err
	}
	all = append(all, here...)
	i := slices.IndexFunc(all, func(g grid) bool { return g.head == row && col >= g.left && col <= g.right })
	if i >= 0 {
		return all[i], e.clear(name, all[i])
	}
	return grid{}, bad("There are no heads of a table at ", at, ".")
}

// grids are the sheet's tables, from the top.
func (e *editor) grids(name string) ([]grid, error) {
	all, err := e.excelTables(name)
	if err != nil {
		return nil, err
	}
	excel := slices.Clone(all)
	for row, left := 1, maxLooked; left > 0; row, left = row+1, left-1 {
		if i := slices.IndexFunc(excel, func(g grid) bool { return row >= g.head && row <= g.end }); i >= 0 {
			row, left = excel[i].end, maxLooked
			continue
		}
		here, err := e.gridsAt(name, row)
		if err != nil {
			return nil, err
		}
		for _, g := range here {
			row, left = max(row, g.end), maxLooked
		}
		all = append(all, here...)
	}
	slices.SortStableFunc(all, func(a, b grid) int { return a.head - b.head })
	return all, nil
}

// gridsAt are the tables with their heads in that row.
func (e *editor) gridsAt(name string, row int) (out []grid, err error) {
	cells, err := e.row(name, row)
	if err != nil {
		return nil, err
	}
	return e.tablesIn(name, row, headsIn(cells, func(i int) bool {
		kind, _ := e.f.GetCellType(name, cellAt(i+1, row))
		return kind == spreadsheets.CellTypeSharedString || kind == spreadsheets.CellTypeInlineString
	}))
}

// saidAt are the tables with their heads in a row the model says: they may look
// like the data of another, one of all, and be years the row alone does not tell.
func (e *editor) saidAt(name string, row int, all []grid) ([]grid, error) {
	here, err := e.gridsAt(name, row)
	if err != nil || len(here) > 0 || slices.ContainsFunc(all, func(g grid) bool { return row > g.head && row <= g.end }) {
		return here, err
	}
	return e.yearsAt(name, row)
}

// yearsAt are the tables with their heads in that row, where the model says
// they are: years in any order, or one alone, are heads too.
func (e *editor) yearsAt(name string, row int) ([]grid, error) {
	cells, err := e.row(name, row)
	if err != nil {
		return nil, err
	}
	return e.tablesIn(name, row, headsIn(cells, func(i int) bool { return isYear(cells[i]) }))
}

func isYear(s string) bool {
	n, err := strconv.Atoi(s)
	return err == nil && n >= 1900 && n <= 2100
}

// tablesIn are those of the heads found in a row that have rows of data.
func (e *editor) tablesIn(name string, row int, heads []grid) (out []grid, err error) {
	for _, g := range heads {
		g.head = row
		if err := e.ends(name, &g); err != nil {
			return nil, err
		}
		if g.last > g.head {
			out = append(out, g)
		}
	}
	return out, nil
}

// excelTables are those Excel knows as tables: where they are is written.
func (e *editor) excelTables(name string) ([]grid, error) {
	list, err := e.f.GetTables(name)
	if err != nil {
		return nil, err
	}
	var out []grid
	for _, t := range list {
		at, err := areaOf(t.Range)
		if err != nil {
			continue
		}
		g := grid{head: at.r1, last: at.r2 - t.TotalsRowCount, left: at.c1, right: at.c2, end: at.r2, excel: t.Name}
		if t.TotalsRowCount > 0 {
			g.total = g.last + 1
		}
		cells, err := e.row(name, g.head)
		if err != nil {
			return nil, err
		}
		for col := g.left; col <= g.right; col++ {
			g.names = append(g.names, at1(cells, col))
		}
		if err := e.toFill(name, &g); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, nil
}

// at1 is the cell of column col, counted from 1; "" past the last.
func at1(cells []string, col int) string {
	if col < 1 || col > len(cells) {
		return ""
	}
	return cells[col-1]
}

// headsIn are the runs of cells, one beside the other, that may be a table's
// heads: two names or more, not all the same as a merged title's are. isText
// says which cells are of text: a year written so is a name.
func headsIn(cells []string, isText func(int) bool) (out []grid) {
	for i := 0; i < len(cells); i++ {
		from := i
		for i < len(cells) && cells[i] != "" {
			i++
		}
		if names := cells[from:i]; areHeads(names, func(n int) bool { return isText(from + n) }) {
			out = append(out, grid{left: from + 1, right: i, names: slices.Clone(names)})
		}
	}
	return out
}

// areHeads: names are words, or years one after the other.
func areHeads(names []string, isText func(int) bool) bool {
	years, words := []int{}, 0
	for i, n := range names {
		value, err := strconv.ParseFloat(n, 64)
		switch {
		case strings.HasPrefix(n, "="):
			return false
		case err != nil || isText(i):
			words++
		case value != math.Trunc(value):
			return false
		default:
			years = append(years, int(value))
		}
	}
	return words > 0 && !allSame(names) && (len(years) == 0 || inTurn(years))
}

func allSame(names []string) bool {
	return !slices.ContainsFunc(names, func(n string) bool { return n != names[0] })
}

// inTurn: two years or more, one after the other.
func inTurn(years []int) bool {
	for i, y := range years {
		if y != years[0]+i || y < 1900 || y > 2100 {
			return false
		}
	}
	return len(years) > 1
}

// ends finds the last row of data and the totals.
func (e *editor) ends(name string, g *grid) error {
	var rows [][]string // from the first of data, to the first empty one
	for row := g.head + 1; ; row++ {
		if err := e.ctx.Err(); err != nil {
			return err
		}
		cells, err := e.ofTable(name, g, row)
		if err != nil {
			return err
		}
		if some, _ := figures(cells); !some {
			break
		}
		rows = append(rows, cells)
	}
	g.last = g.head + len(rows)
	g.end = g.last
	for i := range rows {
		if len(rows)-i <= maxTotals && g.isTotal(rows, i) {
			g.last, g.total = g.head+i, g.head+1+i
			return e.toFill(name, g)
		}
	}
	g.last += e.emptyBelow(name, *g)
	g.end = g.last
	if err := e.toFill(name, g); err != nil {
		return err
	}
	return e.totalBelow(name, g)
}

// toFill counts the last rows of data that are still empty.
func (e *editor) toFill(name string, g *grid) error {
	for row := g.last; row > g.head; row-- {
		cells, err := e.ofTable(name, g, row)
		if err != nil {
			return err
		}
		if !isToFill(cells) {
			return nil
		}
		g.free++
	}
	return nil
}

// totalBelow looks for a total after an empty row or two.
func (e *editor) totalBelow(name string, g *grid) error {
	for row := g.last + 1; row <= g.last+3; row++ {
		cells, err := e.ofTable(name, g, row)
		if err != nil {
			return err
		}
		if some, _ := figures(cells); !some {
			continue
		}
		if g.addsUp(cells) || slices.ContainsFunc(cells, aTotal.MatchString) {
			g.total, g.end = row, row
		}
		return nil
	}
	return nil
}

// ofTable is a row, from the table's left to its right.
func (e *editor) ofTable(name string, g *grid, row int) ([]string, error) {
	cells, err := e.row(name, row)
	if err != nil {
		return nil, err
	}
	return cells[min(g.left-1, len(cells)):min(g.right, len(cells))], nil
}

var (
	// aTotal is a total by its name alone; totalWord may be, and may be the
	// name of a client.
	aTotal = regexp.MustCompile(`(?i)^\s*(` +
		`(grand |sub-?)?tot(al|ale|ali|als)?\.?( general[ei]?| complessiv[oi]| général)?` +
		`|somma|sum|summe|(gesamt|zwischen)(summe)?|insgesamt|suma( total)?|soma|somme|totaal|eindtotaal|summa|i alt|sammenlagt|yhteensä|razem|celkem|spolu|összesen|ukupno|skupaj|toplam|genel toplam` +
		`|итого|всего|усього|разом|общо|σύνολο|סה"כ|סך הכל|المجموع|الإجمالي|कुल|รวม|tổng( cộng)?|jumlah` +
		`|合計|総計|小計|合计|总计|小计|總計|합계|총계|소계` +
		`)\s*:?\s*$`)
	totalWord  = regexp.MustCompile(`(?i)^\s*(grand |sub-?)?tot(al[ei]?s?)?\b`)
	rowsOfTwo  = regexp.MustCompile(`\$?[A-Za-z]{1,3}\$?(\d+):\$?[A-Za-z]{1,3}\$?(\d+)`)
	aggregates = regexp.MustCompile(`(?i)\b(SUM|SUBTOTAL|AVERAGE|COUNT|COUNTA|MIN|MAX)\(`)
)

// isTotal: the ith row is the first of the totals: it is named so and is
// the sum of those above, or adds them up and has no figure of its own.
func (g *grid) isTotal(rows [][]string, i int) bool {
	if slices.ContainsFunc(rows[i], aTotal.MatchString) {
		return isSum(rows[:i], rows[i])
	}
	return !slices.ContainsFunc(rows[i], isFigure) && g.addsUp(rows[i])
}

func isFigure(s string) bool {
	_, err := strconv.ParseFloat(s, 64)
	return err == nil
}

// isSum: a row named as a total is one, by its formulas or by its figures;
// a client may be called Total. One of no figures is.
func isSum(above [][]string, row []string) bool {
	some := false
	for col, s := range row {
		if strings.HasPrefix(s, "=") {
			return true
		}
		n, err := strconv.ParseFloat(s, 64)
		if err != nil {
			continue
		}
		if sum, ok := sumOf(above, col); !ok || math.Abs(sum-n) < 0.01 {
			return true
		}
		some = true
	}
	return !some
}

// sumOf adds up a column; not ok when it has formulas, whose results are
// not known.
func sumOf(rows [][]string, col int) (sum float64, ok bool) {
	for _, row := range rows {
		if col >= len(row) {
			continue
		}
		if strings.HasPrefix(row[col], "=") {
			return 0, false
		}
		n, _ := strconv.ParseFloat(row[col], 64)
		sum += n
	}
	return sum, true
}

// addsUp: a cell adds up the table's rows from the first, two or more.
func (g *grid) addsUp(cells []string) bool {
	return slices.ContainsFunc(cells, func(c string) bool {
		if !strings.HasPrefix(c, "=") || !aggregates.MatchString(c) {
			return false
		}
		m := rowsOfTwo.FindStringSubmatch(c)
		return m != nil && m[1] == strconv.Itoa(g.head+1) && m[1] != m[2]
	})
}

// clear refuses a table whose end or whose side is not clear.
func (e *editor) clear(name string, g grid) error {
	if g.excel != "" {
		return nil
	}
	last, err := e.row(name, g.last)
	if err != nil {
		return err
	}
	if word := at1(last, g.left); g.total == 0 && g.last > g.head && totalWord.MatchString(word) {
		return bad("Row ", strconv.Itoa(g.last), ", ", strconv.Quote(word), ", may be a total or a row of data: use insert_rows, insert_columns and set, with the cells' places.")
	}
	return e.asWide(name, g)
}

func (e *editor) asWide(name string, g grid) error {
	for row := g.head + 1; row <= g.last; row++ {
		cells, err := e.row(name, row)
		if err != nil {
			return err
		}
		if at1(cells, g.right+1) != "" || at1(cells, g.left-1) != "" {
			return bad("Row ", strconv.Itoa(row), " is wider than the heads in row ", strconv.Itoa(g.head), ": say in cell one of the table's heads, if they are others, or use insert_rows, insert_columns and set, with the cells' places.")
		}
	}
	return nil
}

// alone refuses rows after the table's last that would go through another
// table beside it, or a column that would go through one above or below: rows
// and columns are of the whole sheet.
func (e *editor) alone(name string, g grid, splits func(grid) bool) error {
	all, err := e.grids(name)
	if err != nil {
		return err
	}
	for _, o := range all {
		if (o.head != g.head || o.left != g.left) && splits(o) {
			return bad("The sheet has another table, with heads at ", cellAt(o.left, o.head), ", that this would split. Write with set in empty cells beside or below, or make a new sheet.")
		}
	}
	return nil
}
