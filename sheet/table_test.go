// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package sheet

import (
	"context"
	"strings"
	"testing"
	"time"

	spreadsheets "github.com/agilira/go-spreadsheets"
)

// report is a sheet as people make them: a title, an empty row, the heads,
// the data, an empty row and the totals.
func report(t *testing.T) []byte {
	t.Helper()
	f := spreadsheets.NewFile()
	days, _ := f.NewStyle(&spreadsheets.Style{NumFmt: 14})
	share, _ := f.NewStyle(&spreadsheets.Style{NumFmt: 9})
	for _, err := range []error{
		f.SetCellStr("Sheet1", "A1", "Rapporto"), f.MergeCell("Sheet1", "A1", "D1"),
		f.SetSheetRow("Sheet1", "A3", &[]string{"Data", "Prodotto", "Qta", "Prezzo", "Tot", "IVA"}),
		f.SetSheetRow("Sheet1", "A4", &[]any{46026, "P4", 4, 1.5, nil, 0.1}), f.SetCellFormula("Sheet1", "E4", "C4*D4"),
		f.SetSheetRow("Sheet1", "A5", &[]any{46027, "P5", 5, 2, nil, 0.1}), f.SetCellFormula("Sheet1", "E5", "C5*D5"),
		f.SetCellStr("Sheet1", "A7", "Totale"), f.SetCellFormula("Sheet1", "E7", "SUM(E4:E5)"),
		f.SetCellStyle("Sheet1", "A4", "A5", days), f.SetCellStyle("Sheet1", "F4", "F5", share),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	return bytesOf(t, f)
}

func edited(t *testing.T, data []byte, c ...Change) []byte {
	t.Helper()
	out, r, _, err := Edit(context.Background(), data, c)
	if err != nil || r.String() != "" {
		t.Fatal(err, r)
	}
	return out
}

func TestAddToATable(t *testing.T) {
	out := edited(t, report(t), Change{Do: "add_rows", Values: rowsOf(t, `[["2026-01-07", "P9", 9, 1.5, null, "10%"]]`)},
		Change{Do: "add_column", Name: "Sconto", Column: "Prezzo", Each: cellSaid(t, `"5%"`)},
		Change{Do: "add_column", Name: "Netto", Column: "IVA", Each: cellSaid(t, `"={Tot}*(1-{Sconto})"`), Sum: true, Style: &Look{Format: "euro"}},
		Change{Do: "add_column", Name: "Lordo", Column: "Netto", Each: cellSaid(t, `"=H4*(1+$G4)&\"{Tot} H4\""`)},
		Change{Do: "add_column", Name: "Codice", Column: "A", Values: rowsOf(t, `[["a"], ["={Prodotto}"], ["c"]]`)})
	wantCells(t, out, "Sheet1", map[string]string{
		"A6": "46029", "B3": "Codice", "B4": "a", "B5": "P5", "E3": "Prezzo", "F3": "Sconto", "F4": "0.05", "F6": "0.05", "G3": "Tot", "G6": "13.5", "H6": "0.1", "I3": "Netto", "I6": "12.825", "J6": "14.1075{Tot} H4", "A8": "Totale", "G8": "29.5", "I8": "28.025", "F8": "",
	})
	f, err := open(out)
	if err != nil {
		t.Fatal(err)
	}
	e := &editor{f: f}
	for cell, want := range map[string]valueKind{"A6": date, "F6": percent, "H6": percent, "I4": number, "F3": empty} {
		if got := e.kindAt("Sheet1", cell); got != want {
			t.Errorf("%s: %v", cell, got)
		}
	}
	for name, c := range map[string]Change{
		"no column": {Do: "add_column", Name: "X", Column: "Peso"}, "no name": {Do: "add_column"}, "not said where": {Do: "add_column", Name: "X"}, "a cell that moves": {Do: "add_column", Name: "X", Column: "Prezzo", Each: cellSaid(t, `"=E4*2"`)}, "too many": {Do: "add_rows", Values: rowsOf(t, `[[1,2,3,4,5,6,7]]`)},
		"two for two rows, three given": {Do: "add_column", Name: "X", Column: "IVA", Values: rowsOf(t, `[[1],[2],[3]]`)}, "an empty one inside": {Do: "insert_columns", Column: "D"},
		"no table": {Do: "add_rows", Cell: "A50", Values: rowsOf(t, `[[1]]`)},
	} {
		if _, _, _, err := Edit(context.Background(), report(t), []Change{c}); err == nil {
			t.Errorf("%s: made", name)
		}
	}
}

// The same in a sheet made here, and with no totals.
func TestAddToOurs(t *testing.T) {
	out := edited(t, made(t), Change{Do: "add_rows", Values: rowsOf(t, `[["Ads", 2, 100]]`)})
	f, _ := open(out)
	e := &editor{f: f, ctx: context.Background()}
	g, err := e.table("Budget", "")
	if err != nil || g.head != 1 || g.last != 5 {
		t.Errorf("%+v %v", g, err)
	}
}

// A day, an hour, a share, a long code: each what it is, or refused.
func TestValuesAreWhatTheySay(t *testing.T) {
	table := func(format, value string) (string, error) {
		data, _, err := Make(context.Background(), []Table{{Name: "S", Columns: []Column{{Name: "V", Format: format}, {Name: "B"}}, Rows: rowsOf(t, `[[`+value+`]]`)}})
		if err != nil {
			return "", err
		}
		return cellOf(t, data, "S", "A2"), nil
	}
	for _, c := range [][3]string{
		{"dd/mm/yyyy hh:mm", `"2026-01-10 12:00"`, "46032.5"}, {"hh:mm", `"6:00"`, "0.25"}, {"date", `"2026-01-10"`, "46032"}, {"", `"10%"`, "0.1"}, {"percent", `0.22`, "0.22"},
		{"percent", `"22%"`, "0.22"}, {"", `8001234567890`, "8001234567890"}, {"text", `"1.234"`, "1.234"}, {"number", `1.234`, "1.234"}, {"", `"16:9"`, "16:9"}, {"date", `"da decidere"`, "da decidere"},
	} {
		if got, err := table(c[0], c[1]); err != nil || got != c[2] {
			t.Errorf("%s as %q: %s %v", c[1], c[0], got, err)
		}
	}
	for _, c := range [][2]string{
		{"date", `"31/12/2026"`}, {"number", `"1.234"`}, {"", `8001234567890123456`}, {"percent", `22`}, {"date", `"25:00"`}, {"", `"=E4+*2"`}, {"", `"=SOMMA(A1:A2)"`}, {"", `"=SE(B2>1,1,0)"`},
	} {
		if got, err := table(c[0], c[1]); err == nil {
			t.Errorf("%s as %q: written %s", c[1], c[0], got)
		}
	}
	data, _, err := Make(context.Background(), []Table{{Name: "S", Blank: true, Columns: []Column{{Name: "V", Format: "number"}, {Name: "B", Format: "text"}}, Totals: rowsOf(t, `[["=SUM(A{first}:A{last})"]]`)}})
	if err != nil || cellOf(t, data, "S", "A22") != "0" {
		t.Errorf("a total of nothing: %v", err)
	}
}

func TestManyMergedCells(t *testing.T) {
	f := spreadsheets.NewFile()
	for row := 1; row <= 1000; row++ {
		if err := f.MergeCell("Sheet1", cellAt(5, row), cellAt(6, row)); err != nil {
			t.Fatal(err)
		}
	}
	values := rowsOf(t, `[`+strings.TrimSuffix(strings.Repeat("[1,2],", 1000), ",")+`]`)
	data, start := bytesOf(t, f), time.Now()
	edited(t, data, Change{Do: "set", Cell: "A1", Values: values})
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("it took %s", took)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, _, err := Edit(ctx, data, []Change{{Do: "set", Cell: "A1", Values: values}}); err == nil {
		t.Error("made when asked to stop")
	}
}

func TestRenameFollowed(t *testing.T) {
	out := edited(t, made(t), Change{Do: "add_sheet", Sheet: "Rif", Columns: []Column{{Name: "A"}, {Name: "B"}}, Rows: rowsOf(t, `[["=SUM(Budget!B2:B4)", 1]]`)},
		Change{Do: "rename_sheet", Sheet: "Budget", Name: "L'altro"})
	if got := cellOf(t, out, "Rif", "A2"); got == "" || strings.HasPrefix(got, "#") {
		t.Errorf("%q", got)
	}
}

func TestAreHeadsRejectsFloatYears(t *testing.T) {
	if areHeads([]string{"Voce", "2024.9", "2025.1"}, func(int) bool { return false }) {
		t.Error("expected float years not to be treated as year headers")
	}
	if !areHeads([]string{"Voce", "2024", "2025"}, func(int) bool { return false }) {
		t.Error("expected integer consecutive years to be treated as headers")
	}
}

func cellSaid(t *testing.T, value string) Cell {
	t.Helper()
	return rowsOf(t, `[[`+value+`]]`)[0][0]
}

func cellOf(t *testing.T, data []byte, sheet, cell string) string {
	t.Helper()
	f, err := open(data)
	if err != nil {
		t.Fatal(err)
	}
	v, err := f.GetCellValue(sheet, cell, spreadsheets.Options{RawCellValue: true})
	if err != nil {
		t.Fatal(err)
	}
	return v
}
