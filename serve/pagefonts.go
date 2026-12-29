// pagefonts.go: the typefaces of Google Fonts a page asks for
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	_ "embed" // pagefonts.js
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/html"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/fonts"
)

// googleFonts is where the stylesheets of Google Fonts are.
const googleFonts = "fonts.googleapis.com"

// fontsTime is how long a page waits for a stylesheet never asked before:
// past it, it is shown without, and has it the next time.
const fontsTime = 6 * time.Second

// PageFonts answers the pages shown, in Google's place, with the typefaces
// they ask of Google Fonts, kept on this computer: the only thing a page
// reaches. It asks for no session, which a page of no origin has not: it
// is at a path nobody else knows, and gives fonts alone.
type PageFonts struct {
	kept *fonts.Cache
	path string // ends with /
}

// NewPageFonts answers at path, which ends with a /, with the fonts kept.
func NewPageFonts(kept *fonts.Cache, path string) *PageFonts {
	return &PageFonts{kept, path}
}

func (p *PageFonts) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	what, ok := strings.CutPrefix(r.URL.Path, p.path)
	w.Header().Set("Access-Control-Allow-Origin", "*") // as Google's: a page of no origin reads a font only so
	switch {
	case !ok || p.kept == nil || r.Method != http.MethodGet:
		http.NotFound(w, r)
	case strings.HasPrefix(what, googleFonts+"/"):
		p.sheet(w, r, what)
	default:
		family, name, _ := strings.Cut(what, "/")
		fontAt(w, r, p.kept, family, name)
	}
}

// sheet is the stylesheet asked of Google Fonts, its files given here.
func (p *PageFonts) sheet(w http.ResponseWriter, r *http.Request, what string) {
	asked := fonts.AskedIn("https://" + what + "?" + r.URL.RawQuery)
	if len(asked) == 0 {
		http.NotFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), fontsTime)
	defer cancel()
	css, whole := p.kept.Sheet(ctx, asked)
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	if css == "" {
		http.Error(w, "Google Fonts cannot be reached", http.StatusBadGateway)
		return
	}
	if whole {
		h.Set("Cache-Control", "private, max-age=86400")
	}
	h.Set("Content-Type", "text/css; charset=utf-8")
	h.Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write([]byte(strings.ReplaceAll(css, "url("+p.kept.Route+"/", "url("+p.path))) // #nosec G705 -- @font-face alone (fonts.Cache.rewrite)
}

// pageFontsPath is where a server's pages find their typefaces: the same
// as long as its token is, as the app keeps the pages it has shown.
func pageFontsPath(token string) string {
	m := hmac.New(sha256.New, []byte(token))
	_, _ = m.Write([]byte("page fonts"))
	return "/v1/pagefonts/" + hex.EncodeToString(m.Sum(nil)[:16]) + "/"
}

// plainHost is a host as a policy may name it.
var plainHost = regexp.MustCompile(`^[\w.:\[\]-]+$`)

// fontsAt is the address of this server's page fonts, for the page asked
// with r; "" for none.
func (s *Server) fontsAt(r *http.Request) string {
	if s.cfg.Fonts == nil {
		return ""
	}
	return s.pageAddress(r, s.pageFonts.path)
}

// pageAddress is the address of what a page of no origin asked with r
// finds at path; "" for a page not asked from this computer.
func (s *Server) pageAddress(r *http.Request, path string) string {
	if !loopbackHost(r.Host) || !plainHost.MatchString(r.Host) {
		return ""
	}
	scheme := "http://"
	if r.TLS != nil {
		scheme = "https://"
	}
	return scheme + r.Host + path
}

// pagePolicy is the policy of a page whose typefaces are at an address: it
// reaches that, and nothing else.
func pagePolicy(at string) string {
	if at == "" {
		return pageCSP
	}
	return strings.NewReplacer("style-src 'unsafe-inline'", "style-src 'unsafe-inline' "+at, "font-src data:", "font-src data: "+at).Replace(pageCSP)
}

