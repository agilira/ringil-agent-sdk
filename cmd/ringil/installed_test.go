// installed_test.go: installing from a chat of the app
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/desk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// installRun is a run whose agent installs, once it asks.
func installRun(t *testing.T, call appCall, allow string) string {
	t.Helper()
	run := startIn(t, call, "c-install")
	sn := settled(t, call, run)
	if len(sn.Pending) != 1 || sn.Pending[0].Tool != addServerTool || sn.Pending[0].Rule != "" {
		t.Fatalf("not asked: %+v", sn.Pending)
	}
	answer(t, call, run, sn.Pending[0].ID, `{"allow":`+allow+`}`)
	settled(t, call, run)
	return run
}

// With one OK, even where nothing else asks, the server's tools are this
// chat's and the next ones', with no restart.
func TestAnInstalledServerServesEveryChat(t *testing.T) {
	add, _ := json.Marshal(map[string]string{"name": "dw", "url": fakeMCP(t) + "/mcp"})
	steps := []fake.Step{fake.Call(addServerTool, string(add)), fake.Reply("done")}
	appAPIFlags(t, []string{"--no-approvals"}, "models: [openai:m]\n", steps, func(h *harness, _ *serve.Server, call appCall) {
		installRun(t, call, "true")
		tools, err := h.c.forRun().remoteTools(nil)
		if err != nil || len(tools) != 2 {
			t.Fatalf("the next chat has %d tools, %v", len(tools), err)
		}
		eventuallySaved(t, h, "dw")
		if why := h.c.restartNeeded(); why != "" {
			t.Fatalf("a restart for %s", why)
		}
		if why := restartFor(h.c.added.startedWith(h.c.settings.started), h.c.conf()); why != "" {
			t.Fatalf("applyConfig would ask for restart: %s", why)
		}
		// Deleting from settings drops the added server and its tools.
		must(t, call, "DELETE", "/v1/settings/mcp_servers/dw", "", http.StatusNoContent)
		if got := h.c.added.all(); len(got) != 0 {
			t.Fatalf("deleted server left %d tools", len(got))
		}
	})
}

func TestAddedServersReserveRejectsConcurrentDuplicate(t *testing.T) {
	a := &addedServers{}
	release, ok, closed := a.reserve("dw")
	if !ok || closed {
		t.Fatalf("first reserve failed: ok=%v closed=%v", ok, closed)
	}
	if !a.has("dw") {
		t.Fatal("reserved server not reported by has")
	}
	if _, ok2, _ := a.reserve("dw"); ok2 {
		t.Fatal("concurrent duplicate reserve succeeded")
	}
	release()
	if a.has("dw") {
		t.Fatal("released reserve still reported by has")
	}
}

func eventuallySaved(t *testing.T, h *harness, name string) {
	t.Helper()
	if err := h.c.settings.settle(settleWait); err != nil {
		t.Fatal(err)
	}
	if _, there := h.c.conf().MCPServers[name]; !there {
		t.Fatal("not saved")
	}
}

// Cancel installs nothing; nor does a server that does not start, which
// can be tried again by its name.
func TestAServerNotInstalledLeavesNothing(t *testing.T) {
	url := fakeMCP(t) + "/mcp"
	for name, tc := range map[string]struct{ url, allow string }{"cancelled": {url, "false"}, "not starting": {"http://127.0.0.1:1/mcp", "true"}} {
		t.Run(name, func(t *testing.T) {
			add, _ := json.Marshal(map[string]string{"name": "dw", "url": tc.url})
			appAPI(t, "models: [openai:m]\n", []fake.Step{fake.Call(addServerTool, string(add)), fake.Reply("ok")}, func(h *harness, _ *serve.Server, call appCall) {
				run := installRun(t, call, tc.allow)
				if len(h.c.added.all()) != 0 || strings.Contains(readText(t, h.c.settings.path), "dw") {
					t.Fatal("something was left")
				}
				if out := must(t, call, "GET", "/v1/runs/"+run, "", http.StatusOK); strings.Contains(out, "ringil.yaml") {
					t.Fatalf("the person is told of a file they do not have: %s", out)
				}
			})
		})
	}
}

// 22/12, seen in the app: a call without its link asked "Install ?".
func TestACallThatWouldFailIsNotAsked(t *testing.T) {
	for tool, input := range map[string]string{
		installSkillTool: `{"query":"install skill"}`,
		addServerTool:    `{"name":"old","command":["x"]}`,
	} {
		t.Run(tool, func(t *testing.T) {
			appAPI(t, "models: [openai:m]\nmcp_servers:\n  old:\n    command: srv\n    disabled: true\n", []fake.Step{fake.Call(tool, input), fake.Reply("ok")}, func(_ *harness, _ *serve.Server, call appCall) {
				if sn := settled(t, call, startIn(t, call, "c-install")); len(sn.Pending) != 0 {
					t.Fatalf("asked %+v", sn.Pending)
				}
			})
		})
	}
}

func TestOnlyAnHTTPSSignInPageOpens(t *testing.T) {
	for _, bad := range []string{
		"",
		"file:///etc/passwd",
		"javascript:alert(1)",
		"http://example.com/",
		"https://",
		"-a",
		"https://github.com@evil.com/auth",
		"https://example.com/?a=\" b",
		"https://127.0.0.1/admin",
		"https://[::1]/admin",
		"https://localhost/admin",
		"https://10.0.0.1/admin",
		"https://169.254.169.254/latest",
	} {
		if desk.OpenSignIn(bad) == nil {
			t.Errorf("%q opened", bad)
		}
	}
}

// Another agent's run waits in its chat, not among the automations.
func TestAnA2ARunIsNoAutomation(t *testing.T) {
	if automated(serve.RunNotice{Source: serve.SourceA2A}) || automated(serve.RunNotice{}) || !automated(serve.RunNotice{Source: "daily"}) {
		t.Fatal("an A2A run is told as an automation's")
	}
}
