// pages.go: a PDF's pages turned, moved and removed
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/agilira/go-errors"
	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/requests"
)

// listed are the pages said, from 1, in the order said, each once: "1,3-5",
// "all".
func listed(said string, count int) ([]int, error) {
	said = strings.ReplaceAll(said, " ", "")
	if said == "" && count == 1 {
		said = "1"
	}
	if said == "" {
		return nil, errors.New(ErrInput, "Say which pages, such as 1,3-5.")
	}
	if strings.EqualFold(said, "all") {
		said = "1-" + strconv.Itoa(count)
	}
	var out []int
	seen := make([]bool, count+1)
	for part := range strings.SplitSeq(said, ",") {
		from, to, err := between(part, count)
		if err != nil {
			return nil, err
		}
		for n := from; n <= to; n++ {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	return out, nil
}

// between are the first and the last page of "4" or "3-5".
func between(part string, count int) (int, int, error) {
	a, b, ranged := strings.Cut(part, "-")
	if !ranged {
		b = a
	}
	from, err := strconv.Atoi(a)
	to, err2 := strconv.Atoi(b)
	switch {
	case err != nil || err2 != nil || from > to:
		return 0, 0, errors.New(ErrInput, strconv.Quote(part)+" is not a page, nor pages such as 3-5.")
	case from < 1 || to > count:
		return 0, 0, errors.New(ErrInput, "There is no page "+part+": the PDF has "+strconv.Itoa(count)+".")
	}
	return from, to, nil
}

func (s *session) page(n int) requests.Page {
	return requests.Page{ByIndex: &requests.PageByIndex{Document: s.doc, Index: n - 1}}
}

// rotate turns pages from how they are seen now.
func (s *session) rotate(c Change) error {
	s.paged, s.put = true, nil
	c.Turn = cmp.Or(c.Turn, 90)
	if c.Turn != 90 && c.Turn != 180 && c.Turn != 270 {
		return errors.New(ErrInput, "turn is 90, 180 or 270.")
	}
	pages, err := listed(c.Pages, s.count)
	if err != nil {
		return err
	}
	if s.turned == nil {
		s.turned = slices.Repeat([]int{-1}, s.count)
	}
	for _, n := range pages {
		if err := s.turn(n, c.Turn); err != nil {
			return err
		}
	}
	return nil
}

// turn turns page n by so many degrees, and notes how it was at first.
func (s *session) turn(n, by int) error {
	was, err := s.degrees(n)
	if err != nil {
		return err
	}
	if s.turned[n-1] < 0 {
		s.turned[n-1] = was
	}
	now := (was + by) / 90 % 4
	if _, err := s.in.FPDFPage_SetRotation(&requests.FPDFPage_SetRotation{Page: s.page(n), Rotate: enums.FPDF_PAGE_ROTATION(now)}); err != nil {
		return err
	}
	s.marks[n-1] = true
	return nil
}

// degrees is how much page n is turned now.
func (s *session) degrees(n int) (int, error) {
	r, err := s.in.FPDFPage_GetRotation(&requests.FPDFPage_GetRotation{Page: s.page(n)})
	if err != nil {
		return 0, err
	}
	return int(r.PageRotation) * 90, nil
}

// sayTurns says how the pages turned that were turned already are now: a
// model turned one by 90 degrees, then by 270 to have it the other way, and
// said it was, when it was straight again (31/12).
func (s *session) sayTurns() error {
	all := map[[2]int][]int{}
	for i, was := range s.turned {
		if was <= 0 {
			continue
		}
		now, err := s.degrees(i + 1)
		if err != nil {
			return err
		}
		all[[2]int{was, now}] = append(all[[2]int{was, now}], i+1)
	}
	for _, t := range slices.SortedFunc(maps.Keys(all), func(a, b [2]int) int { return slices.Compare(a[:], b[:]) }) {
		s.notes = append(s.notes, "Turns add up. Turned "+strconv.Itoa(t[0])+" degrees before this, and "+strconv.Itoa(t[1])+" now: "+pagesSaid(all[t])+".")
	}
	return nil
}

// move puts pages, in the order said, after another.
func (s *session) move(c Change) error {
	s.paged, s.put = true, nil
	pages, err := listed(c.Pages, s.count)
	if err != nil {
		return err
	}
	if c.After == nil || *c.After < 0 || *c.After > s.count {
		return errors.New(ErrInput, "after is the page they go after, from 0, which puts them first, to "+strconv.Itoa(s.count)+".")
	}
	if slices.Contains(pages, *c.After) {
		return errors.New(ErrInput, "Page "+strconv.Itoa(*c.After)+" is among those moved: say one that stays.")
	}
	index, to := make([]int, len(pages)), *c.After
	for i, n := range pages {
		index[i] = n - 1
		if n < *c.After {
			to--
		}
	}
	if _, err := s.in.FPDF_MovePages(&requests.FPDF_MovePages{Document: s.doc, PageIndices: index, DestPageIndex: to}); err != nil {
		return err
	}
	s.moved(index, to)
	return nil
}

// moved follows the marks of the pages at index, put at to: those moved
// are changed.
func (s *session) moved(index []int, to int) {
	s.marks = slices.Insert(without(s.marks, index), to, slices.Repeat([]bool{true}, len(index))...)
	if s.turned != nil {
		s.turned = put(s.turned, index, to)
	}
	if s.laid != nil {
		s.laid = put(s.laid, index, to)
	}
}

// put is all with those at index put at to.
func put[T any](all []T, index []int, to int) []T {
	them := make([]T, len(index))
	for i, at := range index {
		them[i] = all[at]
	}
	return slices.Insert(without(all, index), to, them...)
}

// without are those of all not at index.
func without[T any](all []T, index []int) []T {
	left := make([]T, 0, len(all))
	for i, m := range all {
		if !slices.Contains(index, i) {
			left = append(left, m)
		}
	}
	return left
}

// remove takes pages away, or all but those to keep.
func (s *session) remove(c Change) error {
	s.paged, s.put = true, nil
	pages, err := listed(c.Pages, s.count)
	if err != nil {
		return err
	}
	if c.Action == "keep" {
		pages = s.others(pages)
	}
	if len(pages) == s.count {
		return errors.New(ErrInput, "A PDF keeps at least one page.")
	}
	slices.Sort(pages)
	index := make([]int, len(pages))
	for i, n := range slices.Backward(pages) {
		index[i] = n - 1
		if _, err := s.in.FPDFPage_Delete(&requests.FPDFPage_Delete{Document: s.doc, PageIndex: n - 1}); err != nil {
			return err
		}
	}
	s.removed = s.removed || len(pages) > 0
	s.marks = without(s.marks, index)
	if s.turned != nil {
		s.turned = without(s.turned, index)
	}
	if s.laid != nil {
		s.laid = without(s.laid, index)
	}
	s.count = len(s.marks)
	return nil
}

func (s *session) others(pages []int) []int {
	var out []int
	for n := 1; n <= s.count; n++ {
		if !slices.Contains(pages, n) {
			out = append(out, n)
		}
	}
	return out
}