var (
	// fontImport is where a stylesheet imports another, its address in
	// quotes, in url(), or both; and a comment, matched to be passed over.
	fontImport = regexp.MustCompile(`(?is)/\*.*?\*/|@import(?:\s|/\*.*?\*/)*(?:url\(\s*)?["']?(?:https?:)?//fonts\.googleapis\.com/(?:css2?|icon)\?`)
	// googleAt is Google Fonts' part of the address of a stylesheet.
	googleAt = regexp.MustCompile(`(?i)(?:https?:)?//fonts\.googleapis\.com/(css2?\?|icon\?)`)
	// linkAddress is a <link>'s address as it is written, with its quotes;
	// srcdoc, a page within the page.
	linkAddress = regexp.MustCompile(`(?i)[\s"'/]href\s*=\s*("[^"]*"|'[^']*'|[^\s"'>]+)`)
	srcdoc      = regexp.MustCompile(`(?i)[\s"'/]srcdoc\s*=\s*("[^"]*"|'[^']*'|[^\s"'>]+)`)
	// metaContent is what a <meta> says.
	metaContent = regexp.MustCompile(`(?i)[\s"'/]content\s*=\s*("[^"]*"|'[^']*'|[^\s"'>]+)`)
	// inQuotes writes a page in an attribute.
	inQuotes = strings.NewReplacer("&", "&amp;", `"`, "&quot;")
)

// maxSrcdocDepth bounds nested <iframe srcdoc> rewriting in withFonts.
const maxSrcdocDepth = 4

// withFonts is page asking the server at that address for what it asks of
// Google Fonts, in a <link>, an @import or a script; the rest of it as it
// was, to its lines (audit 27/12: a <style> in place of the <link> stopped
// the scripts that look for it).
func withFonts(page []byte, at string) []byte {
	return withFontsDepth(page, at, 0)
}

func withFontsDepth(page []byte, at string, depth int) []byte {
	if at == "" {
		return page
	}
	f := &fontAsker{at: at, depth: depth}
	var out bytes.Buffer
	z := html.NewTokenizer(bytes.NewReader(page))
	for {
		kind := z.Next()
		raw := bytes.Clone(z.Raw())
		if kind == html.ErrorToken {
			out.Write(raw)
			return withFontsJS(out.Bytes(), at, f.scripts)
		}
		out.Write(f.piece(kind, raw, z))
	}
}

// fontAsker goes through a page, for withFonts.
type fontAsker struct {
	at, in  string // in: the element a text is in
	depth   int
	scripts bool // they name Google Fonts
}

// piece is a piece of the page asking at that address.
func (f *fontAsker) piece(kind html.TokenType, raw []byte, z *html.Tokenizer) []byte {
	switch kind {
	case html.StartTagToken, html.SelfClosingTagToken:
		t := z.Token()
		f.in, f.scripts = t.Data, f.scripts || asksInScript(t)
		return fontsOfTag(raw, t, f.at, f.depth)
	case html.TextToken:
		if f.in == "style" {
			return fontImport.ReplaceAllFunc(raw, func(rule []byte) []byte { return fontsHere(rule, f.at) })
		}
		f.scripts = f.scripts || f.in == "script" && bytes.Contains(raw, []byte(googleFonts))
	case html.EndTagToken:
		f.in = ""
	}
	return raw
}

// fontsHere is a text with Google Fonts' addresses at that one.
func fontsHere(text []byte, at string) []byte {
	if bytes.HasPrefix(text, []byte("/*")) {
		return text
	}
	return googleAt.ReplaceAll(text, []byte(strings.ReplaceAll(at, "$", "$$")+googleFonts+"/${1}"))
}

// fontsOfTag is a <link>, or a page within the page, asking at that address.
func fontsOfTag(raw []byte, t html.Token, at string, depth int) []byte {
	switch t.Data {
	case "meta":
		if !slices.ContainsFunc(t.Attr, func(a html.Attribute) bool {
			return a.Key == "http-equiv" && strings.EqualFold(strings.TrimSpace(a.Val), "content-security-policy")
		}) {
			return raw
		}
		return replaced(raw, t.Attr, "content", metaContent, func(written []byte) []byte {
			return []byte(`"` + inQuotes.Replace(allowsFonts(unwritten(string(written)), at)) + `"`)
		})
	case "link":
		return replaced(raw, t.Attr, "href", linkAddress, func(written []byte) []byte { return fontsHere(written, at) })
	case "iframe":
		if depth >= maxSrcdocDepth {
			return raw
		}
		return replaced(raw, t.Attr, "srcdoc", srcdoc, func(written []byte) []byte {
			page := unwritten(string(written))
			if !strings.Contains(page, googleFonts) {
				return written
			}
			return []byte(`"` + inQuotes.Replace(string(withFontsDepth([]byte(page), at, depth+1))) + `"`)
		})
	}
	return raw
}

