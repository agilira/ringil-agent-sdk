// workbook_test.go: a workbook a command writes has its results
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package workbook

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/testbook"
)

func TestCalculated(t *testing.T) {
	dir := t.TempDir()
	path, plain := filepath.Join(dir, "conti.xlsx"), filepath.Join(dir, "dati.xlsx")
	testbook.Write(t, path, "SUM(A1:A2)", 10)
	testbook.Write(t, plain, "", 10)
	if err := os.Chmod(path, 0o640); err != nil {
		t.Fatal(err)
	}
	said := Calculated(context.Background(), []string{path, plain}, nil)
	if !strings.Contains(said, "conti.xlsx were calculated") || strings.Contains(said, "dati") {
		t.Errorf("said %q", said)
	}
	if got := testbook.Total(t, path); got != "42" {
		t.Errorf("total %q", got)
	}
}

func TestCalculatedAgain(t *testing.T) {
	dir := t.TempDir()
	path, note := filepath.Join(dir, "conti.xlsx"), filepath.Join(dir, "nota.txt")
	testbook.Write(t, path, "SUM(A1:A2)", 10)
	was := In(map[string]int64{path: 1, note: 1})
	if len(was) != 1 {
		t.Fatalf("%d workbooks kept", len(was))
	}
	testbook.Write(t, path, "SUM(A1:A2)", 20) // changed, with no result
	if said := Calculated(context.Background(), []string{path}, was); strings.Contains(said, "different") {
		t.Errorf("said %q", said)
	}
	if got := testbook.Total(t, path); got != "52" {
		t.Errorf("total %q after the change", got)
	}
	if err := os.WriteFile(path, []byte("broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if said := Calculated(context.Background(), []string{path}, nil); said != "" {
		t.Errorf("a file that is no workbook: %q", said)
	}
}

// Only what a command wrote is worked out, however many files it made.
func TestBooksWritten(t *testing.T) {
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	testbook.Write(t, at("a.xlsx"), "SUM(A1:A2)", 1)
	testbook.Write(t, at("b.xlsx"), "SUM(A1:A2)", 2)
	testbook.Write(t, at("c.xlsx"), "SUM(A1:A2)", 3)
	listed := func() map[string]int64 {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]int64{}
		for _, e := range entries {
			info, err := e.Info()
			if err != nil {
				t.Fatal(err)
			}
			got[at(e.Name())] = info.Size()
		}
		return got
	}
	was := In(listed())
	if err := os.Rename(at("a.xlsx"), at("moved.xlsx")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(at("b.xlsx"), time.Now(), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	testbook.Write(t, at("c.xlsx"), "SUM(A1:A2)", 30)
	want := []string{at("c.xlsx")}
	for i := range 12 {
		name := at("n" + strconv.Itoa(10+i) + ".xlsx")
		testbook.Write(t, name, "SUM(A1:A2)", float64(100+i))
		want = append(want, name)
	}
	got := Written(was, listed())
	if !slices.Equal(got, want) {
		t.Fatalf("written: %q", got)
	}
	Calculated(context.Background(), got, was)
	if v := testbook.Total(t, at("n21.xlsx")); v != "143" {
		t.Errorf("the last one's total %q", v)
	}
}

func TestCalculatedTooMany(t *testing.T) {
	for more, want := range map[int]string{0: "", 1: "1 more workbooks", 2: "2 more workbooks"} {
		said := Calculated(context.Background(), make([]string, maxCalculated+more), nil)
		if want == "" && strings.Contains(said, "more workbooks") || !strings.Contains(said, want) {
			t.Errorf("%d more: %q", more, said)
		}
	}
}
