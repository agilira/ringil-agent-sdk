// lookcolour.go: a page's colours, from its styles
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package artifact

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	// cssColour is a colour as written: hex, rgb(), rgba(), or a name of
	// the two a page uses most.
	cssColour = regexp.MustCompile(`(?i)#[0-9a-f]{3,8}\b|rgba?\([^)]*\)|\b(?:white|black)\b`)
	// cssComment, cssStatement (@charset, @import...) and cssURL are what
	// says no colour of the page (audit 14/12: a comment before body{}
	// took its rule, url(white.png) was white).
	cssComment   = regexp.MustCompile(`(?s)/\*.*?\*/`)
	cssStatement = regexp.MustCompile(`@[\w-]+[^;{}]*;`)
	// cssLayer opens a layer: its rules are the page's own, in it.
	cssLayer = regexp.MustCompile(`(?i)@layer\b[^;{}]*\{`)
	cssURL   = regexp.MustCompile(`(?i)url\([^)]*\)`)
)

// maxVarDepth bounds a variable named by another's resolution;
// maxVarValue a value resolved (audit 14/12: a variable named sixteen
// times in itself grew a page of 179 bytes to gigabytes).
const (
	maxVarDepth = 5
	maxVarValue = 1 << 10
)

// pageColours are a page's paper (its body's background, else the
// page's) and ink (its body's text, else the page's): "" where its styles
// say none. Later rules win, as in CSS; the inline styles come last.
func pageColours(css string) (paper, ink string) {
	css = cssBare(css)
	vars := newVars(css)
	var body, page [2]string // paper and ink
	eachRule(css, func(sel, decls string) {
		switch pageSelector(sel) {
		case "body":
			body = pageDecls(decls, vars, body)
		case "page":
			page = pageDecls(decls, vars, page)
		}
	})
	return cmpOr(body[0], page[0]), cmpOr(body[1], page[1])
}

// eachRule calls fn for each innermost selector{decls} rule in css.
func eachRule(css string, fn func(sel, decls string)) {
	for len(css) > 0 {
		close := strings.IndexByte(css, '}')
		if close < 0 {
			return
		}
		if open := strings.LastIndexByte(css[:close], '{'); open >= 0 {
			fn(css[:open], css[open+1:close])
		}
		css = css[close+1:]
	}
}

// cssBare is css without its comments, its statements and its
// conditional groups (@media, @supports: audit 14/12, a dark scheme's
// variables were taken for a light page's).
func cssBare(css string) string {
	if strings.Contains(css, "/*") {
		css = cssComment.ReplaceAllString(css, "")
	}
	if !strings.Contains(css, "@") {
		return css
	}
	css = cssLayer.ReplaceAllString(cssStatement.ReplaceAllString(css, ""), "")
	var out strings.Builder
	depth := 0
	for i := 0; i < len(css); i++ {
		c := css[i]
		if c == '@' && depth == 0 {
			i += groupEnd(css[i:]) - 1
			continue
		}
		switch c {
		case '{':
			depth++
		case '}':
			depth = max(depth-1, 0)
		}
		out.WriteByte(c)
	}
	return out.String()
}

// groupEnd is the length of the group css starts with (an @ rule): to
// the brace that closes its own, or all of css.
func groupEnd(css string) int {
	depth := 0
	for i := 0; i < len(css); i++ {
		switch css[i] {
		case '{':
			depth++
		case '}':
			if depth--; depth == 0 {
				return i + 1
			}
		}
	}
	return len(css)
}

// cssVarsOf are a page's custom properties, each resolved once
// (memo), maxVarDepth deep (a variable's, a fallback's), what var() adds
// at most maxVarValue: a page's variables cost what the page is long.
type cssVarsOf struct {
	raw   map[string]string
	memo  map[string]string
	busy  map[string]bool // being resolved: a loop of them is invalid
	depth int             // variables and fallbacks being resolved
}

func newVars(css string) *cssVarsOf {
	v := &cssVarsOf{raw: map[string]string{}, memo: map[string]string{}, busy: map[string]bool{}}
	eachRule(css, func(_, decls string) {
		for decl := range strings.SplitSeq(decls, ";") {
			name, val, ok := strings.Cut(decl, ":")
			if k, isVar := strings.CutPrefix(strings.TrimSpace(name), "--"); isVar && ok && k != "" {
				v.raw[k] = strings.TrimSpace(val)
			}
		}
	})
	return v
}

// resolve is s with each var(--name, fallback) its value, else its
// fallback, resolved too (audit 14/12: var(--x, var(--y)) stayed white).
// What the variables add to s is bounded too: past maxVarValue, none.
func (v *cssVarsOf) resolve(s string) string {
	if v.depth >= 2*maxVarDepth {
		return ""
	}
	v.depth++
	defer func() { v.depth-- }()
	var out strings.Builder
	grown := 0
	for {
		at := strings.Index(s, "var(")
		end := closing(s, at+3)
		if at < 0 || end < 0 {
			out.WriteString(s)
			return out.String()
		}
		out.WriteString(s[:at])
		name, fallback, _ := strings.Cut(s[at+4:end], ",")
		got := v.value(strings.TrimPrefix(strings.TrimSpace(name), "--"), fallback)
		if grown += len(got); grown > maxVarValue {
			return out.String()
		}
		out.WriteString(got)
		s = s[end+1:]
	}
}

