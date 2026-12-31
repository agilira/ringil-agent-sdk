// scan.go: the lines and boxes of a scanned page, found in its pixels
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"image"
	"image/color"
	"image/draw"
	"slices"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/requests"
)

const (
	// scale is the pixels a point is drawn in, to be looked at.
	scale = 2
	// thick is the most a line is thick, and gap the most between its
	// dots, in pixels.
	thick, gap = 5, 6
	// maxScanned is how many scanned pages are looked at in one reading.
	maxScanned = 12
)

// isScan: a picture covers the page, open as page.
func (s *session) isScan(page requests.Page, l *layout) (bool, error) {
	count, err := s.in.FPDFPage_CountObjects(&requests.FPDFPage_CountObjects{Page: page})
	if err != nil {
		return false, err
	}
	for i := range min(count.Count, 40) {
		o, err := s.in.FPDFPage_GetObject(&requests.FPDFPage_GetObject{Page: page, Index: i})
		if err != nil {
			return false, err
		}
		kind, err := s.in.FPDFPageObj_GetType(&requests.FPDFPageObj_GetType{PageObject: o.PageObject})
		if err != nil || kind.Type != enums.FPDF_PAGEOBJ_IMAGE {
			continue
		}
		b, err := s.in.FPDFPageObj_GetBounds(&requests.FPDFPageObj_GetBounds{PageObject: o.PageObject})
		if err != nil {
			continue
		}
		if at := around(float64(b.Left), float64(b.Bottom), float64(b.Right), float64(b.Top)); at.wide()*at.high() > 0.6*l.wide*l.high {
			return true, nil
		}
	}
	return false, nil
}

// pixelsOf adds to l the lines and boxes seen in a scanned page, and what is
// written on it as letters not known.
func (s *session) pixelsOf(page requests.Page, l *layout) error {
	m, err := s.drawnAt(page, int(l.wide*scale), int(l.high*scale))
	if err != nil {
		return err
	}
	look := inkOf(m)
	l.slope = look.slope()
	look.boxes(l)
	look.lines(l)
	for _, p := range look.pieces() {
		if p.box.Dx() > 1 && p.box.Dy() > 1 {
			b := look.seen(p.box, l)
			l.glyphs = append(l.glyphs, glyph{box: b, base: b.y0, size: b.high()})
		}
	}
	return nil
}

// drawnAt is the page as it is seen, within that many pixels.
func (s *session) drawnAt(page requests.Page, wide, high int) (*image.RGBA, error) {
	got, err := s.in.RenderPageInPixels(&requests.RenderPageInPixels{Page: page, Width: wide, Height: high, RenderFlags: enums.FPDF_RENDER_FLAG_ANNOT})
	if err != nil {
		return nil, err
	}
	out := image.NewRGBA(got.Result.RenderedImage.Bounds())
	draw.Draw(out, out.Rect, got.Result.RenderedImage, out.Rect.Min, draw.Src) // its pixels are the engine's
	if !s.stopped.Load() {
		got.Cleanup()
	}
	return out, nil
}

// ink says which points of a page are written on.
type ink struct {
	wide, high int
	on         []bool
	grey       []uint8 // how light each is
}

// under gives do the points of k in b, of the page l.
func (k *ink) under(b box, l *layout, do func(int)) {
	x, y := float64(k.wide)/l.wide, float64(k.high)/l.high
	for i := max(0, int((l.high-b.y1)*y)); i < min(k.high, int((l.high-b.y0)*y)); i++ {
		for j := max(0, int(b.x0*x)); j < min(k.wide, int(b.x1*x)); j++ {
			do(i*k.wide + j)
		}
	}
}

// inkOf takes for ink what is clearly darker than the paper, that is the
// middle one of its points.
func inkOf(m *image.RGBA) *ink {
	k := &ink{wide: m.Rect.Dx(), high: m.Rect.Dy()}
	k.on = make([]bool, k.wide*k.high)
	k.grey = make([]uint8, len(k.on))
	grey := k.grey
	var many [256]int
	for i := range grey {
		p := m.Pix[i*4:]
		grey[i] = color.GrayModel.Convert(color.RGBA{p[0], p[1], p[2], 255}).(color.Gray).Y
		many[grey[i]]++
	}
	paper, seen := 0, 0
	for ; paper < 255 && seen < len(grey)/2; paper++ {
		seen += many[paper]
	}
	for i, g := range grey {
		k.on[i] = int(g) < paper*7/10
	}
	return k
}

func (k *ink) at(x, y int) bool {
	return x >= 0 && y >= 0 && x < k.wide && y < k.high && k.on[y*k.wide+x]
}

