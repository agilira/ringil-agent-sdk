// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package sheet

import (
	"context"
	"strconv"
	"strings"
	"testing"

	spreadsheets "github.com/agilira/go-spreadsheets"
)

// What files made by people have, found with some hundreds of them (30/12).

// A row put in through a merged cell leaves what is written in it: a note
// beside a table, merged down its side, was emptied.
func TestRowThroughAMergedCell(t *testing.T) {
	f := madeSheet(t, Table{Columns: []Column{{Name: "Item"}, {Name: "Cost"}}, Rows: rowsOf(t, `[["a",1],["b",2],["c",3]]`)})
	_ = f.SetCellValue("S", "D1", "Read this first")
	_ = f.SetCellFormula("S", "F1", "SUM(B2:B4)")
	_ = f.MergeCell("S", "D1", "D4")
	_ = f.MergeCell("S", "F1", "F4")
	g, err := open(edited(t, bytesOf(t, f), Change{Do: "insert_rows", Row: 3, Values: rowsOf(t, `[["x",9]]`)}))
	if err != nil {
		t.Fatal(err)
	}
	shows(t, g, map[string]string{"A3": "x", "D1": "Read this first", "F1": "15", "A4": "b"})
}

// Nothing of the row beside stays in the new one, however far it is.
func TestNewRowIsEmptyFarAway(t *testing.T) {
	f := madeSheet(t, Table{Columns: []Column{{Name: "Item"}, {Name: "Cost"}}, Rows: rowsOf(t, `[["a",1],["b",2]]`)})
	_ = f.SetCellValue("S", "HH2", "far away")
	_ = f.SetCellValue("S", "HH3", "here too")
	g, err := open(edited(t, bytesOf(t, f), Change{Do: "insert_rows", Row: 3, Values: rowsOf(t, `[["x",9]]`)}))
	if err != nil {
		t.Fatal(err)
	}
	shows(t, g, map[string]string{"A3": "x", "HH2": "far away", "HH3": "", "HH4": "here too"})
}

// The one table Excel knows of is the table meant, whatever looks like heads
// above it.
func TestExcelsOwnTableIsTheOneMeant(t *testing.T) {
	long := strings.Repeat("Write here what the project is about. ", 20)
	f := sheetOf(t, []any{long, "Client"}, []any{"Start", 1}, nil, []any{"Task", "Days"}, []any{"a", 1}, []any{"b", 2})
	refused(t, bytesOf(t, f), "more than one table", Change{Do: "add_rows", Values: rowsOf(t, `[["c", 3]]`)})
	_, _, _, err := Edit(context.Background(), bytesOf(t, f), []Change{{Do: "add_rows", Values: rowsOf(t, `[["c", 3]]`)}})
	if err == nil || len(err.Error()) > 400 {
		t.Errorf("the heads are said whole: %v", err)
	}
	if err := f.AddTable("Sheet1", &spreadsheets.Table{Range: "A4:B6", Name: "Tasks"}); err != nil {
		t.Fatal(err)
	}
	out := edited(t, bytesOf(t, f), Change{Do: "add_rows", Values: rowsOf(t, `[["c", 3]]`)})
	wantCells(t, out, "Sheet1", map[string]string{"A7": "c", "B7": "3", "A3": ""})
}

// A column that was enough for what it had stays as wide: its letters may be
// narrow ones. One given something longer has room for it.
func TestWidthsStayWhenNothingIsLonger(t *testing.T) {
	f := madeSheet(t, Table{Columns: []Column{{Name: "Item"}, {Name: "Day", Format: "date"}, {Name: "Cost"}}, Rows: rowsOf(t, `[["Milestone one","2026-01-02",10],["b","2026-01-03",20]]`)})
	for col, w := range map[string]float64{"A": 13, "B": 10.4, "C": 2.7} {
		_ = f.SetColWidth("S", col, col, w)
	}
	data := bytesOf(t, f)
	widths := func(c Change) (out [3]float64) {
		g, err := open(edited(t, data, c))
		if err != nil {
			t.Fatal(err)
		}
		for i := range out {
			out[i], _ = g.GetColWidth("S", string(rune('A'+i)))
		}
		return out
	}
	if got := widths(Change{Do: "add_rows", Values: rowsOf(t, `[["Milestone two","2026-01-04",30]]`)}); got != [3]float64{13, 10.4, 2.7} {
		t.Errorf("nothing longer: %v", got)
	}
	if got := widths(Change{Do: "add_rows", Values: rowsOf(t, `[["Milestone number three","2026-01-04",30000]]`)}); got[0] < 22 || got[1] != 10.4 || got[2] < 5 {
		t.Errorf("longer: %v", got)
	}
	if got := widths(Change{Do: "format", Range: "B1:B3", Style: &Look{Width: 3}}); got[1] < 10 {
		t.Errorf("made too narrow: %v", got)
	}
}

