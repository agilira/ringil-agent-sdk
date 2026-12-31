// lighten.go: a PDF made to weigh less
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"bytes"
	"context"
	"image"
	"math"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/agilira/go-errors"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// grain is how fine the pictures of a PDF stay: the dots in an inch of paper,
// and the quality of their JPEG.
type grain struct{ dots, quality int }

var (
	// usual is good on a screen and on an office printer.
	usual = grain{150, 75}
	// lights are tried in turn for a PDF that is to weigh no more than so
	// much, the finest first. Past the last, small print in a scan is no
	// longer read.
	lights = []grain{{200, 82}, usual, {120, 65}, {96, 50}}
)

const (
	// worth is what a PDF is to weigh less than, in hundredths of what it
	// did, to be written.
	worth = 95
	// lookWide is how wide the pages are drawn to be compared, in pixels,
	// tile the side of the parts compared, and askew how far the greys of
	// two may be.
	lookWide, tile, askew = 400, 20, 28
	// detail is how much the dots of a part differ, on average, for it to
	// hold something, which is gone when less than one in kept is left.
	detail, kept = 8, 2
	// comparing is how long the pages are compared for: one scanned takes a
	// second.
	comparing = time.Minute
)

// lightened is the changes but for that to weigh less, which comes after all
// the others; nil when there is none.
func lightened(changes []Change) ([]Change, *Change) {
	i := slices.IndexFunc(changes, func(c Change) bool { return c.Action == "lighten" })
	if i < 0 {
		return changes, nil
	}
	rest := slices.DeleteFunc(slices.Clone(changes), func(c Change) bool { return c.Action == "lighten" })
	return rest, &changes[i]
}

// ErrStays: a PDF is not made lighter, whatever is tried.
const ErrStays errors.ErrorCode = "PDF_STAYS"

// lighter is a PDF made to weigh less, and what was seen on the way.
type lighter struct {
	data    []byte
	count   int
	crowded map[int]bool // the pages whose pictures the engine cannot all draw
	stuck   stuck
	notes   []string
}

// lighten is data, the PDF with the other changes made when there were some,
// weighing less; was is what the user's weighs.
func lighten(ctx context.Context, data []byte, was int, c Change, alone bool, o Options) (Result, error) {
	under, err := limit(c.Under, len(data), alone)
	if err != nil {
		return Result{}, err
	}
	within, done := context.WithTimeout(ctx, maxTime) // for all the times it is opened
	defer done()
	l, err := opened(within, data, func(s *session) (lighter, error) {
		if err := s.mayLighten(c, o); err != nil {
			return lighter{}, err
		}
		if under >= len(data) {
			return lighter{data: data, count: s.count, notes: s.notes}, nil
		}
		return s.lighter(under)
	})
	if err != nil {
		return Result{}, err
	}
	if len(l.data)*100 > len(data)*worth && len(l.data) > under {
		if alone {
			return Result{}, l.not(ctx, within, data, under)
		}
		l.data = data
	}
	if err := l.settled(within, data, under, alone); err != nil {
		return Result{}, err
	}
	return l.said(was, under, len(l.data) == len(data)), nil
}

// limit is the bytes that a PDF of now is to weigh at most, of under KB, 0 for
// as little as it may.
func limit(under, now int, alone bool) (int, error) {
	if under < 0 || under > math.MaxInt/1000 {
		return 0, errors.New(ErrInput, "The size limit must be a positive number of KB.")
	}
	under *= 1000
	if alone && under > 0 && under >= now {
		return 0, errors.New(ErrInput, "This PDF weighs "+weight(now)+" already. Nothing was written: tell the user, who can use it as it is.")
	}
	return under, nil
}

// not is why data is not made lighter; within bounds the time, ctx is of who
// asked.
func (l *lighter) not(ctx, within context.Context, data []byte, under int) error {
	least := l.least(within, data, under)
	if err := ctx.Err(); err != nil {
		return err
	}
	if within.Err() != nil {
		return errors.New(ErrInput, tooLong(l.count))
	}
	return l.stays(len(data), least)
}

