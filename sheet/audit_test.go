// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package sheet

import (
	"context"
	"strings"
	"testing"

	spreadsheets "github.com/agilira/go-spreadsheets"
)

// sheetOf is a workbook with those rows from A1: a formula begins with =.
func sheetOf(t *testing.T, rows ...[]any) *spreadsheets.File {
	t.Helper()
	f := spreadsheets.NewFile()
	for r, row := range rows {
		for c, v := range row {
			cell := cellAt(c+1, r+1)
			var err error
			if s, ok := v.(string); ok && strings.HasPrefix(s, "=") {
				err = f.SetCellFormula("Sheet1", cell, s[1:])
			} else if v != nil {
				err = f.SetCellValue("Sheet1", cell, v)
			}
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	return f
}

func refused(t *testing.T, data []byte, want string, c Change) {
	t.Helper()
	if _, _, _, err := Edit(context.Background(), data, []Change{c}); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("%s %s: %v, want %q", c.Do, c.Name, err, want)
	}
}

// Rows of data that look like totals, and totals that do not.
func TestWhereATableEnds(t *testing.T) {
	clients := sheetOf(t, []any{"Client", "Net"}, []any{"Rossi", 10}, []any{"Total Energies", 20}, []any{"Bianchi", 30})
	out := edited(t, bytesOf(t, clients), Change{Do: "add_column", Name: "Tax", Column: "Net", Each: cellSaid(t, `"={Net}*0.2"`)}, Change{Do: "add_rows", Values: rowsOf(t, `[["Verdi", 5]]`)})
	wantCells(t, out, "Sheet1", map[string]string{"C2": "2", "C3": "4", "C4": "6", "A5": "Verdi", "C5": "1"})

	last := sheetOf(t, []any{"Client", "Net"}, []any{"Rossi", 10}, []any{"Total Energies", 20})
	refused(t, bytesOf(t, last), "may be a total", Change{Do: "add_rows", Values: rowsOf(t, `[["Verdi", 5]]`)})

	moving := sheetOf(t, []any{"Month", "Sales", "Mean"}, []any{"Jan", 10}, []any{"Feb", 20}, []any{"Mar", 30, "=AVERAGE(B2:B3)"}, []any{"Apr", 40, "=AVERAGE(B3:B4)"})
	out = edited(t, bytesOf(t, moving), Change{Do: "add_rows", Values: rowsOf(t, `[["May", 50]]`)})
	wantCells(t, out, "Sheet1", map[string]string{"A6": "May", "C4": "15", "C5": "25"})

	many := sheetOf(t, []any{"Item", "Net"}, []any{"a", 10}, []any{"b", 20}, []any{"Taxable", "=SUM(B2:B3)"}, []any{"Tax", "=B4*0.2"}, []any{"To pay", "=B4+B5"})
	out = edited(t, bytesOf(t, many), Change{Do: "add_rows", Values: rowsOf(t, `[["c", 70]]`)})
	wantCells(t, out, "Sheet1", map[string]string{"A4": "c", "B5": "100", "B7": "120"})
}

func TestWhichTable(t *testing.T) {
	years := sheetOf(t, []any{"Item", 2024, 2025}, []any{"a", 1, 2}, []any{"b", 3, 4})
	out := edited(t, bytesOf(t, years), Change{Do: "add_rows", Values: rowsOf(t, `[["c", 5, 6]]`)})
	wantCells(t, out, "Sheet1", map[string]string{"A4": "c", "C4": "6"})

	beside := bytesOf(t, sheetOf(t, []any{"A", "B", nil, "C", "D"}, []any{"a", 1, nil, "c", 2}, []any{"b", 1, nil, "d", 2}, []any{nil, nil, nil, "e", 2}))
	refused(t, beside, "more than one table", Change{Do: "add_rows", Values: rowsOf(t, `[["x", 5]]`)})
	refused(t, beside, "would split", Change{Do: "add_rows", Cell: "A1", Values: rowsOf(t, `[["x", 5]]`)})
	wantCells(t, edited(t, beside, Change{Do: "add_rows", Cell: "D1", Values: rowsOf(t, `[["f", 5]]`)}), "Sheet1", map[string]string{"D5": "f", "E5": "5", "A5": ""})

	below := bytesOf(t, sheetOf(t, []any{"A", "B"}, []any{"a", 1}, nil, []any{"C", "D"}, []any{"c", 2}))
	refused(t, below, "would split", Change{Do: "add_column", Cell: "A1", Name: "X", Column: "A", Each: cellSaid(t, `1`)})
	wantCells(t, edited(t, below, Change{Do: "add_column", Cell: "A4", Name: "X", Column: "D", Each: cellSaid(t, `1`)}), "Sheet1", map[string]string{"C5": "1", "C2": ""})

	above := bytesOf(t, sheetOf(t, []any{"Client", "Rossi srl"}, []any{"Item", "Net", "Tax"}, []any{"a", 1, 2}))
	refused(t, above, "wider than the heads", Change{Do: "add_rows", Values: rowsOf(t, `[["b", 5]]`)})
	wantCells(t, edited(t, above, Change{Do: "add_rows", Cell: "A2", Values: rowsOf(t, `[["b", 5, 1]]`)}), "Sheet1", map[string]string{"A4": "b"})
}

// A table that Excel knows as one, with its row of totals.
func TestExcelTable(t *testing.T) {
	f := sheetOf(t, []any{"Item", "Qty", "Tot"}, []any{"Totò", 1, 10}, []any{"b", 2, 20})
	if err := f.AddTable("Sheet1", &spreadsheets.Table{Range: "A1:C3", Name: "V"}); err != nil {
		t.Fatal(err)
	}
	if err := f.SetCellFormula("Sheet1", "H1", "SUM(V[Net])+SUM(V[Tot])"); err != nil {
		t.Fatal(err)
	}
	data := bytesOf(t, f)
	out := edited(t, data, Change{Do: "add_column", Name: "Net", Column: "Tot", Each: cellSaid(t, `"={Tot}/2"`)}, Change{Do: "add_rows", Values: rowsOf(t, `[["c", 3, 30]]`)}, Change{Do: "add_column", Name: "New", Column: "Item", Each: cellSaid(t, `1`)})
	wantCells(t, out, "Sheet1", map[string]string{"B4": "1", "E4": "15", "I1": "90"})
	if said := Parts(out); !strings.Contains(said, "V (Sheet1!A1:E4)") {
		t.Error(said)
	}
}

func TestCirclesRefused(t *testing.T) {
	for name, rows := range map[string]string{"itself": `[[1, 2, "=B2*C2"]]`, "by another": `[["=B2", "=A2", 1]]`} {
		_, _, err := Make(context.Background(), []Table{{Name: "S", Columns: []Column{{Name: "A"}, {Name: "B"}, {Name: "C"}}, Rows: rowsOf(t, rows)}})
		if err == nil || !strings.Contains(err.Error(), "need their own result") {
			t.Errorf("%s: %v", name, err)
		}
	}
	data := bytesOf(t, sheetOf(t, []any{"Item", "Net"}, []any{"a", 1}, []any{"b", 2}))
	refused(t, data, "need their own result", Change{Do: "set", Cell: "B4", Values: rowsOf(t, `[["=SUM(B2:B4)"]]`)})
	had := bytesOf(t, sheetOf(t, []any{"Item", "=B1+1"}))
	if _, _, _, err := Edit(context.Background(), had, []Change{{Do: "set", Cell: "A2", Values: rowsOf(t, `[["x"]]`)}}); err != nil {
		t.Errorf("a file that had one: %v", err)
	}
}

// What a person sees: no ###, no number rounded unsaid, no text cut.
func TestSeenWhole(t *testing.T) {
	data, _, err := Make(context.Background(), []Table{{
		Name:    "S",
		Columns: []Column{{Name: "Y", Format: "euro"}, {Name: "Z", Format: "euro", Formula: "=A{row}*1200"}, {Name: "Rate", Format: "percent"}, {Name: "Kg", Format: "number"}, {Name: "Post"}, {Name: "Units"}},
		Rows:    rowsOf(t, `[[540000, null, "3.75%", 1.5, "`+strings.Repeat("words ", 40)+`", "1200"], [360000, null, 0.031, 2, "x", "300.50"]]`),
		Totals:  rowsOf(t, `[["=SUM(A{first}:A{last})", null, null, null, null, "=SUM(F{first}:F{last})"]]`),
	}})
	if err != nil {
		t.Fatal(err)
	}
	f, err := open(data)
	if err != nil {
		t.Fatal(err)
	}
	for cell, want := range map[string]string{"C2": "3.75%", "D2": "1.5", "D3": "2.0", "B2": "648,000,000.00 €", "F4": "1,500.50"} {
		if got, _ := f.GetCellValue("S", cell); got != want {
			t.Errorf("%s: %q, want %q", cell, got, want)
		}
	}
	if w, _ := f.GetColWidth("S", "B"); w < 18 {
		t.Errorf("B is %v wide", w)
	}
	textSeen(t, f)
}

func textSeen(t *testing.T, f *spreadsheets.File) {
	t.Helper()
	id, _ := f.GetCellStyle("S", "E2")
	s, err := f.GetStyle(id)
	if h, _ := f.GetRowHeight("S", 2); err != nil || !s.Alignment.WrapText || h < 60 {
		t.Errorf("the text: %v high, %+v %v", h, s.Alignment, err)
	}
	if h, _ := f.GetRowHeight("S", 3); h != rowHeight {
		t.Errorf("row 3 is %v high", h)
	}
}

func TestMadeFrom(t *testing.T) {
	columns := []Column{{}, {Format: "euro"}, {Format: "euro"}, {Format: "number"}, {Format: "date"}, {Format: "date"}, {Format: "percent"}}
	for formula, want := range map[string]string{
		"=B2*D2": "euro", "=B2/D2": "euro", "=IF(B2>100,1,0)": "", "=IF(D2>0,B2/D2,0)": "euro", "=ROUND(B2*2,0)": "number", "=E2+30": "date", "=F2-E2": "number", "=(B2-C2)/B2": "percent",
		"=(B2-C2)/B2*100": "decimal", "=B2/SUM(B$2:B$9)": "percent", "=B2/C2": "decimal", "=D2*2": "number", "=A2&\"x\"": "", "=B{row}*(1-G{row})": "euro", "=YEAR(E2)": "", "=Z2*2": "",
	} {
		if got := madeFrom(formula, columns); got != want {
			t.Errorf("%s: %q, want %q", formula, got, want)
		}
	}
	counted := Table{Columns: []Column{{Name: "Year"}}, Rows: rowsOf(t, `[[2024], [2025]]`), Totals: rowsOf(t, `[["=COUNT(A{first}:A{last})"]]`)}
	if got := counted.shown()[0].Format; got != "" {
		t.Errorf("a year counted: %q", got)
	}
}

func TestAddedColumnIsShown(t *testing.T) {
	out := edited(t, made(t), Change{Do: "add_column", Name: "Tax", Column: "Total", Each: cellSaid(t, `"={Total}*0.22"`), Sum: true}, Change{Do: "add_column", Name: "Share", Column: "Tax", Each: cellSaid(t, `0.115`), Format: "percent"})
	f, err := open(out)
	if err != nil {
		t.Fatal(err)
	}
	e := &editor{f: f}
	if tax, total := e.codeAt("Budget", "E2"), e.codeAt("Budget", "D2"); tax != total {
		t.Errorf("tax as %q, total as %q", tax, total)
	}
	if got := e.codeAt("Budget", "F2"); got != "0.0%" {
		t.Errorf("share as %q", got)
	}
}

func TestLackingRefused(t *testing.T) {
	_, _, err := Make(context.Background(), []Table{{Name: "S", Columns: []Column{{Name: "A"}, {Name: "Change"}}, Rows: rowsOf(t, `[[1], [2]]`), Totals: rowsOf(t, `[[null, "=SUM(B{first}:B{last})"]]`)}})
	if err == nil || !strings.Contains(err.Error(), "no values") {
		t.Error(err)
	}
	_, _, err = Make(context.Background(), []Table{{Name: "S", Columns: []Column{{Name: "A"}, {Name: "Break", Format: "text"}}, Rows: rowsOf(t, `[[1, "1:00"], [2, "0:30"]]`), Totals: rowsOf(t, `[[null, "=SUM(B{first}:B{last})"]]`)}})
	if err == nil || !strings.Contains(err.Error(), "is of texts") {
		t.Error(err)
	}
}

// What a model leaves behind, and what a person sees of it.
func TestTidy(t *testing.T) {
	data, _, err := Make(context.Background(), []Table{{Name: "S",
		Columns: []Column{{Name: "Client"}, {Name: "Net", Format: "euro"}, {Name: "State", Formula: `=IF(B{row}>15,"Late","Paid")`}},
		Rows:    rowsOf(t, `[["a", 10, null], ["b", 20, null], ["Totale", "=SUM(B2:B3)", ""], [null, null, null]]`)}})
	if err != nil {
		t.Fatal(err)
	}
	f, err := open(data)
	if err != nil {
		t.Fatal(err)
	}
	for cell, want := range map[string][2]any{"B4": {true, "right"}, "B3": {false, "right"}, "C2": {false, "left"}, "C1": {false, "left"}} {
		id, _ := f.GetCellStyle("S", cell)
		s, err := f.GetStyle(id)
		if err != nil || s.Font.Bold != want[0] || s.Alignment.Horizontal != want[1] {
			t.Errorf("%s: %+v %+v %v", cell, s.Font, s.Alignment, err)
		}
	}
	if id, _ := f.GetCellStyle("S", "A5"); id != 0 {
		t.Error("an empty row was kept")
	}
	if got := cellOf(t, data, "S", "B4"); got != "30" {
		t.Errorf("the total: %s", got)
	}
}

func TestFormatHidesNothing(t *testing.T) {
	out := edited(t, bytesOf(t, sheetOf(t, []any{"Rate", "Kg"}, []any{0.0315, 1.5}, []any{0.03, 2})), Change{Do: "format", Range: "A2:A3", Style: &Look{Format: "percent"}}, Change{Do: "format", Range: "B2:B3", Style: &Look{Format: "number"}})
	wantCells(t, out, "Sheet1", map[string]string{"A2": "0.0315"})
	f, _ := open(out)
	for cell, want := range map[string]string{"A2": "3.15%", "A3": "3.00%", "B3": "2.0"} {
		if got, _ := f.GetCellValue("Sheet1", cell); got != want {
			t.Errorf("%s: %s", cell, got)
		}
	}
}

// A model that says no format at all: the heads and the results do.
func TestShownByHeadsAndResults(t *testing.T) {
	data, _, err := Make(context.Background(), []Table{{Name: "S",
		Columns: []Column{{Name: "Loan (€)"}, {Name: "Rate"}, {Name: "Monthly (€)", Formula: "=-PMT(B{row}/12,240,A{row})"}, {Name: "Index", Formula: "=PMT(B{row}/12,240,A{row})"}, {Name: "Break"}, {Name: "Ratio"}},
		Rows:    rowsOf(t, `[[150000, 0.0315, null, null, "1:00", "2:1"], [150000, 0.0345, null, null, "23:30", "1:1"]]`),
		Totals:  rowsOf(t, `[[null, null, null, null, "=SUM(E{first}:E{last})"]]`)}})
	if err != nil {
		t.Fatal(err)
	}
	f, err := open(data)
	if err != nil {
		t.Fatal(err)
	}
	for cell, want := range map[string]string{"A2": "150,000.00 €", "B2": "0.0315", "C2": "843.20 €", "D2": "-843.20", "E2": "1:00", "E4": "24:30", "F2": "2:1"} {
		if got, _ := f.GetCellValue("S", cell); got != want {
			t.Errorf("%s: %q, want %q", cell, got, want)
		}
	}
}

func TestSharesAndBlankRows(t *testing.T) {
	data, _, err := Make(context.Background(), []Table{{Name: "S",
		Columns: []Column{{Name: "Views", Format: "number"}, {Name: "Clicks", Format: "number"}, {Name: "CTR", Formula: "=B{row}/A{row}"}, {Name: "Per click", Formula: "=A{row}/B{row}"}, {Name: "Kg", Format: "decimal"}, {Name: "Each", Formula: "=E{row}/B{row}"}},
		Rows:    rowsOf(t, `[[1000, 50, null, null, 1.5], [2000, 40, null, null, 2]]`)},
		{Name: "To fill in", Blank: true, Columns: []Column{{Name: "Item", Format: "text"}, {Name: "Cost", Format: "euro"}, {Name: "Left", Format: "euro", Formula: "=B{row}*2"}}, Totals: rowsOf(t, `[["Total", "=SUM(B{first}:B{last})"]]`)}})
	if err != nil {
		t.Fatal(err)
	}
	f, err := open(data)
	if err != nil {
		t.Fatal(err)
	}
	for cell, want := range map[string]string{"C2": "5.0%", "C3": "2.0%", "D2": "20.00", "F2": "0.03"} {
		if got, _ := f.GetCellValue("S", cell); got != want {
			t.Errorf("%s: %q, want %q", cell, got, want)
		}
	}
	blankSeen(t, f)
}

func blankSeen(t *testing.T, f *spreadsheets.File) {
	t.Helper()
	if got, _ := f.GetCellFormula("To fill in", "B22"); got != "SUM(B2:B21)" {
		t.Errorf("the total: %q", got)
	}
	if got, _ := f.GetCellFormula("To fill in", "C21"); got == "" {
		t.Error("the last row has no formula")
	}
	if got, _ := f.GetCellValue("To fill in", "C5"); got != "" {
		t.Errorf("an empty row shows %q", got)
	}
	id, _ := f.GetCellStyle("To fill in", "A1")
	if s, err := f.GetStyle(id); err != nil || s.Alignment.Horizontal != "left" {
		t.Errorf("the head of an empty column: %+v %v", s.Alignment, err)
	}
}
