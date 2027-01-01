// pdfrows_test.go: what is one on a page is read as one, and what is two, as two
//
// Copyright (c) 2027 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package document

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
)

// sized is text, its first letter at x, y.
func sized(size, x, y float64, text string) string {
	return fmt.Sprintf("BT /F1 %g Tf %g %g Td (%s) Tj ET\n", size, x, y, text)
}

// inRows draws each of rows with draw, one under the other.
func inRows(rows []string, draw func(y float64, text string) string) string {
	var b strings.Builder
	for i, row := range rows {
		b.WriteString(draw(700-12*float64(i), row))
	}
	return b.String()
}

func byWord(y float64, text string) string { return sized(10, 60, y, text) }

func byLetter(y float64, text string) string { return letters(60, y, 10, text, helvetica) }

// setWide draws each letter by itself, farther from the next by em.
func setWide(em float64) func(y float64, text string) string {
	return func(y float64, text string) string {
		return letters(60, y, 10, text, func(r rune) int { return helvetica(r) + int(em*1000) })
	}
}

// cellsOf are two cells of a row, with gap points between them.
func cellsOf(a, b string, gap float64) string {
	wide := 0.0
	for _, r := range a {
		if r == '%' {
			wide += 8.89
			continue
		}
		wide += float64(helvetica(r)) / 100
	}
	return sized(10, 60, 700, a) + sized(10, 60+wide+gap, 700, b)
}

// saysRows reports what the page does not say, each row on its own.
func saysRows(t *testing.T, name, contents string, want ...string) {
	t.Helper()
	got := textOf(t, pdfOf(contents+sized(10, 500, 600, "a")))
	if !strings.Contains(strings.Replace(got, " a\n", "\na\n", 1), "\n"+strings.Join(want, "\n")+"\n") {
		t.Errorf("%s: %q, not %q", name, got, want)
	}
}

// A row that ends with a digit or a letter is not the start of the next.
func TestPDFRowsApart(t *testing.T) {
	for _, rows := range [][]string{
		{"Totale", "12", "Bari", "7", "x"}, {"-5", "Bari"}, {"12", "Bari"}, {"ab", "Bari"}, {"7", "x"}, {"a", "b", "c"},
	} {
		saysRows(t, "by word", inRows(rows, byWord), rows...)
		saysRows(t, "by letter", inRows(rows, byLetter), rows...)
	}
}

// Two cells of a row are two, with whatever a number may have at its ends.
func TestPDFCellsApart(t *testing.T) {
	for _, c := range [][2]string{{"1,5", "2,5"}, {"1250", "-5"}, {"12%", "40"}, {"1250", "38"}, {"7", "3"}, {"1.250,00", "+3"}} {
		for _, gap := range []float64{1, 1.5, 2} {
			saysRows(t, fmt.Sprint(gap, " points"), cellsOf(c[0], c[1], gap), c[0]+" "+c[1])
		}
	}
	// as a number set wide, alone on its row: nothing tells the two
	saysRows(t, "one digit each", setWide(0.1)(700, "7358"), "7 3 5 8")
}

// Letters set wide are still one word, and their digits one number.
func TestPDFLettersSetWide(t *testing.T) {
	for _, em := range []float64{0.05, 0.1, 0.15, 0.2} {
		for _, row := range []string{"1.250,00", "12/2027", "10:30", "Totale", "Officina Rossi", "Anno 2027", "Totale 1.250,00"} {
			saysRows(t, fmt.Sprint(em, " em"), setWide(em)(700, row), row)
		}
	}
}

// The spaces of a font may be narrow: words of a letter or two are not one set
// wide.
func TestPDFNarrowSpaces(t *testing.T) {
	narrow := func(r rune) int {
		if r == ' ' {
			return 185
		}
		return helvetica(r)
	}
	rows := []string{"Totale di zona", "conto dei resti", "altro"}
	if got := textOf(t, pdfOf(shortRows(rows, 10, narrow))); !strings.Contains(got, strings.Join(rows, "\n")+"\n") {
		t.Errorf("%q", got)
	}
}

