// style.go: a document's layout, beside its text
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package docstyle is the layout of a document: its page, fonts, colours,
// header and footer, tables, background and watermark, kept in the
// .style.json beside the markdown (Documenti, PIANO §3). The text is
// never copied to lay it out: the agent writes this, the app and the
// exports read it, and every value has bounds kept in code, so that a
// style can never make a document unreadable or unprintable, whoever
// wrote it.
package docstyle

import (
	"bytes"
	"cmp"
	"encoding/json"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/agilira/ringil-agent-sdk/internal/schema"
)

// Style is a document's layout. Every field may be left out: it is then
// the default's (Default).
type Style struct {
	Page       Page       `json:"page,omitzero" desc:"The page: size, orientation, margins."`
	Fonts      Fonts      `json:"fonts,omitzero" desc:"The typefaces and the body text's size."`
	Colors     Colors     `json:"colors,omitzero" desc:"The palette, as #rrggbb."`
	Header     Header     `json:"header,omitzero" desc:"The header of every page."`
	Footer     Footer     `json:"footer,omitzero" desc:"The footer of every page."`
	Headings   Headings   `json:"headings,omitzero" desc:"How section titles look."`
	Tables     Tables     `json:"tables,omitzero" desc:"How tables look."`
	Background Background `json:"background,omitzero" desc:"What is behind the text on every page."`
	Watermark  Watermark  `json:"watermark,omitzero" desc:"A faint mark across every page, such as DRAFT."`
}

// Page is the sheet.
type Page struct {
	Size        string  `json:"size,omitzero" enum:"A4,Letter,A5" desc:"A4 by default; Letter for the United States; A5 for menus and booklets."`
	Orientation string  `json:"orientation,omitzero" enum:"portrait,landscape" desc:"Landscape for wide tables."`
	Margins     Margins `json:"margins,omitzero" desc:"Margins in millimetres."`
}

// Margins are in millimetres.
type Margins struct {
	Top    float64 `json:"top,omitzero" min:"8" max:"50"`
	Right  float64 `json:"right,omitzero" min:"8" max:"50"`
	Bottom float64 `json:"bottom,omitzero" min:"8" max:"50"`
	Left   float64 `json:"left,omitzero" min:"8" max:"50"`
}

// Fonts are the typefaces: Ringil's own (DefaultTypeface, CodeTypeface),
// carried everywhere, any of Google Fonts' (fetched and kept on the
// computer, 18/12) or any installed on it; one missing where the
// document is opened falls back to a close one, as in Word and Google
// Docs, and the exports embed it when its licence lets them. The main
// title's size sets the other titles' (Headings), in proportion; without
// one, the titles and code follow the body's size.
type Fonts struct {
	Body        string  `json:"body,omitzero" max:"64" desc:"The body text's typeface: a family of Google Fonts or one installed on this computer."`
	Headings    string  `json:"headings,omitzero" max:"64" desc:"The titles' typeface: a family of Google Fonts or one installed on this computer."`
	Code        string  `json:"code,omitzero" max:"64" desc:"Code's typeface, monospaced: a family of Google Fonts or one installed on this computer."`
	Size        float64 `json:"size,omitzero" min:"8" max:"24" desc:"The body text's size in points."`
	HeadingSize float64 `json:"heading_size,omitzero" min:"12" max:"48" desc:"The main title's size in points; the other titles follow in proportion (80%, 70%), never under the body's. Without it, 5/3 of the body's."`
	CodeSize    float64 `json:"code_size,omitzero" min:"8" max:"18" desc:"Code's size in points. Without it, 7/8 of the body's."`
	LineHeight  float64 `json:"line_height,omitzero" min:"1" max:"2" desc:"The space between lines, as a multiple of the size: 1 single, 1.15, 1.5, 2 double."`
	Paragraphs  string  `json:"paragraphs,omitzero" enum:"after,before,both,none" desc:"Where a paragraph has its space, three quarters of a line: after it by default, before it, both or none."`
}

