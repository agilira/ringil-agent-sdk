// cellformat.go: an Excel cell's number as the person sees it, a day as a
// day and a share as a percentage
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package document

import (
	"encoding/xml"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// cellKind is what the format of a cell makes of its number.
type cellKind int

const (
	plainCell cellKind = iota
	dayCell
	hourCell
	dayHourCell
	percentCell
)

// builtinKinds are the formats Excel has by number, from-to; the others are
// written in the workbook, or plain numbers.
var builtinKinds = []struct {
	from, to int
	kind     cellKind
}{
	{9, 10, percentCell}, {14, 17, dayCell}, {18, 21, hourCell}, {22, 22, dayHourCell},
	{27, 31, dayCell}, {32, 35, hourCell}, {36, 36, dayCell}, {50, 58, dayCell},
}

func builtinKind(id int) cellKind {
	for _, b := range builtinKinds {
		if id >= b.from && id <= b.to {
			return b.kind
		}
	}
	return plainCell
}

// notLetters are the parts of a format that are not its letters: words in
// quotes, one letter kept as it is, colors and countries.
var notLetters = regexp.MustCompile(`"[^"]*"|\\.|\[[^\]]*\]|_.|\*.`)

// addedUp are hours that add up ([h]:mm), no hour of a day: they stay a
// number.
var addedUp = regexp.MustCompile(`(?i)\[(h+|m+|s+)\]`)

// kindOf is what a written format shows.
func kindOf(code string) cellKind {
	letters, _, _ := strings.Cut(notLetters.ReplaceAllString(strings.ToLower(code), ""), ";")
	if addedUp.MatchString(code) || strings.Contains(letters, "general") {
		return plainCell
	}
	hour := strings.ContainsAny(letters, "hs")
	switch {
	case hour && strings.ContainsAny(letters, "yd"):
		return dayHourCell
	case hour:
		return hourCell
	case strings.ContainsAny(letters, "ydm"):
		return dayCell
	case strings.Contains(letters, "%"):
		return percentCell
	}
	return plainCell
}

// book is what the cells of a workbook need to be read.
type book struct {
	shared []string
	kinds  []cellKind // of each style
	from04 bool       // it counts its days from 1904
}

// styleReader reads the formats of the styles cells name by their place.
type styleReader struct {
	written map[int]cellKind
	kinds   []cellKind
	inCells bool
}

func cellKinds(p *pack) ([]cellKind, error) {
	b, err := p.open("xl/styles.xml")
	if err != nil || b == nil {
		return nil, err
	}
	r := &styleReader{written: map[int]cellKind{}}
	err = walk{start: r.start, end: r.end}.run(b, "xl/styles.xml")
	return r.kinds, err
}

func (r *styleReader) start(name string, a []xml.Attr) error {
	id, _ := strconv.Atoi(attr(a, "numFmtId"))
	switch {
	case name == "numFmt":
		r.written[id] = kindOf(attr(a, "formatCode"))
	case name == "cellXfs":
		r.inCells = true
	case name == "xf" && r.inCells:
		kind, ok := r.written[id]
		if !ok {
			kind = builtinKind(id)
		}
		r.kinds = append(r.kinds, kind)
	}
	return nil
}

func (r *styleReader) end(name string) error {
	if name == "cellXfs" {
		r.inCells = false
	}
	return nil
}

func parseCellNumber(v string) (float64, bool) {
	n, err := strconv.ParseFloat(v, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return 0, false
	}
	return n, true
}

// shown is the number v in a cell of that style: a day as 2026-01-31, as the
// tools take it. What is no such number stays as it is.
func (k *book) shown(v, style string) string {
	kind := k.kind(style)
	n, ok := parseCellNumber(v)
	if !ok || kind == plainCell {
		return v
	}
	if kind == percentCell {
		return strconv.FormatFloat(n*100, 'g', 12, 64) + "%"
	}
	if n < 0 || n >= 2958466 { // past the year 9999
		return v
	}
	if kind == dayCell {
		n = math.Floor(n)
	}
	return k.day(n).Format(map[cellKind]string{dayCell: time.DateOnly, hourCell: "15:04:05", dayHourCell: "2006-01-02 15:04"}[kind])
}

// kind is what the cells of that style show.
func (k *book) kind(style string) cellKind {
	i, err := strconv.Atoi(style)
	if err != nil || i < 0 || i >= len(k.kinds) {
		return plainCell
	}
	return k.kinds[i]
}

// day is the day Excel means by n. It has a 29 February 1900 there never
// was: the days before are one further on.
func (k *book) day(n float64) time.Time {
	first := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	switch {
	case k.from04:
		first = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
	case n < 60:
		first = first.AddDate(0, 0, 1)
	}
	whole, part := math.Modf(n)
	return first.AddDate(0, 0, int(whole)).Add(time.Duration(math.Round(part*86400)) * time.Second)
}