// settled is an error unless l may be given for data. Seen otherwise, and not
// alone, it is data again: the rest of what was asked is kept.
func (l *lighter) settled(ctx context.Context, data []byte, under int, alone bool) error {
	if alone && under > 0 && len(l.data) > under {
		if err := l.checked(ctx, data); err != nil {
			return err
		}
		return l.misses(under)
	}
	if len(l.data) == len(data) {
		return nil
	}
	err := l.checked(ctx, data)
	if !alone && errors.HasCode(err, ErrStays) {
		l.data = data
		return nil
	}
	return err
}

// opened gives the PDF data to do.
func opened[T any](ctx context.Context, data []byte, do func(*session) (T, error)) (T, error) {
	return with(ctx, bytes.NewReader(data), int64(len(data)), do)
}

func (s *session) mayLighten(c Change, o Options) error {
	if err := s.allowed([]Change{c}, o); err != nil {
		return err
	}
	closed, err := s.protected()
	if closed {
		return errors.New(ErrLocked, "Whoever made this PDF protected it: it cannot be made lighter. Nothing was written. Tell the user: they can ask for one that is not protected.")
	}
	return err
}

// checked is an error unless l is seen to be the same PDF as data. What the
// engine read of a PDF it keeps: each check has it anew.
func (l *lighter) checked(ctx context.Context, data []byte) error {
	_, err := opened(ctx, data, func(s *session) (bool, error) { return true, s.reread(l.data) })
	if err != nil {
		return err
	}
	_, err = opened(ctx, data, func(s *session) (bool, error) {
		left, err := s.alike(data, l.data, l.crowded, comparing)
		if len(left) > 0 {
			l.notes = append(l.notes, "Not compared with what was there, "+strconv.Itoa(len(left))+" of "+strconv.Itoa(s.count)+": "+pagesSaid(left)+". Look at some, and tell the user.")
		}
		return true, err
	})
	return err
}

// said is l with what it weighs now and did, and whether that is more than it
// may; same when nothing was taken off.
func (l *lighter) said(was, under int, same bool) Result {
	now := len(l.data)
	says := "It weighs " + weight(now) + "; it was " + weight(was) + "."
	if same && now > under {
		says += " No more could be taken off it without spoiling it."
	}
	if !same {
		says += " Offer no other weight: none was tried."
	}
	notes := append(l.notes, says)
	if under > 0 && now > under {
		notes = append(notes, "It cannot weigh "+weight(under)+" and still be read"+l.stuck.why()+". Tell the user what it weighs; to send it, it can be split in parts.")
	}
	return Result{Data: l.data, Count: l.count, Pages: upTo(l.count), Notes: notes}
}

// asking is how much less than it does, in hundredths, a PDF is to weigh with
// its pictures seen worse, for the user to be asked whether they want it so.
const asking = 80

// stays is why the PDF, that weighs now, is not made lighter, and what the user
// can do; least is what it could weigh seen worse. Told only that it could not
// be, a model went looking for other programs for five minutes (31/12).
func (l *lighter) stays(now, least int) error {
	says := "This PDF weighs " + weight(now) + ", and "
	switch {
	case least > 0:
		says += "is as light as it can be without its pictures being seen worse. With less sharp ones it would weigh " + weight(least) + ": " + onlyThen(least)
	case l.stuck.attached*2 > now:
		says += "most of that is the files attached to it, which are not touched. They can be sent by themselves."
	case l.stuck.private*2 > now:
		says += "most of that is what the program it was made with keeps in it, to work on it again. Whoever made it can export it without."
	case l.stuck.bytes*4 > now:
		says += "cannot be made lighter without the risk of spoiling it" + l.stuck.why() + ". Whoever made it can give a version of it for the screen." + l.parts()
	case l.stuck.pictures*2 > now:
		says += "cannot be made lighter without its pictures being seen worse: they are most of it, and no finer than is seen." + l.parts()
	default:
		says += "cannot be made lighter without touching what is written in it: what weighs is mostly its text, letters and drawings, not its pictures." + l.parts()
	}
	return stands(says, now)
}

