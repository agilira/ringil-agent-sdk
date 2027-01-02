//go:build linux

// chromium_test.go: what Windows prints, tried where there is no Windows
//
// WebView2 is Chromium: one with no window, given the same orders as
// browser_windows.go gives, prints the same. RINGIL_LIVE_CHROMIUM is its
// program: unset, this is not tried.
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package camera

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/testpages"
	"github.com/agilira/ringil-agent-sdk/document"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// chromium is the browser, told what to do by a pipe.
type chromium struct {
	to      *os.File
	from    *bufio.Reader
	session string
	n       int
}

// chromiumPrint is the browser, begun.
func chromiumPrint(t *testing.T) *chromium {
	t.Helper()
	program := os.Getenv("RINGIL_LIVE_CHROMIUM")
	if program == "" {
		t.Skip("RINGIL_LIVE_CHROMIUM is not set")
	}
	program, err := exec.LookPath(program)
	if err != nil {
		t.Fatalf("RINGIL_LIVE_CHROMIUM names no browser, and nothing is tried of what Windows prints: %v", err)
	}
	home := t.TempDir()
	theirs, to, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	from, answers, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithTimeout(context.Background(), 2*time.Minute)
	cmd := exec.CommandContext(ctx, program, "--headless", "--no-sandbox", "--disable-gpu", "--no-first-run", "--password-store=basic", "--remote-debugging-pipe", "--user-data-dir="+home, "about:blank") // #nosec G204 G702 -- the trial's own, pages of this file alone
	cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin", "TMPDIR=" + home, "DBUS_SESSION_BUS_ADDRESS=disabled:"}
	cmd.ExtraFiles = []*os.File{theirs, answers}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_, _ = theirs.Close(), answers.Close()
	c := &chromium{to: to, from: bufio.NewReader(from)}
	t.Cleanup(func() {
		c.session = ""
		_ = c.does("Browser.close", nil, &struct{}{}) // by itself, or it leaves programs that still write
		_ = cmd.Wait()
		stop()
		_, _ = to.Close(), from.Close()
	})
	return c
}

// does gives an order, and reads what it answers in out.
func (c *chromium) does(method string, with map[string]any, out any) error {
	c.n++
	order := map[string]any{"id": c.n, "method": method, "params": with}
	if c.session != "" {
		order["sessionId"] = c.session
	}
	data, err := json.Marshal(order)
	if err != nil {
		return err
	}
	if _, err := c.to.Write(append(data, 0)); err != nil {
		return err
	}
	for {
		said, err := c.from.ReadBytes(0)
		if err != nil {
			return err
		}
		var got struct {
			ID            int
			Result, Error json.RawMessage
		}
		if err := json.Unmarshal(said[:len(said)-1], &got); err != nil {
			return err
		}
		if got.ID == c.n {
			if got.Error != nil {
				return errors.New(string(got.Error))
			}
			return json.Unmarshal(got.Result, out)
		}
	}
}

func (c *chromium) print(ctx context.Context, s Sheet) (out Printout, err error) {
	got, err := c.opens(ctx, s.Shot)
	if err != nil {
		return out, err
	}
	p := s.Paper
	if err := c.does("Page.printToPDF", map[string]any{"printBackground": true, "preferCSSPageSize": false, "displayHeaderFooter": false, "scale": 1,
		"paperWidth": p.Wide / perInch, "paperHeight": p.High / perInch, "marginTop": p.Top / perInch, "marginRight": p.Right / perInch, "marginBottom": p.Bottom / perInch, "marginLeft": p.Left / perInch}, &got); err != nil {
		return out, err
	}
	return Printout{Said: got.Result.Value}, os.WriteFile(s.Plain, got.Data, 0o600)
}

// shoot takes the picture of a page (Shooter).
func (c *chromium) shoot(ctx context.Context, s Shot) (image.Image, string, error) {
	got, err := c.opens(ctx, s)
	if err != nil {
		return nil, "", err
	}
	whole := map[string]any{"x": 0, "y": 0, "width": s.Width, "height": readPage(got.Result.Value).tall, "scale": 1}
	if err := c.does("Page.captureScreenshot", map[string]any{"captureBeyondViewport": true, "clip": whole}, &got); err != nil {
		return nil, "", err
	}
	img, err := png.Decode(bytes.NewReader(got.Data))
	return img, got.Result.Value, err
}

// answer is what the browser answers.
type answer struct {
	TargetID, SessionID string
	Data                []byte
	Result              struct{ Value string }
}

