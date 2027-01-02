// printed.go: a page a browser printed, with its links and its exact paper
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// Printed is a page as a browser printed it.
type Printed struct {
	Plain []byte
	// Marked is it printed again, the same but that each link, and each place
	// one goes to, is filled with a colour of its own (MarkColor): WebKit
	// writes no link in what it prints, and this tells where they are. None
	// when the browser wrote them itself.
	Marked []byte
	Links  []Link
	// Wide and High are the paper asked for, in points: a browser rounds it.
	Wide, High float64
	// Margins are those of the paper, in points: top, right, bottom, left.
	Margins [4]float64
	// Sizes are those of the pages, in points, each at the top left of its
	// paper, which is as large as the largest; none when they are all of it.
	// What is left out of each is taken away.
	Sizes [][2]float64
	// Pages is how many have something in them, 0 when not known: the room
	// under the last words may make one more, of nothing.
	Pages int
	// Own is the address the page was given at, gone by now: a link there, as
	// one to a page beside it, goes nowhere.
	Own string
}

// Link is a link of a printed page: what it is marked with, and the address it
// goes to or the mark of the place in the page.
type Link struct {
	Mark    int    `json:"mark"`
	Address string `json:"address,omitempty"`
	To      int    `json:"to,omitempty"`
}

const (
	// MaxMarks bounds the marks there are colours for.
	MaxMarks   = 20000
	markBlue   = 167
	maxAddress = 4096
	// offPaper is how much what was printed may differ from the paper asked
	// for, in points: a browser counts whole ones, and is given a little more.
	offPaper = 4
)

// MarkColor is the colour of a mark, from 1 to MaxMarks.
func MarkColor(mark int) (r, g, b int) { return mark >> 8, mark & 255, markBlue }

// markedAt is a place on a page.
type markedAt struct {
	page int
	box
}

// Finish is what was printed on the paper asked for, to the point, its links
// live. It says how many of them are not in it, their place not found.
func (p Printed) Finish(ctx context.Context) (data []byte, lost int, err error) {
	f, err := p.onPaper(ctx)
	if err != nil {
		return nil, 0, err
	}
	if lost, err = p.linked(ctx, f); err != nil {
		return nil, 0, err
	}
	if p.Pages > 0 && f.PageCount == p.Pages+1 {
		if err := p.shorter(ctx, f); err != nil {
			return nil, 0, err
		}
	}
	var out bytes.Buffer
	err = api.WriteContext(ctx, f, &out)
	data = out.Bytes()
	if err == nil && p.Sizes != nil {
		data = slimmed(ctx, data)
	}
	return data, lost, err
}

// slimmed is data with its pictures as fine as a printer needs: WebKit keeps
// every dot of a photo, and a typeface once for each page that has it. As it
// was, when that is not less, or a page would look another.
func slimmed(ctx context.Context, data []byte) []byte {
	l, err := opened(ctx, data, func(s *session) (l lighter, err error) {
		l.data, err = s.ground(lights[0])
		l.count, l.crowded, l.stuck, l.notes = s.count, s.crowded, s.stuck, s.notes
		return l, err
	})
	if err != nil || len(l.data) == 0 || len(l.data)*100 > len(data)*worth || !looksSame(ctx, data, l) {
		return data
	}
	return l.data
}

// glance is how long what was just printed is compared with what it is made
// lighter: it is of a browser that is known, not of anyone.
const glance = time.Second

func looksSame(ctx context.Context, data []byte, l lighter) bool {
	same, err := opened(ctx, data, func(s *session) (bool, error) {
		_, err := s.alike(data, l.data, l.crowded, glance)
		return err == nil, err
	})
	return same && err == nil
}

// onPaper is what was printed, when its paper is one.
func (p Printed) onPaper(ctx context.Context) (*model.Context, error) {
	if side := min(p.Wide, p.High); !(side > 0) || math.IsInf(max(p.Wide, p.High), 0) { // min is NaN when one is
		return nil, fmt.Errorf("invalid paper size")
	}
	for _, s := range p.Sizes {
		if side := min(s[0], s[1]); !(side > 0) || math.IsInf(max(s[0], s[1]), 0) {
			return nil, fmt.Errorf("invalid paper size")
		}
	}
	return counted(ctx, p.Plain)
}

