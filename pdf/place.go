// place.go: texts and pictures put on a page
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"bytes"
	"cmp"
	"image"
	_ "image/png" // a picture with clear parts
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/agilira/go-errors"
	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"

	"github.com/agilira/ringil-agent-sdk/internal/picture"
)

const (
	// margin is what is left free at the sides of a page.
	margin = 28
	// millimetre is one, in points.
	millimetre = 72 / 25.4
)

// spot is where something goes: a corner of the page, or beside words.
type spot struct {
	page   int
	at     string
	beside *box
	middle bool // under or over the middle of the words, not their beginning
}

// spots are the places c says.
func (s *session) spots(c Change) ([]spot, error) {
	if c.Find != "" {
		return s.besides(c)
	}
	if c.At == "" {
		return nil, errors.New(ErrInput, "Say where: at, such as top-right, or find, words of the page to go next to.")
	}
	pages, err := listed(c.Pages, s.count)
	if err != nil {
		return nil, err
	}
	out := make([]spot, len(pages))
	for i, n := range pages {
		if out[i], err = s.spotOn(n, c.At); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// spotOn is the place at on page n: next to what was put there last, or of the
// page. Right and left are of the page only with nothing put there: after a
// stamp, a model means the stamp's (31/12).
func (s *session) spotOn(n int, at string) (spot, error) {
	p, last := spot{page: n, at: at}, s.put[n]
	switch at {
	case "above", "below", "beside":
		if len(last) == 0 {
			return p, errors.New(ErrInput, "Nothing was put on page "+strconv.Itoa(n)+" before this, to go "+at+": give in find the words to go next to.")
		}
	case "right", "left":
		if len(last) == 0 {
			return p, nil
		}
		if at == "right" {
			p.at = "beside" // there, or where there is room
		}
	default:
		return p, nil
	}
	p.beside, p.middle = &last[len(last)-1], true
	return p, nil
}

// besides is the place next to the words c says.
func (s *session) besides(c Change) ([]spot, error) {
	switch c.At {
	case "":
		c.At = "right"
	case "beside":
		c.At = "right"
	case "right", "left", "above", "below":
	default:
		return nil, errors.New(ErrInput, "Next to words, at is right, left, above or below.")
	}
	f, err := s.only(c.Find, c.Pages)
	if err != nil {
		return nil, err
	}
	at := f.lines[len(f.lines)-1]
	if c.At == "above" {
		at = f.lines[0]
	}
	return []spot{{page: f.page, at: c.At, beside: &at, middle: c.Action == "picture"}}, nil
}

// lay is where a thing of that size goes on the page; an error when it would
// go out of it.
func (p spot) lay(view *layout, wide, high float64) (box, error) {
	x, y := p.corner(view, wide, high)
	if p.beside != nil {
		x, y = p.next(view, wide, high)
	}
	b := box{x, y, x + wide, y + high}
	if b.x0 < 0 || b.y0 < 0 || b.x1 > view.wide || b.y1 > view.high {
		return box{}, errors.New(ErrInput, "It would go out of page "+strconv.Itoa(p.page)+", "+strconv.Itoa(int(view.wide/millimetre))+" by "+strconv.Itoa(int(view.high/millimetre))+" mm: make it smaller, or put it elsewhere.")
	}
	return b, nil
}

// free is the place of a thing of that size at a spot, or the nearest over
// nothing: told of it, a model does not take it for a mistake and try again
// (31/12).
func (p *pen) free(at spot, wide, high float64) (box, error) {
	if at.at == "beside" {
		if at.at = p.side(at, wide, high); at.at != "right" {
			p.s.away(at.page, " there is no room at its right: it is "+at.at+", the right place for it. Do not move it, tell the user.")
		}
	}
	b, err := at.lay(p.view, wide, high)
	if err != nil || at.beside != nil || !p.view.crossed(b.wider(air)) {
		return b, err
	}
	to := p.clear(at.at, b)
	if to != b {
		p.s.away(at.page, " the "+at.at+" is full: it is as near to it as there is room, the right place for it. Do not move it, tell the user.")
	}
	return to, nil
}

// lay is where a thing of that size goes; when that is over words, the user
// is to know.
func (p *pen) lay(at spot, wide, high float64) (box, error) {
	if err := p.look(at); err != nil {
		return box{}, err
	}
	b, err := p.free(at, wide, high)
	if err != nil {
		return b, err
	}
	if p.view.crossed(b) {
		if len(p.s.over) == 0 {
			p.s.room = p.room(wide, high)
		}
		p.s.over = append(p.s.over, at.page)
	}
	p.pale = p.view.dark(b)
	p.s.lies(at.page, b)
	return b, nil
}

// lies notes what was put on page n: the next thing may go next to it.
func (s *session) lies(n int, b box) {
	if s.put == nil {
		s.put = map[int][]box{}
	}
	s.put[n] = append(s.put[n], b)
}

// side is that of what was put before where there is room for a thing of that
// size: the right one when there is none.
func (p *pen) side(at spot, wide, high float64) string {
	for _, side := range sides {
		at.at = side
		if b, err := at.lay(p.view, wide, high); err == nil && !p.view.crossed(b) {
			return side
		}
	}
	for _, side := range sides {
		at.at = side
		if b, err := at.lay(p.view, wide, high); err == nil && p.s.fieldAt(at.page, b, p.view) == "" {
			return side // over something, but no field
		}
	}
	return "right"
}

// look sees what is on the page where something goes at.
func (p *pen) look(at spot) error {
	if err := p.s.glyphsOf(p.page, p.view); err != nil {
		return err
	}
	p.view.put = slices.Clone(p.s.put[at.page])
	for _, f := range p.s.fields[at.page] {
		p.view.put = append(p.view.put, f.box.through(p.view.up))
	}
	m, err := p.s.drawnAt(p.page, int(p.view.wide), int(p.view.high))
	if err != nil {
		return err
	}
	if p.view.ink = inkOf(m); at.beside != nil && at.at != "beside" {
		p.view.ink.on = nil // next to words, on the line or in the box they are of
	}
	return nil
}

// away notes that on page n something went elsewhere than asked.
func (s *session) away(n int, said string) {
	if s.went == nil {
		s.went = map[string][]int{}
	}
	s.went[said] = append(s.went[said], n)
}

// noteOver tells of the pages where a change put something over what was
// there, or not where it was asked: once for all of them.
func (s *session) noteOver() {
	for _, said := range slices.Sorted(maps.Keys(s.went)) {
		s.notes = append(s.notes, "On "+pagesSaid(s.went[said])+said)
	}
	if len(s.over) > 0 {
		s.notes = append(s.notes, "On "+pagesSaid(s.over)+" what was put lies over what was already there: look at it, and do it again elsewhere if that is to be seen."+s.room)
	}
	s.went, s.over = nil, nil
}

// pagesSaid is the pages in words, the first of them when many.
func pagesSaid(all []int) string {
	pages := "page "
	if len(all) > 1 {
		pages = "pages "
	}
	for i, n := range all[:min(20, len(all))] {
		if i > 0 {
			pages += ", "
		}
		pages += strconv.Itoa(n)
	}
	if len(all) > 20 {
		pages += " and others"
	}
	return pages
}

// room says at which sides of the page a thing of that size is over nothing.
func (p *pen) room(wide, high float64) string {
	var free []string
	for _, at := range []string{"top-left", "top", "top-right", "left", "center", "right", "bottom-left", "bottom", "bottom-right"} {
		b, err := spot{page: 1, at: at}.lay(p.view, wide, high)
		if err == nil && !p.view.crossed(p.clear(at, b).wider(air)) {
			free = append(free, at)
		}
	}
	if len(free) == 0 {
		return " A thing this large has no free place on the page: make it smaller."
	}
	return " There is room for it at " + strings.Join(free, ", ") + "."
}

// clear is where b, at the top or the bottom of the page, is over no words:
// the nearest place in that part of the page; b itself when there is none.
func (p *pen) clear(at string, b box) box {
	x, y := inward(at)
	if y == 0 {
		return b
	}
	const step = 4
	wide, high := int(p.view.wide/3)/step, int(p.view.high/4)/step
	if x == 0 {
		wide = 0
	}
	for far := 1; far <= wide+high; far++ {
		for i := max(0, far-high); i <= min(far, wide); i++ {
			dx, dy := x*float64(i*step), y*float64((far-i)*step)
			if c := (box{b.x0 + dx, b.y0 + dy, b.x1 + dx, b.y1 + dy}); !p.view.crossed(c.wider(air)) {
				return c
			}
		}
	}
	return b
}

// inward is the way from a side of the page towards its middle.
func inward(at string) (x, y float64) {
	switch {
	case strings.HasSuffix(at, "right"):
		x = -1
	case strings.HasSuffix(at, "left"):
		x = 1
	}
	switch {
	case strings.HasPrefix(at, "bottom"):
		y = 1
	case strings.HasPrefix(at, "top"):
		y = -1
	}
	return x, y
}

// air is what is left between words and what is moved clear of them.
const air = 5

// wider is b with so much more on every side.
func (b box) wider(by float64) box { return box{b.x0 - by, b.y0 - by, b.x1 + by, b.y1 + by} }

// above is the free height over the line at the bottom of b, for a signature:
// one is let go a little over the words, not on them.
func (l *layout) above(b box) float64 {
	const least, most = 24, 60
	high := float64(most)
	for _, g := range l.glyphs {
		if g.x1 > b.x0 && g.x0 < b.x1 && g.y0 > b.y0+4 && !unicode.IsSpace(g.r) {
			high = min(high, g.y0-b.y0)
		}
	}
	return max(high, least)
}

// crossed: b touches something written, or put there.
func (l *layout) crossed(b box) bool {
	return slices.ContainsFunc(l.put, b.touches) || l.drawnOn(b) ||
		slices.ContainsFunc(l.glyphs, func(g glyph) bool { return b.touches(g.box) && !unicode.IsSpace(g.r) })
}

// drawnOn: something is seen in b, such as the words of a scan or a picture;
// a ground of one color is nothing.
func (l *layout) drawnOn(b box) bool {
	if l.ink == nil || l.ink.on == nil {
		return false
	}
	on, all := 0, 0
	l.ink.under(b, l, func(i int) {
		all++
		if l.ink.on[i] {
			on++
		}
	})
	return on > all/250 && on < all-all/50
}

// dark: what is in b is dark, and black on it would not be read.
func (l *layout) dark(b box) bool {
	sum, all := 0, 0
	l.ink.under(b, l, func(i int) { sum, all = sum+int(l.ink.grey[i]), all+1 })
	return all > 0 && sum/all < 110
}

func (b box) touches(o box) bool {
	return o.x1 > b.x0 && o.x0 < b.x1 && o.y1 > b.y0 && o.y0 < b.y1
}

// corner is that of a thing of that size at a side of the page.
func (p spot) corner(view *layout, wide, high float64) (float64, float64) {
	x, y := (view.wide-wide)/2, (view.high-high)/2
	switch {
	case strings.Contains(p.at, "left"):
		x = margin
	case strings.Contains(p.at, "right"):
		x = view.wide - margin - wide
	}
	switch {
	case strings.HasPrefix(p.at, "top"):
		y = view.high - margin - high
	case strings.HasPrefix(p.at, "bottom"):
		y = margin
	}
	return x, y
}

// next is the corner of a thing of that size next to the words.
func (p spot) next(view *layout, wide, high float64) (float64, float64) {
	b := *p.beside
	x := b.x0
	if p.middle {
		x = max(min((b.x0+b.x1-wide)/2, view.wide-wide), 0)
	}
	switch p.at {
	case "left":
		return b.x0 - 6 - wide, (b.y0 + b.y1 - high) / 2
	case "above":
		return x, b.y1 + 3
	case "below":
		return x, b.y0 - 3 - high
	}
	return b.x1 + 6, (b.y0 + b.y1 - high) / 2
}

// write puts a text on the pages.
func (s *session) write(c Change) error {
	t := lettering{lines: strings.Split(strings.TrimSpace(newlines.Replace(c.Text)), "\n"), size: cmp.Or(c.Size, largest)}
	if t.lines[0] == "" {
		return errors.New(ErrInput, "Say the text to write.")
	}
	if t.size < 4 || t.size > 200 {
		return errors.New(ErrInput, "size is that of the letters, from 4 to 200 points.")
	}
	for _, l := range t.lines {
		w, err := s.wide(l, t.size)
		if err != nil {
			return err
		}
		t.wide = max(t.wide, w)
	}
	spots, err := s.spots(c)
	if err != nil {
		return err
	}
	high := 1.25 * t.size * float64(len(t.lines))
	if err := s.offFields(spots, c.Text, t.wide, high); err != nil {
		return err
	}
	return s.putAt(spots, t.wide, high, t.wide, high, func(p *pen, b box) error { return p.lines(t, b) })
}

// lettering is a text ready to be written.
type lettering struct {
	lines      []string
	size, wide float64
}

// lines writes t in b.
func (p *pen) lines(t lettering, b box) error {
	step := 1.25 * t.size
	for i, l := range t.lines {
		if err := p.text(l, b.x0, b.y1-step*float64(i)-0.95*t.size, t.size); err != nil {
			return err
		}
	}
	return nil
}

// picture puts one on the pages, or on a blank.
func (s *session) picture(c Change) error {
	img, wide, high, err := s.ready(c)
	if err != nil {
		return err
	}
	b, n, ok, err := s.lineOf(c)
	if err != nil {
		return err
	}
	if ok {
		// a signature goes over its line, in its middle
		return s.draw(n, func(p *pen) error {
			if err := s.glyphsOf(p.page, p.view); err != nil {
				return err
			}
			wide, high := shrunk(wide, high, b.wide(), p.view.above(b.box))
			x := (b.x0 + b.x1 - wide) / 2
			at := box{x, b.y0, x + wide, b.y0 + high}
			s.lies(n, at)
			return p.picture(img, at, true)
		})
	}
	spots, err := s.spots(c)
	if err != nil {
		return err
	}
	return s.pictures(img, spots, wide, high)
}

// pictures puts img at each of spots.
func (s *session) pictures(img drawing, spots []spot, wide, high float64) error {
	return s.putAt(spots, wide, high, 1, 1, func(p *pen, b box) error { return p.picture(img, b, false) })
}

// putAt has do draw, at each of spots, a thing of that size: on the page, or
// once, in a space of w by h, for all the pages.
func (s *session) putAt(spots []spot, wide, high, w, h float64, do func(*pen, box) error) error {
	many, err := s.many(len(spots))
	if err == nil {
		_, err = s.formFields() // not to be covered
	}
	if err != nil {
		return err
	}
	on := func(p *pen, _ int, b box) error { return do(p, b) }
	if many {
		on = s.onceFor(w, h, do)
	}
	for _, at := range spots {
		if err := s.draw(at.page, func(p *pen) error {
			b, err := p.lay(at, wide, high)
			if err != nil {
				return err
			}
			return on(p, at.page, b)
		}); err != nil {
			return err
		}
	}
	return nil
}

// onceFor is do, that draws in w by h, done once in black and once in white,
// and the same on each page.
func (s *session) onceFor(w, h float64, do func(*pen, box) error) func(*pen, int, box) error {
	once := map[bool]*stamp{}
	return func(p *pen, page int, b box) error {
		if once[p.pale] == nil {
			made, err := s.stamped(w, h, func(on *pen) error { on.pale = p.pale; return do(on, box{0, 0, w, h}) })
			if err != nil {
				return err
			}
			once[p.pale] = made
		}
		p.stamp(once[p.pale], page, once[p.pale].fill(b))
		return nil
	}
}

func shrunk(wide, high, w, h float64) (float64, float64) {
	z := min(1, w/wide, h/high)
	return wide * z, high * z
}

// drawing is a picture ready to go in a PDF.
type drawing struct {
	jpeg  []byte
	clear *image.NRGBA // one that is no JPEG
}

// lineOf is the line the picture c goes on, if any: the blank said, or the one
// by the words it goes next to.
func (s *session) lineOf(c Change) (b blank, page int, ok bool, err error) {
	if c.Blank != "" {
		b, page, err = s.blankAt(c.Blank)
		return b, page, err == nil, err
	}
	if c.Find == "" || c.At != "" && c.At != "below" && c.At != "right" {
		return b, 0, false, nil
	}
	f, err := s.only(c.Find, c.Pages)
	if err != nil {
		return b, 0, false, err
	}
	l, err := s.layoutAt(f.page)
	if err != nil {
		return b, 0, false, err
	}
	b, ok = l.lineBy(f.lines[len(f.lines)-1], c.At)
	return b, f.page, ok, nil
}

// ready reads the picture of c, and says its size on the page.
func (s *session) ready(c Change) (drawing, float64, float64, error) {
	var d drawing
	size := cmp.Or(c.Size, 40)
	if size < 2 || size > 2000 {
		return d, 0, 0, errors.New(ErrInput, "size is the width of the picture, in millimetres.")
	}
	data, kind, err := picture.ForEdit(c.Image) // upright, and with no more in it than is seen
	if err != nil {
		return d, 0, 0, errors.Wrap(err, ErrInput, "The picture cannot be read: a PNG or a JPEG is needed.")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return d, 0, 0, err
	}
	if empty(img) {
		return d, 0, 0, errors.New(ErrInput, "That picture is of one color: it would only cover what is under it, that stays in the PDF for whoever looks. The words of a PDF are not rewritten here: tell the user, and offer to make the document again.")
	}
	if kind == "image/jpeg" {
		d.jpeg = data
	} else {
		d.clear = picture.NRGBA(img)
	}
	b := img.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return d, 0, 0, errors.New(ErrInput, "The picture cannot be read: a PNG or a JPEG is needed.")
	}
	wide := size * millimetre
	return d, wide, wide * float64(b.Dy()) / float64(b.Dx()), nil
}

// empty: m is of one color, but for a point here and there, as a patch to hide
// something under: a model put one on a title to write another there (31/12).
func empty(m image.Image) bool {
	const near = 0x0800 // what a JPEG makes of one color
	b := m.Bounds()
	r, g, bl, a := m.At((b.Min.X+b.Max.X)/2, b.Min.Y).RGBA()
	apart := func(x, y uint32) bool { return max(x, y)-min(x, y) > near }
	other, most := 0, b.Dx()*b.Dy()/1000
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if r1, g1, b1, a1 := m.At(x, y).RGBA(); apart(r, r1) || apart(g, g1) || apart(bl, b1) || apart(a, a1) {
				if other++; other > most {
					return false
				}
			}
		}
	}
	return true
}

