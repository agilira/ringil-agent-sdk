// audit_test.go: what the audit of 31/12 found
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"bytes"
	"image"
	"image/png"
	"strconv"
	"strings"
	"testing"

	"github.com/agilira/go-errors"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"

	"github.com/agilira/ringil-agent-sdk/document"
)

// Letters the engine keeps but does not draw are refused; an accent apart
// from its letter is not one of them.
func TestFieldLettersAreSeen(t *testing.T) {
	for _, no := range []string{"Дмитрий", "Şahin", "北京"} {
		if _, err := edit(t, form(), Change{Action: "fill", Fields: []Value{{"nome", no}}}); err == nil || !strings.Contains(err.Error(), "would not show") {
			t.Errorf("%s: %v", no, err)
		}
	}
	r, err := edit(t, form(), Change{Action: "fill", Fields: []Value{{"nome", "Perche\u0301"}}})
	if err != nil {
		t.Fatal(err)
	}
	holds(t, r.Data, Value{"nome", "Perché"})
}

func stream(said string) string {
	return "<</Length " + strconv.Itoa(len(said)) + ">>\nstream\n" + said + "\nendstream"
}

// boxes is a form of those fields and places on its page, that are objects
// from the sixth on.
func boxes(fields, notes string, more ...string) []byte {
	return built(append([]string{
		"<</Type/Catalog/Pages 2 0 R/AcroForm<</Fields[" + fields + "]/DR<</Font<</Helv 5 0 R>>>>/DA(/Helv 11 Tf 0 g)>>>>",
		"<</Type/Pages/Kids[3 0 R]/Count 1>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 400 400]/Contents 4 0 R/Resources<</Font<</F 5 0 R>>>>/Annots[" + notes + "]>>",
		stream("BT /F 12 Tf 40 350 Td (Modulo) Tj ET"),
		"<</Type/Font/Subtype/Type1/BaseFont/Helvetica/Encoding/WinAnsiEncoding>>",
	}, more...)...)
}

// Boxes of one name that stand for different things are a choice.
func TestBoxesOfOneName(t *testing.T) {
	tick := func(on string, x int) string {
		return "<</Type/Annot/Subtype/Widget/Parent 6 0 R/P 3 0 R/F 4/AS/Off/Rect[" + strconv.Itoa(x) + " 300 " + strconv.Itoa(x+12) + " 312]/AP<</N<</" + on + " 9 0 R/Off 10 0 R>>>>>>"
	}
	shape := "<</Type/XObject/Subtype/Form/BBox[0 0 12 12]/Length 0>>\nstream\n\nendstream"
	data := boxes("6 0 R", "7 0 R 8 0 R", "<</FT/Btn/T(sesso)/Kids[7 0 R 8 0 R]>>", tick("M", 40), tick("F", 80), shape, shape)
	if f := formOf(t, data)["sesso"]; f.Kind != Choice || strings.Join(f.Options, "") != "MF" {
		t.Fatalf("read as %+v", f)
	}
	for _, v := range []string{"M", "F"} {
		r, err := edit(t, data, Change{Action: "fill", Fields: []Value{{"sesso", v}}})
		if err != nil {
			t.Fatal(err)
		}
		holds(t, r.Data, Value{"sesso", v})
	}
	if _, err := edit(t, data, Change{Action: "fill", Fields: []Value{{"sesso", "yes"}}}); err == nil || !strings.Contains(err.Error(), "M, F") {
		t.Errorf("yes: %v", err)
	}
}

// A field shown in two places is whole in both, or refused.
func TestFieldInTwoPlaces(t *testing.T) {
	at := func(rect string) string {
		return "<</Type/Annot/Subtype/Widget/Parent 6 0 R/P 3 0 R/F 4/Rect[" + rect + "]>>"
	}
	data := boxes("6 0 R", "7 0 R 8 0 R", "<</FT/Tx/T(nome)/DA(/Helv 11 Tf 0 g)/Kids[7 0 R 8 0 R]>>", at("40 300 390 320"), at("40 200 90 220"))
	_, err := edit(t, data, Change{Action: "fill", Fields: []Value{{"nome", "Alessandro Giovanni Montecitorio"}}})
	if err == nil || !strings.Contains(err.Error(), "does not fit") {
		t.Fatal(err)
	}
	if _, err := edit(t, data, Change{Action: "fill", Fields: []Value{{"nome", "Ada"}}}); err != nil {
		t.Fatal(err)
	}
}

