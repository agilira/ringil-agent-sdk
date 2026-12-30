// make_test.go: a workbook made and changed as the agent asks
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package sheet

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	spreadsheets "github.com/agilira/go-spreadsheets"
)

func rowsOf(t *testing.T, s string) [][]Cell {
	t.Helper()
	var out [][]Cell
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func cell(s string) Cell {
	raw := json.RawMessage(s)
	return &raw
}

func budget(t *testing.T) []Table {
	return []Table{{
		Name:    "Budget",
		Columns: []Column{{Name: "Item"}, {Name: "Quantity", Format: "number"}, {Name: "Price", Format: "euro"}, {Name: "Total", Format: "euro", Formula: "=B{row}*C{row}"}, {Name: "Day", Format: "date"}},
		Rows:    rowsOf(t, `[["Logo", 1, 1800, null, "2026-12-29"], ["Flyers", 250, 3.5], ["Ads", "4", "450"]]`),
		Totals:  rowsOf(t, `[["Net", null, null, "=SUM(D{first}:D{last})"], ["VAT", null, null, "=ROUND(D5*22%,2)"], ["Total", null, null, "=D{row-2}+D{row-1}"]]`),
	}}
}

func made(t *testing.T) []byte {
	t.Helper()
	out, r, err := Make(context.Background(), budget(t))
	if err != nil || r.String() != "" {
		t.Fatal(err, r)
	}
	return out
}

func at(t *testing.T, data []byte, sheet, cell string) (value, formula string) {
	t.Helper()
	f, err := open(data)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if value, err = f.GetCellValue(sheet, cell, spreadsheets.Options{RawCellValue: true}); err != nil {
		t.Fatal(err)
	}
	if formula, err = f.GetCellFormula(sheet, cell); err != nil {
		t.Fatal(err)
	}
	return value, formula
}

func wantCells(t *testing.T, data []byte, sheet string, want map[string]string) {
	t.Helper()
	for cell, v := range want {
		if got, _ := at(t, data, sheet, cell); got != v {
			t.Errorf("%s = %q, want %q", cell, got, v)
		}
	}
}

func TestMake(t *testing.T) {
	data := made(t)
	wantCells(t, data, "Budget", map[string]string{"A1": "Item", "D2": "1800", "D3": "875", "B4": "4", "D4": "1800", "D5": "4475", "D6": "984.5", "D7": "5459.5", "E2": "46385"})
	f, err := open(data)
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := f.GetCellValue("Budget", "E2"); v != "2026-12-29" {
		t.Errorf("the day is shown %q", v)
	}
	if v, _ := f.GetCellValue("Budget", "D7"); v != "5,459.50 €" {
		t.Errorf("the total is shown %q", v)
	}
}

func TestMakeRefuses(t *testing.T) {
	for name, change := range map[string]func(*Table){
		"a number as a country writes it": func(x *Table) { x.Rows[0][2] = cell(`"1.800,00"`) },
		"more values than columns":        func(x *Table) { x.Rows[0] = append(x.Rows[0], cell("1")) },
		"arguments apart by ;":            func(x *Table) { x.Totals[0][3] = cell(`"=SUM(D2;D3)"`) },
		"a parenthesis left open":         func(x *Table) { x.Totals[0][3] = cell(`"=SUM(D2:D3"`) },
		"many cells from one formula":     func(x *Table) { x.Totals[0][3] = cell(`"=SORT(D2:D3)"`) },
		"a thing in a cell":               func(x *Table) { x.Rows[0][1] = cell(`{"v":1}`) },
		"a day there is not":              func(x *Table) { x.Rows[0][4] = cell(`"2026-02-30"`) },
		"no name":                         func(x *Table) { x.Name = " " },
		"a name Excel refuses":            func(x *Table) { x.Name = "a/b" },
		"no columns":                      func(x *Table) { x.Columns = nil },
	} {
		tables := budget(t)
		change(&tables[0])
		if out, _, err := Make(context.Background(), tables); err == nil || out != nil {
			t.Errorf("%s: made", name)
		}
	}
	if _, _, err := Make(context.Background(), append(budget(t), budget(t)...)); err == nil {
		t.Error("two sheets of a name")
	}
}

func TestEditAddsARowToTheTable(t *testing.T) {
	out, r, _, err := Edit(context.Background(), made(t), []Change{
		{Do: "set", Cell: "b4", Values: rowsOf(t, `[[6]]`)},
		{Do: "insert_rows", Row: 5, Values: rowsOf(t, `[["Influencer", 3, 700, "=B{row}*C{row}"]]`)},
	})
	if err != nil || r.String() != "" {
		t.Fatal(err, r)
	}
	wantCells(t, out, "Budget", map[string]string{"A5": "Influencer", "D5": "2100", "D6": "7475", "D7": "1644.5", "D8": "9119.5", "E5": ""})
	if _, f := at(t, out, "Budget", "D6"); f != "SUM(D2:D5)" {
		t.Errorf("the total is =%s", f)
	}
	if _, _, notes, err := Edit(context.Background(), out, []Change{{Do: "insert_rows", Row: 6, Values: rowsOf(t, `[["Print", 1, 1, null]]`)}}); err != nil || len(notes) != 1 || !strings.Contains(notes[0], "D6 =B6*C6") {
		t.Errorf("notes %q", notes)
	}
	f, err := open(out)
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := f.GetCellValue("Budget", "C5"); v != "700.00 €" {
		t.Errorf("the new price is shown %q", v)
	}
}

func TestEditRightBelowTheHeads(t *testing.T) {
	out, _, _, err := Edit(context.Background(), made(t), []Change{{Do: "insert_rows", Row: 2, Values: rowsOf(t, `[["First", 1, 100]]`)}})
	if err != nil {
		t.Fatal(err)
	}
	wantCells(t, out, "Budget", map[string]string{"D2": "100", "D6": "4575"})
	f, _ := open(out)
	id, _ := f.GetCellStyle("Budget", "A2")
	if s, _ := f.GetStyle(id); s.Font != nil && s.Font.Bold {
		t.Error("the row looks as the heads")
	}
}

// Sheets, columns, rows and looks in one call.
func TestEditTheRest(t *testing.T) {
	yes := true
	extra := budget(t)[0]
	out, r, _, err := Edit(context.Background(), made(t), []Change{
		{Do: "add_sheet", Sheet: "Notes", Columns: extra.Columns[:2], Rows: rowsOf(t, `[["x", 1]]`)},
		{Do: "set", Sheet: "notes", Cell: "C1", Values: rowsOf(t, `[["=Budget!D7"]]`)},
		{Do: "rename_sheet", Sheet: "Notes", Name: "Other"},
		{Do: "delete_rows", Sheet: "Budget", Row: 3},
		{Do: "insert_columns", Sheet: "Budget", Column: "a"},
		{Do: "delete_columns", Sheet: "Budget", Column: "A"},
		{Do: "set", Sheet: "Budget", Cell: "A2", Values: rowsOf(t, `[["", null, "10%"]]`)},
		{Do: "format", Sheet: "Budget", Range: "A1:B1", Style: &Look{Background: "#1F3864", Color: "#FFFFFF", Italic: &yes, Width: 30}},
	})
	if err != nil || r.String() != "" {
		t.Fatal(err, r)
	}
	wantCells(t, out, "Budget", map[string]string{"A2": "", "B2": "1", "C2": "0.1", "D4": "1800.1"})
	wantCells(t, out, "Other", map[string]string{"C1": "2196.12"})
	f, _ := open(out)
	id, _ := f.GetCellStyle("Budget", "B1")
	s, err := f.GetStyle(id)
	if err != nil || !s.Font.Italic || s.Fill.Color[0] != "1F3864" || s.Alignment.Horizontal != "right" {
		t.Errorf("the look: %+v %v", s, err)
	}
}

func TestEditLeavesASheet(t *testing.T) {
	gone := []Change{{Do: "delete_sheet"}}
	if _, _, _, err := Edit(context.Background(), made(t), gone); err == nil {
		t.Error("the only sheet taken out")
	}
	two := append(budget(t), budget(t)...)
	two[1].Name = "Second"
	data, _, err := Make(context.Background(), two)
	if err != nil {
		t.Fatal(err)
	}
	if data, _, _, err = Edit(context.Background(), data, gone); err != nil {
		t.Fatal(err)
	}
	wantCells(t, data, "Second", map[string]string{"D7": "5459.5"})
}

func TestEditRefusesAllOrNone(t *testing.T) {
	f, err := open(made(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.MergeCell("Budget", "A5", "C5"); err != nil {
		t.Fatal(err)
	}
	data := bytesOf(t, f)
	one := rowsOf(t, `[[1]]`)
	for want, c := range map[string]Change{
		"no sheet":        {Do: "set", Sheet: "Costs", Cell: "A1", Values: one},
		"Write in A5":     {Do: "set", Cell: "B5", Values: one},
		"needs cell":      {Do: "set", Values: one},
		"needs values":    {Do: "insert_rows", Row: 2},
		"needs row":       {Do: "delete_rows"},
		"needs column":    {Do: "delete_columns"},
		"needs range":     {Do: "format", Range: "A1"},
		"not a color":     {Do: "format", Range: "A1", Style: &Look{Color: "red"}},
		"already":         {Do: "add_sheet", Sheet: "budget", Columns: []Column{{Name: "a"}}},
		"in braces":       {Do: "set", Cell: "A1", Values: rowsOf(t, `[["=SUM(D{first}:D9)"]]`)},
		"has ;":           {Do: "set", Cell: "A1", Values: rowsOf(t, `[["=SOMMA(A1;A2)"]]`)},
		"Unknown change":  {Do: "sort"},
		"no other sheet ": {Do: "rename_sheet", Name: "a:b"},
	} {
		out, _, _, err := Edit(context.Background(), data, []Change{{Do: "set", Cell: "A9", Values: one}, c})
		if err == nil || out != nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "Change 2 of 2") {
			t.Errorf("%s: %v", want, err)
		}
	}
	if _, _, _, err := Edit(context.Background(), []byte("no"), []Change{{Do: "set", Cell: "A1", Values: one}}); err == nil {
		t.Error("a file that is no workbook")
	}
}

// Excel shows #NAME? for a newer function written without its mark.
func TestMarked(t *testing.T) {
	for in, want := range map[string]string{
		`IFS(A1>1,CONCAT("IFS(",B1))`:    `_xlfn.IFS(A1>1,_xlfn.CONCAT("IFS(",B1))`,
		`_xlfn.XLOOKUP(1,A:A,B:B)`:       `_xlfn.XLOOKUP(1,A:A,B:B)`,
		`COUNTIFS(A:A,1)+STDEV.S(B1:B9)`: `COUNTIFS(A:A,1)+_xlfn.STDEV.S(B1:B9)`,
		`IFS(IFS(1,2),3)`:                `_xlfn.IFS(_xlfn.IFS(1,2),3)`,
	} {
		if got := marked(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
	out, r, _, err := Edit(context.Background(), made(t), []Change{{Do: "set", Cell: "G1", Values: rowsOf(t, `[["=MAXIFS(D2:D4,B2:B4,\">1\")"]]`)}})
	if err != nil || r.String() != "" {
		t.Fatal(err, r)
	}
	wantCells(t, out, "Budget", map[string]string{"G1": "1800"})
}

func TestParts(t *testing.T) {
	if got := Parts(made(t)); got != "" {
		t.Errorf("a plain workbook: %q", got)
	}
	f, err := open(made(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, err := range []error{
		f.AddTable("Budget", &spreadsheets.Table{Range: "A1:E4", Name: "Costs"}),
		f.MergeCell("Budget", "G1", "H2"),
		f.AddChart("Budget", "J1", &spreadsheets.Chart{Type: spreadsheets.Col, Series: []spreadsheets.ChartSeries{{Values: "Budget!$D$2:$D$4"}}}),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	out, _, _, err := Edit(context.Background(), bytesOf(t, f), []Change{{Do: "insert_rows", Row: 5, Values: rowsOf(t, `[["Ads", 1, 2]]`)}})
	if err != nil {
		t.Fatal(err)
	}
	got := Parts(out)
	for _, want := range []string{"Costs (Budget!A1:E5)", "Budget!G1:H2", "Budget!$D$2:$D$5"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %s in %q", want, got)
		}
	}
	if Parts([]byte("no")) != "" {
		t.Error("a file that is no workbook")
	}
}

// The look of every sheet made here: airy rows, a day at the left.
func TestMakeLook(t *testing.T) {
	data, _, err := Make(context.Background(), []Table{{Name: "Plan", Columns: []Column{{Name: "Day", Format: "date"}, {Name: "What"}, {Name: "Clicks"}}, Rows: rowsOf(t, `[["2026-01-08", "Reel", 12]]`)}})
	if err != nil {
		t.Fatal(err)
	}
	f, err := open(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []int{1, 2, 40} {
		if h, err := f.GetRowHeight("Plan", row); err != nil || h != rowHeight {
			t.Errorf("row %d: %v %v", row, h, err)
		}
	}
	for cell, want := range map[string]string{"A2": "left", "B2": "left", "C1": "right", "C2": "right"} {
		if a := alignment(t, f, cell); a.Vertical != "center" || a.Horizontal != want {
			t.Errorf("%s: %+v", cell, a)
		}
	}
}

func alignment(t *testing.T, f *spreadsheets.File, cell string) spreadsheets.Alignment {
	t.Helper()
	id, _ := f.GetCellStyle("Plan", cell)
	s, err := f.GetStyle(id)
	if err != nil || s.Alignment == nil {
		t.Fatal(cell, err)
	}
	return *s.Alignment
}

func TestMakeIsFilled(t *testing.T) {
	columns := []Column{{Name: "Q", Format: "number"}, {Name: "T", Format: "number"}}
	for name, c := range map[string]struct {
		t  Table
		ok bool
	}{
		"empty":           {Table{Rows: rowsOf(t, `[[null, ""], []]`)}, false},
		"no rows":         {Table{}, false},
		"to fill in":      {Table{Blank: true, Rows: rowsOf(t, `[[], []]`)}, true},
		"first row alone": {Table{Rows: rowsOf(t, `[[1, "=A2*2"], [2, null]]`)}, false},
		"each row":        {Table{Rows: rowsOf(t, `[[1, "=A2*2"], [2, "=A3*2"]]`)}, true},
		"one row":         {Table{Rows: rowsOf(t, `[[1, "=A2*2"]]`)}, true},
	} {
		c.t.Name, c.t.Columns = "S", columns
		if _, _, err := Make(context.Background(), []Table{c.t}); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A model that says no format still makes a table to look at.
func TestShown(t *testing.T) {
	in := Table{
		Columns: []Column{{Name: "Year"}, {Name: "Quantity"}, {Name: "Price"}, {Name: "Total", Formula: "=B{row}*C{row}"}, {Name: "Budget", Format: "euro"}, {Name: "Clicks", Formula: "=E{row}/B{row}"},
			{Name: "Discount", Format: "percent"}, {Name: "Words", Formula: `=A{row}&" x"`}, {Name: "Left", Formula: "=E{row}*(1-G{row})"}, {Name: "Place"}, {Name: "Share", Formula: "=E{row}/E{row}"}, {Name: "Said", Format: "general"}},
		Rows:   rowsOf(t, `[[2026, 1200, 1.5, null, 100, null, 0.1, null, null, 45.46427, null, 1.5], [2027, 3, 2, null, 50, null, 0.05, null, null, 9.19, null, 2]]`),
		Totals: rowsOf(t, `[["Total", "=SUM(B{first}:B{last})"]]`),
	}
	want := []string{"", "number", "decimal", "decimal", "euro", "euro", "0%", "", "euro", "", "percent", "general"}
	for i, c := range in.shown() {
		if c.Format != want[i] {
			t.Errorf("%s: %q, want %q", c.Name, c.Format, want[i])
		}
	}
	if in.Columns[1].Format != "" {
		t.Error("the table given was changed")
	}
}