// linked gives f its paper and its links, and takes out the title that is only
// its address.
func (p Printed) linked(ctx context.Context, f *model.Context) (lost int, err error) {
	on, err := p.fit(ctx, f)
	if err != nil {
		return 0, err
	}
	if p.Marked != nil && len(p.Links) > 0 {
		lost, err = p.link(ctx, f, on)
	} else {
		lost, err = p.unlink(ctx, f)
	}
	if err != nil {
		return 0, err
	}
	return lost, p.untitled(f)
}

// counted is data as pdfcpu reads it, its pages counted.
func counted(ctx context.Context, data []byte) (*model.Context, error) {
	conf, err := api.LoadConfiguration(api.ConfigurationOptions{Mode: api.ConfigurationModeStateless})
	if err != nil {
		return nil, err
	}
	f, err := api.ReadContext(ctx, bytes.NewReader(data), conf)
	if err != nil {
		return nil, err
	}
	return f, f.EnsurePageCount()
}

// fit gives the pages the size asked for, and says how each was moved for it:
// as wide as the paper, from its top, what there is too much of at the bottom.
func (p Printed) fit(ctx context.Context, f *model.Context) (on []matrix, err error) {
	for n := 1; n <= f.PageCount; n++ {
		page, _, up, err := f.PageDict(ctx, n, false)
		if err != nil {
			return nil, err
		}
		is := up.MediaBox
		if is == nil || is.Width() <= 0 || is.Height() <= 0 || max(math.Abs(is.Width()-p.Wide), math.Abs(is.Height()-p.High)) > offPaper+p.High/50 {
			return nil, fmt.Errorf("page %d is not on the paper asked for", n)
		}
		m := p.whole(f, page, *is)
		wide, high := p.sizeOf(n)
		m.F -= float32(p.High - high)
		on = append(on, m)
		page["MediaBox"] = types.NewNumberArray(0, 0, wide, high)
		delete(page, "CropBox")
		if err := within(f, page, fmt.Sprintf("q %.6f 0 0 %.6f %.4f %.4f cm\n", m.A, m.D, m.E, m.F)); err != nil {
			return nil, err
		}
		if err := moved(f, page, m); err != nil {
			return nil, err
		}
	}
	return on, nil
}

// sizeOf is how large page n is to be.
func (p Printed) sizeOf(n int) (wide, high float64) {
	if n > len(p.Sizes) {
		return p.Wide, p.High
	}
	return min(p.Sizes[n-1][0], p.Wide), min(p.Sizes[n-1][1], p.High)
}

// whole is how a page of size is moved to fill the paper. The Mac draws in
// whole points, what is less left white: its part is made what the margins
// leave, or a colour to the edges would not get there.
func (p Printed) whole(f *model.Context, page types.Dict, size types.Rectangle) matrix {
	to := box{p.Margins[3], p.Margins[2], p.Wide - p.Margins[1], p.High - p.Margins[0]}
	if of, ok := drawnIn(f, page); ok && of.wide() > 0 && of.high() > 0 {
		x, y := to.wide()/of.wide(), to.high()/of.high()
		if max(math.Abs(x-1), math.Abs(y-1)) < 0.02 {
			return matrix{A: float32(x), D: float32(y), E: float32(to.x0 - x*of.x0), F: float32(to.y0 - y*of.y0)}
		}
	}
	if bytes.Contains(p.Plain, []byte("Skia/PDF")) {
		return p.pixels(size)
	}
	by := p.Wide / size.Width()
	return matrix{A: float32(by), D: float32(by), E: float32(-by * size.LL.X), F: float32(p.High - by*size.UR.Y)}
}

