// organize_test.go: tests for organize_files
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
)

// organizer is a workspace on files, its tools, and the folder's real path.
func organizer(t *testing.T, cfg Config, files map[string]string) (string, Workspace, agent.Registry) {
	t.Helper()
	dir := resolved(t, tree(t, files))
	cfg.Dirs = append([]string{dir}, cfg.Dirs...)
	w, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	r, err := agent.NewRegistry(append(w.ReadTools(), w.WriteTools()...)...)
	if err != nil {
		t.Fatal(err)
	}
	return dir, w, r
}

// do is organize_files' input, from triples: what, path, to.
func do(said ...string) map[string]any {
	var all []any
	for c := range slices.Chunk(said, 3) {
		one := map[string]any{"do": c[0], "path": c[1]}
		if c[2] != "" {
			one["to"] = c[2]
		}
		all = append(all, one)
	}
	return map[string]any{"changes": all}
}

// holds checks that dir has these files and folders, and no others.
func holds(t *testing.T, dir string, want ...string) {
	t.Helper()
	var got []string
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			t.Fatal(err)
		}
		rel, _ := filepath.Rel(dir, p)
		if rel = filepath.ToSlash(rel); d.IsDir() {
			rel += "/"
		}
		if rel != "./" {
			got = append(got, rel)
		}
		return nil
	})
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("the folder has %q, not %q", got, want)
	}
}

func TestOrganize(t *testing.T) {
	dir, _, r := organizer(t, Config{}, map[string]string{"a.jpg": "A", "b.jpg": "B", "c.txt": "C", "d/e.txt": "E"})
	out := mustCall(t, r, "organize_files", do(
		"folder", "Foto", "",
		"move", "a.jpg", "Foto/mare-1.jpg",
		"move", "b.jpg", "Foto", // a folder there: in it, by its name
		"copy", "c.txt", "nuova/sotto/c2.txt",
		"copy", "d", "d2",
		"move", "d", "archivio/",
	))
	holds(t, dir, "Foto/", "Foto/mare-1.jpg", "Foto/b.jpg", "c.txt", "nuova/", "nuova/sotto/", "nuova/sotto/c2.txt",
		"d2/", "d2/e.txt", "archivio/", "archivio/d/", "archivio/d/e.txt")
	if !strings.Contains(out, "Moved a.jpg to Foto/mare-1.jpg.") {
		t.Errorf("said %q", out)
	}
	if out = mustCall(t, r, "organize_files", do("folder", "Foto", "")); !strings.Contains(out, "already") {
		t.Errorf("said %q", out)
	}
}

// One that cannot be made takes back those before it.
func TestOrganizeAllOrNone(t *testing.T) {
	dir, _, r := organizer(t, Config{}, map[string]string{"a.txt": "A", "b.txt": "B", "d/e.txt": "E"})
	before := []string{"a.txt", "b.txt", "d/", "d/e.txt"}
	out := failCall(t, r, "organize_files", do(
		"folder", "x/y", "", "move", "a.txt", "x/y/a.txt", "copy", "d", "z/d", "move", "d", "w/d", "move", "b.txt", "x/y/a.txt"), ErrInput)
	holds(t, dir, before...)
	if !strings.Contains(out, "Change 5 of 5") {
		t.Errorf("said %q", out)
	}
	for _, bad := range []map[string]any{
		do("move", "a.txt", "b.txt"), do("copy", "a.txt", "b.txt"), do("folder", "a.txt", ""), do("move", "a.txt", "a.txt"),
		do("move", "d", "d/in"), do("copy", "d", "d/in"), do("move", ".", "x"), do("copy", "a.txt", ""), do("folder", "k", "z"),
		do("trash", "a.txt", ""), do("copy", "a.txt", strings.Repeat("n", 250)),
	} {
		failCall(t, r, "organize_files", bad, ErrInput)
	}
	failCall(t, r, "organize_files", do("move", "none.txt", "q.txt"), ErrNotFound)
	holds(t, dir, before...)
}

