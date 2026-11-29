// look_watchable_test.go: a File trigger's path asked at each look
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package trigger

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/agilira/go-errors"
)

// A path checked when the trigger was made may since have become a link
// to a place no trigger watches: Watchable is asked at each look.
func TestLookFileAsksWatchable(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	refuse := false
	s := &Runner{cfg: Config{Watchable: func(string) error {
		if refuse {
			return errors.New(ErrLook, "no")
		}
		return nil
	}}, seen: map[string]snapshot{}}
	tr := Trigger{Name: "w", Kind: File, Path: dir}
	if _, detail, err := s.lookFile(tr); err != nil || detail == "" {
		t.Fatalf("a watchable path: %q %v", detail, err)
	}
	refuse = true
	if _, detail, err := s.lookFile(tr); err == nil {
		t.Fatalf("looked at a path no longer watchable: %q", detail)
	}
}
