// check.go: what is wrong of the typefaces a page names
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package fonts

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

var (
	// imports are the stylesheets one imports.
	imports = regexp.MustCompile(`(?i)@import\s*(?:url\(\s*)?["']?([^"')\s]+)`)
	// stacks are the typefaces a CSS names: in a font-family:, in a font:
	// after its size, in a variable.
	stacks = regexp.MustCompile(`(?i)(?:^|[\s;{])(?:font-family\s*:|(--[\w-]+)\s*:|font\s*:(?:\([^()]*\)|[^;{}"',()])*?(?:\d(?:px|r?em|%|vw|pt)|\([^()]*\))(?:\s*/\s*[\w.%]+)?\s)\s*([^;{}]+)`)
	// fallback is what is before a variable's own fallback.
	fallback = regexp.MustCompile(`(?i)^var\(\s*--[\w-]+\s*,\s*`)
	ownFaces = regexp.MustCompile(`(?is)@font-face\s*\{[^{}]*\}`)
	ownName  = regexp.MustCompile(`(?i)font-family\s*:\s*["']?([^;"'}]+)`)
	oneStyle = regexp.MustCompile(`^(\d+)(?:\.\.(\d+))?$`)
)

// maxWrong bounds what is said of a page.
const maxWrong = 8

// Check says what is wrong of the Google Fonts in page, its stylesheets in
// it: a family that does not exist, a weight one does not have, a family
// named in the CSS and never asked for. None when all is well. What a
// script does is not judged, nor what the page only shows, a CSS in its
// text or in a comment (audit 27/12).
func Check(page string) []string {
	r := &pageRead{have: map[string]bool{}}
	r.read(page)
	for _, name := range r.named {
		e, ok := lookupAny(name)
		if low := strings.ToLower(name); ok && !r.have[low] && !strings.Contains(r.scripts, low) {
			r.wrong.say(fmt.Sprintf("%s is used and never asked for, so it does not show: add its <link>, or take it away.", e.Family))
		}
	}
	return r.wrong
}

// pageRead is a page read for its typefaces: those it has, those its CSS
// names, what its scripts say (lower case).
type pageRead struct {
	have    map[string]bool
	named   []string
	scripts string
	wrong   wrongs
}

func (r *pageRead) read(page string) {
	z, in := html.NewTokenizer(strings.NewReader(page)), ""
	for {
		switch z.Next() {
		case html.ErrorToken:
			return
		case html.StartTagToken, html.SelfClosingTagToken:
			t := z.Token()
			in = t.Data
			r.tag(t)
		case html.EndTagToken:
			in = ""
		case html.TextToken:
			switch in {
			case "style":
				r.css(string(z.Text()))
			case "script":
				r.scripts += strings.ToLower(string(z.Text()))
			}
		}
	}
}

// tag reads a <link>'s address, and an element's own typefaces.
func (r *pageRead) tag(t html.Token) {
	for _, a := range t.Attr {
		switch {
		case a.Key == "href" && t.Data == "link":
			r.asks(a.Val)
		case a.Key == "class":
			r.named = append(r.named, iconsOf(a.Val)...)
		case a.Key == "style":
			r.css(a.Val)
		case a.Key == "font-family":
			r.css("font-family:" + a.Val)
		}
	}
}

// iconsOf are the icon families an element's classes are of.
func iconsOf(classes string) []string {
	var out []string
	for class := range strings.FieldsSeq(classes) {
		if e, ok := lookupUnlisted(class); ok && e.Kind == kindIcon {
			out = append(out, e.Family)
		}
	}
	return out
}

func (r *pageRead) css(css string) {
	css = comments.ReplaceAllString(css, " ")
	for _, m := range imports.FindAllStringSubmatch(css, -1) {
		r.asks(m[1])
	}
	for _, own := range ownFaces.FindAllString(css, -1) {
		if m := ownName.FindStringSubmatch(own); m != nil {
			r.have[strings.ToLower(strings.TrimSpace(m[1]))] = true
		}
	}
	for _, m := range stacks.FindAllStringSubmatch(ownFaces.ReplaceAllString(css, " "), -1) {
		if name := firstOf(m[2]); name != "" && (m[1] == "" || isStack(m[1], m[2])) {
			r.named = append(r.named, name)
		}
	}
}

// firstOf is the first typeface of a stack.
func firstOf(stack string) string {
	stack = fallback.ReplaceAllString(strings.TrimSpace(stack), "")
	first, _, _ := strings.Cut(stack, ",")
	first, _, _ = strings.Cut(first, "!")
	return strings.Trim(strings.TrimSpace(first), `"')`)
}

// isStack: a variable is of typefaces, by its name or by its value: more
// than one, or in quotes.
func isStack(name, value string) bool {
	return strings.Contains(strings.ToLower(name), "font") || strings.ContainsAny(value, `,"'`)
}

// asks reads an address: of Google Fonts, the families it asks for.
func (r *pageRead) asks(address string) {
	_, rest, ok := strings.Cut(address, "//fonts.googleapis.com/")
	if !ok {
		return
	}
	way, query, _ := strings.Cut(rest, "?")
	for _, one := range requested(query) {
		r.have[strings.ToLower(one.Family)] = true
		if len(r.wrong) < maxWrong {
			r.wrong.say(wrongRequest(one, way))
		}
	}
}

// wrongs is what is wrong, each thing once.
type wrongs []string

func (w *wrongs) say(s string) {
	if s != "" && len(*w) < maxWrong && !slices.Contains(*w, s) {
		*w = append(*w, s)
	}
}

