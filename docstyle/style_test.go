package docstyle

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func problems(t *testing.T, data string) []Problem {
	t.Helper()
	_, ps := Parse([]byte(data))
	return ps
}

func mentions(ps []Problem, path string) bool {
	for _, p := range ps {
		if p.Path == path {
			return true
		}
	}
	return false
}

// No style, or an empty one, is the default: A4 portrait, readable.
func TestTheDefaultIsAReadableA4(t *testing.T) {
	for _, data := range []string{"", "{}"} {
		s, ps := Parse([]byte(data))
		if len(ps) > 0 {
			t.Fatalf("%q: %v", data, ps)
		}
		if s.Page.Size != "A4" || s.Page.Orientation != "portrait" || s.Fonts.Size < 10 {
			t.Fatalf("%q: %+v", data, s)
		}
	}
	if ps := Default().Check(); len(ps) > 0 {
		t.Fatalf("the default fails its own checks: %v", ps)
	}
}

// What a style says is kept; what it leaves out is the default's.
func TestAStyleChangesOnlyWhatItSays(t *testing.T) {
	s, ps := Parse([]byte(`{"page":{"size":"A5"},"colors":{"accent":"#8a3b12"}}`))
	if len(ps) > 0 {
		t.Fatal(ps)
	}
	d := Default()
	if s.Page.Size != "A5" || s.Colors.Accent != "#8a3b12" || s.Page.Orientation != d.Page.Orientation || s.Colors.Text != d.Colors.Text {
		t.Fatalf("%+v", s)
	}
}

// The bar's spacing is the document's: single lines (1) and a
// paragraph's space before, after, both or none are kept.
func TestTheSpacingIsTheDocuments(t *testing.T) {
	for _, p := range []string{"after", "before", "both", "none"} {
		s, ps := Parse([]byte(`{"fonts":{"line_height":1,"paragraphs":"` + p + `"}}`))
		if len(ps) > 0 || s.Fonts.LineHeight != 1 || s.Fonts.Paragraphs != p {
			t.Fatal(p, ps, s.Fonts)
		}
	}
}

// Each wrong value is named by its place, with what it may be.
func TestAWrongValueIsNamed(t *testing.T) {
	cases := map[string]string{
		`{"page":{"size":"A3"}}`:                       "page.size",
		`{"page":{"orientation":"sideways"}}`:          "page.orientation",
		`{"page":{"margins":{"top":2}}}`:               "page.margins.top",
		`{"fonts":{"size":5}}`:                         "fonts.size",
		`{"fonts":{"size":30}}`:                        "fonts.size",
		`{"fonts":{"heading_size":60}}`:                "fonts.heading_size",
		`{"fonts":{"code_size":7}}`:                    "fonts.code_size",
		`{"fonts":{"line_height":4}}`:                  "fonts.line_height",
		`{"fonts":{"line_height":0.9}}`:                "fonts.line_height",
		`{"fonts":{"paragraphs":"middle"}}`:            "fonts.paragraphs",
		`{"colors":{"accent":"red"}}`:                  "colors.accent",
		`{"watermark":{"text":"BOZZA","opacity":0.9}}`: "watermark.opacity",
		`{"header":{"logo":"../../etc/passwd"}}`:       "header.logo",
		`{"background":{"image":"/home/x/bg.png"}}`:    "background.image",
		`{"page":{"size":"A4","color":"blue"}}`:        "page.color",
	}
	for data, path := range map[string]string{
		`{"fonts":{"body":"</style><script>"}}`:                          "fonts.body",
		`{"fonts":{"body":""}}`:                                          "fonts.body",
		`{"background":{"image":".git/config"}}`:                         "background.image",
		`{"background":{"image":"%2e%2e/x.png"}}`:                        "background.image",
		`{"background":{"image":"a/../../x.png"}}`:                       "background.image",
		`{"header":{"logo":"lo\u0000go.png"}}`:                           "header.logo",
		`{"header":{"logo":"logo.png?x=1"}}`:                             "header.logo",
		`{"header":{"logo":"\u202egnp.exe"}}`:                            "header.logo",
		`{"header":{"logo":" logo.png"}}`:                                "header.logo",
		`{"header":{"band":"#111111"}}`:                                  "header.band",
		`{"headings":{"color":"#1f2937"},"colors":{"accent":"#fefefe"}}`: "colors.accent",
	} {
		cases[data] = path
	}
	for data, path := range cases {
		ps := problems(t, data)
		if !mentions(ps, path) {
			t.Errorf("%s: problems %v do not name %s", data, ps, path)
		}
	}
}

