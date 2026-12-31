// pictures.go: the pictures in a PDF made no finer than is seen
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"bytes"
	"compress/zlib"
	"context"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"math"
	"runtime"
	"slices"
	"sync"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"github.com/agilira/ringil-agent-sdk/internal/picture"
)

const (
	// maxDots bounds a picture made lighter, a larger one stays as it is, and
	// all those in hand at once: some 300 MB of memory. A JPEG that comes
	// finer and finer takes heavy times as much.
	maxDots = 40_000_000
	// hands is how many pictures are made lighter at once.
	hands = 4
	heavy = 2
	// fewColors is what a drawing has at most: a JPEG would dirty its edges.
	fewColors = 1024
)

// inside is a picture in a PDF, as it was: each try starts from it.
type inside struct {
	entry      *model.XRefTableEntry
	was        types.StreamDict
	wide, high int
	weighs     int    // its dots, as they weigh in memory
	colors     int    // 1 or 3 for each dot
	mask       bool   // it says how much another is seen through
	size       extent // the largest it is drawn
}

type insides []*inside

// picturesOf are the pictures of f that can be made lighter. Those kept in
// some other way (fax, JPEG 2000, few colors, inks) are left as they are: they
// are small already, or would not look the same.
func (s *session) picturesOf(f *model.Context, gone map[int]bool) (insides, error) {
	on, err := drawnOn(s.ctx, f)
	if err != nil {
		return nil, err
	}
	s.crowded = on.crowded
	s.stuck = stuck{}
	masks := on.masks(gone)
	var out insides
	for _, n := range sorted(f) {
		if gone[n] {
			continue
		}
		d, ok := pictureAt(f, n)
		if !ok {
			continue
		}
		p := &inside{entry: f.Table[n], was: d, mask: masks[n]}
		p.size = on.of(n)
		s.stuck.pictures += len(d.Raw)
		if p.known(f) {
			out = append(out, p)
			if p.size == unknown {
				s.stuck.bytes += len(d.Raw)
			}
			continue
		}
		if p.size == unknown || p.fine() {
			s.stuck.add(f, d)
		}
	}
	return out, nil
}

// stuck is how much of a PDF is left as it is, that weighs: pictures finer
// than is seen, or not known to be no finer, that are not made smaller; the
// files attached to it, and what the program it was made with keeps in it.
type stuck struct {
	bytes, inks       int // inks are those of the pictures in the colors of print
	pictures          int // all of them, those made smaller too
	attached, private int
}

// add counts the picture d.
func (k *stuck) add(f *model.Context, d types.StreamDict) {
	k.bytes += len(d.Raw)
	if inked(f, d.Dict["ColorSpace"]) {
		k.inks += len(d.Raw)
	}
}

// besides counts what is not seen on the pages.
func (k *stuck) besides(f *model.Context, gone map[int]bool) {
	seen := map[int]bool{}
	for _, n := range sorted(f) {
		if gone[n] {
			continue
		}
		e := f.Table[n]
		if e == nil || e.Free {
			continue
		}
		o, _ := f.Dereference(*types.NewIndirectRef(n, generation(e)))
		k.beside(f, o, seen, 0)
	}
}

// beside counts what o, and what is written in it, says is not on the pages.
func (k *stuck) beside(f *model.Context, o types.Object, seen map[int]bool, depth int) {
	if depth > maxUp {
		return
	}
	switch o := o.(type) {
	case types.StreamDict:
		k.beside(f, o.Dict, seen, depth+1)
	case types.Dict:
		k.attached += weightOf(f, o["EF"], seen, 0)
		k.private += weightOf(f, o["PieceInfo"], seen, 0)
		for _, in := range o {
			k.beside(f, in, seen, depth+1)
		}
	case types.Array:
		for _, in := range o {
			k.beside(f, in, seen, depth+1)
		}
	}
}

// weightOf is how much there is under o that was not seen, the pages and what
// they draw aside.
func weightOf(f *model.Context, o types.Object, seen map[int]bool, depth int) (n int) {
	if o = calledOnce(f, o, seen); depth > maxUp || ofPages(o) {
		return 0
	}
	switch o := o.(type) {
	case types.StreamDict:
		return len(o.Raw) + weightOf(f, o.Dict, seen, depth+1)
	case types.Dict:
		for _, in := range o {
			n += weightOf(f, in, seen, depth+1)
		}
	case types.Array:
		for _, in := range o {
			n += weightOf(f, in, seen, depth+1)
		}
	}
	return n
}

