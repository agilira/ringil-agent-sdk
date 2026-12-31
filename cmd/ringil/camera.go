// camera.go: the agent sees the pages and the drawings it makes
//
// For a logo in SVG an agent made 39 calls in 2'40 looking for a program
// that would show it its own drawing (24/12). The browser of the app's
// window draws it, never shown: a page of no origin and with no network,
// given once at an address of its own; nothing is installed. Each system
// has its own way to take the picture (desktop_camera_*.go), and all the
// rest is here.
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"fmt"
	"image"
	"math"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/internal/picture"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// shot is a page to take the picture of: at link, in a window of Width by
// Height, whole, once it says it is ready, by the word Ready (camera.js).
type shot struct {
	Link, Ready   string
	Width, Height int
}

// shooter takes the picture of a page: its pixels, as wide as its window
// and all of its height, and what it said of itself. It loads nothing but the page's link.
type shooter func(ctx context.Context, s shot) (image.Image, string, error)

const (
	drawnWidth, drawnHeight = 1280, 720
	phoneWidth, phoneHeight = 500, 844 // as wide as this or less is a phone
	minDrawn, maxDrawn      = 16, 2560
	maxWindow               = 8000 // a window taller than any, for what scrolls inside it
	// maxTall bounds a page's picture; drawnPart is what of it is shown at
	// once, still read as a model is shown it, and drawnParts how many of
	// them a look gives: with one at a time, a page took five looks.
	maxTall    = 12000
	drawnPart  = 1600
	drawnParts = 4
	// maxPixels bounds what the browser draws of a page wider than its
	// window: one of 40000 by 12000 took 4.5 GB, and stopped the app 24
	// seconds (audit 26/12).
	maxPixels = 32 << 20
	// drawnPages is how many pages, slides or sheets of an Office file the
	// agent is shown, one under the other.
	drawnPages = 6
	// shotTime bounds a picture, from when the page is asked for: a page
	// may never end. openTime is the browser's, to open and ask for it: its
	// first time after the computer starts is slow (28/12: 6 to 10 seconds
	// on Windows, once over 20, and the page was blamed).
	shotTime = 20 * time.Second
	openTime = time.Minute
)

type drawnIn struct {
	Width int `json:"width,omitempty" desc:"Of a page or an SVG, how wide to draw it, in pixels: 1280 when not given, 390 for a phone. It is always given whole, as tall as it is" min:"16" max:"2560"`
}

// drawnDesc is what view_media says of pages, where they can be drawn.
const drawnDesc = " A web page (HTML), an SVG or an email is drawn for you as the user sees it: look at one you made or changed before you say it is done, and never look for a program that would draw it. A page has any family of Google Fonts it asks for by its usual <link>, and nothing else from the web; draw its icons as inline SVG." +
	" A Word, Excel or PowerPoint file (.docx, .xlsx, .pptx) is drawn too, its first six pages, slides or sheets one under the other (of a sheet, its top): look at one you made before you say it is done."

//go:embed camera.js
var cameraJS string

//go:embed camera_try.js
var cameraTryJS string

// cameraScript is what a page is drawn with: camera.js, told the word it
// is ready by and the steps to do in the page.
func cameraScript(ready string, steps []pageStep) string {
	does, err := json.Marshal(append([]pageStep{}, steps...)) // < is written \u003c: it ends no script
	if err != nil {
		does = []byte("[]")
	}
	return fmt.Sprintf("%s(%q, %d, %d, %s, %s)", strings.TrimSpace(cameraJS), ready, maxTall, maxPixels, does, strings.TrimSpace(cameraTryJS))
}

// oneShot: a picture at a time, whoever asks.
var oneShot = make(chan struct{}, 1)

// drawable says why a file name, of kind and size bytes, cannot be drawn here, if so.
func (c *cli) drawable(name, kind string, size int) error {
	if c.camera == nil {
		return agent.ToolError(agent.ErrToolInput, name+" cannot be drawn here: only the Ringil app draws pages. Read it with read_file, and do not look for a program that draws it.")
	}
	if kind == artifact.Office && c.officeFolder() == "" {
		return agent.ToolError(agent.ErrToolInput, name+" cannot be drawn yet: Office Viewer, which draws it, is not installed (Settings, Extensions). Its text is read with read_document.")
	}
	if kind == artifact.Office && size > serve.MaxOffice {
		return agent.ToolError(agent.ErrToolInput, name+" is too large to be drawn here. Read its text with read_document.")
	}
	return nil
}

// takeWhole takes the file's picture; what scrolls by itself is seen
// whole, in a window as tall: s is the window it was taken in.
func (c *cli) takeWhole(ctx context.Context, s *shot, file serve.ToDraw) (image.Image, drawnPage, error) {
	img, said, err := c.take(ctx, *s, file)
	if more := said.inner; err == nil && more > 0 && s.Height+more <= maxWindow {
		s.Height += more
		return c.take(ctx, *s, file)
	}
	return img, said, err
}