// closing is where the bracket open at s[at] closes; -1 none (or no
// bracket there).
func closing(s string, at int) int {
	if at < 0 || at >= len(s) || s[at] != '(' {
		return -1
	}
	depth := 0
	for i := at; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}

// value is the variable name's value, resolved; its fallback, resolved,
// when it has none, is in a loop, or lies too deep.
func (v *cssVarsOf) value(name, fallback string) string {
	got, ok := v.memo[name]
	if !ok {
		raw, has := v.raw[name]
		if !has || v.busy[name] {
			return v.resolve(fallback)
		}
		v.busy[name] = true
		got = v.resolve(raw)
		delete(v.busy, name)
		if len(got) > maxVarValue {
			got = ""
		}
		v.memo[name] = got
	}
	if strings.TrimSpace(got) == "" {
		return v.resolve(fallback)
	}
	return got
}

// pageDecls reads a page rule's declarations into its paper and ink,
// the later winning: a background's colour is its last layer's (the one
// under the others: audit 14/12, a gradient's first stop was taken).
func pageDecls(decls string, vars *cssVarsOf, was [2]string) [2]string {
	for decl := range strings.SplitSeq(decls, ";") {
		name, value, _ := strings.Cut(decl, ":")
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "background":
			// a shorthand sets it all: no colour in it, none (none, an image)
			was[0] = firstColour(lastLayer(cleanValue(vars, value)))
		case "background-color":
			if c := firstColour(cleanValue(vars, value)); c != "" {
				was[0] = c
			}
		case "color":
			if c := firstColour(cleanValue(vars, value)); c != "" {
				was[1] = c
			}
		}
	}
	return was
}

func cleanValue(vars *cssVarsOf, value string) string {
	return cssURL.ReplaceAllString(vars.resolve(value), "")
}

// lastLayer is a background's last layer: after its last comma out of
// brackets.
func lastLayer(value string) string {
	depth, from := 0, 0
	for i, c := range value {
		switch c {
		case '(':
			depth++
		case ')':
			depth = max(depth-1, 0)
		case ',':
			if depth == 0 {
				from = i + 1
			}
		}
	}
	return value[from:]
}

// pageSelector says whose a rule is: "body", "page" (html, :root), ""
// another element's.
func pageSelector(sel string) string {
	who := ""
	for s := range strings.SplitSeq(sel, ",") {
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "body":
			return "body"
		case "html", ":root":
			who = "page"
		}
	}
	return who
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// firstColour is the first colour in value, as #rrggbb; "" none.
func firstColour(value string) string {
	for _, c := range cssColour.FindAllString(value, -1) {
		if hex, ok := colourHex(c); ok {
			return hex
		}
	}
	return ""
}

// colourHex is a colour as written, as #rrggbb (its alpha left out).
func colourHex(c string) (string, bool) {
	c = strings.ToLower(strings.TrimSpace(c))
	switch {
	case c == "white":
		return "#ffffff", true
	case c == "black":
		return "#000000", true
	case strings.HasPrefix(c, "#"):
		return hexColour(c[1:])
	case strings.HasPrefix(c, "rgb"):
		return rgbColour(c)
	}
	return "", false
}

func hexColour(h string) (string, bool) {
	switch len(h) {
	case 3, 4:
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	case 6, 8:
		h = h[:6]
	default:
		return "", false
	}
	if _, err := strconv.ParseUint(h, 16, 32); err != nil {
		return "", false
	}
	return "#" + h, true
}

// rgbColour reads rgb(17, 24, 39), rgba(...), rgb(17 24 39 / .5).
func rgbColour(c string) (string, bool) {
	open, end := strings.IndexByte(c, '('), strings.IndexByte(c, ')')
	if open < 0 || end < open {
		return "", false
	}
	parts := strings.FieldsFunc(c[open+1:end], func(r rune) bool { return r == ',' || r == ' ' || r == '/' })
	if len(parts) < 3 {
		return "", false
	}
	var v [3]uint8
	for i := range v {
		n, ok := channel(parts[i])
		if !ok {
			return "", false
		}
		v[i] = n
	}
	return fmt.Sprintf("#%02x%02x%02x", v[0], v[1], v[2]), true
}

// channel is one of rgb()'s three, a number or a percentage.
func channel(s string) (uint8, bool) {
	n, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
	if err != nil || n < 0 {
		return 0, false
	}
	if strings.HasSuffix(s, "%") {
		n = n * 255 / 100
	}
	return uint8(min(n, 255)), true
}
