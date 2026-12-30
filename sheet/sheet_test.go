// sheet_test.go: results written, and what is said of those that are not
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package sheet

import (
	"archive/zip"
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	spreadsheets "github.com/agilira/go-spreadsheets"
)

// book is a workbook as openpyxl writes it: formulas with no result.
func book(t *testing.T, formulas map[string]string) []byte {
	t.Helper()
	f := spreadsheets.NewFile()
	for cell, v := range map[string]float64{"A1": 10, "A2": 20, "A3": 30.5} {
		if err := f.SetCellValue("Sheet1", cell, v); err != nil {
			t.Fatal(err)
		}
	}
	for cell, formula := range formulas {
		if err := f.SetCellFormula("Sheet1", cell, formula); err != nil {
			t.Fatal(err)
		}
	}
	return bytesOf(t, f)
}

func bytesOf(t *testing.T, f *spreadsheets.File) []byte {
	t.Helper()
	b, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func valueAt(t *testing.T, data []byte, cell string) string {
	t.Helper()
	f, err := open(data)
	if err != nil {
		t.Fatal(err)
	}
	v, err := f.GetCellValue("Sheet1", cell)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestCalculateWritesTheResults(t *testing.T) {
	data := book(t, map[string]string{"B1": "SUM(A1:A3)", "B2": "B1*2", "B3": "SUMPRODUCT(--(A1:A3>15),A1:A3)", "B4": "ABS(AVERAGE(A1:A2))"})
	if !Lacks(data) {
		t.Fatal("formulas with no result not seen")
	}
	out, r, err := Calculate(context.Background(), data, nil)
	if err != nil || r.String() != "" {
		t.Fatal(err, r)
	}
	for cell, want := range map[string]string{"B1": "60.5", "B2": "121", "B3": "50.5", "B4": "15", "A1": "10"} {
		if got := valueAt(t, out, cell); got != want {
			t.Errorf("%s = %q, want %q", cell, got, want)
		}
	}
	if Lacks(out) {
		t.Error("a formula still has no result")
	}
}

func TestCalculateSaysWhatIsWrong(t *testing.T) {
	data := book(t, map[string]string{"B1": "A1/0", "B2": "LAMBDA(x,x+1)(A1)", "B3": "SUM(A1:A3)"})
	out, r, err := Calculate(context.Background(), data, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Errors) != 1 || !strings.Contains(r.Errors[0], "Sheet1!B1 =A1/0: #DIV/0!") {
		t.Errorf("errors: %q", r.Errors)
	}
	if len(r.Unknown) != 1 || !strings.Contains(r.Unknown[0], "Sheet1!B2") {
		t.Errorf("unknown: %q", r.Unknown)
	}
	if got := valueAt(t, out, "B3"); got != "60.5" {
		t.Errorf("the others are left: %q", got)
	}
	if s := r.String(); !strings.Contains(s, "(1)") || strings.Count(s, "\n") != 3 {
		t.Errorf("said %q", s)
	}
}

// A result of the file that is not ours is told, before it is lost.
func TestCalculateChecksTheFileAsItWas(t *testing.T) {
	formulas := map[string]string{"B1": "SUM(A1:A3)"}
	good, _, err := Calculate(context.Background(), book(t, formulas), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, r, err := Calculate(context.Background(), book(t, formulas), good); err != nil || r.String() != "" {
		t.Error(err, r)
	}
	wrong := rewritten(t, good, "<v>60.5</v>", "<v>61</v>")
	_, r, err := Calculate(context.Background(), book(t, formulas), wrong)
	if err != nil || len(r.Differ) != 1 || !strings.Contains(r.Differ[0], "61 in the file, 60.5 now") {
		t.Error(err, r)
	}
}

// rewritten is data with from made to in its first worksheet.
func rewritten(t *testing.T, data []byte, from, to string) []byte {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for _, part := range z.File {
		body := textOf(t, part)
		p, err := w.Create(part.Name)
		if err != nil {
			t.Fatal(err)
		}
		if part.Name == "xl/worksheets/sheet1.xml" {
			if !strings.Contains(body, from) {
				t.Fatalf("no %s in %s", from, body)
			}
			body = strings.Replace(body, from, to, 1)
		}
		if _, err := p.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// A new file with its results is left as it is when they are right; a wrong
// one is told of, the 0 of a program that works none out is not.
func TestCalculateANewFileWithResults(t *testing.T) {
	good, _, err := Calculate(context.Background(), book(t, map[string]string{"B1": "SUM(A1:A3)"}), nil)
	if err != nil {
		t.Fatal(err)
	}
	if out, r, err := Calculate(context.Background(), good, nil); out != nil || err != nil || r.String() != "" {
		t.Error("written again", err, r)
	}
	for stored, told := range map[string]int{"0": 0, "61": 1} {
		out, r, err := Calculate(context.Background(), rewritten(t, good, "<v>60.5</v>", "<v>"+stored+"</v>"), nil)
		if err != nil || len(r.Differ) != told || valueAt(t, out, "B1") != "60.5" {
			t.Error(stored, err, r)
		}
	}
}

func TestCalculateWaitsNoLongerThanAsked(t *testing.T) {
	done, err := turn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, _, err := Calculate(ctx, book(t, map[string]string{"B1": "SUM(A1:A3)"}), nil); err == nil {
		t.Error("worked out while another was")
	}
}

func TestLacksHoweverWritten(t *testing.T) {
	for _, cell := range []string{"<f>A1</f>\n", "<f>A1</f><v xml:space=\"preserve\"></v> ", "<x:f>A1</x:f><x:v/>", "<f\nt=\"shared\"/>"} {
		if !noResult.MatchString("<c>"+cell+"</c>") && !noResult.MatchString("<x:c>"+cell+"</x:c>") || !aFormula.MatchString(cell) {
			t.Errorf("%q", cell)
		}
	}
	if noResult.MatchString("<c><f>A1</f><v>1</v></c>") {
		t.Error("a result not seen")
	}
}

func TestCalculateLeavesWhatIsNotForIt(t *testing.T) {
	if out, r, err := Calculate(context.Background(), book(t, nil), nil); out != nil || err != nil || r.String() != "" {
		t.Error("a workbook of no formula is written again", err, r)
	}
	for _, data := range [][]byte{nil, []byte("not a workbook"), []byte("PK\x03\x04")} {
		if out, _, _ := Calculate(context.Background(), data, nil); out != nil || Lacks(data) {
			t.Errorf("%q", data)
		}
	}
}

func TestCalculateCutShort(t *testing.T) {
	ended, cancel := context.WithCancel(context.Background())
	cancel()
	if out, _, err := Calculate(ended, book(t, map[string]string{"B1": "SUM(A1:A3)"}), nil); out != nil || err == nil {
		t.Error("a workbook half worked out is given")
	}
}

func TestIs(t *testing.T) {
	if !Is("/a/Conti.XLSX") || !Is("a.xlsm") || Is("a.xls") || Is("a.csv") {
		t.Error("Is")
	}
}

func TestMarkedPreservesQuotedPrefixes(t *testing.T) {
	in := `IF(A1="_xlfn.XLOOKUP",XLOOKUP(A1,B1:B2,C1:C2),"_xlws.ok")`
	want := `IF(A1="_xlfn.XLOOKUP",_xlfn.XLOOKUP(A1,B1:B2,C1:C2),"_xlws.ok")`
	if got := marked(in); got != want {
		t.Fatalf("marked(%q) = %q, want %q", in, got, want)
	}
}

func TestEditRenameKeepsFitAndWidening(t *testing.T) {
	f := spreadsheets.NewFile()
	if err := f.SetSheetRow("Sheet1", "A1", &[]string{"Item", "Price"}); err != nil {
		t.Fatal(err)
	}
	if err := f.SetSheetRow("Sheet1", "A2", &[]any{"Pen", 1}); err != nil {
		t.Fatal(err)
	}
	data := bytesOf(t, f)
	before, err := open(data)
	if err != nil {
		t.Fatal(err)
	}
	origW, err := before.GetColWidth("Sheet1", "A")
	_ = before.Close()
	if err != nil {
		t.Fatal(err)
	}
	longText := "Very long product description that needs widening"
	out := edited(t, data,
		Change{Do: "set", Sheet: "Sheet1", Cell: "A2", Values: rowsOf(t, `[["`+longText+`"]]`)},
		Change{Do: "rename_sheet", Sheet: "Sheet1", Name: "Sales"},
	)
	after, err := open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = after.Close() }()
	newW, err := after.GetColWidth("Sales", "A")
	if err != nil {
		t.Fatal(err)
	}
	if newW <= origW || newW < float64(len(longText)) {
		t.Fatalf("Sales col A width = %v (was %v), want widened for %d chars", newW, origW, len(longText))
	}
}

func TestEditFormatRespectsCanceledContext(t *testing.T) {
	f := spreadsheets.NewFile()
	data := bytesOf(t, f)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	bold := true
	_, _, _, err := Edit(ctx, data, []Change{{Do: "format", Range: "A1:D10", Style: &Look{Bold: &bold}}})
	if err == nil || err != context.Canceled {
		t.Fatalf("got err = %v, want context.Canceled", err)
	}
}

func textOf(t *testing.T, part *zip.File) string {
	t.Helper()
	r, err := part.Open()
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if _, err := b.ReadFrom(r); err != nil {
		t.Fatal(err)
	}
	return b.String()
}
