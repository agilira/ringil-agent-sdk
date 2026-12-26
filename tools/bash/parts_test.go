// parts_test.go: a command sees a part of a shared folder
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package bash

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/sandbox"
)

// A shared folder shows a command what is its own: the rest is not there,
// by name neither, whatever way it is reached; its own is written.
func TestCommandsSeeTheirPart(t *testing.T) {
	boxOrSkip(t)
	home := t.TempDir()
	root := filepath.Join(home, "Works")
	write(t, root, map[string]string{"mine/a.txt": "mine", "mine/.env": "key", "theirs/b.txt": "theirs", "Media/x.png": "x", "Media/y.png": "y", "loose.md": "loose"})
	write(t, home, map[string]string{"notes.md": "notes"})
	if err := os.Symlink(filepath.Join(root, "theirs"), filepath.Join(root, "mine", "way")); err != nil {
		t.Skip(err)
	}
	show := []string{filepath.Join(root, "mine"), filepath.Join(root, "Media", "x.png"), filepath.Join(root, "gone")}
	part := func() []Part { return []Part{{Dir: root, Show: show}} }
	start := filepath.Join(root, "mine")
	works := newBash(t, Config{Dir: root, Read: []string{home}, Start: func() string { return start }, Parts: part})
	look := "ls -aR .. 2>/dev/null; cat ../theirs/b.txt ../loose.md way/b.txt .env ../Media/y.png '" + home + "/Works/theirs/b.txt' 2>/dev/null; cat a.txt ../Media/x.png; echo new > made.txt; cat '" + home + "/notes.md'"
	out := mustCall(t, works, look)
	saw(t, out, []string{"mine", "notes"}, []string{"theirs\n", "loose", "y.png", "b.txt", "key"})
	if b, _ := os.ReadFile(filepath.Join(start, "made.txt")); string(b) != "new\n" {
		t.Error("its own not written")
	}

	// begun nowhere yet: it starts in the shared folder, which looks empty
	start = root
	show = nil
	out = mustCall(t, works, "pwd; ls -a; cat theirs/b.txt; echo x > new.txt")
	saw(t, out, []string{"Works"}, []string{"loose", "mine", "b.txt\n"})
	if _, err := os.Stat(filepath.Join(root, "new.txt")); err == nil {
		t.Error("written loose among everyone's")
	}

	// a folder of its own inside the shared one: seen through the home no more
	show = []string{filepath.Join(root, "mine")}
	project := newBash(t, Config{Dir: filepath.Join(root, "mine"), Read: []string{home}, Parts: part})
	out = mustCall(t, project, "ls '"+root+"'; cat ../theirs/b.txt; cat a.txt; echo y > again.txt; cat again.txt")
	saw(t, out, []string{"mine", "y"}, []string{"theirs\n", "loose"})
}

func saw(t *testing.T, out string, yes, no []string) {
	t.Helper()
	for _, w := range yes {
		if !strings.Contains(out, w) {
			t.Errorf("no %q in %s", w, out)
		}
	}
	for _, w := range no {
		if strings.Contains(out, w) {
			t.Errorf("%q seen: %s", w, out)
		}
	}
}

// A write beside its own fails loudly, never kept nowhere; many files in
// one folder count as the folder; too many apart refuse the command.
func TestPartsWritesAndBounds(t *testing.T) {
	boxOrSkip(t)
	root := t.TempDir()
	files := map[string]string{"theirs/b.txt": "theirs"}
	show := []string{filepath.Join(root, "mine")}
	for i := range MaxShown + 50 {
		name := "mine/f" + strconv.Itoa(i)
		files[name] = "x"
		show = append(show, filepath.Join(root, name))
	}
	write(t, root, files)
	works := newBash(t, Config{Dir: root, Start: func() string { return filepath.Join(root, "mine") }, Parts: func() []Part { return []Part{{Dir: root, Show: show}} }})
	out := mustCall(t, works, "ls | wc -l; ls ..; echo x > ../loose.txt || echo REFUSED; mkdir ../new || echo REFUSED")
	saw(t, out, []string{strconv.Itoa(MaxShown + 50), "REFUSED"}, []string{"theirs"})
	if strings.Count(out, "REFUSED") != 2 {
		t.Errorf("written nowhere: %s", out)
	}
	show = show[1:]
	if _, err := works.Call(t.Context(), []byte(`{"command":"ls"}`)); err == nil {
		t.Error("shown less in silence")
	}
}

