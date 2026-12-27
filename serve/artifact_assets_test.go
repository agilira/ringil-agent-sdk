// artifact_assets_test.go: a page's pictures, from its own folder
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agilira/ringil-agent-sdk/artifact"
)

// A page shows the pictures, videos and fonts beside it, in its own
// folder, in it as data: URLs (the page loads nothing from anywhere);
// a file out of the folder (.., a link), one that is not a media file,
// an address and a place in the page stay as they are.
func TestPageAssetsInlined(t *testing.T) {
	top := t.TempDir()
	dir := filepath.Join(top, "work")
	write := func(path, data string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(dir, "pic.png"), "PNG")
	write(filepath.Join(dir, "img", "bg two.jpg"), "JPG")
	write(filepath.Join(dir, "notes.txt"), "secret notes")
	write(filepath.Join(top, "secret.png"), "OUT")
	if err := os.Symlink(filepath.Join(top, "secret.png"), filepath.Join(dir, "link.png")); err != nil {
		t.Skip("no links here:", err)
	}
	page := `<img src="pic.png"><div style="background:url('img/bg%20two.jpg')"></div><img src='pic.png?v=2'>` +
		`<img src="notes.txt"><img src="../secret.png"><img src="link.png"><img src="https://x.example/y.png"><a href="#top"></a><img src="/etc/x.png">`
	got := string(inlineAssets([]byte(page), dir, "."))
	for _, want := range []string{
		`<img src="data:image/png;base64,UE5H">`,
		`style="background:url('data:image/jpeg;base64,SlBH')"`, // its own quote: the attribute's stays whole
		`<img src='data:image/png;base64,UE5H'>`,                // its query is the same file
		`<img src="notes.txt">`, `<img src="../secret.png">`, `<img src="link.png">`,
		`<img src="https://x.example/y.png">`, `<img src="/etc/x.png">`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %s in %s", want, got)
		}
	}
	if strings.Contains(got, "T1VU") || strings.Contains(got, "c2VjcmV0") { // OUT, secret notes
		t.Fatalf("a file not the page's went in: %s", got)
	}
}

// A file over the bound stays out.
func TestPageAssetsBounded(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "big.png"), make([]byte, maxAsset+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := string(inlineAssets([]byte(`<img src="big.png">`), dir, ".")); got != `<img src="big.png">` {
		t.Fatalf("%.80s", got)
	}
}

