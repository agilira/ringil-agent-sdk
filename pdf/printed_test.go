// printed_test.go: what a browser printed, on its paper and with its links
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"bytes"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// browserPDF is a PDF as WebKit prints it, each page of wide by high points
// drawing what is in pages.
func browserPDF(t *testing.T, wide, high float64, pages ...string) []byte {
	t.Helper()
	stream := func(dict, s string) string {
		return fmt.Sprintf("<<%s/Length %d>>\nstream\n%s\nendstream", dict, len(s), s)
	}
	kids, all := "", []string{"<</Type/Catalog/Pages 2 0 R>>", "",
		stream("/Type/XObject/Subtype/Form/BBox[0 0 900 900]/Group<</S/Transparency>>", "0 0.0235294 0.654902 rg 100 20 50 10 re f")} // mark 6, half hidden
	for _, s := range pages {
		kids += fmt.Sprintf("%d 0 R ", len(all)+1)
		all = append(all, fmt.Sprintf("<</Type/Page/Parent 2 0 R/MediaBox[0 0 %g %g]/Contents %d 0 R/Resources<</XObject<</F 3 0 R>>>>>>", wide, high, len(all)+2), stream("", s))
	}
	all[1] = fmt.Sprintf("<</Type/Pages/Count %d/Kids[%s]>>", len(pages), kids)
	return built(all...)
}

// filled is a box of mark's colour.
func filled(mark int, x, y, wide, high float64) string {
	r, g, b := MarkColor(mark)
	return fmt.Sprintf("%f %f %f rg %g %g %g %g re f\n", float64(r)/255, float64(g)/255, float64(b)/255, x, y, wide, high)
}

// linksIn are the links of data, each as its page, its place and where it goes.
func linksIn(t *testing.T, data []byte) (out []string) {
	t.Helper()
	f := read(t, data)
	pages := map[int]int{}
	for n := 1; n <= f.PageCount; n++ {
		p, err := f.PageDictIndRef(t.Context(), n)
		if err != nil {
			t.Fatal(err)
		}
		pages[p.ObjectNumber.Value()] = n
	}
	for n := 1; n <= f.PageCount; n++ {
		page, _, _, err := f.PageDict(t.Context(), n, false)
		if err != nil {
			t.Fatal(err)
		}
		all, _ := f.DereferenceArray(page["Annots"])
		for _, o := range all {
			link, err := f.DereferenceDict(o)
			if err != nil {
				t.Fatal(err)
			}
			said := fmt.Sprintf("%d", n)
			for _, x := range link.ArrayEntry("Rect") {
				v, _ := f.DereferenceNumber(x)
				said += fmt.Sprintf(" %.0f", v)
			}
			does := link.DictEntry("A")
			if does["URI"] != nil {
				uri, _ := f.DereferenceStringOrHexLiteral(does["URI"], model.V10, nil)
				out = append(out, said+" "+uri)
				continue
			}
			to := does.ArrayEntry("D")
			top, _ := f.DereferenceNumber(to[3])
			out = append(out, fmt.Sprintf("%s page %d %.0f", said, pages[to[0].(types.IndirectRef).ObjectNumber.Value()], top))
		}
	}
	return out
}

