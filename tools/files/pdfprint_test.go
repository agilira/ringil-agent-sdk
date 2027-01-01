// pdfprint_test.go: edit_pdf of pages to print
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
)

// printing is a workspace whose printer makes a page for each line of a page,
// and what it was asked to print.
func printing(t *testing.T, files map[string]string) (dir string, r agent.Registry, asked *[]string) {
	t.Helper()
	dir = resolved(t, tree(t, files))
	asked = new([]string)
	w, err := New(Config{Dirs: []string{dir}, Print: func(_ context.Context, path string, data []byte) (Printed, error) {
		*asked = append(*asked, path)
		if strings.Contains(string(data), "rotta") {
			return Printed{}, errors.New("nothing was printed")
		}
		var drawn []string
		for l := range strings.Lines(string(data)) {
			drawn = append(drawn, "("+strings.TrimSpace(l)+") Tj")
		}
		return Printed{PDF: []byte(onePDF(drawn...)), Said: "Links that do not work in the PDF: 2."}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	r, err = agent.NewRegistry(append(w.ReadTools(), w.WriteTools()...)...)
	if err != nil {
		t.Fatal(err)
	}
	return dir, r, asked
}

func callPDF(t *testing.T, r agent.Registry, in args) agent.ToolResult {
	t.Helper()
	input, _ := json.Marshal(in)
	out, err := r.Execute(t.Context(), agent.ToolCall{ID: "1", Name: "edit_pdf", Input: input})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestEditPDFPrints(t *testing.T) {
	dir, r, asked := printing(t, map[string]string{"listino.html": "Uno\nDue\nTre"})
	out := callPDF(t, r, args{"path": "listino.pdf", "from": from("listino.html")})
	for _, w := range []string{"Created listino.pdf: 3 pages.", "listino.html: Links that do not work in the PDF: 2.", "pages 1, 2, 3", "correct the page it was printed from"} {
		if !strings.Contains(out.Content, w) {
			t.Errorf("no %q in %s", w, out.Content)
		}
	}
	if len(out.Images) == 0 || !slices.Equal(*asked, []string{filepath.Join(dir, "listino.html")}) {
		t.Error(len(out.Images), *asked)
	}
	// the page corrected, over the same PDF
	if err := os.WriteFile(filepath.Join(dir, "listino.html"), []byte("Corretto"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out := callPDF(t, r, args{"path": "listino.pdf", "from": from("listino.html")}); !strings.Contains(out.Content, "Wrote listino.pdf: 1 page.") {
		t.Error(out.Content)
	}
	if got := mustCall(t, r, "read_document", args{"path": "listino.pdf"}); !strings.Contains(got, "Corretto") || strings.Contains(got, "Uno") {
		t.Error(got)
	}
}

// With others, in their order: those printed are the ones to look at.
func TestEditPDFPrintsAmongOthers(t *testing.T) {
	_, r, _ := printing(t, map[string]string{"logo.SVG": "Logo", "vecchio.pdf": onePDF("(Vecchio) Tj")})
	out := callPDF(t, r, args{"path": "insieme.pdf", "from": from("vecchio.pdf", "logo.SVG")})
	if !strings.Contains(out.Content, "2 pages.") || !strings.Contains(out.Content, "as they are now: page 2,") {
		t.Error(out.Content)
	}
}

func TestEditPDFPrintsAndChanges(t *testing.T) {
	_, r, _ := printing(t, map[string]string{"p.html": "Uno\nDue\nTre"})
	stamp := args{"action": "write", "text": "Visto", "pages": "1", "at": "top-right"}
	if out := callPDF(t, r, args{"path": "a.pdf", "from": from("p.html"), "changes": []any{stamp}}); !strings.Contains(out.Content, "pages 1, 2, 3") {
		t.Error(out.Content)
	}
	if out := callPDF(t, r, args{"path": "b.pdf", "from": from("p.html#2-3")}); !strings.Contains(out.Content, "Created b.pdf: 2 pages.") || !strings.Contains(out.Content, "pages 1, 2") {
		t.Error(out.Content)
	}
	out := callPDF(t, r, args{"path": "c.pdf", "from": from("p.html"), "changes": []any{args{"action": "remove", "pages": "1"}, stamp}})
	if !strings.Contains(out.Content, "2 pages.") || !strings.Contains(out.Content, "as they are now: page 1,") {
		t.Error(out.Content)
	}
}

func TestEditPDFPrintRefused(t *testing.T) {
	dir, r, _ := printing(t, map[string]string{"rotta.html": "rotta", "mio.pdf": onePDF("(Mio) Tj"), "p.html": "Uno", "p.docx": "x", "vuota.html": " \n"})
	failCall(t, r, "edit_pdf", args{"path": "a.pdf", "from": from("rotta.html")}, ErrInput)
	failCall(t, r, "edit_pdf", args{"path": "a.pdf", "from": from("vuota.html")}, ErrInput)
	failCall(t, r, "edit_pdf", args{"path": "p.html", "from": from("p.html")}, ErrInput)
	failCall(t, r, "edit_pdf", args{"path": "a.pdf", "from": from("p.docx")}, ErrInput)
	failCall(t, r, "edit_pdf", args{"path": "a.pdf", "from": from("../fuori.html")}, ErrOutside)
	failCall(t, r, "edit_pdf", args{"path": "mio.pdf", "from": from("p.html")}, ErrInput) // the user's
	if _, err := os.Stat(filepath.Join(dir, "a.pdf")); !os.IsNotExist(err) {
		t.Error("a PDF is left of what was not printed")
	}
	// where nothing prints it is said, and the tool does not offer it
	_, w, plain := pdfTools(t, map[string]string{"p.html": "Uno"})
	failCall(t, plain, "edit_pdf", args{"path": "a.pdf", "from": from("p.html")}, ErrInput)
	for _, tool := range w.WriteTools() {
		if strings.Contains(tool.Spec().Description, "@page") {
			t.Error("pages are offered where nothing prints")
		}
	}
}
