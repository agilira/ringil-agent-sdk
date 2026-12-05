// agentworkers_test.go: the user's agents work for the agent
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

func TestWorkerName(t *testing.T) {
	for in, want := range map[string]string{"writer": "writer", "Sales_Team": "sales-team", "a.b": "", "": "", strings.Repeat("x", 33): ""} {
		if got := workerName(in); got != want {
			t.Errorf("workerName(%q) = %q, want %q", in, got, want)
		}
	}
}

// The main agent hands a task to the user's agent "writer": it works with
// its own instructions and on its own model.
func TestAUsersAgentWorksForTheAgent(t *testing.T) {
	h := newHarness(t, "", fake.Call("writer", `{"task":"write a line"}`), fake.Reply("a line"), fake.Reply("done"))
	writeProfiles(t, h.dir, `{"providers":{"writers":{"base":"http://localhost:2/v1","key_env":"WRITER_KEY"}},"profiles":{"writer":{"description":"writes prose","models":["writers:big-model"],"instructions":"writer.md"},"bash":{"description":"clashes with a tool"}}}`)
	if err := os.WriteFile(filepath.Join(h.dir, "ringil", "writer.md"), []byte("You write prose.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.c.getenv = func(k string) string {
		return map[string]string{"RINGIL_PROVIDER": "openai", "RINGIL_MODEL": "m", "OPENAI_API_KEY": "main", "WRITER_KEY": "wk"}[k]
	}
	if code := h.run("run", "ask the writer"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	reqs := h.script.Requests()
	if len(reqs) != 3 {
		t.Fatalf("requests %d", len(reqs))
	}
	offered(t, reqs[0])
	if sys := reqs[1].System; !strings.Contains(sys, "You are writer") || !strings.HasSuffix(sys, "You write prose.") {
		t.Fatalf("the writer's prompt: %q", sys)
	}
	if h.config.Model != "big-model" || h.key(t) != "wk" {
		t.Fatalf("the writer's model: %+v", h.config)
	}
}

// offered: the agent can hand work to writer.
func offered(t *testing.T, req *agent.Request) {
	t.Helper()
	var tools []string
	for _, s := range req.Tools {
		tools = append(tools, s.Name)
	}
	if !strings.Contains(" "+strings.Join(tools, " ")+" ", " writer ") {
		t.Fatalf("the agent cannot hand work to writer: %v", tools)
	}
}

// A run kept on its own models keeps the user's agents there, and an
// agent that cannot be made is left out, the run goes on (audit 05/12).
func TestAgentsKeepToTheRunsModels(t *testing.T) {
	h := newHarness(t, "", fake.Call("writer", `{"task":"write"}`), fake.Reply("a line"), fake.Reply("done"))
	writeProfiles(t, h.dir, `{"providers":{"home":{"base":"http://localhost:2/v1","key_env":"HOME_KEY"},"cloud":{"base":"http://localhost:3/v1","key_env":"CLOUD_KEY"}},"profiles":{"private":{"models":["home:small"]},"writer":{"models":["cloud:big"]},"broken":{"instructions":"big.md"}},"instructions":"all.md"}`)
	dir := filepath.Join(h.dir, "ringil")
	// each within its bound, together over the 64 KiB of instructions
	for _, f := range []string{"big.md", "all.md"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte(strings.Repeat("x", 40<<10)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h.c.getenv = func(k string) string { return map[string]string{"HOME_KEY": "hk", "CLOUD_KEY": "ck"}[k] }
	if code := h.run("--profile", "private", "run", "ask the writer"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.config.Model != "small" || h.key(t) != "hk" {
		t.Fatalf("the writer left the run's models: %+v", h.config)
	}
	if !strings.Contains(h.err.String()+h.out.String(), "broken") {
		t.Fatalf("the broken agent was not said: %s", h.err)
	}
}
