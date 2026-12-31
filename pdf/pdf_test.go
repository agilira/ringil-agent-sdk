// pdf_test.go: PDFs changed
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"bytes"
	"context"
	stderrors "errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/document"
)

// built is a PDF of the objects given, from 1; the first is its catalog.
func built(objects ...string) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n")
	offs := make([]int, len(objects))
	for i, o := range objects {
		offs[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	at := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, at)
	return b.Bytes()
}

// letters is a PDF of a page for each letter, with the letter on it.
func letters(said string) []byte {
	var kids []string
	objects := []string{"<< /Type /Catalog /Pages 2 0 R >>", "", "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"}
	for _, l := range said {
		kids = append(kids, fmt.Sprintf("%d 0 R", len(objects)+1))
		text := fmt.Sprintf("BT /F1 40 Tf 72 700 Td (page %c) Tj ET", l)
		objects = append(objects,
			fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents %d 0 R /Resources << /Font << /F1 3 0 R >> >> >>", len(objects)+2),
			fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(text), text))
	}
	objects[1] = fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(kids))
	return built(objects...)
}

// form is a PDF of two pages with a field of each kind; more is put in its
// catalog's form.
func form(more ...string) []byte {
	page := func(notes string) string {
		return "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Annots [" + notes + "] >>"
	}
	field := func(page, y int, rest string) string {
		return fmt.Sprintf("<< /Type /Annot /Subtype /Widget /F 4 /P %d 0 R /Rect [72 %d 300 %d] /DA (/Helv 12 Tf 0 g) %s >>", page, y, y+20, rest)
	}
	look := func(on string) string { return "/AS /Off /AP << /N << /" + on + " 14 0 R /Off 14 0 R >> >>" }
	return built(
		"<< /Type /Catalog /Pages 2 0 R /AcroForm << /Fields [5 0 R 6 0 R 7 0 R 8 0 R 11 0 R 12 0 R 13 0 R 15 0 R "+strings.Join(more, " ")+"] /DA (/Helv 12 Tf 0 g) /DR << /Font << /Helv << /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >> >> >> >> >>",
		"<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 >>",
		page("5 0 R 6 0 R 7 0 R 9 0 R 10 0 R 11 0 R 12 0 R 15 0 R"),
		page("13 0 R"),
		field(3, 700, "/FT /Tx /T (nome) /TU (Nome e cognome)"),
		field(3, 670, "/FT /Tx /T (cap) /MaxLen 5"),
		field(3, 640, "/FT /Btn /T (privacy) "+look("Si")),
		"<< /FT /Btn /Ff 49152 /T (paga) /Kids [9 0 R 10 0 R] >>",
		field(3, 610, "/Parent 8 0 R "+look("carta")),
		field(3, 580, "/Parent 8 0 R "+look("bonifico")),
		field(3, 550, "/FT /Ch /Ff 131072 /T (paese) /Opt [[(IT) (Italia)] [(FR) (Francia)]]"),
		field(3, 520, "/FT /Ch /Ff 2097152 /T (lingue) /Opt [(it) (fr) (de)] /V [(it) (fr)] /I [0 1]"),
		field(4, 700, "/FT /Tx /T (segreto) /V (IBAN-SEGRETO)"),
		"<< /Type /XObject /Subtype /Form /BBox [0 0 20 20] /Length 0 >>\nstream\n\nendstream",
		field(3, 490, "/FT /Tx /Ff 1 /T (protocollo) /V (77) /AA << /C << /S /JavaScript /JS (1) >> >>"),
	)
}

func edit(t *testing.T, data []byte, changes ...Change) (Result, error) {
	t.Helper()
	was := bytes.Clone(data)
	r, err := Edit(t.Context(), bytes.NewReader(data), int64(len(data)), changes, Options{})
	if !bytes.Equal(was, data) {
		t.Fatal("what was given changed")
	}
	if err != nil && r.Data != nil {
		t.Fatal("a file with an error")
	}
	return r, err
}