// pixels is how a page by Chromium is moved to fill the paper. It draws in
// whole pixels, on a paper of whole points: what is as tall as the paper asked
// for is as many pixels as that is, rounded, and a white thread would be left
// under it (Windows, CI 1/1).
func (p Printed) pixels(size types.Rectangle) matrix {
	const px = 0.75
	x, y := p.Wide/(px*math.Round(p.Wide/px)), p.High/(px*math.Round(p.High/px))
	return matrix{A: float32(x), D: float32(y), E: float32(-x * size.LL.X), F: float32(p.High - y*size.UR.Y)}
}

// macPage is how a page that the Mac drew begins: all in a place of its own.
var macPage = regexp.MustCompile(`^\s*q\s+Q\s+q\s+([-.\d]+)\s+([-.\d]+)\s+([-.\d]+)\s+([-.\d]+)\s+re\s+W\s+n\s`)

func drawnIn(f *model.Context, page types.Dict) (b box, ok bool) {
	data, ok := contentsOf(f, page, func(x types.StreamDict) ([]byte, bool) {
		err := x.DecodeWithLimit(maxPage)
		return x.Content, err == nil
	})
	m := macPage.FindSubmatch(data)
	if !ok || m == nil {
		return b, false
	}
	var at [4]float64
	for i := range at {
		var err error
		if at[i], err = strconv.ParseFloat(string(m[i+1]), 64); err != nil {
			return b, false
		}
	}
	return box{at[0], at[1], at[0] + at[2], at[1] + at[3]}, true
}

// linksOf are the links a page has already, by a browser that writes them.
func linksOf(f *model.Context, page types.Dict) (all types.Array, links []types.Dict, err error) {
	if all, err = f.DereferenceArray(page["Annots"]); err != nil {
		return nil, nil, err
	}
	for _, o := range all {
		d, err := f.DereferenceDict(o)
		if err != nil {
			return nil, nil, err
		}
		links = append(links, d)
	}
	return all, links, nil
}

// moved has the links of the page go with what it draws. Where in a page they
// go to is left: it is off by less than a line.
func moved(f *model.Context, page types.Dict, m matrix) error {
	_, links, err := linksOf(f, page)
	if err != nil {
		return err
	}
	for _, d := range links {
		r, err := f.DereferenceArray(d["Rect"])
		if err != nil || len(r) != 4 {
			return errCircle
		}
		var at [4]float64
		for i, x := range r {
			if at[i], err = f.DereferenceNumber(x); err != nil {
				return err
			}
		}
		to := around(at[0], at[1], at[2], at[3]).through(m)
		d["Rect"] = types.NewNumberArray(to.x0, to.y0, to.x1, to.y1)
		delete(d, "QuadPoints")
	}
	return nil
}

// unlink takes out the links the browser wrote that go nowhere for others, and
// says how many they were.
func (p Printed) unlink(ctx context.Context, f *model.Context) (lost int, err error) {
	for n := 1; n <= f.PageCount; n++ {
		page, _, _, err := f.PageDict(ctx, n, false)
		if err != nil {
			return 0, err
		}
		all, links, err := linksOf(f, page)
		if err != nil {
			return 0, err
		}
		kept := types.Array{}
		for i, d := range links {
			if p.ours(f, d) {
				lost++
				for _, k := range []string{"A", "PA", "Contents"} { // what the pages are made of (StructTreeRoot) still has it
					delete(d, k)
				}
				continue
			}
			if err := direct(f, d); err != nil {
				return 0, err
			}
			kept = append(kept, all[i])
		}
		if len(kept) < len(all) {
			page["Annots"] = kept
		}
	}
	return lost, nil
}

// direct has a link that goes to a place by its name go there by itself: put
// with other pages, two places may have one name.
func direct(f *model.Context, link types.Dict) error {
	name, ok := link["Dest"].(types.Name)
	if !ok {
		return nil
	}
	root, err := f.Catalog()
	if err != nil {
		return err
	}
	all, err := f.DereferenceDict(root["Dests"])
	if err != nil {
		return err
	}
	if to, ok := all.Find(name.Value()); ok {
		link["Dest"] = to
	}
	return nil
}

