// pdf_test.go: edit_pdf, and forms read by read_document
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
)

// onePDF is a PDF of a page for each of the texts drawn.
func onePDF(drawn ...string) string {
	var b strings.Builder
	var kids string
	for i := range drawn {
		kids += fmt.Sprintf("%d 0 R ", 4+2*i)
	}
	b.WriteString("%PDF-1.4\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n")
	fmt.Fprintf(&b, "2 0 obj<</Type/Pages/Kids[%s]/Count %d>>endobj\n3 0 obj<</Type/Font/Subtype/Type1/BaseFont/Helvetica/Encoding/WinAnsiEncoding>>endobj\n", kids, len(drawn))
	for i, d := range drawn {
		d = "BT /F1 12 Tf 50 700 Td " + d + " ET"
		fmt.Fprintf(&b, "%d 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 600 800]/Contents %d 0 R/Resources<</Font<</F1 3 0 R>>>>>>endobj\n", 4+2*i, 5+2*i)
		fmt.Fprintf(&b, "%d 0 obj<</Length %d>>stream\n%s\nendstream endobj\n", 5+2*i, len(d), d)
	}
	b.WriteString("trailer<</Root 1 0 R>>\n%%EOF")
	return b.String()
}

const nameBlank = "(Nome ____________________ data ___/___/_____) Tj"

func pdfTools(t *testing.T, files map[string]string) (string, Workspace, agent.Registry) {
	t.Helper()
	dir := resolved(t, tree(t, files))
	w, err := New(Config{Dirs: []string{dir}})
	if err != nil {
		t.Fatal(err)
	}
	r, err := agent.NewRegistry(append(w.ReadTools(), w.WriteTools()...)...)
	if err != nil {
		t.Fatal(err)
	}
	return dir, w, r
}

type args = map[string]any

func fillOf(values ...string) []any {
	var fields []any
	for i := 0; i < len(values); i += 2 {
		fields = append(fields, args{"name": values[i], "value": values[i+1]})
	}
	return []any{args{"action": "fill", "fields": fields}}
}

func from(paths ...string) []any {
	var out []any
	for _, p := range paths {
		p, pages, _ := strings.Cut(p, "#")
		out = append(out, args{"path": p, "pages": pages})
	}
	return out
}

func TestEditPDF(t *testing.T) {
	dir, _, r := pdfTools(t, map[string]string{"modulo.pdf": onePDF(nameBlank, "(Pagina due) Tj")})
	first, _ := os.ReadFile(filepath.Join(dir, "modulo.pdf"))
	fill := args{"path": "fatto.pdf", "from": from("modulo.pdf"), "changes": fillOf("1.1", "Anna Rossi", "1.2", "7")}
	failCall(t, r, "edit_pdf", fill, ErrNotRead)
	mustCall(t, r, "read_document", args{"path": "modulo.pdf"})
	failCall(t, r, "edit_pdf", fill, ErrNotRead) // read, its blanks not numbered
	if got := mustCall(t, r, "read_document", args{"path": "modulo.pdf", "form": true}); !strings.Contains(got, "Nome {1.1} data {1.2} / {1.3} / {1.4}") {
		t.Fatal(got)
	}
	in, _ := json.Marshal(fill)
	out, err := r.Execute(t.Context(), agent.ToolCall{ID: "1", Name: "edit_pdf", Input: in})
	if err != nil || len(out.Images) == 0 || !strings.Contains(out.Content, "Created fatto.pdf: 2 pages.") || !strings.Contains(out.Content, "page 1") {
		t.Fatalf("%v %d %s", err, len(out.Images), out.Content)
	}
	// its own is changed where it is, its blanks numbered anew
	failCall(t, r, "edit_pdf", args{"path": "fatto.pdf", "from": from("fatto.pdf"), "changes": fillOf("1.1", "x")}, ErrNotRead)
	mustCall(t, r, "edit_pdf", args{"path": "fatto.pdf", "from": from("fatto.pdf"), "changes": []any{args{"action": "write", "text": "Visto", "find": "Pagina due"}}})
	if got := mustCall(t, r, "read_document", args{"path": "fatto.pdf"}); !strings.Contains(got, "Anna Rossi") || !strings.Contains(got, "Visto") {
		t.Error(got)
	}
	if now, _ := os.ReadFile(filepath.Join(dir, "modulo.pdf")); !bytes.Equal(now, first) {
		t.Error("the user's PDF was changed")
	}
}

