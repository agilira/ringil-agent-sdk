// appsidebar_test.go: the app's sidebar, one list of places and chats
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/project"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// sideNames reads the sidebar's list as the names it shows: a place's
// name, a chat's id.
func sideNames(t *testing.T, call appCall, query string) string {
	t.Helper()
	var list []SideItem
	if err := json.Unmarshal([]byte(must(t, call, "GET", "/v1/sidebar"+query, "", http.StatusOK)), &list); err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(list))
	for i, it := range list {
		switch {
		case it.Place != nil:
			names[i] = it.Place.Name
		case it.Chat != nil:
			names[i] = it.Chat.ID
		}
	}
	return strings.Join(names, ",")
}

// The sidebar is one list (16/12, Antonio): the projects, the workspaces
// and the chats in neither, the pinned first, then by the last work done
// in them (a project's: its latest chat's); a chat of a project is in
// it, not on the list. Taken off, one is back once worked on again.
// 21/12, Antonio: a chat opened goes up as one worked on, alone or in
// its place (a place and its chats alike), and back on the sidebar if
// taken off before.
func TestAppSidebarChatOpened(t *testing.T) {
	steps := []fake.Step{fake.Reply("a"), fake.Reply("b"), fake.Reply("c")}
	appAPI(t, "models: [openai:m]\n", steps, func(_ *harness, srv *serve.Server, call appCall) {
		a := newProject(t, call, `{"name":"Alfa"}`)
		runOn(t, srv, serve.Request{Profile: "default", Conversation: "in-a", Project: a.ID, Input: agent.UserText("hi")})
		tick()
		runOn(t, srv, serve.Request{Profile: "default", Conversation: "old", Input: agent.UserText("hi")})
		tick()
		runOn(t, srv, serve.Request{Profile: "default", Conversation: "new", Input: agent.UserText("hi")})
		if got := sideNames(t, call, ""); got != "new,old,Alfa" {
			t.Fatalf("the list: %s", got)
		}
		tick()
		must(t, call, "PATCH", "/v1/conversations/old", `{"opened":true}`, http.StatusNoContent)
		if got := sideNames(t, call, ""); got != "old,new,Alfa" {
			t.Fatalf("a chat opened: %s", got)
		}
		tick()
		must(t, call, "PATCH", "/v1/conversations/in-a", `{"opened":true}`, http.StatusNoContent)
		if got := sideNames(t, call, ""); got != "Alfa,old,new" {
			t.Fatalf("a chat in a place opened: %s", got)
		}
		must(t, call, "PATCH", "/v1/conversations/new", `{"hidden":true}`, http.StatusNoContent)
		tick()
		must(t, call, "PATCH", "/v1/conversations/new", `{"opened":true}`, http.StatusNoContent)
		if got := sideNames(t, call, ""); got != "new,Alfa,old" {
			t.Fatalf("taken off, then opened: %s", got)
		}
	})
}

// Regression: opening an archived chat in a place must not lift the place
// above newer loose chats or resurrect a hidden place.
func TestAppSidebarArchivedChatOpenedDoesNotLiftPlace(t *testing.T) {
	steps := []fake.Step{fake.Reply("a"), fake.Reply("b")}
	appAPI(t, "models: [openai:m]\n", steps, func(_ *harness, srv *serve.Server, call appCall) {
		a := newProject(t, call, `{"name":"Alfa"}`)
		runOn(t, srv, serve.Request{Profile: "default", Conversation: "in-a", Project: a.ID, Input: agent.UserText("hi")})
		tick()
		runOn(t, srv, serve.Request{Profile: "default", Conversation: "loose", Input: agent.UserText("hi")})
		must(t, call, "PATCH", "/v1/conversations/in-a", `{"archived":true}`, http.StatusNoContent)
		tick()
		must(t, call, "PATCH", "/v1/conversations/in-a", `{"opened":true}`, http.StatusNoContent)
		if got := sideNames(t, call, ""); got != "loose,Alfa" {
			t.Fatalf("archived chat opened lifted its place: %s", got)
		}
		must(t, call, "PATCH", "/v1/projects/"+a.ID, `{"hidden":true}`, http.StatusOK)
		tick()
		must(t, call, "PATCH", "/v1/conversations/in-a", `{"opened":true}`, http.StatusNoContent)
		if got := sideNames(t, call, ""); got != "loose" {
			t.Fatalf("archived chat opened resurrected a hidden place: %s", got)
		}
	})
}

