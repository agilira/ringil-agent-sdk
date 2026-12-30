// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package sheet

import (
	"testing"

	spreadsheets "github.com/agilira/go-spreadsheets"
)

func numbersOf(t *testing.T, f *spreadsheets.File, want map[string]int) {
	t.Helper()
	for cell, id := range want {
		at, _ := f.GetCellStyle("S", cell)
		s, err := f.GetStyle(at)
		if err != nil || s.NumFmt != id || s.CustomNumFmt != nil {
			t.Errorf("%s has the format %d %v, want Excel's own %d (%v)", cell, s.NumFmt, s.CustomNumFmt, id, err)
		}
	}
}

// Days are written in the order of who opens the file: 02/11 is a day of
// November here, of February in America (30/12).
func TestDaysInAnyLanguage(t *testing.T) {
	f := madeSheet(t, Table{Columns: []Column{{Name: "Day", Format: "date"}, {Name: "Said", Format: "dd/mm/yyyy"}, {Name: "American", Format: "m/d/yyyy"}, {Name: "Plain"}, {Name: "Hour", Format: "datetime"}, {Name: "Next", Formula: "=EDATE(A{row},1)"}, {Name: "Now", Formula: "=NOW()"}},
		Rows: rowsOf(t, `[["2026-11-02","2026-11-02","2026-11-02","2026-11-02","2026-11-02 09:30"]]`)})
	numbersOf(t, f, map[string]int{"A2": 14, "B2": 14, "C2": 14, "D2": 14, "E2": 22, "F2": 14, "G2": 22})
	shows(t, f, map[string]string{"A2": "2026-11-02", "E2": "2026-11-02 09:30", "F2": "2026-12-02"})

	out := edited(t, bytesOf(t, f), Change{Do: "add_rows", Values: rowsOf(t, `[["2026-11-03","2026-11-03","2026-11-03","2026-11-03","2026-11-03 10:00"]]`)},
		Change{Do: "add_column", Name: "Late", Column: "Hour", Each: cell(`"={Hour}+1"`)}, Change{Do: "set", Cell: "K2", Values: rowsOf(t, `[["2026-11-05"]]`)}, Change{Do: "format", Range: "K2", Style: &Look{Format: "date"}})
	g, err := open(out)
	if err != nil {
		t.Fatal(err)
	}
	numbersOf(t, g, map[string]int{"A3": 14, "E3": 22, "K2": 14})
	shows(t, g, map[string]string{"A3": "2026-11-03", "E3": "2026-11-03 10:00"})
}

// A format that reads the same everywhere stays as it was asked.
func TestFormatsAskedStay(t *testing.T) {
	f := madeSheet(t, Table{Columns: []Column{{Name: "Iso", Format: "yyyy-mm-dd"}, {Name: "Long", Format: "d mmmm yyyy"}, {Name: "Hour", Format: "hh:mm"}}, Rows: rowsOf(t, `[["2026-11-02","2026-11-02","9:30"]]`)})
	shows(t, f, map[string]string{"A2": "2026-11-02", "B2": "2 November 2026", "C2": "09:30"})
}

// The hours of a file someone else made stay hours in the column beside.
func TestHoursStayHours(t *testing.T) {
	for id, want := range map[int]string{14: "dd/mm/yyyy", 20: "h:mm", 21: "h:mm", 22: "dd/mm/yyyy hh:mm", 46: "[h]:mm", 57: "dd/mm/yyyy"} {
		if got := builtinCode(id); got != want {
			t.Errorf("format %d is %q, want %q", id, got, want)
		}
	}
}

// What TEXT and DATEVALUE take is not turned into the language of who opens
// the file: "yyyy" is "aaaa" in an Italian Excel, and 0.00 is 0,00.
func TestTextInAnyLanguage(t *testing.T) {
	made := func(formula string) error {
		_, err := oneSheet(t, Table{Columns: []Column{{Name: "Day", Format: "date"}, {Name: "X", Formula: formula}}, Rows: rowsOf(t, `[["2026-11-02"]]`)})
		return err
	}
	for _, f := range []string{`=TEXT(A{row},"dd/mm/yyyy")`, `="of "&TEXT(A{row},"YYYY")`, `=TEXT(A{row}*2,"#,##0.00")`, `=IF(A{row}>0,TEXT(MAX(A{row},1),"d mmm"),"")`, `=DATEVALUE("31/12/2026")`} {
		if made(f) == nil {
			t.Errorf("%s was written", f)
		}
	}
	for _, f := range []string{`=TEXT(A{row},"00")`, `=TEXT(A{row},"0%")`, `=DATEVALUE("2026-12-31")`, `=YEAR(A{row})&"/"&TEXT(MONTH(A{row}),"00")`, `="TEXT(1,""yyyy"")"`, `=T("dd")`, `=DATE(2026,12,31)`} {
		if err := made(f); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
}

// Literal marker patterns (~0~, ~999~) outside quotes must not panic.
func TestInOneLanguageMarkerLiteralNoPanic(t *testing.T) {
	for _, f := range []string{`=DATEVALUE(~0~)`, `=TEXT(A1,~999~)`, `=TEXT("a",~1~)`} {
		if err := inOneLanguage(f); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
}