// Colors are #rrggbb.
type Colors struct {
	Text   string `json:"text,omitzero" desc:"The body text."`
	Muted  string `json:"muted,omitzero" desc:"Secondary text: captions, dates, notes."`
	Accent string `json:"accent,omitzero" desc:"The brand colour: titles, rules, highlights."`
	Page   string `json:"page,omitzero" desc:"The paper."`
}

// Header is the top of every page.
type Header struct {
	Show      bool   `json:"show,omitzero"`
	Logo      string `json:"logo,omitzero" max:"512" desc:"An image beside the document, by its path from the document's folder."`
	Text      string `json:"text,omitzero" max:"120" desc:"A line of text, such as the company's name."`
	Band      string `json:"band,omitzero" desc:"A band of colour across the top, #rrggbb; empty for none."`
	TextColor string `json:"text_color,omitzero" desc:"The header's text colour, #rrggbb; empty, the body text's."`
}

// Footer is the bottom of every page.
type Footer struct {
	Show        bool   `json:"show,omitzero"`
	Text        string `json:"text,omitzero" max:"120"`
	PageNumbers bool   `json:"page_numbers,omitzero" desc:"Page x of y."`
}

// Headings are the section titles.
type Headings struct {
	Color string `json:"color,omitzero" desc:"#rrggbb; empty, the accent."`
	Rule  bool   `json:"rule,omitzero" desc:"A thin line under each main title."`
}

// Tables are the tables' look.
type Tables struct {
	HeaderFill string `json:"header_fill,omitzero" desc:"The header row's colour, #rrggbb."`
	HeaderText string `json:"header_text,omitzero" desc:"The header row's text, #rrggbb."`
	Zebra      bool   `json:"zebra,omitzero" desc:"Rows of alternate shades."`
	Borders    string `json:"borders,omitzero" enum:"none,rows,all"`
}

// Background is behind the text.
type Background struct {
	Image   string  `json:"image,omitzero" max:"512" desc:"A full-page image beside the document, by its path from the document's folder."`
	Opacity float64 `json:"opacity,omitzero" min:"0.05" max:"1"`
}

// Watermark is a faint mark across every page.
type Watermark struct {
	Text    string  `json:"text,omitzero" max:"40" desc:"Such as DRAFT or CONFIDENTIAL."`
	Image   string  `json:"image,omitzero" max:"512" desc:"An image, by its path from the document's folder, in place of text."`
	Opacity float64 `json:"opacity,omitzero" min:"0.03" max:"0.25" desc:"Faint: 0.06 to 0.12 reads well."`
	Angle   float64 `json:"angle,omitzero" min:"-90" max:"90" desc:"Degrees; -45 runs from bottom left to top right."`
}

// DefaultTypeface is the typeface Ringil carries (the app's own, SIL OFL:
// embedded in every export): a document starts with it.
const DefaultTypeface = "Google Sans"

// CodeTypeface is the monospaced typeface Ringil carries, Google Sans's
// own (SIL OFL): code starts with it.
const CodeTypeface = "Google Sans Code"

// Default is the layout of a document with no style: an A4, readable.
func Default() Style {
	return Style{
		Page:     Page{Size: "A4", Orientation: "portrait", Margins: Margins{Top: 20, Right: 20, Bottom: 20, Left: 20}},
		Fonts:    Fonts{Body: DefaultTypeface, Headings: DefaultTypeface, Code: CodeTypeface, Size: 12, LineHeight: 1.5},
		Colors:   Colors{Text: "#1f2937", Muted: "#4b5563", Accent: "#3e5f8a", Page: "#ffffff"},
		Footer:   Footer{Show: true, PageNumbers: true},
		Headings: Headings{Rule: false},
		Tables:   Tables{HeaderFill: "#3e5f8a", HeaderText: "#ffffff", Borders: "rows"},
		Watermark: Watermark{
			Opacity: 0.08, Angle: -45,
		},
		Background: Background{Opacity: 1},
	}
}

// Problem is a value refused: where (page.size), and why.
type Problem struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

func (p Problem) String() string { return p.Path + ": " + p.Message }

var (
	nodeOnce sync.Once
	node     *schema.Node
	nodeErr  error
)

