// reread.go: a PDF changed read again, before it is given
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"bytes"
	"strconv"
	"time"

	"github.com/agilira/go-errors"
	"github.com/klippa-app/go-pdfium/requests"
)

// held is how much a page holds: characters, and things drawn.
type held struct{ chars, things int }

// rereading is how long the pages are read again for: in a PDF of two
// thousand, all would take a minute.
const rereading = 5 * time.Second

// reread opens data, the PDF as it was written, and is an error unless its
// pages hold all that they have here: those changed first, then the others
// while there is time.
func (s *session) reread(data []byte) error {
	doc, err := s.in.OpenDocument(&requests.OpenDocument{FileReader: bytes.NewReader(data), FileReaderSize: int64(len(data))})
	if err != nil {
		return errors.Wrap(err, ErrInput, "This PDF is damaged: changed, it could not be opened again. Nothing was written.")
	}
	defer func() {
		if !s.stopped.Load() {
			_, _ = s.in.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
		}
	}()
	now := &session{ctx: s.ctx, in: s.in, doc: doc.Document, stopped: s.stopped}
	if now.count, err = now.pages(); err != nil {
		return err
	}
	if now.count != s.count {
		return lost("pages")
	}
	return s.compare(now)
}

// compare is an error when a page of now holds other than here.
func (s *session) compare(now *session) error {
	end := time.Now().Add(rereading)
	for _, changed := range []bool{true, false} {
		for i, m := range s.marks {
			if m != changed {
				continue
			}
			if time.Now().After(end) {
				return nil
			}
			if err := s.same(now, i); err != nil {
				return err
			}
		}
	}
	return nil
}

// same is an error when the i-th page of now holds other than here, but for
// the stamps on it, in which there may be letters.
func (s *session) same(now *session, i int) error {
	want, err := s.holds(i + 1)
	if err != nil {
		return err
	}
	got, err := now.holds(i + 1)
	if err != nil {
		return err
	}
	on := 0
	if s.laid != nil {
		on = len(s.laid[i])
	}
	if got.things != want.things+on || got.chars < want.chars || on == 0 && got.chars > want.chars {
		return lost("something on page " + strconv.Itoa(i+1))
	}
	return now.shows(i+1, s.put[i+1])
}

// shows is an error when nothing is seen on page n where something was put: a
// page may cut off all that comes after what it draws (31/12).
func (s *session) shows(n int, put []box) error {
	if len(put) == 0 {
		return nil
	}
	return s.open(n, func(page requests.Page) error {
		view, err := s.viewOf(page, n)
		if err != nil {
			return err
		}
		m, err := s.drawnAt(page, int(view.wide*scale), int(view.high*scale))
		if err != nil {
			return err
		}
		k := inkOf(m)
		for _, b := range put {
			light, dark := uint8(0), uint8(255)
			k.under(b, view, func(i int) { light, dark = max(light, k.grey[i]), min(dark, k.grey[i]) })
			if int(light)-int(dark) < 10 {
				return errors.New(ErrInput, "What was put on page "+strconv.Itoa(n)+" is not seen there: the page hides it, or it is of the color of what is under it. Nothing was written. Tell the user.")
			}
		}
		return nil
	})
}

func lost(what string) error {
	return errors.New(ErrInput, "This PDF is damaged: changed, it would lose "+what+". Nothing was written. Tell the user: a new copy of it, from whoever made it, can be changed.")
}

// holds is what page n holds.
func (s *session) holds(n int) (h held, err error) {
	err = s.open(n, func(page requests.Page) error {
		things, err := s.in.FPDFPage_CountObjects(&requests.FPDFPage_CountObjects{Page: page})
		if err != nil {
			return err
		}
		t, err := s.in.FPDFText_LoadPage(&requests.FPDFText_LoadPage{Page: page})
		if err != nil {
			return err
		}
		defer func() { _, _ = s.in.FPDFText_ClosePage(&requests.FPDFText_ClosePage{TextPage: t.TextPage}) }()
		chars, err := s.in.FPDFText_CountChars(&requests.FPDFText_CountChars{TextPage: t.TextPage})
		if err != nil {
			return err
		}
		h = held{chars.Count, things.Count}
		return nil
	})
	return h, err
}
