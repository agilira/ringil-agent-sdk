// contrast.go: how readable one colour is on another (WCAG 2)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package docstyle

import (
	"math"
	"strconv"
)

// contrast is the WCAG 2 contrast ratio of two #rrggbb colours, 1 to 21.
func contrast(a, b string) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// luminance is a #rrggbb colour's relative luminance.
func luminance(c string) float64 {
	channel := func(i int) float64 {
		v, _ := strconv.ParseUint(c[i:i+2], 16, 8)
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(1) + 0.7152*channel(3) + 0.0722*channel(5)
}

// ratio writes a contrast ratio as people read it: 4.5:1.
func ratio(r float64) string {
	return strconv.FormatFloat(math.Floor(r*10)/10, 'f', -1, 64) + ":1"
}
