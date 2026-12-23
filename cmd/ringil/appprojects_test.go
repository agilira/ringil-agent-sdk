// appprojects_test.go: projects through the app's API and in the runs
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"

	goerrors "github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/gitrepo"
	"github.com/agilira/ringil-agent-sdk/notes"
	"github.com/agilira/ringil-agent-sdk/project"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/serve"
	"github.com/agilira/ringil-agent-sdk/trash"
)

// newProject makes a project from the app and returns it.
func newProject(t *testing.T, call appCall, body string) project.Project {
	t.Helper()
	var p project.Project
	if err := json.Unmarshal([]byte(must(t, call, "POST", "/v1/projects", body, http.StatusCreated)), &p); err != nil {
		t.Fatal(err)
	}
	return p
}

// A project is made from the app; its cards are the files of its folder,
// read as they are; it is archived, then removed.
func TestAppProjects(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", nil, func(_ *harness, _ *serve.Server, call appCall) {
		p := newProject(t, call, `{"name":"Q4 launch","brief":"Ship it"}`)
		if _, err := project.AddCard(p.Folder, "Numbers", "the figures", time.Now()); err != nil {
			t.Fatal(err)
		}
		if _, err := project.SetStatus(p.Folder, "numbers", project.Done); err != nil {
			t.Fatal(err)
		}
		var got ProjectOut
		if err := json.Unmarshal([]byte(must(t, call, "GET", "/v1/projects/"+p.ID, "", http.StatusOK)), &got); err != nil || len(got.Cards) != 1 || got.Cards[0].Status != project.Done {
			t.Fatalf("%v %+v", err, got)
		}
		for _, gone := range []string{"/cards", "/timeline", "/notes"} {
			must(t, call, "GET", "/v1/projects/"+p.ID+gone, "", http.StatusNotFound)
		}
		must(t, call, "PATCH", "/v1/projects/"+p.ID, `{"archived":true}`, http.StatusOK)
		if out := must(t, call, "GET", "/v1/projects", "", http.StatusOK); out != "[]\n" {
			t.Fatalf("an archived project listed: %s", out)
		}
		must(t, call, "DELETE", "/v1/projects/"+p.ID, "", http.StatusNoContent)
		must(t, call, "GET", "/v1/projects/"+p.ID, "", http.StatusNotFound)
	})
}

// A pinned project is first in the list; archiving unpins it, pinning
// brings it out of the archive: never both (11/12, as a chat).
func TestAppProjectsPinned(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", nil, func(_ *harness, _ *serve.Server, call appCall) {
		a := newProject(t, call, `{"name":"Alfa"}`)
		time.Sleep(10 * time.Millisecond)
		newProject(t, call, `{"name":"beta"}`)
		first := func(path string) project.Project {
			var list []project.Project
			if err := json.Unmarshal([]byte(must(t, call, "GET", path, "", http.StatusOK)), &list); err != nil || len(list) == 0 {
				t.Fatalf("%v %v", err, list)
			}
			return list[0]
		}
		must(t, call, "PATCH", "/v1/projects/"+a.ID, `{"pinned":true}`, http.StatusOK)
		if p := first("/v1/projects"); p.ID != a.ID || !p.Pinned {
			t.Fatalf("pinned not first: %+v", p)
		}
		must(t, call, "PATCH", "/v1/projects/"+a.ID, `{"archived":true}`, http.StatusOK)
		if p := first("/v1/projects?archived=true"); p.Pinned {
			t.Fatalf("archived and pinned: %+v", p)
		}
		must(t, call, "PATCH", "/v1/projects/"+a.ID, `{"pinned":true}`, http.StatusOK)
		if p := first("/v1/projects"); p.ID != a.ID || p.Archived || !p.Pinned {
			t.Fatalf("not back pinned: %+v", p)
		}
	})
}

// The list is sorted as the app asks: by name, by when made, the latest
// changed first by default; another order is refused.
func TestAppProjectsSorted(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", nil, func(_ *harness, _ *serve.Server, call appCall) {
		// made Alfa then beta: the latest made (and changed) first, else
		// by name, never the ids' order the store reads them in
		newProject(t, call, `{"name":"Alfa"}`)
		time.Sleep(10 * time.Millisecond)
		newProject(t, call, `{"name":"beta"}`)
		order := func(sort string) string {
			var list []project.Project
			if err := json.Unmarshal([]byte(must(t, call, "GET", "/v1/projects?sort="+sort, "", http.StatusOK)), &list); err != nil {
				t.Fatal(err)
			}
			out := ""
			for _, p := range list {
				out += p.Name + ","
			}
			return out
		}
		for sort, want := range map[string]string{"": "beta,Alfa,", "created": "beta,Alfa,", "name": "Alfa,beta,"} {
			if got := order(sort); got != want {
				t.Errorf("sort=%q: %s", sort, got)
			}
		}
		newProject(t, call, `{"name":"gamma"}`)
		if got := order("name"); got != "Alfa,beta,gamma," {
			t.Errorf("by name: %s", got)
		}
		must(t, call, "GET", "/v1/projects?sort=status", "", http.StatusBadRequest)
	})
}

