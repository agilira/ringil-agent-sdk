// appprojects_test.go: projects through the app's API and in the runs
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	goerrors "github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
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

// A run on a project is told its brief, its wiki's index and its board,
// has its tools, and keeps what it does in the folder: a card, its
// session's section, a page of the wiki (the notes' scope project).
func TestRunOnAProject(t *testing.T) {
	steps := []fake.Step{
		fake.Call("project_card", `{"action":"add","title":"Write the draft","text":"done when sent"}`),
		fake.Call("project_card", `{"action":"session","card":"write-the-draft","text":"Outline written."}`),
		fake.Call("notes", `{"command":"create","path":"/project/tone.md","file_text":"# Tone\nPlain."}`),
		fake.Reply("on it"),
	}
	appAPI(t, "models: [openai:m]\n", steps, func(h *harness, srv *serve.Server, call appCall) {
		p := newProject(t, call, `{"name":"report","brief":"The monthly report"}`)
		if _, err := project.WriteDraft(p.Folder, p.Name, project.Draft{Pages: []project.DraftFile{{Name: "state", Text: "# State\nNew."}}}, time.Now()); err != nil {
			t.Fatal(err)
		}
		runOn(t, srv, serve.Request{Profile: "default", Conversation: "plan-1", Project: p.ID, Input: agent.UserText("plan it")})
		first := h.script.Requests()[0]
		if got := contextOf(first); !strings.Contains(got, "The monthly report") || !strings.Contains(got, "[State](state.md)") || !hasTool(first, "project_board") || hasTool(first, "project_log") {
			t.Fatalf("the run was not told the project, or has not its tools: %s", got)
		}
		wantKeptInTheFolder(t, p.Folder)
	})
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
// person's; without it, those of the start folder (own), Ringil's.
func wantScopes(t *testing.T, wiki, own notes.Scope, folder, ownDir string) {
	t.Helper()
	if wiki.Dir != filepath.Join(folder, ".ringil", "wiki") || !wiki.Shared || wiki.Index != "index.md" || !wiki.NoIndex {
		t.Fatalf("the wiki's scope: %+v", wiki)
	}
	if own.Dir != ownDir || own.Shared || own.Index != "" {
		t.Fatalf("the notes of the start folder: %+v", own)
	}
}

// wantKeptInTheFolder: the run of TestRunOnAProject left its card, its
// section and its page of the wiki in folder.
func wantKeptInTheFolder(t *testing.T, folder string) {
	t.Helper()
	card, err := project.ReadCard(folder, "write-the-draft")
	if err != nil || !strings.Contains(card.Text, "[Ringil](ringil://session/plan-1)\nOutline written.") {
		t.Fatalf("%v %q", err, card.Text)
	}
	if b, err := os.ReadFile(filepath.Join(folder, ".ringil", "wiki", "tone.md")); err != nil || !strings.Contains(string(b), "Plain.") {
		t.Fatalf("the note is not a page of the wiki: %v", err)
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
