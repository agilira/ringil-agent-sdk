// workshop_test.go: artifact folders, the guard on loose files
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/serve"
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
	out, err := w.make(context.Background(), startWorkIn{Title: title})
	if err != nil || strings.Contains(out, want) || strings.Contains(out, w.root) {
		t.Fatalf("make %q: %q, %v; a folder told", title, out, err)
	}
	if info, err := os.Stat(filepath.Join(w.root, want)); err != nil || !info.IsDir() {
		t.Fatalf("%s not made: %v", want, err)
	}
	if err := os.WriteFile(filepath.Join(w.root, want, "index.html"), nil, 0o600); err != nil {
		t.Fatal(err) // its file: the next may start
	}
}

func TestStartWorkMakesAFolderOfItsOwn(t *testing.T) {
	w := shopIn(t)
	makeOK(t, w, "Counter", "counter")
	makeOK(t, w, "counter", "counter-2")
}

func TestStartWorkBesideAFileOfTheName(t *testing.T) {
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

// A file named by its whole path once a work is begun: told how to name
// it, and that another work is started first (audit 24/12: one resumed from
// an earlier request would have taken the new one's files).
func TestLooseOnceBegunIsToldTheName(t *testing.T) {
	w := shopIn(t)
	if err := w.refuseLoose(false); !strings.Contains(err.Error(), startWorkTool) {
		t.Errorf("none begun: %v", err)
	}
	w.begun, w.title = filepath.Join(w.root, "conto"), "Conto"
	in := json.RawMessage(`{"path":"` + filepath.ToSlash(filepath.Join(w.root, "index.html")) + `","content":"x"}`)
	_, err := w.guard(&fakeWrite{name: "write_file"}).Call(context.Background(), in)
	if err == nil || !strings.Contains(err.Error(), "with its name only") || !strings.Contains(err.Error(), "For a different piece") {
		t.Errorf("begun: %v", err)
	}
}

// 13/12, Antonio: a work has no git history of its own (history is a
// project's): its folder is no repository, and the agent is told nothing
// of one.
func TestWorkHasNoRepository(t *testing.T) {
	w := shopIn(t)
	out, err := w.make(context.Background(), startWorkIn{Title: "Page"})
	if err != nil || strings.Contains(out, "git") {
		t.Fatalf("make: %q, %v", out, err)
	}
	if _, err := os.Stat(filepath.Join(w.root, "page", ".git")); !os.IsNotExist(err) {
		t.Fatalf("a repository in the work: %v", err)
	}
}

func TestStartWorkRunsUnaskedButNotInPlanMode(t *testing.T) {
	spec := shopIn(t).tool().Spec()
	call := agent.ToolCall{Name: startWorkTool}
	if e := (&agent.Policy{}).Effect(call, spec); e != agent.EffectAllow {
		t.Fatalf("asked for a work, its folder was asked again: %v", e)
	}
	if e := (&agent.Policy{Mode: agent.ModePlan}).Effect(call, spec); e != agent.EffectDeny {
		t.Fatalf("plan mode made a folder: %v", e)
	}
	if !ownersOnly[startWorkTool] {
		t.Fatal("a restricted role may list start_work")
	}
}

// 14/12, Antonio: the agent told the person of the folder its work went
// in. In a chat of no project a work is started, recorded with its
// title, and relative paths move into it: the agent is told no folder;
// a second work, in one request, is one more.
func TestStartWorkMovesTheStart(t *testing.T) {
	w := shopIn(t)
	var at string
	got := map[string]string{}
	w.start = func(dir string) error { at = dir; return nil }
	w.at = func() string { return cmp.Or(at, w.root) }
	w.started = func(dir, title string) error { got[dir] = title; return nil }
	for _, c := range [][2]string{{"Sito gelateria", "sito-gelateria"}, {"Newsletter", "newsletter"}} {
		makeOK(t, w, c[0], c[1])
		dir := filepath.Join(w.root, c[1])
		if at != dir || got[dir] != c[0] {
			t.Fatalf("%s: start %s, works %v", c[0], at, got)
		}
		if name, loose := w.folderOf("index.html"); name != c[1] || loose {
			t.Fatalf("index.html is %q's, loose %v", name, loose)
		}
	}
	if _, err := w.make(context.Background(), startWorkIn{Title: "  "}); err == nil {
		t.Fatal("a work of no title")
	}
}

// 14/12: two started at once, both works' files went in the second: the
// next starts once this one has a file.
func TestStartWorkAfterAFile(t *testing.T) {
	w := shopIn(t)
	w.start = func(string) error { return nil }
	if _, err := w.make(context.Background(), startWorkIn{Title: "Sito gelateria"}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.make(context.Background(), startWorkIn{Title: "Newsletter"}); err == nil || !strings.Contains(err.Error(), "Sito gelateria") {
		t.Fatalf("a second work over an empty one: %v", err)
	}
	if err := os.WriteFile(filepath.Join(w.root, "sito-gelateria", "index.html"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := w.make(context.Background(), startWorkIn{Title: "Newsletter"}); err != nil {
		t.Fatal(err)
	}
}

// A work not recorded is not made: its folder goes.
func TestStartWorkNotRecorded(t *testing.T) {
	w := shopIn(t)
	w.started = func(string, string) error { return errors.New("store") }
	if _, err := w.make(context.Background(), startWorkIn{Title: "Sito"}); err == nil {
		t.Fatal("started, not recorded")
	}
	if _, err := os.Stat(filepath.Join(w.root, "sito")); !os.IsNotExist(err) {
		t.Fatalf("its folder stayed: %v", err)
	}
}

// 14/12, Antonio: in a project a file on its own goes where the project
// keeps its kind (a report in its folder), never refused for being in
// the project's folder; a piece of several files gets a folder, told.
func TestProjectWorkshop(t *testing.T) {
	w := shopIn(t)
	w.project = true
	f := &fakeWrite{name: "write_file"}
	if _, err := w.guard(f).Call(context.Background(), json.RawMessage(`{"path":"report.md","content":"x"}`)); err != nil || f.calls != 1 {
		t.Fatalf("a project's file refused: %v", err)
	}
	out, err := w.make(context.Background(), startWorkIn{Title: "Landing"})
	if err != nil || !strings.Contains(out, "landing/") {
		t.Fatalf("make: %q, %v", out, err)
	}
	if !strings.Contains(w.tool().Spec().Description, "several files") {
		t.Fatal("a project's start_work is for pieces of several files")
	}
}

// audit 14/12: the next request in the chat names its work's files alone
// too: a work changed by its path (or the chat's last, at a run's start)
// is the one the run is on; a folder no work is, never.
func TestOntoAWorkChanged(t *testing.T) {
	w := shopIn(t)
	var at string
	sito, other := filepath.Join(w.root, "sito"), filepath.Join(w.root, "altro")
	for _, d := range []string{sito, other} {
		if err := os.Mkdir(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	w.start = func(dir string) error { at = dir; return nil }
	w.at = func() string { return cmp.Or(at, w.root) }
	w.works = func() map[string]string { return map[string]string{sito: "Sito"} }
	if err := os.WriteFile(filepath.Join(sito, "index.html"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f := &fakeWrite{name: "edit_file"}
	for _, p := range []string{filepath.Join(other, "a.md"), filepath.Join(sito, "index.html")} {
		if _, err := w.guard(f).Call(context.Background(), json.RawMessage(`{"path":`+strconv.Quote(p)+`}`)); err != nil {
			t.Fatal(err)
		}
	}
	if at != sito || w.title != "Sito" {
		t.Fatalf("on %q (%q)", at, w.title)
	}
	if _, err := w.make(context.Background(), startWorkIn{Title: "Newsletter"}); err != nil {
		t.Fatalf("its files there, a new work starts: %v", err)
	}
}

// A project's run stays where its paths start, the project's folder.
func TestOntoNotInAProject(t *testing.T) {
	w := shopIn(t)
	w.project = true
	moved := false
	w.start = func(string) error { moved = true; return nil }
	w.works = func() map[string]string { return map[string]string{filepath.Join(w.root, "sito"): "Sito"} }
	w.onto(filepath.Join(w.root, "sito"))
	if moved {
		t.Fatal("a project's run moved")
	}
}

// audit 14/12: works started at once (the parent and a worker in the
// background) keep the workshop whole; a worker starts none of its own.
func TestStartWorkAtOnce(t *testing.T) {
	w := shopIn(t)
	var mu sync.Mutex
	var at string
	w.start = func(dir string) error { mu.Lock(); at = dir; mu.Unlock(); return nil }
	var wg sync.WaitGroup
	ok := make(chan bool, 4)
	for _, title := range []string{"Uno", "Due", "Tre", "Quattro"} {
		wg.Go(func() {
			_, err := w.make(context.Background(), startWorkIn{Title: title})
			ok <- err == nil
		})
	}
	wg.Wait()
	close(ok)
	n := 0
	for o := range ok {
		if o {
			n++
		}
	}
	if n != 1 || at != w.begun {
		t.Fatalf("%d started, on %q, begun %q", n, at, w.begun)
	}
	if !personal[startWorkTool] {
		t.Fatal("a worker may start works")
	}
}

// 14/12: a later request names a work of the chat by its title: started
// again, it is resumed, no folder made, none told.
func TestStartWorkResumesTheChats(t *testing.T) {
	w := shopIn(t)
	var at string
	landing := filepath.Join(w.root, "landing")
	w.start = func(dir string) error { at = dir; return nil }
	if err := os.Mkdir(landing, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(landing, "index.html"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(t.TempDir(), "Projects", "p", "news")
	w.chatWorks = func() map[string]string { return map[string]string{"Landing Respiro": landing, "News": moved} }
	out, err := w.make(context.Background(), startWorkIn{Title: " landing respiro "})
	if err != nil || at != landing || strings.Contains(out, "landing/") {
		t.Fatalf("%q %v, on %q", out, err, at)
	}
	if entries, _ := os.ReadDir(w.root); len(entries) != 1 {
		t.Fatalf("a folder made: %v", entries)
	}
	// audit 14/12: one moved into a project, or gone, is a new work
	if _, err := w.make(context.Background(), startWorkIn{Title: "News"}); err != nil || at != filepath.Join(w.root, "news") {
		t.Fatalf("%v, on %q", err, at)
	}
}

// A restricted external/A2A profile that lists write_file does not implicitly
// receive start_work (ownersOnly + SelfConfirms).
func TestRestrictedExternalProfileNoStartWork(t *testing.T) {
	write := agent.NewTool("write_file", "write", func(context.Context, struct{}) (string, error) { return "", nil })
	start := agent.NewTool(startWorkTool, "start", func(context.Context, struct{}) (string, error) { return "", nil }, agent.SelfConfirms())
	reg, err := agent.NewRegistry(write, start)
	if err != nil {
		t.Fatal(err)
	}
	tools := []string{"write_file"}
	c := &cli{role: &profile{Tools: &tools}, inA2A: true, server: &serve.Server{}, runConversation: "c-1"}
	got, err := c.onlyTools(reg)
	if err != nil {
		t.Fatal(err)
	}
	if got.Has(startWorkTool) {
		t.Fatal("restricted external/A2A profile was granted start_work")
	}
}
