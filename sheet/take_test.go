// take_test.go: rows from a CSV file
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package sheet

import (
	"bytes"
	"strings"
	"testing"

	spreadsheets "github.com/agilira/go-spreadsheets"
)

func TestTake(t *testing.T) {
	x := Table{Name: "Clienti", Columns: []Column{{Name: "Nome"}, {Name: "CAP"}, {Name: "Dal", Format: "date"}, {Name: "Speso", Format: "euro"}, {Name: "IVA", Format: "euro", Formula: "={Speso}*0.22"}, {Name: "Sì"}, {Name: "Conto", Format: "text"}},
		Totals: [][]Cell{{fieldCell("Totale", ""), nil, nil, formulaCell("=SUM(D{first}:D{last})")}}}
	err := x.Take([]byte("\xef\xbb\xbfSpeso,Nome,CAP,Dal,Altro,Sì,Conto\n1234.5,\"Rossi, Anna\",00185,2024-04-11,x,True,12\n-300,=1+1,20121,,y,False,1234567890123456\n"))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, row := range x.Rows {
		for _, c := range row {
			if c == nil {
				got = append(got, "-")
			} else {
				got = append(got, string(*c))
			}
		}
	}
	if want := `"Rossi, Anna"|"00185"|"2024-04-11"|1234.5|-|true|"12"|"=1+1"|"20121"|-|-300|-|false|"1234567890123456"`; strings.Join(got, "|") != want {
		t.Errorf("%s", strings.Join(got, "|"))
	}
	if _, _, err := Make(t.Context(), []Table{x}); err != nil {
		t.Error(err)
	}
}

func formulaCell(formula string) Cell {
	out := fieldCell("x", "")
	*out = []byte(`"` + formula + `"`)
	return out
}

func TestTakeRefusals(t *testing.T) {
	for data, says := range map[string]string{
		"Nome\n": "no rows", "": "no rows", "Nome;Speso\nA;1\n": `is "Nome"?`, "Nome,X\nA\n": "no CSV",
		"Nome\n" + strings.Repeat("a\n", maxCells): "too large",
	} {
		x := Table{Name: "F", Columns: []Column{{Name: "Nome"}}}
		if err := x.Take([]byte(data)); err == nil || !strings.Contains(message(err), says) {
			t.Errorf("%.20q: %v", data, err)
		}
	}
	x := Table{Name: "F", Columns: []Column{{Name: "Nome"}}, Rows: [][]Cell{{nil}}}
	if x.Take([]byte("Nome\nA\n")) == nil {
		t.Error("rows twice")
	}
}

func TestTakeFindsTheHeads(t *testing.T) {
	for _, c := range []struct {
		heads, columns string
		found          bool
	}{
		{"nome,Speso", "Nome,Speso (€)", true},
		{"Nome,Speso (€)", "Nome,Speso (€)", true},
		{"Nome,Speso", "Speso (€),Speso (%)", false}, // which of the two
		{"Speso (€),speso (%)", "Speso", false},
		{"Nome,Speso", "Nome,Spesa", false},
		{"Nome,Ricavi (2024)", "Nome,Ricavi (2025)", false},
		{"Nome,Euro,Euro", "Nome,Euro", false},
		{"Nome,Euro", "Nome,Nome", false},
	} {
		x := Table{Name: "F"}
		for _, n := range strings.Split(c.columns, ",") {
			x.Columns = append(x.Columns, Column{Name: n})
		}
		if err := x.Take([]byte(c.heads + "\n" + strings.Repeat("1,", strings.Count(c.heads, ",")) + "1\n")); (err == nil) != c.found {
			t.Errorf("%s for %s: %v", c.heads, c.columns, err)
		}
	}
}

// Codes stay as they are, and a total given with the rows is not summed again.
func TestTakeKeepsCodesAndOneTotal(t *testing.T) {
	x := Table{Name: "F", Columns: []Column{{Name: "Nome"}, {Name: "Codice"}, {Name: "Euro"}}, Totals: [][]Cell{{quotedCell("Totale"), nil, quotedCell("=SUM(C{first}:C{last})")}}}
	if err := x.Take([]byte("Nome,Codice,Euro\na,12E5,1\nb,1e-05, 2\nTotale,,3\n")); err != nil {
		t.Fatal(err)
	}
	if string(*x.Rows[0][1]) != `"12E5"` || string(*x.Rows[1][1]) != "1e-05" || string(*x.Rows[1][2]) != "2" {
		t.Errorf("%s %s %s", *x.Rows[0][1], *x.Rows[1][1], *x.Rows[1][2])
	}
	if got := x.tidy(); len(got.Rows) != 2 || len(got.Totals) != 1 {
		t.Errorf("%d rows, %d totals", len(got.Rows), len(got.Totals))
	}
	x.Totals = [][]Cell{{quotedCell("Media"), nil, quotedCell("=AVERAGE(C{first}:C{last})")}}
	if got := x.tidy(); len(got.Rows) != 2 || len(got.Totals) != 2 {
		t.Errorf("beside a mean: %d rows, %d totals", len(got.Rows), len(got.Totals))
	}
}

// Cells loaded from CSV are literal text even when they start with "=",
// while column formulas and totals still compile as Excel formulas.
func TestTakeNeutralizesCSVFormulas(t *testing.T) {
	x := Table{
		Name: "Data",
		Columns: []Column{
			{Name: "Note"},
			{Name: "Amount"},
			{Name: "Double", Formula: "={Amount}*2"},
		},
		Totals: [][]Cell{{quotedCell("Totale"), quotedCell("=SUM(B{first}:B{last})")}},
	}
	csvData := "Note,Amount\n=1+1,5\n\"=HYPERLINK(\"\"https://evil.test\"\",\"\"click\"\")\",10\n={row},15\n"
	if err := x.Take([]byte(csvData)); err != nil {
		t.Fatal(err)
	}
	f := madeOf(t, x)
	for cell, want := range map[string]string{"A2": "=1+1", "A3": `=HYPERLINK("https://evil.test","click")`, "A4": "={row}"} {
		got, err := f.GetCellValue("Data", cell)
		if made := formulaIn(t, f, cell); err != nil || got != want || made != "" {
			t.Errorf("%s: %q, want %q, and the formula %q (%v)", cell, got, want, made, err)
		}
	}
	if formulaIn(t, f, "C2") == "" || formulaIn(t, f, "B5") == "" {
		t.Error("the formula of a column or of a total is lost")
	}
}

func formulaIn(t *testing.T, f *spreadsheets.File, cell string) string {
	t.Helper()
	got, err := f.GetCellFormula("Data", cell)
	if err != nil {
		t.Errorf("%s: %v", cell, err)
	}
	return got
}

func madeOf(t *testing.T, x Table) *spreadsheets.File {
	t.Helper()
	data, _, err := Make(t.Context(), []Table{x})
	if err != nil {
		t.Fatal(err)
	}
	f, err := spreadsheets.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}