// calledOnce is what o calls by its number, nil when it was seen already.
func calledOnce(f *model.Context, o types.Object, seen map[int]bool) types.Object {
	ref, ok := o.(types.IndirectRef)
	if !ok {
		return o
	}
	n := ref.ObjectNumber.Value()
	if seen[n] {
		return nil
	}
	seen[n] = true
	o, _ = f.Dereference(ref)
	return o
}

// ofPages: o is a page, a group of them, or what they draw.
func ofPages(o types.Object) bool {
	var kind *string
	switch o := o.(type) {
	case types.StreamDict:
		kind = o.Dict.Subtype()
		return kind != nil && (*kind == "Image" || *kind == "Form")
	case types.Dict:
		kind = o.Type()
		return kind != nil && (*kind == "Page" || *kind == "Pages" || *kind == "Catalog")
	}
	return false
}

// fine: p, not read here, has more dots than are seen; those of a fax, black
// or white, are small as they are.
func (p *inside) fine() bool {
	wide, high, bits := p.was.IntEntry("Width"), p.was.IntEntry("Height"), p.was.IntEntry("BitsPerComponent")
	stencil := p.was.BooleanEntry("ImageMask")
	if wide == nil || high == nil || bits != nil && *bits == 1 || stencil != nil && *stencil {
		return false
	}
	return max(p.size.wide/float64(max(1, *wide)), p.size.high/float64(max(1, *high)))*float64(usual.dots)/72 <= 0.9
}

// inked: the colors o are inks.
func inked(f *model.Context, o types.Object) bool {
	o, _ = f.Dereference(o)
	all, _ := o.(types.Array)
	if len(all) > 0 {
		o, _ = f.Dereference(all[0])
	}
	switch name, _ := o.(types.Name); name {
	case "DeviceCMYK", "Separation", "DeviceN":
		return true
	case "ICCBased":
		return profiled(f, all) == 4
	}
	return false
}

// why says what weighs that is left as it is, "" for nothing.
func (k stuck) why() string {
	switch {
	case k.bytes == 0:
		return ""
	case k.inks*2 > k.bytes:
		return ": much of it is pictures in the colors of print, made for a press"
	}
	return ": much of it is pictures kept in a way that cannot be changed for sure"
}

// masks are the pictures that say how much others are seen through, each as
// large as the largest of those.
func (d *sizing) masks(gone map[int]bool) map[int]bool {
	masks := map[int]bool{}
	for _, n := range sorted(d.f) {
		if gone[n] {
			continue
		}
		p, _ := pictureAt(d.f, n)
		for _, key := range []string{"SMask", "Mask"} {
			if ref, ok := p.Dict[key].(types.IndirectRef); ok {
				m := ref.ObjectNumber.Value()
				masks[m] = true
				d.at[m] = d.at[m].over(d.of(n))
			}
		}
	}
	return masks
}

func pictureAt(f *model.Context, n int) (types.StreamDict, bool) {
	e := f.Table[n]
	if e == nil || e.Free {
		return types.StreamDict{}, false
	}
	d, ok := e.Object.(types.StreamDict)
	return d, ok && d.Image()
}

// known: p is kept in a way that can be read and written again the same.
func (p *inside) known(f *model.Context) bool {
	if p.odd() || p.matted(f) {
		return false
	}
	number := func(key string) int { return numberOf(f, p.was.Dict[key]) }
	p.wide, p.high, p.colors = number("Width"), number("Height"), colorsOf(f, p.was.Dict["ColorSpace"])
	if min(p.wide, p.high, p.colors) < 1 || p.wide > maxDots/p.high || number("BitsPerComponent") != 8 {
		return false
	}
	p.weighs = p.wide * p.high * p.heft()
	return p.weighs <= maxDots && p.readable() && p.plain(f)
}

// heft is how many times its dots p weighs in memory.
func (p *inside) heft() int {
	if p.packed("DCTDecode") && progressive(p.was.Raw) {
		return heavy
	}
	return 1
}

// numberOf is the whole number o is, 0 when it is none.
func numberOf(f *model.Context, o types.Object) int {
	n, err := f.DereferenceNumber(o)
	if err != nil {
		return 0
	}
	return int(n)
}

// plain: what p says of how its numbers are read is what goes without saying.
func (p *inside) plain(f *model.Context) bool {
	o, err := f.Dereference(p.was.Dict["Decode"])
	if err != nil || o == nil {
		return err == nil
	}
	all, _ := o.(types.Array)
	for i, o := range all {
		if n, err := f.DereferenceNumber(o); err != nil || n != float64(i%2) {
			return false
		}
	}
	return len(all) == 2*p.colors
}

