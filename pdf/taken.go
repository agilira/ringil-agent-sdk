// taken.go: the pictures in a PDF, and its pages as pictures
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"context"
	"image"
	"io"
	"math"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/structs"

	"github.com/agilira/ringil-agent-sdk/internal/picture"
)

const (
	// pageSide is the long side of a page made a picture, in pixels.
	pageSide = 2400
	// leastSide is the short side of a picture taken: less is a bullet or a line.
	leastSide = 24
	// leastStrip is how long what is less is, to be a strip of a picture.
	leastStrip = 200
	// maxInForms bounds the drawings one in another gone through.
	maxInForms = 8
)

// Taken is a picture out of a PDF.
type Taken struct {
	Image *image.NRGBA
	Page  int  // the page it is on
	Index int  // which of the page's, from 1; 0 for the page itself
	Left  bool // there is one that is not given: too large, or a strip of one kept in many
}

// Take gives each the pictures in the pages of the PDF r said (all when pages
// is empty), as finely as they are kept and as they are seen, or with whole
// the pages themselves. It stops at the first error of each, and gives it.
func Take(ctx context.Context, r io.ReaderAt, size int64, pages string, whole bool, each func(Taken) error) error {
	_, err := with(ctx, r, size, func(s *session) (struct{}, error) {
		if pages == "" {
			pages = "all"
		}
		list, err := listed(pages, s.count)
		if err != nil {
			return struct{}{}, err
		}
		for _, n := range list {
			if err := s.take(n, whole, each); err != nil {
				return struct{}{}, err
			}
		}
		return struct{}{}, nil
	})
	return err
}

func (s *session) take(n int, whole bool, each func(Taken) error) error {
	return s.open(n, func(page requests.Page) error {
		if whole {
			m, err := s.wholePage(page, n)
			if err != nil {
				return err
			}
			return each(Taken{Image: m, Page: n})
		}
		return s.takePictures(page, n, each)
	})
}