// misses is why l, as light as it can be, is not given when it is to weigh no
// more than under: a model gave one of 81 KB the name of the 10 it was asked
// for (31/12).
func (l *lighter) misses(under int) error {
	now := len(l.data)
	return stands("This PDF cannot weigh "+weight(under)+" and still be read"+l.stuck.why()+". The least it can weigh is "+weight(now)+", its pictures seen worse: "+onlyThen(now), 0)
}

func onlyThen(least int) string {
	return "ask the user whether they want it so, in a copy, and only when they say yes lighten it with under " + strconv.Itoa(kilos(least)) + "."
}

func kilos(n int) int { return (n + 999) / 1000 }

// mailed is what most mail takes, with room for how it is packed there.
const mailed = 12_000_000

// Offered finds, in what an ErrStays says, the KB that the PDF could weigh if
// the user wants it so.
var Offered = regexp.MustCompile(`lighten it with under (\d+)\.`)

// stands is the error that says so of a PDF that weighs now, 0 when that was
// said.
func stands(says string, now int) error {
	if now > 0 && now < mailed {
		says += " As it is, most mail takes it: say so if they are to send it."
	}
	return errors.New(ErrStays, says+" Nothing was written. Answer the user now, in your own words, of their PDF: offer nothing that is not said here, and try nothing else on it, it would spoil it.")
}

// parts says that l can be split, when it has pages to.
func (l *lighter) parts() string {
	if l.count < 2 {
		return ""
	}
	return " To send it, it can be split in parts."
}

// least is what data would weigh with its pictures as coarse as they may be, 0
// when that is not much less, was tried already, or would not be given.
func (l *lighter) least(ctx context.Context, data []byte, under int) int {
	if under > 0 {
		return 0
	}
	out, err := opened(ctx, data, func(s *session) ([]byte, error) { return s.ground(lights[len(lights)-1]) })
	if err != nil || len(out)*100 > len(data)*asking {
		return 0
	}
	coarse := lighter{data: out, crowded: l.crowded}
	if coarse.checked(ctx, data) != nil {
		return 0
	}
	return len(out)
}

// upTo are the numbers of count pages.
func upTo(count int) []int {
	out := make([]int, count)
	for i := range out {
		out[i] = i + 1
	}
	return out
}

// weight says how much n bytes are, as file managers do.
func weight(n int) string {
	if n < 1_000_000 {
		return strconv.Itoa(max(1, (n+500)/1000)) + " KB"
	}
	return strconv.FormatFloat(float64(n)/1e6, 'f', 1, 64) + " MB"
}

// lighter is the PDF written with all that was loose in it packed, and its
// pictures no finer than is seen; under some bytes, when more than 0, if it
// can.
func (s *session) lighter(under int) (l lighter, err error) {
	try := []grain{usual}
	if under > 0 {
		try = lights
	}
	for _, g := range try {
		if l.data, err = s.ground(g); err != nil || len(l.data) <= under {
			break
		}
	}
	l.count, l.crowded, l.stuck, l.notes = s.count, s.crowded, s.stuck, s.notes
	return l, err
}

// ground is the PDF with its pictures as fine as l says. It is read anew each
// time: once written, what was read is no longer good.
func (s *session) ground(l grain) ([]byte, error) {
	s.read, s.file = false, nil
	f := s.parsed()
	if f == nil {
		return nil, errors.New(ErrInput, "This PDF is made in a way that does not let it be made lighter: nothing was written. Tell the user.")
	}
	if err := s.pack(f); err != nil {
		return nil, err
	}
	gone, err := s.single(f)
	if err != nil {
		return nil, err
	}
	all, err := s.picturesOf(f, gone)
	s.stuck.besides(f, gone)
	if err != nil {
		return nil, err
	}
	if err := all.take(s.ctx, l); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	err = api.WriteContext(s.ctx, f, &out)
	return out.Bytes(), err
}

