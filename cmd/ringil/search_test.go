// search_test.go: the search providers in ringil.yaml, the settings and the tool
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/agilira/orpheus"

	agent "github.com/agilira/ringil-agent-sdk"
)

// search: names known search providers, each once.
func TestSearchConfig(t *testing.T) {
	for list, ok := range map[string]bool{"tavily,brave": true, "": true, "google": false, "exa,exa": false} {
		f := &config{}
		if list != "" {
			f.Search = strings.Split(list, ",")
		}
		if err := f.checkSearch(); (err == nil) != ok {
			t.Errorf("%q: %v", list, err)
		}
	}
}

// 03/12: the settings list the search providers ringil knows, with their
// keys' state, and keep the list in order; one not known is refused.
func TestSearchSettings(t *testing.T) {
	settingsAPI(t, "models: [openai:m]\n", map[string]string{"OPENAI_API_KEY": "k", "TAVILY_API_KEY": "tvly-abcdefghijklmnopqrstuvwxyz"}, func(call func(string, string, string) (int, string), path string) {
		if code, out := call("PUT", "/v1/settings/search", `{"order":["brave","tavily"]}`); code != http.StatusNoContent {
			t.Fatalf("%d %s", code, out)
		}
		fileHas(t, path, "search:", "- brave", "- tavily")
		searchListed(t, call)
		searchRefusals(t, call)
	})
}

// searchListed: the list in order, the four providers, tavily's key set.
func searchListed(t *testing.T, call func(string, string, string) (int, string)) {
	t.Helper()
	code, out := call("GET", "/v1/settings/search", "")
	var got SearchSettings
	if code != http.StatusOK || json.Unmarshal([]byte(out), &got) != nil {
		t.Fatalf("%d %s", code, out)
	}
	if !slices.Equal(got.List, []string{"brave", "tavily"}) || len(got.Natives) != 4 {
		t.Fatalf("%+v", got)
	}
	for _, n := range got.Natives {
		if (n.Name == "tavily") != n.KeySet || (n.Name == "tavily" && n.KeyHint != "tvly••••••••wxyz") {
			t.Errorf("%+v", n)
		}
	}
}

func searchRefusals(t *testing.T, call func(string, string, string) (int, string)) {
	t.Helper()
	if code, _ := call("PUT", "/v1/settings/search", `{"order":["google"]}`); code != http.StatusBadRequest {
		t.Errorf("an unknown provider: %d", code)
	}
	if code, _ := call("POST", "/v1/settings/search/nowhere/verify", ""); code != http.StatusNotFound {
		t.Errorf("verify an unknown one: %d", code)
	}
	if code, out := call("POST", "/v1/settings/search/exa/verify", ""); code != http.StatusBadRequest || !strings.Contains(out, "PROVIDER_KEY_REFUSED") {
		t.Errorf("verify without a key: %d %s", code, out)
	}
}

// web_search is the agent's when a search provider of the list has a key,
// not before; a remote tool of the same name is left out, the run goes on.
func TestSearchTool(t *testing.T) {
	for _, withKey := range []bool{false, true} {
		h := newHarness(t, "")
		vars := map[string]string{"OPENAI_API_KEY": "k"}
		if withKey {
			vars["EXA_API_KEY"] = "exa-key"
		}
		env(h, vars)
		writeConfig(t, h.dir, "models: [openai:m]\nsearch: [tavily, exa]\n")
		loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
			searchToolIs(t, h.c, ctx, withKey)
			return nil
		})
	}
}

func searchToolIs(t *testing.T, c *cli, ctx *orpheus.Context, withKey bool) {
	t.Helper()
	tool, err := c.searchTool(ctx)
	if err != nil || (tool != nil) != withKey || (tool != nil && tool.Spec().Name != "web_search") {
		t.Fatalf("key %v: %v %v", withKey, tool, err)
	}
	remote := agent.NewTool("web_search", "an MCP server's", func(context.Context, struct{}) (string, error) { return "theirs", nil })
	empty, _ := agent.NewRegistry()
	reg, err := c.withRemote(ctx, empty, []agent.Tool{remote})
	if err != nil {
		t.Fatalf("key %v: %v", withKey, err)
	}
	if specs := reg.Specs(); len(specs) != 1 || (specs[0].Description == "an MCP server's") == withKey {
		t.Fatalf("key %v: the web_search kept is the wrong one: %+v", withKey, specs)
	}
}
