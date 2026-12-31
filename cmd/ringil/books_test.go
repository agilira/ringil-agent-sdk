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
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/tools/files"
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

func TestTakesPDFApart(t *testing.T) {
	for command, want := range map[string]bool{
		"pdftotext a.pdf - | head": true, "python3 -c 'import PyPDF2'": true, "pip install pypdf": true, "gs -o b.pdf -sDEVICE=pdfwrite a.pdf": true, "qpdf --decrypt a.pdf b.pdf": true,
		"ps2pdf a.pdf b.pdf": true, "pdftocairo -pdf a.pdf b.pdf": true, "convert -density 100 a.pdf b.pdf": true, "convert a.pdf b.png": false,
		"grep -n pdfcpu go.mod": false, "python3 crea.py --out gs.pdf": false, "ls ~/gs/ && cp gs/x.pdf .": false, "convert a.png b.png\nls x.pdf y.pdf": false,
		"cd out && /usr/bin/gs -o b.pdf a.pdf": true, `python3 -c 'import subprocess; subprocess.run(["qpdf", "a.pdf"])'`: true, "pip install pikepdf": true, "python3 -m pypdf a.pdf": true, "uv run ocrmypdf a.pdf b.pdf": true, "npm install fitz-ui": false,
		"for f in *.pdf; do qpdf $f o/$f; done": true, "gs -sDEVICE=pdfwrite \\\n -o b.pdf a.pdf": true, "LANG=C qpdf a.pdf b.pdf": true, "nice -n 10 gs -o b.pdf a.pdf": true, "timeout 60 qpdf a.pdf b.pdf": true, "convert a.png a.pdf && ls -l a.pdf": false, "soffice --convert-to pdf a.docx && mv a.pdf b.pdf": false, "pdftocairo -png a.pdf b": false,
		"ls *.pdf": false, "cp a.pdf b.pdf": false, "pdfinfo a.pdf": false, "grep fitzgerald note.txt": false, `grep "qpdf" note.txt`: false, `echo "convert a.pdf to b.pdf"`: false, `git commit -m "gs a.pdf"`: false, `grep -n "import pypdf" x.py`: false, "qpdf --version": false, `grep -rn "qpdf " . 2>/dev/null`: false, `grep -rn "qpdf " . 2>&1 | head`: false,
		`echo "$(qpdf a.pdf b.pdf)"`: true, `echo "import pypdf" > x.py`: true, `bash -c "qpdf a.pdf b.pdf"`: true, "echo l'ora; qpdf a.pdf b.pdf": true, "grep -i fitz clienti.csv": false, `python3 -c "import fitz"`: true,
		`echo "import pypdf" | python3`: true, "printf \"import fitz\n\" | python3": true, `echo "qpdf a.pdf b.pdf" | sh`: true, `echo "qpdf" || true`: false,
	} {
		in, _ := json.Marshal(map[string]string{"command": command})
		if got := takesPDFApart(in); got != want {
			t.Errorf("%s: %v", command, got)
		}
	}
}

// A PDF that cannot be opened is not taken apart, until there is another.
func TestShutPDF(t *testing.T) {
	dir := pathsec.Real(t.TempDir())
	at := filepath.Join(dir, "rotto.pdf")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.WriteFile(at, []byte("%PDF-1.4\nno"), 0o600))
	ws, err := files.New(files.Config{Dirs: []string{dir}})
	must(err)
	c := &cli{ws: ws}
	is := func(want string, commands ...string) {
		t.Helper()
		for _, command := range commands {
			if got := c.shutPDF(command); got != want {
				t.Errorf("%s: %q", command, got)
			}
		}
	}
	script := `python3 -c "open('rotto.pdf','rb').read()"`
	is("", script)
	reg, err := agent.NewRegistry(ws.ReadTools()...)
	must(err)
	if _, err := reg.Execute(t.Context(), agent.ToolCall{ID: "1", Name: "read_document", Input: json.RawMessage(`{"path":"rotto.pdf"}`)}); err == nil {
		t.Fatal("it was read")
	}
	is("rotto.pdf", script, "ls -l rotto.pdf; xxd rotto.pdf | head")
	is("", "rm rotto.pdf", "ls | wc", "wc -c non-rotto.pdf; ls")
	must(os.Chtimes(at, time.Time{}, time.Now().Add(time.Hour)))
	is("", script) // a new one
}

