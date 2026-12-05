// workshop_test.go: artifact folders, the guard on loose files, commits
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
)

func TestSlugOf(t *testing.T) {
	for in, want := range map[string]string{
		"Counter comparison":            "counter-comparison",
		"Città e perché":                "citta-e-perche",
		"  ../../etc/passwd ":           "etc-passwd",
		"":                              "work",
		"!!!":                           "work",
		"jQuery vs JS vanilla (v2)":     "jquery-vs-js-vanilla-v2",
		strings.Repeat("abcdefghij", 6): "abcdefghijabcdefghijabcdefghijabcdefghijabcdefgh",
		"日本語":                           "work",
	} {
		if got := slugOf(in); got != want {
			t.Errorf("slugOf(%q) = %q, want %q", in, got, want)
		}
	}
}

func shopIn(t *testing.T) *workshop {
	t.Helper()
	w := newWorkshop(t.TempDir())
	w.git = "" // the tests that want git set it
	return w
}

func makeOK(t *testing.T, w *workshop, title, want string) {
	t.Helper()
	out, err := w.make(context.Background(), newArtifactIn{Title: title})
	if err != nil || !strings.Contains(out, want+"/") {
		t.Fatalf("make %q: %q, %v; want %s/", title, out, err, want)
	}
	if info, err := os.Stat(filepath.Join(w.root, want)); err != nil || !info.IsDir() {
		t.Fatalf("%s not made: %v", want, err)
	}
}

func TestNewArtifactMakesAFolderOfItsOwn(t *testing.T) {
	w := shopIn(t)
	makeOK(t, w, "Counter", "counter")
	makeOK(t, w, "counter", "counter-2")
}