// What was written wrong is made again from the first PDF, over it.
func TestEditPDFAgain(t *testing.T) {
	_, _, r := pdfTools(t, map[string]string{"modulo.pdf": onePDF(nameBlank)})
	mustCall(t, r, "read_document", args{"path": "modulo.pdf", "form": true})
	mustCall(t, r, "edit_pdf", args{"path": "fatto.pdf", "from": from("modulo.pdf"), "changes": fillOf("1.1", "Anna")})
	if got := mustCall(t, r, "edit_pdf", args{"path": "fatto.pdf", "from": from("modulo.pdf"), "changes": fillOf("1.1", "Zoe")}); !strings.Contains(got, "Wrote fatto.pdf") {
		t.Error(got)
	}
	if got := mustCall(t, r, "read_document", args{"path": "fatto.pdf"}); strings.Contains(got, "Anna") || !strings.Contains(got, "Zoe") {
		t.Error(got)
	}
}

// A PDF of an earlier work is changed further, not made anew over it.
func TestEditPDFKeepsEarlierWork(t *testing.T) {
	dir, _, r := pdfTools(t, map[string]string{"a.pdf": onePDF("(A) Tj")})
	turn := []any{args{"action": "rotate", "pages": "1", "turn": 90}}
	mustCall(t, r, "edit_pdf", args{"path": "c.pdf", "from": from("a.pdf"), "changes": turn})
	w, err := New(Config{Dirs: []string{dir}})
	if err != nil {
		t.Fatal(err)
	}
	if r, err = agent.NewRegistry(append(w.ReadTools(), w.WriteTools()...)...); err != nil {
		t.Fatal(err)
	}
	if got := failCall(t, r, "edit_pdf", args{"path": "c.pdf", "from": from("a.pdf"), "changes": turn}, ErrInput); !strings.Contains(got, "earlier work") {
		t.Error(got)
	}
	mustCall(t, r, "edit_pdf", args{"path": "c.pdf", "from": from("c.pdf"), "changes": turn})
}

// A model that sees no pictures is given none: the run would end there.
func TestBlindModel(t *testing.T) {
	dir := tree(t, map[string]string{"scan.pdf": onePDF("")})
	w, err := New(Config{Dirs: []string{dir}, Blind: true})
	if err != nil {
		t.Fatal(err)
	}
	r, err := agent.NewRegistry(append(w.ReadTools(), w.WriteTools()...)...)
	if err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]args{
		"read_document": {"path": "scan.pdf"},
		"edit_pdf":      {"path": "b.pdf", "from": from("scan.pdf"), "changes": []any{args{"action": "rotate", "pages": "1", "turn": 90}}},
	} {
		raw, _ := json.Marshal(in)
		out, err := r.Execute(t.Context(), agent.ToolCall{ID: "1", Name: name, Input: raw})
		if err != nil || len(out.Images) != 0 || !strings.Contains(strings.ToLower(out.Content), "tell the user") {
			t.Errorf("%s: %v %s", name, err, out.Content)
		}
	}
}

// The user's PDFs are never written, nor one of ours that they saved again.
func TestEditPDFKeepsTheUsers(t *testing.T) {
	dir, w, r := pdfTools(t, map[string]string{"a.pdf": onePDF("(A) Tj"), "b.pdf": onePDF("(B) Tj")})
	turn := []any{args{"action": "rotate", "pages": "1", "turn": 90}}
	mustCall(t, r, "read_document", args{"path": "a.pdf"})
	failCall(t, r, "edit_pdf", args{"path": "a.pdf", "from": from("a.pdf"), "changes": turn}, ErrInput)
	failCall(t, r, "edit_pdf", args{"path": "a.pdf", "from": from("b.pdf"), "changes": turn}, ErrInput)
	mustCall(t, r, "edit_pdf", args{"path": "c.pdf", "from": from("a.pdf"), "changes": turn})
	c := filepath.Join(dir, "c.pdf")
	data, _ := os.ReadFile(c)
	if err := os.WriteFile(c, append(data, "\n% saved by another program\n%%EOF\n"...), 0o600); err != nil {
		t.Fatal(err)
	}
	failCall(t, r, "edit_pdf", args{"path": "c.pdf", "from": from("c.pdf"), "changes": turn}, ErrInput)
	// a copy made for the change is changed where it is
	copied, err := w.CopyNew(t.Context(), filepath.Join(dir, "a.pdf"), "copia.pdf")
	if err != nil {
		t.Fatal(err)
	}
	mustCall(t, r, "edit_pdf", args{"path": copied, "from": from(copied), "changes": turn})
}