// A signature under another field is seen as any other.
func TestSignedUnderAField(t *testing.T) {
	data := boxes("6 0 R", "7 0 R", "<</T(Modulo)/Kids[7 0 R]>>",
		"<</Type/Annot/Subtype/Widget/FT/Sig/T(Firma)/Parent 6 0 R/P 3 0 R/F 4/Rect[40 100 140 130]/V 8 0 R>>",
		"<</Type/Sig/Filter/Adobe.PPKLite/SubFilter/adbe.pkcs7.detached/ByteRange[0 10 20 10]/Contents<00112233>>>")
	if _, err := edit(t, data, Change{Action: "rotate", Pages: "1", Turn: 90}); !errors.HasCode(err, ErrSigned) {
		t.Fatal(err)
	}
	// Adobe's own, for Reader to save the form, is of no one
	rights := bytes.Replace(form(), []byte("/Type /Catalog"), []byte("/Type /Catalog /Perms<</UR3<</Type/Sig/Filter/Adobe.PPKLite/ByteRange[0 1 2 3]/Contents<3080>>>>>"), 1)
	if _, err := edit(t, rights, Change{Action: "rotate", Pages: "1", Turn: 90}); err != nil {
		t.Error(err)
	}
}

// What only Adobe's programs show is not changed, for all of it would go.
func TestDynamicFormRefused(t *testing.T) {
	data := built("<</Type/Catalog/Pages 2 0 R/NeedsRendering true/AcroForm<</Fields[]/XFA 5 0 R>>>>",
		"<</Type/Pages/Kids[3 0 R]/Count 1>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 400 400]/Contents 4 0 R>>",
		stream(""), stream("<xdp:xdp/>"))
	if _, err := edit(t, data, Change{Action: "rotate", Pages: "1", Turn: 90}); !errors.HasCode(err, ErrLocked) {
		t.Fatal(err)
	}
}

func TestBlankFilledTwice(t *testing.T) {
	fill := func(names ...string) Change {
		c := Change{Action: "fill"}
		for _, n := range names {
			c.Fields = append(c.Fields, Value{n, "Ada"})
		}
		return c
	}
	for _, c := range [][]Change{{fill("1.1", "1.01")}, {fill("1.1"), fill("1.1", "1.2")}} {
		if _, err := edit(t, sheet(0, drawnForm()), c...); err == nil || !strings.Contains(err.Error(), "twice") {
			t.Errorf("%v", err)
		}
	}
}

// What is written over something drawn is told of, and on dark it is white.
func TestWrittenOverDrawings(t *testing.T) {
	r, err := edit(t, sheet(0, "0 0 0.3 rg 0 0 600 800 re f"), Change{Action: "write", Text: "MMMMMMMM", At: "center", Size: 40, Pages: "1"})
	if err != nil {
		t.Fatal(err)
	}
	if m := seen(t, r.Data, 400, 400); !light(m) {
		t.Error("nothing light on the dark page")
	}
	r, err = edit(t, sheet(0, "0 G 3 w 0 400 m 600 400 l S"), Change{Action: "write", Text: "Bozza", At: "center", Size: 20, Pages: "1"})
	if err != nil || !strings.Contains(strings.Join(r.Notes, ""), "lies over") {
		t.Errorf("%v: %q", err, r.Notes)
	}
}

func light(m image.Image) bool {
	b := m.Bounds()
	for y := b.Dy() / 3; y < b.Dy()*2/3; y++ {
		for x := range b.Dx() {
			if r, _, _, _ := m.At(b.Min.X+x, b.Min.Y+y).RGBA(); r > 0xf000 {
				return true
			}
		}
	}
	return false
}

func TestTabsAndControls(t *testing.T) {
	r, err := edit(t, sheet(0, ""), Change{Action: "write", Text: "Łuno\tdue\u00a0tre\u200b\x07", At: "center", Pages: "1"})
	if err != nil {
		t.Fatal(err)
	}
	if got := words(t, r.Data); !strings.Contains(got, "uno") || strings.ContainsAny(got, "ÿ\x07\u200b") {
		t.Errorf("%q", got)
	}
}

// One picture on many pages is in the PDF once.
func TestPictureOnManyPagesIsKeptOnce(t *testing.T) {
	img := seal(t, false)
	size := func(pages int) int {
		var all []Source
		for range pages {
			all = append(all, source("a", sheet(0, ""), ""))
		}
		many, err := Merge(t.Context(), all, Options{})
		if err != nil {
			t.Fatal(err)
		}
		r, err := edit(t, many.Data, Change{Action: "picture", Image: img, At: "top-right", Pages: "all"})
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Pages) != pages || !anyBlue(seen(t, r.Data, 400, 400)) {
			t.Errorf("%d pages changed of %d, or not seen", len(r.Pages), pages)
		}
		return bytes.Count(r.Data, []byte("/Subtype/Image")) + bytes.Count(r.Data, []byte("/Subtype /Image"))
	}
	if two, six := size(2), size(6); two == 0 || two != six {
		t.Errorf("%d pictures on 2 pages, %d on 6", two, six)
	}
}

