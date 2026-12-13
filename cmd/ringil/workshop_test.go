// workshop_test.go: artifact folders, the guard on loose files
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
}

// 13/12, Antonio: a work has no git history of its own (history is a
// project's): its folder is no repository, and the agent is told nothing
// of one.
func TestWorkHasNoRepository(t *testing.T) {
	w := shopIn(t)
	out, err := w.make(context.Background(), newArtifactIn{Title: "Page"})
	if err != nil || strings.Contains(out, "git") {
		t.Fatalf("make: %q, %v", out, err)
	}
	if _, err := os.Stat(filepath.Join(w.root, "page", ".git")); !os.IsNotExist(err) {
		t.Fatalf("a repository in the work: %v", err)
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
