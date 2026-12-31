// write_test.go: blanks found and filled, and things put on pages
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"slices"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/document"
)

// sheet is a PDF of one page, turned by turn, that draws draw; Helvetica is
// F1.
func sheet(turn int, draw string) []byte {
	// what is drawn stands upright as the page is seen
	up := map[int]string{0: "1 0 0 1 0 0", 90: "0 1 -1 0 600 0", 180: "-1 0 0 -1 600 800", 270: "0 -1 1 0 0 800"}[turn]
	size := "600 800"
	draw = up + " cm\n" + draw
	return built(
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %s] /Rotate %d /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>", size, turn),
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(draw), draw),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>",
	)
}

// drawnForm is a form of dots, dashes, lines and boxes only.
func drawnForm() string {
	var b strings.Builder
	say := func(x, y int, s string) { fmt.Fprintf(&b, "BT /F1 11 Tf %d %d Td (%s) Tj ET\n", x, y, s) }
	say(50, 500, "Il sottoscritto ____________________ nato a ....................")
	say(50, 470, "il ___/___/_____ n. ........ come da art. 3.")
	say(50, 440, "Residente in")
	b.WriteString("120 438 m 300 438 l S\n") // a line drawn
	say(50, 410, "Codice fiscale")
	for i := range 16 {
		fmt.Fprintf(&b, "%d 405 14 14 re S\n", 140+14*i)
	}
	say(80, 380, "accetto")
	b.WriteString("60 379 10 10 re S\n")
	say(50, 350, "Sottolineato")
	b.WriteString("50 348 m 112 348 l S\n")             // under words: no blank
	b.WriteString("40 300 200 30 re S\n")               // a cell
	b.WriteString("40 100 m 40 100.2 l 41 100.2 l S\n") // a speck
	return b.String()
}