func anyBlue(m image.Image) bool {
	b := m.Bounds()
	for y := range b.Dy() {
		for x := range b.Dx() {
			if isBlue(m, x, y) {
				return true
			}
		}
	}
	return false
}

// A layer its author hid stays hidden in PDFs put together.
func TestMergeKeepsLayersHidden(t *testing.T) {
	data := func(state string) []byte {
		return built("<</Type/Catalog/Pages 2 0 R/OCProperties<</OCGs[5 0 R]/D<<"+state+"/Order[5 0 R]>>>>>>",
			"<</Type/Pages/Kids[3 0 R]/Count 1>>",
			"<</Type/Page/Parent 2 0 R/MediaBox[0 0 400 400]/Contents 4 0 R/Resources<</Properties<</L 5 0 R>>>>>>",
			stream("/OC /L BDC 0 0 1 rg 0 0 400 400 re f EMC"),
			"<</Type/OCG/Name(Segreto)>>")
	}
	hidden, shown := data("/OFF[5 0 R]"), data("")
	for _, c := range []struct {
		all  [][]byte
		blue string
	}{
		{[][]byte{sheet(0, ""), hidden}, "no no"},
		{[][]byte{shown, hidden}, "yes no"},
		{[][]byte{hidden, shown}, "no yes"},
		{[][]byte{data("/BaseState/OFF"), data("/BaseState/OFF/ON[5 0 R]")}, "no yes"},
	} {
		r, err := Merge(t.Context(), []Source{source("a", c.all[0], ""), source("b", c.all[1], "")}, Options{})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, p := range []string{"1", "2"} {
			one, err := edit(t, r.Data, Change{Action: "keep", Pages: p})
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, map[bool]string{true: "yes", false: "no"}[anyBlue(seen(t, one.Data, 40, 40))])
		}
		if s := strings.Join(got, " "); s != c.blue {
			t.Errorf("seen: %s, want %s", s, c.blue)
		}
	}
}

// The PDF that cannot be put with others is named.
func TestMergeNamesTheBadOne(t *testing.T) {
	bad := built("<</Type/Catalog/Pages 2 0 R>>", "<</Type/Pages/Kids[3 0 R]/Count 1>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 400 400]/Contents 4 0 R/Annots[<</Type/Annot/Subtype/Polygon/Rect[0 0 9 9]>>]>>", stream(""))
	_, err := Merge(t.Context(), []Source{source("a.pdf", sheet(0, ""), ""), source("b.pdf", bad, "")}, Options{})
	if err == nil || !strings.Contains(err.Error(), "b.pdf") {
		t.Fatal(err)
	}
}

