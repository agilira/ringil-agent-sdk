// desktop_app_test.go: the app built into the desktop binary
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

// With no serve.app, serve serves the app built into the binary (the
// desktop build's); the CLI build has none, and serves no app.
func TestOpenAppEmbedded(t *testing.T) {
	h := newHarness(t, "")
	if app, err := h.c.openApp(""); err != nil || app != nil {
		t.Fatalf("CLI build: %v %v", app, err)
	}
	h.c.embeddedApp = fstest.MapFS{"index.html": {Data: []byte("built in")}}
	app, err := h.c.openApp("")
	if err != nil {
		t.Fatal(err)
	}
	if b, err := fs.ReadFile(app, "index.html"); err != nil || string(b) != "built in" {
		t.Fatalf("built in: %q %v", b, err)
	}
}

// serve.app, when set, goes over the app built in.
func TestOpenAppFolderFirst(t *testing.T) {
	h := newHarness(t, "")
	h.c.embeddedApp = fstest.MapFS{"index.html": {Data: []byte("built in")}}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("folder"), 0o600); err != nil {
		t.Fatal(err)
	}
	app, err := h.c.openApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.c.shutdown) // the folder stays open until then: Windows removes no folder in use
	if b, err := fs.ReadFile(app, "index.html"); err != nil || string(b) != "folder" {
		t.Fatalf("serve.app goes over it: %q %v", b, err)
	}
}
