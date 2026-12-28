// artifact_assets.go: a page's pictures, styles and scripts, from its own folder
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"io"
	"maps"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/internal/filestamp"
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
// three files showed nothing), with the Google Fonts it asks for at that
// address (27/12). Anything else is as it is.
func (s *Server) withAssets(a artifact.Artifact, data []byte, q url.Values, at string) []byte {
	if a.Kind != artifact.HTML || !q.Has("view") || q.Has("download") {
		return data
	}
	// a page of a work reads the work's files, a page in a folder of it
	// too (blog/index.html's ../css/style.css; 16/12); a page of a set,
	// its own folder's alone (18/12: never a folder above its files, the
	// home it may be)
	root := cmp.Or(s.workDir(context.Background(), a), filepath.Dir(a.Path))
	return append(withFonts(inlineAssets(data, root, pageFolder(root, a.Path)), at), linkTeller...)
}

// pageVersion is the version of a's view, and whether that view may be
// kept (max-age): an HTML page's is its file's and those of every file it
// takes in (inlineAssets: its stylesheets, the files they name, its
// media), each by its stamp: one of them changed, the version changes;
// any other file of the folder changed, it stays (audit 21/12: a whole
// folder's stamps went stale for a picture in a subfolder, and changed
// for any file written beside). workDir is a's work's folder, "" none.
func (s *Server) pageVersion(a artifact.Artifact, workDir string) (string, bool) {
	stamp, kept := s.fileStamp(a, workDir)
	if !kept || a.Kind != artifact.HTML {
		return stamp, kept
	}
	return shortHash(s.pageFonts.path + "\n" + stamp), true // where its typefaces are: elsewhere, it is asked again
}

// fileStamp is pageVersion wherever the view's typefaces are: the same
// from one start of the server to the next.
func (s *Server) fileStamp(a artifact.Artifact, workDir string) (string, bool) {
	base := artifact.VersionOf(a)
	if base == "" {
		return "", false
	}
	if a.Kind != artifact.HTML {
		return base, a.Kind == artifact.Email
	}
	root := cmp.Or(workDir, filepath.Dir(a.Path))
	stamps, ok := s.takes.stamps(a.Path, base, root)
	if !ok {
		return base, false
	}
	h := sha256.New()
	_, _ = io.WriteString(h, base+"\n")
	for _, name := range slices.Sorted(maps.Keys(stamps)) {
		_, _ = io.WriteString(h, name+"\x00"+stamps[name]+"\n")
	}
	return hex.EncodeToString(h.Sum(nil)[:12]), true
}

// maxTakes bounds the pages kept: past it, all go and are read again.
const maxTakes = 4096

// takesCache keeps, by page, the names of the files its view takes in:
// the page read and its references found again only when it, or one of
// its stylesheets, changed; the files' stamps looked at each time (audit
// 21/12: reading every page each time the list was asked took it from 50
// to 420 ms).
type takesCache struct {
	mu     sync.Mutex
	byPage map[string]takes
}

// takes is what a page's view takes in, as it was when read: the page's
// version and folder, and its stylesheets' stamps (theirs name files too).
type takes struct {
	base, root string
	names      []string
	styles     map[string]string
}

// stamps are the stamps of the files the view of the page at page takes
// in, by name; false when it cannot be read.
func (c *takesCache) stamps(page, base, root string) (map[string]string, bool) {
	c.mu.Lock()
	t, ok := c.byPage[page]
	c.mu.Unlock()
	if ok && t.base == base && t.root == root && sameStamps(root, t.styles) {
		return nowStamps(root, t.names), true
	}
	got, ok := c.read(page, base, root)
	return got, ok
}

