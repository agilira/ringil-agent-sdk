// pdfpicture_test.go: a PDF's first page as a picture
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package document

import (
	"bytes"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/agilira/ringil-agent-sdk/internal/pdfengine"
)

func TestFirstPageOfAPDF(t *testing.T) {
	pdf := pdfOf("1 0 0 rg 0 0 5000 5000 re f", "0 0 1 rg 0 0 5000 5000 re f")
	img, err := FirstPage(bytes.NewReader(pdf), int64(len(pdf)), 640, 2560, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	b := img.Bounds()
	if b.Dx() != 640 || b.Dy() < 640 || b.Dy() > 2560 {
		t.Fatalf("%v", b)
	}
	if r, g, bl, _ := img.At(b.Dx()/2, b.Dy()/2).RGBA(); r>>8 != 255 || g != 0 || bl != 0 {
		t.Fatalf("not the first page: %d %d %d", r>>8, g>>8, bl>>8)
	}
}

// formOf is a page with a text field filled in, its value drawn in red.
func formOf() []byte {
	pdf := string(pdfOf("", ""))
	pdf = strings.Replace(pdf, "/Type /Catalog", "/Type /Catalog /AcroForm << /Fields [8 0 R] >>", 1)
	pdf = strings.Replace(pdf, "/MediaBox [0 0 612 792]", "/MediaBox [0 0 612 792] /Annots [8 0 R]", 1)
	field := "8 0 obj\n<< /Type /Annot /Subtype /Widget /FT /Tx /T (nome) /V (Anna) /F 4 /Rect [0 0 612 792] /AP << /N 9 0 R >> >>\nendobj\n"
	look := "9 0 obj\n<< /Type /XObject /Subtype /Form /BBox [0 0 612 792] /Length 25 >>\nstream\n1 0 0 rg 0 0 612 792 re f\nendstream\nendobj\n"
	return []byte(strings.Replace(pdf, "xref\n", field+look+"xref\n", 1)) // its table is found again by the engine
}

// 30/12: a form filled in was pictured empty, in the library and for the
// agent looking at its pages.
func TestFormPicturedFilled(t *testing.T) {
	pdf := formOf()
	img, err := FirstPage(bytes.NewReader(pdf), int64(len(pdf)), 640, 2560, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	b := img.Bounds()
	if r, g, bl, _ := img.At(b.Dx()/2, b.Dy()/2).RGBA(); r>>8 != 255 || g != 0 || bl != 0 {
		t.Fatalf("the field is not seen: %d %d %d", r>>8, g>>8, bl>>8)
	}
}

func TestFirstPageOfWhatIsNoPDF(t *testing.T) {
	pdf := pdfOf("1 0 0 rg 0 0 5000 5000 re f")
	for name, bad := range map[string][]byte{"none": nil, "no PDF": []byte("ciao"), "cut": pdf[:40]} {
		if _, err := FirstPage(bytes.NewReader(bad), int64(len(bad)), 640, 2560, Limits{}); err == nil {
			t.Errorf("%s: a picture", name)
		}
	}
	if _, err := FirstPage(bytes.NewReader(pdf), int64(len(pdf)), 640, 2560, Limits{Time: time.Nanosecond}); err == nil {
		t.Error("no time, and a picture")
	}
}

// The pages drawn before the time ended are given; a page that cannot be
// drawn is an error.
func TestDrawEachKeepsThoseDrawn(t *testing.T) {
	page := image.NewGray(image.Rect(0, 0, 1, 1))
	till := func(last int, err error) func(int) (image.Image, error) {
		return func(n int) (image.Image, error) {
			if n > last {
				return nil, err
			}
			return page, nil
		}
	}
	late, broken := pdfengine.OpenError(nil, true, time.Second), pdfengine.OpenError(nil, false, 0)
	for _, c := range []struct {
		last, want int
		err        error
		ok         bool
	}{{3, 3, late, true}, {2, 2, late, true}, {0, 0, late, false}, {2, 0, broken, false}} {
		got, err := drawEach([]int{1, 2, 3}, till(c.last, c.err))
		if len(got) != c.want || (err == nil) != c.ok {
			t.Errorf("%+v: %d %v", c, len(got), err)
		}
	}
}

func TestPDFPageCount(t *testing.T) {
	pdf := pdfOf("1 0 0 rg 0 0 500 500 re f", "0 1 0 rg 0 0 500 500 re f", "0 0 1 rg 0 0 500 500 re f")
	n, err := PDFPageCount(bytes.NewReader(pdf), int64(len(pdf)), Limits{})
	if err != nil || n != 3 {
		t.Fatalf("PDFPageCount = %d, %v; want 3, nil", n, err)
	}
	if _, err := PDFPageCount(bytes.NewReader([]byte("not a pdf")), 9, Limits{}); err == nil {
		t.Fatal("expected error for invalid PDF")
	}
}
