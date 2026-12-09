// workspace_test.go: where serve's chats work
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/agilira/orpheus/pkg/orpheus"
)

// serve works in Ringil in the user's Documents, made when missing (an
// install, an update after it is deleted).
func TestServeWorkspace(t *testing.T) {
	h := newHarness(t, "")
	h.c.settings = &settings{}
	h.c.settings.current.Store(&config{})
	want := filepath.Join(h.dir, "Documents", "Ringil")
	for range 2 { // the second time it is there already, or deleted
		got, err := h.c.workspace()
		if err != nil || got != want {
			t.Fatalf("workspace %q %v, want %q", got, err, want)
		}
		if info, err := os.Stat(want); err != nil || !info.IsDir() {
			t.Fatalf("not made: %v", err)
		}
		if err := os.RemoveAll(want); err != nil {
			t.Fatal(err)
		}
	}
}

// --workspace on ringil serve wins over Documents/Ringil without making it,
// and still refuses ringil's own directories.
func TestServeWorkspaceFlag(t *testing.T) {
	h := newHarness(t, "")
	h.c.settings = &settings{}
	h.c.settings.current.Store(&config{})
	given := filepath.Join(h.dir, "proj")
	var got string
	var gotErr error
	app := orpheus.New("ringil").AddCommand(withWorkspace(orpheus.NewCommand("serve", "s").SetHandler(func(ctx *orpheus.Context) error {
		got, gotErr = h.c.serveWork(ctx)
		return nil
	})))
	if err := app.Run([]string{"serve", "--workspace", given}); err != nil {
		t.Fatal(err)
	}
	if gotErr != nil || got != given {
		t.Fatalf("serveWork: %q %v, want %q", got, gotErr, given)
	}
	if _, err := os.Stat(filepath.Join(h.dir, "Documents", "Ringil")); err == nil {
		t.Fatal("Documents/Ringil was made when --workspace was given")
	}
	if err := app.Run([]string{"serve", "--workspace", given, "--workspace", filepath.Join(h.dir, "ringil")}); err != nil {
		t.Fatal(err)
	}
	if gotErr == nil {
		t.Fatal("a second --workspace inside ringil's own directory was taken")
	}
}
