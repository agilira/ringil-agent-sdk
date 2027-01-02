// pdftext_internal_test.go: edge cases in pdftext helpers
//
// Copyright (c) 2027 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdftext

import (
	"math"
	"slices"
	"testing"
)

func TestStepFollowsChecksFontSize(t *testing.T) {
	was := step{x: 5.56, y: 0, size: 10, fine: true, digits: true}
	same := step{x: 5.56, y: 0, size: 10, digits: true}
	smaller := step{x: 5.56, y: 0, size: 6, digits: true}
	unknown := step{x: 5.56, y: 0, size: 0, digits: true}
	if !was.follows(same, true) {
		t.Errorf("expected same-size digits to follow")
	}
	if was.follows(smaller, true) {
		t.Errorf("expected different-size digits not to follow")
	}
	if was.follows(unknown, true) {
		t.Errorf("expected digits with unknown size not to follow")
	}
}

func TestBrokenBounds(t *testing.T) {
	var r reader
	all := []Char{{'\r', 0}, {'\n', 1}}
	if got := r.broken(all, -1); got != apart {
		t.Errorf("broken(-1) = %v, want apart", got)
	}
	if got := r.broken(all, len(all)); got != apart {
		t.Errorf("broken(len) = %v, want apart", got)
	}
	if got := r.broken(all, len(all)-1); got != apart {
		t.Errorf("broken(len-1) = %v, want apart", got)
	}
}

func TestFinite(t *testing.T) {
	if !finite(0, -1.5, 42.25) {
		t.Errorf("expected finite values to pass")
	}
	for _, bad := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if finite(1, bad) {
			t.Errorf("expected %v to be rejected", bad)
		}
	}
}

// The hyphen stays when more of its row comes after it, past a break that is
// none or in the next cell.
func TestNextKeepsHyphenOnLine(t *testing.T) {
	at := func(along, wide float64) place { return place{along: along, up: 100, wide: wide, size: 10} }
	for name, c := range map[string]struct {
		all  []Char
		next known
	}{
		"before a false break": {[]Char{{hyphen, 0}, {'\r', 1}, {'\n', 2}, {'o', 3}}, known{at: 4, place: at(14, 5), ok: true}},
		"before a spaced cell": {[]Char{{hyphen, 0}, {'7', 1}}, known{at: 2, place: at(24, 5), ok: true}},
	} {
		var r reader
		r.last[0] = known{at: 1, place: at(10, 4), ok: true}
		r.last[c.next.at-1] = c.next
		if got, n := r.next(c.all, 0); n != 1 || !slices.Equal(got, []Char{{'-', 0}}) {
			t.Errorf("%s: got %+v, n=%d", name, got, n)
		}
	}
}

func TestInsideRejectsNonPositiveGap(t *testing.T) {
	var r reader
	r.last[0] = known{at: 1, place: place{along: 20, up: 100, wide: 5, size: 10}, ok: true}
	r.last[2] = known{at: 3, place: place{along: 15, up: 100, wide: 5, size: 10}, ok: true}
	all := []Char{{'a', 0}, {' ', 1}, {'b', 2}}
	if r.inside(all, 1) {
		t.Errorf("expected negative gap not to be treated as wide-set word")
	}
}
