// testpages.go: pages the browsers' tests print, and how they are to come out
//
// Copyright (c) 2027 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package testpages has the pages that each browser prints in the tests, and
// compares a PDF with the same page on a screen.
package testpages

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/document"
)

const (
	// Screen is a page that would give a printer another look: in the PDF it
	// says ScreenWords, as on a screen, and never ScreenNever.
	Screen = `<style>@import url("data:text/css,nav%7Bdisplay:none%7D") print;
body{margin:0;background:#0a4;color:#fff;font:20px sans-serif}nav{background:#123;padding:20px}.carta{display:none}
@media print and (max-width:1px){nav{display:none}}@media print{nav,.prezzo{display:none}body{background:#fff;color:#000}.carta{display:block}@page{size:A5;margin:0}}
@supports (display:block){@media only print and (min-width:10px){nav{display:none}}@media not screen{nav{display:none}}@media screen,print{.tutti{color:#ff0}}}
@media screen{.schermo{color:#0ff}}@media not print{.nonstampa{color:#f0f}}
@media not screen and (min-width:99999px){.larga{color:#f00}}</style>
<style media=print>nav{display:none}.carta{display:block}</style><link rel=stylesheet media=print href="data:text/css,nav%7Bdisplay:none%7D">
<nav>Listino Contatti</nav><p class=prezzo>Prezzo<p class=schermo>Schermo<p class=nonstampa>Anche<p class=tutti>Tutti<p class=larga>Larga<p class=carta>Stampante
<p id=p>Pronta</p><script>const m=matchMedia("print"),no=()=>{p.textContent="Stampante"};if(m.matches||!matchMedia("screen").matches)no();m.addEventListener("change",no);m.onchange=no;
addEventListener("beforeprint",no);onbeforeprint=no</script>`
	ScreenWords = "Listino Contatti Prezzo Schermo Anche Tutti Larga Pronta"
	ScreenNever = "Stampante"
)

// Spot is a colour at a place of a sheet, in hundredths of it.
type Spot struct {
	Sheet int
	X, Y  float64
	Is    color.RGBA
}

var (
	white = color.RGBA{255, 255, 255, 255}
	blue  = color.RGBA{0, 0, 255, 255}
	red   = color.RGBA{255, 0, 0, 255}
)

const (
	slidePaper = `<style>@page{size:1280px 720px;margin:0}body{margin:0;font:40px sans-serif}section{background:#00f;color:#fff;height:720px}</style>`
	sticksOut  = `<style>.a{height:100vh;position:relative}.a b{position:absolute;right:-80px;bottom:-80px;width:200px;height:200px;background:#ff0}main{display:grid;grid-template-columns:1fr 1fr 1fr;gap:20px;padding:40px}main div{height:400px;background:#00f;border-radius:10px}</style><nav>Logo</nav><div class=a><b></b></div><main>`
	a4Bare     = `<style>@page{size:A4;margin:0}body{margin:0}</style>`
)