// pack packs the pieces of f that are not.
func (s *session) pack(f *model.Context) error {
	for _, e := range f.Table {
		if err := s.ctx.Err(); err != nil {
			return err
		}
		if e == nil || e.Free {
			continue
		}
		if d, ok := e.Object.(types.StreamDict); ok {
			d, err := repacked(d)
			if err != nil {
				return err
			}
			e.Object = d
		}
	}
	return nil
}

// repacked is d packed once, when it was not and that is lighter.
func repacked(d types.StreamDict) (types.StreamDict, error) {
	if wrapped(d) {
		d = unwrapped(d)
	}
	if !loose(d) {
		return d, nil
	}
	data, err := deflated(d.Raw)
	if err != nil || len(data) >= len(d.Raw) {
		return d, err
	}
	return replaced(d, data, "FlateDecode", nil), nil
}

// wrapped: d is packed in letters, or twice, as some programs do.
func wrapped(d types.StreamDict) bool {
	names := make([]string, len(d.FilterPipeline))
	for i, p := range d.FilterPipeline {
		names[i] = p.Name
	}
	if len(names) == 0 || slices.Contains(names, "Crypt") {
		return false
	}
	switch last := names[len(names)-1]; last {
	case "ASCII85Decode", "ASCIIHexDecode", "RunLengthDecode", "LZWDecode":
		return true
	case "FlateDecode":
		return len(names) > 1
	case "DCTDecode":
		return len(names) > 1 && len(d.FilterPipeline[len(names)-1].DecodeParms) == 0
	}
	return false
}

// unwrapped is d packed once, or as it was when that is no lighter. A JPEG is
// taken out also when it is a little heavier: only so is it made smaller.
func unwrapped(d types.StreamDict) types.StreamDict {
	open := d
	if open.DecodeWithLimit(maxPage) != nil {
		return d
	}
	if d.FilterPipeline[len(d.FilterPipeline)-1].Name == "DCTDecode" {
		return replaced(d, open.Content, "DCTDecode", nil)
	}
	data, err := deflated(open.Content)
	if err != nil || len(data) >= len(d.Raw) {
		return d
	}
	return replaced(d, data, "FlateDecode", nil)
}

// loose: d is not packed, and is to be; what a file says of itself stays
// plain, for those that look for it.
func loose(d types.StreamDict) bool {
	kind := d.Type()
	return len(d.FilterPipeline) == 0 && d.Dict["Filter"] == nil && len(d.Raw) >= 100 && (kind == nil || *kind != "Metadata")
}

// hoard is how much of a PDF is drawn before it is opened again: the engine
// keeps what it read, and with no more room leaves pictures out, and says
// nothing (audit 31/12: a PDF of 240 MB made lighter was found to be another).
const hoard = 32 << 20

// alike is an error when a page of now is not seen as it is in was. The pages
// are compared from all over the PDF, while there is time; left are those not
// compared. One whose pictures the engine cannot all draw is no measure.
func (s *session) alike(was, now []byte, crowded map[int]bool, during time.Duration) (left []int, err error) {
	end := time.Now().Add(during)
	left = upTo(s.count)
	pages := slices.DeleteFunc(spread(s.count), func(n int) bool { return crowded[n] })
	for some := range slices.Chunk(pages, max(1, hoard/(len(was)/s.count+1))) {
		done, err := s.pairs(was, now, some, end)
		if err != nil {
			return nil, err
		}
		left = slices.DeleteFunc(left, func(n int) bool { return slices.Contains(done, n) })
		if len(done) < len(some) {
			break // no more time
		}
	}
	return left, nil
}

