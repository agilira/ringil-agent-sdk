// closed_test.go: what a host closes for now
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/pathsec"
)

// What Config.Closed closes is neither read, written, listed nor found, by
// a link neither, until it opens it.
func TestClosed(t *testing.T) {
	dir := pathsec.Real(t.TempDir())
	theirs := filepath.Join(dir, "theirs")
	twoFolders(t, theirs, filepath.Join(dir, "mine"))
	shut := true
	ws, err := New(Config{Dirs: []string{dir}, Closed: func(abs string) error {
		if shut && strings.HasPrefix(abs, theirs) {
			return agent.ToolError(ErrOutside, "of another")
		}
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	linked := os.Symlink(theirs, filepath.Join(dir, "mine", "way")) == nil
	run := func(name string, in map[string]any) string { return ran(t, ws, name, in) }
	at := filepath.Join(theirs, "a.txt")
	if got := run("read_file", map[string]any{"path": at}); !strings.Contains(got, "of another") {
		t.Errorf("read: %s", got)
	}
	if got := run("read_file", map[string]any{"path": filepath.Join(dir, "mine", "way", "a.txt")}); linked && !strings.Contains(got, "of another") {
		t.Errorf("read by a link: %s", got)
	}
	if got := run("write_file", map[string]any{"path": at, "content": "x"}); !strings.Contains(got, "of another") {
		t.Errorf("written: %s", got)
	}
	listedAre(t, run)
	notSized(t, ws, at)
	shut = false
	if got := run("read_file", map[string]any{"path": at}); !strings.Contains(got, "colour theirs") {
		t.Errorf("once open: %s", got)
	}
}

// listedAre: the searches find mine and never theirs.
func listedAre(t *testing.T, run func(string, map[string]any) string) {
	t.Helper()
	for name, in := range map[string]map[string]any{"list_directory": {}, "glob": {"pattern": "**/*.txt"}, "grep": {"pattern": "colour"}} {
		if got := run(name, in); strings.Contains(got, "theirs") || !strings.Contains(got, "mine") {
			t.Errorf("%s: %s", name, got)
		}
	}
}

// twoFolders makes each of dirs, with a file that says which.
func twoFolders(t *testing.T, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "a.txt"), []byte("colour "+filepath.Base(d)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// ran is what the tool name of ws answers, its error too.
func ran(t *testing.T, ws Workspace, name string, in map[string]any) string {
	t.Helper()
	for _, tl := range append(ws.ReadTools(), ws.WriteTools()...) {
		if tl.Spec().Name != name {
			continue
		}
		raw, _ := json.Marshal(in)
		out, err := tl.Call(t.Context(), raw)
		if err != nil {
			return "ERR " + agent.ModelMessage(err)
		}
		return out.Content
	}
	return "no " + name
}

func notSized(t *testing.T, ws Workspace, at string) {
	t.Helper()
	if _, err := ws.Stat(t.Context(), at); err == nil {
		t.Error("sized")
	}
}
