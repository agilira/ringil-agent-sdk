// look_test.go: what a card shows of a file, read from it
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package artifact

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// 14/12, Antonio: a page's card is the page itself, small; while it
// loads, its paper and ink: from its styles, its variables resolved.
func TestLookOfAPage(t *testing.T) {
	page := `<!DOCTYPE html><html><head><title>Dolce Forno</title>
<style>
:root { --bg: #1F3D2B; --ink: #FFF8E7; --accent: #C9A227; }
body { background: var(--bg); color: var(--ink); font-family: Georgia; }
</style><script>var x = "<style>body{background:red}</style>";</script></head>
<body><h1>Newsletter</h1><p>Gentile cliente,</p></body></html>`
	got := Glimpse([]byte(page), HTML)
	if want := (Look{Paper: "#1f3d2b", Ink: "#fff8e7"}); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

// Colours as pages write them: short hex, rgb(), a gradient's first.
func TestLookColoursAsWritten(t *testing.T) {
	page := `<style>
html, body { background: linear-gradient(#fff, #eee); color: rgb(17, 24, 39); }
button { background: #e11d48; }
</style><p>Uno</p>`
	if got := Glimpse([]byte(page), HTML); got.Paper != "#ffffff" || got.Ink != "#111827" {
		t.Errorf("colours %q %q", got.Paper, got.Ink)
	}
	if got := Glimpse([]byte(`<h1>Hi</h1><p>there</p>`), HTML); !got.Empty() {
		t.Errorf("a page with no style says none: %+v", got)
	}
}

// An email's page has its colours in its tags (14/12: the newsletter
// came out white): the body's style, or its bgcolor and text.
func TestLookOfAnEmailPage(t *testing.T) {
	page := `<body style="margin:0; background-color:#F5EBDD;">
<table bgcolor="#FFFBF5"><tr><td style="background-color:#1F4D2B; color:#fff">x</td></tr></table></body>`
	if got := Glimpse([]byte(page), HTML); got.Paper != "#f5ebdd" || got.Ink != "" {
		t.Errorf("%+v", got)
	}
	got := Glimpse([]byte(`<body bgcolor="#000" text="white"><p>x</p></body>`), HTML)
	if got.Paper != "#000000" || got.Ink != "#ffffff" {
		t.Errorf("the body's own attributes: %+v", got)
	}
}

func TestLookOfADocument(t *testing.T) {
	md := "\n# Ringil SDK vs LangChain\n\n## In sintesi\n\n**È fattibile**, e la `distanza` si accorcia.\n\n- uno\n> due\n"
	got := Glimpse([]byte(md), Markdown)
	want := Look{
		Heading: "Ringil SDK vs LangChain",
		Lines:   []string{"In sintesi", "È fattibile, e la distanza si accorcia.", "uno"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
	got = Glimpse([]byte("```sh\n# a comment\nls\n```\n# Titolo\nriga\n"), Markdown)
	if got.Heading != "Titolo" || !reflect.DeepEqual(got.Lines, []string{"riga"}) {
		t.Errorf("a code block is no words: %+v", got)
	}
	got = Glimpse([]byte("prima riga\n\nseconda\n"), Text)
	if got.Heading != "" || !reflect.DeepEqual(got.Lines, []string{"prima riga", "seconda"}) {
		t.Errorf("text: %+v", got)
	}
}

// Code keeps its lines as they are (its indent too), blank ones
// included: it is drawn as written.
func TestLookOfCode(t *testing.T) {
	src := "package main\n\nfunc main() {\n\tprintln(\"hi\")\n}\n// 6\n// 7\n// 8\n"
	got := Glimpse([]byte(src), Code)
	want := []string{"package main", "", "func main() {", "  println(\"hi\")", "}", "// 6"}
	if got.Heading != "" || !reflect.DeepEqual(got.Lines, want) {
		t.Errorf("got %+v", got)
	}
}

// Long words are cut, a line at its bound; what a card shows is a few
// short lines, never the file.
func TestLookIsShort(t *testing.T) {
	long := strings.Repeat("parola ", 100)
	got := Glimpse([]byte("# "+long+"\n"+long), Markdown)
	if n := len([]rune(got.Heading)); n > maxLookLine {
		t.Errorf("heading of %d", n)
	}
	if n := len([]rune(got.Lines[0])); n > maxLookLine {
		t.Errorf("line of %d", n)
	}
}

// A picture, a drawing, a PDF: the card shows the file itself, or its
// kind; nothing is read.
func TestNoLookOfOthers(t *testing.T) {
	for _, kind := range []string{Image, SVG, PDF, File, Video} {
		if got := Glimpse([]byte("# x\nabc"), kind); !reflect.DeepEqual(got, Look{}) {
			t.Errorf("%s: %+v", kind, got)
		}
	}
}

// audit 14/12: colours as the browser sees them, not the first written.
func TestLookColoursAsTheBrowser(t *testing.T) {
	for name, c := range map[string]struct{ page, paper, ink string }{
		"a comment, a statement before body":  {`<style>@charset "utf-8"; /* main */ body{background:#111}</style>`, "#111111", ""},
		"a rule commented out":                {`<style>/* body{background:red} */ body{color:#222}</style>`, "", "#222222"},
		"a dark scheme's variables":           {`<style>:root{--bg:#fff} @media (prefers-color-scheme:dark){:root{--bg:#000}} body{background:var(--bg)}</style>`, "#ffffff", ""},
		"a variable of a variable":            {`<style>:root{--base:#0b0820;--bg:var(--base)} body{background:var(--bg)}</style>`, "#0b0820", ""},
		"the tag's own style wins":            {`<style>body{background:#111}</style><body style="background:#eee">`, "#eeeeee", ""},
		"the last layer is under the others":  {`<style>body{background:radial-gradient(rgba(196,146,132,.34), transparent), linear-gradient(#1a1030, #0b0820)}</style>`, "#1a1030", ""},
		"a picture is no colour":              {`<style>body{background:url(white.png) #222}</style>`, "#222222", ""},
		"the body's over the page's":          {`<style>body{background:#abc} html{background:#000}</style>`, "#aabbcc", ""},
		"an @ in a value takes its rule only": {`<style>a{content:"@x"} body{background:#123456}</style>`, "#123456", ""},
		"a hint loses to the styles":          {`<style>body{background:#111}</style><body bgcolor="#eee">`, "#111111", ""},
		"a background of none has no colour":  {`<style>body{background:#111} body{background:none}</style>`, "", ""},
		"a layer's rules are the page's":      {`<style>@layer base{body{background:#345678}}</style>`, "#345678", ""},
		"a fallback of a variable":            {`<style>:root{--y:#0b0b0b} body{background:var(--x, var(--y, #ffffff))}</style>`, "#0b0b0b", ""},
		"a loop through a fallback":           {`<style>:root{--a:var(--b, var(--a))} body{background:var(--a, #131313)}</style>`, "#131313", ""},
		"a loop of variables stays one":       {`<style>:root{--a:var(--b);--b:var(--a)} body{background:var(--a)}</style>`, "", ""},
	} {
		got := Glimpse([]byte(c.page), HTML)
		if got.Paper != c.paper || got.Ink != c.ink {
			t.Errorf("%s: %q %q", name, got.Paper, got.Ink)
		}
	}
}

// A page's own stylesheets, put in by the host (LookOf's styled).
func TestLookOfAStyledPage(t *testing.T) {
	dir := realTemp(t) // the store reads no file through a link (macOS's temp)
	p := filepath.Join(dir, "index.html")
	if err := os.WriteFile(p, []byte(`<link rel="stylesheet" href="styles.css"><h1>Café</h1>`), 0o600); err != nil {
		t.Fatal(err)
	}
	a := Artifact{Path: p, Kind: HTML}
	styled := func(page []byte) []byte { return append([]byte("<style>body{background:#0a0a0a}</style>"), page...) }
	got, err := LookOf(a, styled)
	if err != nil || got.Paper != "#0a0a0a" {
		t.Fatalf("%+v %v", got, err)
	}
	if got, _ := LookOf(a, nil); !got.Empty() {
		t.Errorf("unstyled: %+v", got)
	}
}

// audit 14/12: a front matter is no text, a heading underlined is one;
// a line cut mid-character keeps no broken byte.
func TestLookOfADocumentAsWritten(t *testing.T) {
	got := Glimpse([]byte("---\ntitle: x\ndate: y\n---\nTitolo\n======\nriga\n"), Markdown)
	if got.Heading != "Titolo" || !reflect.DeepEqual(got.Lines, []string{"riga"}) {
		t.Errorf("%+v", got)
	}
	if got := Glimpse([]byte("caff\xc3"), Text); got.Lines[0] != "caff" {
		t.Errorf("%q", got.Lines[0])
	}
}

// audit 14/12: a variable named many times in itself costs what the page
// is long (it grew 179 bytes to 1.3 GB in 18 s).
func TestLookVariablesStaySmall(t *testing.T) {
	page := "<style>:root{--a:" + strings.Repeat("var(--a)", 2000) + ";--b:" + strings.Repeat("var(--c)", 2000) + ";--c:" + strings.Repeat("var(--d)", 2000) + ";--d:#123}body{background:var(--b);color:var(--a,#fff)}</style>"
	start := time.Now()
	got := Glimpse([]byte(page), HTML)
	if d := time.Since(start); d > time.Second {
		t.Fatalf("took %v", d)
	}
	// --b's value is cut at the bound, its first colour still one
	if got.Paper != "#112233" || got.Ink != "#ffffff" {
		t.Errorf("%+v", got)
	}
	// fallbacks in fallbacks, many deep and many wide
	page = "<style>:root{--u:#fff}body{color:#fff;background:" + strings.Repeat("var(--x, ", 20000) + "#000" + strings.Repeat(")", 20000) + ";border:" + strings.Repeat("var(--z, var(--u)) ", 50000) + "}</style>"
	start = time.Now()
	if got := Glimpse([]byte(page), HTML); time.Since(start) > time.Second || got.Ink != "#ffffff" {
		t.Errorf("%+v in %v", got, time.Since(start))
	}
	// many uses of a value each within the bound: what they add is bounded
	page = "<style>:root{--x:" + strings.Repeat("#abcdef ", 120) + "}body{color:#fff;background:" + strings.Repeat("var(--x)", 100000) + "}</style>"
	start = time.Now()
	if got := Glimpse([]byte(page), HTML); time.Since(start) > time.Second || got.Ink != "#ffffff" {
		t.Errorf("%+v in %v", got, time.Since(start))
	}
}