// read reads the page again, keeps what its view takes in, and gives
// those files' stamps.
func (c *takesCache) read(page, base, root string) (map[string]string, bool) {
	data, ok := readPage(page)
	if !ok {
		return nil, false
	}
	got, ok := takenStamps(data, root, pageFolder(root, page))
	if !ok {
		return nil, false
	}
	t := takes{base: base, root: root, styles: map[string]string{}}
	for name, stamp := range got {
		t.names = append(t.names, name)
		if strings.EqualFold(path.Ext(name), ".css") {
			t.styles[name] = stamp
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.byPage == nil || len(c.byPage) >= maxTakes {
		c.byPage = map[string]takes{}
	}
	c.byPage[page] = t
	return got, true
}

// sameStamps says the files named are as their stamps say.
func sameStamps(root string, stamps map[string]string) bool {
	if len(stamps) == 0 {
		return true
	}
	now := nowStamps(root, slices.Collect(maps.Keys(stamps)))
	return maps.Equal(now, stamps)
}

// nowStamps are the stamps of the files named in root now, a regular
// file's; one gone, or not regular, "".
func nowStamps(root string, names []string) map[string]string {
	out := make(map[string]string, len(names))
	for _, name := range names {
		out[name] = ""
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return out
	}
	defer func() { _ = r.Close() }()
	for _, name := range names {
		if info, err := r.Lstat(name); err == nil && info.Mode().IsRegular() {
			out[name] = filestamp.Of(info)
		}
	}
	return out
}

// readPage is the page at pagePath, a regular file within maxAsset, opened
// through its folder's Root: a symlink or a FIFO (which would block on open)
// is refused.
func readPage(pagePath string) ([]byte, bool) {
	root, err := os.OpenRoot(filepath.Dir(pagePath))
	if err != nil {
		return nil, false
	}
	defer func() { _ = root.Close() }()
	return readIn(root, filepath.Base(pagePath))
}

// takenStamps are the stamps of the files a view of page takes in, by
// name: the same references inlineAssets follows, its media looked at,
// never read; false when the folder cannot be opened.
func takenStamps(page []byte, dir, at string) (map[string]string, bool) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, false
	}
	defer func() { _ = root.Close() }()
	in := &inliner{root: root, made: map[string]string{}, page: at, base: at, stamps: map[string]string{}}
	assetRefs.ReplaceAllFunc(page, in.replace)
	linkedStyles.ReplaceAllFunc(page, in.style)
	return in.stamps, true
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
	return inlineAllowed(page, dir, at, nil)
}

// inlineAllowed is inlineAssets of the files may lets in alone (their
// name in dir), nil all.
func inlineAllowed(page []byte, dir, at string, may func(name string) bool) []byte {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return page
	}
	defer func() { _ = root.Close() }()
	in := &inliner{root: root, made: map[string]string{}, page: at, base: at, may: may}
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
	return pageStylesAllowed(page, dir, at, nil)
}

// pageStylesAllowed is pageStyles of the files may lets in alone, nil all.
func pageStylesAllowed(page []byte, dir, at string, may func(name string) bool) []byte {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return page
	}
	defer func() { _ = root.Close() }()
	in := &inliner{root: root, made: map[string]string{}, page: at, base: at, bare: true, may: may}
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
	// stamps, when set, takes nothing in: each file a view would take is
	// noted by its stamp (pageVersion)
	stamps map[string]string
	may    func(name string) bool // nil: every file of the folder
}

// style is a stylesheet's <link> as a <style> of its file, its own url()
// in it from its folder; any other <link> (an icon), or a file not taken,
// as it was. A "</style" in it cannot close the element early.
func (in *inliner) style(link []byte) []byte {
	name, ok := styleName(link, in.page)
	if !ok {
		return link
	}
	if in.stamps != nil {
		// noted even when missing: its making changes pageVersion
		in.stamp(name)
	}
	css, ok := in.read(name)
	if !ok || in.spent+len(css) > in.bound() {
		return link
	}
	in.spent += len(css)
	in.base = path.Dir(name)
	css = assetRefs.ReplaceAllFunc(css, in.replace)
	in.base = in.page
	if in.stamps != nil {
		return link
	}
	css = closeTag.ReplaceAll(css, []byte(`<\/style`))
	return append(append([]byte("<style>"), css...), "</style>"...)
}

// styleName is the stylesheet of the folder a <link> names, from the
// page's folder at: false for any other <link> (an icon, an address).
func styleName(link []byte, at string) (string, bool) {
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
		return "", false
	}
	name, ok := localName(from(at, href))
	return name, ok && strings.ToLower(path.Ext(name)) == ".css"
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
	if in.stamps != nil {
		in.stamp(name)
		return ""
	}
	data, ok := in.read(name)
	if !ok {
		return ""
	}
	in.made[name] = "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(data)
	return in.made[name]
}

// stamp notes name's stamp, a regular file's, or "" when missing or not
// regular so creating it later invalidates pageVersion.
func (in *inliner) stamp(name string) {
	if info, err := in.root.Lstat(name); err == nil && info.Mode().IsRegular() {
		in.stamps[name] = filestamp.Of(info)
		return
	}
	in.stamps[name] = ""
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
	if in.may != nil && !in.may(name) {
		return nil, false
	}
	return readIn(in.root, name)
}

// readIn is name's bytes in root, a regular file within maxAsset: looked
// at before it is opened (opening a FIFO would wait for a writer
// forever), and the same file once open.
func readIn(root *os.Root, name string) ([]byte, bool) {
	before, err := root.Lstat(name)
	if err != nil || !before.Mode().IsRegular() || before.Size() > maxAsset {
		return nil, false
	}
	f, err := root.Open(name)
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
