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

// The pages a run was shown when it made a PDF are not shown to it again.
func TestViewPDFLooked(t *testing.T) {
	data := blankPDF()
	for _, c := range []struct {
		first, pictures int
	}{{0, 0}, {2, 0}, {1, 1}, {3, 6}} {
		out, err := viewPDF("a.pdf", data, c.first, []int{2})
		if err != nil || len(out.Images) != c.pictures {
			t.Errorf("from %d: %d pictures, %v, %s", c.first, len(out.Images), err, out.Content)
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

func TestMentionsToken(t *testing.T) {
	for _, tc := range []struct {
		cmd, name string
		want      bool
	}{
		{"cat broken.pdf", "broken.pdf", true},
		{`python3 -c "open('broken.pdf')"`, "broken.pdf", true},
		{"cat a/broken.pdf", "broken.pdf", true},
		{"cat unbroken.pdf", "broken.pdf", false},
		{"cat broken.pdf.bak", "broken.pdf", false},
		{"cat unbroken.pdf broken.pdf", "broken.pdf", true},
		{"cat x", "", false},
	} {
		if got := mentionsToken(tc.cmd, tc.name); got != tc.want {
			t.Errorf("%s in %s: %v", tc.name, tc.cmd, got)
		}
	}
}