// The list comes a page at a time, its count in X-Total-Count; the
// archived ones are a list of their own, counted for the app's switch.
func TestAppProjectsPaged(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", nil, func(h *harness, _ *serve.Server, call appCall) {
		for _, n := range []string{"a", "b", "c", "d", "e"} {
			newProject(t, call, `{"name":"`+n+`"}`)
		}
		p := newProject(t, call, `{"name":"old"}`)
		must(t, call, "PATCH", "/v1/projects/"+p.ID, `{"archived":true}`, http.StatusOK)
		list := func(query string) (string, string, string) {
			rec := httptest.NewRecorder()
			h.c.listProjects(rec, httptest.NewRequest("GET", "/v1/projects?"+query, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: %d %s", query, rec.Code, rec.Body)
			}
			var got []project.Project
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			out := ""
			for _, p := range got {
				out += p.Name + ","
			}
			return out, rec.Header().Get("X-Total-Count"), rec.Header().Get("X-Archived-Count")
		}
		for query, want := range map[string]string{
			"sort=name&limit=2":          "a,b, 5 1",
			"sort=name&offset=2&limit=2": "c,d, 5 1",
			"sort=name&offset=4&limit=2": "e, 5 1",
			"sort=name&offset=9&limit=2": " 5 1",
			"archived=true":              "old, 1 1",
		} {
			names, total, archived := list(query)
			if got := names + " " + total + " " + archived; got != want {
				t.Errorf("%s: %q, want %q", query, got, want)
			}
		}
		must(t, call, "GET", "/v1/projects?limit=0", "", http.StatusBadRequest)
		must(t, call, "GET", "/v1/projects?offset=-1", "", http.StatusBadRequest)
	})
}

// A run on a project is told its brief and what the project knows, keeps
// what it makes in the folder, and has no tool that changes the wiki or
// the cards: its notes there are read only (11/12: Ringil keeps them,
// after the run).
func TestRunOnAProject(t *testing.T) {
	steps := []fake.Step{
		fake.Call("notes", `{"command":"view","path":"/project/state.md"}`),
		fake.Call("notes", `{"command":"create","path":"/project/tone.md","file_text":"# Tone\nPlain."}`),
		fake.Call("write_file", `{"path":"drafts/draft.md","content":"The draft"}`),
		fake.Call("write_file", `{"path":".ringil/cards/mine.md","content":"# Mine"}`),
		fake.Reply("on it"),
	}
	appAPI(t, "models: [openai:m]\n", steps, func(h *harness, srv *serve.Server, call appCall) {
		p := newProject(t, call, `{"name":"report","brief":"The monthly report"}`)
		if _, err := project.WriteDraft(p.Folder, p.Name, project.Draft{Pages: []project.DraftFile{{Name: "state", Text: "# State\nNew."}}}, p.Made, time.Now()); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p.Folder, "theirs.md"), []byte("another chat's, half done"), 0o600); err != nil {
			t.Fatal(err)
		}
		runOn(t, srv, serve.Request{Profile: "default", Conversation: "plan-1", Project: p.ID, Input: agent.UserText("plan it")})
		wantCommitted(t, p.Folder, "Ringil · Ringil", []string{"drafts/draft.md"})
		first := h.script.Requests()[0]
		if got := contextOf(first); !strings.Contains(got, "The monthly report") || !strings.Contains(got, "=== State\n    | # State\n    | New.") || strings.Contains(got, ".ringil") || hasTool(first, "project_board") || hasTool(first, "project_card") {
			t.Fatalf("the run was not told the project, or has tools to keep it: %s", got)
		}
		wantProjectLine(t, first)
		wantNotKeptByTheAgent(t, h, p.Folder)
	})
}

