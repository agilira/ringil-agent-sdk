// parts.go: what a workbook has beside its cells, said
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package sheet

import (
	"slices"
	"strings"

	spreadsheets "github.com/agilira/go-spreadsheets"
)

// maxPartsSaid bounds the names, the merged cells, the tables and the charts named, of
// each kind.
const maxPartsSaid = 20

// Parts says the names, the tables, the merged cells and the charts of a workbook, with
// their ranges; "" for none. A model that sees the cells alone opens the
// file to look for them (29/12).
func Parts(data []byte) string {
	if len(data) > MaxFile {
		return ""
	}
	f, err := open(data)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	said := saidOf("Names the formulas use, each with where its value is", names(f)) + saidOf("Tables", tables(f)) + saidOf("Merged cells", merged(f)) + saidOf("Charts, each with its first corner and the cells it shows", charts(f))
	if said != "" {
		said += "\nAll follow when edit_sheet puts rows or columns in: a row added right after the last of a table or of a chart's data is taken in."
	}
	return said
}

func saidOf(what string, list []string) string {
	if len(list) == 0 {
		return ""
	}
	return "\n" + what + ": " + firstOf(list, maxPartsSaid) + "."
}

func names(f *spreadsheets.File) (out []string) {
	for _, n := range f.GetDefinedName() {
		if !strings.HasPrefix(n.Name, "_xl") && !strings.Contains(n.RefersTo, "#REF!") { // Excel's own, or of nothing
			out = append(out, n.Name+" = "+n.RefersTo)
		}
	}
	return out
}

func tables(f *spreadsheets.File) (out []string) {
	for _, name := range f.GetSheetList() {
		list, err := f.GetTables(name)
		if err != nil {
			continue // a chart's sheet
		}
		for _, t := range list {
			out = append(out, t.Name+" ("+name+"!"+t.Range+")")
		}
	}
	return out
}

func merged(f *spreadsheets.File) (out []string) {
	for _, name := range f.GetSheetList() {
		list, err := f.GetMergeCells(name, true)
		if err != nil {
			continue
		}
		for _, m := range list {
			out = append(out, name+"!"+m.GetStartAxis()+":"+m.GetEndAxis())
		}
	}
	slices.Sort(out)
	return out
}