// progressive: the JPEG data comes finer and finer.
func progressive(data []byte) bool {
	for i := 2; i+4 <= len(data) && data[i] == 0xFF; {
		switch data[i+1] {
		case 0xC2:
			return true
		case 0xC0, 0xC1, 0xDA:
			return false
		case 0xFF:
			i++ // filling
			continue
		}
		i += 2 + int(data[i+2])<<8 + int(data[i+3])
	}
	return false
}

// readable: p is packed in a way that is read here.
func (p *inside) readable() bool {
	if p.packed("FlateDecode") {
		return true
	}
	if p.mask || !p.packed("DCTDecode") {
		return false
	}
	for k, o := range p.was.FilterPipeline[0].DecodeParms {
		if n, _ := o.(types.Integer); k != "ColorTransform" || n != 1 || p.colors != 3 {
			return false
		}
	}
	return true
}

// odd: the numbers of p are not simply its colors.
func (p *inside) odd() bool {
	d := p.was.Dict
	for _, key := range []string{"Matte", "Alternates"} {
		if d[key] != nil {
			return true
		}
	}
	_, keyed := d["Mask"].(types.Array)
	stencil := d.BooleanEntry("ImageMask")
	return keyed || stencil != nil && *stencil
}

// matted: the colors of p were mixed beforehand with those behind it.
func (p *inside) matted(f *model.Context) bool {
	if p.was.Dict["SMask"] == nil {
		return false
	}
	m, _, err := f.DereferenceStreamDict(p.was.Dict["SMask"])
	return err != nil || m != nil && m.Dict["Matte"] != nil
}

func (p *inside) packed(how string) bool { return p.was.HasSoleFilterNamed(how) }

// colorsOf is how many numbers a dot has in the colors o, 0 for others than
// greys and screen colors.
func colorsOf(f *model.Context, o types.Object) int {
	o, err := f.Dereference(o)
	if err != nil {
		return 0
	}
	all, _ := o.(types.Array)
	if len(all) > 0 {
		o = all[0]
	}
	name, _ := o.(types.Name)
	switch name {
	case "DeviceGray", "CalGray":
		return 1
	case "DeviceRGB", "CalRGB":
		return 3
	case "ICCBased":
		if n := profiled(f, all); n == 1 || n == 3 {
			return n
		}
	}
	return 0
}

// profiled is how many numbers a dot has in the colors of a profile.
func profiled(f *model.Context, all types.Array) int {
	if len(all) < 2 {
		return 0
	}
	profile, _, err := f.DereferenceStreamDict(all[1])
	if err != nil || profile == nil {
		return 0
	}
	if n := profile.IntEntry("N"); n != nil {
		return *n
	}
	return 0
}

// room is shared by the pictures in memory; a large one is alone, whatever PDF
// it is in.
var room sync.RWMutex

// take makes all as light as l says, from what they were.
func (all insides) take(ctx context.Context, l grain) error {
	work := make(chan *inside)
	var busy sync.WaitGroup
	for range min(hands, max(1, runtime.NumCPU()/2)) {
		busy.Go(func() {
			for p := range work {
				if ctx.Err() != nil {
					continue // the others are let go
				}
				in, out := room.RLock, room.RUnlock
				if p.weighs > maxDots/hands {
					in, out = room.Lock, room.Unlock
				}
				in()
				if ctx.Err() == nil { // it may have waited for long
					p.take(l)
				}
				out()
			}
		})
	}
	for _, p := range all {
		if ctx.Err() != nil {
			break
		}
		work <- p
	}
	close(work)
	busy.Wait()
	return ctx.Err()
}

// take puts p in the PDF as light as l says, or as it was where that is no
// lighter.
func (p *inside) take(l grain) {
	p.entry.Object = p.was
	m := p.read()
	if m == nil {
		return
	}
	small := p.sized(m, l.dots)
	data, how := p.written(m, small, l.quality)
	if len(data) == 0 || len(data)*10 > len(p.was.Raw)*9 {
		return
	}
	p.entry.Object = replaced(p.was, data, how, func(d types.Dict) {
		d["Width"], d["Height"] = types.Integer(small.Bounds().Dx()), types.Integer(small.Bounds().Dy())
	})
}

// written is small, m made no finer than is seen, as it goes in the PDF, and
// how it is packed; nothing when that would be p as it was. A JPEG would dirty
// a drawing of few colors, and what others are seen through.
func (p *inside) written(m, small image.Image, quality int) ([]byte, string) {
	if p.mask || p.packed("FlateDecode") && few(m) {
		if small == m {
			return nil, ""
		}
		data, _ := deflated(dotsOf(small))
		return data, "FlateDecode"
	}
	var b bytes.Buffer
	if jpeg.Encode(&b, small, &jpeg.Options{Quality: quality}) != nil {
		return nil, ""
	}
	return b.Bytes(), "DCTDecode"
}

