// pdfpicture.go: a PDF's pages as pictures
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package document

import (
	"image"
	"image/draw"
	"io"
	"strconv"
	"sync/atomic"

	"github.com/agilira/go-errors"
	"github.com/agilira/ringil-agent-sdk/internal/pdfengine"
	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/requests"
)

// FirstPage is the first page of the PDF r, drawn within width by height
// pixels, in its own proportions.
func FirstPage(r io.ReaderAt, size int64, width, height int, limits Limits) (image.Image, error) {
	pictures, err := PagePictures(r, size, []int{1}, width, height, limits)
	if err != nil {
		return nil, err
	}
	return pictures[0], nil
}

// PDFPageCount returns the number of pages in the PDF r without extracting
// text or scanning page objects.
func PDFPageCount(r io.ReaderAt, size int64, limits Limits) (int, error) {
	limits = limits.withDefaults()
	return pdfengine.With(r, size, limits.Time, func(inst pdfium.Pdfium, src *pdfengine.Reader, stopped *atomic.Bool) (int, error) {
		doc, err := inst.OpenDocument(&requests.OpenDocument{FileReader: src, FileReaderSize: size})
		if err != nil {
			return 0, pdfengine.OpenError(err, stopped.Load(), limits.Time)
		}
		defer func() {
			if !stopped.Load() {
				_, _ = inst.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
			}
		}()
		count, err := inst.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: doc.Document})
		if err != nil {
			return 0, pdfengine.OpenError(err, stopped.Load(), limits.Time)
		}
		return count.PageCount, nil
	})
}

// PagePictures are the pages of the PDF r numbered (from 1) in pages, each
// drawn within width by height pixels, in its own proportions; fewer when
// the time ended with some drawn.
func PagePictures(r io.ReaderAt, size int64, pages []int, width, height int, limits Limits) ([]image.Image, error) {
	limits = limits.withDefaults()
	return pdfengine.With(r, size, limits.Time, func(inst pdfium.Pdfium, src *pdfengine.Reader, stopped *atomic.Bool) ([]image.Image, error) {
		doc, err := inst.OpenDocument(&requests.OpenDocument{FileReader: src, FileReaderSize: size})
		if err != nil {
			return nil, pdfengine.OpenError(err, stopped.Load(), limits.Time)
		}
		defer func() {
			if !stopped.Load() {
				_, _ = inst.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
			}
		}()
		return drawEach(pages, func(n int) (image.Image, error) {
			img, err := pagePicture(inst, requests.Page{ByIndex: &requests.PageByIndex{Document: doc.Document, Index: n - 1}}, width, height, stopped)
			if err != nil && stopped.Load() {
				return nil, pdfengine.OpenError(err, true, limits.Time)
			}
			return img, err
		})
	})
}

// drawEach draws the pages one after the other; those drawn before the time
// ended are kept: six heavy scans took 9.6 of 10 seconds, and none was seen
// where it took more (audit 29/12).
func drawEach(pages []int, draw func(int) (image.Image, error)) ([]image.Image, error) {
	out := make([]image.Image, 0, len(pages))
	for _, n := range pages {
		img, err := draw(n)
		switch {
		case err == nil:
			out = append(out, img)
		case errors.HasCode(err, ErrTooLarge) && len(out) > 0:
			return out, nil
		case errors.HasCode(err, ErrTooLarge):
			return nil, err
		default:
			return nil, errors.Wrap(err, ErrFormat, "the PDF's page "+strconv.Itoa(n)+" cannot be drawn")
		}
	}
	return out, nil
}

func pagePicture(inst pdfium.Pdfium, page requests.Page, width, height int, stopped *atomic.Bool) (image.Image, error) {
	drawn, err := inst.RenderPageInPixels(&requests.RenderPageInPixels{
		Page: page, Width: width, Height: height, RenderFlags: enums.FPDF_RENDER_FLAG_ANNOT,
		RenderForm: true, // what is written in a form's fields
	})
	if err != nil {
		return nil, err
	}
	defer func() {
		if !stopped.Load() {
			drawn.Cleanup()
		}
	}()
	// its pixels are the engine's until then: kept in a copy
	from := drawn.Result.RenderedImage
	out := image.NewRGBA(from.Bounds())
	draw.Draw(out, out.Rect, from, out.Rect.Min, draw.Src)
	return out, nil
}
