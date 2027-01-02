// pdfletters_test.go: pages whose letters are drawn one by one
//
// Copyright (c) 2027 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package document

import (
	"bytes"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
)

// widths are those of Helvetica, for the letters of these pages.
var widths = map[rune]int{'i': 222, 'l': 222, 't': 278, 'f': 278, 'r': 333, '-': 333, 'c': 500, 's': 500, 'z': 500, 'k': 500, 'm': 833, 'C': 722, 'R': 722, 'T': 611, '.': 278, ',': 278, '/': 278, ':': 278, 'O': 778}

// letters draws text as web pages are printed: each letter by itself, where
// the one before ends, and nothing for a space.
func letters(x, y, size float64, text string, wide func(rune) int) string {
	var b strings.Builder
	for _, r := range text {
		w := wide(r)
		if r != ' ' {
			fmt.Fprintf(&b, "BT /F1 %g Tf %.4f %g Td <%02X> Tj ET\n", size, x, y, code(r))
		}
		x += float64(w) * size / 1000
	}
	return b.String()
}

// code is how the page writes r: itself, or one of those of foreign.
func code(r rune) int {
	if i := strings.IndexRune(foreign, r); i >= 0 {
		return 0x41 + len([]rune(foreign[:i]))
	}
	return int(r)
}

// foreign are the letters that the font is told to have in the place of A, B, C…
const foreign = "שלוםעברית中文字漢日本語"

func helvetica(r rune) int {
	switch w, ok := widths[r]; {
	case ok:
		return w
	case r == ' ':
		return 278
	}
	return 556
}

// shortRows is a page with text at the left, in rows, and little at the
// right: the engine takes it for one written from top to bottom.
func shortRows(rows []string, size float64, wide func(rune) int) string {
	var b strings.Builder
	for i, row := range rows {
		b.WriteString(letters(60, 700-float64(i)*size*1.1, size, row, wide))
	}
	return b.String() + letters(500, 700, size, "ab", helvetica)
}

// withForeign is pdfOf with a font that has the foreign letters, wide each.
func withForeign(wide int, contents string) []byte {
	var cmap, all strings.Builder
	n := 0
	for _, r := range foreign {
		fmt.Fprintf(&cmap, "<%02X> <%04X>\n", 0x41+n, r)
		fmt.Fprintf(&all, "%d ", wide)
		n++
	}
	uni := fmt.Sprintf("/CIDInit /ProcSet findresource begin begincmap 1 begincodespacerange <00> <FF> endcodespacerange %d beginbfchar\n%sendbfchar endcmap end", n, &cmap)
	doc := pdfOf(contents, "")
	font := fmt.Sprintf("/BaseFont /Helvetica /FirstChar 65 /LastChar %d /Widths [%s] /ToUnicode 7 0 R", 64+n, &all)
	doc = bytes.Replace(doc, []byte("/BaseFont /Helvetica"), []byte(font), 1)
	// the second page is given up for the map: the engine finds again what moved
	doc = bytes.Replace(doc, []byte("/Kids [4 0 R 6 0 R] /Count 2"), []byte("/Kids [4 0 R] /Count 1"), 1)
	return bytes.Replace(doc, []byte("<< /Length 0 >>\nstream\n\nendstream"), fmt.Appendf(nil, "<< /Length %d >>\nstream\n%s\nendstream", len(uni), uni), 1)
}

