// pdf_test.go: edit_pdf, and forms read by read_document
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/pdf"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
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

// A PDF made to weigh less is a new one, and what it weighs is said.
func TestEditPDFLighter(t *testing.T) {
	heavy := onePDF(strings.Repeat("(parole) Tj ", 4000))
	dir, w, r := pdfTools(t, map[string]string{"a.pdf": heavy})
	lighter := args{"path": "b.pdf", "from": from("a.pdf"), "changes": []any{args{"action": "lighten", "under": 100}}}
	failCall(t, r, "edit_pdf", lighter, ErrInput) // light enough already
	lighter["changes"] = []any{args{"action": "lighten"}}
	if got := mustCall(t, r, "edit_pdf", lighter); !strings.Contains(got, "It weighs ") {
		t.Error(got)
	}
	made, err := os.Stat(filepath.Join(dir, "b.pdf"))
	was, _ := os.ReadFile(filepath.Join(dir, "a.pdf"))
	if err != nil || made.Size() > int64(len(heavy))/4 || string(was) != heavy {
		t.Errorf("%v: %v", err, made)
	}
	// told that it is as light as it can be, the run is not to try otherwise
	if w.Settled("") != nil {
		t.Error("settled before it was told")
	}
	if got := failCall(t, r, "edit_pdf", args{"path": "c.pdf", "from": from("b.pdf"), "changes": []any{args{"action": "lighten"}}}, ErrInput); !strings.Contains(got, "without touching what is written") || !slices.Equal(w.Settled(""), []string{"b.pdf"}) || w.Settled("another") != nil {
		t.Error(got)
	}
}

// grainy is a PDF whose picture weighs less only when it is seen worse.
func grainy(t *testing.T) string {
	t.Helper()
	var b bytes.Buffer
	m := image.NewRGBA(image.Rect(0, 0, 600, 400))
	for i := range m.Pix {
		m.Pix[i] = uint8(i/4%600/3 + i*7919%23)
	}
	if err := jpeg.Encode(&b, m, &jpeg.Options{Quality: 75}); err != nil {
		t.Fatal(err)
	}
	draws := "q 288 0 0 192 50 300 cm /I Do Q"
	return "%PDF-1.4\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1>>endobj\n" +
		"3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 400 600]/Contents 4 0 R/Resources<</XObject<</I 5 0 R>>>>>>endobj\n" +
		fmt.Sprintf("4 0 obj<</Length %d>>stream\n%s\nendstream endobj\n", len(draws), draws) +
		fmt.Sprintf("5 0 obj<</Type/XObject/Subtype/Image/Width 600/Height 400/BitsPerComponent 8/ColorSpace/DeviceRGB/Filter/DCTDecode/Length %d>>stream\n%s\nendstream endobj\ntrailer<</Root 1 0 R/Size 6>>\n%%%%EOF", b.Len(), b.String())
}

// A limit is the user's own, or what was offered to them before: one made up
// is not taken, and the PDF is not given seen worse unasked.
func TestLighterOnlyAsAsked(t *testing.T) {
	data := grainy(t)
	dir, _, r := pdfTools(t, map[string]string{"a.pdf": data})
	in, _ := json.Marshal(args{"path": "b.pdf", "from": from("a.pdf"), "changes": []any{args{"action": "lighten", "under": 30}}})
	call := agent.ToolCall{ID: "1", Name: "edit_pdf", Input: in}
	conv := agent.NewConversation()
	for _, c := range []struct {
		said    string
		written bool
	}{{"alleggerisci a.pdf", false}, {"sì, va bene", true}} {
		p := fake.New(fake.Step{Calls: []agent.ToolCall{call}}, fake.Step{Calls: []agent.ToolCall{call}}, fake.Reply("fatto"))
		a, err := agent.New(agent.Config{Provider: p, Tools: r, Approve: func(context.Context, agent.ToolCall, agent.ToolSpec) (agent.Decision, error) {
			return agent.Allow(), nil
		}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := a.Run(t.Context(), conv, agent.UserText(c.said)); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dir, "b.pdf")); (err == nil) != c.written {
			t.Errorf("%s: written %v, %q", c.said, err == nil, conv.Messages()[len(conv.Messages())-2].Result.Content)
		}
	}
	// another PDF's offer is not this one's, nor is a weight the file has
	if err := os.WriteFile(filepath.Join(dir, "c.pdf"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	in, _ = json.Marshal(args{"path": "d.pdf", "from": from("c.pdf"), "changes": []any{args{"action": "lighten", "under": 30}}})
	call.Input = in
	for said, conv := range map[string]agent.Conversation{"no, alleggerisci invece c.pdf": conv, "alleggerisci c.pdf, che è da 40 MB": agent.NewConversation()} {
		a, _ := agent.New(agent.Config{Provider: fake.New(fake.Step{Calls: []agent.ToolCall{call}}, fake.Reply("fatto")), Tools: r, Approve: func(context.Context, agent.ToolCall, agent.ToolSpec) (agent.Decision, error) {
			return agent.Allow(), nil
		}})
		if _, err := a.Run(t.Context(), conv, agent.UserText(said)); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dir, "d.pdf")); err == nil {
			t.Errorf("%s: written", said)
		}
	}
}