// wantNotKeptByTheAgent: the run's writes to the wiki (notes) and to a
// card (write_file, .ringil not shown to the file tools) in folder were
// refused; its pages are read with the notes.
func wantNotKeptByTheAgent(t *testing.T, h *harness, folder string) {
	t.Helper()
	for _, rel := range []string{".ringil/wiki/tone.md", ".ringil/cards/mine.md"} {
		if _, err := os.Stat(filepath.Join(folder, filepath.FromSlash(rel))); !os.IsNotExist(err) {
			t.Fatalf("the agent wrote %s: %v", rel, err)
		}
	}
	if got := strings.Join(toolResults(h), "\n"); !strings.Contains(got, "/project is read-only") || !strings.Contains(got, "New.") {
		t.Fatalf("the writes were not refused: %s", got)
	}
}

// A project whose folder went (renamed, a drive away) still opens, with
// no cards, and a run on it works without making the folder again: its
// notes are the start folder's, Ringil's own, as a project's without one.
func TestProjectFolderGone(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", []fake.Step{fake.Reply("ok")}, func(h *harness, srv *serve.Server, call appCall) {
		p := newProject(t, call, `{"name":"gone","brief":"b"}`)
		root := t.TempDir()
		h.c.project = p.ID
		wiki := h.c.projectScope(root, "/start")
		if err := os.Rename(p.Folder, p.Folder+"-moved"); err != nil {
			t.Fatal(err)
		}
		own := h.c.projectScope(root, "/start")
		h.c.project = ""
		wantScopes(t, wiki, own, p.Folder, filepath.Join(root, projectsDir, projectKey("/start"), "notes"))
		var got ProjectOut
		if err := json.Unmarshal([]byte(must(t, call, "GET", "/v1/projects/"+p.ID, "", http.StatusOK)), &got); err != nil || len(got.Cards) != 0 {
			t.Fatalf("%v %+v", err, got)
		}
		runOn(t, srv, serve.Request{Profile: "default", Conversation: "c-1", Project: p.ID, Input: agent.UserText("go")})
		if _, err := os.Stat(p.Folder); !os.IsNotExist(err) {
			t.Fatalf("the folder made again: %v", err)
		}
	})
}

// wantScopes: the notes of a project with its folder are its wiki, the
// person's, read only (Ringil keeps it); without it, those of the start
// folder (own), Ringil's.
func wantScopes(t *testing.T, wiki, own notes.Scope, folder, ownDir string) {
	t.Helper()
	wantWikiScope(t, wiki, folder)
	if own.Dir != ownDir || own.Shared || own.Index != "" || own.ReadOnly {
		t.Fatalf("the notes of the start folder: %+v", own)
	}
}

// wantWikiScope: wiki is folder's wiki, read only.
func wantWikiScope(t *testing.T, wiki notes.Scope, folder string) {
	t.Helper()
	if wiki.Dir != filepath.Join(folder, ".ringil", "wiki") || !wiki.Shared || wiki.Index != "index.md" || !wiki.NoIndex || !wiki.ReadOnly {
		t.Fatalf("the wiki's scope (read only: Ringil keeps it): %+v", wiki)
	}
}

// The next run on a project is told what changed since the last ended:
// the person's commit, the files not committed, a document's changed
// lines; code by folder only. Nothing changed, nothing told.
func TestChangesSinceLastRun(t *testing.T) {
	steps := []fake.Step{fake.Reply("one"), fake.Reply("two"), fake.Reply("three")}
	appAPI(t, "models: [openai:m]\n", steps, func(h *harness, srv *serve.Server, call appCall) {
		p := newProject(t, call, `{"name":"report","brief":"b"}`)
		writeTexts(t, p.Folder, map[string]string{"AGENTS.md": "Tone: plain.\n"})
		if err := commitProject(t.Context(), p.Folder, "Project created"); err != nil { // as the wiki's job does
			t.Fatal(err)
		}
		runOn(t, srv, serve.Request{Profile: "default", Conversation: "c-1", Project: p.ID, Input: agent.UserText("go")})
		writeTexts(t, p.Folder, map[string]string{"AGENTS.md": "Tone: warm.\n", "src/a.go": "package a\n", "src/b.go": "package b\n"})
		if _, err := gitrepo.Commit(t.Context(), p.Folder, gitrepo.Signature{Name: "Utente", Email: "user@localhost"}, []string{"AGENTS.md", "src"}, func([]gitrepo.Change) string { return "My tone" }); err != nil {
			t.Fatal(err)
		}
		writeTexts(t, p.Folder, map[string]string{"notes.txt": "draft"})
		runOn(t, srv, serve.Request{Profile: "default", Conversation: "c-2", Project: p.ID, Input: agent.UserText("go on")})
		got := contextOf(h.script.Requests()[1])
		for _, want := range []string{"<changes>", "Utente: My tone (3 files)", "Found not saved", "- A notes.txt", "    | -Tone: plain.\n    | +Tone: warm.", "=== AGENTS.md", "    | +draft"} {
			if !strings.Contains(got, want) {
				t.Fatalf("%q not in %s", want, got)
			}
		}
		if strings.Contains(got, "package a") {
			t.Fatalf("code shown: %s", got)
		}
		runOn(t, srv, serve.Request{Profile: "default", Conversation: "c-3", Project: p.ID, Input: agent.UserText("again")})
		if got := contextOf(h.script.Requests()[2]); strings.Contains(got, "<changes>") {
			t.Fatalf("told again, or what did not change: %s", got)
		}
	})
}

