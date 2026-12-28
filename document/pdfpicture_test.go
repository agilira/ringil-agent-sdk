// pdfpicture_test.go: a PDF's first page as a picture
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package document

import (
	"bytes"
	"testing"
	"time"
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