func TestSaysWeight(t *testing.T) {
	for said, under := range map[string]int{
		"sotto 1 mega": 1000, "max 500KB": 500, "da 10 kb": 10, "less than 2 MB": 2048, "5 megs": 5000, "2 meg": 1900, "5 Mbyte": 5000, "500kbyte": 500,
		"5 Mio": 5000, "0,5 GB": 500_000, "2 000 000 byte": 2000, "5 МБ": 5000, "5兆": 5000, "1.500 KB": 1500, "1.5 MB": 1500, "sotto il mega": 1000, "mezzo mega": 500, "tra 2MB e 3MB": 3000,
		"sotto i due mega": 2000, "massimo cinque mega": 5000, "under five megabytes": 5000, "cento kilobyte": 100, "2 mega e mezzo": 2500, "max MB 2": 2000, "(due mega al massimo)": 2000, "5 mégas": 5000, "5 мегабайт": 5000, "1/2 MB": 500, "sotto 2 MB": 1500,
		strings.Repeat("è", 30) + " due mega": 2000,
	} {
		if !saysWeight(said, under, 1_000_000_000_000) {
			t.Errorf("%q does not say %d", said, under)
		}
	}
	for said, under := range map[string]int{"alleggerisci questo PDF da 40 MB": 30, "lungo 3 m": 30, "Megastore.pdf": 30, "listino 5k.pdf": 30, "fammi 30 copie": 30, "scansione30.pdf": 30, "sotto 1 MB": 300, "alleggerisci volantino.pdf": 48, "alleggerisci il mio PDF": 500, "let's go": 400_000, "Megastore.pdf sotto": 500, "un mega catalogo": 400, "è da 40 MB": 20_000, "da 38 mega": 30_000, "5 megapixel": 4000,
		"2 mega e mezzo": 1200,
		strings.Repeat("01/12/2026 ", 3000) + "3 MB": 30, strings.Repeat("1/", 20_000) + "2 MB": 30, strings.Repeat("due mega ", 10_000): 30, "è un documento da pochi mega": 48, "2//": 1, "": 30} {
		if saysWeight(said, under, 40_000_000) {
			t.Errorf("%q says %d", said, under)
		}
	}
}