func styleNode() (*schema.Node, error) {
	nodeOnce.Do(func() { node, nodeErr = schema.For(reflect.TypeFor[Style]()) })
	return node, nodeErr
}

// Schema is the style's JSON Schema, with its bounds, for the agent's
// tool.
func Schema() (json.RawMessage, error) {
	n, err := styleNode()
	if err != nil {
		return nil, err
	}
	return n.JSON()
}

// Parse reads a style: what it leaves out is the default's. A style with
// problems is the default, with the problems.
func Parse(data []byte) (Style, []Problem) {
	n, err := styleNode()
	if err != nil {
		return Default(), []Problem{{"style", err.Error()}}
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return Default(), nil
	}
	ps, canonical := validate(n, data)
	s := Default()
	if canonical == nil {
		canonical = data // its other problems are said too, all at once
	}
	if err := json.Unmarshal(canonical, &s); err != nil && len(ps) == 0 {
		return Default(), []Problem{{"style", "not a style"}}
	}
	for _, p := range s.Check() {
		if !slices.ContainsFunc(ps, func(q Problem) bool { return q.Path == p.Path }) {
			ps = append(ps, p)
		}
	}
	if len(ps) > 0 {
		return Default(), ps
	}
	return s, nil
}

// validate is data's problems against the schema, and its fields not
// in it; canonical nil when there are some.
func validate(n *schema.Node, data []byte) ([]Problem, []byte) {
	ps := unknown(data)
	canonical, _, found := n.Validate(data)
	for _, p := range found {
		ps = append(ps, Problem{strings.TrimPrefix(strings.TrimPrefix(p.Path, "arguments"), "."), p.Message})
	}
	return ps, canonical
}

// unknown names the fields the style does not have: a typo is said, never
// dropped in silence.
func unknown(data []byte) []Problem {
	var v map[string]any
	if json.Unmarshal(data, &v) != nil {
		return nil // Validate says it
	}
	var ps []Problem
	walkUnknown(reflect.TypeFor[Style](), v, "", &ps)
	return ps
}

func walkUnknown(t reflect.Type, v map[string]any, at string, ps *[]Problem) {
	fields := map[string]reflect.Type{}
	for f := range t.Fields() {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		fields[name] = f.Type
	}
	for key, val := range v {
		ft, ok := fields[key]
		switch {
		case !ok:
			*ps = append(*ps, Problem{join(at, key), "a style has no such setting"})
		case ft.Kind() == reflect.Struct:
			if inner, ok := val.(map[string]any); ok {
				walkUnknown(ft, inner, join(at, key), ps)
			}
		}
	}
}

func join(at, key string) string {
	if at == "" {
		return key
	}
	return at + "." + key
}

var hex = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Check is what the schema cannot say: colours, fonts, contrast, room to
// write, paths inside the document's folder.
func (s Style) Check() []Problem {
	var ps []Problem
	ps = append(ps, s.checkColors()...)
	ps = append(ps, s.checkContrast()...)
	ps = append(ps, s.checkFonts()...)
	ps = append(ps, s.checkPaths()...)
	return append(ps, s.checkRoom()...)
}

func (s Style) checkColors() []Problem {
	var ps []Problem
	for at, c := range map[string]string{
		"colors.text": s.Colors.Text, "colors.muted": s.Colors.Muted, "colors.accent": s.Colors.Accent, "colors.page": s.Colors.Page,
		"header.band": s.Header.Band, "header.text_color": s.Header.TextColor, "headings.color": s.Headings.Color,
		"tables.header_fill": s.Tables.HeaderFill, "tables.header_text": s.Tables.HeaderText,
	} {
		optional := at == "header.band" || at == "header.text_color" || at == "headings.color"
		if !(optional && c == "") && !hex.MatchString(c) {
			ps = append(ps, Problem{at, "a colour is #rrggbb"})
		}
	}
	return ps
}

// minContrast is WCAG AA for text; minLarge for titles.
const (
	minContrast = 4.5
	minLarge    = 3
)

