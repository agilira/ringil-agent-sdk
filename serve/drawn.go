// drawn.go: a page as it is drawn to be looked at, outside the app
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"bytes"
	"context"
	"encoding/base64"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/fonts"
)

// Drawn is a page to draw: its bytes, everything it needs in them, and
// the Content-Security-Policy it is given with, the app's own for it
// (no origin, nothing from the network).
type Drawn struct {
	Page   []byte
	Policy string
}

// Draws says whether a file of kind is drawn by a browser: a page, an
// SVG, an email, an Office file.
func Draws(kind string) bool {
	return kind == artifact.HTML || kind == artifact.SVG || kind == artifact.Email || kind == artifact.Office
}

// ToDraw is a file to draw: at Path, of Kind and bytes Data.
type ToDraw struct {
	Kind, Path string
	Data       []byte
	// Root is the folder whose files a page may name, those May lets in;
	// nil, all.
	Root string
	May  func(string) bool
	// Fonts gives a page the Google Fonts it asks for, by a PageFonts at
	// the address FontsAt, which ends with a /; nil or "", none.
	Fonts   *fonts.Cache
	FontsAt string
	// Reader draws what has no page of its own, a document or code in
	// Language.
	Reader   Reader
	Language string
	// OfficeAt is the address of the library an Office file is drawn with
	// (OfficeFiles), Pages how many of its pages: the first when 0.
	OfficeAt string
	Pages    int
	// Print has all the pages of an Office file, for a PDF.
	Print bool
	// Script is run first; Nonce is its own, where the page may run none.
	Script, Nonce string
}

// may lets in the files of Root, by their name in it, that May does.
func (d ToDraw) may() func(string) bool {
	return func(name string) bool {
		return d.May == nil || d.May(filepath.Join(d.Root, filepath.FromSlash(name)))
	}
}

// Draw is the file as a page to draw, as the app shows it: a page with the
// files and the typefaces it names, an SVG as wide as the page, an email
// as it reads.
func (d ToDraw) Draw() Drawn {
	root, nonce := d.Root, d.Nonce
	own := []byte(`<script nonce="` + html.EscapeString(nonce) + `">` + d.Script + `</script>`)
	withOwn := func(policy string) string {
		return "sandbox allow-scripts; script-src 'nonce-" + nonce + "'" + policy[len("sandbox"):]
	}
	switch d.Kind {
	case artifact.HTML:
		page := inlineAllowed(d.Data, root, pageFolder(root, d.Path), d.may())
		at := d.FontsAt
		if d.Fonts == nil {
			at = ""
		}
		return Drawn{Page: runFirst(outspoken(withFonts(page, at)), own), Policy: pagePolicy(at)}
	case artifact.Email:
		return Drawn{Page: runFirst(artifact.EmailPage(d.Data, maxEmailPage), own), Policy: withOwn(emailCSP)}
	case artifact.Markdown, artifact.Code, artifact.Text:
		return d.read(own)
	case artifact.Office:
		at := d.FontsAt
		if d.Fonts == nil {
			at = ""
		}
		how := shownPages(max(1, d.Pages))
		if d.Print {
			how = printedPage(d.Path, d.Data)
		}
		return Drawn{Page: officePageWith(context.Background(), d.Path, d.Data, own, d.OfficeAt, at, how), Policy: officePolicy(d.OfficeAt, at, nonce)}
	}
	// put in the page by the script (camera.js), as the XML it has to be
	return Drawn{Policy: withOwn(svgCSP), Page: []byte("<!doctype html>" + string(own) +
		`<style>body{margin:0}</style><body><script type="text/plain" id="ringil-drawing">` + base64.StdEncoding.EncodeToString(d.Data) + `</script>`)}
}

// scriptKinds are the types of the scripts a browser runs.
var scriptKinds = map[string]bool{"": true, "module": true, "text/javascript": true, "application/javascript": true, "text/ecmascript": true, "application/ecmascript": true, "application/x-javascript": true}

// outspoken is page with its scripts given as addresses of their own
// text, at the same place and run at the same time: of a script written in
// a page of no origin WebKit says only that there was an error, not which.
// The text stays where it was too, not run, for a script that reads it.
// Each begins after as many lines as it has before it in the page, so its
// errors say the page's own line.
func outspoken(page []byte) []byte {
	var out bytes.Buffer
	z, lines := html.NewTokenizer(bytes.NewReader(page)), 0
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			out.Write(z.Raw())
			return out.Bytes()
		}
		tag := bytes.Clone(z.Raw())
		lines += bytes.Count(tag, []byte("\n"))
		if kind != html.StartTagToken {
			out.Write(tag)
			continue
		}
		t := z.Token()
		if t.Data != "script" || !ownScript(t.Attr) {
			out.Write(tag)
			continue
		}
		if kind = z.Next(); kind == html.TextToken {
			tag = []byte(apart(t.Attr, lines, z.Raw()))
		}
		text := z.Raw() // or, of an empty one, its end
		out.Write(tag)
		out.Write(text)
		lines += bytes.Count(text, []byte("\n"))
	}
}

// ownScript: a script with these attributes is run, from its own text.
func ownScript(attrs []html.Attribute) bool {
	for _, a := range attrs {
		if a.Key == "src" || a.Key == "type" && !scriptKinds[strings.ToLower(strings.TrimSpace(a.Val))] {
			return false
		}
	}
	return true
}

// apart is the tag of the script text, lines down its page, given by
// address: defer and async, which say nothing of a script written in the
// page unless it is a module, would then move it.
func apart(attrs []html.Attribute, lines int, text []byte) string {
	module := slices.ContainsFunc(attrs, func(a html.Attribute) bool {
		return a.Key == "type" && strings.EqualFold(strings.TrimSpace(a.Val), "module")
	})
	script := append(bytes.Repeat([]byte("\n"), lines), text...)
	t := html.Token{Type: html.StartTagToken, Data: "script", Attr: []html.Attribute{{Key: "src", Val: "data:text/javascript;charset=utf-8;base64," + base64.StdEncoding.EncodeToString(script)}}}
	for _, a := range attrs {
		if module || a.Key != "defer" && a.Key != "async" {
			t.Attr = append(t.Attr, a)
		}
	}
	return t.String()
}

// doctype is a page's, with what may come before it.
var doctype = regexp.MustCompile(`(?is)^\x{feff}?\s*(?:(?:<!--.*?-->|<\?.*?>)\s*)*<!doctype[^>]*>`)

// runFirst is page with what put before all of its own, after its doctype:
// without it, or with something before it, a page is drawn another way.
func runFirst(page, what []byte) []byte {
	at := len(doctype.Find(page))
	out := make([]byte, 0, len(page)+len(what))
	return append(append(append(out, page[:at]...), what...), page[at:]...)
}
