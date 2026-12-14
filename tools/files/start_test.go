// start_test.go: where relative paths start, moved by the host
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
)

// 14/12, Antonio: the agent told the person of the folder its work went
// in. A host moves where relative paths start to the work it has the
// agent on: the agent names a file of it alone, and is shown it so.
func TestStartMoves(t *testing.T) {
	dir := tree(t, map[string]string{"old/a.html": "old\n"})
	w, err := New(Config{Dirs: []string{dir}, Movable: true})
	if err != nil {
		t.Fatal(err)
	}
	r, err := agent.NewRegistry(append(w.ReadTools(), w.WriteTools()...)...)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range r.Specs() {
		if strings.Contains(tool.Description, dir) || strings.Contains(tool.Description, "the working directory") {
			t.Fatalf("%s names a folder: %s", tool.Name, tool.Description)
		}
	}
	for _, work := range []string{"sito", "newsletter"} {
		writeInWork(t, w, r, dir, work)
	}
	if w.Start() != resolved(t, filepath.Join(dir, "newsletter")) {
		t.Fatalf("start %s", w.Start())
	}
	// an earlier work, by its path from the grant
	mustCall(t, r, "read_file", map[string]any{"path": filepath.Join(dir, "old", "a.html")})
	// audit 14/12: a path out of reach tells no folder of the work
	if msg := failCall(t, r, "read_file", map[string]any{"path": filepath.Join(t.TempDir(), "x")}, ErrOutside); strings.Contains(msg, dir) {
		t.Fatalf("a folder told: %s", msg)
	}
}

// writeInWork starts work in dir, writes its index.html by name and
// lists it from the start: shown with no folder.
func writeInWork(t *testing.T, w Workspace, r agent.Registry, dir, work string) {
	t.Helper()
	if err := os.Mkdir(filepath.Join(dir, work), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := w.SetStart(filepath.Join(dir, work)); err != nil {
		t.Fatal(err)
	}
	out := mustCall(t, r, "write_file", map[string]any{"path": "index.html", "content": work})
	if strings.Contains(out, work+"/") || strings.Contains(out, dir) {
		t.Fatalf("a file of the work shown with its folder: %s", out)
	}
	if got := content(t, filepath.Join(dir, work, "index.html")); got != work {
		t.Fatalf("%s: %q", work, got)
	}
	if out := mustCall(t, r, "list_directory", map[string]any{"path": "."}); !strings.Contains(out, "index.html") {
		t.Fatalf("list from the start: %s", out)
	}
}

// The start is a folder there, inside a grant written to; it moves only
// when the host said it would.
func TestStartRefused(t *testing.T) {
	dir := tree(t, map[string]string{"in/a.txt": "a"})
	ro := tree(t, map[string]string{"b.txt": "b"})
	fixed, err := New(Config{Dirs: []string{dir}})
	if err != nil {
		t.Fatal(err)
	}
	if fixed.SetStart(filepath.Join(dir, "in")) == nil {
		t.Fatal("moved, not movable")
	}
	w, err := New(Config{Dirs: []string{dir}, ReadOnly: []string{ro}, Movable: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{t.TempDir(), ro, filepath.Join(dir, "none"), filepath.Join(dir, "in", "a.txt")} {
		if w.SetStart(bad) == nil {
			t.Errorf("start at %s", bad)
		}
	}
	if w.Start() != resolved(t, dir) {
		t.Fatalf("start %s", w.Start())
	}
}