func TestPartsNoDuplicateMountAndTrimmedRules(t *testing.T) {
	boxOrSkip(t)
	home := t.TempDir()
	root := filepath.Join(home, "Works")
	mine := filepath.Join(root, "mine")
	theirs := filepath.Join(root, "theirs")
	write(t, root, map[string]string{"mine/a.txt": "mine", "theirs/b.txt": "theirs"})
	// dir != work, but dir is already in Read: must update mount in-place (no duplicate target)
	part := func() []Part { return []Part{{Dir: root, Show: []string{mine}}} }
	project := newBash(t, Config{Dir: mine, Read: []string{root}, Parts: part})
	out := mustCall(t, project, "ls '"+root+"'; cat a.txt; cat ../theirs/b.txt 2>/dev/null || echo CLOSED")
	saw(t, out, []string{"mine", "CLOSED"}, []string{"theirs\n"})

	// dir == work: unrelated ReadOnly/Hide entries in theirs/ must be trimmed
	// so MaxHidden is not blown by other chats' .git repos.
	for i := range sandbox.MaxHidden + 5 {
		d := filepath.Join(theirs, "r"+strconv.Itoa(i), ".git")
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	works := newBash(t, Config{Dir: root, Start: func() string { return mine }, Parts: part})
	out = mustCall(t, works, "ls; cat a.txt")
	saw(t, out, []string{"mine"}, []string{"theirs"})
}

// A folder granted by a link to it too shows its part by every way.
func TestPartsByEveryWay(t *testing.T) {
	boxOrSkip(t)
	home := t.TempDir()
	root := filepath.Join(home, "Works")
	mine := filepath.Join(root, "mine")
	write(t, root, map[string]string{"mine/a.txt": "mine", "theirs/b.txt": "theirs"})
	link := filepath.Join(t.TempDir(), "way")
	inHome := filepath.Join(home, "way")
	for _, l := range []string{link, inHome} {
		if err := os.Symlink(root, l); err != nil {
			t.Skip(err)
		}
	}
	part := func() []Part { return []Part{{Dir: root, Show: []string{mine}}} }
	for _, dir := range []string{mine, root} {
		for _, read := range [][]string{{home, link}, {link, home}, {root, link}, {link}, {home, inHome}, {root, home, inHome, link}} {
			b := newBash(t, Config{Dir: dir, Read: read, Parts: part})
			out := mustCall(t, b, "ls '"+root+"' '"+link+"' '"+inHome+"' 2>/dev/null; cat '"+mine+"/a.txt'")
			saw(t, out, []string{"mine"}, []string{"theirs\n"})
		}
	}
}

// The shared folder inside the working directory: its own is read and
// written there, its secrets hidden and its hooks kept.
func TestPartsInsideTheWork(t *testing.T) {
	boxOrSkip(t)
	top := t.TempDir()
	root := filepath.Join(top, "chats")
	write(t, root, map[string]string{"mine/a.txt": "mine", "mine/sub/.env": "key", "mine/.git/config": "[core]", "mine/.git/hooks/pre-commit": "hook", "theirs/b.txt": "theirs", "theirs/.env": "key"})
	b := newBash(t, Config{Dir: top, Read: []string{}, Parts: func() []Part { return []Part{{Dir: root, Show: []string{filepath.Join(root, "mine")}}} }})
	out := mustCall(t, b, "ls chats; cat chats/mine/a.txt; echo made > chats/mine/new.txt && cat chats/mine/new.txt; cat chats/mine/sub/.env chats/theirs/b.txt 2>/dev/null; echo x > chats/mine/.git/hooks/pre-commit || echo KEPT")
	saw(t, out, []string{"mine", "made", "KEPT"}, []string{"theirs", "key"})
}
