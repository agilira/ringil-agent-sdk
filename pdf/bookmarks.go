// bookmarks.go: a PDF's bookmarks, its chapters
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"context"
	"io"

	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
)

const (
	// maxBookmarks and maxLevels bound those read: a list that goes round
	// ends there.
	maxBookmarks = 200
	maxLevels    = 2
)

// Bookmark is one, with the page it leads to.
type Bookmark struct {
	Title string
	Page  int
	Depth int // 0 for a chapter, 1 for one in it
}

// Bookmarks are those of the PDF r that lead to a page, in order.
func Bookmarks(ctx context.Context, r io.ReaderAt, size int64) ([]Bookmark, error) {
	return with(ctx, r, size, func(s *session) ([]Bookmark, error) {
		var out []Bookmark
		left := maxBookmarks
		err := s.bookmarks(nil, 0, &left, &out)
		return out, err
	})
}

func (s *session) bookmarks(up *references.FPDF_BOOKMARK, depth int, left *int, out *[]Bookmark) error {
	first, err := s.in.FPDFBookmark_GetFirstChild(&requests.FPDFBookmark_GetFirstChild{Document: s.doc, Bookmark: up})
	if err != nil {
		return err
	}
	for at := first.Bookmark; at != nil && *left > 0; *left-- {
		b, err := s.bookmark(*at)
		if err != nil {
			return err
		}
		if b.Depth = depth; b.Page > 0 {
			*out = append(*out, b)
		}
		if depth+1 < maxLevels {
			if err := s.bookmarks(at, depth+1, left, out); err != nil {
				return err
			}
		}
		next, err := s.in.FPDFBookmark_GetNextSibling(&requests.FPDFBookmark_GetNextSibling{Document: s.doc, Bookmark: *at})
		if err != nil {
			return err
		}
		at = next.Bookmark
	}
	return nil
}

// bookmark is the one at; of page 0 when it leads to none.
func (s *session) bookmark(at references.FPDF_BOOKMARK) (Bookmark, error) {
	title, err := s.in.FPDFBookmark_GetTitle(&requests.FPDFBookmark_GetTitle{Bookmark: at})
	if err != nil {
		return Bookmark{}, err
	}
	b := Bookmark{Title: title.Title}
	to, err := s.in.FPDFBookmark_GetDest(&requests.FPDFBookmark_GetDest{Document: s.doc, Bookmark: at})
	if err != nil || to.Dest == nil {
		return b, nil // a web address, or a broken one
	}
	if n, err := s.in.FPDFDest_GetDestPageIndex(&requests.FPDFDest_GetDestPageIndex{Document: s.doc, Dest: *to.Dest}); err == nil {
		b.Page = n.Index + 1
	}
	return b, nil
}
