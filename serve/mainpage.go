// mainpage.go: a work's main page, the one it opens on
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/html"

	"github.com/agilira/ringil-agent-sdk/artifact"
)

// maxPageRead bounds what is read of a page for its links.
const maxPageRead = 2 << 20

// workPage is a work's page on disk, as it is now.
type workPage struct {
	artifact.Artifact
	info fs.FileInfo
}

// linksOf are the files a page's links name (pageLinks), read once for
// each state of the page (linkCache).
type linksOf func(p workPage) []string

// mainPage is a work's main page (14/12, Antonio: a site with no
// index.html opened on any page): its index.html, else the page the most
// of its other pages link to; even, the one the most of them link to
// first (a logo, a «Home» lead a menu), else the one made first; "" for
// a work with no page. A file gone from disk, or not a plain file, is
// never one (audit 14/12: a page deleted was opened).
func mainPage(files []artifact.Artifact, links linksOf) string {
	pages, top := onDisk(files)
	if top != "" {
		return top
	}
	if len(pages) < 2 {
		return firstPath(pages)
	}
	in, lead := linkedFrom(pages, links)
	best := pages[0]
	for _, p := range pages[1:] {
		if before(in, lead, p.Artifact, best.Artifact) {
			best = p
		}
	}
	return best.Path
}

// onDisk are the work's pages on disk (plain files), and its home page
// at its top, "" for none.
func onDisk(files []artifact.Artifact) (pages []workPage, top string) {
	for _, a := range files {
		info, err := os.Lstat(a.Path)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if home(a.Path) && (top == "" || depth(a.Path) < depth(top)) {
			top = a.Path
		}
		if artifact.CategoryOf(a.Kind, a.Path) == artifact.CatWeb {
			pages = append(pages, workPage{a, info})
		}
	}
	return pages, top
}

// depth is how many folders deep path is: of a work's home pages
// (index.html, blog/index.html: 16/12, its folders' files are its too),
// the one at its top is its main page.
func depth(path string) int {
	return strings.Count(filepath.ToSlash(path), "/")
}

// before: page p is a work's main page before b, by in, then lead, then
// the one made first.
func before(in, lead map[string]int, p, b artifact.Artifact) bool {
	if in[p.Path] != in[b.Path] {
		return in[p.Path] > in[b.Path]
	}
	if lead[p.Path] != lead[b.Path] {
		return lead[p.Path] > lead[b.Path]
	}
	return p.Created.Before(b.Created)
}

// firstPath is the only page's path, "" for none.
func firstPath(pages []workPage) string {
	if len(pages) == 0 {
		return ""
	}
	return pages[0].Path
}

// linkedFrom counts, for each page, the other pages that link to it (in)
// and those whose first link to another page is to it (lead).
func linkedFrom(pages []workPage, links linksOf) (in, lead map[string]int) {
	in, lead = map[string]int{}, map[string]int{}
	for _, p := range pages {
		seen := map[string]bool{}
		for _, link := range links(p) {
			to := pageAt(pages, link)
			if to == "" || to == p.Path || seen[to] {
				continue
			}
			if len(seen) == 0 {
				lead[to]++
			}
			seen[to] = true
			in[to]++
		}
	}
	return in, lead
}

// pageAt is the page of pages a link's path names, "" for none: by its
// path, else by the file on disk (a Windows or macOS disk takes Home.html
// for home.html, a Linux one does not: the disk says, not the name).
func pageAt(pages []workPage, link string) string {
	for _, p := range pages {
		if p.Path == link {
			return p.Path
		}
	}
	info, err := os.Stat(link)
	if err != nil {
		return ""
	}
	for _, p := range pages {
		if os.SameFile(info, p.info) {
			return p.Path
		}
	}
	return ""
}

// linkCache keeps each page's links by its state (its size and time):
// works() runs at each list, a run's every write lists (audit 14/12).
type linkCache struct {
	mu   sync.Mutex
	kept map[string]pageLinksAt // by path
}

// pageLinksAt are a page's links when it had that size and time.
type pageLinksAt struct {
	size  int64
	mod   time.Time
	links []string
}

// of are p's links, read when its state is not the one kept.
func (c *linkCache) of(p workPage) []string {
	c.mu.Lock()
	k, ok := c.kept[p.Path]
	c.mu.Unlock()
	if ok && k.size == p.info.Size() && k.mod.Equal(p.info.ModTime()) {
		return k.links
	}
	links := pageLinks(p.Path) // read unlocked: one slow disk holds no other list
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.kept == nil || len(c.kept) >= maxShapes {
		c.kept = make(map[string]pageLinksAt)
	}
	c.kept[p.Path] = pageLinksAt{p.info.Size(), p.info.ModTime(), links}
	return links
}

// pageLinks are the files a page's links name, by their paths, in its
// order; none for a page that cannot be read.
func pageLinks(path string) []string {
	f, err := os.OpenInRoot(filepath.Dir(path), filepath.Base(path))
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	var out []string
	z := html.NewTokenizer(io.LimitReader(f, maxPageRead))
	for {
		switch z.Next() {
		case html.ErrorToken:
			return out
		case html.StartTagToken, html.SelfClosingTagToken:
			if to := linkOf(z, filepath.Dir(path)); to != "" {
				out = append(out, to)
			}
		}
	}
}

// linkOf is the path an <a>'s href names from dir: a file beside it, never
// a site's (a scheme, a host) nor one from the root; "" for none.
func linkOf(z *html.Tokenizer, dir string) string {
	name, attrs := z.TagName()
	if string(name) != "a" || !attrs {
		return ""
	}
	for {
		key, val, more := z.TagAttr()
		if string(key) == "href" {
			return resolveLink(dir, string(val))
		}
		if !more {
			return ""
		}
	}
}

// resolveLink is href's file from dir, "" for one not beside it; a «\»
// read as «/», as a browser does.
func resolveLink(dir, href string) string {
	u, err := url.Parse(strings.ReplaceAll(strings.TrimSpace(href), `\`, "/"))
	if err != nil || u.Scheme != "" || u.Host != "" || u.Path == "" || strings.HasPrefix(u.Path, "/") {
		return ""
	}
	return filepath.Join(dir, filepath.FromSlash(u.Path))
}