// pagesOf are the letters of data's pages.
func pagesOf(t *testing.T, data []byte) string {
	t.Helper()
	d, err := document.Read(bytes.NewReader(data), int64(len(data)), "x.pdf", document.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	for part := range strings.SplitSeq(d.Text, "page ") {
		if len(part) > 0 && !strings.HasPrefix(part, "##") {
			out.WriteByte(part[0])
		}
	}
	return out.String()
}

func to(n int) *int { return &n }

func TestPages(t *testing.T) {
	for name, c := range map[string]struct {
		changes []Change
		want    string
		changed []int
	}{
		"to the start":   {[]Change{{Action: "move", Pages: "5", After: to(0)}}, "EABCD", []int{1}},
		"after another":  {[]Change{{Action: "move", Pages: "4", After: to(1)}}, "ADBCE", []int{2}},
		"to the end":     {[]Change{{Action: "move", Pages: "1", After: to(5)}}, "BCDEA", []int{5}},
		"as said":        {[]Change{{Action: "move", Pages: "3,1", After: to(4)}}, "BDCAE", []int{3, 4}},
		"removed":        {[]Change{{Action: "remove", Pages: "2, 4-5"}}, "AC", nil},
		"kept":           {[]Change{{Action: "keep", Pages: "2-3"}}, "BC", nil},
		"one after one":  {[]Change{{Action: "remove", Pages: "1"}, {Action: "rotate", Pages: "1", Turn: 90}, {Action: "move", Pages: "1", After: to(2)}}, "CBDE", []int{2}},
		"all are turned": {[]Change{{Action: "rotate", Pages: "all", Turn: 180}}, "ABCDE", []int{1, 2, 3, 4, 5}},
	} {
		r, err := edit(t, letters("ABCDE"), c.changes...)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got := pagesOf(t, r.Data); got != c.want || !slices.Equal(r.Pages, c.changed) || r.Count != len(c.want) {
			t.Errorf("%s: %s, changed %v of %d", name, got, r.Pages, r.Count)
		}
	}
}

// Turns add up, and how a page turned already is now is said.
func TestTurnedTwice(t *testing.T) {
	quarter := Change{Action: "rotate", Pages: "2-3", Turn: 90}
	first, err := edit(t, letters("ABCDE"), quarter)
	if err != nil || len(first.Notes) != 0 {
		t.Fatal(err, first.Notes)
	}
	for name, c := range map[string]struct {
		changes []Change
		want    []string
	}{
		"straight again": {[]Change{{Action: "rotate", Pages: "3", Turn: 270}}, []string{"Turned 90 degrees before this, and 0 now: page 3."}},
		"some more":      {[]Change{{Action: "rotate", Pages: "all", Turn: 90}}, []string{"Turned 90 degrees before this, and 180 now: pages 2, 3."}},
		"in two changes": {[]Change{{Action: "rotate", Pages: "3", Turn: 90}, {Action: "rotate", Pages: "2-3", Turn: 90}},
			[]string{"and 180 now: page 2.", "and 270 now: page 3."}},
		"and moved":          {[]Change{{Action: "rotate", Pages: "3"}, {Action: "move", Pages: "3", After: to(0)}}, []string{"and 180 now: page 1."}},
		"others removed":     {[]Change{{Action: "remove", Pages: "1"}, {Action: "rotate", Pages: "2"}, {Action: "remove", Pages: "1"}}, []string{"and 180 now: page 1."}},
		"one that was right": {[]Change{{Action: "rotate", Pages: "1"}}, nil},
	} {
		r, err := edit(t, first.Data, c.changes...)
		if err != nil || len(r.Notes) != len(c.want) {
			t.Errorf("%s: %v %q", name, err, r.Notes)
			continue
		}
		for i, want := range c.want {
			if !strings.Contains(r.Notes[i], want) {
				t.Errorf("%s: %q, not %q", name, r.Notes[i], want)
			}
		}
	}
}

func TestPagesRefused(t *testing.T) {
	for want, c := range map[string]Change{
		"no page 9":             {Action: "remove", Pages: "9"},
		"no page 0":             {Action: "remove", Pages: "0"},
		"not a page":            {Action: "keep", Pages: "due"},
		"such as 3-5":           {Action: "keep", Pages: "3-1"},
		"Say which pages":       {Action: "rotate", Turn: 90},
		"at least one page":     {Action: "remove", Pages: "all"},
		"90, 180 or 270":        {Action: "rotate", Pages: "1", Turn: 45},
		"among those moved":     {Action: "move", Pages: "1-2", After: to(2)},
		"which puts them":       {Action: "move", Pages: "1"},
		"no such change":        {Action: "paint"},
		"Say the fields":        {Action: "fill"},
		"has no fields to fill": {Action: "fill", Fields: []Value{{"nome", "x"}}},
		"Nothing was written":   {Action: "remove", Pages: "7"},
	} {
		changes := []Change{c}
		if want == "Nothing was written" {
			changes = []Change{{Action: "remove", Pages: "1"}, c}
		}
		if _, err := edit(t, letters("ABC"), changes...); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}
}

func formOf(t *testing.T, data []byte) map[string]Field {
	t.Helper()
	f, err := ReadForm(t.Context(), bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]Field{}
	for _, x := range f.Fields {
		out[x.Name] = x
	}
	return out
}

func TestReadForm(t *testing.T) {
	f := formOf(t, form())
	for _, want := range []Field{
		{Name: "nome", Label: "Nome e cognome", Kind: Text, Page: 1},
		{Name: "privacy", Kind: Box, Page: 1},
		{Name: "paga", Kind: Choice, Page: 1, Options: []string{"carta", "bonifico"}},
		{Name: "paese", Kind: Choice, Page: 1, Options: []string{"Italia", "Francia"}},
		{Name: "lingue", Kind: Choice, Page: 1, Options: []string{"it", "fr", "de"}, Value: "it, fr"},
		{Name: "protocollo", Kind: Text, Page: 1, Value: "77", Fixed: true, Computed: true},
		{Name: "segreto", Kind: Text, Page: 2, Value: "IBAN-SEGRETO"},
	} {
		if got := f[want.Name]; !reflect.DeepEqual(got, want) {
			t.Errorf("%+v, not %+v", got, want)
		}
	}
	if len(f) != 8 {
		t.Errorf("%d fields", len(f))
	}
}

// holds checks the values of data's fields.
func holds(t *testing.T, data []byte, values ...Value) {
	t.Helper()
	f := formOf(t, data)
	for _, v := range values {
		if f[v.Name].Value != v.Value {
			t.Errorf("%s: %q, not %q", v.Name, f[v.Name].Value, v.Value)
		}
	}
}

func TestFill(t *testing.T) {
	values := []Value{{"nome", "Città è 100 €"}, {"cap", "00100"}, {"privacy", "yes"}, {"paga", "bonifico"}, {"paese", "Francia"}, {"lingue", "de"}}
	r, err := edit(t, form(), Change{Action: "fill", Fields: values})
	if err != nil {
		t.Fatal(err)
	}
	holds(t, r.Data, append(values, Value{"segreto", "IBAN-SEGRETO"})...)
	if !slices.Equal(r.Pages, []int{1}) {
		t.Errorf("changed %v", r.Pages)
	}
	r, err = edit(t, r.Data, Change{Action: "fill", Fields: []Value{{"privacy", "no"}, {"nome", ""}, {"paga", "carta"}}})
	if err != nil {
		t.Fatal(err)
	}
	holds(t, r.Data, Value{"privacy", ""}, Value{"nome", ""}, Value{"paga", "carta"}, Value{"cap", "00100"})
}

// A field is written whole or not at all (30/12: the engine cuts a text to
// the field's length and says nothing).
func TestFillRefused(t *testing.T) {
	for want, v := range map[string]Value{
		"takes 5 characters at most": {"cap", "00100-Roma"},
		"seen cut. About 3":          {"nome", "Anna Maria dei Conti Guidi di Romena e Poppi della Valle"},
		"yes or no":                  {"privacy", "certo"},
		"carta, bonifico":            {"paga", "contanti"},
		"Italia, Francia":            {"paese", "Spagna"},
		"only shown":                 {"protocollo", "1"},
		`nearest names: "nome"`:      {"nome completo", "Anna"},
	} {
		_, err := edit(t, form(), Change{Action: "fill", Fields: []Value{v}})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}
	if _, err := edit(t, form(), Change{Action: "fill", Fields: []Value{{"nome", "a"}, {"nome", "b"}}}); err == nil {
		t.Error("a field twice")
	}
}

// A page sent away takes with it what was written on it.
func TestRemovedPageLeavesNothing(t *testing.T) {
	r, err := edit(t, form(), Change{Action: "keep", Pages: "1"})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(r.Data, []byte("IBAN-SEGRETO")) {
		t.Error("the value of a field on the page removed is still in the file")
	}
	if f := formOf(t, r.Data); len(f) != 7 {
		t.Errorf("%+v", f)
	}
}

func TestSigned(t *testing.T) {
	sign := func(value string) []byte {
		b := form("16 0 R")
		b = bytes.Replace(b, []byte("xref\n"), []byte("16 0 obj\n<< /FT /Sig /T (firma) "+value+" >>\nendobj\nxref\n"), 1)
		return bytes.Replace(b, []byte("startxref\n"), []byte("startxref\n9"), 1) // its table is made again by the engine
	}
	turn := []Change{{Action: "rotate", Pages: "1", Turn: 90}}
	signed := sign("/V << /Type /Sig /Filter /Adobe.PPKLite /SubFilter /adbe.pkcs7.detached /ByteRange [0 1 2 3] /Contents <3080> >>")
	if _, err := edit(t, signed, turn...); !errors.HasCode(err, ErrSigned) {
		t.Fatalf("%v", err)
	}
	r, err := Edit(context.Background(), bytes.NewReader(signed), int64(len(signed)), turn, Options{Unsign: true})
	if err != nil || len(r.Notes) != 2 || !strings.Contains(r.Notes[0], "damaged") || !strings.Contains(r.Notes[1], "signature") {
		t.Fatalf("%v %v", err, r.Notes)
	}
	if _, err := edit(t, sign(""), turn...); err != nil {
		t.Errorf("a field yet to be signed: %v", err)
	}
}

func TestNotAPDF(t *testing.T) {
	for _, b := range [][]byte{nil, []byte("ciao"), letters("AB")[:200]} {
		if _, err := edit(t, b, Change{Action: "keep", Pages: "1"}); err == nil {
			t.Errorf("%d bytes changed", len(b))
		}
	}
}

func TestCanceledContextReturnsImmediately(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	data := letters("A")
	if _, err := Edit(ctx, bytes.NewReader(data), int64(len(data)), []Change{{Action: "keep", Pages: "1"}}, Options{}); !stderrors.Is(err, context.Canceled) {
		t.Fatalf("Edit err = %v, want context.Canceled", err)
	}
	if _, err := ReadForm(ctx, bytes.NewReader(data), int64(len(data))); !stderrors.Is(err, context.Canceled) {
		t.Fatalf("ReadForm err = %v, want context.Canceled", err)
	}
}

func TestNearestAndMissedDeduplicateNonAdjacent(t *testing.T) {
	got := nearest("foo", []string{"foo_a", "bar", "foo_a"})
	if strings.Join(got, ",") != `"foo_a","bar"` {
		t.Fatalf("nearest = %v, want [\"foo_a\" \"bar\"]", got)
	}
	err := missed([]*asked{{Value: Value{Name: "sel", Value: "bad"}, found: true, done: false, options: []string{"x", "y", "x"}}}, []string{"sel"})
	if err == nil || !strings.Contains(err.Error(), "x, y.") {
		t.Fatalf("missed = %v, want options 'x, y.'", err)
	}
}

// A sum that a script of the form's works out is said: no script runs here.
func TestSumsAreSaid(t *testing.T) {
	r, err := edit(t, form(), Change{Action: "fill", Fields: []Value{{"nome", "Anna"}}})
	if err != nil || len(r.Notes) != 1 || !strings.Contains(r.Notes[0], "protocollo") {
		t.Errorf("%v %v", err, r.Notes)
	}
}