func (s *session) takePictures(page requests.Page, n int, each func(Taken) error) error {
	turn, err := s.degrees(n)
	if err != nil {
		return err
	}
	all, err := s.picturesOn(page)
	if err != nil {
		return err
	}
	i := 0
	for _, o := range all {
		m, left, err := s.taken(page, o)
		switch {
		case err != nil:
			return err
		case left:
			err = each(Taken{Page: n, Left: true})
		case m != nil:
			i++
			err = each(Taken{Image: picture.Turned(m, turn/90), Page: n, Index: i})
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *session) wholePage(page requests.Page, n int) (*image.NRGBA, error) {
	view, err := s.viewOf(page, n)
	if err != nil {
		return nil, err
	}
	by := pageSide / max(view.wide, view.high, 1)
	m, err := s.drawnAt(page, max(1, int(view.wide*by)), max(1, int(view.high*by)))
	if err != nil {
		return nil, err
	}
	return picture.NRGBA(m), nil
}

// inDrawing is an object, and how the drawings it is in lay it.
type inDrawing struct {
	references.FPDF_PAGEOBJECT
	in matrix
}

// picturesOn are the pictures drawn on page, in its drawings too.
func (s *session) picturesOn(page requests.Page) ([]inDrawing, error) {
	count, err := s.in.FPDFPage_CountObjects(&requests.FPDFPage_CountObjects{Page: page})
	if err != nil {
		return nil, err
	}
	var out []inDrawing
	for i := range count.Count {
		o, err := s.in.FPDFPage_GetObject(&requests.FPDFPage_GetObject{Page: page, Index: i})
		if err != nil {
			return nil, err
		}
		if out, err = s.picturesIn(inDrawing{o.PageObject, matrix{A: 1, D: 1}}, out, 0); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// picturesIn adds o to out, or the pictures in it.
func (s *session) picturesIn(o inDrawing, out []inDrawing, depth int) ([]inDrawing, error) {
	kind, err := s.in.FPDFPageObj_GetType(&requests.FPDFPageObj_GetType{PageObject: o.FPDF_PAGEOBJECT})
	switch {
	case err != nil:
		return nil, err
	case kind.Type == enums.FPDF_PAGEOBJ_IMAGE:
		return append(out, o), nil
	case kind.Type != enums.FPDF_PAGEOBJ_FORM || depth == maxInForms:
		return out, nil
	}
	own, err := s.in.FPDFPageObj_GetMatrix(&requests.FPDFPageObj_GetMatrix{PageObject: o.FPDF_PAGEOBJECT})
	if err != nil {
		return nil, err
	}
	return s.drawingsIn(o.FPDF_PAGEOBJECT, matrix(own.Matrix).then(o.in), out, depth+1)
}

// drawingsIn adds to out the pictures in the drawing o, laid as m says.
func (s *session) drawingsIn(o references.FPDF_PAGEOBJECT, m matrix, out []inDrawing, depth int) ([]inDrawing, error) {
	n, err := s.in.FPDFFormObj_CountObjects(&requests.FPDFFormObj_CountObjects{PageObject: o})
	if err != nil {
		return nil, err
	}
	for i := range n.Count {
		in, err := s.in.FPDFFormObj_GetObject(&requests.FPDFFormObj_GetObject{PageObject: o, Index: uint64(i)}) // #nosec G115 -- a count
		if err != nil {
			return nil, err
		}
		if out, err = s.picturesIn(inDrawing{in.PageObject, m}, out, depth); err != nil {
			return nil, err
		}
	}
	return out, s.ctx.Err()
}

// taken is the picture o with what is seen through it, at its own dots; nil
// for one too small to be a picture, too large, or that cannot be read, left
// when it is to be said. The
// engine draws it as large as it lies on the page: it is laid larger first.
func (s *session) taken(page requests.Page, o inDrawing) (m *image.NRGBA, left bool, err error) {
	size, err := s.in.FPDFImageObj_GetImagePixelSize(&requests.FPDFImageObj_GetImagePixelSize{ImageObject: o.FPDF_PAGEOBJECT})
	if err != nil {
		return nil, true, s.ctx.Err()
	}
	wide, high := float64(size.Width), float64(size.Height)
	if min(wide, high) < leastSide || wide*high > maxDots {
		return nil, max(wide, high) >= leastStrip, nil
	}
	if ok, err := s.enlarge(o, wide, high); !ok {
		return nil, true, err
	}
	drawn, err := s.in.FPDFImageObj_GetRenderedBitmap(&requests.FPDFImageObj_GetRenderedBitmap{Document: s.doc, Page: page, ImageObject: o.FPDF_PAGEOBJECT})
	if err != nil {
		return nil, true, s.ctx.Err()
	}
	defer func() {
		if !s.stopped.Load() {
			_, _ = s.in.FPDFBitmap_Destroy(&requests.FPDFBitmap_Destroy{Bitmap: drawn.Bitmap})
		}
	}()
	m, err = s.copied(drawn.Bitmap)
	return m, m == nil, err
}

// enlarge lays o wide by high points, turned as it is seen; false when it cannot be.
func (s *session) enlarge(o inDrawing, wide, high float64) (bool, error) {
	at, err := s.in.FPDFPageObj_GetMatrix(&requests.FPDFPageObj_GetMatrix{PageObject: o.FPDF_PAGEOBJECT})
	if err != nil {
		return false, s.ctx.Err()
	}
	m := matrix(at.Matrix).then(o.in)
	across, up := math.Hypot(float64(m.A), float64(m.B)), math.Hypot(float64(m.C), float64(m.D))
	if across == 0 || up == 0 {
		return false, nil
	}
	x, y := float32((wide-0.01)/across), float32((high-0.01)/up) // a hair more would be a dot more
	_, err = s.in.FPDFPageObj_SetMatrix(&requests.FPDFPageObj_SetMatrix{PageObject: o.FPDF_PAGEOBJECT, Transform: structs.FPDF_FS_MATRIX{A: m.A * x, B: m.B * x, C: m.C * y, D: m.D * y}})
	if err != nil {
		return false, s.ctx.Err()
	}
	return true, nil
}

// bytesOf are the bytes of a dot, by the kind of a bitmap.
var bytesOf = map[enums.FPDF_BITMAP_FORMAT]int{enums.FPDF_BITMAP_FORMAT_GRAY: 1, enums.FPDF_BITMAP_FORMAT_BGR: 3, enums.FPDF_BITMAP_FORMAT_BGRX: 4, enums.FPDF_BITMAP_FORMAT_BGRA: 4}

// copied is a bitmap of the engine's as a picture of ours; nil for a kind not
// known.
func (s *session) copied(b references.FPDF_BITMAP) (*image.NRGBA, error) {
	format, err := s.in.FPDFBitmap_GetFormat(&requests.FPDFBitmap_GetFormat{Bitmap: b})
	if err != nil {
		return nil, err
	}
	size, stride, err := s.shapeOf(b)
	if err != nil {
		return nil, err
	}
	from, err := s.in.FPDFBitmap_GetBuffer(&requests.FPDFBitmap_GetBuffer{Bitmap: b})
	if err != nil {
		return nil, err
	}
	each := bytesOf[format.Format]
	if each == 0 || !drawable(size) || stride < each*size.X || len(from.Buffer) < size.Y*stride {
		return nil, nil
	}
	m := image.NewNRGBA(image.Rectangle{Max: size})
	for y := range size.Y {
		dots(m.Pix[y*m.Stride:][:4*size.X], from.Buffer[y*stride:], each, format.Format == enums.FPDF_BITMAP_FORMAT_BGRA)
	}
	return m, nil
}

// drawable: a picture of that size has dots, and no more than are held.
func drawable(size image.Point) bool {
	return size.X > 0 && size.Y > 0 && int64(size.X)*int64(size.Y) <= maxDots
}

// shapeOf is the size of a bitmap, and the bytes of a line of it.
func (s *session) shapeOf(b references.FPDF_BITMAP) (image.Point, int, error) {
	wide, err := s.in.FPDFBitmap_GetWidth(&requests.FPDFBitmap_GetWidth{Bitmap: b})
	if err != nil {
		return image.Point{}, 0, err
	}
	high, err := s.in.FPDFBitmap_GetHeight(&requests.FPDFBitmap_GetHeight{Bitmap: b})
	if err != nil {
		return image.Point{}, 0, err
	}
	stride, err := s.in.FPDFBitmap_GetStride(&requests.FPDFBitmap_GetStride{Bitmap: b})
	if err != nil {
		return image.Point{}, 0, err
	}
	return image.Pt(wide.Width, high.Height), stride.Stride, nil
}

// dots writes in to a line of the engine's, each dot of so many bytes.
func dots(to, from []byte, each int, clear bool) {
	for x := range len(to) / 4 {
		d, p := to[4*x:4*x+4], from[each*x:each*x+each]
		d[3] = 255
		if each == 1 {
			d[0], d[1], d[2] = p[0], p[0], p[0]
			continue
		}
		d[0], d[1], d[2] = p[2], p[1], p[0]
		if clear {
			d[3] = p[3]
		}
	}
}