// opens opens the page of s, and waits until it is ready.
func (c *chromium) opens(ctx context.Context, s Shot) (got answer, err error) {
	c.session = ""
	if err := c.does("Target.createTarget", map[string]any{"url": "about:blank"}, &got); err != nil {
		return got, err
	}
	if err := c.does("Target.attachToTarget", map[string]any{"targetId": got.TargetID, "flatten": true}, &got); err != nil {
		return got, err
	}
	c.session = got.SessionID
	if err := c.does("Emulation.setDeviceMetricsOverride", map[string]any{"width": s.Width, "height": s.Height, "deviceScaleFactor": 1, "mobile": false}, &got); err != nil {
		return got, err
	}
	if err := c.does("Page.navigate", map[string]any{"url": s.Link}, &got); err != nil {
		return got, err
	}
	for got.Result.Value == "" {
		if err := ctx.Err(); err != nil {
			return got, err
		}
		time.Sleep(20 * time.Millisecond)
		if err := c.does("Runtime.evaluate", map[string]any{"expression": fmt.Sprintf("window[%q]||''", s.Ready)}, &got); err != nil {
			return got, err
		}
	}
	return got, nil
}

const chromiumFull = `<style>body{margin:0}section{background:#0a4}</style>`

// chromiumPages are pages, and what is in their PDF: on so many sheets, full
// of their colour or not, with these words and these links, and what was cut.
var chromiumPages = map[string]struct {
	page, reads, links, cut string
	sheets, lost            int
	full                    bool
}{
	"tall as the paper": {page: `<style>@page{size:100mm 210mm;margin:0}section{height:210mm;break-after:page}</style>` + chromiumFull + strings.Repeat(`<section>Lato</section>`, 3), sheets: 3, full: true},
	"A4":                {page: `<style>@page{size:A4;margin:0}section{height:297mm}</style>` + chromiumFull + strings.Repeat(`<section>Foglio</section>`, 50), sheets: 50, full: true},
	"landscape":         {page: `<style>@page{size:A5 landscape;margin:0}section{height:148mm}</style>` + chromiumFull + strings.Repeat(`<section>Foglio</section>`, 2), sheets: 2, full: true},
	"as the window":     {page: `<style>@page{margin:0}section{min-height:100vh}</style>` + chromiumFull + strings.Repeat(`<section>Foglio</section>`, 2), sheets: 2, full: true},
	"filters": {page: `<p style="background:#f00;filter:grayscale(1)">parolagrigia <a href="https://e.com/a">legame</a><p style="filter:blur(2px)">parolasfocata<p style="filter:drop-shadow(0 2px 0 red)">parolaombra`,
		reads: "parolagrigia legame parolasfocata parolaombra", links: "https://e.com/a", sheets: 1},
	"picture cut": {page: `<img alt=panorama style="width:1600px;height:90px" src="data:image/svg+xml,<svg xmlns='http://www.w3.org/2000/svg'/>">`, cut: "a picture (panorama)", sheets: 1},
	"links": {page: `<a href="https://e.com/a">uno</a> <a href="#perch&eacute; no">due</a> <a href="altra.html">tre</a> <a href="\\nas\segreto\a">quattro</a> <a href="file:///home/segreto/a">cinque</a><h2 id="perch&eacute; no" style="break-before:page">L&agrave;</h2>`,
		links: "https://e.com/a page 2", sheets: 2, lost: 3},
}

// What is printed is on all of its paper, its words are words, its links go
// where they say, and it tells nothing of the computer.
func TestChromiumPrint(t *testing.T) {
	press := chromiumPrint(t).print
	for name, x := range chromiumPages {
		t.Run(name, func(t *testing.T) {
			out, err := Print(t.Context(), press, func() string { return "" }, pageOf(t, x.page))
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(out.Page.Cut, "|"); out.Lost != x.lost || got != x.cut {
				t.Errorf("%d links lost, cut %q", out.Lost, got)
			}
			if got := linksOf(t, out.PDF); got != x.links {
				t.Errorf("links: %q, not %q", got, x.links)
			}
			seenOn(t, out.PDF, x.sheets, x.reads, x.full)
		})
	}
}

// pageOf is page, to be drawn or printed.
func pageOf(t *testing.T, page string) serve.ToDraw {
	t.Helper()
	at := filepath.Join(t.TempDir(), "a.html")
	return serve.ToDraw{Kind: artifact.HTML, Path: at, Root: filepath.Dir(at), Data: []byte("<!doctype html><meta charset=utf-8>" + page), May: func(string) bool { return false }}
}