// picture draws d in b; over: what is under it is seen through its white, as
// a line through the picture of a signature on paper.
func (p *pen) picture(d drawing, b box, over bool) error {
	in := p.s.in
	o, err := in.FPDFPageObj_NewImageObj(&requests.FPDFPageObj_NewImageObj{Document: p.s.doc})
	if err != nil {
		return err
	}
	if d.clear == nil {
		_, err = in.FPDFImageObj_LoadJpegFileInline(&requests.FPDFImageObj_LoadJpegFileInline{ImageObject: o.PageObject, FileData: d.jpeg})
	} else {
		err = p.pixels(o.PageObject, d.clear)
	}
	if err != nil {
		return err
	}
	if over {
		if _, err := in.FPDFPageObj_SetBlendMode(&requests.FPDFPageObj_SetBlendMode{PageObject: o.PageObject, BlendMode: enums.PDF_BLEND_MODE_MULTIPLY}); err != nil {
			return err
		}
	}
	return p.put(o.PageObject, matrix{A: float32(b.wide()), D: float32(b.high()), E: float32(b.x0), F: float32(b.y0)})
}

// pixels gives the object o the picture m, its clear parts too.
func (p *pen) pixels(o references.FPDF_PAGEOBJECT, m *image.NRGBA) error {
	in := p.s.in
	w, h := m.Rect.Dx(), m.Rect.Dy()
	made, err := in.FPDFBitmap_Create(&requests.FPDFBitmap_Create{Width: w, Height: h, Alpha: 1})
	if err != nil {
		return err
	}
	defer func() { _, _ = in.FPDFBitmap_Destroy(&requests.FPDFBitmap_Destroy{Bitmap: made.Bitmap}) }()
	stride, err := in.FPDFBitmap_GetStride(&requests.FPDFBitmap_GetStride{Bitmap: made.Bitmap})
	if err != nil {
		return err
	}
	to, err := in.FPDFBitmap_GetBuffer(&requests.FPDFBitmap_GetBuffer{Bitmap: made.Bitmap}) // the engine's own memory, not a copy
	if err != nil {
		return err
	}
	for y := range h {
		from, line := m.Pix[y*m.Stride:], to.Buffer[y*stride.Stride:]
		for x := 0; x < 4*w; x += 4 {
			line[x], line[x+1], line[x+2], line[x+3] = from[x+2], from[x+1], from[x], from[x+3]
		}
	}
	_, err = in.FPDFImageObj_SetBitmap(&requests.FPDFImageObj_SetBitmap{ImageObject: o, Bitmap: made.Bitmap, Pages: []*requests.Page{&p.page}})
	return err
}