// In the person's own repository Ringil commits nothing: its run is told
// their work in progress by name only, and what they commit is told once.
// The run started from a commit: one made while it worked is told next.
func TestChangesInTheirRepo(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", []fake.Step{fake.Reply("one"), fake.Reply("two")}, func(h *harness, srv *serve.Server, call appCall) {
		folder := t.TempDir()
		writeTexts(t, folder, map[string]string{"README.md": "mine\n"})
		theirCommit(t, folder, "README.md")
		body, _ := json.Marshal(map[string]string{"name": "Theirs", "folder": folder})
		p := newProject(t, call, string(body))
		head, _ := gitrepo.Head(folder)
		writeTexts(t, folder, map[string]string{"draft.md": "secret plan\n"})
		runOn(t, srv, serve.Request{Profile: "default", Conversation: "c-1", Project: p.ID, Input: agent.UserText("go")})
		got := contextOf(h.script.Requests()[0])
		if !strings.Contains(got, "Not committed yet") || !strings.Contains(got, "- A draft.md") || strings.Contains(got, "secret plan") {
			t.Fatalf("%s", got)
		}
		if now, _ := gitrepo.Head(folder); now != head {
			t.Fatal("Ringil committed in their repository")
		}
		writeTexts(t, folder, map[string]string{"plan.md": "the plan\n"})
		theirCommit(t, folder, "plan.md")
		runOn(t, srv, serve.Request{Profile: "default", Conversation: "c-2", Project: p.ID, Input: agent.UserText("go")})
		if got := contextOf(h.script.Requests()[1]); !strings.Contains(got, "Person: theirs") || !strings.Contains(got, "+the plan") || !strings.Contains(got, "- A draft.md") {
			t.Fatalf("their commit, and their work in progress, not told: %s", got)
		}
	})
}

// theirCommit commits paths in folder as the person, their repository
// made if it is not one.
func theirCommit(t *testing.T, folder string, paths ...string) {
	t.Helper()
	repo, err := git.PlainOpen(folder)
	if err != nil {
		if repo, err = git.PlainInit(folder, false); err != nil {
			t.Fatal(err)
		}
	}
	wt, err := repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		if _, err := wt.Add(p); err != nil {
			t.Fatal(err)
		}
	}
	sig := &object.Signature{Name: "Person", Email: "p@localhost", When: time.Now()}
	if _, err := wt.Commit("theirs", &git.CommitOptions{Author: sig}); err != nil {
		t.Fatal(err)
	}
}

// A run's next is told the changes since the run's own commit, but since
// its start when another hand committed in between; the run's own on the
// commit Ringil's keeping made meanwhile (seen) is its own too, and with
// nothing committed seen moved meanwhile stays.
func TestSeenAfter(t *testing.T) {
	folder := t.TempDir()
	writeTexts(t, folder, map[string]string{"a.md": "a"})
	theirCommit(t, folder, "a.md")
	w := newProjectWork(folder)
	w.startHead, _ = gitrepo.Head(folder)
	w.seenFrom = w.startHead
	own := ownCommit(t, folder, "own")
	if w.seenAfter(own, w.startHead) != own.Hash {
		t.Fatal("nothing between: its own commit")
	}
	if w.seenAfter(gitrepo.Committed{}, w.startHead) != w.startHead {
		t.Fatal("nothing committed: the start")
	}
	if w.seenAfter(gitrepo.Committed{}, own.Hash) != own.Hash {
		t.Fatal("nothing committed, seen moved by Ringil's keeping: moved back")
	}
	if next := ownCommit(t, folder, "own after Ringil's"); w.seenAfter(next, own.Hash) != next.Hash {
		t.Fatal("on Ringil's keeping: not its own")
	}
	w.startHead, _ = gitrepo.Head(folder)
	writeTexts(t, folder, map[string]string{"b.md": "b"})
	theirCommit(t, folder, "b.md")
	if w.seenAfter(ownCommit(t, folder, "own again"), w.startHead) != w.startHead {
		t.Fatal("a commit between: the start")
	}
}