// allowsFonts is a page's own policy, that address let in where it lets in
// Google Fonts, or any https.
func allowsFonts(policy, at string) string {
	rules := strings.Split(policy, ";")
	for i, rule := range rules {
		f := strings.Fields(strings.ToLower(rule))
		if len(f) > 1 && slices.Contains([]string{"default-src", "style-src", "style-src-elem", "font-src"}, f[0]) &&
			slices.ContainsFunc(f[1:], func(from string) bool { return from == "https:" || strings.Contains(from, "fonts.g") }) {
			rules[i] += " " + at
		}
	}
	return strings.Join(rules, ";")
}

// asksInScript: a script beside the page, already in it as data:, or one
// in an attribute (onclick), names Google Fonts.
func asksInScript(t html.Token) bool {
	for _, a := range t.Attr {
		text := a.Val
		if t.Data == "script" && a.Key == "src" {
			_, in, _ := strings.Cut(a.Val, ";base64,")
			b, _ := base64.StdEncoding.DecodeString(in)
			text = string(b)
		} else if !strings.HasPrefix(a.Key, "on") {
			continue
		}
		if strings.Contains(text, googleFonts) {
			return true
		}
	}
	return false
}

// replaced is a tag with the attribute key, which at finds as it is
// written, become what with makes of it.
func replaced(tag []byte, attrs []html.Attribute, key string, at *regexp.Regexp, with func([]byte) []byte) []byte {
	i := slices.IndexFunc(attrs, func(a html.Attribute) bool { return a.Key == key })
	if i < 0 {
		return tag
	}
	for _, m := range at.FindAllSubmatchIndex(tag, -1) {
		if written := tag[m[2]:m[3]]; unwritten(string(written)) == attrs[i].Val { // or it is in another attribute's text
			return slices.Concat(tag[:m[2]], with(written), tag[m[3]:])
		}
	}
	return tag
}

// unwritten is the value of an attribute as it is written, as the
// tokenizer reads it (its lines ended one way).
func unwritten(s string) string {
	if len(s) > 1 && (s[0] == '"' || s[0] == '\'') {
		s = s[1 : len(s)-1]
	}
	return html.UnescapeString(strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n"))
}

//go:embed pagefonts.js
var pageFontsJS string

// pageHead is what a page has before what is in its head: a script put
// before its <head> would open another, and that one's class be lost.
var pageHead = regexp.MustCompile(`(?is)^\x{feff}?(?:\s|<!--.*?-->|<\?.*?>|<!doctype[^>]*>)*(?:<html(?:\s(?:[^>"']|"[^"]*"|'[^']*')*)?>)?(?:\s|<!--.*?-->)*(?:<head(?:\s(?:[^>"']|"[^"]*"|'[^']*')*)?>)?`)

// withFontsJS is page with what sends to that address what its scripts
// come to ask, when they name Google Fonts (pagefonts.js).
func withFontsJS(page []byte, at string, scripts bool) []byte {
	if !scripts {
		return page
	}
	put := len(pageHead.Find(page))
	line := strings.TrimSpace(strings.ReplaceAll(pageFontsJS, "\n", " ")) // one line: the page's errors keep theirs
	return slices.Concat(page[:put], []byte("<script>("+line+`)("`+at+googleFonts+`/")</script>`), page[put:])
}

// WrongFonts says what is wrong of the typefaces a page names (fonts.Check);
// none of what is not a page.
func (d ToDraw) WrongFonts() []string {
	if d.Kind != artifact.HTML || d.Fonts == nil {
		return nil
	}
	return fonts.Check(string(d.styled()))
}

// styled is the page with its stylesheets alone in it.
func (d ToDraw) styled() []byte {
	return pageStylesAllowed(d.Data, d.Root, pageFolder(d.Root, d.Path), d.may())
}
