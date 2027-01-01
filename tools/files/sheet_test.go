// sheet_test.go: write_sheet and edit_sheet
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	spreadsheets "github.com/agilira/go-spreadsheets"

	"github.com/agilira/ringil-agent-sdk/document"
)

func budgetCall(p string) map[string]any {
	return map[string]any{"path": p, "sheets": []any{map[string]any{
		"name":    "Budget",
		"columns": []any{map[string]any{"name": "Item"}, map[string]any{"name": "Quantity"}, map[string]any{"name": "Price", "format": "euro"}, map[string]any{"name": "Total", "format": "euro", "formula": "=B{row}*C{row}"}},
		"rows":    []any{[]any{"Logo", 1, 1800, nil}, []any{"Flyers", 250, 3.5, nil}},
		"totals":  []any{[]any{"Total", nil, nil, "=SUM(D{first}:D{last})"}},
	}}}
}

func TestWriteSheetThenEditIt(t *testing.T) {
	dir := tree(t, map[string]string{"a.txt": "x"})
	r := openRW(t, Config{Dirs: []string{dir}})
	out := mustCall(t, r, "write_sheet", budgetCall("sub/budget.xlsx"))
	if !strings.HasPrefix(out, "Created") || !strings.Contains(out, "D4=2675 (=SUM(D2:D3))") && !strings.Contains(out, "D=2675 (=SUM(D2:D3))") {
		t.Fatal(out)
	}
	// its own work needs no reading
	out = mustCall(t, r, "edit_sheet", map[string]any{"path": "sub/budget.xlsx", "changes": []any{
		map[string]any{"do": "insert_rows", "row": 4, "values": []any{[]any{"Ads", 2, 100}}},
	}})
	if !strings.Contains(out, "2875 (=SUM(D2:D4))") {
		t.Fatal(out)
	}
	path := filepath.Join(dir, "sub", "budget.xlsx")
	data := content(t, path)

	other := openRW(t, Config{Dirs: []string{dir}})
	one := map[string]any{"path": "sub/budget.xlsx", "changes": []any{map[string]any{"do": "set", "cell": "B2", "values": []any{[]any{3}}}}}
	failCall(t, other, "edit_sheet", one, ErrNotRead)
	failCall(t, other, "write_sheet", budgetCall("sub/budget.xlsx"), ErrNotRead)
	mustCall(t, other, "read_document", map[string]any{"path": "sub/budget.xlsx", "limit": 2})
	failCall(t, other, "write_sheet", budgetCall("sub/budget.xlsx"), ErrNotRead) // read in part
	mustCall(t, other, "edit_sheet", one)
	failCall(t, r, "edit_sheet", one, ErrChanged)
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	mustCall(t, other, "read_document", map[string]any{"path": "sub/budget.xlsx"})
	mustCall(t, other, "write_sheet", budgetCall("sub/budget.xlsx"))
}

func TestSheetToolsRefuse(t *testing.T) {
	dir := tree(t, map[string]string{"a.csv": "x", "bad.xlsx": "not a workbook"})
	r := openRW(t, Config{Dirs: []string{dir}, Reveal: func(text, _ string) (string, bool) {
		return strings.ReplaceAll(text, "[hidden-key:1]", "s3cret"), !strings.Contains(text, "[hidden-key:2]")
	}})
	failCall(t, r, "write_sheet", budgetCall("a.csv"), ErrInput)
	failCall(t, r, "edit_sheet", map[string]any{"path": "a.csv", "changes": []any{map[string]any{"do": "delete_sheet"}}}, ErrInput)
	failCall(t, r, "write_sheet", budgetCall("../out.xlsx"), ErrOutside)
	wrong := budgetCall("b.xlsx")
	wrong["sheets"].([]any)[0].(map[string]any)["rows"] = []any{[]any{"Logo", 1, "1.800,00"}}
	failCall(t, r, "write_sheet", wrong, ErrInput)
	if _, err := os.Stat(filepath.Join(dir, "b.xlsx")); err == nil {
		t.Error("a workbook refused was written")
	}
	keyed := func(mark string) map[string]any {
		in := budgetCall("k.xlsx")
		in["sheets"].([]any)[0].(map[string]any)["rows"] = []any{[]any{mark, 1, 2}}
		return in
	}
	failCall(t, r, "write_sheet", keyed("[hidden-key:2]"), ErrInput)
	mustCall(t, r, "write_sheet", keyed("[hidden-key:1]"))
	written := content(t, filepath.Join(dir, "k.xlsx"))
	doc, err := document.Read(bytes.NewReader([]byte(written)), int64(len(written)), "k.xlsx", document.Limits{})
	if err != nil || !strings.Contains(doc.Text, "s3cret") {
		t.Fatalf("secret not written to k.xlsx: %v %q", err, doc.Text)
	}
}