// turned is k with its rows for columns.
func (k *ink) turned() *ink {
	out := &ink{wide: k.high, high: k.wide, on: make([]bool, len(k.on)), grey: make([]uint8, len(k.on))}
	for y := range k.high {
		for x := range k.wide {
			out.on[x*out.wide+y] = k.on[y*k.wide+x]
			if k.grey != nil {
				out.grey[x*out.wide+y] = k.grey[y*k.wide+x]
			}
		}
	}
	return out
}

// seen is the place of b on the page, were it straight.
func (k *ink) seen(b image.Rectangle, l *layout) box {
	x, y := l.wide/float64(k.wide), l.high/float64(k.high)
	at := box{float64(b.Min.X) * x, l.high - float64(b.Max.Y)*y, float64(b.Max.X) * x, l.high - float64(b.Min.Y)*y}
	return at.moved(l.slope * at.x0)
}

// moved is b so much higher.
func (b box) moved(up float64) box { return box{b.x0, b.y0 + up, b.x1, b.y1 + up} }

// slope is how much the lines of k go down for each point to the right, the
// middle one of those long enough to tell: a sheet lies askew on the glass.
func (k *ink) slope() float64 {
	var all []float64
	for _, p := range k.thin(30, gap).pieces() {
		if _, ok := p.line(k.wide); ok && p.box.Dx() >= 150 {
			all = append(all, p.slope(k.wide))
		}
	}
	if len(all) == 0 {
		return 0
	}
	slices.Sort(all)
	return all[len(all)/2]
}

// slope is that from the first quarter of the line to the last.
func (p inkSpot) slope(wide int) float64 {
	part := p.box.Dx() / 4
	var y, n [2]float64
	for _, i := range p.at {
		end := 0
		switch far := i%wide - p.box.Min.X; {
		case far >= 3*part:
			end = 1
		case far >= part:
			continue
		}
		y[end] += float64(i / wide)
		n[end]++
	}
	if part == 0 || n[0] == 0 || n[1] == 0 {
		return 0
	}
	return (y[1]/n[1] - y[0]/n[0]) / float64(3*part)
}

// inkSpot is a piece of ink: its points touch one another.
type inkSpot struct {
	box image.Rectangle
	at  []int
}

// pieces are those of k.
func (k *ink) pieces() []inkSpot {
	var out []inkSpot
	done := make([]bool, len(k.on))
	for i, on := range k.on {
		if on && !done[i] {
			out = append(out, k.piece(i, done))
		}
	}
	return out
}

func (k *ink) piece(from int, done []bool) inkSpot {
	p := inkSpot{at: []int{from}}
	done[from] = true
	for n := 0; n < len(p.at); n++ {
		x, y := p.at[n]%k.wide, p.at[n]/k.wide
		p.box = p.box.Union(image.Rect(x, y, x+1, y+1))
		for d := range 9 {
			nx, ny := x+d%3-1, y+d/3-1
			if i := ny*k.wide + nx; k.at(nx, ny) && !done[i] {
				done[i] = true
				p.at = append(p.at, i)
			}
		}
	}
	return p
}

// boxes adds the small boxes to l, and takes them off.
func (k *ink) boxes(l *layout) {
	fine, upright := k.fine(), k.turned().fine().turned()
	for i, on := range upright.on {
		fine.on[i] = fine.on[i] || on
	}
	for _, p := range fine.pieces() {
		if b := k.seen(p.box, l); small(b) && fine.cornered(p.box) && p.hollow(k.wide) {
			l.squares = append(l.squares, b)
			for _, i := range p.at {
				k.on[i] = false
			}
		}
	}
}

// cornered: b has ink in its four corners, that a letter has not.
func (k *ink) cornered(b image.Rectangle) bool {
	for _, c := range []image.Point{b.Min, {X: b.Max.X - 2, Y: b.Min.Y}, {X: b.Min.X, Y: b.Max.Y - 2}, {X: b.Max.X - 2, Y: b.Max.Y - 2}} {
		if !k.at(c.X, c.Y) && !k.at(c.X+1, c.Y) && !k.at(c.X, c.Y+1) && !k.at(c.X+1, c.Y+1) {
			return false
		}
	}
	return true
}

// hollow: the piece is the four sides of a box, with nothing in it.
func (p inkSpot) hollow(wide int) bool {
	var sides [4]map[int]bool
	for i := range sides {
		sides[i] = map[int]bool{}
	}
	for _, i := range p.at {
		x, y := i%wide, i/wide
		far := []int{x - p.box.Min.X, p.box.Max.X - 1 - x, y - p.box.Min.Y, p.box.Max.Y - 1 - y}
		near := false
		for side, d := range far {
			if d < thick-1 {
				near = true
			}
			if d < 2 { // a box's side is straight, a letter's round
				sides[side][[]int{y, y, x, x}[side]] = true
			}
		}
		if !near {
			return false
		}
	}
	least := 9 * min(p.box.Dx(), p.box.Dy()) / 10
	return !slices.ContainsFunc(sides[:], func(s map[int]bool) bool { return len(s) < least })
}

