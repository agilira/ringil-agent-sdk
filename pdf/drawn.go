// drawn.go: how large the pictures of a PDF are on its pages
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"context"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// extent is how large something is drawn, in points.
type extent struct{ wide, high float64 }

func (e extent) over(o extent) extent { return extent{max(e.wide, o.wide), max(e.high, o.high)} }

// unknown is how large something is when it cannot be told.
var unknown = extent{math.Inf(1), math.Inf(1)}

// sizing goes through what the pages draw, and through the drawings in it; and
// apart, through all else in the PDF, where how large is not told.
type sizing struct {
	ctx       context.Context
	f         *model.Context
	at        map[int]extent // the largest each picture is drawn, by its number
	elsewhere map[int]bool   // the pieces reached in some other way than drawn by a page
	pages     map[int]bool   // the pages, and the groups they are in
	beside    map[int]bool   // the drawings and the lists of names gone past by aside
	page      types.Dict     // the names of the page gone through
	on        map[int]int    // the dots of the pictures on that page, by their numbers
	crowded   map[int]bool   // the pages with more than the engine can hold
	bare      map[int]bool   // the drawings that draw no other thing: a logo on each page is read once
	steps     int
	read      int  // the bytes gone through
	unsure    bool // something was not understood: no size is good
}

// maxWithin bounds the drawings one in another, maxDrawn those gone through,
// and maxRead their bytes: one may be told to be in many.
const maxWithin, maxDrawn, maxRead = 8, 2_000_000, 512 << 20

// maxSeen is how many dots the pictures of a page have at most for the engine
// to draw them all: past some 79 million it leaves some out, and says nothing.
const maxSeen = 60_000_000

// drawnOn finds how large the pictures of f are drawn. The size of one reached
// also in some other way, such as from the look of a note, is unknown.
func drawnOn(ctx context.Context, f *model.Context) (*sizing, error) {
	d := &sizing{ctx: ctx, f: f, at: map[int]extent{}, elsewhere: map[int]bool{}, pages: map[int]bool{}, beside: map[int]bool{}, crowded: map[int]bool{}, bare: map[int]bool{}}
	if err := f.EnsurePageCount(); err != nil {
		return nil, err
	}
	var rest []types.Object
	for n := 1; n <= f.PageCount; n++ {
		page, at, _, err := f.PageDict(ctx, n, false)
		if err != nil {
			return nil, err
		}
		if page == nil || at == nil {
			d.unsure = true
			continue
		}
		d.pages[at.ObjectNumber.Value()] = true
		rest = append(rest, d.aside(page)...)
		rest = append(rest, d.groups(page)...)
		if err := d.onPage(page, n); err != nil {
			return nil, err
		}
	}
	root, err := f.Catalog()
	if err != nil {
		return nil, err
	}
	d.reach(append(rest, besidePages(root)...))
	return d, ctx.Err()
}

// groups is aside of the groups page is in, but for those gone past.
func (d *sizing) groups(page types.Dict) (rest []types.Object) {
	for up := page; ; {
		ref, _ := up["Parent"].(types.IndirectRef)
		group, _ := d.f.DereferenceDict(ref)
		if group == nil || d.pages[ref.ObjectNumber.Value()] {
			return rest
		}
		d.pages[ref.ObjectNumber.Value()] = true
		rest = append(rest, d.aside(group)...)
		up = group
	}
}

// besidePages is what the root of a PDF holds that may draw.
func besidePages(root types.Dict) (rest []types.Object) {
	for k, o := range root {
		if k != "StructTreeRoot" { // it tells of the pictures, and draws none
			rest = append(rest, o)
		}
	}
	return rest
}

// aside is all that a page, a group of pages or a drawing holds but for what
// through goes through: what it draws, by name.
func (d *sizing) aside(of types.Dict) (rest []types.Object) {
	for k, o := range of {
		switch k {
		case "Parent", "Contents":
		case "Resources":
			rest = append(rest, d.named(o)...)
		default:
			rest = append(rest, o)
		}
	}
	return rest
}

