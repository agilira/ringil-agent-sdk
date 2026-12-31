// testbook.go: small workbooks for the tests
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package testbook makes and reads the small workbooks the tests use.
package testbook

import (
	"testing"

	spreadsheets "github.com/agilira/go-spreadsheets"
)

// Write makes a workbook at path: first in A1, 32 in A2 and formula, with no
// result, in A3 ("" for none).
func Write(t *testing.T, path, formula string, first float64) {
	t.Helper()
	f := spreadsheets.NewFile()
	for cell, v := range map[string]float64{"A1": first, "A2": 32} {
		if err := f.SetCellValue("Sheet1", cell, v); err != nil {
			t.Fatal(err)
		}
	}
	if formula != "" {
		if err := f.SetCellFormula("Sheet1", "A3", formula); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.SaveAs(path); err != nil {
		t.Fatal(err)
	}
}

// Total is what A3 of the workbook at path shows.
func Total(t *testing.T, path string) string {
	t.Helper()
	f, err := spreadsheets.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	v, err := f.GetCellValue("Sheet1", "A3")
	if err != nil {
		t.Fatal(err)
	}
	return v
}
