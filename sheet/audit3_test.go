// audit3_test.go: what the third audit found (29/12)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package sheet

import (
	"context"
	"slices"
	"strings"
	"testing"

	spreadsheets "github.com/agilira/go-spreadsheets"
)

// oneSheet makes a workbook of one sheet, S.
func oneSheet(t *testing.T, table Table) ([]byte, error) {
	t.Helper()
	table.Name = "S"
	data, _, err := Make(context.Background(), []Table{table})
	return data, err
}

func madeSheet(t *testing.T, table Table) *spreadsheets.File {
	t.Helper()
	data, err := oneSheet(t, table)
	if err != nil {
		t.Fatal(err)
	}
	f, err := open(data)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func shows(t *testing.T, f *spreadsheets.File, want map[string]string) {
	t.Helper()
	for cell, w := range want {
		if got, err := f.GetCellValue("S", cell); err != nil || got != w {
			t.Errorf("%s shows %q, want %q %v", cell, got, w, err)
		}
	}
}

// notMade wants the table refused, with those words said.
func notMade(t *testing.T, name string, table Table, want string) {
	t.Helper()
	if _, err := oneSheet(t, table); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("%s: %v, want %q", name, err, want)
	}
}

func quarters(t *testing.T) Table {
	return Table{
		Columns: []Column{{Name: "Prodotto"}, {Name: "Q1", Format: "number"}, {Name: "Q2", Format: "number"}, {Name: "Q3", Format: "number"}, {Name: "Q4", Format: "number"}},
		Rows:    rowsOf(t, `[["A",1,2,3,4],["B",1,2,3,4],["C",100,200,300,400]]`),
		Totals:  rowsOf(t, `[["Totale","=SUM(B{first}:B{last})"]]`),
	}
}

// Q1 in braces is the head, never the cell Q1.
func TestHeadsLikeCells(t *testing.T) {
	data, err := oneSheet(t, quarters(t))
	if err != nil {
		t.Fatal(err)
	}
	out := edited(t, data, Change{Do: "add_column", Name: "Anno", Column: "Q4", Sum: true, Each: cell(`"={Q1}+{Q2}+{Q3}+{Q4}"`)})
	for at, want := range map[string]string{"F2": "10", "F3": "10", "F4": "1000", "F5": "1020"} {
		if got := cellOf(t, out, "S", at); got != want {
			t.Errorf("%s: %s, want %s", at, got, want)
		}
	}
	out = edited(t, data, Change{Do: "add_column", Name: "Crescita", Column: "Q2", Each: cell(`"=({Q2}-{Q1})/{Q1}"`)})
	if got := cellOf(t, out, "S", "D4"); got != "1" {
		t.Errorf("in the middle: %s", got)
	}
	refused(t, data, "Prodotto, Q1, Q2", Change{Do: "add_column", Name: "X", Column: "Q4", Each: cell(`"={Q5}*2"`)})
	refused(t, data, "braces", Change{Do: "set", Cell: "H2", Values: rowsOf(t, `[["={Q1}*2"]]`)})
}

// A new sheet takes the heads in braces too, and says those it has not.
func TestHeadsInANewSheet(t *testing.T) {
	table := quarters(t)
	table.Columns = append(table.Columns, Column{Name: "Doppio", Format: "number", Formula: "={Q1}*2"}, Column{Name: "Pos", Formula: `=MATCH({q2},{1,2,3},0)`})
	f := madeSheet(t, table)
	shows(t, f, map[string]string{"F2": "2", "F4": "200", "G2": "2"})
	table.Columns[5].Formula = "={Q9}*2"
	notMade(t, "a head not there", table, "Prodotto, Q1, Q2")
	table.Columns[5].Formula = `=IF(ISNUMBER({row}),B{row}*2,"")`
	notMade(t, "the row alone", table, "{row}")
}