// The days of a calendar are in columns all alike: 9 becomes 10 in one that
// is as wide as that of 31.
func TestWidthSeenToBesideIsEnough(t *testing.T) {
	f := madeSheet(t, Table{Columns: []Column{{Name: "Start"}, {Name: "x"}, {Name: "y"}}, Rows: rowsOf(t, `[[9,"=A2+1",31]]`)})
	_ = f.SetColWidth("S", "A", "C", 3.5)
	g, err := open(edited(t, bytesOf(t, f), Change{Do: "set", Cell: "A2", Values: rowsOf(t, `[[12]]`)}))
	if err != nil {
		t.Fatal(err)
	}
	if w, _ := g.GetColWidth("S", "A"); w != 3.5 {
		t.Errorf("widened to %v", w)
	}
}

// An invoice made to be filled in: Excel's table, ten empty rows, its total.
func invoice(t *testing.T, filled int) []byte {
	f := madeSheet(t, Table{Columns: []Column{{Name: "Item", Format: "text"}, {Name: "Amount", Format: "euro"}}, Blank: true})
	made, _ := f.GetTables("S")
	for _, tb := range made {
		_ = f.DeleteTable(tb.Name)
	}
	if err := f.AddTable("S", &spreadsheets.Table{Range: "A1:B6", Name: "Invoice"}); err != nil {
		t.Fatal(err)
	}
	for row := 2; row <= 6; row++ {
		for _, c := range []string{"A", "B"} {
			var v any
			if row-1 <= filled {
				v = map[string]any{"A": "x", "B": 10}[c]
			}
			_ = f.SetCellValue("S", c+strconv.Itoa(row), v)
		}
	}
	_ = f.SetCellValue("S", "A7", "Total")
	_ = f.SetCellFormula("S", "B7", "SUM(B2:B6)")
	return bytesOf(t, f)
}

func TestTableToFillInIsFilledFromTheTop(t *testing.T) {
	two := rowsOf(t, `[["Consulting",1200],["Site",850.5]]`)
	wantCells(t, edited(t, invoice(t, 0), Change{Do: "add_rows", Values: two}), "S", map[string]string{"A2": "Consulting", "A3": "Site", "A4": "", "A7": "Total"})
	wantCells(t, edited(t, invoice(t, 4), Change{Do: "add_rows", Values: two}), "S", map[string]string{"A6": "Consulting", "A7": "Site", "A8": "Total"})
	for filled, change := range map[int]Change{
		0: {Do: "insert_rows", Row: 7, Values: two}, 4: {Do: "add_rows", Values: two},
	} {
		g, err := open(edited(t, invoice(t, filled), change))
		if err != nil {
			t.Fatal(err)
		}
		last, sum := map[int]string{0: "B9", 4: "B8"}[filled], map[int]string{0: "2050.5", 4: "2090.5"}[filled]
		if got, _ := g.GetCellValue("S", last, spreadsheets.Options{RawCellValue: true}); got != sum {
			formula, _ := g.GetCellFormula("S", last)
			t.Errorf("%d filled: %s = %s, not %s", filled, formula, got, sum)
		}
	}
}

// The words of TEXT in a language stay old: the agent is told how to write them.
// A year changed in a real planner: the days, in words of one language, were
// said not to be calculated, and the model lost itself in looking for why.
func TestUnknownIsSaidToBeExcels(t *testing.T) {
	s := Report{Unknown: []string{`S!A1 =TEXT(B1,"ggg")`}}.String()
	for _, want := range []string{"S!A1", "Excel", "nothing else to do"} {
		if !strings.Contains(s, want) {
			t.Errorf("%q is not in %s", want, s)
		}
	}
	if s := (Report{Unknown: []string{"S!A1 =A1"}, circular: []string{"S!A1 =A1"}}).String(); strings.Contains(s, "nothing else to do") {
		t.Error(s) // nor can Excel
	}
}

