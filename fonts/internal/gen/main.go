// main.go: Google Fonts' catalog, written into fonts/google.json
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Command gen writes the catalog the app offers (fonts/google.json) from
// Google Fonts' own metadata, the list its site shows: every family, its
// kind, its weights upright and italic, its weight axis, the alphabets it
// has; most used first; and what each looks like (its tags: calm, vintage,
// geometric), as Google's people scored them. Run by hand when the catalog
// is to be refreshed:
//
//	go run ./fonts/internal/gen > fonts/google.json
//
// or from files saved before: go run ./fonts/internal/gen metadata.json
// families.csv.
package main

import (
	"bytes"
	"cmp"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	source = "https://fonts.google.com/metadata/fonts"
	tags   = "https://raw.githubusercontent.com/google/fonts/main/tags/all/families.csv"
)

// leastScore is the score, of 100, from which a tag says something of a
// family.
const leastScore = 40

type metadata struct {
	FamilyMetadataList []family `json:"familyMetadataList"`
}

// entry is one family as fonts/catalog.go reads it.
type entry struct {
	Family  string `json:"f"`
	Kind    string `json:"k"`
	Upright []int  `json:"w,omitempty"`
	Italic  []int  `json:"i,omitempty"`
	Axis    []int  `json:"a,omitempty"`
	// Axes are its others: opsz, wdth.
	Axes []string `json:"x,omitempty"`
	// Scripts are its alphabets; Of, the one it is made for when it is
	// not the Latin. Tags are its scores by tag.
	Scripts []string       `json:"s,omitempty"`
	Of      string         `json:"o,omitempty"`
	Tags    map[string]int `json:"t,omitempty"`
	rank    int
}

var kinds = map[string]string{
	"Sans Serif":  "sans",
	"Serif":       "serif",
	"Monospace":   "mono",
	"Display":     "display",
	"Handwriting": "handwriting",
}

// family is a family of the metadata.
type family = struct {
	Family       string              `json:"family"`
	Category     string              `json:"category"`
	Popularity   int                 `json:"popularity"`
	Fonts        map[string]struct{} `json:"fonts"`
	IsOpenSource bool                `json:"isOpenSource"`
	Subsets      []string            `json:"subsets"`
	Primary      string              `json:"primaryScript"`
	Axes         []struct {
		Tag string  `json:"tag"`
		Min float64 `json:"min"`
		Max float64 `json:"max"`
	} `json:"axes"`
}

func main() {
	from := []string{source, tags}
	copy(from, os.Args[1:])
	data, err := read(from[0])
	scores, err2 := read(from[1])
	if err := cmp.Or(err, err2); err != nil {
		fmt.Fprintln(os.Stderr, "gen:", err)
		os.Exit(1)
	}
	var m metadata
	if err := json.Unmarshal(data, &m); err != nil {
		fmt.Fprintln(os.Stderr, "gen: not Google Fonts' metadata:", err)
		os.Exit(1)
	}
	of, err := scored(scores)
	if err != nil {
		fmt.Fprintln(os.Stderr, "gen: not Google Fonts' tags:", err)
		os.Exit(1)
	}
	all := convert(m.FamilyMetadataList)
	for i := range all {
		all[i].Tags = of[all[i].Family]
	}
	write(all)
}

// scored are the tags of each family that say something of it, by their
// last name, lower case: of the lines family,axes,/Group/Tag,score, those
// of the family as it is.
func scored(data []byte) (map[string]map[string]int, error) {
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	lines, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	out := map[string]map[string]int{}
	for _, l := range lines {
		if len(l) != 4 || l[1] != "" {
			continue
		}
		name := tagName(l[2])
		score, err := strconv.ParseFloat(strings.TrimSpace(l[3]), 64)
		if err != nil || score < leastScore || name == "" {
			continue
		}
		if out[l[0]] == nil {
			out[l[0]] = map[string]int{}
		}
		out[l[0]][name] = int(score)
	}
	return out, nil
}

// tagName is /Group/Tag as the catalog has it: with its group where the
// tag alone would not say it; "" for one that says nothing of the look.
func tagName(tag string) string {
	parts := strings.Split(strings.ToLower(tag), "/")
	if len(parts) != 3 {
		return ""
	}
	switch parts[1] {
	case "quality", "seasonal":
		return ""
	case "serif", "sans", "slab", "script":
		return parts[1] + " " + parts[2]
	}
	return parts[2]
}

// convert is the catalog's families, most used first: the open ones of
// a kind it knows.
func convert(all []family) []entry {
	var out []entry
	for _, f := range all {
		if e, ok := entryOf(f); ok {
			out = append(out, e)
		}
	}
	slices.SortStableFunc(out, func(a, b entry) int {
		return cmp.Or(cmp.Compare(a.rank, b.rank), cmp.Compare(a.Family, b.Family))
	})
	return out
}

func entryOf(f family) (entry, bool) {
	kind, ok := kinds[f.Category]
	if !ok || !f.IsOpenSource || f.Family == "" {
		return entry{}, false
	}
	e := entry{Family: f.Family, Kind: kind, rank: f.Popularity, Of: f.Primary}
	e.Scripts = scripts(f.Subsets)
	e.weights(f.Fonts)
	for _, a := range f.Axes {
		if a.Tag == "wght" {
			e.Axis = []int{int(a.Min), int(a.Max)}
			continue
		}
		e.Axes = append(e.Axes, a.Tag)
	}
	return e, true
}

// scripts are the alphabets among a family's subsets.
func scripts(subsets []string) []string {
	var out []string
	for _, s := range subsets {
		if s != "menu" && !strings.HasPrefix(s, "symbols") && s != "math" && s != "emoji" && !strings.HasSuffix(s, "-ext") {
			out = append(out, s)
		}
	}
	slices.Sort(out)
	return out
}

// weights reads a family's styles: 400, 700i.
func (e *entry) weights(styles map[string]struct{}) {
	for style := range styles {
		w, err := strconv.Atoi(strings.TrimSuffix(style, "i"))
		switch {
		case err != nil:
		case strings.HasSuffix(style, "i"):
			e.Italic = append(e.Italic, w)
		default:
			e.Upright = append(e.Upright, w)
		}
	}
	slices.Sort(e.Upright)
	slices.Sort(e.Italic)
}

// write prints the catalog, a family a line.
func write(out []entry) {
	fmt.Println("[")
	for i, e := range out {
		line, _ := json.Marshal(e)
		sep := ","
		if i == len(out)-1 {
			sep = ""
		}
		fmt.Printf("%s%s\n", line, sep)
	}
	fmt.Println("]")
}

func read(from string) ([]byte, error) {
	if !strings.HasPrefix(from, "https://") {
		return os.ReadFile(from) // #nosec G703 G304 -- the file the developer names
	}
	c := http.Client{Timeout: time.Minute}
	r, err := c.Get(from)
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Body.Close() }()
	if r.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", from, r.Status)
	}
	return io.ReadAll(io.LimitReader(r.Body, 64<<20))
}