// untitled takes out the title a browser gives a page that has none: the
// address it was given at.
func (p Printed) untitled(f *model.Context) error {
	_, at, _ := strings.Cut(p.Own, "//")
	if f.Info == nil || at == "" {
		return nil
	}
	info, err := f.DereferenceDict(*f.Info)
	if err != nil || info == nil {
		return err
	}
	title, err := f.DereferenceStringOrHexLiteral(info["Title"], model.V10, nil)
	if err == nil && strings.Contains(title, at) {
		delete(info, "Title")
		f.Title = ""
	}
	return nil
}

// ours: the link goes to the page's own address, or to what is no address of
// the web's: a file's would say the user's folders (audit 1/1).
func (p Printed) ours(f *model.Context, link types.Dict) bool {
	does, err := f.DereferenceDict(link["A"])
	if err != nil || does == nil {
		return false
	}
	to, err := f.DereferenceStringOrHexLiteral(does["URI"], model.V10, nil)
	if err != nil || to == "" {
		return does["URI"] != nil || !goesInside(does)
	}
	u, err := url.Parse(to)
	return err != nil || !outside(u) || p.Own != "" && strings.HasPrefix(to, p.Own)
}

// goesInside: the action goes to a place of the PDF itself.
func goesInside(does types.Dict) bool {
	s := does.NameEntry("S")
	return s != nil && *s == "GoTo"
}

// within has before, that begins with a q, come before all that page draws.
func within(f *model.Context, page types.Dict, before string) error {
	first, err := f.StreamDictIndRef([]byte(before))
	if err != nil {
		return err
	}
	last, err := f.StreamDictIndRef([]byte("\nQ\n"))
	if err != nil {
		return err
	}
	return wrap(f, page, *first, *last)
}

// empty: the last page printed says and shows nothing.
func (p Printed) empty(ctx context.Context) (bool, error) {
	return with(ctx, bytes.NewReader(p.Plain), int64(len(p.Plain)), func(s *session) (bare bool, err error) {
		err = s.open(s.count, func(page requests.Page) error {
			bare, err = s.bare(page)
			return err
		})
		return bare, err
	})
}

// shorter takes the last page out of f, when it is empty.
func (p Printed) shorter(ctx context.Context, f *model.Context) error {
	if empty, err := p.empty(ctx); err != nil || !empty {
		return err
	}
	last, err := f.PageDictIndRef(ctx, f.PageCount)
	if err != nil {
		return err
	}
	d, err := f.DereferenceDict(*last)
	if err != nil {
		return err
	}
	for deep := 0; d["Parent"] != nil; deep++ {
		if deep > maxDepth {
			return errCircle
		}
		if d, last, err = oneLess(f, d["Parent"], last); err != nil {
			return err
		}
	}
	f.PageCount--
	return nil
}

// oneLess has one page less in those under up, and goes, when there is one, out
// of them: it gives up, and what goes from over it, up itself once it has none.
func oneLess(f *model.Context, up types.Object, goes *types.IndirectRef) (types.Dict, *types.IndirectRef, error) {
	d, err := f.DereferenceDict(up)
	if err != nil {
		return nil, nil, err
	}
	kids, err := f.DereferenceArray(d["Kids"])
	n := d.IntEntry("Count")
	if err != nil || n == nil {
		return nil, nil, errCircle
	}
	d["Count"] = types.Integer(*n - 1)
	if goes == nil {
		return d, nil, nil
	}
	kids = slices.DeleteFunc(kids, func(o types.Object) bool { return o == types.Object(*goes) })
	d["Kids"] = kids
	if own, ok := up.(types.IndirectRef); ok && len(kids) == 0 {
		return d, &own, nil
	}
	return d, nil, nil
}

// bare: nothing is on the page but colours.
func (s *session) bare(page requests.Page) (bool, error) {
	count, err := s.in.FPDFPage_CountObjects(&requests.FPDFPage_CountObjects{Page: page})
	if err != nil {
		return false, err
	}
	for i := range count.Count {
		o, err := s.in.FPDFPage_GetObject(&requests.FPDFPage_GetObject{Page: page, Index: i})
		if err != nil {
			return false, err
		}
		kind, err := s.in.FPDFPageObj_GetType(&requests.FPDFPageObj_GetType{PageObject: o.PageObject})
		if err != nil || kind.Type != enums.FPDF_PAGEOBJ_PATH {
			return false, err
		}
	}
	return true, nil
}