// ownCommit commits own.md with text by Ringil.
func ownCommit(t *testing.T, folder, text string) gitrepo.Committed {
	t.Helper()
	writeTexts(t, folder, map[string]string{"own.md": text})
	own, err := gitrepo.Commit(context.Background(), folder, ringilSignature, []string{"own.md"}, commitMessage)
	if err != nil {
		t.Fatal(err)
	}
	return own
}

func writeTexts(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// wantCommitted: the last commit in folder is author's, of files only.
func wantCommitted(t *testing.T, folder, author string, files []string) {
	t.Helper()
	repo, err := git.PlainOpen(folder)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := repo.Head()
	if err != nil {
		t.Fatal(err)
	}
	c, err := repo.CommitObject(ref.Hash())
	if err != nil || c.Author.Name != author {
		t.Fatalf("%v %+v", err, c)
	}
	stats, err := c.Stats()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range stats {
		got = append(got, s.Name)
	}
	if strings.Join(got, ",") != strings.Join(files, ",") {
		t.Fatalf("committed %v, want %v", got, files)
	}
}

// wantProjectLine: req's system says what the run knows goes before the
// folder's files, never said out of date (prova 6).
func wantProjectLine(t *testing.T, req *agent.Request) {
	t.Helper()
	for _, want := range []string{projectWorkLine, "before what any file in the folder says", "nor a file out of date (unless the person asks)"} {
		if !strings.Contains(req.System, want) {
			t.Fatalf("%q not in the run's system", want)
		}
	}
}

// contextOf is the host's context blocks of a request's last user message.
func contextOf(req *agent.Request) string {
	var b strings.Builder
	for _, m := range req.Messages {
		for _, part := range m.Parts {
			if part.Type == agent.PartContext {
				b.WriteString(part.Text)
			}
		}
	}
	return b.String()
}

func hasTool(req *agent.Request, name string) bool {
	for _, s := range req.Tools {
		if s.Name == name {
			return true
		}
	}
	return false
}

// An archived project takes no run, nor does a project that is not there.
func TestProjectsRefuse(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", []fake.Step{fake.Reply("x")}, func(_ *harness, srv *serve.Server, call appCall) {
		p := newProject(t, call, `{"name":"old"}`)
		must(t, call, "PATCH", "/v1/projects/"+p.ID, `{"archived":true}`, http.StatusOK)
		for _, id := range []string{p.ID, "not-there"} { // refused at once, as a bad request
			must(t, call, "POST", "/v1/runs", `{"profile":"default","project":"`+id+`","input":"x"}`, http.StatusBadRequest)
			if _, err := srv.StartFrom(serve.Request{Profile: "default", Project: id, Input: agent.UserText("x")}); err == nil {
				t.Fatalf("a run on %s started", id)
			}
		}
		must(t, call, "PATCH", "/v1/conversations/c1", `{"project":"not-there"}`, http.StatusBadRequest)
	})
}

// An agent makes a project of the conversation: it has a folder of its
// own, the conversation moves into it; the tool is not in a run already
// on a project.
func TestStartProjectFromAChat(t *testing.T) {
	steps := []fake.Step{
		fake.Call("start_project", `{"name":"Q1 plan","brief":"Plan Q1"}`),
		fake.Reply("made it"),
		fake.Reply("on the project"),
	}
	appAPI(t, "models: [openai:m]\n", steps, func(h *harness, srv *serve.Server, call appCall) {
		runOn(t, srv, serve.Request{Profile: "default", Conversation: "chat-1", Input: agent.UserText("this is getting big")})
		var list []project.Project
		if err := json.Unmarshal([]byte(must(t, call, "GET", "/v1/projects", "", http.StatusOK)), &list); err != nil || len(list) != 1 || !isDir(list[0].Folder) {
			t.Fatalf("%v %+v", err, list)
		}
		id := list[0].ID
		if out := must(t, call, "GET", "/v1/conversations?project="+id, "", http.StatusOK); !strings.Contains(out, `"id":"chat-1"`) {
			t.Fatalf("the conversation was not moved: %s", out)
		}
		runOn(t, srv, serve.Request{Profile: "default", Conversation: "chat-1", Project: id, Input: agent.UserText("go on")})
		if !hasTool(h.script.Requests()[0], "start_project") || hasTool(h.script.Requests()[2], "start_project") {
			t.Fatal("start_project offered where it should not, or not where it should")
		}
	})
}

