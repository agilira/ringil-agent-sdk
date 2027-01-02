//go:build desktop

// desktop_print_test.go: the window's browser prints real pages
// (desktop_camera_test.go)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/camera"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/testpages"
	"github.com/agilira/ringil-agent-sdk/document"
	"github.com/agilira/ringil-agent-sdk/fonts"
	"github.com/agilira/ringil-agent-sdk/serve"
	"github.com/agilira/ringil-agent-sdk/tools/files"
)

// livePrint prints pages with the window's browser.
func livePrint(t *testing.T) func(ctx context.Context, name, page string) (camera.PrintedPage, error) {
	t.Helper()
	c, work, dir := liveCamera(t)
	c.fonts = &fonts.Cache{Dir: t.TempDir()}
	press := camera.Press()
	if press == nil {
		t.Skip("nothing prints on " + runtime.GOOS)
	}
	return func(ctx context.Context, name, page string) (camera.PrintedPage, error) {
		page = "<!doctype html><meta charset=utf-8>" + page
		at, began := written(t, work, name+".html", []byte(page)), time.Now()
		out, err := camera.Print(ctx, press, c.officeFolder, c.toDraw(ctx, at, artifact.HTML, []byte(page)))
		t.Logf("%s: %v, %d bytes, %d lost, %v", name, time.Since(began).Round(time.Millisecond), len(out.PDF), out.Lost, err)
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, name+".pdf"), out.PDF, 0o600)
		}
		return out, err
	}
}

// liveOffice is the folder of the library Office files are drawn with: the
// one RINGIL_LIVE_OFFICE names.
func liveOffice(t *testing.T) func() string {
	t.Helper()
	dir := os.Getenv("RINGIL_LIVE_OFFICE")
	if dir == "" {
		t.Skip("RINGIL_LIVE_OFFICE is not set")
	}
	return func() string { return dir }
}

