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
@media print{nav,.prezzo{display:none}body{background:#fff;color:#000}.carta{display:block}@page{size:A5;margin:0}}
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

// Slides are three slides, one under the other, as large as their paper.
func Slides(width, height int) string {
	photo := image.NewRGBA(image.Rect(0, 0, 320, 180))
	for y := range 180 {
		for x := range 320 {
			photo.Set(x, y, color.RGBA{uint8(40 + x/2), uint8(200 - y), uint8(60 + 100*(x/40%2)), 255}) // #nosec G115 -- within a byte
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, photo)
	return strings.NewReplacer("WIDE", fmt.Sprint(width), "HIGH", fmt.Sprint(height), "UNIT", fmt.Sprint(float64(width)/1280)+"px", "PHOTO", "data:image/png;base64,"+base64.StdEncoding.EncodeToString(b.Bytes())).Replace(`<style>
@page{size:WIDEpx HIGHpx;margin:0}:root{--u:UNIT}body{margin:0;font-family:sans-serif;color:#fff}
section{position:relative;width:WIDEpx;height:HIGHpx;overflow:hidden}h1{position:absolute;margin:0;left:calc(80*var(--u));top:calc(70*var(--u));font-size:calc(110*var(--u));line-height:1}
.uno{background:#0b3d2e}.uno p{position:absolute;left:calc(80*var(--u));top:calc(420*var(--u));font-size:calc(40*var(--u));margin:0}
.due{background:linear-gradient(135deg,#1b2a6b,#c2410c)}.due img{position:absolute;left:calc(640*var(--u));top:calc(260*var(--u));width:calc(480*var(--u));height:calc(270*var(--u));border-radius:calc(24*var(--u));box-shadow:0 calc(24*var(--u)) calc(60*var(--u)) rgba(0,0,0,.6)}
.tre{background:#111 url(PHOTO) center/cover}.tre i{position:absolute;left:calc(700*var(--u));top:calc(300*var(--u));width:calc(300*var(--u));height:calc(300*var(--u));border-radius:50%;background:#fde047;filter:blur(calc(30*var(--u)))}
</style><section class=uno><h1>Ricavi 2027</h1><p>Primo trimestre</p></section><section class=due><h1>Il prodotto</h1><img src="PHOTO"></section><section class=tre><i></i><h1>Grazie</h1></section>`)
}

// SlideWords are the words of each slide.
var SlideWords = []string{"Ricavi 2027", "Il prodotto", "Grazie"}

const (
	// block is the side of the squares compared, in pixels of a slide 1280
	// wide: letters are drawn a little otherwise, in so large a square that
	// is not seen.
	block = 16
	// most is how far the colour of a square may be, of 255.
	most = 10
)

// SameSlides checks that the PDF data is the slides of Slides as onScreen,
// their picture one under the other, has them: a sheet each, of their size,
// the same colours in the same places to the edges, and their words.
func SameSlides(t *testing.T, data []byte, onScreen image.Image, width, height int) {
	t.Helper()
	r, size := bytes.NewReader(data), int64(len(data))
	d, err := document.Read(r, size, "x.pdf", document.Limits{})
	if err != nil || d.Pages != len(SlideWords) {
		t.Fatalf("%d sheets, %v", d.Pages, err)
	}
	for _, w := range SlideWords {
		if !strings.Contains(d.Text, w) {
			t.Errorf("%q is not read in it: %q", w, d.Text)
		}
	}
	sheets, err := document.PagePictures(r, size, []int{1, 2, 3}, width, height, document.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if got := onScreen.Bounds().Size(); got != image.Pt(width, height*len(SlideWords)) {
		t.Fatalf("on the screen they are %v", got)
	}
	for n, sheet := range sheets {
		slide := image.NewRGBA(image.Rect(0, 0, width, height))
		draw.Draw(slide, slide.Rect, onScreen, onScreen.Bounds().Min.Add(image.Pt(0, n*height)), draw.Src)
		sameSlide(t, n+1, slide, sheet)
	}
}

// sameSlide checks that the n-th sheet is as the slide on the screen.
func sameSlide(t *testing.T, n int, slide, sheet image.Image) {
	t.Helper()
	size := slide.Bounds().Size()
	if got := sheet.Bounds().Size(); got != size {
		t.Errorf("sheet %d is %v", n, got)
		return
	}
	off, at := farthest(slide, sheet, block*size.X/1280)
	t.Logf("sheet %d: at most %.1f of 255 from the screen, at %v", n, off, at)
	if off > most {
		t.Errorf("sheet %d is not as on the screen at %v: %.1f of 255", n, at, off)
	}
}

// farthest is how far the colours of a and b, as large, are where they are
// farthest: along the edges, where a white thread is a pixel wide, and square
// by square. There a may be a pixel aside: on a screen Chromium puts a letter
// on whole pixels, and on paper where it is (1/1).
func farthest(a, b image.Image, side int) (off float64, at image.Rectangle) {
	all := a.Bounds()
	look := func(r image.Rectangle, aside int) {
		r = r.Intersect(all)
		is, d := mean(b, r.Add(b.Bounds().Min)), 255.0
		for y := -aside; y <= aside; y++ {
			for x := -aside; x <= aside; x++ {
				if near := r.Add(image.Pt(x, y)); near.In(all) {
					d = min(d, apart(mean(a, near), is))
				}
			}
		}
		if d > off {
			off, at = d, r
		}
	}
	for y := 0; y < all.Max.Y; y += side {
		look(image.Rect(0, y, 1, y+side), 0)
		look(image.Rect(all.Max.X-1, y, all.Max.X, y+side), 0)
		for x := 0; x < all.Max.X; x += side {
			look(image.Rect(x, y, x+side, y+side), 1)
		}
	}
	for x := 0; x < all.Max.X; x += side {
		look(image.Rect(x, 0, x+side, 1), 0)
		look(image.Rect(x, all.Max.Y-1, x+side, all.Max.Y), 0)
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