// AsSeen are pages written as people write them, each of which came out of a
// browser other than it is on a screen (audit 2/1): on how many sheets each
// goes, what is read on them, and a colour where it shows.
var AsSeen = []struct {
	Name, Page string
	Sheets     int
	Reads      []string
	Spots      []Spot
}{
	{"comes in moving", slidePaper + `<style>p,section::after{opacity:0;animation:in .5s .2s forwards}section::after{content:"";position:absolute;left:640px;top:300px;width:200px;height:200px;background:#f00}i{display:block;width:0;height:100px;background:#f00;animation:bar 1s both}section{position:relative}@keyframes in{to{opacity:1}}@keyframes bar{to{width:400px}}</style><section><i></i><p>Entrata</section>`,
		1, []string{"Entrata"}, []Spot{{1, 25, 5, red}, {1, 55, 50, red}, {1, 80, 50, blue}}},
	{"in the middle", slidePaper + `<style>section{display:grid;place-items:center}div{width:200px;height:100px;background:#f00}</style><section><div></div></section><section style="display:flex;flex-direction:column;justify-content:flex-end"><div></div></section>`,
		2, nil, []Spot{{1, 50, 50, red}, {1, 50, 8, blue}, {2, 50, 95, red}, {2, 8, 8, blue}}},
	{"past the edge", a4Bare + `<style>body{overflow:hidden;background:#00f}b{position:absolute;right:-120px;top:100px;width:300px;height:300px;background:#f00}i{position:absolute;right:-20px;bottom:-60px;width:200px;height:200px;background:#f00}</style><b></b><i></i><p>Volantino`,
		1, []string{"Volantino"}, []Spot{{1, 99, 20, red}, {1, 74, 20, blue}, {1, 99, 97, red}, {1, 99, 60, blue}, {1, 2, 99, blue}}},
	{"hidden, and as long as it is", a4Bare + `<style>body{overflow:hidden;height:100vh}b{position:absolute;right:-50px;top:0;width:100px;height:100px;background:#f00}p{margin:0;height:200mm}</style><b></b><p>Prima<p>Seconda<p>Terza`,
		2, []string{"Prima", "Seconda", "Terza"}, []Spot{{1, 99, 2, red}}},
	{"sheets on a desk", a4Bare + `<style>body{background:#888;padding:20px 0}div{height:297mm;width:210mm;margin:10mm auto;background:#00f}</style><div>Uno</div><div>Due</div>`,
		2, []string{"Uno", "Due"}, []Spot{{1, 50, 1, blue}, {1, 50, 99, blue}, {2, 50, 1, blue}}},
	{"slides apart", slidePaper + `<style>body{display:flex;flex-direction:column;gap:24px}</style><section>Uno</section><section>Due</section><section>Tre</section>`,
		3, []string{"Uno", "Due", "Tre"}, []Spot{{2, 50, 1, blue}, {3, 50, 1, blue}, {3, 50, 99, blue}}},
	{"a title first", slidePaper + `<section><h1>Uno</h1></section><section><h1>Due</h1></section>`,
		2, []string{"Uno", "Due"}, []Spot{{1, 50, 1, blue}, {2, 50, 1, blue}, {2, 50, 99, blue}}},
	{"in its place as one scrolls", a4Bare + `<style>b{position:fixed;right:0;bottom:0;width:100px;height:100px;background:#f00}i{position:absolute;left:0;bottom:0;width:100px;height:100px;background:#f00}p{margin:0;height:200mm}</style><b></b><i></i><p>Prima<p>Seconda<p>Terza`,
		3, []string{"Prima", "Terza"}, []Spot{{1, 95, 97, red}, {1, 5, 97, red}, {2, 95, 97, white}, {3, 95, 97, white}, {3, 5, 97, white}}},
	{"out of the window, to come in", a4Bare + `<style>div{position:fixed;background:#f00}p{margin:0}section{height:100px;background:#00f}</style><section></section><p>Negozio</p><div style="top:0;right:-400px;width:400px;height:100vh">Menu</div><div style="bottom:20px;left:20px;width:300px;height:80px;transform:translateY(200px)">Copiato</div>`,
		1, []string{"Negozio"}, []Spot{{1, 98, 5, blue}, {1, 50, 50, white}, {1, 98, 50, white}}},
	{"numbers among the words", a4Bare + `<style>div{height:110mm;background:#00f;margin:0 0 10mm;break-inside:avoid}b{position:absolute;left:0;width:60px;height:60px;background:#f00}</style>` + strings.Repeat(`<div><b></b>Passo</div>`, 5),
		3, nil, []Spot{{1, 3, 1, red}, {1, 3, 42, red}, {2, 3, 1, red}, {2, 3, 42, red}, {3, 3, 1, red}}},
	{"slides that wait", slidePaper + `<style>body{overflow:hidden}section{position:absolute;inset:0;opacity:0;transform:translateY(100%)}section.on{opacity:1;transform:none}</style><section class=on>Uno</section><section>Due</section><section>Tre</section>`,
		1, []string{"Uno"}, []Spot{{1, 50, 50, blue}}},
	{"slides side by side", slidePaper + `<style>body{overflow:hidden;height:100vh}main{display:flex;width:300vw}section{width:100vw}</style><main><section>Uno</section><section>Due</section><section>Tre</section></main>`,
		1, []string{"Uno"}, []Spot{{1, 50, 50, blue}}},
	{"comes in as one scrolls", a4Bare + `<style>@supports(animation-timeline:view()){p{opacity:0}}p{margin:0;height:297mm;background:#00f;animation:in linear both;animation-timeline:view();animation-range:entry 0% cover 30%}@keyframes in{from{opacity:0}to{opacity:1}}</style><p>Uno<p>Due<p>Tre`,
		3, []string{"Uno", "Due", "Tre"}, []Spot{{1, 50, 50, blue}, {2, 50, 50, blue}, {3, 50, 50, blue}}},
	{"cards after something that sticks out", a4Bare + sticksOut + strings.Repeat(`<div></div>`, 12),
		4, nil, []Spot{{3, 20, 91, white}, {4, 20, 10, blue}}},
	{"the same, hidden", a4Bare + `<style>body{overflow-x:hidden}</style>` + sticksOut + strings.Repeat(`<div></div>`, 12),
		4, nil, []Spot{{3, 20, 91, white}, {4, 20, 10, blue}}},
	{"a bar at the foot", a4Bare + `<style>footer{position:fixed;bottom:0;left:0;right:0;height:80px;background:#f00}p{margin:0;height:20mm}</style><footer>Partita IVA</footer>` + strings.Repeat(`<p>Voce`, 20),
		2, []string{"Partita IVA"}, []Spot{{1, 50, 98, white}, {2, 50, 37, red}}},
}

