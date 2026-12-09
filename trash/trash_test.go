// trash_test.go: a file to the trash, on every system
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package trash

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/agilira/go-errors"
)

// The file leaves its folder; one not there is refused.
func TestMove(t *testing.T) {
	trashHere(t)
	file := filepath.Join(t.TempDir(), "menu di natale.html")
	if err := os.WriteFile(file, []byte("<h1>Menu</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Move(file); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(file); !os.IsNotExist(err) {
		t.Fatalf("still there: %v", err)
	}
	if err := Move(file); !errors.HasCode(err, ErrTrash) {
		t.Fatalf("gone already: %v", err)
	}
}
