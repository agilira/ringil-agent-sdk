// renamelater_test.go: regression tests for deferred renames and open tabs busy check
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"testing"
)

// renameLater keeps both work-level and file-only renames on the same artifact
// ID, and cancelLater removes only the matching entry.
func TestRenameLaterKeysByIDAndQuery(t *testing.T) {
	j := &job{}
	j.renameLater(laterName{id: "a1", query: "", title: "WorkNew", to: "/tmp/WorkNew"})
	j.renameLater(laterName{id: "a1", query: "only=file", title: "FileNew", to: "/tmp/FileNew"})
	if len(j.later) != 2 {
		t.Fatalf("expected 2 deferred renames, got %+v", j.later)
	}
	j.renameLater(laterName{id: "a1", query: "only=file", title: "FileNew2", to: "/tmp/FileNew2"})
	if len(j.later) != 2 || j.later[1].title != "FileNew2" {
		t.Fatalf("expected file rename updated in place, got %+v", j.later)
	}
	j.cancelLater("a1", "only=file")
	if len(j.later) != 1 || j.later[0].query != "" || j.later[0].title != "WorkNew" {
		t.Fatalf("expected only file rename cancelled, got %+v", j.later)
	}
	j.cancelLater("a1", "")
	if len(j.later) != 0 {
		t.Fatalf("expected all renames cancelled, got %+v", j.later)
	}
}

// openInRuns includes j.open.Tabs and omits empty IDs.
func TestOpenInRunsIncludesTabs(t *testing.T) {
	s := &Server{runs: map[string]*job{
		"r1": {conversation: "c1", open: Open{Tabs: []string{"tab-1", "", "tab-2"}}},
	}}
	open := s.openInRuns("")
	if open[""] || !open["tab-1"] || !open["tab-2"] {
		t.Fatalf("unexpected openInRuns map: %+v", open)
	}
}