// The names a model gives a format are known, or refused: never written.
func TestFormatNames(t *testing.T) {
	for name, want := range map[string]string{"integer": "1,200.5", "EUR": "1,200.50 €", "€": "1,200.50 €", "USD": "$1,200.50", "CHF": "1,200.50 CHF", "float": "1,200.50", `0.000`: "1200.500", `#,##0.0 "kg"`: "1,200.5 kg", "0.0E+00": "1.2E+03"} {
		f := madeSheet(t, Table{Columns: []Column{{Name: "V", Format: name}}, Rows: rowsOf(t, `[[1200.5]]`)})
		shows(t, f, map[string]string{"A2": want})
	}
	f := madeSheet(t, Table{Columns: []Column{{Name: "V", Format: "percentage"}, {Name: "O", Format: "time"}, {Name: "T", Format: "string"}}, Rows: rowsOf(t, `[[0.25,"8:30","x"]]`)})
	shows(t, f, map[string]string{"A2": "25%", "B2": "8:30", "C2": "x"})
	for _, name := range []string{"currency", "valuta", "gg/mm/aaaa", "money", "euro cents"} {
		notMade(t, name, Table{Columns: []Column{{Name: "V", Format: name}}, Rows: rowsOf(t, `[[1200.5]]`)}, "euro, dollar")
	}
	data, _ := oneSheet(t, quarters(t))
	refused(t, data, "euro, dollar", Change{Do: "format", Range: "B2:B4", Style: &Look{Format: "currency"}})
	refused(t, data, "euro, dollar", Change{Do: "add_column", Name: "X", Column: "Q4", Format: "currency", Each: cell(`1`)})
}

// A day worked out is shown as a day.
func TestDaysWorkedOut(t *testing.T) {
	columns := []Column{{Name: "Giorni", Format: "number"}, {Name: "Data", Format: "date"}, {Name: "Altra", Format: "date"}}
	want := map[string]string{
		"=EDATE(B{row},1)": "2026-02-10", "=EOMONTH(B{row},0)": "2026-01-31", "=WORKDAY(B{row},1)": "2026-01-12", "=DATE(2026,3,1)": "2026-03-01", "=A{row}+B{row}-1": "2026-01-14",
		`=IF(B{row}="","",A{row}+B{row})`: "2026-01-15", "=MAX(B{row},C{row})": "2026-01-20", "=B{row}+30": "2026-02-09", "=IFERROR(EDATE(B{row},A{row}),B{row})": "2026-06-10",
		"=C{row}-B{row}": "10", "=YEAR(B{row})": "2026", "=(C{row}-B{row})*2": "20", "=DAY(EDATE(B{row},1))": "10",
	}
	for f := range want {
		columns = append(columns, Column{Name: f, Formula: f})
	}
	f := madeSheet(t, Table{Columns: columns, Rows: rowsOf(t, `[[5,"2026-01-10","2026-01-20"]]`)})
	for i, c := range columns[3:] {
		shows(t, f, map[string]string{cellAt(i+4, 2): want[c.Name]})
	}
	f = madeSheet(t, Table{Columns: []Column{{Name: "Data"}, {Name: "Rata", Formula: "=EDATE(A{row},1)"}, {Name: "Oggi", Formula: "=TODAY()"}}, Rows: rowsOf(t, `[["2026-01-10"],["2026-02-10"]]`)})
	shows(t, f, map[string]string{"A2": "2026-01-10", "B2": "2026-02-10"})
	if got, _ := f.GetCellValue("S", "C2"); strings.Count(got, "-") != 2 {
		t.Errorf("today: %q", got)
	}
	data := bytesOf(t, f)
	out := edited(t, data, Change{Do: "add_column", Name: "Scadenza", Column: "Rata", Each: cell(`"=EDATE({Data},2)"`)})
	g, _ := open(out)
	shows(t, g, map[string]string{"C2": "2026-03-10"})
}