// SameAsSeen checks the PDF of a page of AsSeen.
func SameAsSeen(t *testing.T, n int, data []byte) {
	t.Helper()
	want, r := AsSeen[n], bytes.NewReader(data)
	d, err := document.Read(r, r.Size(), "x.pdf", document.Limits{})
	if err != nil || d.Pages != want.Sheets {
		t.Fatalf("%d sheets, not %d, %v", d.Pages, want.Sheets, err)
	}
	for _, w := range want.Reads {
		if !strings.Contains(d.Text, w) {
			t.Errorf("%q is not read in it: %q", w, d.Text)
		}
	}
	for _, s := range want.Spots {
		sheets, err := document.PagePictures(r, r.Size(), []int{s.Sheet}, 600, 600, document.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		b := sheets[0].Bounds()
		is := mean(sheets[0], image.Rectangle{Max: image.Pt(1, 1)}.Add(image.Pt(int(s.X/100*float64(b.Dx())), int(s.Y/100*float64(b.Dy())))))
		if apart(is, [3]float64{float64(s.Is.R), float64(s.Is.G), float64(s.Is.B)}) > 12 {
			t.Errorf("sheet %d at %v, %v is %.0f, not %v", s.Sheet, s.X, s.Y, is, s.Is)
		}
	}
}

// Slides are three slides, one under the other, as large as their paper, with
// their words or as they are without.
func Slides(width, height int, words bool) string {
	seen := "visible"
	if !words {
		seen = "hidden"
	}
	photo := image.NewRGBA(image.Rect(0, 0, 320, 180))
	for y := range 180 {
		for x := range 320 {
			photo.Set(x, y, color.RGBA{uint8(40 + x/2), uint8(200 - y), uint8(60 + 100*(x/40%2)), 255}) // #nosec G115 -- within a byte
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, photo)
	return strings.NewReplacer("WIDE", fmt.Sprint(width), "HIGH", fmt.Sprint(height), "UNIT", fmt.Sprint(float64(width)/1280)+"px", "SEEN", seen, "PHOTO", "data:image/png;base64,"+base64.StdEncoding.EncodeToString(b.Bytes())).Replace(`<style>
@page{size:WIDEpx HIGHpx;margin:0}:root{--u:UNIT}body{margin:0;font-family:sans-serif;color:#fff}
section{position:relative;width:WIDEpx;height:HIGHpx;overflow:hidden}h1{visibility:SEEN;position:absolute;margin:0;left:calc(80*var(--u));top:calc(70*var(--u));font-size:calc(110*var(--u));line-height:1}
.uno{background:#0b3d2e}.uno p{visibility:SEEN;position:absolute;left:calc(80*var(--u));top:calc(420*var(--u));font-size:calc(40*var(--u));margin:0}
.due{background:linear-gradient(135deg,#1b2a6b,#c2410c)}.due img{position:absolute;left:calc(640*var(--u));top:calc(260*var(--u));width:calc(480*var(--u));height:calc(270*var(--u));border-radius:calc(24*var(--u));box-shadow:0 calc(24*var(--u)) calc(60*var(--u)) rgba(0,0,0,.6)}
.tre{background:#111 url(PHOTO) center/cover}.tre i{position:absolute;left:calc(700*var(--u));top:calc(300*var(--u));width:calc(300*var(--u));height:calc(300*var(--u));border-radius:50%;background:#fde047;filter:blur(calc(30*var(--u)))}
</style><section class=uno><h1>Ricavi 2027</h1><p>Primo trimestre</p></section><section class=due><h1>Il prodotto</h1><img src="PHOTO"></section><section class=tre><i></i><h1>Grazie</h1></section>`)
}

// SlideWords are the words of each slide.
var SlideWords = []string{"Ricavi 2027", "Il prodotto", "Grazie"}

// most is how far a colour may be from the one on the screen, of 255: a
// gradient, a shadow and a blur are drawn with other roundings.
const most = 6

// Printed is a page printed, and its picture on a screen.
type Printed struct {
	PDF    []byte
	Screen image.Image
}

// SameSlides checks that the PDF of Slides is as they are on the screen: a
// sheet each, of their size, bare the same colours in the same places, to the
// last pixel of the edges, and then the words, which are words, where they are
// on the screen.
func SameSlides(t *testing.T, bare, said Printed, size image.Point) {
	t.Helper()
	r := bytes.NewReader(said.PDF)
	d, err := document.Read(r, r.Size(), "x.pdf", document.Limits{})
	if err != nil || d.Pages != len(SlideWords) {
		t.Fatalf("%d sheets, %v", d.Pages, err)
	}
	for _, w := range SlideWords {
		if !strings.Contains(d.Text, w) {
			t.Errorf("%q is not read in it: %q", w, d.Text)
		}
	}
	bareOn, bareIn := bare.slides(t, size)
	saidOn, saidIn := said.slides(t, size)
	for n := range SlideWords {
		off, at := farthest(bareOn[n], bareIn[n], 16*size.X/1280)
		t.Logf("sheet %d: at most %.1f of 255 from the screen, at %v", n+1, off, at)
		if off > most {
			t.Errorf("sheet %d is not as on the screen at %v: %.1f of 255", n+1, at, off)
		}
		on, in := changed(bareOn[n], saidOn[n]), changed(bareIn[n], saidIn[n])
		t.Logf("sheet %d: its words at %v, on the screen at %v", n+1, in, on)
		if !nearly(on, in, size.X) {
			t.Errorf("sheet %d has its words at %v, and the screen at %v", n+1, in, on)
		}
	}
}

// slides are those of p, each of the size asked for, on the screen and as its
// sheets are drawn.
func (p Printed) slides(t *testing.T, size image.Point) (onScreen, sheets []image.Image) {
	t.Helper()
	r, pages := bytes.NewReader(p.PDF), []int{1, 2, 3}
	sheets, err := document.PagePictures(r, r.Size(), pages, size.X, size.Y, document.Limits{})
	if err != nil || len(sheets) != len(pages) {
		t.Fatal(len(sheets), err)
	}
	if got := p.Screen.Bounds().Size(); got != image.Pt(size.X, size.Y*len(pages)) {
		t.Fatalf("on the screen they are %v", got)
	}
	for n, sheet := range sheets {
		if got := sheet.Bounds().Size(); got != size {
			t.Fatalf("sheet %d is %v", n+1, got)
		}
		slide := image.NewRGBA(image.Rectangle{Max: size})
		draw.Draw(slide, slide.Rect, p.Screen, p.Screen.Bounds().Min.Add(image.Pt(0, n*size.Y)), draw.Src)
		onScreen = append(onScreen, slide)
	}
	return onScreen, sheets
}

// nearly: the words that take the room a take b's too. On a screen a browser
// puts each letter on whole pixels, and on paper where it is: a line may be
// half a pixel a letter longer or shorter.
func nearly(a, b image.Rectangle, wide int) bool {
	by := func(x, y int) int { return max(x-y, y-x) * 1280 / wide }
	return by(a.Min.X, b.Min.X) <= 2 && by(a.Min.Y, b.Min.Y) <= 2 && by(a.Max.Y, b.Max.Y) <= 2 && by(a.Max.X, b.Max.X) <= 6
}

// changed is where b is another than a.
func changed(a, b image.Image) (at image.Rectangle) {
	for y := range a.Bounds().Dy() {
		for x := range a.Bounds().Dx() {
			one := image.Rect(x, y, x+1, y+1)
			if apart(mean(a, one), mean(b, one)) > 60 {
				at = at.Union(one)
			}
		}
	}
	return at
}

// farthest is how far the colours of a and b, as large, are where they are
// farthest: square by square, and along the edges, where a white thread is a
// pixel wide.
func farthest(a, b image.Image, side int) (off float64, at image.Rectangle) {
	all := a.Bounds()
	look := func(r image.Rectangle) {
		r = r.Intersect(all)
		if d := apart(mean(a, r), mean(b, r)); d > off {
			off, at = d, r
		}
	}
	for y := 0; y < all.Max.Y; y += side {
		look(image.Rect(0, y, 1, y+side))
		look(image.Rect(all.Max.X-1, y, all.Max.X, y+side))
		for x := 0; x < all.Max.X; x += side {
			look(image.Rect(x, y, x+side, y+side))
		}
	}
	for x := 0; x < all.Max.X; x += side {
		look(image.Rect(x, 0, x+side, 1))
		look(image.Rect(x, all.Max.Y-1, x+side, all.Max.Y))
	}
	return off, at
}

func mean(m image.Image, r image.Rectangle) (out [3]float64) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			red, green, blue, _ := m.At(x, y).RGBA()
			out[0], out[1], out[2] = out[0]+float64(red>>8), out[1]+float64(green>>8), out[2]+float64(blue>>8)
		}
	}
	for i := range out {
		out[i] /= float64(r.Dx() * r.Dy())
	}
	return out
}

func apart(a, b [3]float64) (most float64) {
	for i := range a {
		most = max(most, math.Abs(a[i]-b[i]))
	}
	return most
}
