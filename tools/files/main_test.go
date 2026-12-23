// main_test.go: the tests keep the program's places in a temporary home
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/agilira/ringil-agent-sdk/dirs"
	"github.com/agilira/ringil-agent-sdk/internal/testhome"
)

func TestMain(m *testing.M) { testhome.Main(m) }

// Left alone, the agent's own places are not read, even inside a granted
// directory: its sessions and settings never reach the model.
func TestOwnPlacesAreNeverRead(t *testing.T) {
	d, err := dirs.Program()
	if err != nil {
		t.Fatal(err)
	}
	if err := d.MkdirAll(); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(d.State, "session.json")
	if err := os.WriteFile(secret, []byte("history"), 0o600); err != nil {
		t.Fatal(err)
	}
	home, _ := os.UserHomeDir()
	w, err := New(Config{Dirs: []string{home}})
	if err != nil {
		t.Fatal(err)
	}
	read := w.ReadTools()[0]
	in, _ := json.Marshal(map[string]string{"path": secret})
	if out, err := read.Call(context.Background(), in); err == nil {
		t.Fatalf("read the agent's own state: %q", out.Content)
	}
	// With Own empty and not nil, they are files like the others.
	open, err := New(Config{Dirs: []string{home}, Own: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := open.ReadTools()[0].Call(context.Background(), in); err != nil {
		t.Fatal(err)
	}
}

// ownWithContext is an own place holding a context folder of two files
// (one given, one another work's) and a secret beside it, and a work.
func ownWithContext(t *testing.T) (own, work, given, other, secret string) {
	t.Helper()
	own, work = realTemp(t), realTemp(t)
	ctxDir := filepath.Join(own, "context")
	if err := os.MkdirAll(ctxDir, 0o700); err != nil {
		t.Fatal(err)
	}
	given, other, secret = filepath.Join(ctxDir, "misure.txt"), filepath.Join(ctxDir, "altro.txt"), filepath.Join(own, "secrets.json")
	for _, p := range []string{given, other, secret} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return own, work, given, other, secret
}

// callTool calls w's tool name with in.
func callTool(t *testing.T, w Workspace, name string, in map[string]string) error {
	t.Helper()
	for _, tool := range append(w.ReadTools(), w.WriteTools()...) {
		if tool.Spec().Name == name {
			raw, _ := json.Marshal(in)
			_, err := tool.Call(context.Background(), raw)
			return err
		}
	}
	t.Fatalf("no %s", name)
	return nil
}

// An opening in the agent's own places (OwnRead: the open work's context,
// given by the person) is read, never written; the files beside it, its
// folder and the rest of them stay unread (20/12, audit: only that
// work's context).
func TestAnOpeningInTheOwnPlacesIsReadOnly(t *testing.T) {
	own, work, given, other, secret := ownWithContext(t)
	w, err := New(Config{Dirs: []string{work}, Own: []string{own}, OwnRead: []string{given}})
	if err != nil {
		t.Fatal(err)
	}
	if err := callTool(t, w, "read_file", map[string]string{"path": given}); err != nil {
		t.Fatalf("the context unread: %v", err)
	}
	refused := []struct{ tool, path string }{{"read_file", other}, {"read_file", secret}, {"list_directory", filepath.Dir(given)}, {"write_file", given}}
	for _, r := range refused {
		if callTool(t, w, r.tool, map[string]string{"path": r.path, "content": "y"}) == nil {
			t.Errorf("%s %s allowed", r.tool, r.path)
		}
	}
}

// An opening is a file there, in the agent's own places: a folder, a
// link (audit 20/12: it granted its target), a file outside them, one
// not there or a relative path is refused.
func TestAnOpeningIsAFileInTheOwnPlaces(t *testing.T) {
	own, work, given, _, _ := ownWithContext(t)
	ctxDir := filepath.Dir(given)
	link := filepath.Join(ctxDir, "evil.txt") // to the secret beside: no opening
	if err := os.Symlink(filepath.Join(own, "secrets.json"), link); err != nil {
		t.Skip("no symlinks here")
	}
	for _, bad := range []string{ctxDir, link, filepath.Join(work, "x.txt"), filepath.Join(ctxDir, "none.txt"), "rel.txt"} {
		if _, err := New(Config{Dirs: []string{work}, Own: []string{own}, OwnRead: []string{bad}}); err == nil {
			t.Errorf("opening %s accepted", bad)
		}
	}
}

// Regression: duplicate paths in OwnRead do not self-reject and remain read-only
// with sibling files still blocked.
func TestDuplicateOpeningIsAccepted(t *testing.T) {
	own, work, given, other, _ := ownWithContext(t)
	w, err := New(Config{Dirs: []string{work}, Own: []string{own}, OwnRead: []string{given, given}})
	if err != nil {
		t.Fatalf("duplicate opening rejected: %v", err)
	}
	if err := callTool(t, w, "read_file", map[string]string{"path": given}); err != nil {
		t.Fatalf("the context unread: %v", err)
	}
	if callTool(t, w, "read_file", map[string]string{"path": other}) == nil {
		t.Fatalf("sibling %s allowed", other)
	}
}

// realTemp is a temporary directory by its real path.
func realTemp(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// 23/12: a file granted alone (ReadFiles: what a work's context refers
// to) is read, never written; what is beside it is not reached. One in a
// folder granted to write stays written to.
func TestAFileGrantedAlone(t *testing.T) {
	work, other := realTemp(t), realTemp(t)
	alone, beside, inWork := filepath.Join(other, "listino.md"), filepath.Join(other, "altro.md"), filepath.Join(work, "mio.md")
	for _, p := range []string{alone, beside, inWork} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	w, err := New(Config{Dirs: []string{work}, Own: []string{}, ReadFiles: []string{alone, inWork, filepath.Join(other, "none.md")}}) // one gone stops nothing
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		tool, path string
		ok         bool
	}{
		{"read_file", alone, true}, {"write_file", alone, false}, {"read_file", beside, false}, {"list_directory", other, false},
		{"write_file", filepath.Join(other, "nuovo.md"), false}, {"read_file", inWork, true}, {"write_file", inWork, true},
	} {
		if err := callTool(t, w, c.tool, map[string]string{"path": c.path, "content": "y"}); (err == nil) != c.ok {
			t.Errorf("%s %s: %v", c.tool, c.path, err)
		}
	}
}

func TestAFileGrantedAloneRefused(t *testing.T) {
	work, other := realTemp(t), realTemp(t)
	secret := filepath.Join(other, ".env")
	if err := os.WriteFile(secret, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{other, secret, "rel.md"} {
		if _, err := New(Config{Dirs: []string{work}, Own: []string{}, ReadFiles: []string{bad}}); err == nil {
			t.Errorf("%s granted", bad)
		}
	}
}
