// office.go: a Word, Excel or PowerPoint file as a page, drawn by the
// library the host keeps (Config.Office, Office Viewer)
//
// The page has no origin and reaches two addresses of this computer
// nobody else knows: the library's files, and the typefaces (PageFonts).
// The file is in it: nothing of a hostile one can go anywhere.
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	_ "embed" // office.js
	"encoding/base64"
	"encoding/hex"
	"html"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/sheet"
)

//go:embed office.js
var officeJS string

// officeScript is this package's own script among the library's files.
const officeScript = "ringil.js"

// officePrintJS draws all the pages of a file for a PDF.
//
//go:embed office_print.js
var officePrintJS string

// ownScripts are this package's own among the library's files.
var ownScripts = map[string]string{officeScript: officeJS, "ringil-print.js": officePrintJS}

// MaxOffice bounds a file shown: it is in the page whole.
const MaxOffice = 64 << 20

// codeTypes are the files of code, the app's and a library's: said here, as
// Windows' registry may give another type, and a browser told not to guess
// (nosniff) then runs none of them.
var codeTypes = map[string]string{
	".mjs": "text/javascript; charset=utf-8", ".js": "text/javascript; charset=utf-8",
	".css": "text/css; charset=utf-8", ".wasm": "application/wasm",
}

// OfficeFiles answers a page of an Office file with the library's files,
// at a path that ends with a /, from the folder dir gives ("" none). As
// PageFonts, it asks for no session, and gives a program anyone may have.
type OfficeFiles struct {
	dir  func() string
	path string
}

// NewOfficeFiles answers at path with the library in dir's folder.
func NewOfficeFiles(dir func() string, path string) *OfficeFiles {
	return &OfficeFiles{dir, path}
}

// folder is where the library is, "" when there is none.
func (o *OfficeFiles) folder() string {
	if o == nil || o.dir == nil {
		return ""
	}
	return o.dir()
}

func (o *OfficeFiles) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name, ok := strings.CutPrefix(r.URL.Path, o.path)
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", "*") // a page of no origin imports only so
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	kind, known := codeTypes[path.Ext(name)]
	if !ok || !known || r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	h.Set("Content-Type", kind)
	if own := ownScripts[name]; own != "" {
		_, _ = w.Write([]byte(own))
		return
	}
	o.file(w, r, name)
}

// file is the library's file name.
func (o *OfficeFiles) file(w http.ResponseWriter, r *http.Request, name string) {
	dir := o.folder()
	if dir == "" {
		http.NotFound(w, r)
		return
	}
	root, err := os.OpenRoot(dir) // nothing outside it, whatever name says
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = root.Close() }()
	f, err := root.Open(filepath.FromSlash(name))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = f.Close() }()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	http.ServeContent(w, r, "", time.Time{}, f)
}

// officePath is where a server's pages find the library, as pageFontsPath.
func officePath(token string) string {
	m := hmac.New(sha256.New, []byte(token))
	_, _ = m.Write([]byte("office viewer"))
	return "/v1/officeviewer/" + hex.EncodeToString(m.Sum(nil)[:16]) + "/"
}

// officeAt is the address of this server's library, for the page asked
// with r; "" when it is not there.
func (s *Server) officeAt(r *http.Request) string {
	if s.office.folder() == "" {
		return ""
	}
	return s.pageAddress(r, s.office.path)
}

// officeFormat is the library's name of a file's format, "" none.
func officeFormat(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".docx", ".docm":
		return "docx"
	case ".xlsx", ".xlsm":
		return "xlsx"
	case ".pptx", ".pptm":
		return "pptx"
	}
	return ""
}

// officeStyle is the page's: no ground of its own, the app's behind it. The
// colors are those of a sheet's letters and numbers (29/12, Antonio's).
const officeStyle = `:root{--ooxml-xlsx-chrome-surface:#f8f8f8;--ooxml-xlsx-chrome-surface-muted:#cfe0f7;--ooxml-xlsx-chrome-selection-background:#cfe0f7;--ooxml-xlsx-chrome-border:#d5d5d5;--ooxml-xlsx-chrome-text:#5f6368}` +
	`html,body{margin:0;height:100%;overflow:hidden;background:transparent}` +
	`#ringil-office{height:100%}.room{position:relative;width:100%;height:100%}.still .room{height:720px}.sheet{display:block;width:100%;height:100%}` +
	`body:has(.still),html:has(.still){height:auto;overflow:visible}#ringil-office.still{height:auto}body:has(.print),html:has(.print),#ringil-office.print{height:auto;overflow:visible}.ringil-sheet{position:relative;overflow:hidden;break-after:page}.ringil-sheet:last-child{break-after:auto}.ringil-sheet>svg{display:block}.still>canvas{display:block;width:100%;height:auto}`