// What is raised or lowered stays on its row, and cents are not the price's.
func TestPDFRaised(t *testing.T) {
	saysRows(t, "sulphate", sized(12, 60, 700, "SO")+sized(8, 77.34, 697, "4")+sized(8, 77.34, 705, "2"), "SO4 2")
	for _, c := range []struct{ price, cents, up float64 }{{40, 10, 29}, {30, 12, 13}, {20, 10, 7}} {
		for _, gap := range []float64{0, 1} {
			saysRows(t, fmt.Sprint(c), sized(c.price, 60, 650, "12")+sized(c.cents, 60+c.price*1.112+gap, 650+c.up, "50"), "12 50")
		}
	}
}

// pixels.pdf is made by Ghostscript of letters drawn in pixels, 300 in an inch,
// as those of LaTeX: its fonts say that they are a pixel high.
func TestPDFLettersInPixels(t *testing.T) {
	pdf, err := os.ReadFile("testdata/pixels.pdf")
	if err != nil {
		t.Fatal(err)
	}
	want := "Anno 2027 e poi 1250\nFattura 12 del 31 gennaio 2027\nTotale 1.250,00\n1250 38\n7\n2027\n2027\n"
	if got := textOf(t, pdf); !strings.Contains(got, want) {
		t.Errorf("%q", got)
	}
}

// japanese is a page whose font is read with the encoding said.
func japanese(encoding, contents string) []byte {
	font := "<< /Type /Font /Subtype /Type0 /BaseFont /HeiseiMin-W3 /Encoding /" + encoding + " /DescendantFonts [<< /Type /Font /Subtype /CIDFontType0 /BaseFont /HeiseiMin-W3 /CIDSystemInfo << /Registry (Adobe) /Ordering (Japan1) /Supplement 2 >> /DW 1000 /FontDescriptor << /Type /FontDescriptor /FontName /HeiseiMin-W3 /Flags 4 /FontBBox [0 -200 1000 900] /ItalicAngle 0 /Ascent 800 /Descent -200 /CapHeight 700 /StemV 80 >> >>] >>"
	return []byte(strings.Replace(string(pdfOf(contents)), "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>", font, 1))
}

func utf16Of(text string) string {
	var b strings.Builder
	for _, u := range utf16.Encode([]rune(text)) {
		fmt.Fprintf(&b, "%04X", u)
	}
	return b.String()
}

// What is written from top to bottom is read along its columns.
func TestPDFTopToBottom(t *testing.T) {
	columns := []string{"中文2027", "2027", "中文AB", "中文12年"}
	var b strings.Builder
	for i, c := range columns {
		fmt.Fprintf(&b, "BT /F1 12 Tf %d 700 Td <%s> Tj ET\n", 400-30*i, utf16Of(c))
	}
	// the engine gives the columns from the left
	slices.Reverse(columns)
	if got := textOf(t, japanese("UniJIS-UTF16-V", b.String())); !strings.Contains(got, strings.Join(columns, "\n")) {
		t.Errorf("%q", got)
	}
}

// A character past the first 65536 comes in two halves.
func TestPDFEmoji(t *testing.T) {
	uni := "/CIDInit /ProcSet findresource begin begincmap 1 begincodespacerange <00> <FF> endcodespacerange 1 beginbfchar\n<41> <D83DDE00>\nendbfchar endcmap end"
	doc := string(pdfOf(sized(12, 60, 700, "xAy"), ""))
	doc = strings.Replace(doc, "/BaseFont /Helvetica", "/BaseFont /Helvetica /ToUnicode 7 0 R", 1)
	doc = strings.Replace(doc, "/Kids [4 0 R 6 0 R] /Count 2", "/Kids [4 0 R] /Count 1", 1)
	doc = strings.Replace(doc, "<< /Length 0 >>\nstream\n\nendstream", fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(uni), uni), 1)
	if got := textOf(t, []byte(doc)); !strings.Contains(got, "x😀y") {
		t.Errorf("%q", got)
	}
}