// link writes the links on the pages.
func (p Printed) link(ctx context.Context, f *model.Context, on []matrix) (lost int, err error) {
	where, pages, err := p.marks(ctx)
	if err != nil {
		return 0, err
	}
	if pages != f.PageCount { // the marks moved something: no link is better than one in the wrong place
		return len(p.Links), nil
	}
	for _, l := range p.Links {
		does, err := l.action(ctx, f, where[l.To], on)
		if err != nil {
			return 0, err
		}
		if does == nil || where[l.Mark] == nil {
			lost++
			continue
		}
		for _, s := range outermost(where[l.Mark]) {
			if err := s.write(ctx, f, does, on[s.page-1]); err != nil {
				return 0, err
			}
		}
	}
	return lost, nil
}

// action is what a click on the link does, nil for one that goes nowhere.
func (l Link) action(ctx context.Context, f *model.Context, to []markedAt, on []matrix) (types.Dict, error) {
	if l.To == 0 {
		u, err := url.Parse(l.Address)
		if err != nil || len(l.Address) > maxAddress || !outside(u) {
			return nil, nil
		}
		return types.Dict{"Type": types.Name("Action"), "S": types.Name("URI"), "URI": types.NewHexLiteral([]byte(ascii(u.String())))}, nil
	}
	if len(to) == 0 {
		return nil, nil
	}
	first := slices.MinFunc(to, func(a, b markedAt) int { return cmp.Or(a.page-b.page, cmp.Compare(b.y1, a.y1)) })
	page, err := f.PageDictIndRef(ctx, first.page)
	if err != nil {
		return nil, err
	}
	top := types.Float(first.through(on[first.page-1]).y1)
	return types.Dict{"Type": types.Name("Action"), "S": types.Name("GoTo"), "D": types.Array{*page, types.Name("XYZ"), nil, top, nil}}, nil
}

// outside: u goes out of the computer, and not to a file or a script.
func outside(u *url.URL) bool {
	return slices.Contains([]string{"http", "https", "mailto", "tel"}, strings.ToLower(u.Scheme))
}

// ascii is an address as a PDF has it: its other letters by their bytes.
func ascii(address string) string {
	var out strings.Builder
	for _, b := range []byte(address) {
		if b <= ' ' || b >= 0x7f {
			fmt.Fprintf(&out, "%%%02X", b)
			continue
		}
		out.WriteByte(b)
	}
	return out.String()
}

// outermost are the places of a link without those in another of them, as a
// picture in its line.
func outermost(all []markedAt) (out []markedAt) {
	for i, s := range all {
		within := func(o markedAt) bool {
			return o.page == s.page && o.x0 <= s.x0+1 && o.y0 <= s.y0+1 && o.x1 >= s.x1-1 && o.y1 >= s.y1-1
		}
		if !slices.ContainsFunc(out, within) && !slices.ContainsFunc(all[i+1:], within) {
			out = append(out, s)
		}
	}
	return out
}

// write puts a link there, moved with its page.
func (s markedAt) write(ctx context.Context, f *model.Context, does types.Dict, on matrix) error {
	page, _, _, err := f.PageDict(ctx, s.page, false)
	if err != nil {
		return err
	}
	all, err := f.DereferenceArray(page["Annots"])
	if err != nil {
		return err
	}
	at := s.through(on)
	link, err := f.IndRefForNewObject(types.Dict{
		"Type": types.Name("Annot"), "Subtype": types.Name("Link"), "F": types.Integer(4), // printed with the page
		"Rect":   types.NewNumberArray(at.x0, at.y0, at.x1, at.y1),
		"Border": types.NewIntegerArray(0, 0, 0), "A": does,
	})
	if err != nil {
		return err
	}
	page["Annots"] = append(all, *link)
	return nil
}

