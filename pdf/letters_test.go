// letters_test.go: notes on pages whose letters are drawn one by one
//
// Copyright (c) 2027 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// oneByOne draws text with each letter by itself, where the one before ends:
// all as wide as in Courier.
func oneByOne(x, y, size float64, text string) string {
	var b strings.Builder
	for i, r := range text {
		if r != ' ' {
			fmt.Fprintf(&b, "BT /F1 %g Tf %.4f %g Td (%c) Tj ET\n", size, x+float64(i)*0.6*size, y, r)
		}
	}
	return b.String()
}

// The words under a note are said whole, however the page is turned.
func TestNotesOnLettersOneByOne(t *testing.T) {
	for turn, high := range map[int]float64{0: 800, 90: 600, 180: 800, 270: 600} {
		for _, size := range []float64{7, 8, 10, 11, 16} {
			draw := oneByOne(450, high-100, size, "ab")
			for i, row := range []string{"Capo ufficio", "Via Roma 1", "Totale 120,00", "Bari"} {
				draw += oneByOne(50, high-100-float64(i)*size*1.3, size, row)
			}
			data := bytes.Replace(sheet(turn, draw), []byte("/Helvetica"), []byte("/Courier"), 1)
			data = must(t, data, NotesChange{Add: []Note{{Page: 1, Kind: Area, Rect: Rect{45, 100 - size, 300, 100 + size*1.6}}}})
			if all := noted(t, data); len(all) != 1 || all[0].Words != "Capo ufficio Via Roma 1" {
				t.Errorf("turned %d, size %g: %+v", turn, size, all)
			}
		}
	}
}