func TestAppSidebar(t *testing.T) {
	steps := []fake.Step{fake.Reply("a"), fake.Reply("b"), fake.Reply("c")}
	appAPI(t, "models: [openai:m]\n", steps, func(_ *harness, srv *serve.Server, call appCall) {
		a := newProject(t, call, `{"name":"Alfa"}`)
		tick()
		b := newProject(t, call, `{"name":"Beta"}`)
		tick()
		body, _ := json.Marshal(map[string]any{"workspace": true, "folder": t.TempDir(), "name": "Work"})
		newProject(t, call, string(body))
		tick()
		runOn(t, srv, serve.Request{Profile: "default", Conversation: "loose", Input: agent.UserText("hi")})
		tick()
		runOn(t, srv, serve.Request{Profile: "default", Conversation: "in-a", Project: a.ID, Input: agent.UserText("hi")})
		if got := sideNames(t, call, ""); got != "Alfa,loose,Work,Beta" {
			t.Fatalf("the list: %s", got)
		}
		if got := sideNames(t, call, "?limit=2"); got != "Alfa,loose" {
			t.Fatalf("a page: %s", got)
		}
		must(t, call, "PATCH", "/v1/projects/"+b.ID, `{"pinned":true}`, http.StatusOK)
		must(t, call, "PATCH", "/v1/projects/"+a.ID, `{"hidden":true}`, http.StatusOK)
		must(t, call, "PATCH", "/v1/conversations/loose", `{"hidden":true}`, http.StatusNoContent)
		if got := sideNames(t, call, ""); got != "Beta,Work" {
			t.Fatalf("taken off: %s", got)
		}
		tick()
		runOn(t, srv, serve.Request{Profile: "default", Conversation: "in-a", Project: a.ID, Input: agent.UserText("again")})
		if got := sideNames(t, call, ""); got != "Beta,Alfa,Work" {
			t.Fatalf("worked on again: %s", got)
		}
		must(t, call, "PATCH", "/v1/conversations/loose", `{"hidden":false}`, http.StatusNoContent)
		if got := sideNames(t, call, ""); got != "Beta,Alfa,loose,Work" {
			t.Fatalf("put back: %s", got)
		}
		must(t, call, "GET", "/v1/sidebar?limit=0", "", http.StatusBadRequest)
		// a chat of a project deleted is in none: on the list, not lost
		must(t, call, "DELETE", "/v1/projects/"+a.ID, "", http.StatusNoContent)
		if got := sideNames(t, call, ""); got != "Beta,in-a,loose,Work" {
			t.Fatalf("its project deleted: %s", got)
		}
	})
}

// tick lets the clock move on: the times the list is sorted by differ.
func tick() { time.Sleep(15 * time.Millisecond) }

// A place opened (a new session started in it, 16/12, Antonio: chosen,
// it goes up) is first among the unpinned, taken off or not; opening is
// no change of it (its updated stays).
func TestAppSidebarOpened(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", nil, func(_ *harness, _ *serve.Server, call appCall) {
		a := newProject(t, call, `{"name":"Alfa"}`)
		tick()
		newProject(t, call, `{"name":"Beta"}`)
		tick()
		body, _ := json.Marshal(map[string]any{"workspace": true, "folder": t.TempDir(), "name": "Work"})
		newProject(t, call, string(body))
		tick()
		must(t, call, "PATCH", "/v1/projects/"+a.ID, `{"hidden":true}`, http.StatusOK)
		if got := sideNames(t, call, ""); got != "Work,Beta" {
			t.Fatalf("the list: %s", got)
		}
		tick()
		var opened project.Project
		out := must(t, call, "PATCH", "/v1/projects/"+a.ID, `{"opened":true}`, http.StatusOK)
		if err := json.Unmarshal([]byte(out), &opened); err != nil || opened.Opened.IsZero() || !opened.Updated.Equal(a.Updated) {
			t.Fatalf("opened: %s %v", out, err)
		}
		if got := sideNames(t, call, ""); got != "Alfa,Work,Beta" {
			t.Fatalf("opened: %s", got)
		}
	})
}
