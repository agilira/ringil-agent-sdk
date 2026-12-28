//go:build desktop

// desktop_cards_test.go: real pictures of documents, code and PDFs for
// their cards, as TestLiveCamera's
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"errors"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/fonts"
	"github.com/agilira/ringil-agent-sdk/serve"
)

const cardPDF = "%PDF-1.4\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1>>endobj\n" +
	"3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 595 842]/Contents 4 0 R/Resources<</Font<</F<</Type/Font/Subtype/Type1/BaseFont/Helvetica>>>>>>>>endobj\n" +
	"4 0 obj<</Length 67>>stream\n0 0 1 rg 0 742 595 100 re f 0 g BT /F 40 Tf 60 600 Td (Preventivo) Tj ET\nendstream endobj\ntrailer<</Root 1 0 R>>"

type cardCase struct{ name, kind, data, style string }

func TestLiveCameraCards(t *testing.T) {
	c, work, dir := liveCamera(t)
	app, err := fs.Sub(appDist, "appdist")
	if err != nil {
		t.Fatal(err)
	}
	c.embeddedApp, c.fonts = app, &fonts.Cache{Dir: t.TempDir()}
	const text = "# Un titolo\n\nUn testo *corsivo* e **forte**, <span style=\"background-color:#00ff00\">verde</span>.\n\n- uno\n- due\n"
	pictures := map[string]image.Image{}
	for _, x := range []cardCase{
		{"base.md", artifact.Markdown, text, ""},
		{"lora.md", artifact.Markdown, text, `{"fonts":{"body":"Lora","headings":"Abril Fatface"}}`},
		{"lungo.md", artifact.Markdown, strings.Repeat(text, 20000), ""},
		{"stile.css", artifact.Code, "body {\n  color: red;\n}\n", ""},
		{"foglio.pdf", artifact.PDF, cardPDF, ""},
	} {
		if img := drawCardCase(t, c, work, dir, x); img != nil {
			pictures[x.name] = img
		}
	}
	if a, b := pictures["base.md"], pictures["lora.md"]; a != nil && b != nil && fmt.Sprint(a) == fmt.Sprint(b) {
		t.Error("its typefaces are not its style's")
	}
}

func drawCardCase(t *testing.T, c *cli, work, dir string, x cardCase) image.Image {
	t.Helper()
	at := written(t, work, x.name, []byte(x.data))
	if x.style != "" {
		written(t, work, strings.TrimSuffix(x.name, ".md")+".style.json", []byte(x.style))
	}
	began := time.Now()
	img, err := c.cardPicture(t.Context(), serve.ToDraw{Kind: x.kind, Path: at, Data: []byte(x.data), Language: strings.TrimPrefix(filepath.Ext(x.name), "."), Root: work})
	if err != nil {
		t.Errorf("%s: %v", x.name, err)
		return nil
	}
	t.Logf("%s: %v, %v", x.name, img.Bounds(), time.Since(began).Round(time.Millisecond))
	if x.kind != artifact.PDF && img.Bounds().Dy() > cardHeight {
		t.Errorf("%s: more than its top is drawn", x.name)
	}
	keepsPicture(t, img, filepath.Join(dir, "card-"+x.name+".png"))
	return img
}

// keepsPicture writes img, which is to show something, at path.
func keepsPicture(t *testing.T, img image.Image, path string) {
	t.Helper()
	if inks(img) < 3 {
		t.Errorf("%s: nothing drawn", path)
	}
	f, err := os.Create(path) // #nosec G304 -- the folder asked for
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := png.Encode(f, img); err != nil {
		t.Error(err)
	}
}

// With no network a document's picture would keep another typeface.
func TestLiveCameraCardsOffline(t *testing.T) {
	c, work, _ := liveCamera(t)
	app, err := fs.Sub(appDist, "appdist")
	if err != nil {
		t.Fatal(err)
	}
	c.embeddedApp, c.fonts = app, &fonts.Cache{Dir: t.TempDir(), API: "http://127.0.0.1:1/css2"}
	at := written(t, work, "senza.md", []byte("# Ciao"))
	written(t, work, "senza.style.json", []byte(`{"fonts":{"body":"Lora"}}`))
	if _, err := c.cardPicture(t.Context(), serve.ToDraw{Kind: artifact.Markdown, Path: at, Data: []byte("# Ciao"), Root: work}); err == nil {
		t.Error("a picture without its typeface")
	} else if errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the reader is not in the app: %v", err)
	}
}

// inks counts the colours of img.
func inks(img image.Image) int {
	seen := map[[3]uint32]bool{}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y += 2 {
		for x := b.Min.X; x < b.Max.X; x += 2 {
			r, g, bl, _ := img.At(x, y).RGBA()
			seen[[3]uint32{r, g, bl}] = true
		}
	}
	return len(seen)
}