func (s Style) checkContrast() []Problem {
	if len(s.checkColors()) > 0 {
		return nil // said already
	}
	var ps []Problem
	pairs := []struct {
		at, fg, bg string
		min        float64
	}{
		{"colors.text", s.Colors.Text, s.Colors.Page, minContrast},
		{"colors.muted", s.Colors.Muted, s.Colors.Page, minContrast},
		{"headings.color", cmp.Or(s.Headings.Color, s.Colors.Accent), s.Colors.Page, minLarge},
		{"tables.header_text", s.Tables.HeaderText, s.Tables.HeaderFill, minContrast},
		{"colors.accent", s.Colors.Accent, s.Colors.Page, minLarge}, // rules, highlights, links
	}
	if s.Header.Band != "" { // the header's text is on the band
		fg, at := s.Colors.Text, "header.band"
		if s.Header.TextColor != "" {
			fg, at = s.Header.TextColor, "header.text_color"
		}
		pairs = append(pairs, struct {
			at, fg, bg string
			min        float64
		}{at, fg, s.Header.Band, minContrast})
	} else if s.Header.TextColor != "" {
		pairs = append(pairs, struct {
			at, fg, bg string
			min        float64
		}{"header.text_color", s.Header.TextColor, s.Colors.Page, minContrast})
	}
	for _, p := range pairs {
		if r := contrast(p.fg, p.bg); r < p.min {
			ps = append(ps, Problem{p.at, "too faint to read on its background (contrast " + ratio(r) + ", at least " + ratio(p.min) + ")"})
		}
	}
	return ps
}

// family is a typeface's family name as the system's picker gives it.
var family = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{M}\p{N} ._'&+-]{0,63}$`)

// IsFamily: name may be a style's typeface (the computer's pickers list
// only those: fonts/system.go).
func IsFamily(name string) bool { return family.MatchString(name) }

func (s Style) checkFonts() []Problem {
	var ps []Problem
	for at, f := range map[string]string{"fonts.body": s.Fonts.Body, "fonts.headings": s.Fonts.Headings, "fonts.code": s.Fonts.Code} {
		if !family.MatchString(f) {
			ps = append(ps, Problem{at, "a typeface's family name, such as " + DefaultTypeface})
		}
	}
	return ps
}

func (s Style) checkPaths() []Problem {
	var ps []Problem
	for at, p := range map[string]string{"header.logo": s.Header.Logo, "background.image": s.Background.Image, "watermark.image": s.Watermark.Image} {
		if p != "" && !inside(p) {
			ps = append(ps, Problem{at, "an image in the document's folder, by its path from there"})
		}
	}
	return ps
}

// inside: a path from the document's folder that stays in it, through
// no hidden name (.git), no hidden character and nothing a URL reads
// otherwise (? #). It is the path as
// written: whoever opens the image opens it in the document's folder
// (os.Root), so that a link there leads nowhere outside.
func inside(p string) bool {
	if strings.ContainsAny(p, "\\:%?#") || path.IsAbs(p) || strings.ContainsFunc(p, hidden) {
		return false
	}
	if path.Clean(p) != p {
		return false
	}
	for part := range strings.SplitSeq(p, "/") {
		if strings.HasPrefix(part, ".") || strings.TrimSpace(part) != part {
			return false
		}
	}
	return true
}

// hidden: a character that changes how a name reads without being seen
// (a control, a direction mark such as U+202E).
func hidden(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }

// minColumn is the narrowest text a page may leave, in millimetres.
const minColumn = 90

func (s Style) checkRoom() []Problem {
	w, h := s.Page.SizeMM()
	m := s.Page.Margins
	if w-m.Left-m.Right < minColumn || h-m.Top-m.Bottom < minColumn {
		return []Problem{{"page.margins", "the margins leave too little room to write"}}
	}
	return nil
}

// SizeMM is the page's width and height in millimetres, as it is turned.
func (p Page) SizeMM() (w, h float64) {
	switch p.Size {
	case "Letter":
		w, h = 215.9, 279.4
	case "A5":
		w, h = 148, 210
	default:
		w, h = 210, 297
	}
	if p.Orientation == "landscape" {
		w, h = h, w
	}
	return w, h
}
