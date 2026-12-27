// drawn.go: a page as it is drawn to be looked at, outside the app
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"encoding/base64"
	"html"
	"path/filepath"
	"regexp"

	"github.com/agilira/ringil-agent-sdk/artifact"
)

// Drawn is a page to draw: its bytes, everything it needs in them, and
// the Content-Security-Policy it is given with, the app's own for it
// (no origin, nothing from the network).
type Drawn struct {
	Page   []byte
	Policy string
}

// Draws says whether a file of kind is drawn by a browser: a page, an
// SVG, an email.
func Draws(kind string) bool {
	return kind == artifact.HTML || kind == artifact.SVG || kind == artifact.Email
}

// Draw is the file at path, of kind and bytes data, as a page to draw, as
// the app shows it: a page with the files it names in root that may lets
// in, an SVG as wide as the page, an email as it reads. script is run
// first; nonce is its own, where the page may run none.
func Draw(kind, path, root string, data []byte, script, nonce string, may func(string) bool) Drawn {
	own := []byte(`<script nonce="` + html.EscapeString(nonce) + `">` + script + `</script>`)
	withOwn := func(policy string) string {
		return "sandbox allow-scripts; script-src 'nonce-" + nonce + "'" + policy[len("sandbox"):]
	}
	switch kind {
	case artifact.HTML:
		page := inlineAllowed(data, root, pageFolder(root, path), func(name string) bool {
			return may == nil || may(filepath.Join(root, filepath.FromSlash(name)))
		})
		return Drawn{Page: runFirst(page, own), Policy: pageCSP}
	case artifact.Email:
		return Drawn{Page: runFirst(artifact.EmailPage(data, maxEmailPage), own), Policy: withOwn(emailCSP)}
	}
	// put in the page by the script (camera.js), as the XML it has to be
	return Drawn{Policy: withOwn(svgCSP), Page: []byte("<!doctype html>" + string(own) +
		`<style>body{margin:0}</style><body><script type="text/plain" id="ringil-drawing">` + base64.StdEncoding.EncodeToString(data) + `</script>`)}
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
