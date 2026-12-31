// write.go: text written on a page
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	stderrors "errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/agilira/go-errors"
	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/structs"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/unicode/norm"
)

const (
	// largest and smallest are the sizes a blank is written in.
	largest  = 11
	smallest = 7
)

// written is a blank with what goes in it.
type written struct {
	blank
	Value
}

// fillBlanks writes in the blanks.
func (s *session) fillBlanks(values []Value) error {
	pages := map[int][]written{}
	for _, v := range values {
		b, n, err := s.blankAt(v.Name)
		if err != nil {
			return err
		}
		if err := s.unwritten(b, n, v.Name); err != nil {
			return err
		}
		pages[n] = append(pages[n], written{b, v})
	}
	for n := 1; n <= s.count; n++ {
		if len(pages[n]) == 0 {
			continue
		}
		if err := s.draw(n, func(p *pen) error { return p.fillAll(pages[n]) }); err != nil {
			return err
		}
	}
	return nil
}

// fillAll writes in blanks of a page, or says all that does not fit: one a
// call took a model ten calls (31/12).
func (p *pen) fillAll(blanks []written) error {
	var wrong []string
	if err := p.overWords(blanks); err != nil {
		return err
	}
	for _, x := range blanks {
		err := p.fill(x.blank, x.Value)
		if e := (*errors.Error)(nil); stderrors.As(err, &e) && e.Code == ErrInput {
			wrong = append(wrong, e.Message)
		} else if err != nil {
			return err
		}
	}
	if len(wrong) > 0 {
		return errors.New(ErrInput, strings.Join(wrong, "\n"))
	}
	return nil
}

// overWords tells of the blanks of a scan where something is printed already: its
// lines are found by sight, and some are not to be written on.
func (p *pen) overWords(blanks []written) error {
	if scan, err := p.s.isScan(p.page, p.view); err != nil || !scan {
		return err
	}
	m, err := p.s.drawnAt(p.page, int(p.view.wide*scale), int(p.view.high*scale))
	if err != nil {
		return err
	}
	k, over := inkOf(m), ""
	for _, x := range blanks {
		if x.kind == blankLine && k.printed(x.blank, p.view) {
			over += " " + strconv.Quote(x.Name)
		}
	}
	if over != "" {
		p.s.notes = append(p.s.notes, "Something is printed already where these blanks are:"+over+". Look at the picture: if a text lies over other words, make the PDF again with the blank next to it, or with write.")
	}
	return nil
}

// printed: there are words at the beginning of the blank b, over its line.
func (k *ink) printed(b blank, l *layout) bool {
	on, all := 0, 0
	k.under(box{b.x0 + 2, b.base + 2, min(b.x1, b.x0+30), b.base + 8}, l, func(i int) {
		all++
		if k.on[i] {
			on++
		}
	})
	return 12*on > all
}

// unwritten is an error for a blank of page n written in before.
func (s *session) unwritten(b blank, n int, name string) error {
	if slices.ContainsFunc(s.filled[n], b.touches) {
		return errors.New(ErrInput, "The blank "+name+" is written in twice: one text would lie over the other.")
	}
	if s.filled == nil {
		s.filled = map[int][]box{}
	}
	s.filled[n] = append(s.filled[n], b.wider(-1))
	return nil
}

// pen writes on a page, in points from the bottom left of it as it is seen.
type pen struct {
	s    *session
	page requests.Page
	view *layout // its size, and how it is turned
	pale bool    // what is written lies on dark: it is white
}

// draw gives do a pen for page n, and keeps what it draws.
func (s *session) draw(n int, do func(*pen) error) error {
	return s.open(n, func(page requests.Page) error {
		v, err := s.viewOf(page, n)
		if err != nil {
			return err
		}
		if err := do(&pen{s: s, page: page, view: v}); err != nil {
			return err
		}
		s.marks[n-1] = true
		_, err = s.in.FPDFPage_GenerateContent(&requests.FPDFPage_GenerateContent{Page: page})
		return err
	})
}