func TestEditPDFPages(t *testing.T) {
	_, _, r := pdfTools(t, map[string]string{"a.pdf": onePDF("(Uno) Tj", "(Due) Tj", "(Tre) Tj"), "b.pdf": onePDF("(Altro) Tj")})
	mustCall(t, r, "edit_pdf", args{"path": "parte.pdf", "from": from("a.pdf#2-3")})
	if got := mustCall(t, r, "read_document", args{"path": "parte.pdf"}); strings.Contains(got, "Uno") || !strings.Contains(got, "Due") {
		t.Error(got)
	}
	got := mustCall(t, r, "edit_pdf", args{"path": "nuovi/insieme.pdf", "from": from("b.pdf", "a.pdf#3,1"), "changes": []any{args{"action": "write", "text": "Allegato", "at": "top", "pages": "2"}}})
	if !strings.Contains(got, "3 pages") || !strings.Contains(got, "Attached, as they are now: page 2, each cut in parts") {
		t.Error(got)
	}
	got = mustCall(t, r, "read_document", args{"path": "nuovi/insieme.pdf"})
	if a, b := strings.Index(got, "Altro"), strings.Index(got, "Allegato"); a < 0 || b < a {
		t.Error(got)
	}
}

func TestEditPDFPicture(t *testing.T) {
	var b bytes.Buffer
	m := image.NewNRGBA(image.Rect(0, 0, 60, 20))
	for x := range 40 {
		m.Pix[4*x+3] = 255 // a line of ink
	}
	if err := png.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	_, _, r := pdfTools(t, map[string]string{"a.pdf": onePDF("(Firma) Tj"), "firma.png": b.String(), "nota.txt": "ciao"})
	sign := func(picture string) args {
		return args{"path": "firmato.pdf", "from": from("a.pdf"), "changes": []any{args{"action": "picture", "path": picture, "find": "Firma"}}}
	}
	mustCall(t, r, "edit_pdf", sign("firma.png"))
	failCall(t, r, "edit_pdf", sign("nota.txt"), ErrInput)
	failCall(t, r, "edit_pdf", sign(""), ErrInput)
	failCall(t, r, "edit_pdf", sign("manca.png"), ErrNotFound)
}

func TestEditPDFRefused(t *testing.T) {
	_, _, r := pdfTools(t, map[string]string{"a.pdf": onePDF(nameBlank), "rotto.pdf": "%PDF-1.4 ciao", "x.txt": "x"})
	turn := []any{args{"action": "rotate", "pages": "1", "turn": 90}}
	for want, in := range map[string]args{
		"writes .pdf":   {"path": "a.docx", "from": from("a.pdf"), "changes": turn},
		"takes .pdf":    {"path": "b.pdf", "from": from("x.txt"), "changes": turn},
		"the same PDF":  {"path": "b.pdf", "from": from("a.pdf")},
		"one whole PDF": {"path": "b.pdf", "from": from("a.pdf", "a.pdf"), "changes": fillOf("1.1", "x")},
		"no page 4":     {"path": "b.pdf", "from": from("a.pdf#4")},
		"PDF":           {"path": "b.pdf", "from": from("rotto.pdf"), "changes": turn},
	} {
		if got := failCall(t, r, "edit_pdf", in, ErrInput); !strings.Contains(got, want) {
			t.Errorf("%s: %s", want, got)
		}
	}
}