func TestValueOverFormulaIsSaid(t *testing.T) {
	f := madeSheet(t, Table{Columns: []Column{{Name: "Item"}, {Name: "Cost"}}, Rows: rowsOf(t, `[["a",1],["b","=B2"]]`)})
	for given, want := range map[string]bool{`[[5]]`: true, `[["=B2*2"]]`: false} {
		_, _, notes, err := Edit(context.Background(), bytesOf(t, f), []Change{{Do: "set", Cell: "B3", Values: rowsOf(t, given)}})
		if err != nil || strings.Contains(strings.Join(notes, " "), "B3 =B2") != want {
			t.Errorf("%s: %v %v", given, notes, err)
		}
	}
}

func TestPivotTablesAreSaidToBeOld(t *testing.T) {
	f := madeSheet(t, Table{Columns: []Column{{Name: "Item"}, {Name: "Cost"}}, Rows: rowsOf(t, `[["a",1],["b",2]]`)})
	plain := bytesOf(t, f)
	if err := f.AddPivotTable(&spreadsheets.PivotTableOptions{DataRange: "S!A1:B3", PivotTableRange: "S!E1:F9", Rows: []spreadsheets.PivotTableField{{Data: "Item"}}, Data: []spreadsheets.PivotTableField{{Data: "Cost"}}}); err != nil {
		t.Fatal(err)
	}
	for data, want := range map[string]bool{string(plain): false, string(bytesOf(t, f)): true} {
		_, r, _, err := Edit(context.Background(), []byte(data), []Change{{Do: "set", Cell: "B2", Values: rowsOf(t, `[[5]]`)}})
		if err != nil || strings.Contains(r.String(), "pivot tables") != want {
			t.Errorf("%v %v: %s", want, err, r)
		}
	}
}

// A model that met a name in the formulas looked for its cell in the file's
// archive, at length (30/12).
func TestNamesAreSaidWithTheirCells(t *testing.T) {
	f := madeSheet(t, Table{Columns: []Column{{Name: "Item"}, {Name: "Cost"}}, Rows: rowsOf(t, `[["a",1]]`)})
	for name, at := range map[string]string{"Year": "S!$B$2", "_xlnm.Print_Area": "S!$A$1:$B$2", "Gone": "#REF!"} {
		if err := f.SetDefinedName(&spreadsheets.DefinedName{Name: name, RefersTo: at}); err != nil {
			t.Fatal(err)
		}
	}
	said := Parts(bytesOf(t, f))
	if !strings.Contains(said, "Year = S!$B$2") || strings.Contains(said, "Print_Area") || strings.Contains(said, "Gone") {
		t.Error(said)
	}
}

// A model wrote the year of a real planner as "2027": a text there is left
// out of every sum (30/12).
func TestNumberStaysOneWhenWrittenAsText(t *testing.T) {
	f := spreadsheets.NewFile()
	for cell, v := range map[string]any{"A1": 2023, "A2": "2023", "A4": 2023, "A5": 2023} {
		if err := f.SetCellValue("Sheet1", cell, v); err != nil {
			t.Fatal(err)
		}
	}
	out, _, _, err := Edit(context.Background(), bytesOf(t, f), []Change{{Do: "set", Cell: "A1", Values: rowsOf(t, `[["2027"],["2027"],["2027"],["00127"],["May 2027"]]`)}})
	if err != nil {
		t.Fatal(err)
	}
	g, err := open(out)
	if err != nil {
		t.Fatal(err)
	}
	for cell, isText := range map[string]bool{"A1": false, "A2": true, "A3": true, "A4": true, "A5": true} {
		if kind, _ := g.GetCellType("Sheet1", cell); (kind == spreadsheets.CellTypeSharedString) != isText {
			t.Errorf("%s: kind %v", cell, kind)
		}
	}
	if _, _, _, err := Edit(context.Background(), bytesOf(t, f), []Change{{Do: "set", Cell: "A1", Values: rowsOf(t, `[["1.234"]]`)}}); err == nil {
		t.Error("1.234 is read in two ways")
	}
}
