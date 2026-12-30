// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package document

import (
	"strings"
	"testing"
)

// Days and shares are read as the person sees them (29/12: a model took the
// numbers for broken dates, and mended them for minutes).
func TestCellsAsSeen(t *testing.T) {
	read := func(pr string) string {
		return mustRead(t, "a.xlsx", map[string]string{
			"xl/workbook.xml":            `<workbook ` + relsNS + `>` + pr + `<sheets><sheet name="S" r:id="r1"/></sheets></workbook>`,
			"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="r1" Target="s.xml"/></Relationships>`,
			"xl/styles.xml":              `<styleSheet><numFmts><numFmt numFmtId="164" formatCode="[$-410]d mmmm yyyy"/><numFmt numFmtId="165" formatCode="#,##0 &quot;days&quot;"/><numFmt numFmtId="166" formatCode="[h]:mm"/></numFmts><cellStyleXfs><xf numFmtId="14"/></cellStyleXfs><cellXfs><xf numFmtId="0"/><xf numFmtId="14"/><xf numFmtId="164"/><xf numFmtId="10"/><xf numFmtId="165"/><xf numFmtId="166"/><xf numFmtId="22"/><xf numFmtId="20"/></cellXfs></styleSheet>`,
			"xl/s.xml": `<worksheet><sheetData><row r="1"><c r="A1"><v>46026</v></c><c r="B1" s="1"><v>46026</v></c><c r="C1" s="2"><v>1</v></c><c r="D1" s="3"><v>0.1</v></c>` +
				`<c r="E1" s="4"><v>7</v></c><c r="F1" s="5"><v>1.5</v></c><c r="G1" s="6"><v>46026.5</v></c><c r="H1" s="7"><v>0.75</v></c><c r="I1" s="99"><v>3</v></c><c r="J1" s="1"><v>-1</v></c></row></sheetData></worksheet>`,
		})
	}
	if got, want := read(""), "row 1: A=46026 | B=2026-01-04 | C=1900-01-01 | D=10% | E=7 | F=1.5 | G=2026-01-04 12:00 | H=18:00:00 | I=3 | J=-1"; !strings.Contains(got, want) {
		t.Errorf("%s", got)
	}
	if got := read(`<workbookPr date1904="1"/>`); !strings.Contains(got, "C=1904-01-02") {
		t.Errorf("from 1904: %s", got)
	}
}

// NaN and Inf in date/percent cells must stay unchanged instead of becoming garbage dates.
func TestCellShownNaNInf(t *testing.T) {
	b := &book{kinds: []cellKind{dayCell, percentCell}}
	for _, raw := range []string{"NaN", "Inf", "-Inf"} {
		for _, style := range []string{"0", "1"} {
			if got := b.shown(raw, style); got != raw {
				t.Errorf("shown(%q, %q) = %q, want %q", raw, style, got, raw)
			}
		}
	}
}

// A dayCell with a time fraction close to midnight must not round up into the next day.
func TestDayCellDoesNotRollOver(t *testing.T) {
	b := &book{kinds: []cellKind{dayCell}}
	if got := b.shown("46026.999999", "0"); got != "2026-01-04" {
		t.Errorf("shown(46026.999999) = %q, want 2026-01-04", got)
	}
}