// named is aside of the list of names o.
func (d *sizing) named(o types.Object) (rest []types.Object) {
	if d.past(o) {
		return nil
	}
	names, _ := d.f.DereferenceDict(o)
	for k, o := range names {
		if k != "XObject" {
			rest = append(rest, o)
			continue
		}
		if !d.past(o) {
			rest = append(rest, d.things(o)...)
		}
	}
	return rest
}

// things is aside of the pictures and drawings in the list o.
func (d *sizing) things(o types.Object) (rest []types.Object) {
	all, _ := d.f.DereferenceDict(o)
	for _, o := range all {
		x := d.stream(o)
		switch {
		case x == nil:
		case kindOf(x) == "Image":
			rest = append(rest, x.Dict["Alternates"])
		case kindOf(x) != "Form":
			rest = append(rest, o)
		case !d.past(o):
			rest = append(rest, d.aside(x.Dict)...)
		}
	}
	return rest
}

// past: o was gone past already.
func (d *sizing) past(o types.Object) bool {
	ref, ok := o.(types.IndirectRef)
	if !ok {
		return false
	}
	n := ref.ObjectNumber.Value()
	was := d.beside[n]
	d.beside[n] = true
	return was
}

func (d *sizing) stream(o types.Object) *types.StreamDict {
	x, _, err := d.f.DereferenceStreamDict(o)
	if err != nil {
		return nil
	}
	return x
}

func kindOf(x *types.StreamDict) string {
	if k := x.Subtype(); k != nil {
		return *k
	}
	return ""
}

// reach marks all that is reached from rest, but for the pages.
func (d *sizing) reach(rest []types.Object) {
	for len(rest) > 0 && d.ctx.Err() == nil {
		o := rest[len(rest)-1]
		rest = rest[:len(rest)-1]
		switch o := o.(type) {
		case types.IndirectRef:
			rest = append(rest, d.reached(o)...)
		case types.Array:
			rest = append(rest, o...)
		case types.StreamDict:
			if draws(o) {
				d.borrows(o, o.Dict["Resources"])
			}
			rest = append(rest, o.Dict)
		case types.Dict:
			d.letters(o)
			for _, in := range o {
				rest = append(rest, in)
			}
		}
	}
}

// draws: x is a drawing, or one repeated to fill.
func draws(x types.StreamDict) bool {
	t, _ := x.Dict["PatternType"].(types.Integer)
	return kindOf(&x) == "Form" || t == 1
}

// reached marks the piece ref, and is what it holds; nothing the second time.
func (d *sizing) reached(ref types.IndirectRef) []types.Object {
	n := ref.ObjectNumber.Value()
	if d.pages[n] || d.elsewhere[n] {
		return nil
	}
	d.elsewhere[n] = true
	in, err := d.f.Dereference(ref) // it may be packed with others
	d.unsure = d.unsure || err != nil
	return []types.Object{in}
}

// letters looks at what the letters of o borrow, when it is a font that draws
// them.
func (d *sizing) letters(o types.Dict) {
	if k, _ := o["Subtype"].(types.Name); k != "Type3" {
		return
	}
	all, _ := d.f.DereferenceDict(o["CharProcs"])
	for _, l := range all {
		if x := d.stream(l); x != nil {
			d.borrows(*x, o["Resources"])
		}
	}
}

// borrows is unsure when x, whose names are own, draws something by one that is
// not in them: it is then the page's, for most that show PDFs.
func (d *sizing) borrows(x types.StreamDict, own types.Object) {
	names, _ := d.f.DereferenceDict(own)
	content, ok := d.content(x)
	if !ok {
		return
	}
	for t := (tokens{left: content}); ; {
		word, ok := t.next()
		if !ok {
			d.unsure = d.unsure || t.lost
			return
		}
		switch word {
		case "ID":
			t.image()
		case "Do":
			d.unsure = d.unsure || d.among(names, t.name) == nil
		default:
			d.unsure = d.unsure || !understood(word)
		}
	}
}