// pairs compares some pages of was and of now until end, and says which.
func (s *session) pairs(was, now []byte, some []int, end time.Time) (done []int, err error) {
	a, shut, err := s.beside(was)
	if err != nil {
		return nil, err
	}
	defer shut()
	b, shut, err := s.beside(now)
	if err != nil {
		return nil, err
	}
	defer shut()
	for _, n := range some {
		if time.Now().After(end) {
			break
		}
		before, err := a.small(n)
		if err != nil {
			return nil, err
		}
		after, err := b.small(n)
		if err != nil {
			return nil, err
		}
		if !similar(before, after) {
			return nil, errors.New(ErrStays, "Made lighter, page "+strconv.Itoa(n)+" of this PDF would not be seen as it is: nothing was written. Tell the user, and try no command and no other program on it.")
		}
		done = append(done, n)
	}
	return done, nil
}

// beside opens the PDF data in the same engine, until shut.
func (s *session) beside(data []byte) (other *session, shut func(), err error) {
	doc, err := s.in.OpenDocument(&requests.OpenDocument{FileReader: bytes.NewReader(data), FileReaderSize: int64(len(data))})
	if err != nil {
		return nil, nil, err
	}
	return &session{ctx: s.ctx, in: s.in, doc: doc.Document, stopped: s.stopped, count: s.count}, func() {
		if !s.stopped.Load() {
			_, _ = s.in.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
		}
	}, nil
}

// spread are the numbers of count pages, each far from the one before.
func spread(count int) []int {
	step := max(1, count*5/8)
	for gcd := func(a, b int) int {
		for b != 0 {
			a, b = b, a%b
		}
		return a
	}; gcd(step, count) > 1; {
		step++
	}
	out := make([]int, count)
	for i := range out {
		out[i] = i*step%count + 1
	}
	return out
}

// small is page n drawn small.
func (s *session) small(n int) (m *image.RGBA, err error) {
	err = s.open(n, func(page requests.Page) error {
		view, err := s.viewOf(page, n)
		if err != nil {
			return err
		}
		high := int(min(4*lookWide, max(1, lookWide*view.high/max(1, view.wide))))
		m, err = s.drawnAt(page, lookWide, high)
		return err
	})
	return m, err
}

// similar: a and b are of the same greys, part by part, and what a part holds
// is not blurred away: a picture made too small keeps its greys.
func similar(a, b *image.RGBA) bool {
	if a.Rect != b.Rect {
		return false
	}
	for y := 0; y < a.Rect.Dy(); y += tile {
		for x := 0; x < a.Rect.Dx(); x += tile {
			part := image.Rect(x, y, x+tile, y+tile).Intersect(a.Rect)
			was, is := greyOf(a, part), greyOf(b, part)
			if d := was - is; d > askew || d < -askew {
				return false
			}
			if d := detailOf(a, part, was); d > detail && detailOf(b, part, is)*kept < d {
				return false
			}
		}
	}
	return true
}

// greyOf is how light the part of m is.
func greyOf(m *image.RGBA, part image.Rectangle) int {
	sum := 0
	for y := part.Min.Y; y < part.Max.Y; y++ {
		row := m.Pix[m.PixOffset(part.Min.X, y) : m.PixOffset(part.Max.X-1, y)+4]
		for i := 0; i < len(row); i += 4 {
			sum += int(row[i]) + int(row[i+1]) + int(row[i+2])
		}
	}
	return sum / 3 / max(1, part.Dx()*part.Dy())
}

// detailOf is how far the dots of the part of m are from its grey, on average.
func detailOf(m *image.RGBA, part image.Rectangle, grey int) int {
	sum := 0
	for y := part.Min.Y; y < part.Max.Y; y++ {
		row := m.Pix[m.PixOffset(part.Min.X, y) : m.PixOffset(part.Max.X-1, y)+4]
		for i := 0; i < len(row); i += 4 {
			sum += max(grey-int(row[i]), int(row[i])-grey) + max(grey-int(row[i+1]), int(row[i+1])-grey) + max(grey-int(row[i+2]), int(row[i+2])-grey)
		}
	}
	return sum / 3 / max(1, part.Dx()*part.Dy())
}
