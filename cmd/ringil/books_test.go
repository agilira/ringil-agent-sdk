// books_test.go: a workbook a command writes has its results
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	spreadsheets "github.com/agilira/go-spreadsheets"
	agent "github.com/agilira/ringil-agent-sdk"
)

func writeBook(t *testing.T, path, formula string, first float64) {
	t.Helper()
	f := spreadsheets.NewFile()
	for cell, v := range map[string]float64{"A1": first, "A2": 32} {
		if err := f.SetCellValue("Sheet1", cell, v); err != nil {
			t.Fatal(err)
		}
	}
	if formula != "" {
		if err := f.SetCellFormula("Sheet1", "A3", formula); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.SaveAs(path); err != nil {
		t.Fatal(err)
	}
}

func total(t *testing.T, path string) string {
	t.Helper()
	f, err := spreadsheets.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	v, err := f.GetCellValue("Sheet1", "A3")
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestCalculated(t *testing.T) {
	dir := t.TempDir()
	path, plain := filepath.Join(dir, "conti.xlsx"), filepath.Join(dir, "dati.xlsx")
	writeBook(t, path, "SUM(A1:A2)", 10)
	writeBook(t, plain, "", 10)
	if err := os.Chmod(path, 0o640); err != nil {
		t.Fatal(err)
	}
	said := calculated(context.Background(), []string{path, plain}, nil)
	if !strings.Contains(said, "conti.xlsx were calculated") || strings.Contains(said, "dati") {
		t.Errorf("said %q", said)
	}
	if got := total(t, path); got != "42" {
		t.Errorf("total %q", got)
	}
}

func TestCalculatedAgain(t *testing.T) {
	dir := t.TempDir()
	path, note := filepath.Join(dir, "conti.xlsx"), filepath.Join(dir, "nota.txt")
	writeBook(t, path, "SUM(A1:A2)", 10)
	was := booksIn(map[string]int64{path: 1, note: 1})
	if len(was) != 1 {
		t.Fatalf("%d workbooks kept", len(was))
	}
	writeBook(t, path, "SUM(A1:A2)", 20) // changed, with no result
	if said := calculated(context.Background(), []string{path}, was); strings.Contains(said, "different") {
		t.Errorf("said %q", said)
	}
	if got := total(t, path); got != "52" {
		t.Errorf("total %q after the change", got)
	}
	if err := os.WriteFile(path, []byte("broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if said := calculated(context.Background(), []string{path}, nil); said != "" {
		t.Errorf("a file that is no workbook: %q", said)
	}
}

// Only what a command wrote is worked out, however many files it made.
func TestBooksWritten(t *testing.T) {
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	writeBook(t, at("a.xlsx"), "SUM(A1:A2)", 1)
	writeBook(t, at("b.xlsx"), "SUM(A1:A2)", 2)
	writeBook(t, at("c.xlsx"), "SUM(A1:A2)", 3)
	listed := func() map[string]int64 {
		got, ok := listFiles(dir, func(string) bool { return false })
		if !ok {
			t.Fatal("not listed")
		}
		return got
	}
	was := booksIn(listed())
	if err := os.Rename(at("a.xlsx"), at("moved.xlsx")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(at("b.xlsx"), time.Now(), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	writeBook(t, at("c.xlsx"), "SUM(A1:A2)", 30)
	want := []string{at("c.xlsx")}
	for i := range 12 {
		name := at("n" + strconv.Itoa(10+i) + ".xlsx")
		writeBook(t, name, "SUM(A1:A2)", float64(100+i))
		want = append(want, name)
	}
	got := booksWritten(was, listed())
	if !slices.Equal(got, want) {
		t.Fatalf("written: %q", got)
	}
	calculated(context.Background(), got, was)
	if v := total(t, at("n21.xlsx")); v != "143" {
		t.Errorf("the last one's total %q", v)
	}
}

func TestCalculatedTooMany(t *testing.T) {
	if said := calculated(context.Background(), make([]string, maxCalculated+2), nil); !strings.Contains(said, "2 more workbooks") {
		t.Errorf("said %q", said)
	}
}

func TestTakesBookApart(t *testing.T) {
	for command, want := range map[string]bool{
		`unzip report.xlsx.zip`:                 false,
		`unzip -p "conti.xlsx" xl/workbook.xml`: true, "python3 -c \"import zipfile; zipfile.ZipFile('a.XLSM')\"": true, "cd x && zip -r ../a.xlsx .": true,
		"unzip a.xlsx 'xl/media/*' -d foto": false, "cp a.xlsx b.xlsx": false, "unzip foto.zip": false, "ls *.xlsx": false, "zip consegna.zip vendite.xlsx listino.xlsx": false, "unzip pacco.zip && ls *.xlsx": false, "unzip archivio.zip report.xlsx": false, "bsdtar -xf pacco.zip report.xlsx": false, "bsdtar -xf report.xlsx": true, "unzip -o -q a.xlsx -d x": true,
		`python3 -c "import zipfile; zipfile.ZipFile('c.zip','w').write('a.xlsx')"`: false,
	} {
		in, _ := json.Marshal(map[string]string{"command": command})
		if got := takesBookApart(in); got != want {
			t.Errorf("%s: %v", command, got)
		}
	}
}

func TestBashShowingCalculatesWhenMayShowFalse(t *testing.T) {
	c, work := showingCli(t)
	bookPath := filepath.Join(work, "conti.xlsx")
	if c.mayShow(context.Background()) {
		t.Fatal("expected mayShow to be false on empty context")
	}
	fake := agent.NewTool("bash", "test", func(context.Context, struct {
		Command string `json:"command"`
	}) (string, error) {
		writeBook(t, bookPath, "SUM(A1:A2)", 10)
		return "done", nil
	})
	wrapped := bashShowing{Tool: fake, c: c, dir: work, big: new(atomic.Bool)}
	in, _ := json.Marshal(map[string]string{"command": "python3 make.py conti.xlsx"})
	out, err := wrapped.Call(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Content, "conti.xlsx were calculated") {
		t.Fatalf("expected recalculation message, got %q", out.Content)
	}
	if got := total(t, bookPath); got != "42" {
		t.Fatalf("total = %q, want 42", got)
	}
}
