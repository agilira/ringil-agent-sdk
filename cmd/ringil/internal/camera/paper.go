// paper.go: the paper a page asks for, by its @page
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package camera

import (
	"bytes"
	"cmp"
	"encoding/xml"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

// Paper is what a page is printed on, in millimetres. The browsers each mind
// @page their own way, WebKitGTK not at all (1/1/2027): it is read here, for
// all three.
type Paper struct {
	Wide, High               float64
	Top, Right, Bottom, Left float64 // the margins
	// Asked: the page says its size; else it is A4.
	Asked bool
	// More: it says more of some pages (:first, a page of a name, what goes in
	// the margins), which is not done.
	More bool
}

const (
	perInch = 25.4
	// margin is what every side has when the page does not say, as browsers do
	margin = 10
	// minPaper and maxPaper bound a side: a business card's, and a poster's
	minPaper, maxPaper = 20, 2000
	minInside          = 10 // what the margins leave, at least
)

// sheets are the sizes CSS has a name for, upright.
var sheets = map[string][2]float64{
	"a3": {297, 420}, "a4": {210, 297}, "a5": {148, 210}, "b4": {250, 353}, "b5": {176, 250}, "jis-b4": {257, 364}, "jis-b5": {182, 257},
	"letter": {8.5 * perInch, 11 * perInch}, "legal": {8.5 * perInch, 14 * perInch}, "ledger": {11 * perInch, 17 * perInch},
	"a2": {420, 594}, "a1": {594, 841}, "a0": {841, 1189}, "a6": {105, 148}, // not in CSS, but meant all the same
}

// units are the lengths of CSS, in millimetres.
var units = map[string]float64{"mm": 1, "cm": 10, "in": perInch, "pt": perInch / 72, "pc": perInch / 6, "px": perInch / 96, "q": 0.25}

// PaperOf is the paper the page asks for in its <style>: a page to draw has
// those of its files in it (serve.ToDraw).
func PaperOf(page []byte) Paper {
	r := pageRules{said: map[string]said{}}
	z := html.NewTokenizer(bytes.NewReader(page))
	for {
		switch z.Next() {
		case html.ErrorToken:
			return r.paper()
		case html.StartTagToken:
			if t := z.Token(); t.Data == "style" && printed(attribute(t, "media")) && z.Next() == html.TextToken {
				r.within(uncommented(string(z.Raw())), 0)
			}
		}
	}
}

// drawingPaper is the paper an SVG is printed on, all of it, with no margins: as
// large as it says it is, or as its viewBox at 96 dots per inch.
func drawingPaper(drawing []byte) Paper {
	wide, high := drawingSize(drawing)
	if !finite(wide) || !finite(high) || wide <= 0 || high <= 0 {
		wide, high = 300*units["px"], 150*units["px"]
	}
	// a side too short, or too long, and the other with it
	scale := max(1, minPaper/min(wide, high))
	scale *= min(1, maxPaper/(max(wide, high)*scale))
	side := func(v float64) float64 {
		out := v * scale
		if !finite(out) || out < minPaper {
			return minPaper
		}
		if out > maxPaper {
			return maxPaper
		}
		return out
	}
	return Paper{Wide: side(wide), High: side(high), Asked: true}
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// drawingSize is how large an SVG is, in millimetres: 300 pixels by 150 when
// it does not say, as in a browser.
func drawingSize(drawing []byte) (wide, high float64) {
	said := rootOf(drawing)
	wide, high = drawnLength(said["width"]), drawnLength(said["height"])
	across, down := 300*units["px"], 150*units["px"]
	box := strings.FieldsFunc(said["viewBox"], func(r rune) bool { return strings.ContainsRune(", \t\r\n", r) })
	if len(box) != 4 || drawnLength(box[2]) == 0 || drawnLength(box[3]) == 0 {
		return cmp.Or(wide, across), cmp.Or(high, down)
	}
	across, down = drawnLength(box[2]), drawnLength(box[3])
	if wide == 0 && high == 0 {
		return across, down
	}
	if wide == 0 {
		wide = lengthOr(high*across/down, across)
	}
	if high == 0 {
		high = lengthOr(wide*down/across, down)
	}
	return wide, high
}

// lengthOr is v, or unsaid when nothing can be that long.
func lengthOr(v, unsaid float64) float64 {
	if !finite(v) || v <= 0 {
		return unsaid
	}
	return v
}

// rootOf is what the first element of an SVG says of itself.
func rootOf(drawing []byte) map[string]string {
	d := xml.NewDecoder(bytes.NewReader(drawing))
	d.Strict = false
	d.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil } // names and numbers are ASCII
	said := map[string]string{}
	for {
		t, err := d.Token()
		if err != nil {
			return said
		}
		if root, ok := t.(xml.StartElement); ok {
			for _, a := range root.Attr {
				said[a.Name.Local] = a.Value
			}
			return said
		}
	}
}

// drawnLength reads a length of an SVG, where a number alone is pixels; 0 for
// none, or a part of what is around it.
func drawnLength(v string) float64 {
	v = strings.ToLower(strings.TrimSpace(v))
	if n, err := strconv.ParseFloat(v, 64); err == nil {
		v = strconv.FormatFloat(n, 'f', -1, 64) + "px"
	}
	if n, ok := lengthOf(v); ok && n >= 1e-6 {
		return n
	}
	return 0
}

func attribute(t html.Token, name string) string {
	for _, a := range t.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

// printed: a style for media is of print too. What asks for more of it, as its
// width, is taken as it is.
func printed(media string) bool {
	if strings.TrimSpace(media) == "" {
		return true
	}
	return slices.ContainsFunc(strings.Split(strings.ToLower(media), ","), ofPrint)
}

// ofPrint is printed for one of the media there are between commas.
func ofPrint(media string) bool {
	w := strings.Fields(media)
	if len(w) > 0 && w[0] == "only" {
		w = w[1:]
	}
	if len(w) > 1 && w[0] == "not" {
		return w[1] != "print" && w[1] != "all"
	}
	return len(w) > 0 && w[0] != "not" && w[0] != "screen" && w[0] != "speech"
}

// uncommented is css without its comments; what is in quotes stays.
func uncommented(css string) string {
	var out strings.Builder
	for i := 0; i < len(css); {
		end := i + 1
		switch {
		case css[i] == '"' || css[i] == '\'':
			end = quoted(css, i)
		case strings.HasPrefix(css[i:], "/*"):
			n := strings.Index(css[i+2:], "*/")
			if n < 0 {
				return out.String()
			}
			out.WriteByte(' ')
			i += n + 4
			continue
		}
		out.WriteString(css[i:end])
		i = end
	}
	return out.String()
}

// quoted is where what is in the quotes that open at i ends.
func quoted(css string, i int) int {
	for j := i + 1; j < len(css); j++ {
		switch css[j] {
		case '\\':
			j++
		case css[i], '\n':
			return j + 1
		}
	}
	return len(css)
}

// said is what a rule says, and whether over what others do.
type said struct {
	value string
	over  bool
}

// pageRules is what the @page rules of a page say, the last over the others.
type pageRules struct {
	said map[string]said
	more bool
}

// maxNested bounds how deep rules are looked for in one another.
const maxNested = 16

// within takes the @page rules of css, those in an @media of print, @layer and
// @supports too.
func (r *pageRules) within(css string, deep int) {
	for deep < maxNested {
		b, ok := blockOf(css)
		if !ok {
			return
		}
		css = b.rest
		name, of, _ := strings.Cut(strings.TrimSpace(b.head), " ")
		name = strings.ToLower(name)
		if at, plain, found := strings.Cut(name, ":"); found { // @page:first
			name, of = at, ":"+plain+of
		}
		switch name {
		case "@media":
			if printed(of) {
				r.within(b.body, deep+1)
			}
		case "@layer", "@supports":
			r.within(b.body, deep+1)
		case "@page":
			if strings.TrimSpace(of) != "" {
				r.more = true
				continue
			}
			r.declared(b.body)
		}
	}
}

// block is a rule that has a { }: its head, from after the ; that ends what goes
// before it, and what comes after.
type block struct{ before, head, body, rest string }

// blockOf is the first block of css.
func blockOf(css string) (block, bool) {
	start, open := 0, 0
	for ; open < len(css) && css[open] != '{'; open = after(css, open) {
		if css[open] == ';' || css[open] == '}' { // one too many
			start = open + 1
		}
	}
	if open >= len(css) {
		return block{}, false
	}
	end := closed(css, open)
	b := block{before: css[:start], head: css[start:open], body: css[open+1 : end]}
	if end < len(css) {
		b.rest = css[end+1:]
	}
	return b, true
}

// closed is where the { at open is closed: at the end of css, when it is not.
func closed(css string, open int) int {
	for i, deep := open, 0; i < len(css); i = after(css, i) {
		switch css[i] {
		case '{':
			deep++
		case '}':
			deep--
		}
		if deep == 0 {
			return i
		}
	}
	return len(css)
}

// after is what comes after the letter at i, or what is in the quotes there.
func after(css string, i int) int {
	switch css[i] {
	case '"', '\'':
		return quoted(css, i)
	case '\\':
		return i + 2
	}
	return i + 1
}

// declared takes the declarations of an @page.
func (r *pageRules) declared(body string) {
	var plain strings.Builder
	for {
		b, ok := blockOf(body)
		if !ok {
			break
		}
		r.more = true // what goes in a margin: @top-center { }
		plain.WriteString(b.before)
		body = b.rest
	}
	plain.WriteString(body)
	for one := range strings.SplitSeq(plain.String(), ";") {
		name, value, ok := strings.Cut(one, ":")
		if !ok {
			continue
		}
		value, over := strings.ToLower(strings.TrimSpace(value)), false
		if v, found := strings.CutSuffix(value, "important"); found {
			if v, found = strings.CutSuffix(strings.TrimSpace(v), "!"); found {
				value, over = strings.TrimSpace(v), true
			}
		}
		r.take(strings.ToLower(strings.TrimSpace(name)), value, over)
	}
}

var sides = []string{"margin-top", "margin-right", "margin-bottom", "margin-left"}

// take takes a declaration that is understood; a browser too leaves the others.
func (r *pageRules) take(name, value string, over bool) {
	words := strings.Fields(value)
	switch name {
	case "size":
		if _, _, ok := sizeOf(words); ok || value == "auto" {
			r.set(name, value, over)
		}
	case "margin":
		for i, w := range four(words) {
			r.set(sides[i], w, over)
		}
	case "margin-top", "margin-right", "margin-bottom", "margin-left":
		if _, ok := marginOf(value, 0); ok {
			r.set(name, value, over)
		}
	}
}

// four are the margins that one to four words give, nil for none.
func four(words []string) []string {
	if len(words) == 0 || len(words) > 4 || slices.ContainsFunc(words, func(w string) bool { _, ok := marginOf(w, 0); return !ok }) {
		return nil
	}
	out := slices.Clone(words)
	for len(out) < 4 { // the right is the top when unsaid, the bottom the top, the left the right
		out = append(out, out[max(0, len(out)-2)])
	}
	return out
}

func (r *pageRules) set(name, value string, over bool) {
	if over || !r.said[name].over {
		r.said[name] = said{value, over}
	}
}

// paper is what the rules ask for, within what is made.
func (r *pageRules) paper() Paper {
	p := Paper{Wide: 210, High: 297, More: r.more}
	if wide, high, ok := sizeOf(strings.Fields(r.said["size"].value)); ok {
		p.Wide, p.High, p.Asked = min(max(wide, minPaper), maxPaper), min(max(high, minPaper), maxPaper), true
	}
	side := func(name string, of float64) float64 {
		if v, ok := marginOf(r.said[name].value, of); ok {
			return max(0, v)
		}
		return margin
	}
	p.Top, p.Right, p.Bottom, p.Left = side(sides[0], p.High), side(sides[1], p.Wide), side(sides[2], p.High), side(sides[3], p.Wide)
	p.Left, p.Right = fitting(p.Left, p.Right, p.Wide)
	p.Top, p.Bottom = fitting(p.Top, p.Bottom, p.High)
	return p
}

// fitting are two margins that leave something of a side between them.
func fitting(a, b, side float64) (float64, float64) {
	if most := side - minInside; a+b > most {
		return a * most / (a + b), b * most / (a + b)
	}
	return a, b
}

// sizeOf reads the value of size: one or two lengths, or a name, upright or not.
func sizeOf(words []string) (wide, high float64, ok bool) {
	rest := slices.DeleteFunc(slices.Clone(words), func(w string) bool { return w == "portrait" || w == "landscape" })
	turned := len(words) - len(rest)
	if len(words) == 0 || len(rest) > 2 || turned > 1 {
		return 0, 0, false
	}
	if len(rest) == 0 {
		rest = []string{"a4"}
	}
	if size, named := sheets[strings.Join(rest, " ")]; named {
		if slices.Contains(words, "landscape") {
			return size[1], size[0], true
		}
		return size[0], size[1], true
	}
	wide, _ = lengthOf(rest[0])
	high, _ = lengthOf(rest[len(rest)-1])
	return wide, high, min(wide, high) > 0 && turned == 0
}

// marginOf reads a margin, a length or a part of the side it is of.
func marginOf(w string, of float64) (float64, bool) {
	if part, found := strings.CutSuffix(w, "%"); found {
		v, err := strconv.ParseFloat(part, 64)
		if err != nil || !finite(v) || v > 1e6 || v < -1e6 {
			return 0, false
		}
		return v / 100 * of, true
	}
	return lengthOf(w)
}

// lengthOf reads a length, in millimetres; 0 needs no unit.
func lengthOf(w string) (float64, bool) {
	at := strings.LastIndexAny(w, "0123456789.") + 1
	v, err := strconv.ParseFloat(w[:at], 64)
	if err != nil || v != v || v > 1e6 || v < -1e6 {
		return 0, false
	}
	unit, ok := units[w[at:]]
	return v * unit, ok || v == 0 && w[at:] == ""
}
