// pdftext_test.go: reading stops when it is told to
//
// Copyright (c) 2027 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdftext_test

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/requests"

	"github.com/agilira/ringil-agent-sdk/internal/pdfengine"
	"github.com/agilira/ringil-agent-sdk/internal/pdftext"
)

// page is a PDF of one page, with rows of a hundred digits.
func page(rows int) []byte {
	var c, b strings.Builder
	for i := range rows {
		fmt.Fprintf(&c, "BT /F1 4 Tf 20 %d Td (%s) Tj ET\n", 780-5*i, strings.Repeat("1234567890", 10))
	}
	b.WriteString("%PDF-1.4\n")
	for i, o := range []string{
		"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", c.Len(), &c), "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	} {
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	return []byte(b.String() + "trailer\n<< /Size 6 /Root 1 0 R >>\n%%EOF\n")
}

// A long page is left while its rows are put in order too, not only while its
// characters are taken.
func TestReadStops(t *testing.T) {
	pdf, over := page(50), errors.New("over")
	asked := 0
	_, err := pdfengine.With(bytes.NewReader(pdf), int64(len(pdf)), time.Minute, func(in pdfium.Pdfium, src *pdfengine.Reader, _ *atomic.Bool) (int, error) {
		d, err := in.OpenDocument(&requests.OpenDocument{FileReader: src, FileReaderSize: int64(len(pdf))})
		if err != nil {
			return 0, err
		}
		p, err := in.FPDFText_LoadPage(&requests.FPDFText_LoadPage{Page: requests.Page{ByIndex: &requests.PageByIndex{Document: d.Document}}})
		if err != nil {
			return 0, err
		}
		_, err = pdftext.Read(in, p.TextPage, 1<<20, func() error {
			if asked++; asked > 7 { // its 5,100 characters are taken by the sixth
				return over
			}
			return nil
		})
		return 0, err
	})
	if !errors.Is(err, over) || asked != 8 {
		t.Errorf("asked %d times: %v", asked, err)
	}
}