// drawn is the page or the drawing at path, of kind, as it looks.
func (c *cli) drawn(ctx context.Context, path, kind string, data []byte, in viewIn, steps ...pageStep) (agent.ToolOutput, error) {
	name := filepath.Base(path)
	if err := c.drawable(name, kind, len(data)); err != nil {
		return agent.ToolOutput{}, err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return agent.ToolOutput{Content: name + " is empty: there is nothing to draw."}, nil
	}
	s := windowOf(kind, in.Width)
	file := c.toDraw(ctx, path, kind, data)
	file.Pages = drawnPages
	file.Script, file.Nonce = cameraScript(s.Ready, steps), rand.Text()
	img, said, err := c.takeWhole(ctx, &s, file)
	if err != nil {
		if ctx.Err() != nil {
			return agent.ToolOutput{}, ctx.Err()
		}
		return agent.ToolOutput{}, agent.ToolError(agent.ErrToolInput, name+" could not be drawn: "+err.Error())
	}
	if kind == artifact.Office && serve.Blank(img) {
		return agent.ToolOutput{}, agent.ToolError(agent.ErrToolInput, name+" drew nothing: it is empty, damaged, or too long to be drawn here. Read its text with read_document before you say which.")
	}
	out, err := shownDrawn(name, steps, s, said, img, max(in.Part, 1))
	if err == nil {
		out.Content += wrongFonts(file)
		out.Shows = fmt.Sprintf("%s %d %d %s", path, s.Width, max(in.Part, 1), saidJSON(steps)) // after other steps it is another look
	}
	return out, err
}

// windowOf is the window what is of kind is drawn in, width wide (0 unsaid).
func windowOf(kind string, width int) shot {
	s := shot{Width: min(max(cmp.Or(width, drawnWidth), minDrawn), maxDrawn), Height: drawnHeight, Ready: rand.Text()}
	switch {
	case kind == artifact.SVG:
		s.Height = minDrawn // as tall as the drawing, never as a window
	case s.Width <= phoneWidth:
		s.Height = phoneHeight
	}
	return s
}

// take has the file drawn, its page given at an address of its own on this
// computer, nobody else knows, for as long as the picture takes.
func (c *cli) take(ctx context.Context, s shot, file serve.ToDraw) (image.Image, drawnPage, error) {
	select {
	case oneShot <- struct{}{}:
		defer func() { <-oneShot }()
	case <-ctx.Done():
		return nil, drawnPage{}, ctx.Err()
	}
	ctx, asked, stop := shotClock(ctx, openTime, shotTime)
	defer stop()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, drawnPage{}, errors.Wrap(err, clierr.Usage, "no address for the page")
	}
	at := "/" + rand.Text()
	s.Link = "http://" + l.Addr().String() + at
	file.FontsAt = s.Link + "/"
	library := serve.NewOfficeFiles(c.officeFolder, at+"/office/")
	file.OfficeAt = s.Link + "/office/"
	page, typefaces := file.Draw(), &quietFonts{fonts: serve.NewPageFonts(file.Fonts, at+"/"), said: at + "/quiet"}
	var given, again atomic.Bool
	srv := &http.Server{ReadHeaderTimeout: shotTime, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, at+"/office/") {
			library.ServeHTTP(w, r)
			return
		}
		if r.URL.Path != at {
			typefaces.ServeHTTP(w, r)
			return
		}
		if given.Swap(true) { // it opens itself anew: all would be done again, with no end
			again.Store(true)
			w.WriteHeader(http.StatusNoContent) // it stays as it was
			return
		}
		asked()
		h := w.Header()
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Content-Security-Policy", page.Policy)
		h.Set("Permissions-Policy", "microphone=(), camera=(), geolocation=()")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-DNS-Prefetch-Control", "off")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		_, _ = w.Write(page.Page) // #nosec G705 -- a sandbox of no origin
	})}
	go func() { _ = srv.Serve(l) }()
	defer func() { _ = srv.Close() }()
	img, said, err := c.camera(ctx, s)
	if err != nil && ctx.Err() != nil {
		err = context.Cause(ctx)
	}
	read := readPage(said)
	read.again, read.fontless = again.Load(), typefaces.lost.Load()
	return img, read, err
}

var (
	errPageSlow    = errors.New(clierr.Usage, "it took over 20 seconds: a script of the page does not end, or there is too much in it")
	errBrowserSlow = errors.New(clierr.Usage, "the browser took over a minute to open: it is not the page, try again")
)

// shotClock ends ctx when the browser has not asked for the page in open,
// or its picture is not there in page from when it did (asked).
func shotClock(ctx context.Context, open, page time.Duration) (_ context.Context, asked, stop func()) {
	ctx, cancel := context.WithCancelCause(ctx)
	opening := time.AfterFunc(open, func() { cancel(errBrowserSlow) })
	asked = func() {
		if opening.Stop() {
			drawing := time.AfterFunc(page, func() { cancel(errPageSlow) })
			context.AfterFunc(ctx, func() { drawing.Stop() })
		}
	}
	return ctx, asked, func() { opening.Stop(); cancel(context.Canceled) }
}

// quietFonts gives a page its typefaces, and says when none is on its way:
// at said, answered only then.
type quietFonts struct {
	fonts http.Handler
	said  string
	going atomic.Int32
	lost  atomic.Bool // one could not be had: no network
}

