// email.go: an email (.eml) shown as the email it is
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package artifact

import (
	"bytes"
	"encoding/base64"
	"html"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/htmlindex"
)

// Bounds of an email read for its page: each part, decoded; the nests of
// multipart in multipart (and of a message forwarded in one); the parts
// in all (a flood of empty ones); each header shown.
const (
	maxEmailPart   = 10 << 20
	maxEmailDepth  = 5
	maxEmailParts  = 256
	maxEmailHeader = 2000
)

// emailImages are the pictures an email shows by cid:: a fixed table, as
// the type goes in a data: URL (11/12: only images, never a page or a
// script under another name).
var emailImages = map[string]bool{
	"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true,
	"image/avif": true, "image/bmp": true, "image/svg+xml": true,
}

// cidRefs are where an email's HTML names one of its parts: cid:, up to
// the quote, bracket or space that ends the address.
var cidRefs = regexp.MustCompile(`(?i)cid:([^"'\s)>]+)`)

// EmailHead is what a reader looks at first: the app shows it over the
// email's page, out of it (11/12: put in the page, the email's own styles
// could cover it).
type EmailHead struct {
	Subject string `json:"subject,omitzero"`
	From    string `json:"from,omitzero"`
	To      string `json:"to,omitzero"`
	Cc      string `json:"cc,omitzero"`
	// Date is when it was sent, RFC 3339: the app writes it in its own
	// language. DateText is the header as written, when it cannot be read.
	Date     string `json:"date,omitzero"`
	DateText string `json:"date_text,omitzero"`
}

// EmailHeaders is a raw email's head, its encoded words decoded; none
// for what is not a message.
func EmailHeaders(raw []byte) EmailHead {
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return EmailHead{}
	}
	h := msg.Header
	head := EmailHead{Subject: decodeHeader(h.Get("Subject")), From: decodeHeader(h.Get("From")),
		To: decodeHeader(h.Get("To")), Cc: decodeHeader(h.Get("Cc"))}
	head.Date, head.DateText = emailDate(h.Get("Date"))
	return head
}

// emailDate is a Date header in RFC 3339, or as written when it cannot be
// read.
func emailDate(v string) (date, text string) {
	if v == "" {
		return "", ""
	}
	if t, err := mail.ParseDate(v); err == nil {
		return t.Format(time.RFC3339), ""
	}
	return "", decodeHeader(v)
}

// EmailPage is the page of a raw email's body (an .eml, RFC 5322 with
// MIME): its HTML, the pictures it names by cid: in it as data: URLs, or
// its text when it has no HTML; a message forwarded in it shows when it
// has no body of its own (11/12: a newsletter made by the agent showed
// "No preview"). It never fails: what is not a message shows as its text.
// The page stays within about max bytes. It is untrusted: the app shows
// it in a sandbox that runs nothing and loads nothing.
func EmailPage(raw []byte, max int) []byte {
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		// an escape is at most five bytes (&amp;): the page within max
		raw = raw[:min(len(raw), max/5)]
		return textDocument(html.EscapeString(strings.ToValidUTF8(string(raw), "�")))
	}
	w := &emailWalker{images: map[string]string{}, budget: &emailBudget{max: max}}
	w.part(textproto.MIMEHeader(msg.Header), msg.Body, 0)
	return w.document()
}

// textDocument is a page of escaped text, as written.
func textDocument(escaped string) []byte {
	return []byte(`<!DOCTYPE html><html><head><meta charset="utf-8"></head><body>` +
		`<pre style="white-space:pre-wrap;font:14px/1.5 system-ui,sans-serif;margin:12px 16px">` + escaped + `</pre></body></html>`)
}

// words decodes RFC 2047 words in any charset the web knows.
var words = mime.WordDecoder{CharsetReader: func(charset string, in io.Reader) (io.Reader, error) {
	enc, err := htmlindex.Get(charset)
	if err != nil {
		return nil, err
	}
	return enc.NewDecoder().Reader(in), nil
}}