// content is what x draws; it is not kept unpacked.
func (d *sizing) content(x types.StreamDict) ([]byte, bool) {
	if d.unsure || d.ctx.Err() != nil {
		return nil, false
	}
	err := x.DecodeWithLimit(int64(min(maxPage, maxRead-d.read)) + 1) // 0 would be no limit
	d.read += len(x.Content)
	d.unsure = err != nil || d.read > maxRead
	return x.Content, !d.unsure
}

func (d *sizing) onPage(page types.Dict, n int) error {
	content, ok := contentsOf(d.f, page, d.content)
	d.unsure = d.unsure || !ok
	unit := float32(1)
	if v, err := d.f.DereferenceNumber(page["UserUnit"]); err == nil && v > 0 {
		unit = float32(v)
	}
	d.page, d.on = d.resources(page), map[int]int{}
	d.through(content, d.page, matrix{A: unit, D: unit}, 0)
	dots := 0
	for _, n := range d.on {
		dots += n
	}
	d.crowded[n] = dots > maxSeen
	return d.ctx.Err()
}

// resources are the names of page, or of the groups it is in.
func (d *sizing) resources(page types.Dict) types.Dict {
	for range maxUp {
		if with, _ := d.f.DereferenceDict(page["Resources"]); with != nil {
			return with
		}
		if page, _ = d.f.DereferenceDict(page["Parent"]); page == nil {
			break
		}
	}
	return nil
}

// maxUp bounds the groups of pages one in another.
const maxUp = 64

// called is what with calls so, or else the page.
func (d *sizing) called(name string, with types.Dict) types.Object {
	if o := d.among(with, name); o != nil {
		return o
	}
	return d.among(d.page, name)
}

// among is what names call so, nil for nothing.
func (d *sizing) among(names types.Dict, name string) types.Object {
	plain := func(s string) string {
		if p, err := types.DecodeName(s); err == nil {
			return p
		}
		return s
	}
	things, _ := d.f.DereferenceDict(names["XObject"])
	if o := things[name]; o != nil {
		return o
	}
	for k, o := range things {
		if plain(k) == plain(name) {
			return o
		}
	}
	return nil
}

// through follows content, that draws with these resources, where m puts it.
func (d *sizing) through(content []byte, with types.Dict, m matrix, depth int) {
	if depth > maxWithin {
		d.unsure = true
	}
	p := place{m: m}
	for t := (tokens{left: content}); !d.unsure; {
		word, ok := t.next()
		if !ok {
			d.unsure = t.lost
			return
		}
		switch word {
		case "ID":
			t.image()
		case "Do":
			d.thing(d.called(t.name, with), with, p.m, depth)
		default:
			d.unsure = !p.take(word)
		}
	}
}

// place is where a drawing is, as its words move it.
type place struct {
	m    matrix
	kept []matrix
	last []string // up to six words
}

// take is false when where word moves it is not understood.
func (p *place) take(word string) bool {
	good := understood(word)
	switch word {
	case "q":
		p.kept = append(p.kept, p.m)
	case "Q":
		if n := len(p.kept) - 1; n >= 0 {
			p.m, p.kept = p.kept[n], p.kept[:n]
		}
	case "cm":
		var by matrix
		by, good = matrixOf(p.last)
		p.m = by.then(p.m)
	}
	if p.last = append(p.last, word); len(p.last) > 6 {
		p.last = p.last[1:]
	}
	return good
}

// operators are all those a page is drawn with, but for the numbers.
var operators = func() map[string]bool {
	all := map[string]bool{}
	for w := range strings.FieldsSeq(`b B b* B* BDC BI BMC BT BX c cm CS cs d d0 d1 Do DP EMC ET EX f F f* G g gs h i ID j J K k l m M MP n q Q
		re RG rg ri s S SC sc SCN scn sh T* Tc Td TD Tf Tj TJ TL Tm Tr Ts Tw Tz v w W W* y ' " true false null`) {
		all[w] = true
	}
	return all
}()

