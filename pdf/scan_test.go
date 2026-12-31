// scan_test.go: blanks found on a scanned page
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"math"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/document"
)

// scanned is the first page of data as a scanner gives it, askew by turn
// degrees: a picture and nothing else.
func scanned(t *testing.T, data []byte, turn float64) []byte {
	t.Helper()
	all, err := document.PagePictures(bytes.NewReader(data), int64(len(data)), []int{1}, 1200, 1600, document.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	from := all[0]
	m := image.NewGray(from.Bounds())
	sin, cos := math.Sincos(turn * math.Pi / 180)
	for y := range 1600 {
		for x := range 1200 {
			fx, fy := float64(x)-600, float64(y)-800
			p := image.Pt(int(600+fx*cos+fy*sin), int(800-fx*sin+fy*cos))
			m.Set(x, y, image.White)
			if p.In(from.Bounds()) {
				m.Set(x, y, from.At(p.X, p.Y))
			}
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, m, nil); err != nil {
		t.Fatal(err)
	}
	const draw = "600 0 0 800 0 0 cm /I Do"
	return built(
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 600 800] /Contents 4 0 R /Resources << /XObject << /I 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(draw), draw),
		fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width 1200 /Height 1600 /ColorSpace /DeviceGray /BitsPerComponent 8 /Filter /DCTDecode /Length %d >>\nstream\n%s\nendstream", b.Len(), b.String()),
	)
}

func TestScannedBlanks(t *testing.T) {
	for _, turn := range []float64{0, 0.7, -0.7} {
		data := scanned(t, sheet(0, drawnForm()), turn)
		// the same places as on the page not scanned
		if got := words(t, data); !strings.Contains(got, "[A scan: 10 blanks, from {1.1} to {1.10}.") {
			t.Errorf("askew by %v: %s", turn, got)
		}
		r, err := edit(t, data, Change{Action: "fill", Fields: []Value{{"1.1", "Anna Rossi"}, {"1.8", "RSSMRA81C47H966X"}, {"1.9", "yes"}}})
		if err != nil {
			t.Fatal(turn, err)
		}
		got := strings.ReplaceAll(words(t, r.Data), " ", "")
		for _, w := range []string{"AnnaRossi", "RSSMRA81C47H966X"} {
			if !strings.Contains(got, w) {
				t.Errorf("askew by %v: no %s in %s", turn, w, got)
			}
		}
	}
}

func TestNumbered(t *testing.T) {
	data := scanned(t, sheet(0, drawnForm()), 0)
	all, err := Numbered(t.Context(), bytes.NewReader(data), int64(len(data)), []int{1}, 600, 800)
	if err != nil {
		t.Fatal(err)
	}
	marked := 0
	for x := range 600 {
		for y := range 800 {
			if r, _, b, _ := all[0].At(x, y).RGBA(); r > 0xf000 && b < 0x9000 {
				marked++
			}
		}
	}
	if marked < 10*100 {
		t.Errorf("%d points of numbers", marked)
	}
}

// A letter of a word is no box to tick, though it looks like one.
func TestLetterIsNoBox(t *testing.T) {
	l := &layout{squares: []box{{100, 100, 107, 107}, {200, 100, 207, 107}}, glyphs: []glyph{{box: box{107.5, 100, 114, 107}}, {box: box{212, 100, 218, 107}}}}
	if got := l.blanks(); len(got) != 1 || got[0].x0 != 200 {
		t.Errorf("%v", got)
	}
}

// Lines thin and grey are found on a scan, and the small words over them are
// no lines (31/12: the rows of a tax form were missed, its headings numbered).
func TestGreyLinesOfAScan(t *testing.T) {
	draws := "0.95 g 0 0 612 792 re f 0 g BT /F1 5.5 Tf 60 612 Td (Sezione   codice tributo   anno di riferimento   importi a debito versati) Tj ET 0.55 G 0.4 w"
	for y := 420; y < 600; y += 18 {
		draws += fmt.Sprintf(" 60 %d m 130 %d l S 150 %d m 260 %d l S 300 %d m 340 %d l S", y, y, y, y, y, y)
	}
	draws += " 400 500 11 11 re S"
	if got := words(t, scanned(t, twoOf(draws), 0)); !strings.Contains(got, "[A scan: 31 blanks, from {1.1} to {1.31}.") {
		t.Error(got)
	}
}

// A line with points only in its first quarter must return slope 0, never NaN.
func TestSlopeZeroWhenQuarterEmpty(t *testing.T) {
	s := inkSpot{box: image.Rect(0, 0, 200, 2), at: []int{0, 1}}
	if got := s.slope(200); got != 0 {
		t.Fatalf("slope = %v, want 0", got)
	}
}
