// changed_test.go: a project's last change is its timeline's latest event
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package project

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A card added to the older project brings it first: the list goes by the
// last change of anything in a project, not of its name and brief alone.
func TestListByLastChange(t *testing.T) {
	s := open(t)
	clock := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return clock }
	old := get(s.Create(Project{Name: "Old"}, "user"))(t)
	clock = clock.Add(time.Hour)
	get(s.Create(Project{Name: "New"}, "user"))(t)
	clock = clock.Add(time.Hour)
	if _, _, err := s.AddCard(old.ID, "user", Card{Title: "a task", Column: "To do"}); err != nil {
		t.Fatal(err)
	}

	list := get(s.List())(t)
	ok(t, len(list) == 2 && list[0].ID == old.ID, "order %s, %s", list[0].Name, list[1].Name)
	ok(t, list[0].Changed.Equal(clock), "changed %v, want %v", list[0].Changed, clock)
	ok(t, list[1].Changed.Equal(clock.Add(-time.Hour)), "changed %v", list[1].Changed)
	ok(t, list[0].Created.Equal(clock.Add(-2*time.Hour)), "created %v", list[0].Created)

	// what is kept on disk is the project, never its last change: not
	// after an update either
	get(s.Update(old.ID, "user", func(x *Project) error { x.Changed = clock; x.Brief = "b"; return nil }))(t)
	raw := get(os.ReadFile(filepath.Join(s.dir, old.ID, projectFile)))(t)
	ok(t, !strings.Contains(string(raw), "changed"), "kept: %s", raw)
	b := get(json.Marshal(list[0]))(t)
	ok(t, strings.Contains(string(b), `"changed":"2026-12-09T12:00:00Z"`), "sent: %s", b)
}
