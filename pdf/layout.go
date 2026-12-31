// layout.go: what is on a page, and where
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"math"
	"strings"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/structs"
)

const (
	// maxGlyphs and maxRules bound what is looked at on a page.
	maxGlyphs = 60_000
	maxRules  = 40_000
	// maxNested bounds how deep drawings are in one another.
	maxNested = 8
)

// matrix turns points: x' = Ax+Cy+E, y' = Bx+Dy+F.
type matrix structs.FPDF_FS_MATRIX

func (m matrix) of(x, y float64) (float64, float64) {
	return float64(m.A)*x + float64(m.C)*y + float64(m.E), float64(m.B)*x + float64(m.D)*y + float64(m.F)
}

// then is m, then n.
func (m matrix) then(n matrix) matrix {
	return matrix{
		A: m.A*n.A + m.B*n.C, B: m.A*n.B + m.B*n.D,
		C: m.C*n.A + m.D*n.C, D: m.C*n.B + m.D*n.D,
		E: m.E*n.A + m.F*n.C + n.E, F: m.E*n.B + m.F*n.D + n.F,
	}
}

// back undoes m, a turn by right angles.
func (m matrix) back() matrix {
	return matrix{A: m.A, B: m.C, C: m.B, D: m.D, E: -(m.A*m.E + m.B*m.F), F: -(m.C*m.E + m.D*m.F)}
}

// box is a place on a page as it is seen, in points from its bottom left.
type box struct{ x0, y0, x1, y1 float64 }

func (b box) wide() float64 { return b.x1 - b.x0 }
func (b box) high() float64 { return b.y1 - b.y0 }

// around is the box of two corners, whichever they are.
func around(x0, y0, x1, y1 float64) box {
	return box{min(x0, x1), min(y0, y1), max(x0, x1), max(y0, y1)}
}

func (b box) through(m matrix) box {
	x0, y0 := m.of(b.x0, b.y0)
	x1, y1 := m.of(b.x1, b.y1)
	return around(x0, y0, x1, y1)
}

// glyph is a character: its box, and the line it stands on.
type glyph struct {
	box
	r    rune
	base float64
	size float64
	at   int // its number on the page, as the engine counts
	// spaced: a space comes before it; aside: it does not stand upright
	spaced, aside bool
}

// layout is a page as it is seen: turned, and cut, as it is shown.
type layout struct {
	wide, high float64
	up         matrix // from the page's own points to those seen
	glyphs     []glyph
	across     []box // lines drawn from side to side
	down       []box // and from top to bottom
	put        []box // what the changes put on it
	squares    []box // small boxes
	scan       bool  // a picture: its letters may be not known
	ink        *ink  // what is seen on it, letters or not, when looked at
	// slope is how askew a scan is: its boxes are where they would be were
	// it straight
	slope float64
}

// layoutOf reads page n, open as page.
func (s *session) layoutOf(page requests.Page, n int) (*layout, error) {
	l, err := s.viewOf(page, n)
	if err != nil {
		return nil, err
	}
	if err := s.glyphsOf(page, l); err != nil {
		return nil, err
	}
	count, err := s.in.FPDFPage_CountObjects(&requests.FPDFPage_CountObjects{Page: page})
	if err != nil {
		return nil, err
	}
	for i := range count.Count {
		o, err := s.in.FPDFPage_GetObject(&requests.FPDFPage_GetObject{Page: page, Index: i})
		if err != nil {
			return nil, err
		}
		if err := s.rulesOf(o.PageObject, l.up, l, 0); err != nil {
			return nil, err
		}
	}
	scan, err := s.isScan(page, l)
	if err != nil || !scan {
		return l, err
	}
	l.scan = true
	return l, s.pixelsOf(page, l)
}

// viewOf is how page n is shown.
func (s *session) viewOf(page requests.Page, n int) (*layout, error) {
	size, err := s.in.FPDF_GetPageSizeByIndex(&requests.FPDF_GetPageSizeByIndex{Document: s.doc, Index: n - 1})
	if err != nil {
		return nil, err
	}
	turn, err := s.in.FPDFPage_GetRotation(&requests.FPDFPage_GetRotation{Page: page})
	if err != nil {
		return nil, err
	}
	// the engine turns points of the page into those of a picture of it, that
	// go down: three of them give the way
	at := func(x, y int) (float64, float64, error) {
		r, err := s.in.FPDF_DeviceToPage(&requests.FPDF_DeviceToPage{Page: page, SizeX: 1000, SizeY: 1000, DeviceX: x, DeviceY: y})
		if err != nil {
			return 0, 0, err
		}
		return r.PageX, r.PageY, nil
	}
	x0, y0, err := at(0, 1000) // seen at the bottom left
	if err != nil {
		return nil, err
	}
	l := &layout{wide: size.Width, high: size.Height}
	m := [4]matrix{{A: 1, D: 1}, {B: -1, C: 1}, {A: -1, D: -1}, {B: 1, C: -1}}[turn.PageRotation%4]
	ox, oy := m.of(x0, y0)
	m.E, m.F = float32(-ox), float32(-oy)
	l.up = m
	return l, nil
}