// A PDF is not drawn to be looked at again: once said, a run that needs the
// pictures as files has them.
func TestBashDrawsAPDFWhenAskedTwice(t *testing.T) {
	c, _ := showingCli(t)
	ran := 0
	fake := agent.NewTool("bash", "test", func(context.Context, struct {
		Command string `json:"command"`
	}) (string, error) {
		ran++
		return "done", nil
	})
	b := bashWhole{Tool: fake, c: c, drew: new(firstOf)}
	b.drew.run = "before"
	in := json.RawMessage(`{"command":"pdftoppm -png -r 150 a.pdf p"}`)
	if _, err := b.Call(t.Context(), in); err == nil || ran != 0 {
		t.Errorf("drawn at once: %v", err)
	}
	if _, err := b.Call(t.Context(), in); err != nil || ran != 1 {
		t.Errorf("not drawn when asked again: %v", err)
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

func TestFirstOfEmptyRunID(t *testing.T) {
	f := new(firstOf)
	if !f.first("") || f.first("") {
		t.Fatal("expected first(\"\") to return true then false")
	}
	if !f.first("run-1") || f.first("run-1") {
		t.Fatal("expected first(\"run-1\") to return true then false")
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

func TestDrawsPDF(t *testing.T) {
	for command, want := range map[string]bool{
		"pdftoppm -r 80 a.pdf p": true, "cd out && pdftocairo -png a.pdf b": true, "convert a.pdf p.png": true,
		"ls -la x && which qpdf gs pdftoppm 2>/dev/null; pdfinfo a.pdf | head": false, "which pdftoppm a.pdf": false,
	} {
		in, _ := json.Marshal(map[string]string{"command": command})
		if got := drawsPDF(in); got != want {
			t.Errorf("%s: %v", command, got)
		}
	}
}

// In a run told that a PDF is not made lighter no command works on it.
func TestSettledPDF(t *testing.T) {
	c := &cli{ws: settledFiles{}}
	for command, want := range map[string]bool{
		`python3 -c "open('a.pdf','rb').read()"`: true, "pdfimages a.pdf x": true,
		"cp a.pdf b.bin && python3 fai.py b.bin": true, "echo $(python3 fai.py a.pdf)": true, "ls & python3 fai.py a.pdf": true,
		`echo "open('a.pdf')" > fix.py`: true, "cat a.pdf > b.pdf": true,
		"mkdir -p out && cp a.pdf out/": false, "zip a.zip a.pdf": false, "ls -lh a.pdf | awk '{print $5}'": false, "ls -l a.pdf 2>&1": false, "pdfinfo a.pdf 2>/dev/null | head": false, "ls a.pdf >/dev/null 2>&1 && echo ok": false, "cp a.pdf out/ || true": false, "cp a.pdf b.pdf && ls -l b.pdf": false, "cd out && ls a.pdf; sha256sum a.pdf": false,
		"ls -l a.pdf": false, "cp a.pdf b.pdf": false, "pdfinfo b.pdf": false, `cp a.pdf "Rossi & Figli; > 2.pdf"`: false, "find . -name a.pdf": false, "find . -name a.pdf -exec python3 x.py {} +": true, "touch a.pdf": false, "cp a.pdf \\\n b/": false, "[ -f a.pdf ] && echo ok": false, `cp "a.pdf` + "`python3 x`" + `" b`: true, "python3 conto.py vendite.csv": false,
	} {
		if got := c.settledPDF("told", command); got != want {
			t.Errorf("%s: %v", command, got)
		}
		if c.settledPDF("other", command) {
			t.Errorf("%s: in another run", command)
		}
	}
}

type settledFiles struct{ files.Workspace }

func (settledFiles) Settled(run string) []string {
	if run == "told" {
		return []string{"a.pdf"}
	}
	return nil
}
