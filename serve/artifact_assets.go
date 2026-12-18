// artifact_assets.go: a page's pictures, styles and scripts, from its own folder
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"cmp"
	"context"
	"encoding/base64"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/agilira/ringil-agent-sdk/artifact"
)

// Bounds of the files a page takes in: each file, and what they add to the
// page in all (a file named twice counts twice: the page grows each time).
const (
	maxAsset  = 16 << 20
	maxAssets = 48 << 20
)

// mediaTypes are the files a page takes in, by extension: a fixed table,
// the same on every system (the system's own lacks some on Windows).
var mediaTypes = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp",
	".avif": "image/avif", ".svg": "image/svg+xml", ".ico": "image/x-icon", ".bmp": "image/bmp",
	".mp4": "video/mp4", ".webm": "video/webm", ".mov": "video/quicktime", ".m4v": "video/mp4",
	".mp3": "audio/mpeg", ".wav": "audio/wav", ".ogg": "audio/ogg", ".m4a": "audio/mp4", ".aac": "audio/aac", ".flac": "audio/flac",
	".js": "text/javascript", ".mjs": "text/javascript",
	".woff": "font/woff", ".woff2": "font/woff2", ".ttf": "font/ttf", ".otf": "font/otf",
}

// assetRefs are where a page names a file: an element's src or poster, and
// CSS's url(), in quotes or not. Each part keeps its own quote.
var assetRefs = regexp.MustCompile(`(?i)(\b(?:src|poster)\s*=\s*)(?:(")([^"]*)"|(')([^']*)')|(url\(\s*)(?:(")([^"]*)"|(')([^']*)'|()([^)'"\s]+))(\s*\))`)