// What goes on many pages is where it would be on one, on pages turned too,
// and follows them when they are moved; the pages keep what they say.
func TestStampsLieWhereTheyWould(t *testing.T) {
	var all []Source
	for _, turn := range []int{0, 90, 180, 270} {
		all = append(all, source("a", sheet(turn, "BT /F1 20 Tf 100 400 Td (Testo) Tj ET 5 0 0 5 0 0 cm"), ""))
	}
	many, err := Merge(t.Context(), all, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []Change{
		{Action: "watermark", Text: "BOZZA"},
		{Action: "write", Text: "Riga uno\nRiga due", At: "bottom-right", Size: 20},
		{Action: "picture", Image: seal(t, false), At: "top-left"},
	} {
		c.Pages = "all"
		r, err := edit(t, many.Data, c, Change{Action: "move", Pages: "1", After: to(4)})
		if err != nil {
			t.Fatal(c.Action, err)
		}
		for i := range 4 {
			c.Pages = "1"
			one, err := edit(t, pageOf(t, many.Data, i+1), c)
			if err != nil {
				t.Fatal(err)
			}
			now := pageOf(t, r.Data, (i+3)%4+1)
			if !strings.Contains(words(t, now), "Testo") {
				t.Errorf("%s: page %d lost its words", c.Action, i+1)
			}
			if d := unlike(seen(t, one.Data, 300, 400), seen(t, now, 300, 400)); d > 60 {
				t.Errorf("%s, page %d: %d points differ from the one alone", c.Action, i+1, d)
			}
		}
	}
}

func pageOf(t *testing.T, data []byte, page int) []byte {
	t.Helper()
	r, err := edit(t, data, Change{Action: "keep", Pages: strconv.Itoa(page)})
	if err != nil {
		t.Fatal(err)
	}
	return r.Data
}

func unlike(a, b image.Image) int {
	n := 0
	for y := range a.Bounds().Dy() {
		for x := range a.Bounds().Dx() {
			r, _, _, _ := a.At(a.Bounds().Min.X+x, a.Bounds().Min.Y+y).RGBA()
			q, _, _, _ := b.At(b.Bounds().Min.X+x, b.Bounds().Min.Y+y).RGBA()
			if max(r, q)-min(r, q) > 0x4000 {
				n++
			}
		}
	}
	return n
}

// A text is not written over a field: it goes in it, unless the field would
// not show its letters.
func TestWriteOverField(t *testing.T) {
	data := form()
	if n, err := Fields(t.Context(), bytes.NewReader(data), int64(len(data))); err != nil || n < 7 {
		t.Fatal(n, err)
	}
	over := func(text string, size float64, at string) error {
		_, err := edit(t, data, Change{Action: "write", Text: text, At: at, Size: size, Pages: "1"})
		return err
	}
	if err := over("Anna Rossi", 60, "top-left"); err == nil || !strings.Contains(err.Error(), "\"nome\": write in it with fill") {
		t.Error(err)
	}
	if a, b := over("Анна", 60, "top-left"), over("Anna Rossi", 12, "bottom-right"); a != nil || b != nil {
		t.Error(a, b)
	}
}

// A patch of one color is not put over what is there.
func TestPatchRefused(t *testing.T) {
	m := image.NewNRGBA(image.Rect(0, 0, 60, 20))
	for i := range m.Pix {
		m.Pix[i] = 255
	}
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	if _, err := edit(t, form(), Change{Action: "picture", Image: b.Bytes(), At: "top", Pages: "1"}); err == nil || !strings.Contains(err.Error(), "of one color") {
		t.Error(err)
	}
}

// twoOf is a PDF of two pages that draw so.
func twoOf(draws string) []byte {
	return built(
		"<</Type/Catalog/Pages 2 0 R>>", "<</Type/Pages/Kids[3 0 R 4 0 R]/Count 2>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 612 792]/Contents 5 0 R/Resources<</Font<</F1 6 0 R>>>>>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 612 792]/Contents 5 0 R/Resources<</Font<</F1 6 0 R>>>>>>",
		"<</Length "+strconv.Itoa(len(draws))+">>\nstream\n"+draws+"\nendstream",
		"<</Type/Font/Subtype/Type1/BaseFont/Helvetica>>")
}

// What is put on a page that leaves a cut or a scale open is seen, in its
// place and as large as it is.
func TestPagesLeftOpen(t *testing.T) {
	for _, draws := range []string{
		"BT /F1 12 Tf 72 700 Td (Q \\) W q) Tj ET",
		"q 0 0 300 300 re W n BT /F1 12 Tf 72 200 Td (a) Tj ET",
		"0 0 300 300 re W n BT /F1 12 Tf 72 200 Td (a) Tj ET",
		"Q BT /F1 12 Tf 72 700 Td (a) Tj ET 0.5 0 0 0.5 0 0 cm",
		"q 0.5 0 0 0.5 0 0 cm Q Q Q q q 2 0 0 2 0 0 cm",
		"BT 7 Tr /F1 12 Tf 72 200 Td (a) Tj ET",
	} {
		for _, pages := range []string{"1", "all"} {
			r, err := edit(t, twoOf(draws), Change{Action: "write", Text: "PROVA", At: "bottom-right", Size: 40, Pages: pages})
			if err != nil {
				t.Fatal(draws, err)
			}
			if left, top := seenAt(t, r.Data); left < 400 || left > 470 || top < 700 || top > 760 {
				t.Errorf("%s, pages %s: seen from %d, %d", draws, pages, left, top)
			}
		}
	}
}

// seenAt is where, in the lower right of the first page, something is seen.
func seenAt(t *testing.T, data []byte) (left, top int) {
	t.Helper()
	all, err := document.PagePictures(bytes.NewReader(data), int64(len(data)), []int{1}, 612, 792, document.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	left, top = 9999, 9999
	for y := 400; y < 792; y++ {
		for x := 320; x < 612; x++ {
			if r, _, _, _ := all[0].At(x, y).RGBA(); r < 0x8000 {
				left, top = min(left, x), min(top, y)
			}
		}
	}
	return left, top
}

// A field is not covered, on one page or on many; a picture goes beside it.
func TestFieldsNotCovered(t *testing.T) {
	_, err := edit(t, form(), Change{Action: "write", Text: "Anna Rossi", At: "top-left", Size: 60, Pages: "1,2"})
	if err == nil || !strings.Contains(err.Error(), "write in it with fill") {
		t.Error(err)
	}
	r, err := edit(t, form(), Change{Action: "picture", Image: seal(t, false), At: "top-left", Size: 200, Pages: "1"})
	if err != nil || len(r.Notes) == 0 || !strings.Contains(r.Notes[0], "lies over") {
		t.Error(err, r.Notes)
	}
}

func TestSpelled(t *testing.T) {
	for _, c := range []struct {
		text  string
		boxes int
		want  string
	}{
		{"DE LUCA", 10, "DE LUCA"}, {"DE LUCA", 6, "DE LUCA"}, {"12/A", 5, "12/A"}, {"07/03/1981", 8, "07031981"},
		{"07.03.1981", 8, "07031981"}, {"7/3/1981", 8, "07031981"}, {"10.3.1981", 8, "10031981"}, {"7-3-1981", 8, "07031981"}, {"7/3/1981", 10, "7/3/1981"}, {"RSS MRA 81C47 H966X", 16, "RSSMRA81C47H966X"}, {"1.234.567", 7, "1.234.567"},
	} {
		if got := spelled(c.text, c.boxes); got != c.want {
			t.Errorf("%s in %d: %s", c.text, c.boxes, got)
		}
	}
}

// Who made a PDF, and its title, stay when a page of it is closed.
func TestTitleKeptWhenLeftOpen(t *testing.T) {
	data := bytes.Replace(built(
		"<</Type/Catalog/Pages 2 0 R>>", "<</Type/Pages/Kids[3 0 R]/Count 1>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 612 792]/Contents 4 0 R>>",
		"<</Length 19>>\nstream\n0 0 300 500 re W n \nendstream",
		"<</Title(Contratto)/Author(Anna)>>"), []byte("/Root 1 0 R"), []byte("/Root 1 0 R /Info 5 0 R"), 1)
	r, err := edit(t, data, Change{Action: "write", Text: "PROVA", At: "top-right"})
	if err != nil {
		t.Fatal(err)
	}
	f, err := api.PDFInfo(t.Context(), bytes.NewReader(r.Data), "", nil, false, model.NewDefaultConfiguration())
	if err != nil {
		t.Fatal(err)
	}
	if f.Title != "Contratto" || f.Author != "Anna" {
		t.Errorf("title %q, author %q", f.Title, f.Author)
	}
}

// What is put where the page hides it is an error, not a success: the bytes of
// a picture in the page end where they seem not to.
func TestUnseenIsSaid(t *testing.T) {
	_, err := edit(t, twoOf("BI /W 1 /H 1 /BPC 8 /CS /G ID \x80 EI ( EI 0 0 300 300 re W n"), Change{Action: "write", Text: "PROVA", At: "top-right", Pages: "1"})
	if err != nil && !strings.Contains(err.Error(), "is not seen there") {
		t.Error(err)
	}
	if err == nil {
		t.Error("said to be done")
	}
}

// After a signature on its line, right is the signature's.
func TestNextToASignature(t *testing.T) {
	page := sheet(0, "BT /F1 11 Tf 60 400 Td (FIRMA) Tj ET 60 360 m 220 360 l S")
	r, err := edit(t, page, Change{Action: "picture", Image: seal(t, true), Find: "FIRMA", At: "below", Size: 20}, Change{Action: "write", Text: "31/12/2026", At: "right"})
	if err != nil {
		t.Fatal(err)
	}
	all, err := document.PagePictures(bytes.NewReader(r.Data), int64(len(r.Data)), []int{1}, 612, 792, document.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	for y := 100; y < 792; y++ {
		for x := 400; x < 560; x++ {
			if r, _, _, _ := all[0].At(x, y).RGBA(); r < 0x8000 {
				t.Fatalf("the date is at %d, %d", x, y)
			}
		}
	}
}

// All the pages where something went elsewhere are told.
func TestAllMovedAreTold(t *testing.T) {
	r, err := edit(t, twoOf("BT /F1 12 Tf 540 765 Td (pieno) Tj ET"), Change{Action: "write", Text: "PROVA", At: "top-right", Pages: "all"})
	if err != nil || len(r.Notes) != 1 || !strings.HasPrefix(r.Notes[0], "On pages 1, 2 the top-right is full") {
		t.Error(err, r.Notes)
	}
}
