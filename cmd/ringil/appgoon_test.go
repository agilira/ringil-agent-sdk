// appgoon_test.go: a chat that goes on in another project, on real folders
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/notes"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// leaving is a tool that has the run go on in project.
func leaving(srv *serve.Server, project string) agent.Tool {
	return agent.NewTool("leave", "leave", func(ctx context.Context, _ struct{}) (string, error) {
		return "leaving", srv.GoOnIn(ctx, serve.Onward{Project: project, Name: "Natale", Then: "scrivi"})
	}, agent.Internal())
}

// One message, two projects: what the agent writes before it goes is in
// the first's folder, what it writes after in the second's; the first's
// rules are taken back, and what the person said is kept by the second's
// librarian, never the first's (audit 23/12).
func TestGoOnInAnotherProject(t *testing.T) {
	gate := make(chan struct{})
	steps := []fake.Step{
		fake.Call("write_file", `{"path":"prima.md","content":"a"}`),
		fake.Call("leave", `{}`),
		fake.Call("write_file", `{"path":"dopo.md","content":"b"}`),
		fake.Reply("fatto"), fake.Reply(""), fake.Reply(""),
	}
	keeping(t, steps, gate, func(h *harness, srv *serve.Server, call appCall) {
		forno, natale := newProject(t, call, `{"name":"Forno"}`), newProject(t, call, `{"name":"Natale"}`)
		h.c.remote = append(h.c.remote, leaving(srv, natale.ID))
		if err := os.WriteFile(filepath.Join(forno.Folder, "AGENTS.md"), []byte("FORNO-RULE"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(filepath.Join(natale.Folder, "AGENTS.md")); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		runOn(t, srv, serve.Request{Profile: "default", Conversation: "chat-1", Project: forno.ID, Input: agent.UserText("Vai in Natale: il pane costa 9 euro")})
		close(gate)
		librarians.Wait()
		wantOnlyIn(t, "prima.md", forno.Folder, natale.Folder)
		wantOnlyIn(t, "dopo.md", natale.Folder, forno.Folder)
		if got := contextOf(h.script.Requests()[2]); !strings.Contains(got, "FORNO-RULE") || !strings.Contains(got, rulesGone) {
			t.Errorf("the rules left were not taken back: %s", got)
		}
		for _, r := range librarianCalls(h) {
			text := r.Messages[0].Text()
			if strings.Contains(text, "9 euro") != strings.Contains(text, "Project: Natale") {
				t.Errorf("the librarian was told: %s", text)
			}
		}
		if n := len(librarianCalls(h)); n != 2 {
			t.Errorf("%d librarians", n)
		}
	})
}

// wantOnlyIn: the file name is in the folder in, not in out.
func wantOnlyIn(t *testing.T, name, in, out string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(in, name)); err != nil {
		t.Errorf("%s is not where the agent worked: %v", name, err)
	}
	if _, err := os.Stat(filepath.Join(out, name)); err == nil {
		t.Errorf("%s is in the other folder too", name)
	}
}

// contextRun is what c's context puts in a run of conv, on nb and changes.
func contextRun(t *testing.T, conv agent.Conversation, nb *notes.Notes, dir, changes string) string {
	t.Helper()
	at := func() (string, error) { return dir, nil }
	c := &cli{cwd: at, configDir: at}
	c.changesOnce.Do(func() { c.changesText = changes })
	p := fake.New(fake.Reply("ok"))
	a, err := agent.New(agent.Config{Provider: p, Context: c.runContext(nb, false, false, seeing{})})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Run(t.Context(), conv, agent.UserText("x")); err != nil {
		t.Fatal(err)
	}
	return contextOf(p.Requests()[0])
}

// Leaving a folder with changes and notes for one that has none takes each
// block back; one never held is not spoken of.
func TestGoOnClearsLeftContextBlocks(t *testing.T) {
	dir := t.TempDir()
	noteDir := filepath.Join(dir, "notes")
	if err := os.MkdirAll(noteDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(noteDir, "index.md"), []byte("FORNO-NOTE"), 0o600); err != nil {
		t.Fatal(err)
	}
	nb, err := notes.New(notes.Scope{Name: "project", Dir: noteDir})
	if err != nil {
		t.Fatal(err)
	}
	conv := agent.NewConversation()
	first := contextRun(t, conv, nb, dir, "<changes>FORNO-CHANGE</changes>")
	if !strings.Contains(first, "/project/index.md") || !strings.Contains(first, "FORNO-CHANGE") {
		t.Fatalf("first run missing context blocks: %s", first)
	}
	got := contextRun(t, conv, nil, dir, "")
	if !strings.Contains(got, notesGone) || !strings.Contains(got, changesGone) || strings.Contains(got, workflowsGone) {
		t.Errorf("not what was held taken back: %s", got)
	}
}