// linkedStyles are a page's <link> elements, its stylesheets among them;
// attr one of an element's attributes, in quotes or not.
var (
	linkedStyles = regexp.MustCompile(`(?is)<link\b[^>]*>`)
	attr         = regexp.MustCompile(`(?is)\s(rel|href)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
)

// withAssets is a page (an HTML artifact's ?view) with the images, videos,
// sounds, fonts and scripts it names from its own folder in it, as data:
// URLs, and its stylesheets as <style>: the page loads nothing from
// anywhere (pageCSP), and a page made with its files beside it shows as
// it was made (07/12 its pictures; 13/12 its CSS and script, a page of
// three files showed nothing). Anything else is as it is.
func (s *Server) withAssets(a artifact.Artifact, data []byte, q url.Values) []byte {
	if a.Kind != artifact.HTML || !q.Has("view") || q.Has("download") {
		return data
	}
	// a page of a work reads the work's files, a page in a folder of it
	// too (blog/index.html's ../css/style.css; 16/12); a page of a set,
	// its own folder's alone (18/12: never a folder above its files, the
	// home it may be)
	root := cmp.Or(s.workDir(context.Background(), a), filepath.Dir(a.Path))
	return append(inlineAssets(data, root, pageFolder(root, a.Path)), linkTeller...)
}

// pageFolder is the folder of the page at path, in root, "." for root.
func pageFolder(root, path string) string {
	rel, err := filepath.Rel(root, filepath.Dir(path))
	if err != nil || !filepath.IsLocal(rel) {
		return "."
	}
	return filepath.ToSlash(rel)
}

// linkTeller is put at the end of a page shown: a click on a link to a
// file beside it (no scheme, not from the root, not a place in the page)
// is told to the app, which opens that file, instead of going nowhere in
// a frame of no origin (13/12: a site of pages). It tells the link alone.
const linkTeller = `<script>addEventListener("click",function(e){var a=e.target.closest&&e.target.closest("a[href]");if(!a||e.defaultPrevented)return;var h=a.getAttribute("href");if(!h||/^(?:[a-z][a-z0-9+.-]*:|[\\/]|#)/i.test(h.trim()))return;e.preventDefault();parent.postMessage({ringilLink:h},"*")})</script>`

// inlineAssets puts in page, in the folder at (a name in dir: "." for
// dir itself), the files it names in dir, through a Root: a name that
// leaves dir (.., a link) is not read.
func inlineAssets(page []byte, dir, at string) []byte {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return page
	}
	defer func() { _ = root.Close() }()
	in := &inliner{root: root, made: map[string]string{}, page: at, base: at}
	// the page's own references first: a stylesheet's, put in after, are
	// its own already, from its folder (audit 13/12: read again from the
	// page's, sub/b.css's p.png became the page's p.png)
	page = assetRefs.ReplaceAllFunc(page, in.replace)
	return linkedStyles.ReplaceAllFunc(page, in.style)
}

// pageStyles is page, in the folder at of dir, with the stylesheets it
// names in dir put in it, nothing else read (its pictures, its
// scripts): what its look reads its colours from (14/12: a page whose
// CSS is a file beside it; 16/12: in a folder of its work).
func pageStyles(page []byte, dir, at string) []byte {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return page
	}
	defer func() { _ = root.Close() }()
	in := &inliner{root: root, made: map[string]string{}, page: at, base: at, bare: true}
	return linkedStyles.ReplaceAllFunc(page, in.style)
}

// inliner reads a page's files, each once, within maxAssets in all; base
// is the folder of the stylesheet being read, what its url() start from.
type inliner struct {
	root  *os.Root
	made  map[string]string // a name's data: URL, "" for one not taken
	spent int
	base  string
	page  string // the page's folder in the root, its references' start
	bare  bool   // its stylesheets only, none of its media (pageStyles)
}

// style is a stylesheet's <link> as a <style> of its file, its own url()
// in it from its folder; any other <link> (an icon), or a file not taken,
// as it was. A "</style" in it cannot close the element early.
func (in *inliner) style(link []byte) []byte {
	rel, href := "", ""
	for _, m := range attr.FindAllSubmatch(link, -1) {
		v := string(m[2]) + string(m[3]) + string(m[4])
		if strings.EqualFold(string(m[1]), "rel") {
			rel = v
		} else {
			href = v
		}
	}
	if !slices.Contains(strings.Fields(strings.ToLower(rel)), "stylesheet") {
		return link
	}
	name, ok := localName(from(in.page, href))
	if !ok || strings.ToLower(path.Ext(name)) != ".css" {
		return link
	}
	css, ok := in.read(name)
	if !ok || in.spent+len(css) > in.bound() {
		return link
	}
	in.spent += len(css)
	in.base = path.Dir(name)
	css = assetRefs.ReplaceAllFunc(css, in.replace)
	in.base = in.page
	css = closeTag.ReplaceAll(css, []byte(`<\/style`))
	return append(append([]byte("<style>"), css...), "</style>"...)
}

// bound is what the files may add to a page: a look reads its colours
// from little (maxBareStyles), a page shown takes its media too.
func (in *inliner) bound() int {
	if in.bare {
		return maxBareStyles
	}
	return maxAssets
}

// maxBareStyles bounds the stylesheets a look reads.
const maxBareStyles = 1 << 20

// closeTag is what would end a <style> early.
var closeTag = regexp.MustCompile(`(?i)</style`)

// replace is a reference with its file in it, in the reference's own
// quote (a ' inside an attribute's " stays a ', an unquoted url() stays
// unquoted: a data: URL holds no quote, bracket or space); the reference
// as it was when the file is not taken, or would make the page too big.
func (in *inliner) replace(m []byte) []byte {
	if in.bare {
		return m
	}
	sub := assetRefs.FindSubmatchIndex(m)
	part := func(i int) string {
		if sub[2*i] < 0 {
			return ""
		}
		return string(m[sub[2*i]:sub[2*i+1]])
	}
	before, quote, ref, after := part(1), part(2)+part(4), part(3)+part(5), ""
	if before == "" {
		before, quote, ref, after = part(6), part(7)+part(9)+part(11), part(8)+part(10)+part(12), part(13)
	}
	data := in.dataURL(ref)
	if data == "" || in.spent+len(data) > maxAssets {
		return m
	}
	in.spent += len(data)
	return []byte(before + quote + data + quote + after)
}

// dataURL is ref's file as a data: URL, "" when it is not one of the
// folder's media files.
func (in *inliner) dataURL(ref string) string {
	name, ok := localName(from(in.base, ref))
	if !ok {
		return ""
	}
	if made, seen := in.made[name]; seen {
		return made
	}
	in.made[name] = ""
	kind, ok := mediaTypes[strings.ToLower(path.Ext(name))]
	if !ok {
		return ""
	}
	data, ok := in.read(name)
	if !ok {
		return ""
	}
	in.made[name] = "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(data)
	return in.made[name]
}

// from is ref from the folder base of the root ("" or "." the root): a
// reference from the root itself, or of a scheme, as it was.
func from(base, ref string) string {
	ref = strings.TrimSpace(ref)
	if base == "" || base == "." || strings.HasPrefix(ref, "/") || strings.Contains(ref, ":") {
		return ref
	}
	return base + "/" + ref
}

// read is name's bytes, a regular file within the bound: looked at before
// it is opened (opening a FIFO would wait for a writer forever), and the
// same file once open.
func (in *inliner) read(name string) ([]byte, bool) {
	before, err := in.root.Lstat(name)
	if err != nil || !before.Mode().IsRegular() || before.Size() > maxAsset {
		return nil, false
	}
	f, err := in.root.Open(name)
	if err != nil {
		return nil, false
	}
	defer func() { _ = f.Close() }()
	if now, err := f.Stat(); err != nil || !os.SameFile(before, now) {
		return nil, false
	}
	data, err := io.ReadAll(io.LimitReader(f, maxAsset+1))
	if err != nil || len(data) > maxAsset {
		return nil, false
	}
	return data, true
}

// localName is a page's reference to a file of its folder, as a name in
// it: not an address (a scheme, //, /), nor a place in the page (#).
func localName(ref string) (string, bool) {
	ref = strings.TrimSpace(ref)
	if i := strings.IndexAny(ref, "?#"); i >= 0 {
		ref = ref[:i]
	}
	if ref == "" || strings.HasPrefix(ref, "/") || strings.ContainsAny(ref, `:\`) {
		return "", false
	}
	name, err := url.PathUnescape(ref)
	if err != nil {
		return "", false
	}
	return within(path.Clean(name))
}

// within: a clean name stays in the folder (none above it, none from the
// root, as a %2F decoded would make it).
func within(name string) (string, bool) {
	out := name == "." || name == ".." || strings.HasPrefix(name, "../") || strings.HasPrefix(name, "/")
	return name, !out
}