func TestNewArtifactBesideAFileOfTheName(t *testing.T) {
	w := shopIn(t)
	if err := os.WriteFile(filepath.Join(w.root, "notes"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	makeOK(t, w, "Notes", "notes-2")
}

func TestFolderOf(t *testing.T) {
	w := shopIn(t)
	if err := os.Mkdir(filepath.Join(w.root, "page"), 0o750); err != nil {
		t.Fatal(err)
	}
	elsewhere := t.TempDir() // absolute on every system ("/x" has no drive on Windows)
	for path, want := range map[string]struct {
		name  string
		loose bool
	}{
		"a.md":                             {"", true},
		"./a.md":                           {"", true},
		"page/index.html":                  {"page", false},
		"page/css/site.css":                {"page", false},
		"page/../a.md":                     {"", true},
		filepath.Join(w.root, "b"):         {"", true},
		filepath.Join(w.root, "page", "x"): {"page", false},
		filepath.Join(elsewhere, "x.md"):   {"", false},
		"../outside.md":                    {"", false},
	} {
		name, loose := w.folderOf(path)
		if name != want.name || loose != want.loose {
			t.Errorf("folderOf(%q) = %q, %v; want %q, %v", path, name, loose, want.name, want.loose)
		}
	}
}

// fakeWrite answers every call; it is the file tool under the guard.
type fakeWrite struct {
	name  string
	calls int
}

func (f *fakeWrite) Spec() agent.ToolSpec { return agent.ToolSpec{Name: f.name} }
func (f *fakeWrite) Call(context.Context, json.RawMessage) (agent.ToolOutput, error) {
	f.calls++
	return agent.ToolOutput{Content: "ok"}, nil
}

func TestGuardKeepsLooseFilesOut(t *testing.T) {
	w := shopIn(t)
	if w.guard(&fakeWrite{name: "write_file"}).Spec().Name != "write_file" {
		t.Fatal("the guard changed the tool's name: approvals go by it")
	}
	for _, c := range []struct {
		why, tool, input string
		passes           bool
	}{
		{"a new file loose in the working folder", "write_file", `{"path":"riassunto.md","content":"x"}`, false},
		{"a file in its artifact's folder", "write_file", `{"path":"page/index.html","content":"x"}`, true},
		{"a loose file already there, pointed at", "edit_file", `{"path":"old.md","old_text":"a","new_text":"b"}`, true},
		{"a folder the person named", "write_file", `{"path":"/elsewhere/x.md","content":"x"}`, true},
		{"no path: the tool says what is wrong", "write_file", `{}`, true},
	} {
		f := &fakeWrite{name: c.tool}
		_, err := w.guard(f).Call(context.Background(), json.RawMessage(c.input))
		if passed := err == nil && f.calls == 1; passed != c.passes {
			t.Errorf("%s: passed %v, want %v (%v)", c.why, passed, c.passes, err)
		}
	}
	if !w.touched["page"] {
		t.Fatal("the folder written is not remembered for its commit")
	}
}

func TestGitEnv(t *testing.T) {
	env := gitEnv([]string{"PATH=/bin", "GIT_DIR=/tmp/x", "GIT_WORK_TREE=/", "HOME=/h"})
	for _, e := range env {
		if strings.HasPrefix(e, "GIT_DIR") || strings.HasPrefix(e, "GIT_WORK_TREE") {
			t.Fatalf("%s kept: it would send git elsewhere", e)
		}
	}
	if !strings.Contains(strings.Join(env, " "), "GIT_AUTHOR_NAME=Ringil") {
		t.Fatal("Ringil is not the author")
	}
}

func TestCommitMessage(t *testing.T) {
	for in, want := range map[string]string{
		"A\tindex.html\nA\tcss/site.css\nM\tapp.js": "Add index.html, site.css; update app.js",
		"D\told.md":                     "Remove old.md",
		"T\tlink":                       "Update link",
		"M\t" + strings.Repeat("x", 80): "Update 1 file",
	} {
		if got := commitMessage(in); got != want {
			t.Errorf("commitMessage(%q) = %q, want %q", in, got, want)
		}
	}
}

func gitShop(t *testing.T) *workshop {
	t.Helper()
	g, err := exec.LookPath("git")
	if err != nil {
		t.Skip("no git")
	}
	w := shopIn(t)
	w.git = g
	return w
}

func gitLog(t *testing.T, dir string) string {
	t.Helper()
	cmd := exec.Command("git", "log", "--format=%an|%s")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git log in %s: %v", dir, err)
	}
	return strings.TrimSpace(string(out))
}

// writeAndCommit writes index.html in dir, ends the run, and checks the
// history.
func writeAndCommit(t *testing.T, w *workshop, dir, text, history string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := w.commit(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := gitLog(t, dir); got != history {
		t.Fatalf("history: %q, want %q", got, history)
	}
}

func TestArtifactHistory(t *testing.T) {
	w := gitShop(t)
	out, err := w.make(context.Background(), newArtifactIn{Title: "Page"})
	if err != nil || !strings.Contains(out, "git history") {
		t.Fatalf("make: %q, %v", out, err)
	}
	dir := filepath.Join(w.root, "page")
	writeAndCommit(t, w, dir, "<p>1</p>", "Ringil|Add .gitignore, index.html")
	// the same again: nothing changed, no empty commit
	writeAndCommit(t, w, dir, "<p>1</p>", "Ringil|Add .gitignore, index.html")
	writeAndCommit(t, w, dir, "<p>2</p>", "Ringil|Update index.html\nRingil|Add .gitignore, index.html")
}

// TestNoCommitInTheirRepository: a clone of the person's in the working
// folder, written by the agent, is not committed by Ringil; nor one of
// Ringil's in the middle of a merge.
func TestNoCommitInTheirRepository(t *testing.T) {
	w := gitShop(t)
	ctx := context.Background()
	if err := os.Mkdir(filepath.Join(w.root, "theirs"), 0o750); err != nil {
		t.Fatal(err)
	}
	if _, err := w.gitIn(ctx, "theirs", "init", "-q"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.root, "theirs", ".env"), []byte("SECRET=1"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.mark("theirs")
	if err := w.commit(ctx); err != nil {
		t.Fatal(err)
	}
	if exec.Command("git", "-C", filepath.Join(w.root, "theirs"), "log").Run() == nil {
		t.Fatal("Ringil committed in the person's own repository")
	}
}

func TestNoCommitInTheMiddleOfAMerge(t *testing.T) {
	w := gitShop(t)
	ctx := context.Background()
	if _, err := w.make(ctx, newArtifactIn{Title: "Page"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.root, "page", ".git", "MERGE_HEAD"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if ours, err := w.ours(ctx, "page"); ours || err != nil {
		t.Fatalf("a repository in the middle of a merge is committed: %v", err)
	}
}

// TestLockOfTheirsIsKept: a fresh index lock is a git at work (the
// person's commit with its editor open), not one Ringil left.
func TestLockOfTheirsIsKept(t *testing.T) {
	dir := t.TempDir()
	lock := filepath.Join(dir, ".git", "index.lock")
	if err := os.MkdirAll(filepath.Dir(lock), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lock, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	clearStaleLock(dir)
	if _, err := os.Stat(lock); err != nil {
		t.Fatal("a live lock was removed")
	}
	stoppedRepos.Store(dir, true) // a git of Ringil's stopped there
	clearStaleLock(dir)
	if _, err := os.Stat(lock); !os.IsNotExist(err) {
		t.Fatal("the lock a stopped git left is still there")
	}
}

func TestOutOfTimeIsSaid(t *testing.T) {
	w := gitShop(t)
	w.mark("a")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := w.commit(ctx); err == nil || !strings.Contains(err.Error(), "a: not saved") {
		t.Fatalf("folders left unsaved were not said: %v", err)
	}
}

func TestNewArtifactRunsUnaskedButNotInPlanMode(t *testing.T) {
	spec := shopIn(t).tool().Spec()
	call := agent.ToolCall{Name: newArtifactTool}
	if e := (&agent.Policy{}).Effect(call, spec); e != agent.EffectAllow {
		t.Fatalf("asked for a work, its folder was asked again: %v", e)
	}
	if e := (&agent.Policy{Mode: agent.ModePlan}).Effect(call, spec); e != agent.EffectDeny {
		t.Fatalf("plan mode made a folder: %v", e)
	}
	if !ownersOnly[newArtifactTool] {
		t.Fatal("a restricted role may list new_artifact")
	}
}

func TestNoRepositoryInsideTheirs(t *testing.T) {
	w := gitShop(t)
	ctx := context.Background()
	if _, err := w.gitIn(ctx, "", "init", "-q"); err != nil {
		t.Fatal(err)
	}
	out, err := w.make(ctx, newArtifactIn{Title: "Page"})
	if err != nil || !strings.Contains(out, "no history of its own") {
		t.Fatalf("make: %q, %v", out, err)
	}
	if _, err := os.Stat(filepath.Join(w.root, "page", ".git")); !os.IsNotExist(err) {
		t.Fatal("a repository was made inside the person's own")
	}
	if err := os.WriteFile(filepath.Join(w.root, "page", "a.md"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := w.commit(ctx); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("git", "log")
	cmd.Dir = w.root
	if cmd.Run() == nil {
		t.Fatal("Ringil committed in the person's repository")
	}
}
