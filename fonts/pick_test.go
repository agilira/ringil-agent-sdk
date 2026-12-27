// pick_test.go: tests of pick.go
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package fonts

import (
	"slices"
	"testing"
)

// Every pair, of each mood and of each alphabet, exists as it is asked
// for: what Check says of its own page is nothing.
func TestPairsAreRight(t *testing.T) {
	for i, m := range Moods() {
		pairsRight(t, Need{Moods: []string{m}}, pairsAtOnce)
		pairsRight(t, Need{Moods: []string{m, Moods()[0]}, Skip: pairsAtOnce}, pairsAtOnce)
		for j, script := range Scripts() {
			if j%len(Moods()) == i {
				pairsRight(t, Need{Moods: []string{m}, Script: script}, 1)
			}
		}
	}
	if got := Pairs(Need{Moods: []string{"calm"}, Skip: 5000}); len(got) != 0 {
		t.Errorf("past the last: %v", got)
	}
}

func pairsRight(t *testing.T, n Need, least int) {
	t.Helper()
	pairs, titles := Pairs(n), map[string]bool{}
	if len(pairs) < least {
		t.Errorf("%v: %d pairs", n, len(pairs))
	}
	for _, p := range pairs {
		page := p.Link + "<style>h1{font-family:" + p.TitleStack + "}body{font-family:" + p.TextStack + "}</style>"
		if wrong := Check(page); wrong != nil || len(AskedIn(between(p.Link, `href="`, `"`))) != 2 {
			t.Errorf("%v: %v\n%s", n, wrong, page)
		}
		if titles[p.Title.Name] || p.Title.Name == p.Text.Name || !slices.Contains([]string{"sans", "serif"}, p.Text.Kind) {
			t.Errorf("%v: %s with %s", n, p.Title.Name, p.Text.Name)
		}
		titles[p.Title.Name] = true
		if e, _ := lookup(p.Title.Name); !e.has(p.TitleWeight) {
			t.Errorf("%v: %s has no %d", n, p.Title.Name, p.TitleWeight)
		}
	}
}

func TestPairsSuit(t *testing.T) {
	for _, m := range Moods() {
		pairsRight(t, Need{Moods: []string{m}, Script: "chinese-simplified"}, 1)
	}
	first := Pairs(Need{Moods: []string{"elegant"}})
	if first[0].Title.Name != "Playfair Display" || first[0].Text.Kind != "sans" {
		t.Errorf("%v", first[0])
	}
	for _, p := range Pairs(Need{Moods: []string{"calm"}, Script: "greek"}) {
		for _, name := range []string{p.Title.Name, p.Text.Name} {
			if e, _ := lookup(name); !slices.Contains(e.Scripts, "greek") {
				t.Errorf("%s has no Greek", name)
			}
		}
	}
}
