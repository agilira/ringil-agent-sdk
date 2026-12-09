// workshop_test.go: artifact folders, the guard on loose files, commits
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/gitrepo"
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
	return newWorkshop(t.TempDir())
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

func TestCommitMessage(t *testing.T) {
	a, m, d := gitrepo.Added, gitrepo.Modified, gitrepo.Deleted
	for want, in := range map[string][]gitrepo.Change{
		"Add index.html, site.css; update app.js": {{Op: a, Path: "index.html"}, {Op: a, Path: "css/site.css"}, {Op: m, Path: "app.js"}},
		"Remove old.md":  {{Op: d, Path: "old.md"}},
		"Update 1 file":  {{Op: m, Path: strings.Repeat("x", 80)}},
		"Update 2 files": {{Op: m, Path: strings.Repeat("x", 40)}, {Op: a, Path: strings.Repeat("y", 40)}},
	} {
		if got := commitMessage(in); got != want {
			t.Errorf("commitMessage(%v) = %q, want %q", in, got, want)
		}
	}
}

// gitShop is a workshop: with no git program on the computer, its works
// have their history all the same.
func gitShop(t *testing.T) *workshop {
	t.Helper()
	return shopIn(t)
}

// gitLog is dir's history, newest first: author|subject a line; "" with
// no commit.
func gitLog(t *testing.T, dir string) string {
	t.Helper()
	repo, err := git.PlainOpen(dir)
	if err != nil {
		t.Fatalf("git open %s: %v", dir, err)
	}
	iter, err := repo.Log(&git.LogOptions{})
	if err != nil {
		return ""
	}
	var lines []string
	_ = iter.ForEach(func(c *object.Commit) error {
		lines = append(lines, c.Author.Name+"|"+strings.TrimSpace(c.Message))
		return nil
	})
	return strings.Join(lines, "\n")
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
	if _, err := git.PlainInit(filepath.Join(w.root, "theirs"), false); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.root, "theirs", ".env"), []byte("SECRET=1"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.mark("theirs")
	if err := w.commit(ctx); err != nil {
		t.Fatal(err)
	}
	if gitLog(t, filepath.Join(w.root, "theirs")) != "" {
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
	if ours, err := gitrepo.Ours(filepath.Join(w.root, "page"), artifactMark); ours || err != nil {
		t.Fatalf("a repository in the middle of a merge is committed: %v", err)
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
	if _, err := git.PlainInit(w.root, false); err != nil {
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
	if gitLog(t, w.root) != "" {
		t.Fatal("Ringil committed in the person's repository")
	}
}
