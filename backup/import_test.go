// import_test.go: the state used alone
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package backup

import (
	"testing"

	"github.com/agilira/go-errors"
)

// Alone is refused while a process uses the state, and keeps the others
// out while held.
func TestAloneExcludesUse(t *testing.T) {
	dir := t.TempDir()
	release, err := Use(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Alone(dir); !errors.HasCode(err, ErrBusy) {
		t.Fatalf("alone under a user: %v", err)
	}
	_ = release()
	alone, err := Alone(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Use(dir); !errors.HasCode(err, ErrBusy) {
		t.Fatalf("used while alone: %v", err)
	}
	_ = alone()
}
