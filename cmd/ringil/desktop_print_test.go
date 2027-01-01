//go:build desktop

// desktop_print_test.go: the window's browser prints real pages
// (desktop_camera_test.go)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"context"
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

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/camera"
	"github.com/agilira/ringil-agent-sdk/document"
	"github.com/agilira/ringil-agent-sdk/fonts"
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
	{"senza-misura", `<h1>Titolo</h1><p>ciao`, 1, false, 0, []string{"Titolo"}},
	{"volantino", `<style>@page{size:100mm 210mm;margin:0}section{height:210mm;break-after:page}</style>` + liveFull + many(3, `<section>Lato %d</section>`), 3, true, 0, nil},
	{"a4-pieno", `<style>@page{size:A4;margin:0}section{height:297mm}</style>` + liveFull + many(50, `<section>Foglio %d.</section>`), 50, true, 0, []string{"Foglio 49."}},
	{"a5-orizzontale", `<style>@page{size:A5 landscape;margin:0}section{height:148mm}</style>` + liveFull + many(2, `<section>Foglio %d</section>`), 2, true, 0, nil},
	{"finestra", `<style>@page{margin:0}section{min-height:100vh}</style>` + liveFull + many(2, `<section>Foglio %d</section>`), 2, true, 0, nil},
	{"solo-margine", `<style>@page{margin:0}body{margin:0}main{padding:10mm}p{height:275mm;margin:0}</style><main><p>x</p></main>`, 1, false, 0, nil},
	{"schermo", `<style>@media screen{i{display:none}}@media print{b{display:none}}</style><b>schermo</b><i>carta</i>`, 1, false, 0, []string{"carta"}},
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
	return strings.Split(d.Text, "--- Page "), sheets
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
			for n, w := range words[1:] {
				if x.heads && strings.Count(w, "Capo") != 1 {
					t.Errorf("page %d has its head %d times", n+1, strings.Count(w, "Capo"))
				}
				if a, b := strings.Count(w, "Riga "), strings.Count(w, "fine "); a != b || a == 0 {
					t.Errorf("page %d: %d begin, %d end", n+1, a, b)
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