// runOn runs r on srv to its end.
func runOn(t *testing.T, srv *serve.Server, r serve.Request) {
	t.Helper()
	snap, err := srv.StartFrom(r)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := srv.Wait(t.Context(), snap.ID); err != nil {
		t.Fatal(err)
	}
}

// wantFate: deleting project id does fate to its folder, the server says.
func wantFate(t *testing.T, call appCall, id, fate string) {
	t.Helper()
	if out := must(t, call, "GET", "/v1/projects/"+id+"/removal", "", http.StatusOK); !strings.Contains(out, `"`+fate+`"`) {
		t.Fatalf("the folder's fate: %s, want %s", out, fate)
	}
}

// Removing a project only (keep=true) leaves its folder and what is in it
// (10/12: a folder of the person's own).
func TestRemoveProjectKeepsTheFolder(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", nil, func(h *harness, _ *serve.Server, call appCall) {
		p := newProject(t, call, `{"name":"Menu"}`)
		file := filepath.Join(p.Folder, "a.txt")
		if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		h.c.trash = func(string) error { t.Fatal("the trash was called"); return nil }
		must(t, call, "DELETE", "/v1/projects/"+p.ID+"?keep=true", "", http.StatusNoContent)
		must(t, call, "GET", "/v1/projects/"+p.ID, "", http.StatusNotFound)
		if _, err := os.Stat(file); err != nil {
			t.Fatalf("the file of a project removed: %v", err)
		}
	})
}

// Deleting a project deletes its folder; a folder another project works
// in or links, or the working folder, stays.
func TestDeleteProjectFolder(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", nil, func(h *harness, _ *serve.Server, call appCall) {
		p := newProject(t, call, `{"name":"Menu"}`)
		if err := os.WriteFile(filepath.Join(p.Folder, "a.txt"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		wantFate(t, call, p.ID, "goes")
		must(t, call, "DELETE", "/v1/projects/"+p.ID, "", http.StatusNoContent)
		if _, err := os.Stat(p.Folder); !os.IsNotExist(err) {
			t.Fatalf("the folder of a deleted project is there: %v", err)
		}
		// a disk without a trash: asked again, then for good
		kept := newProject(t, call, `{"name":"Kept"}`)
		h.c.trash = func(string) error { return goerrors.New(trash.ErrNoTrash, "this disk has no trash") }
		if out := must(t, call, "DELETE", "/v1/projects/"+kept.ID, "", http.StatusConflict); !strings.Contains(out, string(serve.ErrNoTrash)) || !isDir(kept.Folder) {
			t.Fatalf("a folder the trash refused: %s", out)
		}
		must(t, call, "GET", "/v1/projects/"+kept.ID, "", http.StatusOK)
		must(t, call, "DELETE", "/v1/projects/"+kept.ID+"?forever=true", "", http.StatusNoContent)
		if isDir(kept.Folder) {
			t.Fatal("a project deleted for good kept its folder")
		}
		h.c.trash = os.RemoveAll
		shared := t.TempDir()
		body, _ := json.Marshal(map[string]string{"name": "One", "folder": shared})
		one := newProject(t, call, string(body))
		body, _ = json.Marshal(map[string]string{"name": "Two", "folder": shared})
		newProject(t, call, string(body))
		wantFate(t, call, one.ID, "shared")
		must(t, call, "DELETE", "/v1/projects/"+one.ID, "", http.StatusNoContent)
		if !isDir(shared) {
			t.Fatal("a folder another project works in was deleted")
		}
		linked := t.TempDir()
		body, _ = json.Marshal(map[string]string{"name": "Three", "folder": linked})
		three := newProject(t, call, string(body))
		body, _ = json.Marshal(map[string]any{"name": "Four", "links": []string{linked}})
		newProject(t, call, string(body))
		must(t, call, "DELETE", "/v1/projects/"+three.ID, "", http.StatusNoContent)
		if !isDir(linked) {
			t.Fatal("a folder another project links was deleted")
		}
		work, _ := h.c.cwd()
		body, _ = json.Marshal(map[string]string{"name": "Around", "folder": work})
		around := newProject(t, call, string(body))
		must(t, call, "DELETE", "/v1/projects/"+around.ID, "", http.StatusNoContent)
		if !isDir(work) {
			t.Fatal("the working folder went with a project around it")
		}
	})
}