// marks finds the marks, and says how many pages there are.
func (p Printed) marks(ctx context.Context) (where map[int][]markedAt, pages int, err error) {
	where = map[int][]markedAt{}
	for _, l := range p.Links {
		for _, mark := range []int{l.Mark, l.To} {
			if mark > 0 && mark <= MaxMarks {
				where[mark] = nil
			}
		}
	}
	pages, err = with(ctx, bytes.NewReader(p.Marked), int64(len(p.Marked)), func(s *session) (int, error) {
		for n := 1; n <= s.count; n++ {
			if err := s.open(n, func(page requests.Page) error { return s.marksOn(page, n, where) }); err != nil {
				return 0, err
			}
		}
		return s.count, nil
	})
	return where, pages, err
}

func (s *session) marksOn(page requests.Page, n int, where map[int][]markedAt) error {
	count, err := s.in.FPDFPage_CountObjects(&requests.FPDFPage_CountObjects{Page: page})
	if err != nil {
		return err
	}
	for i := range count.Count {
		o, err := s.in.FPDFPage_GetObject(&requests.FPDFPage_GetObject{Page: page, Index: i})
		if err != nil {
			return err
		}
		if err := s.marksIn(o.PageObject, matrix{A: 1, D: 1}, n, where, 0); err != nil {
			return err
		}
	}
	return nil
}

// marksIn finds the marks in o, of page n, m being what turns its points into
// the page's: what is half transparent is in a piece of its own.
func (s *session) marksIn(o references.FPDF_PAGEOBJECT, m matrix, n int, where map[int][]markedAt, depth int) error {
	kind, err := s.in.FPDFPageObj_GetType(&requests.FPDFPageObj_GetType{PageObject: o})
	if err != nil {
		return err
	}
	if kind.Type == enums.FPDF_PAGEOBJ_PATH {
		return s.markAt(o, m, n, where)
	}
	if kind.Type != enums.FPDF_PAGEOBJ_FORM || depth == maxNested {
		return nil
	}
	return s.marksWithin(o, m, n, where, depth)
}

// marksWithin finds them in the things the piece o is made of.
func (s *session) marksWithin(o references.FPDF_PAGEOBJECT, m matrix, n int, where map[int][]markedAt, depth int) error {
	own, err := s.in.FPDFPageObj_GetMatrix(&requests.FPDFPageObj_GetMatrix{PageObject: o})
	if err != nil {
		return err
	}
	count, err := s.in.FPDFFormObj_CountObjects(&requests.FPDFFormObj_CountObjects{PageObject: o})
	if err != nil {
		return err
	}
	for i := range count.Count {
		in, err := s.in.FPDFFormObj_GetObject(&requests.FPDFFormObj_GetObject{PageObject: o, Index: uint64(i)}) // #nosec G115 -- a count
		if err != nil {
			return err
		}
		if err := s.marksIn(in.PageObject, matrix(own.Matrix).then(m), n, where, depth+1); err != nil {
			return err
		}
	}
	return nil
}

// markAt takes the path o when it is a mark.
func (s *session) markAt(o references.FPDF_PAGEOBJECT, m matrix, n int, where map[int][]markedAt) error {
	c, err := s.in.FPDFPageObj_GetFillColor(&requests.FPDFPageObj_GetFillColor{PageObject: o})
	if err != nil || c.FillColor.B != markBlue { // it has none
		return nil
	}
	mark := int(c.FillColor.R)<<8 + int(c.FillColor.G) // #nosec G115 -- colours
	if _, known := where[mark]; !known {
		return nil
	}
	b, err := s.in.FPDFPageObj_GetBounds(&requests.FPDFPageObj_GetBounds{PageObject: o})
	if err != nil {
		return err
	}
	x0, y0, x1, y1 := float64(b.Left), float64(b.Bottom), float64(b.Right), float64(b.Top)
	one := around(x0, y0, x1, y1).through(m)
	ax, ay := m.of(x0, y1)
	bx, by := m.of(x1, y0)
	other := around(ax, ay, bx, by)
	where[mark] = append(where[mark], markedAt{n, box{min(one.x0, other.x0), min(one.y0, other.y0), max(one.x1, other.x1), max(one.y1, other.y1)}})
	return nil
}