// lines adds to l the lines from side to side, dotted too, and those from top
// to bottom, and takes them off.
func (k *ink) lines(l *layout) {
	turned, fine := k.turned(), k.fine()
	across, down := fine.thin(30, gap), turned.fine().thin(14, 0)
	for _, p := range across.pieces() {
		if b, ok := p.line(k.wide); ok && !k.inWords(p, fine) {
			at := k.seen(b, l)
			l.across = append(l.across, box{at.x0, at.y0, at.x1, at.y0})
		}
	}
	for _, p := range down.pieces() {
		if b, ok := p.line(turned.wide); ok {
			at := k.seen(image.Rect(b.Min.Y, b.Min.X, b.Max.Y, b.Max.X), l)
			l.down = append(l.down, box{at.x0, at.y0, at.x0, at.y1})
		}
	}
	k.without(across)
	turned = down.turned()
	k.without(turned)
}

// inWords: the line p, of lines, is a slice of a row of small letters: it is
// broken, as dots are, but the letters go on over it or under it, or are all
// in it.
func (k *ink) inWords(p inkSpot, lines *ink) bool {
	on, tall, over, under := 0, 0, 0, 0
	for x := p.box.Min.X; x < p.box.Max.X; x++ {
		from, to := lines.column(x, p.box.Min.Y, p.box.Max.Y)
		if from < to {
			on++
		}
		if to-from > 3 {
			tall++
		}
		if a, b := k.column(x, p.box.Min.Y-10, p.box.Min.Y-1); a < b {
			over++
		}
		if a, b := k.column(x, p.box.Max.Y+1, p.box.Max.Y+10); a < b {
			under++
		}
	}
	all := p.box.Dx()
	return 100*on < 99*all && (5*max(over, under) > 2*all || 5*tall > all)
}

// column is where the ink of the column x starts and ends, from a row to
// another.
func (k *ink) column(x, from, to int) (first, end int) {
	for y := from; y < to; y++ {
		if !k.at(x, y) {
			continue
		}
		if end == 0 {
			first = y
		}
		end = y + 1
	}
	return first, end
}

// fine is k with what is darker than right over and under it: a line thin and
// grey is lighter than ink is, once scanned.
func (k *ink) fine() *ink {
	out := &ink{wide: k.wide, high: k.high, on: slices.Clone(k.on)}
	const far = 3
	for i := far * k.wide; i < len(k.on)-far*k.wide; i++ {
		around := min(k.grey[i-far*k.wide], k.grey[i+far*k.wide])
		out.on[i] = out.on[i] || int(k.grey[i]) < int(around)*9/10
	}
	return out
}

func (k *ink) without(o *ink) {
	for i, on := range o.on {
		k.on[i] = k.on[i] && !on
	}
}

// line is where the piece is, at its beginning when it slopes a little.
func (p inkSpot) line(wide int) (image.Rectangle, bool) {
	if p.box.Dy() > thick+p.box.Dx()/25 {
		return p.box, false
	}
	low := p.box.Min.Y
	for _, i := range p.at {
		if i%wide < p.box.Min.X+p.box.Dx()/4+1 {
			low = max(low, i/wide+1)
		}
	}
	return image.Rect(p.box.Min.X, low-1, p.box.Max.X, low), true
}

// thin are the rows of ink at least long, with holes of no more than hole,
// that are thin all along: not a slice of what is written.
func (k *ink) thin(long, hole int) *ink {
	out := &ink{wide: k.wide, high: k.high, on: make([]bool, len(k.on))}
	for y := range k.high {
		for x := 0; x < k.wide; x++ {
			if !k.at(x, y) {
				continue
			}
			end := k.rowFrom(x, y, hole)
			if end-x >= long && k.isThin(x, end, y) {
				for i := x; i < end; i++ {
					out.on[y*k.wide+i] = true
				}
			}
			x = end
		}
	}
	return out
}

// rowFrom is where the row of ink that starts at x ends.
func (k *ink) rowFrom(x, y, hole int) int {
	end := x + 1
	for i := x + 1; i < k.wide && i-end <= hole; i++ {
		if k.at(i, y) {
			end = i + 1
		}
	}
	return end
}

// isThin: the row is of no more than thick points, at nearly each of its own.
func (k *ink) isThin(x, end, y int) bool {
	all, fat := 0, 0
	for i := x; i < end; i++ {
		if !k.at(i, y) {
			continue
		}
		all++
		tall := 1
		for d := 1; d <= thick && k.at(i, y-d); d++ {
			tall++
		}
		for d := 1; d <= thick && k.at(i, y+d); d++ {
			tall++
		}
		if tall > thick {
			fat++
		}
	}
	return 4*fat <= all // the walls of boxes stand on it
}