// Nothing goes out of the granted folders, comes out of its hiding, or
// becomes one of the rules by a new name.
func TestOrganizeKeepsTheRules(t *testing.T) {
	outside := realTemp(t)
	files := map[string]string{
		"a.md": "x", ".env": "K=1", "AGENTS.md": "r", "conf/gh/hosts.yml": "x", ".config/gh/hosts.yml": "k",
		"cfg/autostart/x.desktop": "x", "repo/.git/config": "g", "repo/.env": "K", "repo/a.txt": "a",
	}
	dir, _, r := organizer(t, Config{ProtectedFiles: nil}, files)
	for name, bad := range map[string]map[string]any{
		"out":              do("move", "a.md", filepath.Join(outside, "a.md")),
		"up":               do("copy", "a.md", "../a.md"),
		"secret named":     do("move", ".env", "env.txt"),
		"secret copied":    do("copy", ".env", "env.txt"),
		"secret made":      do("move", "a.md", ".env"),
		"rules made":       do("move", "a.md", "CLAUDE.md"),
		"rules copied in":  do("copy", "a.md", ".git/hooks/pre-commit"),
		"rules moved":      do("move", "AGENTS.md", "b.md"),
		"rules trashed":    do("trash", "AGENTS.md", ""),
		"folder uncovers":  do("move", ".config", "aperta"),
		"folder hides":     do("move", "conf", ".config2/.config"),
		"folder to starts": do("move", "cfg", ".config3/.config"),
	} {
		if out, err := call(t, r, "organize_files", bad); err == nil {
			t.Errorf("%s: %q", name, out)
		}
	}
	// a folder with its own repository and secrets moves whole
	mustCall(t, r, "organize_files", do("move", "repo", "progetti/repo"))
	for _, f := range []string{"progetti/repo/.git/config", "progetti/repo/.env"} {
		if !there(filepath.Join(dir, f)) {
			t.Errorf("%s was lost", f)
		}
	}
	// copied, it leaves them out, and says so
	if out := mustCall(t, r, "organize_files", do("copy", "progetti/repo", "copia")); !strings.Contains(out, "2 of its files") {
		t.Errorf("said %q", out)
	}
	if there(filepath.Join(dir, "copia", ".env")) || !there(filepath.Join(dir, "copia", "a.txt")) {
		t.Error("the copy has the secrets, or not the rest")
	}
}