func textOf(t *testing.T, pdf []byte) string {
	t.Helper()
	d, err := readPDFBytes(pdf, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	return d.Text
}

func TestPDFLettersOneByOne(t *testing.T) {
	rows := []string{"Officina Rossi", "Via Roma 1, Bari", "Capo ufficio", "co-op e-mail", "Totale 120,00"}
	for size := 7.0; size <= 30; size += 0.5 {
		if got := textOf(t, pdfOf(shortRows(rows, size, helvetica))); !strings.Contains(got, strings.Join(rows, "\n")+"\nab\n") {
			t.Errorf("size %g: %q", size, got)
		}
	}
}

// wideAs gives each letter the same room.
func wideAs(w int) func(rune) int {
	return func(r rune) int {
		if r == ' ' {
			return 278
		}
		return w
	}
}

// Words written with no space between them get none.
func TestPDFLettersChinese(t *testing.T) {
	rows := []string{"中文字漢日本語", "日本語中文", "漢字"}
	for size := 8.0; size <= 24; size++ {
		if got := textOf(t, withForeign(1000, shortRows(rows, size, wideAs(1000)))); !strings.Contains(got, strings.Join(rows, "\n")+"\nab\n") {
			t.Errorf("size %g: %q", size, got)
		}
	}
}

// Two numbers never become one, however near they are: in the cells of a row,
// in a column, or of two sizes.
func TestPDFNumbersApart(t *testing.T) {
	word := func(x, y, size float64, s string) string {
		return fmt.Sprintf("BT /F1 %g Tf %g %g Td (%s) Tj ET\n", size, x, y, s)
	}
	far := word(500, 600, 10, "a")
	for name, c := range map[string]struct {
		draw string
		want string
	}{
		"digits":            {word(94.44, 700, 10, "1") + word(101, 700, 10, "2") + word(94.44, 688, 10, "3") + word(101, 688, 10, "4"), "1 2\n3 4\na"},
		"a number":          {word(77.76, 700, 10, "1250") + word(101, 700, 10, "3") + word(77.76, 688, 10, "1380") + word(101, 688, 10, "5"), "1250 3\n1380 5\na"},
		"sizes":             {word(60, 700, 24, "7") + word(76.1, 700, 10, "8") + word(60, 660, 24, "7"), "7 8\n7\na"},
		"multi-digit sizes": {word(60, 700, 10, "12") + word(71.12, 700, 6, "50") + word(60, 680, 10, "5"), "12 50\n5\na"},
		"a power":           {word(60, 700, 10, "1") + word(65.56, 700, 10, "0") + word(71.12, 703, 6, "2") + word(60, 680, 10, "5"), "10 2\n5\na"},
		"a column":          {word(60, 700, 10, "1") + word(60, 688, 10, "2") + word(60, 676, 10, "3"), "1\n2\n3\na"},
	} {
		if got := textOf(t, pdfOf(c.draw+far)); !strings.Contains(got, c.want) {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// turned is text, its first letter at x, y of a page turned by quarters.
func turned(quarters int, x, y float64, text string) string {
	sin, cos := math.Sincos(float64(quarters) * math.Pi / 2)
	x, y = x-306, y-396
	return fmt.Sprintf("BT /F1 10 Tf %.0f %.0f %.0f %.0f %.3f %.3f Tm (%s) Tj ET\n", cos, sin, -sin, cos, 306+x*cos-y*sin, 396+x*sin+y*cos, text)
}

func wideOf(text string) (w float64) {
	for _, r := range text {
		w += float64(helvetica(r)) / 100
	}
	return w
}

// The cells of a column are as many as they are, set to the left, to the right
// or in the middle, a hair aside or more, whichever way the page is turned. An
// empty one holds a dash or a comma.
func TestPDFNumbersInColumns(t *testing.T) {
	cells := [][]string{
		{"1137", "9", "2050"}, {"-", "5", "12"}, {"1250", "-", "7"}, {"1250", ",", "7"}, {"3", "-5", "-12,50", "8"},
		{"7", "1250", "3", "99"}, {"12%", "4", "+5", "1.200"}, {"1", "2", "3", "4"},
	}
	for quarters := range 4 {
		for _, column := range cells {
			for name, from := range map[string]float64{"left": 0, "middle": 0.5, "right": 1} {
				for _, aside := range []float64{0, 0.001, 0.3, 4, 9} {
					var b strings.Builder
					for i, c := range column {
						b.WriteString(turned(quarters, 250-from*wideOf(c)+float64(i%2)*aside, 700-12*float64(i), c))
					}
					b.WriteString(turned(quarters, 500, 600, "a"))
					got, want := strings.Fields(textOf(t, pdfOf(b.String())))[3:], append(slices.Clone(column), "a")
					if quarters == 3 { // the engine has the rows in an order of its own
						slices.Sort(got)
						slices.Sort(want)
					}
					if !slices.Equal(got, want) {
						t.Errorf("%v, %s, %d quarters, %g aside: %q", column, name, quarters, aside, got)
					}
				}
			}
		}
	}
}

// A number is one, its sign, its power's digits and its letters set wide too,
// and the cell right after it is another.
func TestPDFNumbersInARow(t *testing.T) {
	word := func(x, y float64, s string) string { return turned(0, x, y, s) }
	wide := func(em float64, text string) string {
		return shortRows([]string{text, "Bari"}, 10, func(r rune) int { return helvetica(r) + int(em*1000) })
	}
	for name, c := range map[string]struct{ draw, want string }{
		"two points apart":              {word(200, 700, "1250") + word(224.24, 700, "3") + word(200, 688, "1380") + word(224.24, 688, "5"), "1250 3\n1380 5\n"},
		"the same, across a wide page":  {word(60, 700, "Questa riga e' lunga quanto la pagina, e poi ce n'e' un'altra ancora") + word(60, 688, "1250") + word(84.24, 688, "3") + word(60, 676, "Anche questa e' lunga quanto la pagina, da un margine all'altro"), "\n1250 3\n"},
		"a sign":                        {word(200, 700, "-5") + word(200, 688, "12"), "-5\n12\n"},
		"a little room between letters": {wide(0.03, "Anno 2027"), "Anno 2027\nBari "},
		"more room between letters":     {wide(0.05, "Anno 2027"), "Anno 2027\nBari "},
	} {
		if got := textOf(t, pdfOf(c.draw+word(500, 600, "a"))); !strings.Contains(got, c.want) {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// Letters that lean on an upright line are read as the others.
func TestPDFLettersLeaning(t *testing.T) {
	draw := shortRows([]string{"Via Roma 1", "Bari", "Capo ufficio"}, 10, helvetica)
	var b strings.Builder
	for _, l := range strings.Split(strings.TrimSpace(draw), "\n") {
		var size, x, y float64
		var c string
		if _, err := fmt.Sscanf(l, "BT /F1 %g Tf %g %g Td %s", &size, &x, &y, &c); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&b, "BT /F1 1 Tf 10 0 2.5 10 %g %g Tm %s Tj ET\n", x, y, c)
	}
	if got := textOf(t, pdfOf(b.String())); !strings.Contains(got, "Via Roma 1\nBari\nCapo ufficio\n") {
		t.Errorf("%q", got)
	}
}

// Columns, tables and small letters above a row, drawn letter by letter.
func TestPDFLettersLaidOut(t *testing.T) {
	type at struct {
		x, y, size float64
		said       string
	}
	for name, c := range map[string]struct {
		draw []at
		want string
	}{
		"two columns": {[]at{
			{60, 700, 10, "la prima parte"}, {60, 688, 10, "paga subito."},
			{320, 700, 10, "Seconda parte"}, {320, 688, 10, "con altro testo"},
		}, "la prima parte\npaga subito.\nSeconda parte\ncon altro testo\n"},
		"a table, row by row": {[]at{
			{60, 700, 10, "Mele"}, {90, 700, 10, "3"}, {120, 700, 10, "7"},
			{60, 688, 10, "Pere"}, {90, 688, 10, "12"}, {120, 688, 10, "5"},
			{60, 676, 10, "Uva"}, {90, 676, 10, "4"}, {120, 676, 10, "120"},
		}, "Mele 3 7\nPere 12 5\nUva 4 120\n"},
		"cells side by side": {[]at{
			{77.76, 700, 10, "1250"}, {101, 700, 10, "3"},
			{88.88, 688, 10, "80"}, {101, 688, 10, "12"},
		}, "1250 3\n80 12\n"},
		"a unit, and a note on a number": {[]at{
			{60, 700, 10, "24 m"}, {82.5, 704, 6, "2"},
			{60, 688, 10, "euro 80"}, {97.5, 692, 6, "1"},
			{60, 660, 8, "1 netto"},
		}, "24 m2\neuro 80 1\n1 netto\n"},
	} {
		var draw strings.Builder
		for _, a := range c.draw {
			draw.WriteString(letters(a.x, a.y, a.size, a.said, helvetica))
		}
		draw.WriteString(letters(500, 600, 10, "ab", helvetica))
		if got := textOf(t, pdfOf(draw.String())); !strings.Contains(got, c.want) {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestPDFTextLimitLongPage(t *testing.T) {
	var draw strings.Builder
	for i := range 60 {
		fmt.Fprintf(&draw, "BT /F1 8 Tf 20 %d Td (%s) Tj ET\n", 760-10*i, strings.Repeat("1234567890", 6))
	}
	d, err := readPDFBytes(pdfOf(draw.String()), Limits{Text: 200})
	if err != nil {
		t.Fatal(err)
	}
	if !d.Cut || !strings.Contains(d.Text, "[the text goes on past the limit]") {
		t.Fatalf("expected truncated output, got cut=%v len=%d %q", d.Cut, len(d.Text), d.Text)
	}
}
