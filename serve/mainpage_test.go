// mainpage_test.go: a work's main page, the one it opens on
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/agilira/ringil-agent-sdk/artifact"
)

// pagesRead reads a page's links each time, no cache.
func pagesRead(p workPage) []string { return pageLinks(p.Path) }

// pages writes a work's files in a folder of its own, each made a minute
// after the one before: name, then its content.
func pages(t *testing.T, files ...string) (string, []artifact.Artifact) {
	t.Helper()
	dir := t.TempDir()
	var out []artifact.Artifact
	for i := 0; i < len(files); i += 2 {
		p := filepath.Join(dir, filepath.FromSlash(files[i]))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(files[i+1]), 0o600); err != nil {
			t.Fatal(err)
		}
		kind := artifact.Code
		if filepath.Ext(p) == ".html" {
			kind = artifact.HTML
		}
		out = append(out, artifact.Artifact{Path: p, Kind: kind, Created: time.Date(2026, 12, 14, 10, i, 0, 0, time.UTC)})
	}
	return dir, out
}

// 14/12, Antonio: a site with no index.html opened on the first page
// found. Its main page is the one its other pages link to most.
func TestMainPageMostLinked(t *testing.T) {
	dir, files := pages(t,
		"chi-siamo.html", `<a href="home.html">Home</a>`,
		"menu.html", `<a href="./home.html#top">Home</a><a href="chi-siamo.html">Chi siamo</a>`,
		"style.css", `body{}`,
		"home.html", `<a href="menu.html">Menu</a><a href="home.html">self</a>`,
	)
	if got := mainPage(files, pagesRead); got != filepath.Join(dir, "home.html") {
		t.Fatalf("main %q", got)
	}
}

// A menu on every page links them all: the main page is the one the
// menus lead with (a logo, «Home»), not the one made first.
func TestMainPageMenuLead(t *testing.T) {
	dir, files := pages(t,
		"chi-siamo.html", `<a href="home.html">Home</a> <a href="menu.html">Menu</a>`,
		"menu.html", `<a href="./home.html#top">Home</a><a href="chi-siamo.html">Chi siamo</a>`,
		"style.css", `body{}`,
		"home.html", `<a href="menu.html">Menu</a><a href="chi-siamo.html?x=1">Chi siamo</a><a href="home.html">self</a>`,
	)
	if got := mainPage(files, pagesRead); got != filepath.Join(dir, "home.html") {
		t.Fatalf("main %q", got)
	}
}

// index.html wins over any link; a tie goes to the page made first; a
// work of one page, it; of none, none.
func TestMainPageRules(t *testing.T) {
	dir, files := pages(t,
		"a.html", `<a href="b.html">b</a>`,
		"index.html", ``,
		"b.html", `<a href="a.html">a</a>`,
	)
	if got := mainPage(files, pagesRead); got != filepath.Join(dir, "index.html") {
		t.Fatalf("index.html first: %q", got)
	}
	dir, files = pages(t,
		"uno.html", `<a href="due.html">2</a>`,
		"due.html", `<a href="uno.html">1</a>`,
	)
	if got := mainPage(files, pagesRead); got != filepath.Join(dir, "uno.html") {
		t.Fatalf("a tie, the first made: %q", got)
	}
	dir, files = pages(t, "style.css", ``, "solo.html", ``)
	if got := mainPage(files, pagesRead); got != filepath.Join(dir, "solo.html") {
		t.Fatalf("the only page: %q", got)
	}
	_, files = pages(t, "1.txt", ``, "2.txt", ``)
	if got := mainPage(files, pagesRead); got != "" {
		t.Fatalf("no page, no main: %q", got)
	}
}

// A link elsewhere is never a page of the work: a site's, one from the
// root, an anchor, a page outside the folder that the work has not.
func TestMainPageLinksElsewhere(t *testing.T) {
	dir, files := pages(t,
		"a.html", `<a href="https://x.it/b.html">b</a>`,
		"b.html", `<a href="/a.html">a</a><a href="//x.it/a.html">a</a><a href="#a">a</a><a href="../a.html">a</a>`,
		"c.html", `<a href="b.html">b</a>`,
	)
	if got := mainPage(files, pagesRead); got != filepath.Join(dir, "b.html") {
		t.Fatalf("main %q", got)
	}
}

// audit 14/12: a page gone from disk (index.html too) is never the main
// page; a «\» in a link is read as «/», as a browser does.
func TestMainPageOnDiskOnly(t *testing.T) {
	dir, files := pages(t,
		"index.html", ``,
		"gone.html", ``,
		"b.html", `<a href=".\c.html">c</a>`,
		"c.html", ``,
	)
	for _, n := range []string{"index.html", "gone.html"} {
		if err := os.Remove(filepath.Join(dir, n)); err != nil {
			t.Fatal(err)
		}
	}
	if got := mainPage(files, pagesRead); got != filepath.Join(dir, "c.html") {
		t.Fatalf("main %q", got)
	}
}

// audit 14/12: a page's links are read once for each state of it, not
// at each list.
func TestLinkCache(t *testing.T) {
	dir, files := pages(t, "a.html", `<a href="b.html">b</a>`)
	path := files[0].Path
	var c linkCache
	at := func() workPage {
		info, err := os.Lstat(path)
		if err != nil {
			t.Fatal(err)
		}
		return workPage{files[0], info}
	}
	p := at()
	if got := c.of(p); len(got) != 1 || got[0] != filepath.Join(dir, "b.html") {
		t.Fatalf("links %v", got)
	}
	c.kept[path] = pageLinksAt{p.info.Size(), p.info.ModTime(), []string{"kept"}}
	if got := c.of(at()); got[0] != "kept" {
		t.Fatalf("read again, unchanged: %v", got)
	}
	if err := os.WriteFile(path, []byte(`<a href="cc.html">c</a>`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := c.of(at()); len(got) != 1 || got[0] != filepath.Join(dir, "cc.html") {
		t.Fatalf("changed, not read again: %v", got)
	}
}

// A link names a page by the file it is on disk: on a disk that takes
// Home.html for home.html (Windows, macOS) it counts, on one that does
// not (Linux) the browser finds nothing and neither does it.
func TestMainPageLinkByDisk(t *testing.T) {
	dir, files := pages(t,
		"a.html", `<a href="b.html">b</a>`,
		"b.html", ``,
		"chi.html", `<a href="HOME.html">home</a>`,
		"menu.html", `<a href="HOME.html">home</a>`,
		"home.html", ``,
	)
	want := filepath.Join(dir, "b.html")
	if _, err := os.Stat(filepath.Join(dir, "HOME.html")); err == nil {
		want = filepath.Join(dir, "home.html") // a disk that ignores case
	}
	if got := mainPage(files, pagesRead); got != want {
		t.Fatalf("main %q, want %q", got, want)
	}
}

// audit 16/12: a work's folders' files are its own too; of its home
// pages (blog/index.html, index.html) the one at its top is its main
// page, whatever the order.
func TestMainPageAtTheTop(t *testing.T) {
	dir, files := pages(t,
		"blog/index.html", ``,
		"docs/api/index.htm", ``,
		"index.html", ``,
		"css/style.css", `body{}`,
	)
	if got := mainPage(files, pagesRead); got != filepath.Join(dir, "index.html") {
		t.Fatalf("main %q", got)
	}
	dir, files = pages(t, "docs/api/index.html", ``, "blog/index.html", ``, "chi.html", ``)
	if got := mainPage(files[:2], pagesRead); got != filepath.Join(dir, "blog", "index.html") {
		t.Fatalf("the shallowest: %q", got)
	}
}