// fontAnswer tells q of a typeface that could not be had.
type fontAnswer struct {
	http.ResponseWriter
	q *quietFonts
}

func (a fontAnswer) WriteHeader(code int) {
	if code >= http.StatusInternalServerError {
		a.q.lost.Store(true)
	}
	a.ResponseWriter.WriteHeader(code)
}

func (q *quietFonts) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != q.said {
		q.going.Add(1)
		defer q.going.Add(-1)
		q.fonts.ServeHTTP(fontAnswer{w, q}, r)
		return
	}
	for quiet := 0; quiet < 3 && r.Context().Err() == nil; quiet++ { // the next is asked for as one comes
		time.Sleep(15 * time.Millisecond)
		if q.going.Load() > 0 {
			quiet = -1
		}
	}
	w.Header().Set("Content-Type", "text/css")
	w.Header().Set("Cache-Control", "no-store")
}

// shownDrawn is a drawn page given to the model, whole, or of a very tall
// one the parts from part on.
func shownDrawn(name string, steps []pageStep, s shot, page drawnPage, img image.Image, part int) (agent.ToolOutput, error) {
	if page.broken < 0 {
		return agent.ToolOutput{Content: name + " is not a valid SVG: a browser draws nothing of it. Check its XML (every element closed, quotes, & written &amp;, the xmlns)."}, nil
	}
	b := img.Bounds()
	if b.Empty() {
		return agent.ToolOutput{}, errors.New(clierr.Usage, "no picture")
	}
	scale := float64(b.Dx()) / float64(s.Width) // a screen of double density
	at := func(n int) int { return int(math.Round(float64(n) * scale)) }
	height := int(math.Round(float64(b.Dy()) / scale))
	parts := max(1, (height+drawnPart-1)/drawnPart)
	if part > parts {
		return agent.ToolOutput{}, agent.ToolError(agent.ErrToolInput, fmt.Sprintf("%s has %d parts, there is no part %d.", name, parts, part))
	}
	last := min(parts, part+drawnParts-1)
	out := agent.ToolOutput{Content: fmt.Sprintf("%s: drawn %d pixels wide, %d tall, shown to you below", name, s.Width, max(page.tall, height))}
	for n := part; n <= last; n++ {
		cut := image.Rect(0, at((n-1)*drawnPart), at(s.Width), at(n*drawnPart)).Add(b.Min)
		shown, mime, err := picture.Shown(img, cut)
		if err != nil {
			return agent.ToolOutput{}, errors.Wrap(err, clierr.Usage, "the page's picture was not made")
		}
		out.Images = append(out.Images, agent.Part{Type: agent.PartImage, MIME: mime, Data: shown})
	}
	switch {
	case last-part+1 < parts:
		out.Content += fmt.Sprintf(" from %d to %d, parts %d to %d of %d", (part-1)*drawnPart, min(height, last*drawnPart), part, last, parts)
	case parts > 1:
		out.Content += fmt.Sprintf(", whole, in %d pictures from the top down", parts)
	}
	out.Content += "." + page.faults(s.Width, height) + page.did(steps)
	return out, nil
}

// drawnPage is what camera.js says of the page: its size as it is drawn,
// its pictures that do not show (-1: a drawing that is not one), how much
// more there is in a part of it that scrolls by itself, its frames, how
// wide it is when one can scroll sideways to what is past the window, and
// 1 when it was too slow to be taken to its third second; then, as JSON,
// what camera_try.js found.
type drawnPage struct {
	tall, wide, broken, inner, frames, sideways, short int
	again                                              bool // it tried to open itself anew
	fontless                                           bool // a typeface of it could not be had
	pageFound
}

func readPage(said string) (p drawnPage) {
	_, _ = fmt.Sscan(said, &p.tall, &p.wide, &p.broken, &p.inner, &p.frames, &p.sideways, &p.short)
	if at := strings.IndexByte(said, '{'); at >= 0 {
		_ = json.Unmarshal([]byte(said[at:]), &p.pageFound)
	}
	return p
}

// faults are what a look at the picture may not tell.
func (p drawnPage) faults(width, height int) string {
	said := ""
	if p.tall > height+1 {
		said += fmt.Sprintf(" Past %d it is not drawn.", min(height, maxTall))
	}
	if p.sideways > width+1 {
		said += fmt.Sprintf(" It is wider than its window, %d pixels: the user has to scroll sideways.", p.sideways)
	}
	if p.inner > 0 {
		said += fmt.Sprintf(" A part of it scrolls by itself, and has %d pixels more than are shown.", p.inner)
	}
	if p.short > 0 {
		said += " It is heavy to draw: this is how it is before its third second."
	}
	if p.again {
		said += " It asked to be opened anew (location.reload), which is not done here: its user sees it begin again."
	}
	if p.frames > 0 {
		said += " What moves inside a frame (iframe) is as it begins."
	}
	if p.broken > 0 {
		said += fmt.Sprintf(" Pictures that do not show: %d (a page here shows the pictures of its own folder as <img>, nothing from the web).", p.broken)
	}
	return said + p.wrong()
}