// 11/12: the owner speaks in the app's chats, never in an agent's task.
func TestOnlyTheOwnersChatIsTheOwner(t *testing.T) {
	s, err := project.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() }) // an open folder is not removed on Windows (CI 11/12)
	p, err := s.Create(project.Project{Name: "Forno"})
	if err != nil {
		t.Fatal(err)
	}
	c := &cli{projects: s, project: p.ID}
	if !strings.Contains(c.projectBlock(true), "belongs to the person in this chat") {
		t.Error("the app's chat not the owner's")
	}
	if b := c.projectBlock(false); strings.Contains(b, "in this chat:") || !strings.Contains(b, "not from the person the project belongs to") {
		t.Error("an agent's task told it is the owner's word")
	}
	c.inTrigger = true
	if strings.Contains(c.projectBlock(true), "in this chat:") {
		t.Error("a trigger's run told it is the owner's")
	}
}

func TestAProjectsRunMakesFiles(t *testing.T) {
	c := &cli{project: "forno", projectWork: &projectWork{}}
	if !strings.Contains(c.projectSystem(basePrompt), "goes before the rules above") {
		t.Error("a project's run not told its work is files")
	}
	// none, or one whose folder it is not in (none, not usable)
	if (&cli{}).projectSystem(basePrompt) != basePrompt || (&cli{project: "forno"}).projectSystem(basePrompt) != basePrompt {
		t.Error("a run not in a project's folder told its work is files there")
	}
}

// 11/12: every run delivers finished work, in a project or not.
func TestEveryRunDeliversFinishedWork(t *testing.T) {
	for _, want := range []string{"is finished, ready to use as it is", "copied in beside it", "no placeholder", "never stood in for", "a folder of its own"} {
		if !strings.Contains(basePrompt, want) {
			t.Errorf("%q not in the base prompt", want)
		}
	}
}

// 11/12: "ai clienti diamo del Lei" made the agent call its user Lei.
func TestTheUserIsTalkedToAsTheyTalk(t *testing.T) {
	if !strings.Contains(basePrompt, "Talk with the user as they talk with you") || !strings.Contains(basePrompt, "is that text's only") {
		t.Error("the form of a text for others not kept from the chat")
	}
}

// A workspace is a folder of the person's own the chat works in (14/12):
// opened twice it is the same one, listed apart from the projects; a run
// on it works in the folder, told so, with no history, wiki or start_work
// of Ringil's; deleting it leaves the folder.
func TestWorkspaces(t *testing.T) {
	steps := []fake.Step{fake.Call("write_file", `{"path":"notes.md","content":"hi"}`), fake.Reply("done"), fake.Reply("gone")}
	appAPI(t, "models: [openai:m]\n", steps, func(h *harness, srv *serve.Server, call appCall) {
		folder := filepath.Join(t.TempDir(), "My repo")
		mustMkdir(t, folder)
		body := `{"workspace":true,"folder":` + strconv.Quote(folder) + `}`
		w := newProject(t, call, body)
		if !w.Workspace || w.Name != filepath.Base(filepath.Dir(folder))+" / My repo" || w.Folder != folder || w.Made {
			t.Fatalf("%+v", w)
		}
		if out := must(t, call, "POST", "/v1/projects", body, http.StatusOK); !strings.Contains(out, `"id":"`+w.ID+`"`) {
			t.Fatalf("the same folder opened another workspace: %s", out)
		}
		checkWorkspaceGuards(t, h, call, w.ID, folder)
		checkWorkspaceListing(t, call, w.ID)
		checkWorkspaceRun(t, h, srv, call, w.ID, folder)
		wantFate(t, call, w.ID, "kept")
		h.c.trash = func(string) error { t.Fatal("the trash was called"); return nil }
		must(t, call, "DELETE", "/v1/projects/"+w.ID, "", http.StatusNoContent)
		if _, err := os.Stat(filepath.Join(folder, "notes.md")); err != nil {
			t.Fatalf("a workspace's folder went with it: %v", err)
		}
	})
}

func mustMkdir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
}

