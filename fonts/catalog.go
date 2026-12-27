// catalog.go: the typefaces a document may take
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package fonts is the typefaces a document may take (18/12, Antonio):
// the computer's own, and Google Fonts' whole catalog, each shown in
// itself. A Google family is fetched the first time it is needed, its
// name alone for a preview, and kept on the computer (Cache): from then
// on the page and its exports read it from there, never from the net.
package fonts

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// The kinds of typeface, as Google Fonts sorts them.
const (
	KindSans        = "sans"
	KindSerif       = "serif"
	KindMono        = "mono"
	KindDisplay     = "display"
	KindHandwriting = "handwriting"
)

// Where a family comes from.
const (
	SourceSystem = "system" // installed on this computer
	SourceGoogle = "google" // Google Fonts, fetched and kept (Cache)
)

// Family is a typeface as the picker lists it.
type Family struct {
	Name string `json:"name"`
	// Kind is one of the Kind constants; a system family's is mono or ""
	// (its file does not say more).
	Kind   string `json:"kind,omitzero"`
	Source string `json:"source"`
}

//go:embed google.json
var googleJSON []byte

// entry is a family of google.json (written by internal/gen): its
// weights upright and italic, and its weight axis when it has one.
type entry struct {
	Family  string `json:"f"`
	Kind    string `json:"k"`
	Upright []int  `json:"w,omitempty"`
	Italic  []int  `json:"i,omitempty"`
	Axis    []int  `json:"a,omitempty"`
	// Axes are its others: opsz, wdth.
	Axes []string `json:"x,omitempty"`
	// Scripts are its alphabets, Of the one it is made for when it is not
	// the Latin; Tags are what it looks like, each of 100 (pick.go).
	Scripts []string       `json:"s,omitempty"`
	Of      string         `json:"o,omitempty"`
	Tags    map[string]int `json:"t,omitempty"`
}

var (
	catalogOnce sync.Once
	catalog     []entry
	byName      map[string]int
	bySlug      map[string]int
)

func entries() []entry {
	catalogOnce.Do(func() {
		if err := json.Unmarshal(googleJSON, &catalog); err != nil {
			panic("fonts: google.json: " + err.Error()) // embedded: a test reads it
		}
		byName = make(map[string]int, len(catalog))
		bySlug = make(map[string]int, len(catalog))
		for i, e := range catalog {
			byName[e.Family] = i
			bySlug[slugOf(e.Family)] = i
		}
	})
	return catalog
}

// Google is Google Fonts' catalog, the most used first.
func Google() []Family {
	all := entries()
	out := make([]Family, len(all))
	for i, e := range all {
		out[i] = Family{Name: e.Family, Kind: e.Kind, Source: SourceGoogle}
	}
	return out
}

// Lookup is the Google family of that name, as the catalog spells it.
func Lookup(name string) (Family, bool) {
	e, ok := lookup(name)
	return Family{Name: e.Family, Kind: e.Kind, Source: SourceGoogle}, ok
}

func lookup(name string) (entry, bool) {
	entries()
	i, ok := byName[name]
	if !ok {
		return lookupUnlisted(name)
	}
	return catalog[i], true
}

// lookupSlug is the catalog's family whose folder is slug.
func lookupSlug(slug string) (entry, bool) {
	entries()
	i, ok := bySlug[slug]
	if !ok {
		return lookupUnlisted(slug)
	}
	return catalog[i], true
}

// A text's weights: regular, medium, semibold (the headings), bold.
const textLow, textHigh = 400, 700

// request is the family's part of a css2 query: the weights of a text it
// has, upright and italic, as Google's API wants them (sorted, italic
// after upright); a family with none of them, its nearest.
func (e entry) request() string {
	if q, ok := e.axisRequest(); ok {
		return q
	}
	up, it := within(e.Upright), within(e.Italic)
	switch {
	case len(up) > 0 || len(it) > 0:
	case len(e.Upright) > 0:
		up = []int{nearest(e.Upright)}
	default: // an italic alone (Molle)
		it = []int{nearest(e.Italic)}
	}
	if len(up) == 1 && up[0] == textLow && len(it) == 0 {
		return e.Family
	}
	return e.styled(numbers(up), len(it) > 0, numbers(it))
}

// axisRequest is the request of a family with a weight axis that meets
// a text's weights: their span, upright and italic; false otherwise.
func (e entry) axisRequest() (string, bool) {
	if len(e.Axis) != 2 {
		return "", false
	}
	lo, hi := max(e.Axis[0], textLow), min(e.Axis[1], textHigh)
	if lo > hi {
		return "", false
	}
	span := strconv.Itoa(lo) + ".." + strconv.Itoa(hi)
	if lo == hi {
		span = strconv.Itoa(lo)
	}
	return e.styled([]string{span}, hasAny(e.Italic, lo, hi), []string{span}), true
}

// previewRequest is one face of the family, for its name in it: the
// regular, else the weight nearest it, else an italic's.
func (e entry) previewRequest() string {
	switch {
	case slices.Contains(e.Upright, textLow) || (len(e.Upright) == 0 && len(e.Italic) == 0):
		return e.Family
	case len(e.Upright) > 0:
		return e.Family + ":wght@" + strconv.Itoa(nearest(e.Upright))
	}
	return e.Family + ":ital,wght@1," + strconv.Itoa(nearest(e.Italic))
}

func (e entry) styled(up []string, italic bool, it []string) string {
	if !italic {
		return fmt.Sprintf("%s:wght@%s", e.Family, strings.Join(up, ";"))
	}
	var parts []string
	for _, w := range up {
		parts = append(parts, "0,"+w)
	}
	for _, w := range it {
		parts = append(parts, "1,"+w)
	}
	return fmt.Sprintf("%s:ital,wght@%s", e.Family, strings.Join(parts, ";"))
}

func within(ws []int) []int {
	var out []int
	for _, w := range ws {
		if w >= textLow && w <= textHigh {
			out = append(out, w)
		}
	}
	return out
}

func hasAny(ws []int, lo, hi int) bool {
	return slices.ContainsFunc(ws, func(w int) bool { return w >= lo && w <= hi })
}

// nearest is the weight closest to a text's regular (400 when none).
func nearest(ws []int) int {
	best := textLow
	for i, w := range ws {
		if i == 0 || abs(w-textLow) < abs(best-textLow) {
			best = w
		}
	}
	return best
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func numbers(ws []int) []string {
	out := make([]string, len(ws))
	for i, w := range ws {
		out[i] = strconv.Itoa(w)
	}
	return out
}