// An amount written as a text is never left out of a sum, unsaid.
func TestAmountsInWords(t *testing.T) {
	added := rowsOf(t, `[["=SUM(A{first}:A{last})"]]`)
	for name, rows := range map[string]string{"euro after": `[["1200 euro"],[300]]`, "EUR": `[["1.200 EUR"],[300]]`, "before": `[["€ 300"],[300]]`} {
		notMade(t, name, Table{Columns: []Column{{Name: "V", Format: "euro"}}, Rows: rowsOf(t, rows)}, "JSON number")
	}
	for name, rows := range map[string]string{"italian": `[["1.200,50"],[300]]`, "sign": `[["€ 300"],[300]]`, "thousands": `[["1.200"],[300]]`} {
		notMade(t, name, Table{Columns: []Column{{Name: "V"}}, Rows: rowsOf(t, rows), Totals: added}, "JSON number")
	}
	f := madeSheet(t, Table{Columns: []Column{{Name: "V", Format: "euro"}, {Name: "N"}}, Rows: rowsOf(t, `[["da definire","a"],["10 persone","b"],[300,"c"]]`), Totals: added})
	shows(t, f, map[string]string{"A2": "da definire", "A3": "10 persone", "A5": "300.00 €"})
	refused(t, bytesOf(t, f), "JSON number", Change{Do: "add_rows", Values: rowsOf(t, `[["3 euro"]]`)})
}

// Hours past the day are hours too.
func TestLongHours(t *testing.T) {
	for _, format := range []string{"", "h:mm", "[h]:mm"} {
		f := madeSheet(t, Table{Columns: []Column{{Name: "Ore", Format: format}}, Rows: rowsOf(t, `[["38:30"],["8:00"]]`), Totals: rowsOf(t, `[["=SUM(A{first}:A{last})"]]`)})
		shows(t, f, map[string]string{"A2": "38:30", "A3": "8:00", "A4": "46:30"})
	}
}

// A table to fill in keeps the row it is given, and says what goes in it.
func TestBlankKeepsItsRows(t *testing.T) {
	f := madeSheet(t, Table{Blank: true, Columns: []Column{{Name: "Voce", Format: "text"}, {Name: "Costo", Format: "euro"}}, Rows: rowsOf(t, `[["Affitto",800]]`), Totals: rowsOf(t, `[["Totale","=SUM(B{first}:B{last})"]]`)})
	shows(t, f, map[string]string{"A2": "Affitto", "B2": "800.00 €", "A22": "Totale", "B22": "800.00 €"})
	notMade(t, "no formats", Table{Blank: true, Columns: []Column{{Name: "Data", Format: "date"}, {Name: "Costo"}}}, "Costo")
}

// A client called Total is no total; a total given among the data is one.
func TestATotalByItsSum(t *testing.T) {
	f := sheetOf(t, []any{"Cliente", "Importo"}, []any{"Eni", 10}, []any{"Total", 25}, []any{"Shell", 30})
	out := edited(t, bytesOf(t, f), Change{Do: "add_rows", Values: rowsOf(t, `[["Q8",5]]`)})
	if got := cellOf(t, out, "Sheet1", "A5"); got != "Q8" {
		t.Errorf("after the last: %q", got)
	}
	f = sheetOf(t, []any{"Cliente", "Importo"}, []any{"Eni", 10}, []any{"Shell", 30}, []any{"Totale", 40})
	out = edited(t, bytesOf(t, f), Change{Do: "add_rows", Values: rowsOf(t, `[["Q8",5]]`)})
	if got := cellOf(t, out, "Sheet1", "A4"); got != "Q8" {
		t.Errorf("before a total with no formula: %q", got)
	}
	notMade(t, "a wrong total", Table{Columns: []Column{{Name: "C"}, {Name: "I"}}, Rows: rowsOf(t, `[["a",1],["b",2],["Totale",9]]`)}, "totals")
	data, _ := oneSheet(t, Table{Columns: []Column{{Name: "C"}, {Name: "I"}}, Rows: rowsOf(t, `[["a",1],["b",2]]`), Totals: rowsOf(t, `[["Totale","=SUM(B{first}:B{last})"]]`)})
	refused(t, data, "already", Change{Do: "add_rows", Values: rowsOf(t, `[["c",3],["Totale",6]]`)})
}