func checkWorkspaceGuards(t *testing.T, h *harness, call appCall, id, folder string) {
	t.Helper()
	must(t, call, "POST", "/v1/projects", `{"workspace":true,"folder":`+strconv.Quote(filepath.Join(folder, "none"))+`}`, http.StatusBadRequest)
	must(t, call, "POST", "/v1/projects", `{"workspace":true}`, http.StatusBadRequest)
	// never Ringil's own folders: the chats', one in it, one holding it
	chats, err := h.c.cwd()
	if err != nil {
		t.Fatal(err)
	}
	inside := filepath.Join(chats, "Projects", "Menu")
	mustMkdir(t, inside)
	for _, d := range []string{chats, inside, filepath.Dir(chats)} {
		must(t, call, "POST", "/v1/projects", `{"workspace":true,"folder":`+strconv.Quote(d)+`}`, http.StatusBadRequest)
	}
	// a workspace is its folder: never moved to another, nor given links or sources
	must(t, call, "PATCH", "/v1/projects/"+id, `{"folder":`+strconv.Quote(t.TempDir())+`}`, http.StatusBadRequest)
	must(t, call, "PATCH", "/v1/projects/"+id, `{"name":"Repo"}`, http.StatusOK)
	must(t, call, "PATCH", "/v1/projects/"+id, `{"links":[`+strconv.Quote(t.TempDir())+`]}`, http.StatusBadRequest)
	must(t, call, "PATCH", "/v1/projects/"+id, `{"sources":["a.md"]}`, http.StatusBadRequest)
	// a project's folder is opened as the project (23/12); one in it or
	// around it is refused, saying which it is
	theirs := filepath.Join(t.TempDir(), "Theirs")
	mustMkdir(t, theirs)
	pb, _ := json.Marshal(map[string]string{"name": "Theirs", "folder": theirs})
	p := newProject(t, call, string(pb))
	if out := must(t, call, "POST", "/v1/projects", `{"workspace":true,"folder":`+strconv.Quote(theirs)+`}`, http.StatusOK); !strings.Contains(out, p.ID) {
		t.Errorf("a project's folder opened as %s", out)
	}
	mustMkdir(t, filepath.Join(theirs, "in"))
	for _, d := range []string{filepath.Join(theirs, "in"), filepath.Dir(theirs)} {
		must(t, call, "POST", "/v1/projects", `{"workspace":true,"folder":`+strconv.Quote(d)+`}`, http.StatusConflict)
	}
	must(t, call, "DELETE", "/v1/projects/"+p.ID, "", http.StatusNoContent)
}

func checkWorkspaceListing(t *testing.T, call appCall, id string) {
	t.Helper()
	if out := must(t, call, "GET", "/v1/projects", "", http.StatusOK); out != "[]\n" {
		t.Fatalf("a workspace among the projects: %s", out)
	}
	if out := must(t, call, "GET", "/v1/projects?workspace=true", "", http.StatusOK); !strings.Contains(out, id) {
		t.Fatalf("the workspace not listed: %s", out)
	}
	must(t, call, "POST", "/v1/projects/"+id+"/wiki", "", http.StatusConflict)
}

func checkWorkspaceRun(t *testing.T, h *harness, srv *serve.Server, call appCall, id, folder string) {
	t.Helper()
	runOn(t, srv, serve.Request{Profile: "default", Conversation: "w-1", Project: id, Input: agent.UserText("write it")})
	if _, err := os.Stat(filepath.Join(folder, "notes.md")); err != nil {
		t.Fatalf("not written in the workspace: %v %v", err, toolResults(h))
	}
	for _, gone := range []string{".git", ".ringil"} {
		if _, err := os.Stat(filepath.Join(folder, gone)); !os.IsNotExist(err) {
			t.Fatalf("%s made in the person's folder: %v", gone, err)
		}
	}
	first := h.script.Requests()[0]
	if got := contextOf(first); !strings.Contains(got, "<workspace>") || strings.Contains(got, "<project") || hasTool(first, "start_work") {
		t.Fatalf("the run was not told its workspace, or may start works: %s", got)
	}
	// its folder gone: still no works of Ringil's to start
	gone := filepath.Join(t.TempDir(), "Gone")
	mustMkdir(t, gone)
	g := newProject(t, call, `{"workspace":true,"folder":`+strconv.Quote(gone)+`}`)
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	runOn(t, srv, serve.Request{Profile: "default", Conversation: "w-2", Project: g.ID, Input: agent.UserText("hi")})
	if reqs := h.script.Requests(); hasTool(reqs[len(reqs)-1], "start_work") {
		t.Fatal("a workspace with its folder gone may start works in the chats' folder")
	}
}