// officePage is the file name, of bytes data, in a page that draws it with
// the library at that address, own first in it. pages, for a picture, is
// how many of its pages to draw one under the other; 0, it is read.
func officePage(name string, data, own []byte, at, fontsAt string, pages int) []byte {
	return officePageWith(context.Background(), name, data, own, at, fontsAt, shownPages(pages))
}

// shownPages says in the page that pages of the file are drawn, 0 none.
func shownPages(pages int) string {
	if pages == 0 {
		return ""
	}
	return ` data-pages="` + strconv.Itoa(pages) + `"`
}

// officePageWith is officePage, how being what the page is told of itself.
func officePageWith(ctx context.Context, name string, data, own []byte, at, fontsAt, how string) []byte {
	if at == "" || len(data) > MaxOffice {
		why := "missing"
		if at != "" {
			why = "large"
		}
		return officeSays(why)
	}
	data = withResults(ctx, name, data)
	var b strings.Builder
	b.Grow(base64.StdEncoding.EncodedLen(len(data)) + len(own) + 2048)
	b.WriteString(`<!doctype html><html><head><meta charset="utf-8">`)
	b.Write(own)
	b.WriteString(`<style>` + officeStyle + `</style></head><body><div id="ringil-office" data-kind="` + officeFormat(name) + `" data-fonts="` + html.EscapeString(fontsAt) + `"` + how + `></div>` +
		`<i id="ringil-hold" hidden></i><script type="text/plain" id="ringil-file">`)
	b.WriteString(base64.StdEncoding.EncodeToString(data))
	b.WriteString(`</script><script type="module" crossorigin src="` + html.EscapeString(at+officeScript) + `"></script></body></html>`)
	return []byte(b.String())
}

// maxResults is how long a workbook waits to be shown for its results.
const maxResults = 4 * time.Second

// withResults is a workbook with the results its formulas lack, for the
// library, which works out none: its totals would be shown empty. The file
// is left as it is.
func withResults(ctx context.Context, name string, data []byte) []byte {
	if !sheet.Is(name) || !sheet.Lacks(data) {
		return data
	}
	ctx, cancel := context.WithTimeout(ctx, maxResults)
	defer cancel()
	if out, _, err := sheet.Calculate(ctx, data, nil); err == nil && out != nil {
		return out
	}
	return data
}

// officeSays is a page that only tells the app why there is no file in it:
// missing, large, gone, failed.
func officeSays(why string) []byte {
	return []byte(`<!doctype html><meta charset="utf-8"><script>parent.postMessage({ringilOffice:{` + why + `:true}},"*")</script>`)
}

// officePolicy lets the page run the library's files alone, and reach
// them and the typefaces. blob: is the library's workers, which it makes
// itself: nothing of the file's is ever a script.
func officePolicy(at, fontsAt, nonce string) string {
	if at == "" {
		return "sandbox allow-scripts; default-src 'none'; script-src 'unsafe-inline'"
	}
	own := ""
	if nonce != "" {
		own = "'nonce-" + nonce + "' "
	}
	return "sandbox allow-scripts; default-src 'none'; form-action 'none'; base-uri 'none'" +
		"; script-src " + own + "blob: " + at + " 'wasm-unsafe-eval'; worker-src blob: " + at +
		"; connect-src blob: data: " + at + " " + fontsAt + "; style-src 'unsafe-inline' " + fontsAt +
		"; img-src blob: data:; media-src blob: data:; font-src blob: data: " + fontsAt
}

// isOffice: a is shown by the library.
func isOffice(a artifact.Artifact) bool { return a.Kind == artifact.Office }

// officeView is the page of the Office file name, of bytes data, for the
// app that asked with r; its policy in h.
func (s *Server) officeView(h http.Header, r *http.Request, name string, data []byte) []byte {
	library, typefaces := s.officeAt(r), s.fontsAt(r)
	policyAt := library
	if len(data) > MaxOffice {
		policyAt = "" // officeSays("large") runs an inline script
	}
	h.Set("Content-Security-Policy", officePolicy(policyAt, typefaces, ""))
	return officePageWith(r.Context(), name, data, nil, library, typefaces, "")
}
