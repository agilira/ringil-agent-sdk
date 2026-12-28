// drawn_text.go: a document or code as a page, for its card's picture
//
// Only the app draws a document (Lexical, its styles): its own reader,
// built in one file, draws it in the picture's page too, so that a card
// looks as what it opens (28/12).
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"encoding/json"
	"html"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/docstyle"
	"github.com/agilira/ringil-agent-sdk/revision"
)

// maxCardText bounds the text drawn for a card, which shows its top.
// Of a hostile one 32 KiB took 18 seconds (audit 28/12).
const maxCardText = 12 << 10

// Reader is the app's reader (app/src/cardpage.tsx): its script and its
// stylesheet.
type Reader struct{ Script, Style []byte }

// insideScript is what a script in a page may not say, in a text or a
// pattern of its own: the page would not know where it ends.
var insideScript = regexp.MustCompile(`(?i)<(!--|/?script)`)

// reads: a file of kind is drawn by the app's reader.
func reads(kind string) bool {
	return kind == artifact.Markdown || kind == artifact.Code || kind == artifact.Text
}

// read is the file in a page with the app's reader.
func (d ToDraw) read(own []byte) Drawn {
	style := docstyle.Default()
	if d.Kind == artifact.Markdown {
		style = styleAt(d.Path)
	}
	// < is written \u003c: it ends no script
	shown, err := json.Marshal(map[string]any{"kind": d.Kind, "text": cardText(d.Data), "language": d.Language, "style": style})
	if err != nil {
		shown = []byte("{}")
	}
	at := d.FontsAt
	if d.Fonts == nil {
		at = ""
	}
	nonce := `<script nonce="` + html.EscapeString(d.Nonce) + `">`
	var page strings.Builder
	page.WriteString("<!doctype html><html><head><meta charset=utf-8>")
	page.Write(own)
	if at != "" && d.Kind == artifact.Markdown {
		page.Write(withFonts([]byte(typefaces(style.Fonts)), at))
	}
	page.WriteString("<style>")
	page.Write(d.Reader.Style)
	page.WriteString(`</style></head><body><div id="root"></div><script type="application/json" id="ringil-shown">`)
	page.Write(shown)
	page.WriteString("</script>" + nonce)
	page.Write(insideScript.ReplaceAll(d.Reader.Script, []byte(`\x3c$1`)))
	page.WriteString("</script></body></html>")
	policy := strings.Replace(pagePolicy(at), "script-src 'unsafe-inline' data:", "script-src 'nonce-"+d.Nonce+"'", 1)
	return Drawn{Page: []byte(page.String()), Policy: policy}
}

// styleAt is the style of the document at path, the default when it has
// none.
func styleAt(path string) docstyle.Style {
	files, err := revision.Read(path)
	if err != nil {
		return docstyle.Default()
	}
	style, _ := docstyle.Parse([]byte(files[filepath.Base(revision.StyleOf(path))]))
	return style
}

// typefaces asks Google Fonts for each of f, on its own: one it has not
// takes no other away.
func typefaces(f docstyle.Fonts) string {
	names := []string{f.Body, f.Headings, f.Code}
	slices.Sort(names)
	links := ""
	for _, name := range slices.Compact(names) {
		if name != "" && !strings.HasPrefix(name, "Google Sans") { // the app's own, in its stylesheet
			links += `<link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=` + html.EscapeString(url.QueryEscape(name)) + `:ital,wght@0,400;0,600;0,700;1,400;1,700">`
		}
	}
	return links
}

// cardText is the top of data, to the end of a line.
func cardText(data []byte) string {
	if len(data) > maxCardText {
		data = data[:maxCardText]
		if end := strings.LastIndexByte(string(data), '\n'); end > 0 {
			data = data[:end]
		}
	}
	text := strings.TrimPrefix(string(data), "\ufeff")
	if !utf8.ValidString(text) {
		text = strings.ToValidUTF8(text, "\ufffd")
	}
	return text
}