// glyphsOf reads the characters of the page.
func (s *session) glyphsOf(page requests.Page, l *layout) error {
	t, err := s.in.FPDFText_LoadPage(&requests.FPDFText_LoadPage{Page: page})
	if err != nil {
		return err
	}
	defer func() { _, _ = s.in.FPDFText_ClosePage(&requests.FPDFText_ClosePage{TextPage: t.TextPage}) }()
	count, err := s.in.FPDFText_CountChars(&requests.FPDFText_CountChars{TextPage: t.TextPage})
	if err != nil {
		return err
	}
	spaced := false
	for i := range min(count.Count, maxGlyphs) {
		if i%1000 == 0 && s.ctx.Err() != nil {
			return s.ctx.Err()
		}
		g, ok := s.glyphAt(t.TextPage, i, l.up)
		g.spaced = spaced
		spaced = !ok
		switch {
		case ok && s.boxed(t.TextPage, g):
			l.squares = append(l.squares, g.box)
		case ok:
			l.glyphs = append(l.glyphs, g)
		}
	}
	return nil
}

// glyphAt is the i-th character; not ok for a space, or one with no place.
func (s *session) glyphAt(t references.FPDF_TEXTPAGE, i int, up matrix) (glyph, bool) {
	u, err := s.in.FPDFText_GetUnicode(&requests.FPDFText_GetUnicode{TextPage: t, Index: i})
	if err != nil || u.Unicode <= ' ' || u.Unicode == 0xa0 || u.Unicode > 0x10ffff {
		return glyph{}, false
	}
	b, err := s.in.FPDFText_GetCharBox(&requests.FPDFText_GetCharBox{TextPage: t, Index: i})
	if err != nil {
		return glyph{}, false
	}
	o, err := s.in.FPDFText_GetCharOrigin(&requests.FPDFText_GetCharOrigin{TextPage: t, Index: i})
	if err != nil {
		return glyph{}, false
	}
	g := glyph{r: rune(u.Unicode), box: around(b.Left, b.Bottom, b.Right, b.Top).through(up), at: i}
	_, g.base = up.of(o.X, o.Y)
	if z, err := s.in.FPDFText_GetFontSize(&requests.FPDFText_GetFontSize{TextPage: t, Index: i}); err == nil {
		g.size = z.FontSize
	}
	g.aside = s.aside(t, i, up)
	return g, true
}

// aside: the i-th character does not stand upright as the page is seen.
func (s *session) aside(t references.FPDF_TEXTPAGE, i int, up matrix) bool {
	a, err := s.in.FPDFText_GetCharAngle(&requests.FPDFText_GetCharAngle{TextPage: t, Index: i})
	if err != nil || a.CharAngle < 0 {
		return false
	}
	sin, cos := math.Sincos(-float64(a.CharAngle)) // it goes clockwise
	x0, y0 := up.of(0, 0)
	x1, y1 := up.of(cos, sin)
	return x1-x0 < 0.9 || math.Abs(y1-y0) > 0.3
}

// boxed: the character is a box to tick, or to write a letter in: its name
// says so, or its font, one of drawings, has a box there.
func (s *session) boxed(t references.FPDF_TEXTPAGE, g glyph) bool {
	if strings.ContainsRune("☐□❏❑❒▢", g.r) {
		return true
	}
	// Wingdings and Webdings, by themselves or as moved out of the letters
	if !strings.ContainsRune("ocpqr¨\uf06f\uf063\uf070\uf071\uf072\uf0a8", g.r) || math.Abs(g.wide()-g.high()) > 0.2*g.high() {
		return false
	}
	f, err := s.in.FPDFText_GetFontInfo(&requests.FPDFText_GetFontInfo{TextPage: t, Index: g.at})
	return err == nil && (g.r >= 0xf000 || strings.Contains(strings.ToLower(f.FontName), "dings"))
}

// rulesOf reads the lines drawn by an object of the page, m being what turns
// its points into those seen.
func (s *session) rulesOf(o references.FPDF_PAGEOBJECT, m matrix, l *layout, depth int) error {
	kind, err := s.in.FPDFPageObj_GetType(&requests.FPDFPageObj_GetType{PageObject: o})
	if err != nil {
		return err
	}
	path := kind.Type == enums.FPDF_PAGEOBJ_PATH
	if !path && (kind.Type != enums.FPDF_PAGEOBJ_FORM || depth == maxNested) || len(l.across)+len(l.down) > maxRules {
		return nil
	}
	own, err := s.in.FPDFPageObj_GetMatrix(&requests.FPDFPageObj_GetMatrix{PageObject: o})
	if err != nil {
		return err
	}
	m = matrix(own.Matrix).then(m)
	if path {
		return s.strokes(o, m, l)
	}
	return s.rulesIn(o, m, l, depth+1)
}