// A secret containing JSON metacharacters must stay inside its single cell
// without breaking JSON or injecting extra cells.
func TestSheetRevealSpecialChars(t *testing.T) {
	const tricky = "a\"b\\c\nd\",\"injected"
	checkCells := func(path, wantB string) {
		t.Helper()
		raw := content(t, path)
		f, err := spreadsheets.OpenReader(bytes.NewReader([]byte(raw)))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = f.Close() }()
		a2, _ := f.GetCellValue("S", "A2")
		b2, _ := f.GetCellValue("S", "B2")
		c2, _ := f.GetCellValue("S", "C2")
		if a2 != tricky || b2 != wantB || c2 != "" {
			t.Fatalf("cells A2=%q B2=%q C2=%q; want A2=%q B2=%q C2=\"\"", a2, b2, c2, tricky, wantB)
		}
	}
	dir := t.TempDir()
	r := openRW(t, Config{Dirs: []string{dir}, Reveal: func(text, _ string) (string, bool) {
		return strings.ReplaceAll(text, "[hidden-key:1]", tricky), true
	}})
	in := map[string]any{"path": "tricky.xlsx", "sheets": []any{map[string]any{
		"name":    "S",
		"columns": []any{map[string]any{"name": "Key"}, map[string]any{"name": "Note"}},
		"rows":    []any{[]any{"[hidden-key:1]", "ok"}},
	}}}
	mustCall(t, r, "write_sheet", in)
	path := filepath.Join(dir, "tricky.xlsx")
	checkCells(path, "ok")
	mustCall(t, r, "edit_sheet", map[string]any{"path": "tricky.xlsx", "changes": []any{
		map[string]any{"do": "set", "cell": "A2", "values": []any{[]any{"[hidden-key:1]", "edited"}}},
	}})
	checkCells(path, "edited")
}

// The heads a chart names may hold marks too, in both tools.
func TestSheetRevealsCharts(t *testing.T) {
	r := openRW(t, Config{Dirs: []string{t.TempDir()}, Reveal: func(text, _ string) (string, bool) {
		return strings.ReplaceAll(text, "[hidden-key:1]", "sk-head"), true
	}})
	chart := map[string]any{"type": "column", "title": "t", "values": []any{"[hidden-key:1]"}}
	mustCall(t, r, "write_sheet", map[string]any{"path": "c.xlsx", "sheets": []any{map[string]any{
		"name":    "S",
		"columns": []any{map[string]any{"name": "Key"}, map[string]any{"name": "[hidden-key:1]"}},
		"rows":    []any{[]any{"a", 1}, []any{"b", 2}},
		"charts":  []any{chart},
	}}})
	mustCall(t, r, "edit_sheet", map[string]any{"path": "c.xlsx", "changes": []any{map[string]any{"do": "add_chart", "chart": chart}}})
}

// edit_sheet must pass the existing workbook text to Config.Reveal so secrets
// already inside the file can be restored.
func TestEditSheetRevealExistingFile(t *testing.T) {
	dir := t.TempDir()
	var seenFile string
	r := openRW(t, Config{Dirs: []string{dir}, Reveal: func(text, file string) (string, bool) {
		if strings.Contains(text, "[hidden-key:file]") {
			seenFile = file
			if strings.Contains(file, "existing-secret") {
				return strings.ReplaceAll(text, "[hidden-key:file]", "existing-secret"), true
			}
			return "", false
		}
		return text, true
	}})
	mustCall(t, r, "write_sheet", map[string]any{"path": "sec.xlsx", "sheets": []any{map[string]any{
		"name":    "S",
		"columns": []any{map[string]any{"name": "Key"}, map[string]any{"name": "Note"}},
		"rows":    []any{[]any{"existing-secret", "before"}},
	}}})
	mustCall(t, r, "edit_sheet", map[string]any{"path": "sec.xlsx", "changes": []any{
		map[string]any{"do": "set", "cell": "A2", "values": []any{[]any{"[hidden-key:file]", "after"}}},
	}})
	if !strings.Contains(seenFile, "existing-secret") {
		t.Fatalf("Reveal did not receive existing workbook text: %q", seenFile)
	}
	raw := content(t, filepath.Join(dir, "sec.xlsx"))
	doc, err := document.Read(bytes.NewReader([]byte(raw)), int64(len(raw)), "sec.xlsx", document.Limits{})
	if err != nil || !strings.Contains(doc.Text, "existing-secret") || !strings.Contains(doc.Text, "after") {
		t.Fatalf("unexpected result: %v %q", err, doc.Text)
	}
}

// When Config.Hide is set, write_sheet and edit_sheet must not echo the raw
// secret in their returned preview.
func TestSheetHideRedactsOutput(t *testing.T) {
	const secret = "tok_super_secret_123"
	dir := t.TempDir()
	r := openRW(t, Config{
		Dirs: []string{dir},
		Reveal: func(text, _ string) (string, bool) {
			return strings.ReplaceAll(text, "[hidden-key:1]", secret), true
		},
		Hide: func(file string) func(string) string {
			return func(piece string) string {
				return strings.ReplaceAll(piece, secret, "[REDACTED]")
			}
		},
	})
	out := mustCall(t, r, "write_sheet", map[string]any{"path": "h.xlsx", "sheets": []any{map[string]any{
		"name":    "S",
		"columns": []any{map[string]any{"name": "Key"}, map[string]any{"name": "Note"}},
		"rows":    []any{[]any{"[hidden-key:1]", "v1"}},
	}}})
	if strings.Contains(out, secret) || !strings.Contains(out, "[REDACTED]") {
		t.Fatalf("write_sheet leaked secret: %q", out)
	}
	out = mustCall(t, r, "edit_sheet", map[string]any{"path": "h.xlsx", "changes": []any{
		map[string]any{"do": "set", "cell": "B2", "values": []any{[]any{"v2"}}},
	}})
	if strings.Contains(out, secret) || !strings.Contains(out, "[REDACTED]") {
		t.Fatalf("edit_sheet leaked secret: %q", out)
	}
}

// An oversized workbook must return ErrInput instead of looping on ErrNotRead.
func TestEditSheetTooLarge(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "huge.xlsx")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(maxWrite + 1); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	r := openRW(t, Config{Dirs: []string{dir}})
	failCall(t, r, "edit_sheet", map[string]any{"path": "huge.xlsx", "changes": []any{map[string]any{"do": "set", "cell": "A1", "values": []any{[]any{1}}}}}, ErrCannot)
	failCall(t, r, "write_sheet", budgetCall("huge.xlsx"), ErrCannot)
}