// Codes are shown with all their digits.
func TestLongCodes(t *testing.T) {
	f := madeSheet(t, Table{Columns: []Column{{Name: "EAN"}, {Name: "Tel"}}, Rows: rowsOf(t, `[[8001234567890, 393331234567]]`)})
	shows(t, f, map[string]string{"A2": "8001234567890", "B2": "393331234567"})
	out := edited(t, bytesOf(t, f), Change{Do: "set", Cell: "D5", Values: rowsOf(t, `[[8001234567890]]`)})
	g, _ := open(out)
	shows(t, g, map[string]string{"D5": "8001234567890"})
}

// Two currencies in a head are none; no currency makes a share of a ratio.
func TestNoCurrencyByChance(t *testing.T) {
	for range 30 {
		if got := moneyIn("Cambio EUR/USD", rowsOf(t, `[[1.08]]`)[0]); got != "" {
			t.Fatalf("a rate is in %s", got)
		}
	}
	f := madeSheet(t, Table{Columns: []Column{{Name: "Incasso", Format: "euro"}, {Name: "Spesa", Format: "euro"}, {Name: "ROAS", Formula: "=A{row}/B{row}"}}, Rows: rowsOf(t, `[[50,100],[30,100]]`)})
	shows(t, f, map[string]string{"C2": "0.50"})
}

func TestTextTooLong(t *testing.T) {
	notMade(t, "too long", Table{Columns: []Column{{Name: "A"}}, Rows: rowsOf(t, `[["`+strings.Repeat("a", 40000)+`"]]`)}, "32,767")
}

// A function or a sheet there is not is refused, with its name.
func TestNamesNotThere(t *testing.T) {
	for formula, want := range map[string]string{"=MASSIMO(1,2)": "MASSIMO", "=SUM(Dati!B2:B3)": "Dati", "=IF(1>0,MINIMO(1,2),0)": "MINIMO", "=SUM('Dati 2'!B2:B3)": "Dati 2"} {
		notMade(t, formula, Table{Columns: []Column{{Name: "A"}}, Rows: rowsOf(t, `[["`+formula+`"]]`)}, want)
	}
	data, err := oneSheet(t, quarters(t))
	if err != nil {
		t.Fatal(err)
	}
	refused(t, data, "Dati", Change{Do: "set", Cell: "H1", Values: rowsOf(t, `[["=Dati!A1"]]`)})
	// a sheet made after in the same call, and one in another file
	edited(t, data, Change{Do: "set", Cell: "H1", Values: rowsOf(t, `[["=Dati!A1"]]`)}, Change{Do: "add_sheet", Sheet: "Dati", Columns: []Column{{Name: "A"}}, Rows: rowsOf(t, `[[1]]`)})
}

// The cells below a table's data are its totals: a model that wrote rows
// over them left the total without its look, and twice (audit 29/12).
func TestTotalsNotWrittenOver(t *testing.T) {
	data, err := oneSheet(t, Table{Columns: []Column{{Name: "Voce"}, {Name: "Importo", Format: "euro"}},
		Rows:   rowsOf(t, `[["Location",1800],["Catering",1320],["Fiori",180]]`),
		Totals: rowsOf(t, `[["Totale","=SUM(B{first}:B{last})"],["Partecipanti",60],["Costo a persona","=B5/B6"]]`)})
	if err != nil {
		t.Fatal(err)
	}
	f, _ := open(data)
	shows(t, f, map[string]string{"B5": "3,300.00 €", "B6": "60", "B7": "55.00 €"})
	refused(t, data, "add_rows", Change{Do: "set", Cell: "A6", Values: rowsOf(t, `[["DJ",350]]`)})
	out := edited(t, data, Change{Do: "set", Cell: "B6", Values: rowsOf(t, `[[75]]`)}, Change{Do: "set", Cell: "A5", Values: rowsOf(t, `[["Totale complessivo"]]`)})
	if got := cellOf(t, out, "S", "B7"); got != "44" {
		t.Errorf("a head each: %s", got)
	}
}

