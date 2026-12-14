// look.go: what a card shows of a file, read from it
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package artifact

import (
	"bytes"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
)

// Look is what a card draws of a file (14/12, Antonio): a page's colours
// (#rrggbb, "" where the page says none), drawn while the page itself
// loads; a document's heading and first lines; code's first lines.
// Read from the file, never run: nothing of a page is executed.
type Look struct {
	Paper   string   `json:"paper,omitzero"`
	Ink     string   `json:"ink,omitzero"`
	Heading string   `json:"heading,omitzero"`
	Lines   []string `json:"lines,omitempty"`
}

// Empty: the look says nothing (a page with no words nor styles).
func (l Look) Empty() bool {
	return l.Paper == "" && l.Ink == "" && l.Heading == "" && len(l.Lines) == 0
}

// maxLookHead bounds what is read of a file for its look; maxLookLine a
// line's runes; the lines are a few.
const (
	maxLookHead  = 256 << 10
	maxLookLine  = 120
	maxTextLines = 3
	maxCodeLines = 6
)

// Looked: a file of kind has a look (a page, a document, code); a
// picture is drawn as itself.
func Looked(kind string) bool {
	switch kind {
	case HTML, Markdown, Text, Code:
		return true
	}
	return false
}

// LookOf is a's look, read from its file as it is now: none for a kind
// not Looked, or a file gone. styled, when given, puts in a page the
// stylesheets beside it (the host's, as it shows the page: audit 14/12,
// a page whose CSS is a file of its own had no colours).
func LookOf(a Artifact, styled func(page []byte) []byte) (Look, error) {
	if !Looked(a.Kind) {
		return Look{}, nil
	}
	f, size, err := open(a)
	if err != nil {
		return Look{}, err
	}
	defer closeFile(f)
	head := make([]byte, min(size, maxLookHead))
	n, err := io.ReadFull(f, head)
	if err != nil && err != io.ErrUnexpectedEOF {
		return Look{}, err
	}
	head = head[:n]
	if a.Kind == HTML && styled != nil {
		head = styled(head)
	}
	return Glimpse(head, a.Kind), nil
}

// Glimpse is the look of data, a file of kind.
func Glimpse(data []byte, kind string) Look {
	switch kind {
	case HTML:
		return pageLook(data)
	case Markdown:
		return documentLook(data, true)
	case Text:
		return documentLook(data, false)
	case Code:
		return Look{Lines: codeLines(data)}
	}
	return Look{}
}

// short is s on one line, its spaces one, cut at maxLookLine runes.
func short(s string) string {
	s = strings.Join(strings.Fields(strings.ToValidUTF8(s, "")), " ")
	if utf8.RuneCountInString(s) <= maxLookLine {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:maxLookLine-1])) + "…"
}

// mdMarks are a Markdown line's marks at its start: a heading's, a
// list's, a quote's.
var mdMarks = regexp.MustCompile(`^(#{1,6}\s+|[-*+]\s+|\d+[.)]\s+|>\s*)+`)

// documentLook: the first heading (Markdown's "# "), then the first lines
// with words, their marks taken out.
func documentLook(data []byte, markdown bool) Look {
	d := docReader{markdown: markdown}
	for line := range strings.Lines(string(data)) {
		if d.line(strings.TrimSpace(line)) {
			break
		}
	}
	return d.look
}

// docReader reads a document a line at a time.
type docReader struct {
	look     Look
	markdown bool
	fence    bool // in a Markdown code block: no words of the text
	front    int  // its front matter: 0 not yet seen, 1 in it, 2 past
}

// line reads one line; true when the look is whole.
func (d *docReader) line(line string) bool {
	if d.markdown {
		var done bool
		if line, done = d.markdownLine(line); done {
			return false
		}
	}
	if line == "" || d.fence {
		return false
	}
	if line = short(line); line != "" {
		d.look.Lines = append(d.look.Lines, line)
	}
	return len(d.look.Lines) == maxTextLines
}

// markdownLine reads a Markdown line: a fence, the heading (read, done),
// else its text without its marks.
func (d *docReader) markdownLine(line string) (string, bool) {
	if d.frontMatter(line) {
		return "", true
	}
	if setext.MatchString(line) {
		d.underline()
		return "", true
	}
	if strings.HasPrefix(line, "```") {
		d.fence = !d.fence
		return "", true
	}
	if d.fence {
		return "", true // code, never the text's words
	}
	if d.look.Heading == "" && len(d.look.Lines) == 0 && strings.HasPrefix(line, "# ") {
		d.look.Heading = short(line[2:])
		return "", true
	}
	return mdText.Replace(mdMarks.ReplaceAllString(line, "")), false
}

// underline: the line before was a heading, drawn under it (Titolo /
// =====); after other lines, a rule.
func (d *docReader) underline() {
	if d.look.Heading == "" && len(d.look.Lines) == 1 {
		d.look.Heading, d.look.Lines = d.look.Lines[0], nil
	}
}

// setext is a line under a heading (===, ---), or a rule.
var setext = regexp.MustCompile(`^(=+|-+)$`)

// frontMatter: line is of the front matter a document opens with
// (between two ---: audit 14/12, its fields were its first lines).
func (d *docReader) frontMatter(line string) bool {
	switch {
	case d.front == 0 && line == "---" && d.look.Heading == "" && len(d.look.Lines) == 0:
		d.front = 1
		return true
	case d.front == 1:
		if line == "---" {
			d.front = 2
		}
		return true
	case line != "":
		d.front = 2
	}
	return false
}

// mdText takes out Markdown's marks in a line: bold, code.
var mdText = strings.NewReplacer("**", "", "__", "", "`", "")

// codeLines are code's first lines as written, a tab two spaces.
func codeLines(data []byte) []string {
	var out []string
	for line := range strings.Lines(string(data)) {
		line = strings.TrimRight(strings.ReplaceAll(line, "\t", "  "), " \r\n")
		if r := []rune(line); len(r) > maxLookLine {
			line = string(r[:maxLookLine])
		}
		out = append(out, line)
		if len(out) == maxCodeLines {
			break
		}
	}
	return out
}

// pageLook reads a page's colours, its paper and its ink: the app
// draws them while the page itself loads (14/12: its thumbnail is the
// page, run with no script).
func pageLook(data []byte) Look {
	// the tags' hints (bgcolor) lose to the styles, the tags' own style wins
	var hints, css, inline strings.Builder
	z := html.NewTokenizer(bytes.NewReader(data))
	for {
		switch z.Next() {
		case html.ErrorToken:
			var l Look
			l.Paper, l.Ink = pageColours(hints.String() + css.String() + inline.String())
			return l
		case html.StartTagToken, html.SelfClosingTagToken:
			name, attrs := z.TagName()
			tag := string(name)
			if attrs {
				tagColours(z, tag, &hints, &inline)
			}
			if tag == "style" && z.Next() == html.TextToken {
				css.Write(z.Text())
				css.WriteByte('\n')
			}
		}
	}
}

// tagColours reads an element's colours in its tag (an email's page has
// them there): its style as a rule of its own; the body's bgcolor and
// text as its background and its colour.
func tagColours(z *html.Tokenizer, tag string, hints, style *strings.Builder) {
	for {
		key, val, more := z.TagAttr()
		switch k := string(key); {
		case k == "style":
			fmt.Fprintf(style, "%s{%s}\n", tag, val)
		case k == "bgcolor":
			fmt.Fprintf(hints, "%s{background-color:%s}\n", tag, val)
		case k == "text" && tag == "body":
			fmt.Fprintf(hints, "body{color:%s}\n", val)
		}
		if !more {
			return
		}
	}
}
