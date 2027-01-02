// paper_office.go: the paper a Word or PowerPoint file is printed on
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package camera

import (
	"archive/zip"
	"bytes"
	"cmp"
	"encoding/xml"
	"io"
	"math"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
)

const (
	perPoint = perInch / 72
	// maxOfficePaper bounds the total bytes read across all parts for paper size.
	maxOfficePaper = 64 << 20
	// maxZipParts bounds the zip directory entries inspected for paper size: a
	// real deck of hundreds of slides, with notes and pictures, has thousands.
	maxZipParts = 20000
)

// sized are the parts of a file that say how large its pages are.
var sized = regexp.MustCompile(`^(?:word/document|ppt/presentation)\d*\.xml$`)

// officePaper is as wide as the widest page of the file, and as tall as the
// tallest: the browsers print on one paper, and each page is given its own
// size back after. A4 when it does not say.
func officePaper(path string, data []byte) Paper {
	p := Paper{Asked: true}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err == nil && len(z.File) <= maxZipParts {
		left := int64(maxOfficePaper)
		for _, f := range z.File {
			if left <= 0 {
				break
			}
			if sized.MatchString(f.Name) {
				p.grow(f, &left)
			}
		}
	}
	usual := sheets["letter"] // what Word takes, and the library, for one that does not say
	if strings.HasPrefix(strings.ToLower(filepath.Ext(path)), ".ppt") {
		usual = [2]float64{10 * perInch, 7.5 * perInch}
	}
	p.Wide, p.High = bounded(cmp.Or(p.Wide, usual[0])), bounded(cmp.Or(p.High, usual[1]))
	return p
}

func bounded(side float64) float64 { return min(max(side, minPaper), maxPaper) }

// grow has p hold the pages that the part f says the size of, drawing from
// the shared byte budget left.
func (p *Paper) grow(f *zip.File, left *int64) {
	if *left <= 0 {
		return
	}
	r, err := f.Open()
	if err != nil {
		return
	}
	defer func() { _ = r.Close() }()
	lr := &io.LimitedReader{R: r, N: *left}
	defer func() { *left = lr.N }()
	d := xml.NewDecoder(lr)
	for {
		t, err := d.RawToken()
		if err != nil {
			return
		}
		e, ok := t.(xml.StartElement)
		switch {
		case ok && e.Name.Local == "pgSz": // twentieths of a point
			p.hold(side(e, "w", perPoint/20), side(e, "h", perPoint/20))
		case ok && e.Name.Local == "sldSz": // 12700 to a point
			p.hold(side(e, "cx", perPoint/12700), side(e, "cy", perPoint/12700))
		}
	}
}

func (p *Paper) hold(wide, high float64) { p.Wide, p.High = max(p.Wide, wide), max(p.High, high) }

// side is the length that the attribute name of e says, in units.
func side(e xml.StartElement, name string, unit float64) float64 {
	for _, a := range e.Attr {
		if a.Name.Local == name {
			if v, err := strconv.ParseFloat(a.Value, 64); err == nil && finite(v) {
				return v * unit
			}
		}
	}
	return 0
}

// holds is an error unless there are pages, and each is on the paper whole.
func (p Paper) holds(sizes [][2]float64) error {
	if len(sizes) == 0 {
		return errors.New(clierr.Usage, "it could not be drawn: it is damaged, protected, or too long")
	}
	for _, s := range sizes {
		if math.IsNaN(s[0]+s[1]) || s[0] <= 0 || s[1] <= 0 || s[0]*perPoint > p.Wide+1 || s[1]*perPoint > p.High+1 {
			return errors.New(clierr.Usage, "its pages are of a size that cannot be printed")
		}
	}
	return nil
}