// decodeHeader is a header's text: its encoded words decoded (as written
// when one cannot be), valid UTF-8, on one line, within maxEmailHeader.
func decodeHeader(v string) string {
	if d, err := words.DecodeHeader(v); err == nil {
		v = d
	}
	v = strings.Join(strings.Fields(v), " ")
	return strings.ToValidUTF8(v[:min(len(v), maxEmailHeader)], "�")
}

// emailBudget is what reading an email may spend, shared by the messages
// forwarded in it: bytes for the page, parts.
type emailBudget struct {
	max, spent, parts int
}

// take spends n bytes (fewer, for a negative n) if they are left.
func (b *emailBudget) take(n int) bool {
	if b.spent+n > b.max {
		return false
	}
	b.spent += n
	return true
}

// emailWalker reads a message's parts: its first HTML and text bodies, and
// its pictures by Content-ID; inner is what the messages forwarded in it
// hold.
type emailWalker struct {
	html, text       string
	hasHTML, hasText bool
	images           map[string]string // a cid's data: URL, every message's
	budget           *emailBudget
	inner            *emailWalker
}

// part reads one part: a multipart's parts and a message forwarded,
// within maxEmailDepth; a leaf the page shows. A Content-Type that cannot
// be read is text, as RFC 2045 says.
func (w *emailWalker) part(h textproto.MIMEHeader, body io.Reader, depth int) {
	w.budget.parts++
	if w.budget.parts > maxEmailParts {
		return
	}
	ctype, params, err := mime.ParseMediaType(h.Get("Content-Type"))
	if err != nil {
		ctype, params = "text/plain", map[string]string{}
	}
	switch {
	case strings.HasPrefix(ctype, "multipart/"):
		w.multipart(body, params["boundary"], depth+1)
	case ctype == "message/rfc822":
		w.forwarded(body, depth+1)
	case w.wanted(h, ctype):
		w.leaf(h, ctype, params["charset"], w.decoded(h, body))
	}
}

// multipart reads the parts of one multipart. Its parts are read raw:
// their transfer encoding is undone once, here (decoded), whatever it is.
func (w *emailWalker) multipart(body io.Reader, boundary string, depth int) {
	if depth > maxEmailDepth || boundary == "" {
		return
	}
	r := multipart.NewReader(body, boundary)
	for {
		p, err := r.NextRawPart()
		if err != nil {
			return
		}
		w.part(p.Header, p, depth)
	}
}

// forwarded reads a message in this one (one forwarded as an
// attachment): its bodies are inner's, its pictures everyone's.
func (w *emailWalker) forwarded(body io.Reader, depth int) {
	if depth > maxEmailDepth {
		return
	}
	msg, err := mail.ReadMessage(body)
	if err != nil {
		return
	}
	if w.inner == nil {
		w.inner = &emailWalker{images: w.images, budget: w.budget}
	}
	w.inner.part(textproto.MIMEHeader(msg.Header), msg.Body, depth)
}

// wanted says whether the page shows a part, before it is decoded: the
// first HTML and the first text that are not attachments, a picture with
// a Content-ID (11/12: decoding the rest spent the bound for nothing).
func (w *emailWalker) wanted(h textproto.MIMEHeader, ctype string) bool {
	attached := strings.HasPrefix(strings.ToLower(strings.TrimSpace(h.Get("Content-Disposition"))), "attachment")
	switch ctype {
	case "text/html":
		return !attached && !w.hasHTML
	case "text/plain":
		return !attached && !w.hasText
	}
	return emailImages[ctype] && contentID(h.Get("Content-ID")) != ""
}