func TestPrintedLinks(t *testing.T) {
	plain := browserPDF(t, 595, 843, "0 g 10 10 20 20 re f", "0 g 10 10 20 20 re f")
	first := filled(1, 50, 700, 100, 15) + filled(1, 50, 680, 30, 15) + // on two lines
		filled(2, 50, 600, 80, 15) + filled(2, 40, 590, 120, 60) + // a picture in its line
		filled(300, 200, 700, 10, 10) + filled(4, 220, 700, 10, 10) + // one beside the other, a mark past 255
		filled(77, 10, 10, 10, 10) + // a colour of the page's own
		"q 2 0 0 2 10 5 cm /F Do Q" // half hidden: in a piece of its own, twice as large
	marked := browserPDF(t, 595, 843, first, filled(5, 0, 400, 595, 300))
	p := Printed{Plain: plain, Marked: marked, Wide: 595.28, High: 841.89, Links: []Link{
		{Mark: 1, Address: "https://e.com/a b?q=è"}, {Mark: 2, Address: "mailto:a@e.com"}, {Mark: 300, To: 5}, {Mark: 4, Address: "HTTP://e.com"}, {Mark: 6, Address: "tel:+39"},
		{Mark: 4, Address: "file:///etc/passwd"}, {Mark: 4, Address: "altra.html"}, {Mark: 4, Address: "javascript:x"}, {Mark: 4, To: 9}, {Mark: 8, Address: "https://e.com/none"}, {Mark: 4},
	}}
	data, lost, err := p.Finish(t.Context())
	if err != nil || lost != 6 {
		t.Fatal(lost, err)
	}
	want := "1 50 699 150 714 https://e.com/a%20b?q=%C3%A8|1 50 679 80 694 https://e.com/a%20b?q=%C3%A8|1 40 589 160 649 mailto:a@e.com|" +
		"1 200 699 210 709 page 2 699|1 220 699 230 709 http://e.com|1 210 44 310 64 tel:+39"
	if got := strings.Join(linksIn(t, data), "|"); got != want {
		t.Errorf("%s\nnot\n%s", got, want)
	}
}

