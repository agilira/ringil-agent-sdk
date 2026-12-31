// lighten_test.go: PDFs made to weigh less
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"bytes"
	"encoding/hex"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"math"
	"math/rand/v2"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/agilira/go-errors"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

const photoWide, photoHigh = 1200, 800

// photo is a picture of many colors, that a JPEG packs well.
func photo() *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, photoWide, photoHigh))
	some := rand.New(rand.NewPCG(1, 2))
	for y := range photoHigh {
		for x := range photoWide {
			n := uint8(some.IntN(24))
			m.SetRGBA(x, y, color.RGBA{uint8(x*200/photoWide) + n, uint8(y*200/photoHigh) + n, 90 + n, 255})
		}
	}
	return m
}

func asJPEG(t *testing.T, m image.Image) string {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, m, &jpeg.Options{Quality: 97}); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func packedDots(t *testing.T, m image.Image) string {
	t.Helper()
	data, err := deflated(dotsOf(m))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// pictured is a picture in a PDF; more is what else it says of itself.
func pictured(how, colors, more, data string) string {
	return "<</Type/XObject/Subtype/Image/Width " + strconv.Itoa(photoWide) + "/Height " + strconv.Itoa(photoHigh) + "/BitsPerComponent 8/ColorSpace/" + colors + "/Filter/" + how + more + "/Length " + strconv.Itoa(len(data)) + ">>\nstream\n" + data + "\nendstream"
}

// chained is a picture packed more than once.
func chained(how, data string) string {
	return strings.Replace(pictured(how, "DeviceRGB", "", data), "/Filter/"+how, "/Filter[/"+how+"]", 1)
}

func packedBytes(t *testing.T, data string) string {
	t.Helper()
	out, err := deflated([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// showing is a PDF of a page that draws what content says, with the pictures
// or drawings given, /X6 the first.
func showing(content string, things ...string) []byte {
	names := ""
	for i := range things {
		n := strconv.Itoa(i + 6)
		names += "/X" + n + " " + n + " 0 R"
	}
	return built(append([]string{
		"<</Type/Catalog/Pages 2 0 R>>",
		"<</Type/Pages/Kids[3 0 R]/Count 1>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 600 800]/Contents 4 0 R/Resources<</Font<</F 5 0 R>>/XObject<<" + names + ">>>>>>",
		stream("BT /F 12 Tf 40 750 Td (Volantino) Tj ET " + content),
		"<</Type/Font/Subtype/Type1/BaseFont/Helvetica>>",
	}, things...)...)
}

// pictureIn is the n-th picture in data.
func pictureIn(t *testing.T, data []byte, n int) types.StreamDict {
	t.Helper()
	f := read(t, data)
	for _, i := range sorted(f) {
		if d, ok := pictureAt(f, i); ok {
			if n--; n == 0 {
				return d
			}
		}
	}
	t.Fatal("no such picture")
	return types.StreamDict{}
}

// A picture is as fine as it is seen, wherever it is drawn from.
func TestLighten(t *testing.T) {
	m := photo()
	jpg := pictured("DCTDecode", "DeviceRGB", "", asJPEG(t, m))
	for name, c := range map[string]struct {
		data []byte
		wide int
	}{
		"a JPEG":            {showing("q 288 0 0 192 50 400 cm /X6 Do Q", jpg), 600},
		"in letters":        {showing("q 288 0 0 192 50 400 cm /X6 Do Q", chained("ASCIIHexDecode/DCTDecode", hex.EncodeToString([]byte(asJPEG(t, m)))+">")), 600},
		"packed twice":      {showing("q 288 0 0 192 50 400 cm /X6 Do Q", chained("FlateDecode/DCTDecode", packedBytes(t, asJPEG(t, m)))), 600},
		"dots":              {showing("q 288 0 0 192 50 400 cm /X6 Do Q", pictured("FlateDecode", "DeviceRGB", "", packedDots(t, m))), 600},
		"twice":             {showing("q 72 0 0 48 50 700 cm /X6 Do Q q 288 0 0 192 50 400 cm /X6 Do Q", jpg), 600},
		"turned":            {showing("q 0 288 -192 0 300 400 cm /X6 Do Q", jpg), 600},
		"one scale on more": {showing("q 2 0 0 2 0 0 cm q 144 0 0 96 25 200 cm /X6 Do Q Q", jpg), 600},
		"in a drawing":      {showing("q 2 0 0 2 0 0 cm /X7 Do Q", jpg, "<</Type/XObject/Subtype/Form/BBox[0 0 400 400]/Matrix[.5 0 0 .5 0 0]/Resources<</XObject<</P 6 0 R>>>>/Length 33>>\nstream\nq 288 0 0 192 50 100 cm /P Do Q  \nendstream"), 600},
		"larger than fine":  {showing("q 600 0 0 400 0 300 cm /X6 Do Q", jpg), photoWide},
	} {
		r, err := edit(t, c.data, Change{Action: "lighten"})
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if len(r.Data)*2 > len(c.data) || len(r.Notes) != 1 || !strings.Contains(r.Notes[0], "it was "+weight(len(c.data))) {
			t.Errorf("%s: %d of %d, %q", name, len(r.Data), len(c.data), r.Notes)
		}
		if d := pictureIn(t, r.Data, 1); *d.IntEntry("Width") != c.wide || !d.HasSoleFilterNamed("DCTDecode") {
			t.Errorf("%s: %v", name, d.Dict)
		}
	}
}

// What would not be seen the same is left as it was, or as it is packed.
func TestLightenLeaves(t *testing.T) {
	m := photo()
	jpg := asJPEG(t, m)
	rest := pictured("DCTDecode", "DeviceRGB", "", jpg)
	drawn := "q 72 0 0 48 50 400 cm /X6 Do Q q 72 0 0 48 50 200 cm /X7 Do Q"
	for name, odd := range map[string]string{
		"turned about":    pictured("DCTDecode", "DeviceRGB", "/Decode[1 0 1 0 1 0]", jpg),
		"keyed":           pictured("DCTDecode", "DeviceRGB", "/Mask[250 255 250 255 250 255]", jpg),
		"other colors":    pictured("DCTDecode", "DeviceCMYK", "", jpg),
		"not as it says":  pictured("DCTDecode", "DeviceGray", "", jpg),
		"shorter than so": pictured("FlateDecode", "DeviceRGB", "", packedDots(t, m.SubImage(image.Rect(0, 0, photoWide, 9)))[:200]),
	} {
		f := read(t, showing(drawn, odd, rest))
		was, _ := pictureAt(f, 6)
		s := &session{ctx: t.Context()}
		all, err := s.picturesOf(f, nil)
		if err != nil {
			t.Fatal(name, err)
		}
		if err := all.take(t.Context(), usual); err != nil {
			t.Fatal(name, err)
		}
		if is, _ := pictureAt(f, 6); !bytes.Equal(is.Raw, was.Raw) {
			t.Errorf("%s: changed", name)
		}
		if is, _ := pictureAt(f, 7); len(is.Raw) >= len(jpg) {
			t.Errorf("%s: the other was not", name)
		}
	}
}

// A drawing of few colors, and what a picture is seen through, get no JPEG's
// dirt.
func TestLightenKeepsEdges(t *testing.T) {
	drawing, veil := image.NewRGBA(image.Rect(0, 0, photoWide, photoHigh)), image.NewGray(image.Rect(0, 0, photoWide, photoHigh))
	some := rand.New(rand.NewPCG(3, 4))
	for i := range veil.Pix {
		veil.Pix[i] = uint8(255 * (i / 40 % 2))
		ink := color.RGBA{200, 30, 30, 255}
		if some.IntN(3) == 0 {
			ink = color.RGBA{255, 255, 255, 255}
		}
		drawing.SetRGBA(i%photoWide, i/photoWide, ink)
	}
	data := showing("q 144 0 0 96 50 400 cm /X6 Do Q",
		pictured("FlateDecode", "DeviceRGB", "/SMask 7 0 R", packedDots(t, drawing)), pictured("FlateDecode", "DeviceGray", "", packedDots(t, veil)))
	r, err := edit(t, data, Change{Action: "lighten"})
	if err != nil {
		t.Fatal(err)
	}
	for n := 1; n <= 2; n++ {
		if d := pictureIn(t, r.Data, n); !d.HasSoleFilterNamed("FlateDecode") || *d.IntEntry("Width") != 300 {
			t.Errorf("%d: %v", n, d.Dict)
		}
	}
}

// How much it may weigh is reached with the finest pictures that do, or it is
// said that it is not.
func TestLightenUnder(t *testing.T) {
	data := showing("q 576 0 0 384 10 300 cm /X6 Do Q", pictured("DCTDecode", "DeviceRGB", "", asJPEG(t, photo())))
	last := len(data)
	for _, under := range []int{200, 100, 60} {
		r, err := edit(t, data, Change{Action: "lighten", Under: under})
		if err != nil || len(r.Data) > under*1000 || len(r.Data) > last || len(r.Notes) != 1 {
			t.Fatalf("%d: %v %d %q", under, err, len(r.Data), r.Notes)
		}
		last = len(r.Data)
	}
}

// It is not given heavier than asked, but offered; with other changes it is.
func TestLightenUnderOffered(t *testing.T) {
	data := showing("q 576 0 0 384 10 300 cm /X6 Do Q", pictured("DCTDecode", "DeviceRGB", "", asJPEG(t, photo())))
	_, err := edit(t, data, Change{Action: "lighten", Under: 1})
	if !errors.HasCode(err, ErrStays) || !strings.Contains(err.Error(), "cannot weigh 1 KB") {
		t.Fatal(err)
	}
	if m := Offered.FindStringSubmatch(err.Error()); m == nil {
		t.Error("nothing offered")
	} else if under, _ := strconv.Atoi(m[1]); under == 0 {
		t.Error(m)
	} else if r, err := edit(t, data, Change{Action: "lighten", Under: under}); err != nil || len(r.Data) > under*1000 {
		t.Errorf("%d: %v", under, err)
	}
	if r, err := edit(t, data, Change{Action: "lighten", Under: 1}, Change{Action: "rotate", Turn: 90}); err != nil || len(r.Notes) != 2 {
		t.Errorf("%v %q", err, r.Notes)
	}
}

func TestLightenUnderRefused(t *testing.T) {
	data := showing("q 576 0 0 384 10 300 cm /X6 Do Q", pictured("DCTDecode", "DeviceRGB", "", asJPEG(t, photo())))
	if _, err := edit(t, data, Change{Action: "lighten", Under: len(data)/1000 + 1}); err == nil || !strings.Contains(err.Error(), "already") {
		t.Error(err)
	}
	if _, err := edit(t, data, Change{Action: "lighten", Under: -5}); !errors.HasCode(err, ErrInput) || strings.Contains(err.Error(), "already") {
		t.Errorf("negative under: %v", err)
	}
	if _, err := edit(t, nil, Change{Action: "lighten"}); err == nil || strings.Contains(err.Error(), "already") {
		t.Errorf("empty data: %v", err)
	}
}

func TestLightenRefused(t *testing.T) {
	if _, err := edit(t, letters("AB"), Change{Action: "lighten"}); err == nil || !strings.Contains(err.Error(), "without touching what is written") {
		t.Error(err)
	}
	signed := form("/SigFlags 3")
	signed = bytes.Replace(signed, []byte("/T (protocollo) /V (77)"), []byte("/FT /Sig /V<</Contents(x)>>"), 1)
	if _, err := edit(t, signed, Change{Action: "lighten"}); !errors.HasCode(err, ErrSigned) {
		t.Error(err)
	}
}

// It comes after the other changes, wherever it was said, and they are kept
// though nothing is spared.
func TestLightenWithOthers(t *testing.T) {
	r, err := edit(t, letters("ABC"), Change{Action: "lighten"}, Change{Action: "remove", Pages: "2"})
	if err != nil || pagesOf(t, r.Data) != "AC" || r.Count != 2 {
		t.Errorf("%v %d", err, r.Count)
	}
}

// What the file holds loose is packed, but for what it says of itself.
func TestLightenPacks(t *testing.T) {
	long := strings.Repeat("BT /F 9 Tf 40 300 Td (parole) Tj ET ", 400)
	says := "<</Type/Metadata/Subtype/XML/Length 200>>\nstream\n" + strings.Repeat("x", 200) + "\nendstream"
	data := showing(long, says)
	r, err := edit(t, data, Change{Action: "lighten"})
	if err != nil || len(r.Data)*4 > len(data) {
		t.Fatalf("%v: %d of %d", err, len(r.Data), len(data))
	}
	if !bytes.Contains(r.Data, []byte(strings.Repeat("x", 200))) {
		t.Error("what it says of itself is hidden")
	}
}

// Two pages are alike when only what is finer than a part differs.
func TestSimilar(t *testing.T) {
	a, b := photo(), photo()
	if !similar(a, b) {
		t.Error("the same")
	}
	for y := 100; y < 140; y++ {
		for x := 100; x < 140; x++ {
			b.SetRGBA(x, y, color.RGBA{A: 255})
		}
	}
	if similar(a, b) || similar(a, image.NewRGBA(image.Rect(0, 0, 2, 2))) {
		t.Error("a part is gone")
	}
}

// Lines blurred to their grey are not alike.
func TestSimilarBlurred(t *testing.T) {
	a, b := image.NewRGBA(image.Rect(0, 0, 100, 100)), image.NewRGBA(image.Rect(0, 0, 100, 100))
	for y := range 100 {
		for x := range 100 {
			a.SetRGBA(x, y, color.RGBA{uint8(y % 2 * 200), uint8(y % 2 * 200), uint8(y % 2 * 200), 255})
			b.SetRGBA(x, y, color.RGBA{100, 100, 100, 255})
		}
	}
	if similar(a, b) || !similar(b, b) {
		t.Error("the lines are gone")
	}
}

// showing6 is a drawing of its own that shows the picture 6 large; more is what
// else it says of itself.
func showing6(more, content string) string {
	return "<<" + more + "/BBox[0 0 600 800]/Resources<</XObject<</P 6 0 R>>>>/Length " + strconv.Itoa(len(content)) + ">>\nstream\n" + content + "\nendstream"
}

// A picture drawn small where that is seen, and large where it is not told,
// keeps the dots that asks for (audit 31/12: it was made small, and the large one spoiled).
func TestLightenUnsure(t *testing.T) {
	jpg := pictured("DCTDecode", "DeviceRGB", "", asJPEG(t, photo()))
	const small, large = "q 30 0 0 20 500 700 cm /X6 Do Q ", "q 500 0 0 333 50 100 cm /P Do Q"
	form := "/Type/XObject/Subtype/Form"
	deep := []string{jpg}
	for i := range maxWithin + 2 {
		deep = append(deep, strings.Replace(showing6(form, "/P Do"), "/P 6 0", "/P "+strconv.Itoa(8+i)+" 0", 1))
	}
	page := func(data []byte, more string) []byte {
		return bytes.Replace(data, []byte("/Contents 4 0 R"), []byte("/Contents 4 0 R"+more), 1)
	}
	for name, data := range map[string][]byte{
		"a unit of its own":  page(showing("q 72 0 0 48 5 40 cm /X6 Do Q", jpg), "/UserUnit 8"),
		"a note":             page(showing(small, jpg, showing6(form, large)), "/Annots[<</Type/Annot/Subtype/Stamp/Rect[0 0 600 800]/F 4/AP<</N 7 0 R>>>>]"),
		"a pattern":          showing(small, jpg, showing6("/Type/Pattern/PatternType 1/PaintType 1/TilingType 1/XStep 600/YStep 800", large)),
		"a bad number":       showing("q 500 0 0 333 50 --100 cm /X6 Do Q", jpg),
		"a number too far":   showing("q nan 0 0 333 50 100 cm /X6 Do Q", jpg),
		"a name in hex":      showing(small+"q 500 0 0 333 50 100 cm /X#36 Do Q", jpg),
		"names shared":       shared("/Pattern<</Pt 7 0 R>>", small, "/Type/Pattern/PatternType 1/PaintType 1/TilingType 1/XStep 600/YStep 800/Resources 8 0 R", jpg),
		"names borrowed":     shared("/Pattern<</Pt 7 0 R>>", small, "/Type/Pattern/PatternType 1/PaintType 1/TilingType 1/XStep 600/YStep 800", jpg),
		"drawn and a note":   page(showing("q .05 0 0 .05 0 0 cm /X7 Do Q", jpg, showing6(form, large)), "/Annots[<</Type/Annot/Subtype/Stamp/Rect[0 0 600 800]/F 4/AP<</N 7 0 R>>>>]"),
		"an end close by":    showing(small+"BI /W 2 /H 2 /CS /G /BPC 8 ID abcdEI q 500 0 0 333 50 100 cm /X6 Do Q BI /W 2 /H 2 /CS /G /BPC 8 ID abcd EI", jpg),
		"a start in dots":    showing(small+"BI /W 3 /H 3 /CS /G /BPC 8 ID a EI <BI EI q 500 0 0 333 50 100 cm /X6 Do Q (>) Tj BI /W 1 /H 1 /CS /G /BPC 8 ID a EI", jpg),
		"a word of two":      showing(small+"q 500 0 0 333 50 100cm /X6 Do Q", jpg),
		"names of none":      page(showing(small, jpg, "<<"+form+"/BBox[0 0 600 800]/Resources<<>>/Length 32>>\nstream\nq 500 0 0 333 50 100 cm /X6 Do Q\nendstream"), "/Annots[<</Type/Annot/Subtype/Stamp/Rect[0 0 600 800]/F 4/AP<</N 7 0 R>>>>]"),
		"another's stand-in": showing(small+"q 500 0 0 333 50 100 cm /X7 Do Q", jpg, pictured("DCTDecode", "DeviceRGB", "/Alternates[<</Image 6 0 R/DefaultForPrinting true>>]", asJPEG(t, photo()))),
		"an end to a word":   showing(small+"BI /W 2 /H 2 /CS /G /BPC 8 ID abcdEIQ q 500 0 0 333 50 100 cm /X6 Do Q BI /W 2 /H 2 /CS /G /BPC 8 ID abcd EI", jpg),
		"a remark in dots":   showing(small+"BI /W 3 /H 3 /CS /G /BPC 8 ID a EI %BI EI q 500 0 0 333 50 100 cm /X6 Do Q", jpg),
		"a name cut off":     pieces(small+"q 500 0 0 333 50 100 cm /X6", "Do Q", jpg),
		"a remark cut off":   pieces(small+"% here", "q 500 0 0 333 50 100 cm /X6 Do Q", jpg),
		"an end in dots":     showing(small+"BI /W 3 /H 3 /CS /G /BPC 8 ID ab EI (x EI q 500 0 0 333 50 100 cm /X6 Do Q", jpg),
		"too deep":           showing(small+"/X7 Do", append(deep, showing6(form, large))...),
		"matrix overflow":    showing("q 1e20 0 0 1e20 0 0 cm 1e20 0 0 1e20 0 0 cm /X6 Do Q", jpg),
	} {
		r, err := edit(t, data, Change{Action: "lighten"})
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if d := pictureIn(t, r.Data, 1); *d.IntEntry("Width") < 1000 {
			t.Errorf("%s: %d wide", name, *d.IntEntry("Width"))
		}
	}
}

// What draws a picture is found where a PDF packs its pieces together too, as
// most do (audit 31/12).
func TestLightenPacked(t *testing.T) {
	jpg := pictured("DCTDecode", "DeviceRGB", "", asJPEG(t, photo()))
	const small, large = "q 30 0 0 20 500 700 cm /X6 Do Q ", "q 500 0 0 333 50 100 cm /P Do Q"
	const tiles = "/Type/Pattern/PatternType 1/PaintType 1/TilingType 1/XStep 600/YStep 800"
	noted := showing(small, jpg, showing6("/Type/XObject/Subtype/Form", large), "<</Type/Annot/Subtype/Stamp/Rect[0 0 600 800]/F 4/AP 9 0 R>>", "<</N 7 0 R>>")
	for name, data := range map[string][]byte{
		"a note":    bytes.Replace(noted, []byte("/Contents 4 0 R"), []byte("/Contents 4 0 R/Annots[8 0 R]"), 1),
		"a pattern": bytes.Replace(showing(small, jpg, showing6(tiles, large), "<</Pt 7 0 R>>"), []byte("/XObject<<"), []byte("/Pattern 8 0 R/XObject<<"), 1),
	} {
		var b bytes.Buffer
		if err := api.WriteContext(t.Context(), read(t, data), &b); err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(b.Bytes(), []byte("/ObjStm")) {
			t.Fatal("the pieces are not packed")
		}
		r, err := edit(t, b.Bytes(), Change{Action: "lighten"})
		if err != nil {
			t.Errorf("%s: %v", name, err)
		} else if d := pictureIn(t, r.Data, 1); *d.IntEntry("Width") < 1000 {
			t.Errorf("%s: %d wide", name, *d.IntEntry("Width"))
		}
	}
}

// smaller is a picture of 600 dots by 400, in a JPEG of that quality.
func smaller(t *testing.T, quality int) string {
	t.Helper()
	var b bytes.Buffer
	m := image.NewRGBA(image.Rect(0, 0, 600, 400))
	draw.Draw(m, m.Rect, photo(), image.Point{}, draw.Src)
	if err := jpeg.Encode(&b, m, &jpeg.Options{Quality: quality}); err != nil {
		t.Fatal(err)
	}
	return strings.Replace(strings.Replace(pictured("DCTDecode", "DeviceRGB", "", b.String()), "/Width 1200", "/Width 600", 1), "/Height 800", "/Height 400", 1)
}

// A PDF that stays as it is says why, and what can be done.
func TestLightenStays(t *testing.T) {
	const drawn = "q 288 0 0 192 50 400 cm /X6 Do Q"
	fine, coarse := smaller(t, 75), smaller(t, 5)
	noise := make([]byte, 300_000)
	some := rand.New(rand.NewPCG(3, 4))
	for i := range noise {
		noise[i] = uint8(some.IntN(256))
	}
	more := stream(string(noise))
	with := func(old, more string, things ...string) []byte {
		return bytes.Replace(showing(drawn, append([]string{coarse}, things...)...), []byte(old), []byte(old+more), 1)
	}
	inks := pictured("FlateDecode", "DeviceCMYK", "", packedDots(t, photo()))
	for name, c := range map[string]struct {
		data []byte
		want string
	}{
		"it could, seen worse": {showing(drawn, fine), "ask the user whether they want it so"},
		"nothing to take off":  {showing(drawn, coarse), "they are most of it"},
		"text":                 {showing("", more), "without touching what is written"},
		"a file attached":      {with("/Type/Catalog", "/Names<</EmbeddedFiles<</Names[(a) 7 0 R]>>>>", "<</Type/Filespec/F(a)/EF<</F 8 0 R>>>>", more), "the files attached"},
		"attached to a note":   {with("/Type/Page/Parent 2 0 R", "/Annots[<</Type/Annot/Subtype/FileAttachment/Rect[9 9 30 30]/FS<</Type/Filespec/F(a)/EF<</F 7 0 R>>>>>>]", more), "the files attached"},
		"its own picture":      {with("/Type/Page/Parent 2 0 R", "/PieceInfo<</P<</Private 6 0 R>>>>"), "for sure"},
		"of its program":       {with("/Type/Page/Parent 2 0 R", "/PieceInfo<</P<</Private 7 0 R>>>>", more), "the program it was made with"},
		"inks":                 {showing(drawn, inks), "made for a press"},
		"not for sure":         {showing(drawn+" 1x", fine), "for sure"},
	} {
		_, err := edit(t, c.data, Change{Action: "lighten"})
		if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "Nothing was written. Answer the user now") {
			t.Errorf("%s: %v", name, err)
		}
	}
	// what it says it would weigh, it does
	data := showing(drawn, fine)
	_, err := edit(t, data, Change{Action: "lighten"})
	_, after, _ := strings.Cut(err.Error(), "with under ")
	under, _ := strconv.Atoi(after[:max(0, strings.IndexByte(after, '.'))])
	if r, err := edit(t, data, Change{Action: "lighten", Under: under}); under == 0 || err != nil || len(r.Data) > under*1000 {
		t.Errorf("under %d: %v, %d bytes", under, err, len(r.Data))
	}
}

// What a picture is seen through, drawn large by itself, keeps its dots.
func TestLightenMaskDrawn(t *testing.T) {
	m, veil := photo(), image.NewGray(image.Rect(0, 0, photoWide, photoHigh))
	for i := range veil.Pix {
		veil.Pix[i] = uint8(255 * (i / 40 % 2))
	}
	data := showing("q 30 0 0 20 500 700 cm /X6 Do Q q 600 0 0 400 0 100 cm /X7 Do Q",
		pictured("DCTDecode", "DeviceRGB", "/SMask 7 0 R", asJPEG(t, m)), pictured("FlateDecode", "DeviceGray", "", packedDots(t, veil)))
	r, err := edit(t, data, Change{Action: "lighten"})
	if err != nil {
		t.Fatal(err)
	}
	if a, b := pictureIn(t, r.Data, 1), pictureIn(t, r.Data, 2); *a.IntEntry("Width") >= photoWide || *b.IntEntry("Width") != photoWide {
		t.Errorf("%v %v", a.Dict, b.Dict)
	}
}

// The resources a page has from those it is in are gone through too.
func TestLightenInherited(t *testing.T) {
	data := showing("q 288 0 0 192 50 400 cm /X6 Do Q", pictured("DCTDecode", "DeviceRGB", "", asJPEG(t, photo())))
	f := read(t, data)
	page, up := f.Table[3].Object.(types.Dict), f.Table[2].Object.(types.Dict)
	up["Resources"] = page["Resources"]
	delete(page, "Resources")
	on, err := drawnOn(t.Context(), f)
	if err != nil || on.of(6) != (extent{288, 192}) {
		t.Errorf("%v %v", err, on.of(6))
	}
}

// shared is a page whose list of names, 8, is one with what more says; 7 is a
// piece drawing by it the picture 6 large.
func shared(more, content, piece, jpg string) []byte {
	const large = "q 500 0 0 333 50 100 cm /X6 Do Q"
	return built(
		"<</Type/Catalog/Pages 2 0 R>>", "<</Type/Pages/Kids[3 0 R]/Count 1>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 600 800]/Contents 4 0 R/Resources 8 0 R>>",
		stream(content), "<</Type/Font/Subtype/Type1/BaseFont/Helvetica>>", jpg,
		"<<"+piece+"/BBox[0 0 600 800]/Length "+strconv.Itoa(len(large))+">>\nstream\n"+large+"\nendstream",
		"<</XObject<</X6 6 0 R>>"+more+">>")
}

// What is common, and changes nothing, does not keep a picture from being made
// lighter.
func TestLightenCommon(t *testing.T) {
	jpg := asJPEG(t, photo())
	const drawn = "q 288 0 0 192 50 400 cm /X6 Do Q"
	blank := showing(drawn, pictured("DCTDecode", "DeviceRGB", "", jpg), "<</Type/Page/Parent 2 0 R/MediaBox[0 0 600 800]>>")
	for name, data := range map[string][]byte{
		"a blank page":     bytes.Replace(blank, []byte("/Kids[3 0 R]/Count 1"), []byte("/Kids[3 0 R 7 0 R]/Count 2"), 1),
		"a name of none":   showing(drawn+" /None Do", pictured("DCTDecode", "DeviceRGB", "", jpg)),
		"numbers as usual": showing(drawn, pictured("DCTDecode", "DeviceRGB", "/Decode[0 1 0 1 0 1]", jpg)),
		"colors as usual":  showing(drawn, pictured("DCTDecode", "DeviceRGB", "/DecodeParms<</ColorTransform 1>>", jpg)),
	} {
		r, err := edit(t, data, Change{Action: "lighten"})
		if err != nil {
			t.Errorf("%s: %v", name, err)
		} else if d := pictureIn(t, r.Data, 1); *d.IntEntry("Width") != 600 {
			t.Errorf("%s: %d wide", name, *d.IntEntry("Width"))
		}
	}
}

// What it was is what the user gave, not what the other changes left.
func TestLightenSaysWas(t *testing.T) {
	data := letters("ABC")
	r, err := edit(t, data, Change{Action: "remove", Pages: "2"}, Change{Action: "lighten"})
	if err != nil || !strings.Contains(strings.Join(r.Notes, " "), "it was "+weight(len(data))+". No more") {
		t.Errorf("%v %q", err, r.Notes)
	}
}

func TestProgressive(t *testing.T) {
	for data, want := range map[string]bool{
		"\xff\xd8\xff\xe0\x00\x04ab\xff\xff\xc2\x00\x02": true,
		"\xff\xd8\xff\xe0\x00\x04ab\xff\xc0\x00\x02":     false,
		"\xff\xd8": false, "": false,
	} {
		if progressive([]byte(data)) != want {
			t.Errorf("%x", data)
		}
	}
}

// Each page is compared once, in no order; when there is no time for all, it
// is said.
func TestLightenCompares(t *testing.T) {
	for _, n := range []int{1, 2, 3, 8, 61, 100} {
		all := spread(n)
		slices.Sort(all)
		if len(slices.Compact(all)) != n || all[0] != 1 || all[n-1] != n {
			t.Errorf("%d: %v", n, all)
		}
	}
	data := letters("ABC")
	for during, want := range map[time.Duration]int{-1: 3, time.Minute: 1} {
		left, err := opened(t.Context(), data, func(s *session) ([]int, error) { return s.alike(data, data, map[int]bool{2: true}, during) })
		if err != nil || len(left) != want {
			t.Errorf("%v: %v %v", during, err, left)
		}
	}
}

func TestCrowded(t *testing.T) {
	crowd := showing("q 288 0 0 192 50 400 cm /X6 Do Q", strings.Replace(pictured("DCTDecode", "DeviceRGB", "", asJPEG(t, photo())), "/Width 1200", "/Width 90000", 1))
	if on, err := drawnOn(t.Context(), read(t, crowd)); err != nil || !on.crowded[1] {
		t.Error("a page of more than can be drawn", err)
	}
}

// pieces is a page whose content is in two, with the picture 6.
func pieces(one, two, jpg string) []byte {
	return bytes.Replace(showing(one, jpg, stream(two)), []byte("/Contents 4 0 R"), []byte("/Contents[4 0 R 7 0 R]"), 1)
}

// Two pieces of a page are read as apart, and nothing is lost for it.
func TestLightenPieces(t *testing.T) {
	r, err := edit(t, pieces("q q 288 0 0 192 50 400 cm /X6 Do Q", "Q", pictured("DCTDecode", "DeviceRGB", "", asJPEG(t, photo()))), Change{Action: "lighten"})
	if err != nil {
		t.Fatal(err)
	}
	if d := pictureIn(t, r.Data, 1); *d.IntEntry("Width") != 600 {
		t.Errorf("%d wide", *d.IntEntry("Width"))
	}
}

// So are they when the page is closed for what is put on it.
func TestLevelPieces(t *testing.T) {
	f := read(t, pieces("q 1 0 0 1 9 9 cm Q", "q", stream("")))
	s := &session{ctx: t.Context()}
	if some, err := s.levelAll(f); err != nil || !some {
		t.Errorf("a state kept in the second piece is not seen: %v", err)
	}
}

// A small PDF that draws more than there is memory for is not unpacked whole.
func TestLevelBounded(t *testing.T) {
	packed, err := deflated(bytes.Repeat([]byte("q Q "), 60<<20/4))
	if err != nil {
		t.Fatal(err)
	}
	data := showing("", "<</Filter/FlateDecode/Length "+strconv.Itoa(len(packed))+">>\nstream\n"+string(packed)+"\nendstream")
	f := read(t, bytes.Replace(data, []byte("/Contents 4 0 R"), []byte("/Contents[4 0 R "+strings.Repeat("6 0 R ", 400)+"]"), 1))
	before := runtime.MemStats{}
	runtime.ReadMemStats(&before)
	s := &session{ctx: t.Context()}
	if some, err := s.levelAll(f); err != nil || some {
		t.Errorf("%v %v", some, err)
	}
	after := runtime.MemStats{}
	if runtime.ReadMemStats(&after); after.TotalAlloc-before.TotalAlloc > 1<<30 {
		t.Errorf("%d MB", (after.TotalAlloc-before.TotalAlloc)>>20)
	}
}

// A picture and a font held twice are held once, as large as the largest drawn.
func TestLightenOnce(t *testing.T) {
	jpg := pictured("DCTDecode", "DeviceRGB", "", asJPEG(t, photo()))
	veiled := strings.Replace(jpg, "/Filter", "/SMask 8 0 R/Filter", 1)
	veil := pictured("FlateDecode", "DeviceGray", "", packedDots(t, image.NewGray(image.Rect(0, 0, photoWide, photoHigh))))
	data := showing("q 72 0 0 48 50 700 cm /X6 Do Q q 288 0 0 192 50 400 cm /X7 Do Q", veiled, strings.Replace(veiled, "8 0 R", "9 0 R", 1), veil, veil)
	r, err := edit(t, data, Change{Action: "lighten"})
	if err != nil {
		t.Fatal(err)
	}
	f, n := read(t, r.Data), 0
	for _, i := range sorted(f) {
		if d, ok := pictureAt(f, i); ok {
			if n++; *d.IntEntry("Width") != 600 {
				t.Errorf("%d wide (colors %d)", *d.IntEntry("Width"), colorsOf(f, d.Dict["ColorSpace"]))
			}
		}
	}
	if n != 2 {
		t.Errorf("%d pictures", n)
	}
	if !fontFile(types.Dict{"Length1": types.Integer(3)}) || fontFile(types.Dict{"Subtype": types.Name("Form")}) {
		t.Error("what is a font")
	}
}

func TestSizedNaNAndMattedError(t *testing.T) {
	m := image.NewRGBA(image.Rect(0, 0, 100, 100))
	p := &inside{wide: 100, high: 100, colors: 3, size: extent{math.NaN(), math.NaN()}}
	if got := p.sized(m, usual.dots); got != m {
		t.Errorf("sized with NaN returned %T %v, want original image", got, got.Bounds())
	}
	f := read(t, letters("A"))
	bad := &inside{was: types.StreamDict{Dict: types.Dict{"SMask": types.Integer(42)}}}
	if !bad.matted(f) {
		t.Error("matted returned false when SMask could not be dereferenced as a stream")
	}
}
