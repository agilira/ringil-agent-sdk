// near_test.go: what is printed by fields and lines
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"bytes"
	"fmt"
	"image"
	"strings"
	"testing"
)

// Fields named by codes are told by the words printed by them.
func TestNear(t *testing.T) {
	draw := "BT /F1 9 Tf 50 720 Td (5 Address, number and street) Tj ET BT /F1 9 Tf 50 650 Td (Payee code) Tj ET " +
		"BT /F1 9 Tf 75 600 Td (Partnership) Tj ET BT /F1 9 Tf 165 600 Td (Estate) Tj ET BT /F1 9 Tf 75 560 Td (Male) Tj ET BT /F1 9 Tf 165 560 Td (Female) Tj ET"
	const on = "/MK << /CA (4) >> /AP << /N << /Off 5 0 R /%s 5 0 R >> >> /AS /Off"
	at := func(name, more string, x, y, wide int) string {
		return fmt.Sprintf("<< /Type /Annot /Subtype /Widget /P 3 0 R /T (%s) /Rect [%d %d %d %d] %s >>", name, x, y, x+wide, y+12, more)
	}
	data := built(
		"<< /Type /Catalog /Pages 2 0 R /AcroForm << /Fields [6 0 R 7 0 R 8 0 R 9 0 R 10 0 R] /DR << /Font << /F1 11 0 R >> >> /DA (/F1 9 Tf 0 g) >> >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 600 800] /Contents 4 0 R /Annots [6 0 R 7 0 R 8 0 R 9 0 R 12 0 R 13 0 R] /Resources << /Font << /F1 11 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(draw), draw),
		"<< /Type /XObject /Subtype /Form /BBox [0 0 12 12] /Length 0 >>\nstream\n\nendstream",
		at("f1", "/FT /Tx", 60, 704, 200),
		at("f2", "/FT /Tx /MaxLen 4", 105, 647, 60),
		at("c1", "/FT /Btn "+fmt.Sprintf(on, "Yes"), 60, 598, 12),
		at("c2", "/FT /Btn "+fmt.Sprintf(on, "Yes"), 150, 598, 12),
		"<< /T (sex) /FT /Btn /Ff 49152 /Kids [12 0 R 13 0 R] >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>",
		"<< /Type /Annot /Subtype /Widget /Parent 10 0 R /P 3 0 R /Rect [60 558 72 570] "+fmt.Sprintf(on, "1")+" >>",
		"<< /Type /Annot /Subtype /Widget /Parent 10 0 R /P 3 0 R /Rect [150 558 162 570] "+fmt.Sprintf(on, "2")+" >>",
	)
	r, err := edit(t, data, Change{Action: "fill", Fields: []Value{{"f2", "1234"}}})
	if err != nil || len(r.Notes) != 1 || !strings.Contains(r.Notes[0], `"1234"`) {
		t.Errorf("full: %v %q", err, r.Notes)
	}
	got := formOf(t, data)
	if got["f2"].Most != 4 || got["f1"].Most != 0 {
		t.Errorf("at most %d and %d", got["f2"].Most, got["f1"].Most)
	}
	for name, want := range map[string]string{"f1": "5 Address, number and street", "f2": "Payee code", "c1": "Partnership", "c2": "Estate", "sex": "1 = Male; 2 = Female"} {
		if got[name].Near != want {
			t.Errorf("%s: %q, want %q", name, got[name].Near, want)
		}
	}
}

// A signature put by words goes on the line they are for.
func TestSignatureByWords(t *testing.T) {
	const draw = "BT /F1 11 Tf 400 200 Td (FIRMA) Tj ET BT /F1 11 Tf 350 175 Td (..............................................) Tj ET " +
		"BT /F1 11 Tf 50 300 Td (Il dichiarante) Tj ET 130 298 m 300 298 l S"
	data := sheet(0, draw)
	for find, at := range map[string][2]int{"FIRMA": {415, 180}, "Il dichiarante": {215, 303}} {
		r, err := edit(t, data, Change{Action: "picture", Image: seal(t, true), Find: find, Size: 60})
		if err != nil {
			t.Fatal(find, err)
		}
		if len(r.Notes) != 0 {
			t.Errorf("%s: %q", find, r.Notes)
		}
		if blue := blueIn(seen(t, r.Data, 600, 800), at[0]-40, at[1]); blue < 30 {
			t.Errorf("%s: no signature on its line: %d", find, blue)
		}
	}
	l, err := with(t.Context(), bytes.NewReader(data), int64(len(data)), func(s *session) (*layout, error) { return s.layoutAt(1) })
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := l.lineBy(box{400, 200, 440, 210}, "right"); ok {
		t.Error("a line below, asked at the right")
	}
}

// blueIn counts the blue points of the place 80 by 25 at x, y.
func blueIn(m image.Image, x, y int) int {
	n := 0
	for i := range 80 {
		for j := range 25 {
			if isBlue(m, x+i, 800-y-j) {
				n++
			}
		}
	}
	return n
}