// A PDF is the page as on a screen: what it would give a printer counts for
// nothing but its paper.
func TestChromiumPrintScreen(t *testing.T) {
	out, err := Print(t.Context(), chromiumPrint(t).print, func() string { return "" }, pageOf(t, testpages.Screen))
	if err != nil {
		t.Fatal(err)
	}
	d, err := document.Read(bytes.NewReader(out.PDF), int64(len(out.PDF)), "x.pdf", document.Limits{})
	if err != nil || strings.Contains(d.Text, testpages.ScreenNever) {
		t.Errorf("%q, %v", d.Text, err)
	}
	seenOn(t, out.PDF, 1, testpages.ScreenWords, true)
}

// Pages as people write them.
func TestChromiumPrintAsSeen(t *testing.T) {
	press := chromiumPrint(t).print
	for n, x := range testpages.AsSeen {
		t.Run(x.Name, func(t *testing.T) {
			out, err := Print(t.Context(), press, func() string { return "" }, pageOf(t, x.Page))
			if err != nil {
				t.Fatal(err)
			}
			testpages.SameAsSeen(t, n, out.PDF)
		})
	}
}

// Slides exported to PDF are as on the screen.
func TestChromiumPrintSlides(t *testing.T) {
	c := chromiumPrint(t)
	for _, size := range []image.Point{{X: 1280, Y: 720}, {X: 1920, Y: 1080}} {
		t.Run(size.String(), func(t *testing.T) {
			both := [2]testpages.Printed{}
			for i := range both {
				both[i] = slidesBy(t, c, size, i == 1)
			}
			testpages.SameSlides(t, both[0], both[1], size)
		})
	}
}

func slidesBy(t *testing.T, c *chromium, size image.Point, words bool) testpages.Printed {
	t.Helper()
	page, none := pageOf(t, testpages.Slides(size.X, size.Y, words)), func() string { return "" }
	out, err := Print(t.Context(), c.print, none, page)
	if err != nil || len(out.Page.Cut) != 0 {
		t.Fatal(out.Page.Cut, err)
	}
	s := WindowOf(artifact.HTML, size.X)
	page.Script, page.Nonce = Script(s.Ready, nil), rand.Text()
	img, _, err := Take(t.Context(), c.shoot, none, s, page)
	if err != nil {
		t.Fatal(err)
	}
	return testpages.Printed{PDF: out.PDF, Screen: img}
}

// seenOn: data has so many sheets, these words, and its colour to the edges when full.
func seenOn(t *testing.T, data []byte, sheets int, words string, full bool) {
	t.Helper()
	r, size := bytes.NewReader(data), int64(len(data))
	d, err := document.Read(r, size, "x.pdf", document.Limits{})
	if got := strings.Join(strings.Fields(d.Text), " "); err != nil || d.Pages != sheets || !strings.Contains(got, words) {
		t.Errorf("%d sheets, %q, %v", d.Pages, got, err)
	}
	if !full {
		return
	}
	all, err := document.PagePictures(r, size, []int{1, sheets}, 1200, 1200, document.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	for n, m := range all {
		b := m.Bounds().Max
		for _, p := range []image.Point{{X: b.X - 1, Y: b.Y / 2}, {X: b.X / 2, Y: b.Y - 1}, {Y: b.Y / 2}, {X: b.X - 1}} {
			if red, _, _, _ := m.At(p.X, p.Y).RGBA(); red>>8 > 0x30 {
				t.Errorf("sheet %d of the two is white at %v of %v", n+1, p, b)
			}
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

// linksOf is where the links of data go. Nothing else in it, its structure
// and its title too, may say where the page was, or the user's folders.
func linksOf(t *testing.T, data []byte) string {
	t.Helper()
	f, err := api.ReadContext(t.Context(), bytes.NewReader(data), model.NewDefaultConfiguration())
	if err != nil {
		t.Fatal(err)
	}
	if err := f.EnsurePageCount(); err != nil {
		t.Fatal(err)
	}
	tellsNothing(t, f)
	page, _, _, err := f.PageDict(t.Context(), 1, false)
	if err != nil {
		t.Fatal(err)
	}
	all, err := f.DereferenceArray(page["Annots"])
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, a := range all {
		link, _ := f.DereferenceDict(a)
		if does, _ := f.DereferenceDict(link["A"]); does != nil {
			to, _ := f.DereferenceStringOrHexLiteral(does["URI"], model.V10, nil)
			out = append(out, to)
			continue
		}
		to, _ := f.DereferenceArray(link["Dest"])
		if len(to) == 0 {
			out = append(out, fmt.Sprintf("by name %v", link["Dest"]))
			continue
		}
		n, _ := f.PageNumber(t.Context(), to[0].(types.IndirectRef).ObjectNumber.Value())
		out = append(out, fmt.Sprintf("page %d", n))
	}
	return strings.Join(out, " ")
}