// requested are the families an address's query asks for, as it says them:
// also those that are not there.
func requested(query string) []Asked {
	var out []Asked
	for part := range strings.SplitSeq(query, "&") {
		value, ok := strings.CutPrefix(strings.TrimSpace(part), "family=")
		if !ok {
			continue
		}
		if unescaped, err := url.QueryUnescape(value); err == nil {
			value = unescaped
		}
		for one := range strings.SplitSeq(value, "|") {
			name, how, _ := strings.Cut(one, ":")
			out = append(out, Asked{Family: strings.TrimSpace(name), Styles: how})
		}
	}
	return out
}

func wrongRequest(a Asked, way string) string {
	if e, ok := lookup(a.Family); ok {
		if way != "css2" || a.Styles == "" {
			return "" // the older way gives those it has
		}
		return wrongStyles(e, a.Styles)
	}
	if near := nearestName(a.Family); near != "" {
		return fmt.Sprintf("%q is not among the Google Fonts there are here: did you mean %s?", a.Family, near)
	}
	return fmt.Sprintf("%q is not among the Google Fonts there are here: choose one with pick_fonts.", a.Family)
}

// wrongStyles is what is wrong of the styles asked of a family: for most,
// Google gives nothing at all.
func wrongStyles(e entry, how string) string {
	axes, values, ok := strings.Cut(how, "@")
	if !ok {
		return fmt.Sprintf("%s's weights are written the old way, and Google gives nothing: write %s:wght@400;700, of those it has: %s.", e.Family, strings.ReplaceAll(e.Family, " ", "+"), e.weights())
	}
	tags := strings.Split(axes, ",")
	for _, tag := range tags {
		if tag != "ital" && tag != "wght" && !slices.Contains(e.Axes, tag) {
			return fmt.Sprintf("%s has no axis %s, and Google gives nothing: ask for its weights alone.", e.Family, tag)
		}
	}
	seen := map[string]bool{}
	for one := range strings.SplitSeq(values, ";") {
		if s := e.wrongStyle(tags, one); s != "" {
			return s
		}
		if seen[one] {
			return fmt.Sprintf("%s is asked for %s twice, and Google gives nothing: once is enough.", e.Family, one)
		}
		seen[one] = true
	}
	return ""
}

// wrongStyle is what is wrong of one style, a value for each of tags.
func (e entry) wrongStyle(tags []string, one string) string {
	values := strings.Split(one, ",")
	if len(values) != len(tags) {
		return fmt.Sprintf("%s's styles are written wrong, and Google gives nothing: after %s@ each has %d values, not %q.", e.Family, strings.Join(tags, ","), len(tags), one)
	}
	of := map[string]string{}
	for i, tag := range tags {
		of[tag] = values[i]
	}
	italic, weight := of["ital"] == "1", of["wght"]
	if weight == "" { // not said: the regular, or what is nearest it
		if italic && len(e.Italic) == 0 {
			return e.Family + " has no italic."
		}
		return ""
	}
	if m := oneStyle.FindStringSubmatch(weight); m != nil && e.gives(italic, m[1], m[2]) {
		return ""
	}
	if italic {
		weight = "italic " + weight
	}
	return fmt.Sprintf("%s has no %s: it has %s.", e.Family, weight, e.weights())
}

// gives: the family has the weight from, or all those from it to to.
func (e entry) gives(italic bool, from, to string) bool {
	of := e.Upright
	if italic {
		of = e.Italic
	}
	low, _ := strconv.Atoi(from)
	if len(of) == 0 {
		return false
	}
	if len(e.Axis) == 2 {
		high := low
		if to != "" {
			high, _ = strconv.Atoi(to)
		}
		return e.Axis[0] <= low && low <= high && high <= e.Axis[1]
	}
	return to == "" && slices.Contains(of, low)
}

// weights are those a family has, as they are read.
func (e entry) weights() string {
	say := func(ws []int) string {
		if len(e.Axis) == 2 {
			return fmt.Sprintf("%d..%d", e.Axis[0], e.Axis[1])
		}
		return strings.Join(numbers(ws), ", ")
	}
	switch {
	case len(e.Italic) == 0:
		return say(e.Upright) + ", no italic"
	case len(e.Upright) == 0:
		return "italic " + say(e.Italic) + " alone"
	}
	return say(e.Upright) + ", italic " + say(e.Italic)
}

// lookupAny is the family of that name however its letters are written, as
// CSS reads it.
func lookupAny(name string) (entry, bool) {
	if e, ok := lookup(name); ok {
		return e, true
	}
	e, ok := lookupSlug(slugOf(name))
	return e, ok && strings.EqualFold(e.Family, name)
}

// nearestName is the family whose name is almost that, "" none.
func nearestName(name string) string {
	low := []rune(strings.ToLower(name))
	best, at := "", len(low)/4+1
	for _, e := range entries() {
		if d := distance(low, []rune(strings.ToLower(e.Family)), at); d < at || (d == at && best == "") {
			best, at = e.Family, d
		}
	}
	return best
}

// distance is how many letters change a into b (Levenshtein); past most,
// more than most.
func distance(a, b []rune, most int) int {
	if len(a)-len(b) > most || len(b)-len(a) > most {
		return most + 1
	}
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i, x := range a {
		before := row[0]
		row[0] = i + 1
		for j, y := range b {
			change := before
			if x != y {
				change++
			}
			before = row[j+1]
			row[j+1] = min(change, row[j]+1, row[j+1]+1)
		}
	}
	return row[len(b)]
}
