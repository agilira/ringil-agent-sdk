// base_test.go: NaN guards on similarity calculation
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package embedgate

import (
	"math"
	"testing"
)

func TestNearOfRejectsNaNQuery(t *testing.T) {
	b := Base{
		Query: []float32{0.1, 0.2},
		Text:  []float32{0.1, 0.2},
	}
	nanQ := []float32{float32(math.NaN()), 1}
	near := b.To(nanQ)
	if score, ok := near.Of([]float32{1, 0}); ok || score != 0 {
		t.Fatalf("got (%v, %v), want (0, false)", score, ok)
	}
}