// dotsOf are the colors of m, one dot after the other.
func dotsOf(m image.Image) []byte {
	if grey, ok := m.(*image.Gray); ok {
		return grey.Pix
	}
	rgb, ok := m.(*image.RGBA)
	if !ok {
		return nil
	}
	out := make([]byte, 0, len(rgb.Pix)/4*3)
	for p := range slices.Chunk(rgb.Pix, 4) {
		out = append(out, p[:3]...)
	}
	return out
}

// read is p as a picture, nil when it is not what it says.
func (p *inside) read() image.Image {
	if p.packed("DCTDecode") {
		return p.readJPEG()
	}
	d := p.was
	if d.DecodeWithLimit(int64(p.wide*p.high*p.colors)+int64(p.high)+1024) != nil || len(d.Content) < p.wide*p.high*p.colors {
		return nil
	}
	frame := image.Rect(0, 0, p.wide, p.high)
	if p.colors == 1 {
		return &image.Gray{Pix: d.Content[:p.wide*p.high], Stride: p.wide, Rect: frame}
	}
	m := image.NewRGBA(frame)
	for i, j := 0, 0; i < len(m.Pix); i, j = i+4, j+3 {
		m.Pix[i], m.Pix[i+1], m.Pix[i+2], m.Pix[i+3] = d.Content[j], d.Content[j+1], d.Content[j+2], 255
	}
	return m
}

func (p *inside) readJPEG() image.Image {
	is, err := jpeg.DecodeConfig(bytes.NewReader(p.was.Raw))
	if err != nil || is.Width != p.wide || is.Height != p.high || is.ColorModel == color.CMYKModel {
		return nil
	}
	if grey := is.ColorModel == color.GrayModel; grey != (p.colors == 1) {
		return nil
	}
	m, err := jpeg.Decode(bytes.NewReader(p.was.Raw))
	if err != nil {
		return nil
	}
	return m
}

// sized is m with no more dots in an inch than that, m itself when it has not.
func (p *inside) sized(m image.Image, dots int) image.Image {
	by := max(p.size.wide/float64(p.wide), p.size.high/float64(p.high)) * float64(dots) / 72
	if !(by > 0 && by <= 0.9) {
		return m
	}
	to := image.Rect(0, 0, max(1, int(math.Round(float64(p.wide)*by))), max(1, int(math.Round(float64(p.high)*by))))
	small := picture.Shrink(solid(m), to.Dx(), to.Dy())
	if p.colors == 1 {
		grey := image.NewGray(to)
		draw.Draw(grey, to, small, image.Point{}, draw.Src)
		return grey
	}
	return &image.RGBA{Pix: small.Pix, Stride: small.Stride, Rect: small.Rect}
}

// solid is m, which nothing is seen through: its dots are kept the same way
// in both kinds, and not copied.
func solid(m image.Image) *image.NRGBA {
	if rgb, ok := m.(*image.RGBA); ok {
		return &image.NRGBA{Pix: rgb.Pix, Stride: rgb.Stride, Rect: rgb.Rect}
	}
	return picture.NRGBA(m)
}

// few: m has the few colors of a drawing.
func few(m image.Image) bool {
	rgb, ok := m.(*image.RGBA)
	if !ok {
		return false // greys are never many
	}
	seen := make(map[[3]uint8]bool, fewColors)
	for p := range slices.Chunk(rgb.Pix, 4) {
		seen[[3]uint8(p[:3])] = true
		if len(seen) > fewColors {
			return false
		}
	}
	return true
}

// replaced is d holding data, packed how; more changes what it says of itself.
func replaced(d types.StreamDict, data []byte, how string, more func(types.Dict)) types.StreamDict {
	says := d.Dict.Clone().(types.Dict)
	delete(says, "DecodeParms")
	if more != nil {
		more(says)
	}
	size := int64(len(data))
	says["Filter"], says["Length"] = types.Name(how), types.Integer(len(data))
	d.Dict, d.Raw, d.Content = says, data, nil
	d.StreamLength, d.StreamLengthObjNr = &size, nil
	d.FilterPipeline = []types.PDFFilter{{Name: how}}
	return d
}

func deflated(data []byte) ([]byte, error) {
	var b bytes.Buffer
	z, err := zlib.NewWriterLevel(&b, zlib.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := z.Write(data); err != nil {
		return nil, err
	}
	err = z.Close()
	return b.Bytes(), err
}