// rulesIn reads the lines drawn by the objects in o.
func (s *session) rulesIn(o references.FPDF_PAGEOBJECT, m matrix, l *layout, depth int) error {
	n, err := s.in.FPDFFormObj_CountObjects(&requests.FPDFFormObj_CountObjects{PageObject: o})
	if err != nil {
		return err
	}
	for i := range n.Count {
		in, err := s.in.FPDFFormObj_GetObject(&requests.FPDFFormObj_GetObject{PageObject: o, Index: uint64(i)}) // #nosec G115 -- a count
		if err != nil {
			return err
		}
		if err := s.rulesOf(in.PageObject, m, l, depth); err != nil {
			return err
		}
	}
	return nil
}

// strokes adds the lines of a path.
func (s *session) strokes(o references.FPDF_PAGEOBJECT, m matrix, l *layout) error {
	n, err := s.in.FPDFPath_CountSegments(&requests.FPDFPath_CountSegments{PageObject: o})
	if err != nil {
		return err
	}
	var part []point
	for i := range min(n.Count, maxRules) {
		p, err := s.pointAt(o, i, m)
		if err != nil {
			return err
		}
		if p.kind == enums.FPDF_SEGMENT_MOVETO {
			l.drawn(part)
			part = part[:0]
		}
		part = append(part, p)
	}
	l.drawn(part)
	return nil
}

// point is where a path goes, and how.
type point struct {
	x, y float64
	kind enums.FPDF_SEGMENT
}

func (s *session) pointAt(o references.FPDF_PAGEOBJECT, i int, m matrix) (point, error) {
	g, err := s.in.FPDFPath_GetPathSegment(&requests.FPDFPath_GetPathSegment{PageObject: o, Index: i})
	if err != nil {
		return point{}, err
	}
	xy, err := s.in.FPDFPathSegment_GetPoint(&requests.FPDFPathSegment_GetPoint{PathSegment: g.PathSegment})
	if err != nil {
		return point{}, err
	}
	kind, err := s.in.FPDFPathSegment_GetType(&requests.FPDFPathSegment_GetType{PathSegment: g.PathSegment})
	if err != nil {
		return point{}, err
	}
	x, y := m.of(float64(xy.X), float64(xy.Y))
	return point{x, y, kind.Type}, nil
}

// thin is how thick a line may be, and how far from straight.
const thin = 1.6

// drawn adds one piece of a path: a line, a box, or the lines of a figure.
func (l *layout) drawn(p []point) {
	if len(p) < 2 {
		return
	}
	b := box{p[0].x, p[0].y, p[0].x, p[0].y}
	for _, q := range p {
		b = box{min(b.x0, q.x), min(b.y0, q.y), max(b.x1, q.x), max(b.y1, q.y)}
	}
	switch {
	case b.wide() < thin || b.high() < thin: // a line, or one drawn as a thin box
		l.rule(b)
	case closed(p) && small(b):
		l.squares = append(l.squares, b)
	default:
		l.sides(p)
	}
}

// small: b is the size of a box to tick, or of one for a letter.
func small(b box) bool {
	return b.wide() < 17 && b.high() < 17 && b.wide() > 4.5 && math.Abs(b.wide()-b.high()) < 0.3*b.high()
}

// sides adds the straight sides of a figure.
func (l *layout) sides(p []point) {
	if closed(p) {
		p = append(p[:len(p):len(p)], point{p[0].x, p[0].y, enums.FPDF_SEGMENT_LINETO})
	}
	for i, q := range p[1:] {
		if q.kind == enums.FPDF_SEGMENT_BEZIERTO {
			continue
		}
		if e := around(p[i].x, p[i].y, q.x, q.y); e.wide() < thin || e.high() < thin {
			l.rule(e)
		}
	}
}

// closed: the piece is a figure of four sides.
func closed(p []point) bool {
	return len(p) == 4 || len(p) == 5 && math.Abs(p[0].x-p[4].x) < 0.5 && math.Abs(p[0].y-p[4].y) < 0.5
}

func (l *layout) rule(b box) {
	switch {
	case b.wide() >= 4 && b.high() < thin:
		l.across = append(l.across, b)
	case b.high() >= 2.5 && b.wide() < thin:
		l.down = append(l.down, b)
	}
}