// A link is not followed: what it leads to stays.
func TestOrganizeLinks(t *testing.T) {
	outside := realTemp(t)
	if err := os.WriteFile(filepath.Join(outside, "s.txt"), []byte("s"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir, _, r := organizer(t, Config{}, map[string]string{"a.txt": "a", "d/b.txt": "b"})
	symlink(t, "a.txt", filepath.Join(dir, "link.txt"))
	symlink(t, outside, filepath.Join(dir, "out"))
	symlink(t, filepath.Join(outside, "s.txt"), filepath.Join(dir, "d", "s.txt"))
	for _, bad := range []map[string]any{
		do("move", "link.txt", "x.txt"), do("copy", "link.txt", "x.txt"), do("move", "out/s.txt", "x.txt"),
		do("move", "a.txt", "out/a.txt"), do("move", "out", "in"), do("folder", "out/new", ""),
	} {
		if out, err := call(t, r, "organize_files", bad); err == nil {
			t.Errorf("%v: %q", bad, out)
		}
	}
	mustCall(t, r, "organize_files", do("copy", "d", "d2"))
	if there(filepath.Join(dir, "d2", "s.txt")) {
		t.Error("a link was copied")
	}
	if list, _ := os.ReadDir(outside); len(list) != 1 {
		t.Errorf("outside there are %d files", len(list))
	}
}

// What the host keeps from being written, or closes, does not go; the folder
// worked in neither.
func TestOrganizeWhatIsKept(t *testing.T) {
	dir := resolved(t, tree(t, map[string]string{"g/sent/a.pdf": "p", "g/chat/b.txt": "b", "g/c.txt": "c", "work/d.txt": "d"}))
	closed := filepath.Join(dir, "g", "chat")
	w, err := New(Config{Dirs: []string{dir, filepath.Join(dir, "work")}, Kept: []string{filepath.Join(dir, "g", "sent")}, Closed: func(p string) error {
		if contains(closed, p) {
			return agent.ToolError(ErrOutside, "another chat's")
		}
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	r, err := agent.NewRegistry(w.WriteTools()...)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []map[string]any{
		do("move", "g/sent/a.pdf", "a.pdf"), do("move", "g", "h"), do("move", "g/chat/b.txt", "b.txt"), do("copy", "g/chat", "c2"),
		do("copy", "g/c.txt", "g/chat/c.txt"), do("move", "work", "w2"), do("copy", "g/c.txt", "g/sent/c.txt"),
	} {
		if out, err := call(t, r, "organize_files", bad); err == nil {
			t.Errorf("%v: %q", bad, out)
		}
	}
	mustCall(t, r, "organize_files", do("copy", "g/sent/a.pdf", "a.pdf"))
}

// The trash takes what goes there; what it cannot is said, and what is there
// already with it.
func TestOrganizeTrash(t *testing.T) {
	bin := realTemp(t)
	cfg := Config{Trash: func(p string) error { return os.Rename(p, filepath.Join(bin, filepath.Base(p))) }}
	dir, _, r := organizer(t, cfg, map[string]string{"a.txt": "a", "b.txt": "b", "d/c.txt": "c"})
	mustCall(t, r, "organize_files", do("trash", "a.txt", "", "trash", "d", ""))
	holds(t, dir, "b.txt")
	holds(t, bin, "a.txt", "d/", "d/c.txt")
	out := failCall(t, r, "organize_files", do("trash", "b.txt", "", "move", "none", "x"), ErrNotFound)
	if !strings.Contains(out, "in the trash already: b.txt") {
		t.Errorf("said %q", out)
	}
	failCall(t, r, "organize_files", do("trash", ".", ""), ErrInput)
}

// What the model read is known at its new place, the host is told once, and
// a file keeps its date and its rights.
func TestOrganizeFollows(t *testing.T) {
	var told []Organized
	cfg := Config{Movable: true, Organized: func(_ context.Context, done []Organized) string { told = done; return " Shown." }}
	dir, w, r := organizer(t, cfg, map[string]string{"d/a.txt": "one", "b.sh": "x"})
	if err := os.Chmod(filepath.Join(dir, "b.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	was, _ := os.Stat(filepath.Join(dir, "b.sh"))
	mustCall(t, r, "read_file", map[string]any{"path": "d/a.txt"})
	if err := w.SetStart(filepath.Join(dir, "d")); err != nil {
		t.Fatal(err)
	}
	out := mustCall(t, r, "organize_files", do("move", filepath.Join(dir, "d"), filepath.Join(dir, "e"), "copy", filepath.Join(dir, "b.sh"), filepath.Join(dir, "c.sh")))
	if !strings.HasSuffix(out, " Shown.") || len(told) != 2 || told[0] != (Organized{DoMove, filepath.Join(dir, "d"), filepath.Join(dir, "e")}) {
		t.Errorf("said %q, told %v", out, told)
	}
	if w.Start() != filepath.Join(dir, "e") {
		t.Errorf("starts in %s", w.Start())
	}
	mustCall(t, r, "edit_file", map[string]any{"path": "a.txt", "old_string": "one", "new_string": "two"})
	alike(t, filepath.Join(dir, "c.sh"), was)
}

// alike checks that the file at path has the rights and the date of was.
func alike(t *testing.T, path string, was os.FileInfo) {
	t.Helper()
	now, err := os.Stat(path)
	if err != nil || now.Mode() != was.Mode() || !now.ModTime().Equal(was.ModTime()) {
		t.Errorf("the copy is %v, the file was %v", now, was)
	}
}

// Other capitals are a new name, on every disk.
func TestOrganizeCapitals(t *testing.T) {
	dir, _, r := organizer(t, Config{}, map[string]string{"foto/a.JPG": "a"})
	mustCall(t, r, "organize_files", do("move", "foto/a.JPG", "foto/a.jpg", "move", "foto", "Foto"))
	holds(t, dir, "Foto/", "Foto/a.jpg")
}

func TestOrganizeStopped(t *testing.T) {
	dir, w, _ := organizer(t, Config{}, map[string]string{"a.txt": "a"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := w.(*workspace).organize(ctx, organizeIn{Changes: []fileChange{{Do: DoMove, Path: "a.txt", To: "b.txt"}}}); err == nil {
		t.Error("made after the stop")
	}
	holds(t, dir, "a.txt")
}

// Trashing a directory that holds secrets or protected rules is refused.
func TestOrganizeTrashRefusesProtectedInsideDir(t *testing.T) {
	trashed := false
	cfg := Config{Trash: func(string) error { trashed = true; return nil }}
	for name, files := range map[string]map[string]string{
		"git":    {"repo/.git/config": "[core]", "repo/a.txt": "a"},
		"env":    {"repo/.env": "K=1", "repo/a.txt": "a"},
		"agents": {"repo/AGENTS.md": "rules", "repo/a.txt": "a"},
	} {
		dir, _, r := organizer(t, cfg, files)
		failCall(t, r, "organize_files", do("trash", "repo", ""), ErrProtected)
		if trashed {
			t.Errorf("%s: Trash was called", name)
		}
		if !there(filepath.Join(dir, "repo", "a.txt")) {
			t.Errorf("%s: directory was removed", name)
		}
	}
}
