// pathsaid_test.go: a path the user wrote is a yes to it, and to no more
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

func TestPathsSaid(t *testing.T) {
	home := t.TempDir()
	file := filepath.Join(home, "Scaricati", "v.csv")
	got := pathsSaid("somma ~/Scaricati/v.csv e guarda '"+file+"'. E/O altro", home)
	if !slices.Equal(got, []string{file, file}) && !slices.Equal(got, []string{file}) {
		t.Errorf("%q", got)
	}
}

// A path of Windows is whole without quotes too; an address is no disk.
func TestNamesOnADisk(t *testing.T) {
	got := mayBeNames(`correggi C:\Users\Anna\v.csv e d:/foto/a.png, vedi http://x.it/b`)
	for name, want := range map[string]bool{`C:\Users\Anna\v.csv`: true, "d:/foto/a.png": true, "p://x.it/b": false, "//x.it/b": true} {
		if slices.Contains(got, name) != want {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// saidOver runs steps with that message, and is what each was answered.
func saidOver(t *testing.T, home, msg string, steps ...fake.Step) []string {
	t.Helper()
	h := newHarness(t, "", append(steps, fake.Reply("ok"))...)
	h.c.home = func() (string, error) { return home, nil }
	if code := h.run("--no-approvals", "run", "-w", t.TempDir(), msg); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	var said []string
	for _, r := range h.script.Requests()[1:] {
		for _, m := range slices.Backward(r.Messages) {
			if m.Result != nil {
				said = append(said, m.Result.Content)
				break
			}
		}
	}
	return said
}

// A file the user names is open alone, to be read and changed: not the one beside it, nor
// what is outside the home, hidden or a link. A folder named is open.
func TestWroteOfAndWroteFile(t *testing.T) {
	home, outside := t.TempDir(), t.TempDir()
	writeTexts(t, home, map[string]string{"Documents/invoice.txt": "inv", "Documents/secret.txt": "sec", ".hidden/a.txt": "hid"})
	writeTexts(t, outside, map[string]string{"ext.txt": "ext"})
	docs := filepath.Join(home, "Documents")
	named, sibling, link := filepath.Join(docs, "invoice.txt"), filepath.Join(docs, "secret.txt"), filepath.Join(docs, "link.txt")
	hidden, out := filepath.Join(home, ".hidden", "a.txt"), filepath.Join(outside, "ext.txt")
	if err := os.Symlink(out, link); err != nil {
		t.Skip(err)
	}
	call := func(tool, path string) fake.Step {
		return fake.Call(tool, saidJSON(map[string]any{"path": path}))
	}
	said := saidOver(t, home, "correggi "+strings.Join([]string{named, out, hidden, link, home}, " e "),
		call("read_file", named), fake.Call("edit_file", saidJSON(map[string]any{"path": named, "old_string": "inv", "new_string": "corretta"})),
		fake.Call("write_file", saidJSON(map[string]any{"path": sibling, "content": "no"})), fake.Call("write_file", saidJSON(map[string]any{"path": filepath.Join(docs, "nuovo.txt"), "content": "no"})),
		call("read_file", sibling), call("read_file", out), call("read_file", hidden), call("read_file", link), call("list_directory", home))
	wantIn(t, said[0], "inv")
	if got, err := os.ReadFile(named); err != nil || string(got) != "corretta" { // #nosec G304 -- the test's
		t.Errorf("the file named was not changed: %q %v, %q", got, err, said[1])
	}
	for i, what := range []string{"writing the file beside", "a new file beside", "the file beside", "outside the home", "a hidden file", "a link", "the home itself"} {
		if !strings.Contains(said[2+i], "FILE_OUTSIDE") {
			t.Errorf("%s was open: %q", what, said[2+i])
		}
	}
	wantIn(t, saidOver(t, home, "guarda "+docs, call("list_directory", docs))[0], "invoice.txt")
}