// Put together or cut, a PDF is written though it cannot weigh less; one made
// before is not lost under what it is put together in.
func TestLighterOfOthers(t *testing.T) {
	for _, under := range []int{0, 1, 5000} {
		_, w, r := pdfTools(t, map[string]string{"a.pdf": onePDF("(Uno) Tj", "(Due) Tj"), "b.pdf": onePDF("(Tre) Tj")})
		light := []any{args{"action": "lighten", "under": under}}
		mustCall(t, r, "edit_pdf", args{"path": "uniti.pdf", "from": from("a.pdf", "b.pdf"), "changes": light})
		mustCall(t, r, "edit_pdf", args{"path": "prima.pdf", "from": from("a.pdf#1"), "changes": light})
		if got := mustCall(t, r, "read_document", args{"path": "uniti.pdf"}); !strings.Contains(got, "Tre") || w.Settled("") != nil {
			t.Error(under, got)
		}
	}
	_, _, r := pdfTools(t, map[string]string{"a.pdf": onePDF("(Uno) Tj"), "b.pdf": onePDF("(Tre) Tj") + pdfMade})
	failCall(t, r, "edit_pdf", args{"path": "b.pdf", "from": from("a.pdf", "b.pdf")}, ErrInput)
	failCall(t, r, "edit_pdf", args{"path": "b.pdf", "from": from("b.pdf#1")}, ErrInput)
	// nor once the run has changed it
	mustCall(t, r, "edit_pdf", args{"path": "b.pdf", "from": from("b.pdf"), "changes": []any{args{"action": "rotate", "turn": 90}}})
	failCall(t, r, "edit_pdf", args{"path": "b.pdf", "from": from("b.pdf#1")}, ErrInput)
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

// A PDF made on the way to another is not left beside it; one of the user's, one
// they named and one only a part was taken of are.
func TestEditPDFLeavesNoStep(t *testing.T) {
	write := []any{args{"action": "write", "text": "Visto", "at": "top", "pages": "1"}}
	keep := []any{args{"action": "keep", "pages": "1"}}
	for name, c := range map[string]struct {
		said    string
		changes []any
		left    bool
	}{
		"step":   {"togli la pagina 2 di a.pdf e scrivi Visto", write, false},
		"named":  {"fai Corto.pdf senza la pagina 2, e poi una copia con scritto Visto", write, true},
		"a part": {"togli la pagina 2, e dammi la prima a parte", keep, true},
	} {
		dir, _, r := pdfTools(t, map[string]string{"a.pdf": onePDF("(A) Tj", "(B) Tj", "(C) Tj")})
		call := func(from1, to string, changes []any) agent.ToolCall {
			in, _ := json.Marshal(args{"path": to, "from": from(from1), "changes": changes})
			return agent.ToolCall{ID: to, Name: "edit_pdf", Input: in}
		}
		p := fake.New(fake.Step{Calls: []agent.ToolCall{call("a.pdf", "corto.pdf", []any{args{"action": "remove", "pages": "2"}})}},
			fake.Step{Calls: []agent.ToolCall{call("corto.pdf", "fatto.pdf", c.changes)}}, fake.Reply("fatto"))
		a, err := agent.New(agent.Config{Provider: p, Tools: r, Approve: func(context.Context, agent.ToolCall, agent.ToolSpec) (agent.Decision, error) {
			return agent.Allow(), nil
		}})
		if err != nil {
			t.Fatal(err)
		}
		conv := agent.NewConversation()
		if _, err := a.Run(t.Context(), conv, agent.UserText(c.said)); err != nil {
			t.Fatal(err)
		}
		there := func(n string) bool { _, err := os.Stat(filepath.Join(dir, n)); return err == nil }
		if there("corto.pdf") != c.left || !there("a.pdf") || !there("fatto.pdf") {
			t.Errorf("%s: %v %v %v: %v", name, there("corto.pdf"), there("a.pdf"), there("fatto.pdf"), conv.Messages()[len(conv.Messages())-2].Result)
		}
	}
}

// The comment of edit_pdf is one note, that read_document says; and a PDF that
// has one is still edit_pdf's.
func TestEditPDFComments(t *testing.T) {
	dir, _, r := pdfTools(t, map[string]string{"a.pdf": onePDF("(Durata tre anni) Tj")})
	out := mustCall(t, r, "edit_pdf", args{"from": from("a.pdf"), "path": "b.pdf", "changes": []any{args{"action": "comment", "find": "tre anni", "text": "cinque?"}}})
	data, err := os.ReadFile(filepath.Join(dir, "b.pdf")) // #nosec G304 -- a test's file
	if err != nil || bytes.Count(data, []byte("/NM")) != 1 || !bytes.HasSuffix(KeepMade(data, []byte("x")), []byte(pdfMade)) || len(KeepMade([]byte("y"), []byte("x"))) != 1 {
		t.Fatal(out, err)
	}
	said := mustCall(t, r, "read_document", args{"path": "b.pdf"})
	if !strings.Contains(said, `- page 1, highlighted "tre anni", comment "cinque?", author "Ringil"`) {
		t.Error(said)
	}
}

// The person notes a PDF of edit_pdf: made anew from the first one, their note
// would go.
func TestEditPDFKeepsThePersonsNotes(t *testing.T) {
	dir, _, r := pdfTools(t, map[string]string{"a.pdf": onePDF("(Durata tre anni) Tj")})
	comment := func(of, text string) args {
		return args{"from": from(of), "path": "b.pdf", "changes": []any{args{"action": "comment", "find": "tre anni", "text": text}}}
	}
	mustCall(t, r, "edit_pdf", comment("a.pdf", "cinque?"))
	data, err := os.ReadFile(filepath.Join(dir, "b.pdf")) // #nosec G304 -- a test's file
	if err != nil {
		t.Fatal(err)
	}
	noted, err := pdf.Annotate(t.Context(), bytes.NewReader(data), int64(len(data)), pdf.NotesChange{Add: []pdf.Note{{Page: 1, Kind: pdf.Area, Rect: pdf.Rect{10, 10, 90, 90}}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.pdf"), KeepMade(data, noted.Data), 0o600); err != nil {
		t.Fatal(err)
	}
	failCall(t, r, "edit_pdf", comment("a.pdf", "sei?"), ErrInput)
	mustCall(t, r, "edit_pdf", comment("b.pdf", "sei?"))
	if said := mustCall(t, r, "read_document", args{"path": "b.pdf"}); !strings.Contains(said, "on its pages: 3.") || !strings.Contains(said, "a box at the top-left") {
		t.Error(said)
	}
}

// Notes as long as can be leave the PDF's own text in what is read first.
func TestReadDocumentBoundsNotes(t *testing.T) {
	var c pdf.NotesChange
	for range 60 {
		c.Add = append(c.Add, pdf.Note{Page: 1, Kind: pdf.Area, Rect: pdf.Rect{10, 10, 90, 90}, Text: strings.Repeat("\u202e", 5000)})
	}
	data := []byte(onePDF("(Durata tre anni) Tj"))
	noted, err := pdf.Annotate(t.Context(), bytes.NewReader(data), int64(len(data)), c)
	if err != nil {
		t.Fatal(err)
	}
	_, _, r := pdfTools(t, map[string]string{"a.pdf": string(noted.Data)})
	said := mustCall(t, r, "read_document", args{"path": "a.pdf"})
	if len(said) > maxNotesText+2000 || !strings.Contains(said, "more notes]") || !strings.Contains(said, "Durata tre anni") {
		t.Error(len(said), said[max(0, len(said)-300):])
	}
}