func words(t *testing.T, data []byte) string {
	t.Helper()
	s, _, err := ReadBlanks(t.Context(), bytes.NewReader(data), int64(len(data)), "1")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

const drawnWords = `## Page 1
Il sottoscritto {1.1} nato a {1.2}
il {1.3} / {1.4} / {1.5} n. {1.6} come da art. 3.
Residente in {1.7}
Codice fiscale   {1.8:16}
{1.9?} accetto
Sottolineato
{1.10}

`

func TestBlanks(t *testing.T) {
	for _, turn := range []int{0, 90, 180, 270} {
		if got := words(t, sheet(turn, drawnForm())); got != drawnWords {
			t.Errorf("turned by %d: %s", turn, got)
		}
	}
}

func TestFillBlanks(t *testing.T) {
	c := Change{Action: "fill", Fields: []Value{{"1.1", "Zoë D'Àlò"}, {"1.2", "Łódź"}, {"1.3", "07"}, {"{1.4}", "03"}, {"1.5", "1981"}, {"1.7", "Città € 5"}, {"1.8:16", "RSS MRA 81C47 H966X"}, {"1.9?", "yes"}}}
	for _, turn := range []int{0, 90, 180, 270} {
		r, err := edit(t, sheet(turn, drawnForm()), c)
		if err != nil {
			t.Fatal(err)
		}
		got := words(t, r.Data)
		for _, w := range []string{"Zoë D'Àlò", "Łódź", "Città € 5", "X   accetto", "07", "1981"} {
			if !strings.Contains(got, w) {
				t.Errorf("turned by %d: no %s in %s", turn, w, got)
			}
		}
		if s := strings.ReplaceAll(got, " ", ""); !strings.Contains(s, "RSSMRA81C47H966X") {
			t.Errorf("turned by %d: %s", turn, got)
		}
		if !slices.Equal(r.Pages, []int{1}) {
			t.Errorf("changed %v", r.Pages)
		}
	}
}

func TestBlanksRefused(t *testing.T) {
	fill := func(name, value string) []Change {
		return []Change{{Action: "fill", Fields: []Value{{name, value}}}}
	}
	for want, c := range map[string][]Change{
		"has 10":            fill("1.11", "x"),
		"There is no blank": fill("7.1", "x"),
		"does not fit":      fill("1.3", "sette marzo"),
		"of one line":       fill("1.1", "a\nb"),
		"each of 16":        fill("1.8", "RSSMRA81C47H966XYZ"),
		"box to tick":       fill("1.9", "forse"),
		"cannot be written": fill("1.1", "中文"),
		"blanks first":      append([]Change{{Action: "rotate", Pages: "1", Turn: 90}}, fill("1.1", "x")...),
	} {
		if _, err := edit(t, sheet(0, drawnForm()), c...); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}
}

// seal is a picture, blue on nothing, or on white.
func seal(t *testing.T, white bool) []byte {
	t.Helper()
	m := image.NewNRGBA(image.Rect(0, 0, 100, 50))
	for y := range 50 {
		for x := range 100 {
			switch {
			case x < 50:
				m.Set(x, y, color.NRGBA{0, 0, 255, 255})
			case white:
				m.Set(x, y, color.White)
			}
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// seen is the first page of data, a pixel a point.
func seen(t *testing.T, data []byte, wide, high int) image.Image {
	t.Helper()
	m, err := document.PagePictures(bytes.NewReader(data), int64(len(data)), []int{1}, wide, high, document.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	return m[0]
}

func isBlue(m image.Image, x, y int) bool {
	r, _, b, _ := m.At(x, y).RGBA()
	return b > 0xc000 && r < 0x4000
}

func TestPicture(t *testing.T) {
	const wide = 28 // ten millimetres, in points
	for turn, size := range map[int][2]int{0: {600, 800}, 90: {800, 600}, 180: {600, 800}, 270: {800, 600}} {
		// a grey page: what is clear stays grey
		r, err := edit(t, sheet(turn, "0.5 g -900 -900 2000 2000 re f"), Change{Action: "picture", Image: seal(t, false), At: "top-right", Pages: "1", Size: 10})
		if err != nil {
			t.Fatal(err)
		}
		m := seen(t, r.Data, size[0], size[1])
		x, y := m.Bounds().Dx()-margin-wide+5, margin+5
		if !isBlue(m, x, y) {
			t.Errorf("turned by %d: no picture: %v", turn, m.At(x, y))
		}
		if v, _, _, _ := m.At(x+15, y).RGBA(); v < 0x7000 || v > 0x9000 {
			t.Errorf("turned by %d: not clear: %v", turn, m.At(x+15, y))
		}
	}
}

// A signature goes on its line, that is seen through its white.
func TestSignature(t *testing.T) {
	r, err := edit(t, sheet(0, drawnForm()), Change{Action: "picture", Image: seal(t, true), Blank: "1.7", Size: 60})
	if err != nil {
		t.Fatal(err)
	}
	m := seen(t, r.Data, 1200, 1600)
	if x, y := 2*200, 2*(800-450); !isBlue(m, x, y) {
		t.Errorf("no signature: %v", m.At(x, y))
	}
	if v, _, _, _ := m.At(2*250, 2*(800-438)).RGBA(); v > 0xc000 {
		t.Error("the line is hidden by the signature's paper")
	}
}

func TestWrite(t *testing.T) {
	page := sheet(0, "BT /F1 11 Tf 50 500 Td (FIRMA e firma, DICHIARAZIONE: DICHIARA) Tj ET")
	r, err := edit(t, page, Change{Action: "write", Text: "Visto\nè così", At: "bottom-left", Pages: "all"}, Change{Action: "write", Text: "qui", Find: "FIRMA", At: "above"})
	if err != nil {
		t.Fatal(err)
	}
	got := words(t, r.Data)
	if !strings.HasSuffix(got, "Visto\nè così\n\n") || strings.Index(got, "qui") > strings.Index(got, "FIRMA") || len(r.Notes) != 0 {
		t.Errorf("%s %v", got, r.Notes)
	}
	r, err = edit(t, page, Change{Action: "write", Text: "sopra", Find: "DICHIARA", At: "left"})
	if err != nil || len(r.Notes) != 1 {
		t.Errorf("over words, and not said: %v %v", err, r.Notes)
	}
}

// A corner with words in it: what goes there is moved clear of them.
func TestCornerIsClear(t *testing.T) {
	page := sheet(0, "BT /F1 11 Tf 450 755 Td (Codice modulo 1234) Tj ET BT /F1 11 Tf 30 30 Td (piede di pagina) Tj ET")
	for _, at := range []string{"top-right", "top", "bottom-left"} {
		r, err := edit(t, page, Change{Action: "picture", Image: seal(t, true), At: at, Pages: "1", Size: 30})
		if err != nil || strings.Contains(strings.Join(r.Notes, ""), "lies over") || (len(r.Notes) == 1) == (at == "top") {
			t.Errorf("%s: %v %v", at, err, r.Notes)
		}
	}
}

// Two things in one corner do not lie on each other.
func TestCornerOfTwo(t *testing.T) {
	page := sheet(0, "BT /F1 11 Tf 30 30 Td (piede di pagina) Tj ET")
	both := Change{Action: "picture", Image: seal(t, true), At: "bottom-left", Pages: "1", Size: 30}
	r, err := edit(t, page, both, Change{Action: "write", Text: "PAGATO", At: "bottom-left", Pages: "1"})
	if err != nil || strings.Contains(strings.Join(r.Notes, ""), "lies over") {
		t.Errorf("both: %v %v", err, r.Notes)
	}
	if _, err = edit(t, page, both, Change{Action: "write", Text: "PAGATO", At: "above", Pages: "1"}); err != nil {
		t.Errorf("above it: %v", err)
	}
	// where there is no room, the free sides are said
	both.Size = 200
	other := both
	other.Size = 201
	if r, err = edit(t, page, both, other); err != nil || !strings.Contains(strings.Join(r.Notes, " "), "There is room for it at ") {
		t.Errorf("no room: %v %v", err, r.Notes)
	}
}

// The same thing given twice is put once.
func TestTwice(t *testing.T) {
	page := sheet(0, "")
	c := Change{Action: "picture", Image: seal(t, true), At: "top", Pages: "1"}
	one, err := edit(t, page, c)
	if err != nil {
		t.Fatal(err)
	}
	two, err := edit(t, page, c, c)
	if err != nil || len(two.Notes) != 0 || len(two.Data) > len(one.Data)+50 {
		t.Errorf("%v %q: %d bytes, not %d", err, two.Notes, len(two.Data), len(one.Data))
	}
}

// Beside what was put before: at its right, or at its left where there is no
// room.
func TestBeside(t *testing.T) {
	for at, x := range map[string][2]float64{"bottom-left": {130, 160}, "bottom-right": {390, 460}} {
		r, err := edit(t, sheet(0, ""), Change{Action: "picture", Image: seal(t, false), At: at, Pages: "1"}, Change{Action: "write", Text: "PAGATO", At: "beside", Pages: "1"})
		if err != nil {
			t.Fatal(err)
		}
		f, err := with(t.Context(), bytes.NewReader(r.Data), int64(len(r.Data)), func(s *session) (*layout, error) { return s.layoutAt(1) })
		if err != nil {
			t.Fatal(err)
		}
		if g := f.glyphs[0]; g.x0 < x[0] || g.x0 > x[1] || g.y0 > 150 {
			t.Errorf("%s: written at %.0f, %.0f", at, g.x0, g.y0)
		}
	}
}

// All that does not fit is said at once.
func TestAllThatDoesNotFit(t *testing.T) {
	c := Change{Action: "fill", Fields: []Value{{"1.1", "Anna"}, {"1.3", "sette marzo"}, {"1.8", "RSSMRA81C47H966XYZ"}}}
	_, err := edit(t, sheet(0, drawnForm()), c)
	if err == nil || !strings.Contains(err.Error(), "does not fit") || !strings.Contains(err.Error(), "each of 16") {
		t.Error(err)
	}
}

func TestPlacesRefused(t *testing.T) {
	page := sheet(0, "BT /F1 11 Tf 50 500 Td (FIRMA e firma, DICHIARAZIONE: DICHIARA) Tj ET")
	for want, c := range map[string]Change{
		"not on any page": {Action: "write", Text: "x", Find: "assente"},
		"in 2 places":     {Action: "write", Text: "x", Find: "Firma"},
		"out of page 1":   {Action: "write", Text: strings.Repeat("molto lungo ", 20), At: "top", Pages: "1"},
		"Say where":       {Action: "write", Text: "x"},
		"Say the text":    {Action: "write", At: "top", Pages: "1"},
		"4 to 200":        {Action: "write", Text: "x", At: "top", Pages: "1", Size: 900},
		"cannot be read":  {Action: "picture", Image: []byte("ciao"), At: "top", Pages: "1"},
		"in millimetres":  {Action: "picture", Image: seal(t, true), At: "top", Pages: "1", Size: -4},
		"Say the comment": {Action: "comment", Find: "FIRMA"},
	} {
		if _, err := edit(t, page, c); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}
}

func TestMarks(t *testing.T) {
	for turn, size := range map[int][2]int{0: {600, 800}, 90: {800, 600}, 180: {600, 800}, 270: {800, 600}} {
		page := sheet(turn, "BT /F1 20 Tf 100 500 Td (DICHIARAZIONE) Tj 0 -40 Td (l\\222art. DICHIARA) Tj ET")
		r, err := edit(t, page, Change{Action: "highlight", Find: "dichiara"}, Change{Action: "comment", Find: "l'art.", Text: "Perché?"})
		if err != nil {
			t.Fatal(err)
		}
		m := seen(t, r.Data, size[0], size[1])
		if yellow(m, 100, 260, 507) || !yellow(m, 160, 240, 467) || !yellow(m, 100, 140, 467) {
			t.Errorf("turned by %d: whole words are to be marked, and only they", turn)
		}
		if !strings.Contains(plain(t, r.Data), "Contents") {
			t.Error("the comment is not there")
		}
	}
}

// yellow: some of the row y, from the bottom, is, from x0 to x1.
func yellow(m image.Image, x0, x1, y int) bool {
	for x := x0; x < x1; x++ {
		if r, _, b, _ := m.At(x, m.Bounds().Dy()-y).RGBA(); r > 0xc000 && b < 0x6000 {
			return true
		}
	}
	return false
}

// A PDF written with less than it had is an error, not a file.
func TestReread(t *testing.T) {
	data := letters("AB")
	_, err := with(t.Context(), bytes.NewReader(data), int64(len(data)), func(s *session) (int, error) {
		if err := s.reread(data); err != nil {
			t.Errorf("the same: %v", err)
		}
		if err := s.reread(letters("A")); err == nil || !strings.Contains(err.Error(), "lose pages") {
			t.Errorf("a page less: %v", err)
		}
		less := bytes.Replace(data, []byte("(page B) Tj"), []byte("(page) Tj  "), 1)
		if err := s.reread(less); err == nil || !strings.Contains(err.Error(), "on page 2") {
			t.Errorf("a letter less: %v", err)
		}
		return 0, nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// A watermark goes across the middle, and leaves what is under it seen.
func TestWatermark(t *testing.T) {
	for turn, size := range map[int][2]int{0: {600, 800}, 90: {800, 600}} {
		r, err := edit(t, sheet(turn, "0 g 290 300 20 200 re f"), Change{Action: "watermark", Text: "BOZZA"})
		if err != nil || !slices.Equal(r.Pages, []int{1}) {
			t.Fatal(err, r.Pages)
		}
		m := seen(t, r.Data, size[0], size[1])
		if n := greys(m); n < 3000 {
			t.Errorf("turned by %d: %d points of it are seen", turn, n)
		}
	}
	if _, err := edit(t, letters("A"), Change{Action: "watermark", Text: strings.Repeat("a", 41)}); err == nil {
		t.Error("too long a text")
	}
}

// greys counts the light grey points of m.
func greys(m image.Image) int {
	n := 0
	for x := range m.Bounds().Dx() {
		for y := range m.Bounds().Dy() {
			if v, _, _, _ := m.At(x, y).RGBA(); v > 0xb000 && v < 0xf000 {
				n++
			}
		}
	}
	return n
}

func TestBookmarks(t *testing.T) {
	data := told()
	got, err := Bookmarks(t.Context(), bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	want := []Bookmark{{"MARK-1", 1, 0}, {"MARK-2", 2, 0}, {"MARK-2-3", 3, 1}, {"MARK-2-2", 2, 1}}
	if !slices.Equal(got, want) {
		t.Errorf("%v", got)
	}
}

// After a stamp, right is the stamp's and not the page's.
func TestRightOfTheStamp(t *testing.T) {
	page := sheet(0, "BT /F1 11 Tf 30 700 Td (titolo) Tj ET")
	put := Change{Action: "picture", Image: seal(t, true), At: "bottom-left", Pages: "1", Size: 30}
	var made [][]byte
	for _, at := range []string{"beside", "right"} {
		r, err := edit(t, page, put, Change{Action: "write", Text: "PAGATO", At: at, Pages: "1"})
		if err != nil || len(r.Notes) != 0 {
			t.Fatal(at, err, r.Notes)
		}
		made = append(made, pageOf(t, r.Data, 1))
	}
	if !bytes.Equal(made[0], made[1]) {
		t.Error("right is not beside it")
	}
}

// Of a PDF of one page there is no need to say which.
func TestTheOnlyPage(t *testing.T) {
	if _, err := edit(t, sheet(0, "BT /F1 11 Tf 30 700 Td (titolo) Tj ET"), Change{Action: "write", Text: "PAGATO", At: "bottom-left"}); err != nil {
		t.Error(err)
	}
	if _, err := edit(t, twoOf("BT /F1 11 Tf 30 700 Td (titolo) Tj ET"), Change{Action: "write", Text: "PAGATO", At: "bottom-left"}); err == nil {
		t.Error("two pages, and none said")
	}
}