// zipped is a file of Office with these parts.
func zipped(t *testing.T, parts map[string]string) []byte {
	t.Helper()
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for name, text := range parts {
		w, err := z.Create(name)
		if err == nil {
			_, err = w.Write([]byte(text))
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

// One that is no Word file says so, and is not waited for.
func TestLivePrintBrokenWord(t *testing.T) {
	office := liveOffice(t)
	c, work, _ := liveCamera(t)
	data, began := zipped(t, map[string]string{"a.txt": "x"}), time.Now()
	_, err := camera.Print(t.Context(), camera.Press(), office, c.toDraw(t.Context(), written(t, work, "rotto.docx", data), artifact.Office, data))
	if err == nil || !strings.Contains(err.Error(), "damaged") || time.Since(began) > 30*time.Second {
		t.Error(time.Since(began), err)
	}
}

// wordOfTwo is a Word file of a page upright, with a link, and one on its side.
func wordOfTwo(t *testing.T) []byte {
	t.Helper()
	const rel = `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`
	return zipped(t, map[string]string{
		"[Content_Types].xml":          `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`,
		"_rels/.rels":                  rel + `<Relationship Id="r1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`,
		"word/_rels/document.xml.rels": rel + `<Relationship Id="r2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="https://example.com/a" TargetMode="External"/></Relationships>`,
		"word/document.xml": `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><w:body>` +
			`<w:p><w:r><w:t>Perché è così, prima pagina</w:t></w:r></w:p><w:p><w:hyperlink r:id="r2"><w:r><w:t>il collegamento</w:t></w:r></w:hyperlink></w:p>` +
			`<w:p><w:pPr><w:sectPr><w:pgSz w:w="11906" w:h="16838"/></w:sectPr></w:pPr></w:p>` +
			`<w:p><w:r><w:t>Seconda, coricata</w:t></w:r></w:p><w:sectPr><w:pgSz w:w="16838" w:h="11906" w:orient="landscape"/></w:sectPr></w:body></w:document>`,
	})
}

// A Word file is a PDF of its own pages, each of its size, with its text and
// its links.
func TestLivePrintWord(t *testing.T) {
	office := liveOffice(t)
	c, work, dir := liveCamera(t)
	word := wordOfTwo(t)
	at := written(t, work, "due.docx", word)
	out, err := camera.Print(t.Context(), camera.Press(), office, c.toDraw(t.Context(), at, artifact.Office, word))
	if err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "due.pdf"), out.PDF, 0o600) // to be looked at
	words, sheets := readBack(t, out.PDF)
	if len(sheets) != 2 || len(words) != 2 || !strings.Contains(words[0], "Perché è così, prima pagina") || !strings.Contains(words[1], "Seconda, coricata") {
		t.Fatalf("%d sheets, %q", len(sheets), words)
	}
	if a, b := sheets[0].Bounds(), sheets[1].Bounds(); a.Dx() >= a.Dy() || b.Dx() <= b.Dy() {
		t.Errorf("pages of %v and %v", a, b)
	}
	if out.Lost != 0 {
		t.Errorf("%d links lost", out.Lost)
	}
	goesOut(t, out.PDF)
}

// goesOut: each link of the first page of two goes to its address.
func goesOut(t *testing.T, data []byte) {
	t.Helper()
	f := pagesOf(t, data, 2)
	page, _, _, err := f.PageDict(t.Context(), 1, false)
	if err != nil {
		t.Fatal(err)
	}
	links, err := f.DereferenceArray(page["Annots"])
	if err != nil || len(links) == 0 {
		t.Fatal(links, err)
	}
	for _, l := range links { // one for each word
		if to := goes(t, f, l); to != "https://example.com/a" {
			t.Errorf("a link goes to %s", to)
		}
	}
}

// many is s as many times, each with its number where it has %d.
func many(n int, s string) string {
	var out strings.Builder
	for i := range n {
		out.WriteString(strings.ReplaceAll(s, "%d", fmt.Sprint(i)))
	}
	return out.String()
}

const (
	liveWords = `testo abbastanza lungo da fare piu' righe nella sua colonna, cosi' si vede se una finisce tagliata fra due fogli.`
	liveFull  = `<style>body{margin:0}section{background:#0a4}</style>`
)

// printCases are pages, on how many sheets each goes and what is read there.
var printCases = []struct {
	name, page string
	sheets     int
	// full: its colour goes to the edges
	full  bool
	lost  int
	reads []string
}{
	{"tre-colonne", `<div style="columns:3">` + many(12, `<p>riga %d. `+liveWords) + `</div>`, 1, false, 0, []string{"riga 0.", "riga 5.", "riga 11."}},
	{"firme", `<style>@page{size:A4;margin:20mm}body{margin:0}</style><div style="height:252mm">Contratto</div><div style="display:flex;gap:20mm"><div style="border-bottom:1px solid;width:60mm;height:20mm"><b></b></div></div>`, 2, false, 0, []string{"Contratto"}},
	{"senza-misura", `<h1>Titolo</h1><p>ciao`, 1, false, 0, []string{"Titolo"}},
	{"volantino", `<style>@page{size:100mm 210mm;margin:0}section{height:210mm;break-after:page}</style>` + liveFull + many(3, `<section>Lato %d</section>`), 3, true, 0, nil},
	{"a4-pieno", `<style>@page{size:A4;margin:0}section{height:297mm}</style>` + liveFull + many(50, `<section>Foglio %d.</section>`), 50, true, 0, []string{"Foglio 49."}},
	{"a5-orizzontale", `<style>@page{size:A5 landscape;margin:0}section{height:148mm}</style>` + liveFull + many(2, `<section>Foglio %d</section>`), 2, true, 0, nil},
	{"finestra", `<style>@page{margin:0}section{min-height:100vh}</style>` + liveFull + many(2, `<section>Foglio %d</section>`), 2, true, 0, nil},
	{"solo-margine", `<style>@page{margin:0}body{margin:0}main{padding:10mm}p{height:275mm;margin:0}</style><main><p>x</p></main>`, 1, false, 0, nil},
	{"font", `<link rel=stylesheet href="https://fonts.googleapis.com/css2?family=Lato"><style>body{font:14pt Lato}</style><p>Perché la città è così: ufficio, soffitto, fiducia, attività, tutti, «caffè» 12,50 € ß œ`, 1, false, 0,
		[]string{"Perché la città è così", "ufficio", "soffitto", "fiducia", "attività", "tutti", "«caffè» 12,50 € ß œ"}},
	{"link", `<a href="https://e.com/a">uno</a> <a href="#fine">due</a> <a href="altra.html">tre</a> <a href="https://e.com/f" style="filter:blur(1px)">quattro</a><div style="height:300mm"></div><h2 id=fine>Fine</h2>`, 2, false, 1, nil},
}

func TestLivePrint(t *testing.T) {
	prints := livePrint(t)
	for _, x := range printCases {
		t.Run(x.name, func(t *testing.T) {
			out, err := prints(t.Context(), x.name, x.page)
			if err != nil {
				t.Fatal(err)
			}
			words, sheets := readBack(t, out.PDF)
			if len(sheets) != x.sheets || out.Lost != x.lost {
				t.Errorf("%d sheets, %d lost", len(sheets), out.Lost)
			}
			for _, w := range x.reads {
				if !strings.Contains(strings.Join(words, "\n"), w) {
					t.Errorf("%q is not read in it", w)
				}
			}
			if x.full {
				fullOf(t, sheets)
			}
		})
	}
}

// A PDF is the page as on a screen: what it would give a printer, its menu
// gone and its colours too, counts for nothing but its paper.
func TestLivePrintScreen(t *testing.T) {
	prints := livePrint(t)
	out, err := prints(t.Context(), "schermo", testpages.Screen)
	if err != nil {
		t.Fatal(err)
	}
	words, sheets := readBack(t, out.PDF)
	if got := strings.Join(strings.Fields(strings.Join(words, " ")), " "); len(sheets) != 1 || !strings.Contains(got, testpages.ScreenWords) || strings.Contains(got, testpages.ScreenNever) {
		t.Errorf("%d sheets, %q", len(sheets), got)
	}
	fullOf(t, sheets)
	if b := sheets[0].Bounds(); b.Dx()*210 > b.Dy()*149 || b.Dx()*210 < b.Dy()*147 {
		t.Errorf("not on the paper it asks for: %v", b)
	}
}

// Pages as people write them.
func TestLivePrintAsSeen(t *testing.T) {
	prints := livePrint(t)
	for n, x := range testpages.AsSeen {
		t.Run(x.Name, func(t *testing.T) {
			out, err := prints(t.Context(), fmt.Sprintf("visto-%d", n), x.Page)
			if err != nil {
				t.Fatal(err)
			}
			testpages.SameAsSeen(t, n, out.PDF)
		})
	}
}

// Slides exported to PDF are as on the screen.
func TestLivePrintSlides(t *testing.T) {
	prints := livePrint(t)
	for _, size := range []image.Point{{X: 1280, Y: 720}, {X: 1920, Y: 1080}} {
		t.Run(size.String(), func(t *testing.T) {
			both := [2]testpages.Printed{}
			for i := range both {
				name, page := fmt.Sprintf("slide-%d-%d", size.X, i), testpages.Slides(size.X, size.Y, i == 1)
				out, err := prints(t.Context(), name, page)
				if err != nil || len(out.Page.Cut) != 0 {
					t.Fatal(out.Page.Cut, err)
				}
				both[i] = testpages.Printed{PDF: out.PDF, Screen: screenOf(t, page, size.X)}
			}
			testpages.SameSlides(t, both[0], both[1], size)
		})
	}
}

// screenOf is the picture of page, wide, at its own pixels.
func screenOf(t *testing.T, page string, wide int) image.Image {
	t.Helper()
	at, s := filepath.Join(t.TempDir(), "a.html"), camera.WindowOf(artifact.HTML, wide)
	img, _, err := camera.Take(t.Context(), camera.Browser(), func() string { return "" }, s, serve.ToDraw{Kind: artifact.HTML, Path: at, Root: filepath.Dir(at),
		Data: []byte("<!doctype html><meta charset=utf-8>" + page), May: func(string) bool { return false }, Script: camera.Script(s.Ready, nil), Nonce: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// readBack is what data says on each page, and its pages drawn.
func readBack(t *testing.T, data []byte) (words []string, sheets []image.Image) {
	t.Helper()
	r, size := bytes.NewReader(data), int64(len(data))
	n, err := document.PDFPageCount(r, size, document.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	var all []int
	for i := range n {
		all = append(all, i+1)
	}
	if sheets, err = document.PagePictures(r, size, all, 1200, 1200, document.Limits{Time: time.Minute}); err != nil {
		t.Fatal(err)
	}
	d, err := document.Read(r, size, "x.pdf", document.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	words = strings.Split("\n"+d.Text, "\n## Page ")[1:]
	if d.Cut || len(words) != n && len(d.Scans) == 0 { // or nothing would be looked at
		t.Fatalf("the words of %d pages, not of %d", len(words), n)
	}
	return words, sheets
}

// fullOf checks that the colour of the sheets goes to their edges.
func fullOf(t *testing.T, sheets []image.Image) {
	t.Helper()
	for n, m := range sheets {
		b := m.Bounds()
		for _, p := range []image.Point{{b.Max.X - 1, b.Max.Y / 2}, {b.Max.X / 2, b.Max.Y - 1}, {0, b.Max.Y / 2}, {b.Max.X - 1, 0}} {
			if r, _, _, _ := m.At(p.X, p.Y).RGBA(); r>>8 > 0x30 {
				t.Errorf("sheet %d is white at %v of %v", n+1, p, b.Max)
			}
		}
	}
}

// What has a filter is printed with it, and its words are still words.
func TestLivePrintFilters(t *testing.T) {
	prints := livePrint(t)
	box := `<div style="position:absolute;left:40mm;width:60mm;height:30mm;`
	out, err := prints(t.Context(), "filtri", `<style>@page{size:A4;margin:0}body{margin:0;font:20pt sans-serif}</style>`+
		box+`top:20mm;background:#f00;filter:grayscale(1)"></div>`+
		box+`top:80mm;background:#00f;filter:blur(12px)"></div>`+
		box+`top:140mm;background:#0a0;filter:drop-shadow(0 12mm 0 #f00)"></div>`+
		box+`top:200mm;background:#f00;filter:grayscale(1)">parolagrigia <a href="https://e.com/a">legame</a></div>`+
		`<div style="position:absolute;left:120mm;top:200mm;width:60mm;height:30mm;background:url(data:image/svg+xml,%3Csvg%20xmlns=%27http://www.w3.org/2000/svg%27%20width=%2710%27%20height=%2710%27%3E%3Crect%20width=%2710%27%20height=%2710%27%20fill=%27red%27/%3E%3C/svg%3E);filter:grayscale(1)">parolasopra</div>`+
		box+`top:250mm;filter:blur(2px)">parolasfocata</div>`+
		`<canvas id=c width=1600 height=1000 style="position:absolute;left:120mm;top:20mm;width:80mm;height:50mm"></canvas><script>const x=c.getContext("2d");x.fillStyle="#0a0";x.fillRect(0,0,1600,1000)</script>`)
	if err != nil || out.Lost != 0 {
		t.Fatal(out.Lost, err)
	}
	words, sheets := readBack(t, out.PDF)
	for _, w := range []string{"parolagrigia", "parolasfocata", "parolasopra"} {
		if !strings.Contains(strings.Join(words, ""), w) {
			t.Errorf("%q is not read in it", w)
		}
	}
	for _, x := range []struct {
		what    string
		x, y    float64 // mm
		r, g, b uint32
	}{
		{"gray", 70, 35, 54, 54, 54},
		{"blurred, its middle", 70, 95, 0, 0, 255},
		{"blurred, its edge", 70, 80, 128, 128, 255},
		{"its place", 41, 228, 54, 54, 54},
		{"past its place", 70, 232, 255, 255, 255},
		{"the shadow", 70, 176, 255, 0, 0},
		{"a canvas", 130, 30, 0, 170, 0},
		{"a picture under words", 170, 225, 54, 54, 54},
		{"gray under words", 90, 225, 54, 54, 54},
	} {
		b := sheets[0].Bounds()
		r, g, bl, _ := sheets[0].At(int(x.x/210*float64(b.Dx())), int(x.y/297*float64(b.Dy()))).RGBA()
		for i, c := range []uint32{r >> 8, g >> 8, bl >> 8} {
			if want := []uint32{x.r, x.g, x.b}[i]; max(c, want)-min(c, want) > 45 {
				t.Errorf("%s: %d %d %d", x.what, r>>8, g>>8, bl>>8)
				break
			}
		}
	}
}

// The paper is the one asked for, to the point, and the links are where they
// are seen.
func TestLivePrintLinks(t *testing.T) {
	prints := livePrint(t)
	box := `style="position:absolute;display:block;left:20mm;width:40mm;height:10mm;background:#ddd;top:`
	out, err := prints(t.Context(), "posti", `<style>@page{size:A4;margin:0}body{margin:0}</style><a href="https://e.com/a" `+box+`30mm">uno</a><a href="#fine" `+box+`60mm">due</a>`+
		`<a href="altra.html" `+box+`90mm">tre</a><div style="height:320mm"></div><h2 id=fine>Fine</h2>`)
	if err != nil || out.Lost != 1 {
		t.Fatal(out.Lost, err)
	}
	f := pagesOf(t, out.PDF, 2)
	page, _, up, err := f.PageDict(t.Context(), 1, false)
	if err != nil || math.Abs(up.MediaBox.Width()-595.28) > 0.01 || math.Abs(up.MediaBox.Height()-841.89) > 0.01 {
		t.Errorf("%v %v", up.MediaBox, err)
	}
	all, err := f.DereferenceArray(page["Annots"])
	if err != nil || len(all) != 2 {
		t.Fatalf("%d links, %v", len(all), err)
	}
	const mm = 72 / 25.4
	for i, top := range []float64{30, 60} {
		near(t, linkAt(t, f, all[i]), [4]float64{20 * mm, 841.89 - (top+10)*mm, 60 * mm, 841.89 - top*mm})
	}
}

// pagesOf is data read, of n pages.
func pagesOf(t *testing.T, data []byte, n int) *model.Context {
	t.Helper()
	f, err := api.ReadContext(t.Context(), bytes.NewReader(data), model.NewDefaultConfiguration())
	if err != nil {
		t.Fatal(err)
	}
	if err := f.EnsurePageCount(); err != nil || f.PageCount != n {
		t.Fatal(f.PageCount, err)
	}
	return f
}

func near(t *testing.T, at, want [4]float64) {
	t.Helper()
	for k := range at {
		if math.Abs(at[k]-want[k]) > 1.5 {
			t.Errorf("a link is at %.1f, not %.1f", at, want)
		}
	}
}

// linkAt is the place of a link.
func linkAt(t *testing.T, f *model.Context, link types.Object) (at [4]float64) {
	t.Helper()
	d, err := f.DereferenceDict(link)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(d)
	r, err := f.DereferenceArray(d["Rect"])
	if err != nil || len(r) != 4 {
		t.Fatal(r, err)
	}
	for i, x := range r {
		if at[i], err = f.DereferenceNumber(x); err != nil {
			t.Fatal(err)
		}
	}
	return at
}

// invoice is a long one, whose rows end a hair from where its pages do.
var invoice = `<style>@page{size:A4;margin:15mm}body{font:10pt Arial}header{display:flex;justify-content:space-between;border-bottom:2px solid #246}table{width:100%;border-collapse:collapse;margin-top:8mm}th{background:#246;padding:4px}td{padding:4px;border-bottom:1px solid #ccc}</style>` +
	`<header><div><h1>Officina Rossi</h1><p>Via Roma 1, Bari</p></div><div><b>Fattura 12/2027</b><br>1 gennaio 2027</div></header><table><thead><tr><th>Capo<th>Voce</thead>` + many(120, `<tr><td>Riga %d.<td>fine %d.</tr>`) + `</table>`

// Nothing is cut between two pages: each row, each card and each line of
// words is read whole on one of them.
func TestLivePrintWhole(t *testing.T) {
	prints := livePrint(t)
	row := `<tr><td>Riga %d.<td>` + liveWords + `<td>fine %d.</tr>`
	for name, x := range map[string]struct {
		page  string
		heads bool
	}{
		"tabella":  {`<style>@page{margin:15mm}table{border-collapse:collapse}td{border:1px solid;padding:6px}td:nth-child(2){width:50%}</style><h1>Elenco</h1><table><thead><tr><th>Capo<th>Voce<th>X</thead>` + many(650, row) + `</table>`, true},
		"a filo":   {`<style>@page{size:A4;margin:15mm}body{margin:0}table{border-spacing:0;width:100%}td,th{padding:0;height:101px}</style><table><thead><tr><th>Capo<th>X</thead>` + many(30, `<tr><td>Riga %d.<td>fine %d.</tr>`) + `</table>`, true},
		"fattura":  {invoice, true},
		"staccata": {`<table border=1><thead><tr><th>Capo<th>Voce<th>X</thead>` + many(80, row) + `</table>`, true},
		"griglia":  {`<style>main{display:grid;grid-template-columns:1fr 1fr;gap:10px}div{border:1px solid;padding:10px}</style><main>` + many(60, `<div>Riga %d.<br>`+liveWords+`<br>fine %d.</div>`) + `</main>`, false},
		"fila":     {`<style>main{display:flex;flex-wrap:wrap;gap:10px}div{border:1px solid;padding:10px;width:40%}</style><main>` + many(60, `<div>Riga %d.<br>`+liveWords+`<br>fine %d.</div>`) + `</main>`, false},
		"colonna":  {`<style>body{display:flex;flex-direction:column;gap:9px}div{border:1px solid;padding:10px}</style>` + many(60, `<div>Riga %d.<br>`+liveWords+`<br>fine %d.</div>`), false},
	} {
		t.Run(name, func(t *testing.T) {
			out, err := prints(t.Context(), name, x.page)
			if err != nil {
				t.Fatal(err)
			}
			words, _ := readBack(t, out.PDF)
			for n, w := range words {
				w = strings.Join(strings.Fields(w), "") // PDFium reads some letters as far apart
				if x.heads && strings.Count(w, "Capo") != 1 {
					t.Errorf("page %d has its head %d times: %.200q", n+1, strings.Count(w, "Capo"), w)
				}
				if a, b := strings.Count(w, "Riga"), strings.Count(w, "fine"); a != b || a == 0 {
					t.Errorf("page %d: %d begin, %d end in %.300q", n+1, a, b, w)
				}
			}
		})
	}
}

// What fits in what is left of a sheet is there: a grid, or a box with more
// rows, is parted and not taken whole to the next.
func TestLivePrintFills(t *testing.T) {
	prints := livePrint(t)
	card := `<div style="background:#ccc;height:300px;padding:10px">scheda%d</div>`
	for name, x := range map[string]struct {
		css   string
		cards int
		first string
	}{
		"una-colonna": {"display:grid;gap:20px", 3, "scheda0"},
		"due-colonne": {"display:grid;gap:20px;grid-template-columns:1fr 1fr", 6, "scheda1"},
		"a-capo":      {"display:flex;flex-wrap:wrap;gap:20px", 4, "scheda1"},
		"una-pila":    {"display:flex;flex-direction:column;gap:20px", 3, "scheda0"},
	} {
		t.Run(name, func(t *testing.T) {
			wide := map[bool]string{true: "<style>.g>div{width:300px}</style>"}[name == "a-capo"]
			out, err := prints(t.Context(), "riempie-"+name, `<style>@page{size:A4;margin:10mm}body{margin:0}</style>`+wide+`<div style="height:500px">testa</div><div class=g style="`+x.css+`">`+many(x.cards, card)+`</div><p>coda`)
			if err != nil {
				t.Fatal(err)
			}
			words, sheets := readBack(t, out.PDF)
			if len(sheets) != 2 || !strings.Contains(words[0], x.first) || strings.Contains(words[0], fmt.Sprintf("scheda%d", x.cards-1)) || !strings.Contains(words[1], "coda") {
				t.Errorf("%d sheets, %q", len(sheets), words)
			}
			for i := range x.cards {
				if strings.Count(strings.Join(words, ""), fmt.Sprintf("scheda%d", i)) != 1 {
					t.Errorf("card %d is not read once: %q", i, words)
				}
			}
		})
	}
}

// Two columns longer than a page: no line is cut, in a grid as in a row.
func TestLivePrintColumns(t *testing.T) {
	prints := livePrint(t)
	for _, as := range []string{"grid;grid-template-columns:70mm 1fr", "flex"} {
		out, err := prints(t.Context(), "due-"+as[:4], `<style>@page{margin:0}body{margin:0}main{display:`+as+`}aside{background:#eee}div,aside{padding:8mm}</style><main><aside>`+
			many(14, `<p>Lato %d. `+liveWords+`</p>`)+`</aside><div>`+many(40, `<p>Corpo %d. `+liveWords+`</p>`)+`</div></main>`)
		if err != nil {
			t.Fatal(err)
		}
		words, _ := readBack(t, out.PDF)
		if got := strings.Count(strings.Join(words, ""), "due fogli."); got != 54 { // a line cut is in both pages, or in none
			t.Errorf("%s: %d ends, not 54", as, got)
		}
	}
}

// No way a page has reaches outside as it is printed.
func TestLivePrintReachesNothing(t *testing.T) {
	prints := livePrint(t)
	url, reached := listens(t)
	for i, way := range ways {
		if _, err := prints(t.Context(), fmt.Sprintf("via%d", i), "<p>resto"+strings.ReplaceAll(way, "URL", url)); err != nil {
			t.Errorf("%s: %v", way, err)
		}
		time.Sleep(100 * time.Millisecond)
		if n := reached.Swap(0); n != 0 {
			t.Errorf("%s: the page reached outside %d times", way, n)
		}
	}
}

// A script that never ends stops its own print, not the next.
func TestLivePrintNeverEnds(t *testing.T) {
	prints := livePrint(t)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if _, err := prints(ctx, "ferma", "<script>for(;;);</script>"); err == nil {
		t.Error("a page that never ends was printed")
	}
	if _, err := prints(t.Context(), "dopo", "<p>ciao"); err != nil {
		t.Error(err)
	}
}

// printTool is edit_pdf with the window's browser, in a folder of these files.
func printTool(t *testing.T, texts map[string]string) (edit func(path string, from ...string) (agent.ToolResult, error), work, dir string) {
	t.Helper()
	c, work, dir := liveCamera(t)
	if c.press = camera.Press(); c.press == nil {
		t.Skip("nothing prints on " + runtime.GOOS)
	}
	c.fonts = &fonts.Cache{Dir: t.TempDir()}
	ws, err := files.New(files.Config{Dirs: []string{work}, Print: c.pagePrinter()})
	if err != nil {
		t.Fatal(err)
	}
	reg, err := agent.NewRegistry(ws.WriteTools()...)
	if err != nil {
		t.Fatal(err)
	}
	c.ws = ws
	writeTexts(t, work, texts)
	return func(path string, from ...string) (agent.ToolResult, error) {
		var all []map[string]string
		for _, f := range from {
			all = append(all, map[string]string{"path": f})
		}
		return reg.Execute(t.Context(), agent.ToolCall{ID: "1", Name: "edit_pdf", Input: []byte(saidJSON(map[string]any{"path": path, "from": all}))})
	}, work, dir
}

// edit_pdf prints a page with its files beside it and a drawing on paper of its
// own, put with a PDF there already; the links still work in it.
func TestLivePrintTool(t *testing.T) {
	edit, work, dir := printTool(t, map[string]string{
		"stile/a.css":   `@page{size:A5;margin:0}body{margin:0}section{height:210mm;background:#0a4 url(q.svg) no-repeat}`,
		"stile/q.svg":   `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100"><rect width="100" height="100" fill="#00f"/></svg>`,
		"pagina.html":   `<!doctype html><meta charset=utf-8><link rel=stylesheet href="stile/a.css"><section><a href="#due" style="position:absolute;top:60mm">alla due</a> <a style="position:absolute;top:70mm" href="https://e.com/x">fuori</a></section><section id=due>Seconda</section>`,
		"cartolina.svg": `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 960 480"><rect width="960" height="480" fill="#0a4"/><text x="100" y="200" font-size="60">Cartolina</text></svg>`,
		"vecchio.pdf":   twoPages,
		"non.svg":       `<svg><g></svg>`,
	})
	out, err := edit("insieme.pdf", "vecchio.pdf", "pagina.html", "cartolina.svg")
	if err != nil {
		t.Fatal(err)
	}
	t.Log(out.Content)
	data := []byte(textAt(t, filepath.Join(work, "insieme.pdf")))
	_ = os.WriteFile(filepath.Join(dir, "insieme.pdf"), data, 0o600) // #nosec G703 -- the trial's own folder
	words, sheets := readBack(t, data)
	if len(sheets) != 5 || !strings.Contains(strings.Join(words, " "), "Seconda") || !strings.Contains(strings.Join(words, " "), "Cartolina") {
		t.Fatalf("%d sheets %q", len(sheets), words)
	}
	fullOf(t, sheets[2:])
	if r, _, b, _ := sheets[2].At(10, 10).RGBA(); r>>8 > 30 || b>>8 < 200 {
		t.Error("the picture that the style names is not there")
	}
	goesTo(t, data)
	if _, err := edit("no.pdf", "non.svg"); err == nil || !strings.Contains(err.Error(), "not a valid SVG") {
		t.Error(err)
	}
}

// goesTo: of the two links of the third page, one goes to the fourth, and one out.
func goesTo(t *testing.T, data []byte) {
	t.Helper()
	f := pagesOf(t, data, 5)
	page, _, _, err := f.PageDict(t.Context(), 3, false)
	if err != nil {
		t.Fatal(err)
	}
	links, err := f.DereferenceArray(page["Annots"])
	if err != nil || len(links) != 2 {
		t.Fatal(links, err)
	}
	if said := goes(t, f, links[0]) + " " + goes(t, f, links[1]); said != "page 4 https://e.com/x" {
		t.Errorf("the links go to %s", said)
	}
}

// goes is where a link goes, in the ways the browsers write it: an address, or
// a page, by the action or by the place, each there or somewhere else.
func goes(t *testing.T, f *model.Context, link types.Object) string {
	t.Helper()
	d, _ := f.DereferenceDict(link)
	does, _ := f.DereferenceDict(d["A"])
	if does["URI"] != nil {
		to, _ := f.DereferenceStringOrHexLiteral(does["URI"], model.V10, nil)
		return to
	}
	at := d["Dest"]
	if at == nil {
		at = does["D"]
	}
	to, err := f.DereferenceArray(at)
	if err != nil || len(to) == 0 {
		return fmt.Sprint(d)
	}
	page, _ := to[0].(types.IndirectRef)
	n, _ := f.PageNumber(t.Context(), page.ObjectNumber.Value())
	return fmt.Sprintf("page %d", n)
}

// What is past the paper, or in a part that scrolls, is told: it is in no PDF.
func TestLivePrintCut(t *testing.T) {
	prints := livePrint(t)
	for name, x := range map[string]struct{ page, cut string }{
		"larga":    {`<table style="width:1600px"><tr><td>prima<td style="text-align:right">ULTIMA</table>`, "ULTIMA"},
		"scorre":   {`<div style="height:200px;overflow:auto"><p style="height:900px">uno<p>FINE</div>`, "FINE"},
		"foto":     {`<img alt=panorama style="width:1600px;height:90px" src="data:image/svg+xml,<svg xmlns='http://www.w3.org/2000/svg'/>">`, "a picture (panorama)"},
		"nascosta": {`<div style="overflow:hidden"><p style="white-space:nowrap;margin-left:700px">fuori anche sullo schermo</div>`, ""},
		"giusta":   {`<h1>Titolo</h1><p>` + strings.Repeat(liveWords, 30) + `<table style="width:100%"><tr><td>a<td style="text-align:right">b</table><div style="overflow:auto">tutto</div>`, ""},
		"colonne":  {`<div style="columns:2">` + many(60, `<p>riga %d `+liveWords) + `</div>`, ""},
		"modulo":   {"<textarea rows=2>uno\ndue\ntre\nquattro</textarea>", "uno due tre quattro"},
		"chiusa":   {`<details><summary>Quanto costa?</summary>Dieci euro.</details><details open><summary>E poi?</summary>Basta.</details>`, "closed: Quanto costa?"},
	} {
		out, err := prints(t.Context(), "taglio-"+name, x.page)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(out.Page.Cut, "|"); got != x.cut {
			t.Errorf("%s: cut %q, not %q", name, got, x.cut)
		}
	}
}

// tellsNothing checks that nothing in f, seen on its pages or not, says where the page
// was, or the user's folders.
func tellsNothing(t *testing.T, f *model.Context) {
	t.Helper()
	for n, o := range f.Table {
		if said := fmt.Sprint(o.Object); strings.Contains(said, "segreto") || strings.Contains(said, "127.0.0.1") {
			t.Errorf("object %d says %s", n, said)
		}
	}
}

// A link to what is on the computer is in no PDF: it would say the user's
// folders to who is given it. One of the web is.
func TestLivePrintFileLinks(t *testing.T) {
	prints := livePrint(t)
	page := `<a href="https://e.com/a">web</a> `
	for _, to := range []string{"file:///home/segreto/a.html", "FILE:///C:/Users/segreto/a.html", "C:/Users/segreto/a.html", `C:\Users\segreto\a.html`, `\\nas\segreto\a`, "smb://nas/segreto/a", "segreto/a.html", "javascript:'segreto'"} {
		page += `<p><a href="` + to + `">uno</a>`
	}
	out, err := prints(t.Context(), "link-file", page)
	if err != nil {
		t.Fatal(err)
	}
	f := pagesOf(t, out.PDF, 1)
	d, _, _, err := f.PageDict(t.Context(), 1, false)
	if err != nil {
		t.Fatal(err)
	}
	all, err := f.DereferenceArray(d["Annots"])
	if err != nil {
		t.Fatal(err)
	}
	said := ""
	for _, a := range all {
		said += goes(t, f, a) + "|"
	}
	if said != "https://e.com/a|" || out.Lost < 7 { // WebKit on Linux does not count the script
		t.Errorf("links: %q, %d lost", said, out.Lost)
	}
	tellsNothing(t, f)
}
