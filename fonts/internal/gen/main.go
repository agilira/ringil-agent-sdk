// main.go: Google Fonts' catalog, written into fonts/google.json
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Command gen writes the catalog the app offers (fonts/google.json) from
// Google Fonts' own metadata, the list its site shows: every family, its
// kind, its weights upright and italic, its weight axis; most used first.
// Run by hand when the catalog is to be refreshed:
//
//	go run ./fonts/internal/gen > fonts/google.json
//
// or from a file saved before: go run ./fonts/internal/gen metadata.json.
package main

import (
	"cmp"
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

const source = "https://fonts.google.com/metadata/fonts"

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
	Axes         []struct {
		Tag string  `json:"tag"`
		Min float64 `json:"min"`
		Max float64 `json:"max"`
	} `json:"axes"`
}

func main() {
	data, err := read(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "gen:", err)
		os.Exit(1)
	}
	var m metadata
	if err := json.Unmarshal(data, &m); err != nil {
		fmt.Fprintln(os.Stderr, "gen: not Google Fonts' metadata:", err)
		os.Exit(1)
	}
	write(convert(m.FamilyMetadataList))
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
	e := entry{Family: f.Family, Kind: kind, rank: f.Popularity}
	for style := range f.Fonts {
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
	for _, a := range f.Axes {
		if a.Tag == "wght" {
			e.Axis = []int{int(a.Min), int(a.Max)}
		}
	}
	return e, true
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

func read(args []string) ([]byte, error) {
	if len(args) > 0 {
		return os.ReadFile(args[0]) // #nosec G703 G304 -- the metadata file the developer names
	}
	c := http.Client{Timeout: time.Minute}
	r, err := c.Get(source)
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Body.Close() }()
	if r.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", source, r.Status)
	}
	return io.ReadAll(io.LimitReader(r.Body, 64<<20))
}