// A reference keeps its quote: none in an unquoted url(), a ' inside a
// script's string; the page stays as it was where it would grow past the
// bound (a file named again and again); a FIFO is never opened (it would
// wait for a writer forever).
func TestPageAssetsQuotesBoundAndFIFO(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "p.png"), make([]byte, 1<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	got := string(inlineAssets([]byte(`<style>a{background:url(p.png)}</style><script>x="<img src='p.png'>"</script>`), dir, "."))
	if !strings.Contains(got, "url(data:image/png;base64,") || !strings.Contains(got, `x="<img src='data:image/png;base64,`) {
		t.Fatalf("%.200s", got)
	}
	page := strings.Repeat(`<img src="p.png">`, 200)
	if out := inlineAssets([]byte(page), dir, "."); len(out) > maxAssets+len(page) {
		t.Fatalf("the page grew to %d", len(out))
	}
	if err := syscallMkfifo(filepath.Join(dir, "f.png")); err != nil {
		t.Skip("no FIFO here:", err)
	}
	done := make(chan string, 1)
	go func() { done <- string(inlineAssets([]byte(`<img src="f.png">`), dir, ".")) }()
	select {
	case got := <-done:
		if got != `<img src="f.png">` {
			t.Fatalf("%q", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a FIFO held the page")
	}
}

// 13/12: a page of three files (its CSS and its script beside it) shows
// as made: the stylesheet as a <style>, its url() from its own folder, the
// script as a data: URL keeping defer; an icon's <link>, a stylesheet out
// of the folder, stay as they were; a "</style" cannot end it early.
func TestPageStylesAndScripts(t *testing.T) {
	top := t.TempDir()
	dir := filepath.Join(top, "site")
	for name, data := range map[string]string{
		"css/main.css": `body{background:url("../img/bg.png")}/*</style>*/`,
		"img/bg.png":   "PNG",
		"script.js":    "go()",
		"favicon.svg":  "<svg/>",
	} {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	page := `<link rel="icon" href="favicon.svg"><link href='css/main.css' rel=stylesheet>` +
		`<link rel="stylesheet" href="../out.css"><script src="script.js" defer></script>`
	got := string(inlineAssets([]byte(page), dir, "."))
	for _, want := range []string{
		`<link rel="icon" href="favicon.svg">`,
		`<style>body{background:url("data:image/png;base64,UE5H")}/*<\/style>*/</style>`,
		`<link rel="stylesheet" href="../out.css">`,
		`<script src="data:text/javascript;base64,Z28oKQ==" defer></script>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %s in %s", want, got)
		}
	}
	if !strings.Contains(pageCSP, "script-src 'unsafe-inline' data:;") {
		t.Fatal(pageCSP)
	}
}

// 13/12: a page shown tells the app its links to files beside it, the
// page itself left as it was before that.
func TestPageTellsLinks(t *testing.T) {
	dir := t.TempDir()
	page := filepath.Join(dir, "index.html")
	if err := os.WriteFile(page, []byte(`<a href="about.html">About</a>`), 0o600); err != nil {
		t.Fatal(err)
	}
	s := &Server{}
	a := artifact.Artifact{Kind: artifact.HTML, Path: page}
	shown := s.withAssets(a, []byte(`<a href="about.html">About</a>`), url.Values{"view": {""}}, "")
	got := string(shown)
	if !strings.HasPrefix(got, `<a href="about.html">About</a><script>`) || !strings.Contains(got, "ringilLink") {
		t.Fatal(got)
	}
	if raw := s.withAssets(a, []byte("x"), url.Values{}, ""); string(raw) != "x" {
		t.Fatalf("the file as it is, not shown: %q", raw)
	}
}

// Audit 13/12: a stylesheet's url() is its own folder's, never read again
// from the page's; an attribute named like href (data-href) is not href.
func TestPageStyleRefsTheirOwn(t *testing.T) {
	dir := t.TempDir()
	for name, data := range map[string]string{
		"p.png": "ROOT", "sub/b.css": `i{background:url(p.png)}`, "a.css": "a{}",
	} {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got := string(inlineAssets([]byte(`<link rel="stylesheet" href="sub/b.css"><link rel="stylesheet" href="a.css" data-href="sub/b.css">`), dir, "."))
	if strings.Contains(got, "Uk9PVA") { // ROOT
		t.Fatalf("the page's picture for the stylesheet's: %s", got)
	}
	if !strings.Contains(got, "<style>i{background:url(p.png)}</style><style>a{}</style>") {
		t.Fatalf("%s", got)
	}
}

// 16/12: a page in a folder of its work (blog/index.html) reads the
// work's files above it (../css/style.css, ../img/p.png), the stylesheet
// its own from its folder; never a file out of the work.
func TestWorkPageInAFolder(t *testing.T) {
	top := t.TempDir()
	dir := filepath.Join(top, "sito")
	for name, data := range map[string]string{
		"img/p.png": "PIC", "css/style.css": `b{background:url(../img/p.png)}`, "../out.png": "OUT", "../out.css": `b{color:red}`,
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	page := `<link rel="stylesheet" href="../css/style.css"><img src="../img/p.png"><img src="../../out.png">`
	at := pageFolder(dir, filepath.Join(dir, "blog", "index.html"))
	got := string(inlineAssets([]byte(page), dir, at))
	pic := "data:image/png;base64,UElD" // PIC
	if !strings.Contains(got, "<style>b{background:url("+pic+")}</style>") || !strings.Contains(got, `<img src="`+pic+`">`) {
		t.Fatalf("the work's files: %s", got)
	}
	if !strings.Contains(got, `<img src="../../out.png">`) {
		t.Fatalf("a file out of the work read: %s", got)
	}
	styles := string(pageStyles([]byte(`<link rel="stylesheet" href="../css/style.css"><link rel="stylesheet" href="../../out.css">`), dir, at))
	if !strings.Contains(styles, `<style>b{background:url(../img/p.png)}</style>`) || !strings.Contains(styles, `href="../../out.css"`) {
		t.Fatalf("pageStyles: %s", styles)
	}
}

// pageFolder is a page's folder in its work, "." at its top or out of it.
func TestPageFolder(t *testing.T) {
	top := t.TempDir()
	dir := filepath.Join(top, "sito")
	for path, want := range map[string]string{
		filepath.Join(dir, "index.html"):             ".",
		filepath.Join(dir, "blog", "post", "a.html"): "blog/post",
		filepath.Join(top, "altro.html"):             ".",
	} {
		if got := pageFolder(dir, path); got != want {
			t.Errorf("pageFolder(%s) = %q", path, got)
		}
	}
}