// set takes its place from range too, and its style is not lost.
func TestSetInARange(t *testing.T) {
	data, _ := oneSheet(t, quarters(t))
	yes := true
	out := edited(t, data, Change{Do: "set", Range: "B2:C2", Values: rowsOf(t, `[[7,8]]`), Style: &Look{Bold: &yes}})
	f, _ := open(out)
	shows(t, f, map[string]string{"B2": "7", "C2": "8"})
	id, _ := f.GetCellStyle("S", "C2")
	if s, err := f.GetStyle(id); err != nil || !s.Font.Bold {
		t.Errorf("the style is lost: %v", err)
	}
	refused(t, data, "Prodotto, Q1", Change{Do: "add_column"})
}

// A workbook with a password is said to have one.
func TestPasswordSaid(t *testing.T) {
	locked := append([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, make([]byte, 600)...)
	refused(t, locked, "password", Change{Do: "set", Cell: "A1", Values: rowsOf(t, `[[1]]`)})
}

// A column written with set right beside a table is of the table: it takes
// its look, as one put in with add_column.
func TestSetBesideATable(t *testing.T) {
	table := quarters(t)
	table.Totals = rowsOf(t, `[["Totale","=SUM(B{first}:B{last})","=SUM(C{first}:C{last})","=SUM(D{first}:D{last})","=SUM(E{first}:E{last})"]]`)
	data, err := oneSheet(t, table)
	if err != nil {
		t.Fatal(err)
	}
	out := edited(t, data, Change{Do: "set", Cell: "F1", Values: rowsOf(t, `[["Anno","Crescita da Q1 a Q4"],["=SUM(B2:E2)","=(E2-B2)/B2"],["=SUM(B3:E3)","=(E3-B3)/B3"],["=SUM(B4:E4)","=(E4-B4)/B4"],["=SUM(B5:E5)","=(E5-B5)/B5"]]`)})
	f, _ := open(out)
	shows(t, f, map[string]string{"F1": "Anno", "F4": "1,000", "F5": "1,020", "G4": "300.0%"})
	for _, pair := range [][2]string{{"E1", "F1"}, {"E3", "F3"}, {"E5", "F5"}, {"E1", "G1"}, {"E3", "G3"}} {
		a, b := styleOf(t, f, pair[0]), styleOf(t, f, pair[1])
		if len(b.Fill.Color) == 0 || a.Fill.Color[0] != b.Fill.Color[0] || a.Font.Color != b.Font.Color || a.Font.Bold != b.Font.Bold || a.Alignment.Vertical != b.Alignment.Vertical {
			t.Errorf("%s is not like %s", pair[1], pair[0])
		}
	}
	if w, _ := f.GetColWidth("S", "G"); w < 20 {
		t.Errorf("the head has no room: %v", w)
	}
}

func styleOf(t *testing.T, f *spreadsheets.File, cell string) *spreadsheets.Style {
	t.Helper()
	id, err := f.GetCellStyle("S", cell)
	if err != nil {
		t.Fatal(err)
	}
	s, err := f.GetStyle(id)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// A first row with nothing in it, beside a table, is written as it is.
func TestSetWithAnEmptyRow(t *testing.T) {
	data, _ := oneSheet(t, quarters(t))
	out := edited(t, data, Change{Do: "set", Cell: "F1", Values: rowsOf(t, `[[],[5]]`)})
	if got := cellOf(t, out, "S", "F2"); got != "5" {
		t.Errorf("%q", got)
	}
}

// A column is not made so narrow that its head is cut.
func TestHeadsNotCut(t *testing.T) {
	data, err := oneSheet(t, Table{Columns: []Column{{Name: "Follower guadagnati"}, {Name: "B"}}, Rows: rowsOf(t, `[[1,2]]`)})
	if err != nil {
		t.Fatal(err)
	}
	f, _ := open(edited(t, data, Change{Do: "format", Range: "A1:B2", Style: &Look{Width: 12}}))
	a, _ := f.GetColWidth("S", "A")
	b, _ := f.GetColWidth("S", "B")
	if a < 20 || b != 12 {
		t.Errorf("widths: %v %v", a, b)
	}
}

// Words written in a table have room; a title over it does not widen its
// column.
func TestWordsHaveRoom(t *testing.T) {
	data, err := oneSheet(t, Table{Blank: true, Columns: []Column{{Name: "Tipo", Format: "text"}, {Name: "Like", Format: "number"}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []Change{{Do: "set", Cell: "A2", Values: rowsOf(t, `[["Dietro le quinte del laboratorio",3]]`)}, {Do: "add_rows", Values: rowsOf(t, `[["Dietro le quinte del laboratorio",3]]`)}} {
		f, _ := open(edited(t, data, c))
		if w, _ := f.GetColWidth("S", "A"); w < 34 {
			t.Errorf("%s: %v", c.Do, w)
		}
	}
	other := sheetOf(t, []any{}, []any{}, []any{"Voce", "Euro"}, []any{"a", 1}, []any{"b", 2})
	was, _ := other.GetColWidth("Sheet1", "A")
	f, _ := open(edited(t, bytesOf(t, other), Change{Do: "set", Cell: "A1", Values: rowsOf(t, `[["Il bilancio della nostra associazione per il 2026"]]`)}))
	if w, _ := f.GetColWidth("Sheet1", "A"); w != was {
		t.Errorf("a title widened its column: %v", w)
	}
}

// Rows added to a table to fill in go in its first empty ones.
func TestAddRowsFillsIn(t *testing.T) {
	columns := []Column{{Name: "Voce", Format: "text"}, {Name: "Costo", Format: "euro"}}
	total := rowsOf(t, `[["Totale","=SUM(B{first}:B{last})"]]`)
	for name, table := range map[string]Table{
		"plain":            {Blank: true, Columns: columns},
		"with a total":     {Blank: true, Columns: columns, Totals: total},
		"with formulas":    {Blank: true, Columns: append(columns, Column{Name: "IVA", Format: "euro", Formula: "={Costo}*0.22"}), Totals: total},
		"with one row put": {Blank: true, Columns: columns, Rows: rowsOf(t, `[["Affitto",800]]`), Totals: total},
	} {
		data, err := oneSheet(t, table)
		if err != nil {
			t.Fatal(err)
		}
		from := 2 + len(table.Rows)
		out := edited(t, data, Change{Do: "add_rows", Values: rowsOf(t, `[["Luce",100]]`)}, Change{Do: "add_rows", Values: rowsOf(t, `[["Gas",50],["Acqua",20]]`)})
		got := []string{cellOf(t, out, "S", "A22")}
		for i := range 4 {
			got = append(got, cellOf(t, out, "S", cellAt(1, from+i)))
		}
		if want := []string{map[bool]string{true: "Totale"}[len(table.Totals) > 0], "Luce", "Gas", "Acqua", ""}; !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
		if len(table.Columns) == 3 && cellOf(t, out, "S", "C2") != "22" {
			t.Errorf("%s: its formula is lost", name)
		}
	}
}

// More rows than are empty: the others are put in before the total.
func TestAddRowsPastTheEmpty(t *testing.T) {
	columns := []Column{{Name: "Voce", Format: "text"}, {Name: "Costo", Format: "euro"}}
	total := rowsOf(t, `[["Totale","=SUM(B{first}:B{last})"]]`)
	data, _ := oneSheet(t, Table{Blank: true, Columns: columns, Rows: rowsOf(t, `[[],[]]`), Totals: total})
	out := edited(t, data, Change{Do: "add_rows", Values: rowsOf(t, `[["a",1],["b",2],["c",3]]`)})
	if a, b, c := cellOf(t, out, "S", "A4"), cellOf(t, out, "S", "A5"), cellOf(t, out, "S", "B5"); a != "c" || b != "Totale" || c != "6" {
		t.Errorf("past the empty ones: %q %q %q", a, b, c)
	}
}

// A column added to a table still to be filled in goes down all its rows.
func TestAddColumnToFillIn(t *testing.T) {
	data, err := oneSheet(t, Table{Blank: true, Columns: []Column{{Name: "Voce", Format: "text"}, {Name: "Costo", Format: "euro"}}, Totals: rowsOf(t, `[["Totale","=SUM(B{first}:B{last})"]]`)})
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]Change{"each": {Each: cell(`"={Costo}*0.22"`)}, "values": {Values: rowsOf(t, `[["=B2*0.22"],["=B3*0.22"]]`)}} {
		c.Do, c.Name, c.Column, c.Sum = "add_column", "IVA", "Costo", true
		f, _ := open(edited(t, data, Change{Do: "add_rows", Values: rowsOf(t, `[["a",100],["b",200]]`)}, c))
		shows(t, f, map[string]string{"C2": "22.00 €", "C3": "44.00 €", "C22": "66.00 €", "A22": "Totale"})
		if s := styleOf(t, f, "C20"); len(s.Fill.Color) == 0 {
			t.Errorf("%s: a row to fill in has not its look", name)
		}
	}
}

// However it is written: the head and then the values, a cell at a time.
func TestSetBesideATableInSteps(t *testing.T) {
	data, err := oneSheet(t, quarters(t))
	if err != nil {
		t.Fatal(err)
	}
	set := func(cell, values string) Change { return Change{Do: "set", Cell: cell, Values: rowsOf(t, values)} }
	for name, steps := range map[string][]Change{
		"head, then values": {set("F1", `[["Crescita"]]`), set("F2", `[["=(E2-B2)/B2"],["=(E3-B3)/B3"],["=(E4-B4)/B4"]]`)},
		"values, then head": {set("F2", `[["=(E2-B2)/B2"],["=(E3-B3)/B3"],["=(E4-B4)/B4"]]`), set("F1", `[["Crescita"]]`)},
		"a cell at a time":  {set("F1", `[["Crescita"]]`), set("F2", `[["=(E2-B2)/B2"]]`), set("F3", `[["=(E3-B3)/B3"]]`), set("F4", `[["=(E4-B4)/B4"]]`)},
	} {
		f, _ := open(edited(t, data, steps...))
		if got, _ := f.GetCellValue("S", "F4"); got != "300.0%" {
			t.Errorf("%s: %q", name, got)
		}
		for _, cell := range []string{"F1", "F3"} {
			if s := styleOf(t, f, cell); len(s.Fill.Color) == 0 {
				t.Errorf("%s: %s has no look", name, cell)
			}
		}
	}
}

// A new column stands where its own values want, head and cells, whatever
// the column before it holds.
func TestNewColumnStandsOnItsSide(t *testing.T) {
	data, err := oneSheet(t, Table{Columns: []Column{{Name: "Costo", Format: "euro"}, {Name: "Scadenza", Format: "date"}, {Name: "Stato"}}, Rows: rowsOf(t, `[[100,"2026-12-01","Sì"],[200,"2026-12-02","No"]]`)})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, after, values, cell, want string
		format                          string
	}{
		{"figures after words", "Stato", `[["=A2*0.22"],["=A3*0.22"]]`, "D", "right", ""},
		{"figures after days", "Scadenza", `[["=A2*0.22"],["=A3*0.22"]]`, "C", "right", "euro"},
		{"words after figures", "Costo", `[["bonifico"],["carta"]]`, "B", "left", ""},
		{"days after figures", "Costo", `[["2026-12-05"],["2026-12-06"]]`, "B", "left", ""},
	} {
		f, _ := open(edited(t, data, Change{Do: "add_column", Name: "Nuova", Column: c.after, Format: c.format, Values: rowsOf(t, c.values)}))
		for _, row := range []string{"1", "2", "3"} {
			if got := styleOf(t, f, c.cell+row).Alignment.Horizontal; got != c.want {
				t.Errorf("%s: %s is at the %s", c.name, c.cell+row, got)
			}
		}
	}
	f, _ := open(edited(t, data, Change{Do: "set", Cell: "D1", Values: rowsOf(t, `[["IVA"],["=A2*0.22"],["=A3*0.22"]]`)}))
	if got := styleOf(t, f, "D1").Alignment.Horizontal; got != "right" {
		t.Errorf("written with set: %s", got)
	}
}