// fill writes v in the blank b.
func (p *pen) fill(b blank, v Value) error {
	text := strings.TrimSpace(v.Value)
	switch b.kind {
	case blankTick:
		return p.tick(b, v)
	case blankComb:
		return p.letters(b, v.Name, text)
	}
	if strings.ContainsAny(text, "\r\n") {
		return errors.New(ErrInput, "The blank "+v.Name+" is of one line: give each line its own blank.")
	}
	size := min(largest, 0.8*b.high())
	room := b.wide() - 3
	wide, err := p.s.wide(text, size)
	if err != nil {
		return err
	}
	if wide > room {
		if fits := size * room / wide; fits < smallest {
			return errors.New(ErrInput, strconv.Quote(text)+" does not fit in the blank "+v.Name+": about "+strconv.Itoa(int(float64(len([]rune(text)))*room*size/smallest/wide*0.98))+" characters do. Go on in the next blank, if there is one for it. "+shorten)
		} else {
			size = fits
		}
	}
	return p.text(text, b.x0+1.5, b.base, size)
}

// tick puts a cross in the box b, or leaves it.
func (p *pen) tick(b blank, v Value) error {
	switch strings.ToLower(strings.TrimSpace(v.Value)) {
	case "no":
		return nil
	case "yes", "x":
		return p.within("X", b.box)
	}
	return errors.New(ErrInput, "The blank "+v.Name+" is a box to tick: its value is yes or no.")
}

// letters writes a letter in each box of b.
func (p *pen) letters(b blank, name, text string) error {
	text = spelled(text, len(b.cells))
	all := []rune(text)
	if len(all) > len(b.cells) {
		return errors.New(ErrInput, "The blank "+name+" has a box for each of "+strconv.Itoa(len(b.cells))+" letters, and "+strconv.Quote(text)+" has "+strconv.Itoa(len(all))+". Ask the user.")
	}
	for i, r := range all {
		if r == ' ' {
			continue // its box stays empty
		}
		if err := p.within(string(r), b.cells[i]); err != nil {
			return err
		}
	}
	return nil
}

// spelled is text to be written in so many boxes, a letter in each: a code or
// a date too long for them without what only parts it, never a name.
func spelled(text string, boxes int) string {
	if d := date.FindStringSubmatch(text); d != nil && boxes == 8 {
		return fmt.Sprintf("%02s%02s%s", d[1], d[2], d[3])
	}
	if len([]rune(text)) <= boxes || !strings.ContainsAny(text, "0123456789") {
		return text
	}
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '/' {
			return -1
		}
		return r
	}, text)
}

// date is one as it is said: in eight boxes, 7/3/1981 is 07031981.
var date = regexp.MustCompile(`^(\d{1,2})[/. -](\d{1,2})[/. -](\d{4})$`)

// within writes a letter in the middle of a box.
func (p *pen) within(letter string, b box) error {
	size := min(largest, 0.95*b.high(), 1.2*b.wide())
	wide, err := p.s.wide(letter, size)
	if err != nil {
		return err
	}
	return p.text(letter, (b.x0+b.x1-wide)/2, (b.y0+b.y1)/2-0.36*size, size)
}

// text writes one line from x, y.
func (p *pen) text(text string, x, y, size float64) error {
	if text == "" {
		return nil
	}
	o, err := p.s.textObject(text, size)
	if err != nil {
		return err
	}
	if p.pale {
		if _, err := p.s.in.FPDFPageObj_SetFillColor(&requests.FPDFPageObj_SetFillColor{PageObject: o, FillColor: structs.FPDF_COLOR{R: 255, G: 255, B: 255, A: 255}}); err != nil {
			return err
		}
	}
	return p.put(o, matrix{A: 1, D: 1, E: float32(x), F: float32(y)})
}

// put puts the object o on the page, m being its place as seen.
func (p *pen) put(o references.FPDF_PAGEOBJECT, m matrix) error {
	m = m.then(p.view.up.back())
	if _, err := p.s.in.FPDFPageObj_Transform(&requests.FPDFPageObj_Transform{PageObject: o, Transform: structs.FPDF_FS_MATRIX(m)}); err != nil {
		return err
	}
	_, err := p.s.in.FPDFPage_InsertObject(&requests.FPDFPage_InsertObject{Page: p.page, PageObject: o})
	return err
}

