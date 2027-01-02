// office_links.go: where the shapes and the pictures of a presentation go
// when clicked, for its PDF
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"archive/zip"
	"bytes"
	"cmp"
	"encoding/json"
	"encoding/xml"
	"html"
	"io"
	"path"
	"regexp"
)

// maxLinksBytes, maxSlides and maxOfficeLinks bound what is read of a
// presentation for its shape links.
const (
	maxLinksBytes  = 64 << 20
	maxSlides      = 2000
	maxOfficeLinks = 5000
)

var slidePart = regexp.MustCompile(`^ppt/slides/slide\d+\.xml$`)

// printedPage says in the page that it is for a PDF, with the links that the
// library does not tell: those of a whole shape, or picture, by slide and by
// the shape's number.
func printedPage(name string, data []byte) string {
	const printed = " data-print"
	if officeFormat(name) != "pptx" {
		return printed
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return printed
	}
	all := slideLinks(z)
	if len(all) == 0 {
		return printed
	}
	said, _ := json.Marshal(all)
	return printed + ` data-links="` + html.EscapeString(string(said)) + `"`
}

// slideLinks are the links of the shapes of each slide that has some.
func slideLinks(z *zip.Reader) map[string]map[string]string {
	all, left, slides, room := map[string]map[string]string{}, int64(maxLinksBytes), 0, maxOfficeLinks
	for _, f := range z.File {
		if !slidePart.MatchString(f.Name) {
			continue
		}
		if slides++; slides > maxSlides {
			break
		}
		if on := shapeLinks(z, f.Name, &left, room); len(on) > 0 {
			all[f.Name] = on
			room -= len(on)
		}
	}
	return all
}

// shapeLinks is where each shape of the slide goes, room of them at most: an
// address, a part, or what it does (ppaction://...).
func shapeLinks(z *zip.Reader, slide string, left *int64, room int) map[string]string {
	if room <= 0 {
		return nil
	}
	goes, on, shape := targets(z, slide, left), map[string]string{}, ""
	elements(z, slide, left, func(e xml.StartElement) bool {
		switch e.Name.Local {
		case "cNvPr":
			shape = attribute(e, "", "id")
		case "txBody", "graphic": // the links in it are of its words
			shape = ""
		case "hlinkClick":
			if to := clicked(e, goes); shape != "" && to != "" {
				on[shape] = to
			}
		}
		return len(on) < room
	})
	return on
}

// clicked is where a click on e goes, nothing when nowhere.
func clicked(e xml.StartElement, goes map[string]string) string {
	to := cmp.Or(goes[attribute(e, "r", "id")], attribute(e, "", "action"))
	if to == "ppaction://noaction" {
		return ""
	}
	return to
}

// targets are what the part names by a number of its own.
func targets(z *zip.Reader, part string, left *int64) map[string]string {
	out := map[string]string{}
	elements(z, path.Dir(part)+"/_rels/"+path.Base(part)+".rels", left, func(e xml.StartElement) bool {
		if len(out) >= maxOfficeLinks {
			return false
		}
		if e.Name.Local == "Relationship" {
			out[attribute(e, "", "Id")] = attribute(e, "", "Target")
		}
		return true
	})
	return out
}

// elements does each element of the part, as far as it can be read within left
// bytes, stopping early when do returns false.
func elements(z *zip.Reader, part string, left *int64, do func(xml.StartElement) bool) {
	if *left <= 0 {
		return
	}
	f, err := z.Open(part)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	lr := &io.LimitedReader{R: f, N: *left}
	defer func() { *left = lr.N }()
	d := xml.NewDecoder(lr)
	for {
		t, err := d.RawToken()
		if err != nil {
			return
		}
		if e, ok := t.(xml.StartElement); ok && !do(e) {
			return
		}
	}
}

func attribute(e xml.StartElement, space, name string) string {
	for _, a := range e.Attr {
		if a.Name.Space == space && a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}
