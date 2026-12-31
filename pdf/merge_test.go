// merge_test.go: PDFs put together
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

func source(name string, data []byte, pages string) Source {
	return Source{Name: name, R: bytes.NewReader(data), Size: int64(len(data)), Pages: pages}
}

func TestMerge(t *testing.T) {
	r, err := Merge(t.Context(), []Source{source("a", letters("ABC"), "3,1"), source("b", letters("XY"), "")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := pagesOf(t, r.Data); got != "ACXY" || r.Count != 4 {
		t.Errorf("%s, %d", got, r.Count)
	}
}

// Two copies of one form, each filled in its way, stay two.
func TestMergeForms(t *testing.T) {
	var two []Source
	for _, name := range []string{"Anna", "Bruno"} {
		r, err := edit(t, form(), Change{Action: "fill", Fields: []Value{{"nome", name}}})
		if err != nil {
			t.Fatal(err)
		}
		two = append(two, source(name, r.Data, ""))
	}
	r, err := Merge(t.Context(), two, Options{})
	if err != nil {
		t.Fatal(err)
	}
	f, err := ReadForm(t.Context(), bytes.NewReader(r.Data), int64(len(r.Data)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, x := range f.Fields {
		if strings.HasSuffix(x.Name, "nome") {
			names = append(names, x.Value)
		}
	}
	if strings.Join(names, " ") != "Anna Bruno" || r.Count != 4 {
		t.Errorf("%v, %d pages", names, r.Count)
	}
}

func TestMergeTold(t *testing.T) {
	r, err := Merge(t.Context(), []Source{source("a", told(), "2"), source("b", told(), "3")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	all := plain(t, r.Data)
	for w, want := range map[string]bool{"TOLD-2": true, "MARK-2-2": true, "MARK-2-3": true, "TOLD-1": false, "MARK-1": false} {
		if strings.Contains(all, "("+w+")") != want {
			t.Errorf("%s: not %v", w, want)
		}
	}
}

func TestMergeRefused(t *testing.T) {
	good := source("buono.pdf", letters("A"), "")
	for want, s := range map[string][]Source{
		"from 2 to 50":        {good},
		"rotto.pdf: not a":    {good, source("rotto.pdf", []byte("ciao"), "")},
		"buono.pdf: There is": {good, source("buono.pdf", letters("A"), "4")},
	} {
		if _, err := Merge(t.Context(), s, Options{}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}
}

// Each page still leads to its own words, for who hears them (30/12:
// pdfcpu left the second PDF's out, and its pages led to the first's).
func TestMergeStructure(t *testing.T) {
	page := func(n int) string {
		return fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /StructParents %d >>", n)
	}
	said := func(w string) []byte {
		return built(
			"<< /Type /Catalog /Pages 2 0 R /StructTreeRoot 5 0 R /MarkInfo << /Marked true >> >>",
			"<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 >>",
			page(0), page(1),
			"<< /Type /StructTreeRoot /K [6 0 R 7 0 R] /ParentTree << /Kids [<< /Limits [0 1] /Nums [0 [6 0 R] 1 [7 0 R]] >>] >> /RoleMap << /"+w+" /P >> >>",
			"<< /Type /StructElem /S /Figure /P 5 0 R /Pg 3 0 R /K 0 /Alt ("+w+"-1) >>",
			"<< /Type /StructElem /S /Figure /P 5 0 R /Pg 4 0 R /K 0 /Alt ("+w+"-2) >>",
		)
	}
	for name, all := range map[string][]Source{
		"a-1 a-2 b-1 b-2": {source("a", said("a"), ""), source("b", said("b"), "")},
		"- a-1 a-2 b-2":   {source("x", letters("X"), ""), source("a", said("a"), ""), source("b", said("b"), "2")},
		"a-1 - b-1":       {source("a", said("a"), "1"), source("x", letters("X"), ""), source("b", said("b"), "1")},
	} {
		r, err := Merge(t.Context(), all, Options{})
		if err != nil {
			t.Fatal(err)
		}
		if got := heard(t, r.Data); got != name {
			t.Errorf("%s, not %s", got, name)
		}
	}
}

// heard is what each page of data leads to, "-" for nothing.
func heard(t *testing.T, data []byte) string {
	t.Helper()
	f := read(t, data)
	root, err := f.Catalog()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := flat(t.Context(), f, root, 0); err != nil {
		t.Fatal(err)
	}
	tree, _ := f.DereferenceDict(root["StructTreeRoot"])
	table := map[int]types.Object{}
	list := tree["ParentTree"].(types.Dict)["Nums"].(types.Array)
	for i := 0; i < len(list); i += 2 {
		table[list[i].(types.Integer).Value()] = list[i+1]
	}
	var out []string
	for n := 1; n <= f.PageCount; n++ {
		page, _, _, err := f.PageDict(t.Context(), n, false)
		if err != nil {
			t.Fatal(err)
		}
		word := "-"
		if k, ok := page["StructParents"].(types.Integer); ok {
			pieces, _ := f.DereferenceArray(table[k.Value()])
			d, _ := f.DereferenceDict(pieces[0])
			word = strings.Trim(d["Alt"].String(), "()")
		}
		out = append(out, word)
	}
	return strings.Join(out, " ")
}

// tie must handle missing or indirect ParentTree without panicking.
func TestTieHandlesMissingAndIndirectParentTree(t *testing.T) {
	f := read(t, letters("A"))
	// missing ParentTree
	dest := types.Dict{"StructTreeRoot": types.Dict{"K": types.Array{}}}
	source := types.Dict{"StructTreeRoot": types.Dict{"K": types.Array{}}}
	if err := tie(f, source, dest); err != nil {
		t.Fatalf("missing ParentTree: %v", err)
	}
	// indirect ParentTree
	ptRef, err := f.IndRefForNewObject(types.Dict{"Nums": types.Array{types.Integer(0), types.Array{}}})
	if err != nil {
		t.Fatal(err)
	}
	dest2 := types.Dict{"StructTreeRoot": types.Dict{"K": types.Array{}, "ParentTree": *ptRef}}
	source2 := types.Dict{"StructTreeRoot": types.Dict{"K": types.Array{}, "ParentTree": *ptRef}}
	if err := tie(f, source2, dest2); err != nil {
		t.Fatalf("indirect ParentTree: %v", err)
	}
	// nil StructTreeRoot target
	badDest := types.Dict{"StructTreeRoot": types.IndirectRef{ObjectNumber: 999, GenerationNumber: 0}}
	if err := tie(f, source2, badDest); err != nil {
		t.Fatalf("dangling StructTreeRoot: %v", err)
	}
}
