// pdfletters_test.go: pages whose letters are drawn one by one
//
// Copyright (c) 2027 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package document

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// widths are those of Helvetica, for the letters of these pages.
var widths = map[rune]int{'i': 222, 'l': 222, 't': 278, 'f': 278, 'r': 333, '-': 333, 'c': 500, 's': 500, 'z': 500, 'k': 500, 'm': 833, 'C': 722, 'R': 722, 'T': 611, '.': 278, ',': 278}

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
