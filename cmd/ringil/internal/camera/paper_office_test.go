// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package camera

import (
	"archive/zip"
	"bytes"
	"fmt"
	"math"
	"strings"
	"testing"
)

func TestOfficePaperHoldsEveryPage(t *testing.T) {
	for _, x := range []struct {
		name, part, text string
		wide, high       float64
	}{
		{"a.docx", "word/document.xml", `<w:d xmlns:w="w"><w:pgSz w:w="11906" w:h="16838"/><w:pgSz w:h="11906" w:w="16838"/></w:d>`, 297, 297},
		{"a.DOCM", "word/document2.xml", `<w:pgSz w:w="11906" w:h="16838"/>`, 210, 297},
		{"a.docx", "word/document.xml", `<w:d/>`, 215.9, 279.4},
		{"a.docx", "word/document.xml", `<w:pgSz w:w="NaN" w:h="1e300"/>`, 215.9, maxPaper},
		{"a.pptx", "ppt/presentation.xml", `<p:sldSz cx="12192000" cy="6858000"/>`, 338.67, 190.5},
		{"a.pptx", "ppt/slides/slide1.xml", `<p:sldSz cx="1" cy="1"/>`, 254, 190.5},
	} {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		w, err := z.Create(x.part)
		if err == nil {
			_, err = w.Write([]byte(x.text))
		}
		if err != nil || z.Close() != nil {
			t.Fatal(err)
		}
		if p := officePaper(x.name, b.Bytes()); math.Abs(p.Wide-x.wide) > 0.1 || math.Abs(p.High-x.high) > 0.1 {
			t.Errorf("%s %s: %v x %v, not %v x %v", x.name, x.text, p.Wide, p.High, x.wide, x.high)
		}
	}
	if p := officePaper("a.docx", []byte("no zip")); p.Wide == 0 || p.High == 0 {
		t.Error("no paper for a damaged file")
	}
}

func TestPaperHoldsPages(t *testing.T) {
	a4 := Paper{Wide: 210, High: 297}
	for _, bad := range [][][2]float64{nil, {{0, 10}}, {{math.NaN(), 10}}, {{842, 595}}} {
		if a4.holds(bad) == nil {
			t.Errorf("%v is held", bad)
		}
	}
	if err := a4.holds([][2]float64{{595.3, 841.9}, {300, 200}}); err != nil {
		t.Error(err)
	}
}

// numbered is a Word file of n parts that may say a size: text is what each says.
func numbered(t *testing.T, n int, text func(i int) string) []byte {
	t.Helper()
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for i := range n {
		w, err := z.Create(fmt.Sprintf("word/document%d.xml", i))
		if err == nil {
			_, err = w.Write([]byte(text(i)))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// Of a file of too many parts, or too large, the usual paper is taken: no more
// than the budget is read of all its parts together.
func TestOfficePaperSharedBudget(t *testing.T) {
	const size = `<w:pgSz w:w="20000" w:h="30000"/>`
	pad := strings.Repeat(" ", 1<<20)
	for name, data := range map[string][]byte{
		"many parts": numbered(t, maxZipParts+1, func(int) string { return size }),
		"large": numbered(t, 70, func(i int) string {
			if i == 69 {
				return pad + size
			}
			return pad
		}),
	} {
		if p := officePaper("a.docx", data); math.Abs(p.Wide-215.9) > 0.1 || math.Abs(p.High-279.4) > 0.1 {
			t.Errorf("%s: %v x %v, not the usual paper", name, p.Wide, p.High)
		}
	}
}
