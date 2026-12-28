// pdfpicture.go: a PDF's first page as a picture
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package document

import (
	"image"
	"image/draw"
	"io"
	"sync/atomic"

	"github.com/agilira/go-errors"
	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/requests"
)

// FirstPage is the first page of the PDF r, drawn within width by height
// pixels, in its own proportions.
func FirstPage(r io.ReaderAt, size int64, width, height int, limits Limits) (image.Image, error) {
	limits = limits.withDefaults()
	return withPDF(r, size, limits, func(inst pdfium.Pdfium, src *dropReader, stopped *atomic.Bool) (image.Image, error) {
		doc, err := inst.OpenDocument(&requests.OpenDocument{FileReader: src, FileReaderSize: size})
		if err != nil {
			return nil, openError(err, stopped.Load(), limits.Time)
		}
		defer func() {
			if !stopped.Load() {
				_, _ = inst.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
			}
		}()
		page, err := inst.RenderPageInPixels(&requests.RenderPageInPixels{
			Page:  requests.Page{ByIndex: &requests.PageByIndex{Document: doc.Document}},
			Width: width, Height: height, RenderFlags: enums.FPDF_RENDER_FLAG_ANNOT,
		})
		if err != nil {
			if stopped.Load() {
				return nil, openError(err, true, limits.Time)
			}
			return nil, errors.Wrap(err, ErrFormat, "the PDF's first page cannot be drawn")
		}
		defer func() {
			if !stopped.Load() {
				page.Cleanup()
			}
		}()
		// its pixels are the engine's until then: kept in a copy
		from := page.Result.RenderedImage
		out := image.NewRGBA(from.Bounds())
		draw.Draw(out, out.Rect, from, out.Rect.Min, draw.Src)
		return out, nil
	})
}