// plain is c with its texts as they can be written: an accent and its letter
// one character, no tabs, and nothing that is not seen.
func (c Change) plain() Change {
	c.Text = legible(c.Text)
	c.Fields = slices.Clone(c.Fields)
	for i, v := range c.Fields {
		c.Fields[i].Value = legible(v.Value)
	}
	return c
}

func legible(text string) string {
	text = strings.ReplaceAll(norm.NFC.String(text), "\t", "    ")
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Zs, r) {
			return ' '
		}
		if unicode.IsControl(r) && r != '\n' && r != '\r' || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, text)
}

// textObject is text ready to be put on a page.
func (s *session) textObject(text string, size float64) (references.FPDF_PAGEOBJECT, error) {
	font, err := s.fontFor(text)
	if err != nil {
		return "", err
	}
	o, err := s.in.FPDFPageObj_CreateTextObj(&requests.FPDFPageObj_CreateTextObj{Document: s.doc, Font: font, FontSize: float32(size)})
	if err != nil {
		return "", err
	}
	_, err = s.in.FPDFText_SetText(&requests.FPDFText_SetText{PageObject: o.PageObject, Text: text})
	return o.PageObject, err
}

// wide is how wide text is at a size.
func (s *session) wide(text string, size float64) (float64, error) {
	if text == "" {
		return 0, nil
	}
	o, err := s.textObject(text, size)
	if err != nil {
		return 0, err
	}
	defer func() { _, _ = s.in.FPDFPageObj_Destroy(&requests.FPDFPageObj_Destroy{PageObject: o}) }()
	b, err := s.in.FPDFPageObj_GetBounds(&requests.FPDFPageObj_GetBounds{PageObject: o})
	if err != nil {
		return 0, err
	}
	return float64(b.Right - min(b.Left, 0)), nil
}

// fontFor is the font for text: Helvetica, that every reader has and weighs
// nothing, for the letters it has there; else one put in the PDF, that has
// those of all of Europe.
func (s *session) fontFor(text string) (references.FPDF_FONT, error) {
	name := "Helvetica"
	if _, err := charmap.Windows1252.NewEncoder().String(text); err != nil {
		name = "Go"
		if err := european(text); err != nil {
			return "", err
		}
	}
	if f, ok := s.fonts[name]; ok {
		return f, nil
	}
	f, err := s.loadFont(name)
	if err != nil {
		return "", err
	}
	if s.fonts == nil {
		s.fonts = map[string]references.FPDF_FONT{}
	}
	s.fonts[name] = f
	return f, nil
}

func (s *session) loadFont(name string) (references.FPDF_FONT, error) {
	if name == "Helvetica" {
		r, err := s.in.FPDFText_LoadStandardFont(&requests.FPDFText_LoadStandardFont{Document: s.doc, Font: name})
		if err != nil {
			return "", err
		}
		return r.Font, nil
	}
	r, err := s.in.FPDFText_LoadFont(&requests.FPDFText_LoadFont{Document: s.doc, Data: goregular.TTF, FontType: enums.FPDF_FONT_TRUETYPE, CID: true})
	if err != nil {
		return "", err
	}
	return r.Font, nil
}

var europeanFont = sync.OnceValues(func() (*sfnt.Font, error) {
	return sfnt.Parse(goregular.TTF)
})

// european is an error for the letters no font here has: a text with empty
// boxes for letters is never written.
func european(text string) error {
	f, err := europeanFont()
	if err != nil {
		return err
	}
	var buf sfnt.Buffer
	var none []string
	for _, r := range text {
		if i, err := f.GlyphIndex(&buf, r); (err != nil || i == 0) && !slices.Contains(none, string(r)) {
			none = append(none, string(r))
		}
	}
	if len(none) > 0 {
		return errors.New(ErrInput, "These letters cannot be written on a PDF here: "+strings.Join(none, " ")+". Ask the user for the text in Latin, Greek or Cyrillic letters.")
	}
	return nil
}