// understood: word is one of those, or a number. Any other may be a word more
// to some that show PDFs, such as 100cm: nothing after it is sure.
func understood(word string) bool {
	return operators[word] || strings.Trim(word, "+-.0123456789") == ""
}

// matrixOf is the one the last six words say, if they do.
func matrixOf(words []string) (matrix, bool) {
	var v [6]float32
	if len(words) < len(v) {
		return matrix{A: 1, D: 1}, false
	}
	for i, w := range words[len(words)-len(v):] {
		n, err := strconv.ParseFloat(w, 32)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return matrix{A: 1, D: 1}, false
		}
		v[i] = float32(n)
	}
	return matrix{A: v[0], B: v[1], C: v[2], D: v[3], E: v[4], F: v[5]}, true
}

// thing is a picture drawn where m puts it, or a drawing gone through.
func (d *sizing) thing(o types.Object, with types.Dict, m matrix, depth int) {
	if d.steps++; d.steps > maxDrawn || d.ctx.Err() != nil {
		d.unsure = true
		return
	}
	x := d.stream(o)
	ref, ok := o.(types.IndirectRef)
	if x == nil || !ok {
		return // it draws nothing
	}
	switch n := ref.ObjectNumber.Value(); kindOf(x) {
	case "Image":
		d.picture(n, x, m)
	case "Form":
		d.drawing(n, x, with, m, depth)
	}
}

// picture is the picture x, by its number n, drawn where m puts it.
func (d *sizing) picture(n int, x *types.StreamDict, m matrix) {
	size := extent{math.Hypot(float64(m.A), float64(m.B)), math.Hypot(float64(m.C), float64(m.D))}
	if both := size.wide + size.high; math.IsNaN(both) || math.IsInf(both, 0) {
		d.unsure = true
		return
	}
	d.at[n] = d.at[n].over(size)
	wide, high := x.IntEntry("Width"), x.IntEntry("Height")
	if wide == nil || high == nil || *wide <= 0 || *high <= 0 {
		return
	}
	if *wide > maxSeen/(*high) {
		d.on[n] = maxSeen + 1
	} else {
		d.on[n] = *wide * *high
	}
}

// drawing goes through the drawing x, by its number n, that m puts there.
func (d *sizing) drawing(n int, x *types.StreamDict, with types.Dict, m matrix, depth int) {
	if own, _ := d.f.DereferenceDict(x.Dict["Resources"]); own != nil {
		with = own
	}
	if d.bare[n] {
		return
	}
	steps := d.steps
	if content, ok := d.content(*x); ok {
		d.through(content, with, d.matrix(x.Dict["Matrix"]).then(m), depth+1)
		d.bare[n] = steps == d.steps
	}
}

func (d *sizing) matrix(o types.Object) matrix {
	if o == nil {
		return matrix{A: 1, D: 1}
	}
	all, _ := d.f.DereferenceArray(o)
	words := make([]string, len(all))
	for i, o := range all {
		n, err := d.f.DereferenceNumber(o)
		if err != nil {
			d.unsure = true
			return matrix{A: 1, D: 1}
		}
		words[i] = strconv.FormatFloat(n, 'f', -1, 64)
	}
	m, ok := matrixOf(words)
	d.unsure = d.unsure || !ok
	return m
}

// of is how large the picture n may be drawn.
func (d *sizing) of(n int) extent {
	if e, ok := d.at[n]; ok && !d.unsure && !d.elsewhere[n] {
		return e
	}
	return unknown
}

// sorted are the numbers of the pieces of f, in order: a PDF is made lighter
// the same way each time.
func sorted(f *model.Context) []int {
	out := make([]int, 0, len(f.Table))
	for n := range f.Table {
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}