// The Mac draws in whole points, and leaves the top one white: what it drew
// fills the paper, or what the margins leave of it.
func TestPrintedWholePoints(t *testing.T) {
	for _, x := range []struct {
		clip    string
		margins [4]float64
		want    string
	}{
		{"0 0 595 419", [4]float64{}, "1 0 0 595 420"},
		{"28.33333 28.33333 538 363", [4]float64{28.35, 28.35, 28.35, 28.35}, "1 28 28 567 391"},
	} {
		data := browserPDF(t, 595, 420, "q Q q "+x.clip+" re W n 0 0.0039216 0.654902 rg 0 -1 595 421 re f Q")
		out, _, err := Printed{Plain: data, Wide: 595.28, High: 419.53, Margins: x.margins}.Finish(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		f := read(t, out)
		page, _, _, err := f.PageDict(t.Context(), 1, false)
		if err != nil {
			t.Fatal(err)
		}
		m := movedBy(t, f, page)
		var b box
		if _, err := fmt.Sscanf(x.clip, "%f %f %f %f", &b.x0, &b.y0, &b.x1, &b.y1); err != nil {
			t.Fatal(err)
		}
		b = box{b.x0, b.y0, b.x0 + b.x1, b.y0 + b.y1}.through(m)
		if got := fmt.Sprintf("1 %.0f %.0f %.0f %.0f", b.x0, b.y0, b.x1, b.y1); got != x.want {
			t.Errorf("%s: %s, not %s", x.clip, got, x.want)
		}
	}
}

// A browser that writes the links itself: they go with the page, and those to
// the address it was given at are no more.
func TestPrintedOwnLinks(t *testing.T) {
	link := func(at, does string) string {
		return fmt.Sprintf("<</Type/Annot/Subtype/Link/Rect[%s]/A<<%s>>>>", at, does)
	}
	data := built("<</Type/Catalog/Pages 2 0 R>>", "<</Type/Pages/Count 1/Kids[3 0 R]>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 297.64 422]/Annots["+link("10 400 60 412", "/S/URI/URI(https://e.com/a)")+link("10 300 60 312", "/S/URI/URI(http://127.0.0.1:9/altra.html)")+
			link("10 200 60 212", "/S/GoTo/D[3 0 R/XYZ null 100 null]")+"]>>")
	out, lost, err := Printed{Plain: data, Wide: 297.64, High: 420.94, Own: "http://127.0.0.1:9"}.Finish(t.Context())
	if err != nil || lost != 1 {
		t.Fatal(lost, err)
	}
	if got := strings.Join(linksIn(t, out), "|"); got != "1 10 399 60 411 https://e.com/a|1 10 199 60 211 page 1 100" {
		t.Error(got)
	}
}

// A page printed again, marked, on other pages is no guide.
func TestPrintedMarksElsewhere(t *testing.T) {
	p := Printed{Plain: browserPDF(t, 595, 842, ""), Marked: browserPDF(t, 595, 842, filled(1, 1, 1, 9, 9), ""), Wide: 595.28, High: 841.89, Links: []Link{{Mark: 1, Address: "https://e.com"}}}
	data, lost, err := p.Finish(t.Context())
	if err != nil || lost != 1 || len(linksIn(t, data)) != 0 {
		t.Error(lost, err)
	}
}

// onA4 checks the paper of each page of f.
func onA4(t *testing.T, f *model.Context) {
	t.Helper()
	for n := 1; n <= f.PageCount; n++ {
		_, _, up, err := f.PageDict(t.Context(), n, false)
		if err != nil || math.Abs(up.MediaBox.Width()-595.28) > 0.01 || math.Abs(up.MediaBox.Height()-841.89) > 0.01 || up.MediaBox.LL.Y != 0 {
			t.Errorf("page %d: %v %v", n, up.MediaBox, err)
		}
	}
}

func TestPrintedPaper(t *testing.T) {
	three := []string{"1 0 0 rg 0 0 595 843 re f", "1 0 0 rg 0 0 595 843 re f", "1 0 0 rg 0 800 595 43 re f"}
	for _, x := range []struct{ pages, want int }{{0, 3}, {3, 3}, {2, 2}, {1, 3}, {9, 3}} {
		data, _, err := Printed{Plain: browserPDF(t, 595, 843, three...), Wide: 595.28, High: 841.89, Pages: x.pages}.Finish(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		f := read(t, data)
		if f.PageCount != x.want {
			t.Errorf("%d pages, not %d", f.PageCount, x.want)
		}
		onA4(t, f)
	}
	full := Printed{Plain: browserPDF(t, 595, 843, "", "/F Do"), Wide: 595.28, High: 841.89, Pages: 1}
	if data, _, err := full.Finish(t.Context()); err != nil || read(t, data).PageCount != 2 {
		t.Error("a page with something in it was taken away", err)
	}
	if _, _, err := (Printed{Plain: browserPDF(t, 612, 792, ""), Wide: 595.28, High: 841.89}).Finish(t.Context()); err == nil {
		t.Error("another paper was taken")
	}
	if _, _, err := (Printed{Plain: []byte("none"), Wide: 1, High: 1}).Finish(t.Context()); err == nil {
		t.Error("no PDF was taken")
	}
}

// Each page of an Office file has its own size, what is at the top left of its
// paper.
func TestPrintedSizes(t *testing.T) {
	const square = "1 0 0 rg 0 742 100 100 re f" // at the top left of 842 by 842
	data, _, err := Printed{Plain: browserPDF(t, 842, 842, square, square, square), Wide: 842, High: 842, Pages: 3, Sizes: [][2]float64{{595, 842}, {842, 595}}}.Finish(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	f := read(t, data)
	for i, want := range [][2]float64{{595, 842}, {842, 595}, {842, 842}} {
		_, _, up, err := f.PageDict(t.Context(), i+1, false)
		if err != nil || up.MediaBox.Width() != want[0] || up.MediaBox.Height() != want[1] || up.MediaBox.LL.Y != 0 {
			t.Errorf("page %d: %v, not %v, %v", i+1, up.MediaBox, want, err)
		}
	}
	redAtTheTop(t, data)
}

// redAtTheTop: the first two pages begin with the red there is at their top left.
func redAtTheTop(t *testing.T, data []byte) {
	t.Helper()
	shown, err := Numbered(t.Context(), bytes.NewReader(data), int64(len(data)), []int{1, 2}, 400, 400)
	if err != nil {
		t.Fatal(err)
	}
	for i, p := range shown {
		at := p.Bounds().Min
		if r, g, _, _ := p.At(at.X+10, at.Y+10).RGBA(); r>>8 < 200 || g>>8 > 60 {
			t.Errorf("page %d does not begin at its top left", i+1)
		}
	}
}

// Of the links that a browser wrote, those to what is on the computer, and the
// page's own, are not left: they would say the user's folders.
func TestPrintedFileLinks(t *testing.T) {
	const own = "http://127.0.0.1:4000/x"
	link := func(does string) string {
		return "<</Type/Annot/Subtype/Link/Rect[10 10 50 20]/A<<" + does + ">>>>"
	}
	links := ""
	for _, to := range []string{"https://e.com/a", "MAILTO:a@e.com", "FILE:///home/u/a", "file:///a", "c:/Users/u/a.html", `c:\\Users\\u`, "smb://nas/a", "javascript:x", "altra.html", own + "/b.html", ""} {
		links += link("/S/URI/URI(" + to + ")")
	}
	links += link("/S/Launch/F(a.exe)") + link("/S/GoTo/D[3 0 R/XYZ null 9 null]")
	data := built("<</Type/Catalog/Pages 2 0 R>>", "<</Type/Pages/Count 1/Kids[3 0 R]>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 595 842]/Contents 4 0 R/Resources<<>>/Annots["+links+"]>>", "<</Length 1>>\nstream\n \nendstream")
	out, lost, err := Printed{Plain: data, Wide: 595, High: 842, Own: own}.Finish(t.Context())
	if err != nil || lost != 10 {
		t.Fatal(lost, err)
	}
	if got := strings.Join(linksIn(t, out), "|"); got != "1 10 10 50 20 https://e.com/a|1 10 10 50 20 MAILTO:a@e.com|1 10 10 50 20 page 1 9" {
		t.Error(got)
	}
}

// What Chromium prints: pages of whole points, a title that is the page's
// address, a place gone to by its name, and the links again in what the pages
// are made of.
func chromiumPDF(title string) []byte {
	return built("<</Type/Catalog/Pages 2 0 R/Dests 8 0 R/StructTreeRoot 9 0 R/MarkInfo<</Marked true>>>>", "<</Type/Pages/Count 1/Kids[3 0 R]>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 283.92 595.92]/Contents 4 0 R/Resources<<>>/StructParents 0/Annots[5 0 R 6 0 R 7 0 R]>>",
		"<</Length 38>>\nstream\n0 .6667 .2667 rg 0 .41998 283.5 595.5 re f\nendstream",
		"<</Type/Annot/Subtype/Link/Rect[10 10 50 20]/StructParent 1/A<</S/URI/URI(file:///home/segreto/a)>>/Contents(segreto)>>",
		"<</Type/Annot/Subtype/Link/Rect[10 30 50 40]/StructParent 2/Dest/due>>",
		"<</Type/Annot/Subtype/Link/Rect[10 50 50 60]/StructParent 3/Dest/manca>>",
		"<</due[3 0 R/XYZ 0 300 0]>>",
		"<</Type/StructTreeRoot/K 10 0 R/ParentTree<</Nums[0[10 0 R]1 10 0 R 2 10 0 R 3 10 0 R]>>>>",
		"<</Type/StructElem/S/Link/P 9 0 R/Pg 3 0 R/K[<</Type/OBJR/Obj 5 0 R/Pg 3 0 R>><</Type/OBJR/Obj 6 0 R/Pg 3 0 R>>]>>",
		"<</Producer(Skia/PDF m158)/Title("+title+")>>")
}

// Nothing of it says where the page was, or the user's folders; the link by
// name goes there by itself, and the colour gets to the edges (CI 1/1).
func TestPrintedByChromium(t *testing.T) {
	for title, left := range map[string]bool{"127.0.0.1:4000/x": false, "Fattura": true} {
		data := bytes.Replace(chromiumPDF(title), []byte("/Root 1 0 R"), []byte("/Root 1 0 R/Info 11 0 R"), 1)
		out, lost, err := Printed{Plain: data, Wide: 283.4646, High: 595.2756, Own: "http://127.0.0.1:4000"}.Finish(t.Context())
		if err != nil || lost != 1 {
			t.Fatal(lost, err)
		}
		f := read(t, out)
		if got := [2]bool{says(f, "segreto", "127.0.0.1"), says(f, "Fattura")}; got != [2]bool{false, left} {
			t.Errorf("%q: what it says of the computer, and its title: %v", title, got)
		}
		page, _, _, err := f.PageDict(t.Context(), 1, false)
		if err != nil || len(page.ArrayEntry("Annots")) != 2 {
			t.Fatal(page, err)
		}
		if link, _ := f.DereferenceDict(page.ArrayEntry("Annots")[0]); len(link.ArrayEntry("Dest")) == 0 {
			t.Errorf("it goes by name: %v", link)
		}
		if b := (box{0, 0.41998, 283.5, 595.92}).through(movedBy(t, f, page)); min(b.x1-283.46, 0.01-b.y0, b.y1-595.27) < 0 {
			t.Errorf("its colour is in %v", b)
		}
	}
}

// says: something of f, seen on its pages or not, has one of the words.
func says(f *model.Context, words ...string) bool {
	for _, o := range f.Table {
		if slices.ContainsFunc(words, func(w string) bool { return strings.Contains(fmt.Sprint(o.Object), w) }) {
			return true
		}
	}
	return false
}

// movedBy is how all of the page is moved.
func movedBy(t *testing.T, f *model.Context, page types.Dict) (m matrix) {
	t.Helper()
	all, _ := contentsOf(f, page, func(x types.StreamDict) ([]byte, bool) {
		err := x.DecodeWithLimit(maxPage)
		return x.Content, err == nil
	})
	if _, err := fmt.Sscanf(string(all), "q %f %f %f %f %f %f cm", &m.A, &m.B, &m.C, &m.D, &m.E, &m.F); err != nil {
		t.Fatal(err, string(all))
	}
	return m
}

// Two pages put together, each with a place of the same name: a link goes to
// the place of its own page.
func TestPrintedSameNames(t *testing.T) {
	out, _, err := Printed{Plain: chromiumPDF("x"), Wide: 283.4646, High: 595.2756}.Finish(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	one := Source{R: bytes.NewReader(out), Size: int64(len(out))}
	both, err := Merge(t.Context(), []Source{one, one}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	f := read(t, both.Data)
	for n := 1; n <= 2; n++ {
		page, _, _, err := f.PageDict(t.Context(), n, false)
		if err != nil {
			t.Fatal(err)
		}
		own, err := f.PageDictIndRef(t.Context(), n)
		if err != nil {
			t.Fatal(err)
		}
		link, _ := f.DereferenceDict(page.ArrayEntry("Annots")[0])
		if to := link.ArrayEntry("Dest"); len(to) == 0 || to[0] != types.Object(*own) {
			t.Errorf("the link of page %d goes to %v, not to %v", n, link["Dest"], own)
		}
	}
}

func TestPrintedInvalidPaperSize(t *testing.T) {
	plain := browserPDF(t, 200, 300, "")
	for _, s := range [][2]float64{
		{math.NaN(), 300},
		{200, math.NaN()},
		{math.Inf(1), 300},
		{200, math.Inf(-1)},
		{0, 300},
		{200, 0},
	} {
		if _, _, err := (Printed{Plain: plain, Wide: s[0], High: s[1]}).Finish(t.Context()); err == nil {
			t.Errorf("expected error for paper size %v", s)
		}
		if _, _, err := (Printed{Plain: plain, Wide: 200, High: 300, Sizes: [][2]float64{s}}).Finish(t.Context()); err == nil {
			t.Errorf("expected error for page size %v", s)
		}
	}
	if _, _, err := (Printed{Plain: plain, Wide: 200, High: 300, Sizes: [][2]float64{{-10, 300}}}).Finish(t.Context()); err == nil {
		t.Errorf("expected error for negative page size")
	}
}

func TestPrintedUntitledWithLinks(t *testing.T) {
	// WebKit PDF with a mark box and /Info /Title containing the local URL.
	stream := func(dict, s string) string {
		return fmt.Sprintf("<<%s/Length %d>>\nstream\n%s\nendstream", dict, len(s), s)
	}
	data := built(
		"<</Type/Catalog/Pages 2 0 R>>",
		"<</Type/Pages/Count 1/Kids[3 0 R]>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 200 300]/Contents 4 0 R/Resources<<>>>>",
		stream("", filled(1, 10, 20, 50, 10)),
		"<</Title(127.0.0.1:4000/page)>>",
	)
	data = bytes.Replace(data, []byte("/Root 1 0 R"), []byte("/Root 1 0 R/Info 5 0 R"), 1)
	out, _, err := (Printed{
		Plain:  data,
		Marked: data,
		Wide:   200,
		High:   300,
		Own:    "http://127.0.0.1:4000",
		Links:  []Link{{Mark: 1, Address: "https://example.com"}},
	}).Finish(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	f := read(t, out)
	if says(f, "127.0.0.1") {
		t.Errorf("expected local URL title to be stripped when links exist")
	}
}

func TestPrintedShorterRemovesEmptyIntermediatePages(t *testing.T) {
	// Root (2) -> P0 (3) -> Page 1 (5), P1 (4) -> Page 2 (6, empty).
	// Removing Page 2 should remove P1 from Root's Kids so no empty /Pages node remains.
	stream := func(s string) string { return fmt.Sprintf("<</Length %d>>\nstream\n%s\nendstream", len(s), s) }
	data := built(
		"<</Type/Catalog/Pages 2 0 R>>",
		"<</Type/Pages/Count 2/Kids[3 0 R 4 0 R]>>",
		"<</Type/Pages/Parent 2 0 R/Count 1/Kids[5 0 R]>>",
		"<</Type/Pages/Parent 2 0 R/Count 1/Kids[6 0 R]>>",
		"<</Type/Page/Parent 3 0 R/MediaBox[0 0 200 300]/Contents 7 0 R/Resources<<>>>>",
		"<</Type/Page/Parent 4 0 R/MediaBox[0 0 200 300]/Contents 8 0 R/Resources<<>>>>",
		stream("0 0 0 rg 10 10 50 50 re f\n"),
		stream(""),
	)
	out, _, err := (Printed{Plain: data, Wide: 200, High: 300, Pages: 1}).Finish(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	f := read(t, out)
	if f.PageCount != 1 {
		t.Fatalf("got PageCount=%d, want 1", f.PageCount)
	}
	root, err := f.Pages()
	if err != nil {
		t.Fatal(err)
	}
	kids := pagesUnder(t, f, *root)
	if len(kids) != 1 || len(pagesUnder(t, f, kids[0])) != 1 {
		t.Fatalf("not one page under one part: %v", kids)
	}
}

// pagesUnder are the kids of a part of the pages, as many as it counts.
func pagesUnder(t *testing.T, f *model.Context, part types.Object) types.Array {
	t.Helper()
	d, err := f.DereferenceDict(part)
	if err != nil {
		t.Fatal(err)
	}
	kids, err := f.DereferenceArray(d["Kids"])
	if n := d.IntEntry("Count"); err != nil || n == nil || *n != len(kids) {
		t.Fatalf("%v counts %v, %v", kids, d["Count"], err)
	}
	return kids
}
