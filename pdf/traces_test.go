// traces_test.go: what a page removed leaves behind
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"bytes"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// told is a PDF of three pages with bookmarks to them, straight and by
// name, and the pages described for who does not see them.
func told() []byte {
	page := "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >>"
	piece := func(rest string) string { return "<< /Type /StructElem /S /Figure /P 20 0 R " + rest + " >>" }
	return built(
		"<< /Type /Catalog /Pages 2 0 R /Outlines 6 0 R /Names << /Dests << /Names [(due) [4 0 R /Fit] (tre) << /D [5 0 R /Fit] >>] >> >> /StructTreeRoot 20 0 R /MarkInfo << /Marked true >> >>",
		"<< /Type /Pages /Kids [3 0 R 4 0 R 5 0 R] /Count 3 >>",
		page, page, page,
		"<< /First 7 0 R /Last 11 0 R /Count 4 >>",
		"<< /Title (MARK-1) /Parent 6 0 R /Next 8 0 R /Dest [3 0 R /Fit] >>",
		"<< /Title (MARK-2) /Parent 6 0 R /Prev 7 0 R /Next 11 0 R /Dest (due) /First 9 0 R /Last 10 0 R /Count 2 >>",
		"<< /Title (MARK-2-3) /Parent 8 0 R /Next 10 0 R /A << /S /GoTo /D (tre) >> >>",
		"<< /Title (MARK-2-2) /Parent 8 0 R /Prev 9 0 R /A << /S /GoTo /D [4 0 R /Fit] >> >>",
		"<< /Title (MARK-SITE) /Parent 6 0 R /Prev 8 0 R /A << /S /URI /URI (https://example.com) >> >>",
		piece("/Pg 3 0 R /K 0 /Alt (TOLD-1)"),
		piece("/Pg 4 0 R /K [0 1] /Alt (TOLD-2)"),
		piece("/Pg 5 0 R /K << /Type /MCR /Pg 5 0 R /MCID 0 >> /Alt (TOLD-3)"),
		"<< /Type /StructElem /S /Table /P 20 0 R /K [16 0 R 17 0 R] /Alt (TOLD-TABLE) >>",
		"<< /Type /StructElem /S /TD /P 15 0 R /Pg 4 0 R /K 2 >>",
		"<< /Type /StructElem /S /TD /P 15 0 R >>",
		"null", "null",
		"<< /Type /StructTreeRoot /K [12 0 R 13 0 R 14 0 R 15 0 R] /ParentTree << /Nums [0 [12 0 R] 1 [13 0 R 13 0 R 16 0 R] 2 [14 0 R]] >> >>",
	)
}

func TestTraces(t *testing.T) {
	for pages, want := range map[string]string{
		"1":   "MARK-1 MARK-SITE TOLD-1",
		"2":   "MARK-2 MARK-2-2 MARK-SITE TOLD-2 TOLD-TABLE",
		"3":   "MARK-2 MARK-2-3 MARK-SITE TOLD-3",
		"1-3": "MARK-1 MARK-2 MARK-2-2 MARK-2-3 MARK-SITE TOLD-1 TOLD-2 TOLD-3 TOLD-TABLE",
	} {
		r, err := edit(t, told(), Change{Action: "keep", Pages: pages})
		if err != nil {
			t.Fatal(err)
		}
		all := plain(t, r.Data)
		var got []string
		for _, w := range []string{"MARK-1", "MARK-2", "MARK-2-2", "MARK-2-3", "MARK-SITE", "TOLD-1", "TOLD-2", "TOLD-3", "TOLD-TABLE"} {
			if strings.Contains(all, "("+w+")") {
				got = append(got, w)
			}
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s: %v, not %s", pages, got, want)
		}
	}
}

// read is data as pdfcpu reads it.
func read(t *testing.T, data []byte) *model.Context {
	t.Helper()
	conf, err := api.LoadConfiguration(api.ConfigurationOptions{Mode: api.ConfigurationModeStateless})
	if err != nil {
		t.Fatal(err)
	}
	f, err := api.ReadContext(t.Context(), bytes.NewReader(data), conf)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.EnsurePageCount(); err != nil {
		t.Fatal(err)
	}
	return f
}

// plain is all that data holds, unpacked.
func plain(t *testing.T, data []byte) string {
	t.Helper()
	var out strings.Builder
	for _, e := range read(t, data).Table {
		if e != nil && !e.Free && e.Object != nil {
			out.WriteString(e.Object.String())
		}
	}
	return out.String()
}

// A document in a circle ends.
func TestCircles(t *testing.T) {
	for old, turned := range map[string]string{
		"/Prev 9 0 R /A << /S /GoTo /D [4 0 R /Fit] >>": "/Prev 9 0 R /Next 9 0 R /Dest [4 0 R /Fit]",
		"/P 15 0 R >>": "/P 15 0 R /K 15 0 R >>",
	} {
		b := bytes.Replace(told(), []byte(old), []byte(turned), 1)
		if _, err := edit(t, b, Change{Action: "keep", Pages: "2"}); err != nil && !strings.Contains(err.Error(), "Nothing was written") {
			t.Errorf("%s: %v", turned, err)
		}
	}
}

// A child structure element with no /Pg of its own inherits /Pg from its
// parent (ISO 32000-1) and must stay when that page is kept.
func TestTracesInheritsParentPage(t *testing.T) {
	page := "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >>"
	data := built(
		"<< /Type /Catalog /Pages 2 0 R /StructTreeRoot 5 0 R /MarkInfo << /Marked true >> >>",
		"<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 >>",
		page, page,
		"<< /Type /StructTreeRoot /K [6 0 R] /ParentTree << /Nums [0 [7 0 R]] >> >>",
		"<< /Type /StructElem /S /Sect /P 5 0 R /Pg 3 0 R /K [7 0 R 8 0 R 9 0 R] /Alt (SECT-KEPT) >>",
		"<< /Type /StructElem /S /P /P 6 0 R /K 0 /Alt (CHILD-KEPT) >>",
		"<< /Type /StructElem /S /P /P 6 0 R /Pg 4 0 R /K 0 /Alt (GONE-1) >>",
		"<< /Type /StructElem /S /P /P 6 0 R /K << /Type /MCR /Pg 4 0 R /MCID 1 >> /Alt (GONE-2) >>",
	)
	r, err := edit(t, data, Change{Action: "keep", Pages: "1"})
	if err != nil {
		t.Fatal(err)
	}
	all := plain(t, r.Data)
	for _, w := range []string{"SECT-KEPT", "CHILD-KEPT"} {
		if !strings.Contains(all, "("+w+")") {
			t.Errorf("missing %s after keeping page 1", w)
		}
	}
	if strings.Contains(all, "GONE") {
		t.Error("a piece of the page removed took the page of the one it was in")
	}
}

// A broken outline reference (nil dict on DereferenceDict) must not panic.
func TestTracesBrokenOutlineRefDoesNotPanic(t *testing.T) {
	page := "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >>"
	data := built(
		"<< /Type /Catalog /Pages 2 0 R /Outlines 5 0 R >>",
		"<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 >>",
		page, page,
		"<< /First 6 0 R /Last 6 0 R /Count 1 >>",
		"<< /Title (GOOD) /Parent 5 0 R /Next 999 0 R /Dest [3 0 R /Fit] >>",
	)
	if _, err := edit(t, data, Change{Action: "keep", Pages: "1"}); err != nil {
		t.Fatalf("broken outline ref failed: %v", err)
	}
}