// Text the page does not let read is refused: contrast below WCAG AA.
func TestUnreadableTextIsRefused(t *testing.T) {
	ps := problems(t, `{"colors":{"text":"#cccccc","page":"#ffffff"}}`)
	if !mentions(ps, "colors.text") {
		t.Fatalf("light grey on white accepted: %v", ps)
	}
	ps = problems(t, `{"tables":{"header_fill":"#ffff00","header_text":"#ffffff"}}`)
	if !mentions(ps, "tables.header_text") {
		t.Fatalf("white on yellow accepted: %v", ps)
	}
	if ps := problems(t, `{"colors":{"text":"#1f2937","page":"#fdfaf3"}}`); len(ps) > 0 {
		t.Fatalf("dark on cream refused: %v", ps)
	}
}

// Margins that leave no room to write are refused.
func TestThePageKeepsRoomToWrite(t *testing.T) {
	ps := problems(t, `{"page":{"size":"A5","margins":{"left":45,"right":45}}}`)
	if !mentions(ps, "page.margins") {
		t.Fatalf("a 58 mm column accepted: %v", ps)
	}
}

// The schema the agent's tool shows says the bounds.
func TestTheSchemaSaysTheBounds(t *testing.T) {
	raw, err := Schema()
	if err != nil {
		t.Fatal(err)
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"A4"`, `"Letter"`, `"A5"`, `"landscape"`, `"maximum"`, `"description"`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("no %s in the schema", want)
		}
	}
}

// A page's size in millimetres, turned for landscape.
func TestThePagesSize(t *testing.T) {
	s := Default()
	if w, h := s.Page.SizeMM(); w != 210 || h != 297 {
		t.Fatalf("A4 %v x %v", w, h)
	}
	s.Page.Size, s.Page.Orientation = "Letter", "landscape"
	if w, h := s.Page.SizeMM(); w != 279.4 || h != 215.9 {
		t.Fatalf("Letter landscape %v x %v", w, h)
	}
}

func TestContrastIsWCAGs(t *testing.T) {
	if r := contrast("#000000", "#ffffff"); math.Abs(r-21) > 0.01 {
		t.Fatalf("black on white %v", r)
	}
	if r := contrast("#767676", "#ffffff"); r < 4.5 || r > 4.6 {
		t.Fatalf("#767676 on white %v (WCAG says 4.54)", r)
	}
	if ratio(4.54) != "4.5:1" || ratio(3) != "3:1" {
		t.Fatal(ratio(4.54), ratio(3))
	}
}

// Any typeface the system's picker gives is a style's; an image in the
// document's folder is one.
func TestASystemTypefaceAndAnImageBeside(t *testing.T) {
	if _, ps := Parse([]byte("{\"fonts\":{\"body\":\"Ce\u0301cile\"}}")); len(ps) > 0 {
		t.Fatalf("a family name with a combining accent: %v", ps)
	}
	data := `{"fonts":{"body":"Noto Serif CJK JP","headings":"Playfair Display"},"header":{"logo":"img/logo.png"}}`
	if s, ps := Parse([]byte(data)); len(ps) > 0 || s.Fonts.Body != "Noto Serif CJK JP" {
		t.Fatalf("%+v %v", s.Fonts, ps)
	}
	if d := Default().Fonts; d.Body != DefaultTypeface || d.Code != CodeTypeface {
		t.Fatal("a document does not start with Ringil's own typefaces")
	}
	if ps := problems(t, `{"fonts":{"code":"<script>"}}`); !mentions(ps, "fonts.code") {
		t.Fatalf("code's typeface not checked: %v", ps)
	}
}

// A coloured or dark header band takes a light text_color, while dark
// text on a dark band (explicit or inherited) is refused.
func TestHeaderBandWithTextColor(t *testing.T) {
	if s, ps := Parse([]byte(`{"header":{"show":true,"band":"#3e5f8a","text_color":"#ffffff"}}`)); len(ps) > 0 || s.Header.TextColor != "#ffffff" {
		t.Fatalf("white on brand band refused: %+v %v", s.Header, ps)
	}
	if ps := problems(t, `{"header":{"show":true,"band":"#3e5f8a"}}`); !mentions(ps, "header.band") {
		t.Fatalf("dark body text on dark band accepted: %v", ps)
	}
	if ps := problems(t, `{"header":{"show":true,"band":"#3e5f8a","text_color":"#222222"}}`); !mentions(ps, "header.text_color") {
		t.Fatalf("dark text_color on dark band accepted: %v", ps)
	}
	if ps := problems(t, `{"header":{"show":true,"text_color":"#eeeeee"}}`); !mentions(ps, "header.text_color") {
		t.Fatalf("light text_color on white page accepted: %v", ps)
	}
}
