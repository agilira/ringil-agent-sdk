// memoryplace_test.go: what is remembered in a project stays there
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// 28/12: "remember we close on Mondays", said in a bakery's project, came
// up in every chat. A project's fact is recalled there alone, one about
// the person everywhere; removed, the project takes its facts along.
func TestAProjectsMemoryStaysThere(t *testing.T) {
	steps := []fake.Step{
		fake.Call("remember", `{"about":"work","content":"Closed on Mondays"}`),
		fake.Call("remember", `{"about":"person","content":"Eats no gluten"}`),
		fake.Reply("ok"), fake.Reply("in"), fake.Reply("out"),
	}
	appAPI(t, "models: [openai:m]\n", steps, func(h *harness, srv *serve.Server, call appCall) {
		folder := filepath.Join(t.TempDir(), "Bakery")
		mustMkdir(t, folder)
		p := newProject(t, call, `{"workspace":true,"folder":`+strconv.Quote(folder)+`}`)
		ask := func(conversation, project string) string {
			runOn(t, srv, serve.Request{Profile: "default", Conversation: conversation, Project: project, Input: agent.UserText("closed Mondays?")})
			reqs := h.script.Requests()
			return contextOf(reqs[len(reqs)-1])
		}
		ask("m-1", p.ID)
		if got := ask("m-2", p.ID); !strings.Contains(got, "Closed on Mondays") || !strings.Contains(got, "no gluten") {
			t.Fatalf("not recalled in its project: %s", got)
		}
		checkMemoryFiles(t, h, true)
		if got := ask("m-3", ""); strings.Contains(got, "Closed on Mondays") || !strings.Contains(got, "no gluten") {
			t.Fatalf("outside its project: %s", got)
		}
		checkMemoryFiles(t, h, false)
		if out := must(t, call, "GET", "/v1/memories", "", http.StatusOK); !strings.Contains(out, `"project_name":`+strconv.Quote(p.Name)) || !strings.Contains(out, `"always":true`) {
			t.Fatalf("the list does not say whose: %s", out)
		}
		must(t, call, "DELETE", "/v1/projects/"+p.ID, "", http.StatusNoContent)
		if out := must(t, call, "GET", "/v1/memories", "", http.StatusOK); strings.Contains(out, "Mondays") || !strings.Contains(out, "gluten") {
			t.Fatalf("the project removed: %s", out)
		}
	})
}

// checkMemoryFiles: in a project the last run was not told to write
// details in the memory's files, which every chat reads (audit 28/12).
func checkMemoryFiles(t *testing.T, h *harness, inProject bool) {
	t.Helper()
	reqs := h.script.Requests()
	for _, s := range reqs[len(reqs)-1].Tools {
		if s.Name == "remember" && strings.Contains(s.Description, "/memory/") == inProject {
			t.Errorf("in a project %v: %s", inProject, s.Description)
		}
	}
}