// decoded is a leaf's bytes, its transfer encoding undone; what decodes
// before a fault is kept (a signature after a base64 body). None past
// maxEmailPart, or past what is left of the budget.
func (w *emailWalker) decoded(h textproto.MIMEHeader, body io.Reader) []byte {
	var r io.Reader = body
	switch strings.ToLower(strings.TrimSpace(h.Get("Content-Transfer-Encoding"))) {
	case "base64":
		r = base64.NewDecoder(base64.StdEncoding, base64Only{body})
	case "quoted-printable":
		r = quotedprintable.NewReader(body)
	}
	limit := min(maxEmailPart, w.budget.max-w.budget.spent)
	data, _ := io.ReadAll(io.LimitReader(r, int64(limit)+1)) // a fault keeps what came before it
	if len(data) > limit || !w.budget.take(len(data)) {
		return nil
	}
	return data
}

// base64Only reads only base64's own bytes: a line break, a space or a
// stray byte in a part (11/12: one failed the whole part) is left out.
type base64Only struct{ r io.Reader }

func (b base64Only) Read(p []byte) (int, error) {
	for {
		n, err := b.r.Read(p)
		k := 0
		for _, c := range p[:n] {
			if isBase64(c) {
				p[k] = c
				k++
			}
		}
		if k > 0 || n == 0 || err != nil {
			return k, err
		}
	}
}

// isBase64 says whether c is of base64's alphabet, or its padding.
func isBase64(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '+' || c == '/' || c == '='
}

// leaf keeps a part decoded: a body in UTF-8 (the text escaped), what it
// grows by spent too; a picture as a data: URL.
func (w *emailWalker) leaf(h textproto.MIMEHeader, ctype, charset string, data []byte) {
	if data == nil {
		return
	}
	switch ctype {
	case "text/html":
		s := toUTF8(data, charset)
		w.html, w.hasHTML = s, w.budget.take(len(s)-len(data))
	case "text/plain":
		s := html.EscapeString(toUTF8(data, charset))
		w.text, w.hasText = s, w.budget.take(len(s)-len(data))
	default:
		w.images[contentID(h.Get("Content-ID"))] = "data:" + ctype + ";base64," + base64.StdEncoding.EncodeToString(data)
	}
}

// contentID is a Content-ID without its angle brackets.
func contentID(v string) string {
	return strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(v), "<"), ">")
}

// document is the page: this message's body, else a forwarded one's;
// of a body, the HTML with its pictures in it, else the text.
func (w *emailWalker) document() []byte {
	for _, m := range []*emailWalker{w, w.inner} {
		switch {
		case m == nil:
		case m.hasHTML:
			return []byte(cidRefs.ReplaceAllStringFunc(m.html, w.image))
		case m.hasText:
			return textDocument(m.text)
		}
	}
	return textDocument("")
}

// image is a cid: reference's picture, as a data: URL; the reference as
// it was when the email has no such picture (it loads nothing: the CSP),
// or when it would take the page past the budget: each time a picture is
// named it goes in again (11/12: one picture named a thousand times would
// make a page of gigabytes).
func (w *emailWalker) image(ref string) string {
	u := w.picture(ref[len("cid:"):])
	if u == "" || !w.budget.take(len(u)) {
		return ref
	}
	return u
}

// picture is the data: URL of the picture id names, as it is or escaped
// in the address; "" for none.
func (w *emailWalker) picture(id string) string {
	if u, ok := w.images[id]; ok {
		return u
	}
	if unescaped, err := url.PathUnescape(id); err == nil {
		return w.images[unescaped]
	}
	return ""
}

// toUTF8 is text in charset as UTF-8: any charset the web knows (latin1
// is windows-1252, as browsers read it); UTF-8, US-ASCII or one unknown
// is taken as UTF-8, any byte that is not replaced.
func toUTF8(data []byte, charset string) string {
	if enc, err := htmlindex.Get(charset); err == nil && charset != "" {
		if out, err := enc.NewDecoder().Bytes(data); err == nil {
			data = out
		}
	}
	if utf8.Valid(data) {
		return string(data)
	}
	return strings.ToValidUTF8(string(data), "�")
}
