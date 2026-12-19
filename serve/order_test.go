// order_test.go: a work's tabs dragged (T3)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"slices"
	"testing"
)

// order sends the tabs' IDs in order from the tab id: the answer's code.
func (s *tabServer) order(id string, ids ...string) int {
	s.t.Helper()
	in, _ := json.Marshal(map[string][]string{"ids": ids})
	code, _ := s.do("PUT", "/v1/artifacts/"+id+"/order", string(in))
	return code
}

// workOrder is the order the work of id says, as the API lists it.
func (s *tabServer) workOrder(id string) []string {
	s.t.Helper()
	var got Artifact
	s.json("GET", "/v1/artifacts/"+id, http.StatusOK, &got)
	if got.Work == nil {
		s.t.Fatalf("no work: %+v", got)
	}
	return got.Work.Order
}

// T3 #20-#21 (Antonio 19/12: tabs are dragged): the order given is the
// work's, said with it, by paths.
func TestDragATab(t *testing.T) {
	s := tabAPI(t, nil)
	one, two := s.book[0], s.book[1]
	if code := s.order(one.ID, two.ID, one.ID); code != http.StatusNoContent {
		t.Fatalf("%d", code)
	}
	if got := s.workOrder(one.ID); !slices.Equal(got, []string{two.Path, one.Path}) {
		t.Fatalf("%v", got)
	}
}

// T3 #24: an order with a file of another work, or none, is refused; a
// file of no work has none; one gone is not found.
func TestDragRefuses(t *testing.T) {
	s := tabAPI(t, nil)
	loose := s.docAt("chat1", filepath.Join(s.artifactServer.dir, "sciolto.md"), "# x\n")
	for name, c := range map[string]struct {
		id   string
		ids  []string
		want int
	}{
		"another work's": {s.book[0].ID, []string{s.book[0].ID, loose.ID}, http.StatusBadRequest},
		"none":           {s.book[0].ID, nil, http.StatusBadRequest},
		"of no work":     {loose.ID, []string{loose.ID}, http.StatusBadRequest},
		"unknown":        {s.book[0].ID, []string{"nessuno"}, http.StatusNotFound},
		"a tab unknown":  {"nessuno", []string{s.book[0].ID}, http.StatusNotFound},
	} {
		if code := s.order(c.id, c.ids...); code != c.want {
			t.Errorf("%s: %d, want %d", name, code, c.want)
		}
	}
	if got := s.workOrder(s.book[0].ID); len(got) != 0 {
		t.Fatalf("changed: %v", got)
	}
}

// T3 #23: renamed, a tab keeps its place in the order.
func TestADraggedTabRenamed(t *testing.T) {
	s := tabAPI(t, nil)
	one, two := s.book[0], s.book[1]
	if code := s.order(one.ID, two.ID, one.ID); code != http.StatusNoContent {
		t.Fatal(code)
	}
	code, got := s.renameTab(two.ID, "Prologo")
	if code != http.StatusOK {
		t.Fatal(code)
	}
	if order := s.workOrder(one.ID); !slices.Equal(order, []string{got.Path, one.Path}) {
		t.Fatalf("%v", order)
	}
}
