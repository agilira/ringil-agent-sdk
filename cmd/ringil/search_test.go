// search_test.go: the search providers in ringil.yaml, the settings and the tool
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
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
	if err := (&config{SearchAlways: []string{"google"}}).checkSearch(); err == nil {
		t.Error("search_always: an unknown provider taken")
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

// searchListed: the list in order, the five providers, tavily's key set.
func searchListed(t *testing.T, call func(string, string, string) (int, string)) {
	t.Helper()
	code, out := call("GET", "/v1/settings/search", "")
	var got SearchSettings
	if code != http.StatusOK || json.Unmarshal([]byte(out), &got) != nil {
		t.Fatalf("%d %s", code, out)
	}
	if !slices.Equal(got.List, []string{"brave", "tavily"}) || len(got.Natives) != 5 {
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

// 03/12: who searches for a model: its own search (Claude, ChatGPT,
// Gemini), and the search providers with a key, in order; neither is a
// red dot in the app.
func TestSearchStatus(t *testing.T) {
	settingsAPI(t, "models: [openai:m]\nsearch: [exa, tavily]\nproviders:\n  - name: gw\n    kind: anthropic\n    base: \"https://gw.example\"\n    key: GW_KEY\n", map[string]string{"OPENAI_API_KEY": "k", "TAVILY_API_KEY": "tvly-abcdefghijklmnopqrstuvwxyz"}, func(call func(string, string, string) (int, string), _ string) {
		tavily := []SearchNamed{{"tavily", "Tavily"}}
		for model, want := range map[string]SearchStatus{
			"anthropic:claude-x":      {Own: true, List: tavily},
			"google:gemini-x":         {Own: true, List: tavily},
			"google:gemini-2.5-flash": {Own: false, List: tavily}, // audit 03/12
			"chatgpt:gpt-x":           {Own: true, List: tavily},
			"openai:m":                {Own: false, List: tavily},
			"ollama:qwen3:8b":         {Own: false, List: tavily},
		} {
			code, out := call("GET", "/v1/settings/search/status?model="+model, "")
			var got SearchStatus
			if code != http.StatusOK || json.Unmarshal([]byte(out), &got) != nil || got.Own != want.Own || !slices.Equal(got.List, want.List) {
				t.Errorf("%s: %d %s", model, code, out)
			}
		}
		if code, _ := call("GET", "/v1/settings/search/status?model=nowhere:x", ""); code != http.StatusBadRequest {
			t.Errorf("an unknown provider: %d", code)
		}
	})
}

// 04/12: a search provider marked always, with a key, searches for every
// model: Claude's own search is off, in the globe and in the agent; the
// mark is kept in ringil.yaml and taken off again.
func TestSearchAlways(t *testing.T) {
	settingsAPI(t, "models: [openai:m]\nsearch: [exa, tavily]\n", map[string]string{"OPENAI_API_KEY": "k", "TAVILY_API_KEY": "tvly-abcdefghijklmnopqrstuvwxyz"}, func(call func(string, string, string) (int, string), path string) {
		ownIs(t, call, true)
		if code, out := call("PUT", "/v1/settings/search/exa", `{"always":true}`); code != http.StatusNoContent {
			t.Fatalf("%d %s", code, out)
		}
		fileHas(t, path, "search_always:", "- exa")
		ownIs(t, call, true) // exa has no key: Claude still searches by itself
		if code, out := call("PUT", "/v1/settings/search/tavily", `{"always":true}`); code != http.StatusNoContent {
			t.Fatalf("%d %s", code, out)
		}
		ownIs(t, call, false)
		alwaysAre(t, call, "exa", "tavily")
		if code, _ := call("PUT", "/v1/settings/search/tavily", `{"always":false}`); code != http.StatusNoContent {
			t.Fatal(code)
		}
		ownIs(t, call, true)
		if code, _ := call("PUT", "/v1/settings/search/google", `{"always":true}`); code != http.StatusNotFound {
			t.Errorf("an unknown provider: %d", code)
		}
	})
}

// alwaysAre: the settings mark always the providers named, no other.
func alwaysAre(t *testing.T, call func(string, string, string) (int, string), names ...string) {
	t.Helper()
	code, out := call("GET", "/v1/settings/search", "")
	var got SearchSettings
	if code != http.StatusOK || json.Unmarshal([]byte(out), &got) != nil {
		t.Fatalf("%d %s", code, out)
	}
	for _, n := range got.Natives {
		if n.Always != slices.Contains(names, n.Name) {
			t.Errorf("%+v", n)
		}
	}
}

func ownIs(t *testing.T, call func(string, string, string) (int, string), want bool) {
	t.Helper()
	code, out := call("GET", "/v1/settings/search/status?model=anthropic:claude-x", "")
	var got SearchStatus
	if code != http.StatusOK || json.Unmarshal([]byte(out), &got) != nil || got.Own != want {
		t.Errorf("own search %v: %d %s", want, code, out)
	}
}

// 04/12: the agent asks the model to search by itself unless a search
// provider of the list, with a key, is marked always.
func TestOwnSearchOn(t *testing.T) {
	for yaml, want := range map[string]bool{
		"search: [tavily]\n":                          true,
		"search: [tavily]\nsearch_always: [tavily]\n": false,
		"search: [tavily]\nsearch_always: [exa]\n":    true, // exa not in the list
		"search: [exa]\nsearch_always: [exa]\n":       true, // exa has no key
	} {
		h := newHarness(t, "")
		env(h, map[string]string{"OPENAI_API_KEY": "k", "TAVILY_API_KEY": "tvly-key"})
		writeConfig(t, h.dir, "models: [openai:m]\n"+yaml)
		loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
			if got := h.c.ownSearchOn(ctx); got != want {
				t.Errorf("%q: %v", yaml, got)
			}
			return nil
		})
	}
}

// audit 04/12: the one ticked always searches first; one taken off the
// list loses its mark; one not in the list cannot be ticked.
func TestSearchAlwaysOrder(t *testing.T) {
	settingsAPI(t, "models: [openai:m]\nsearch: [tavily, exa]\n", map[string]string{"OPENAI_API_KEY": "k", "TAVILY_API_KEY": "tvly-abcdefghijklmnopqrstuvwxyz", "EXA_API_KEY": "exa-key"}, func(call func(string, string, string) (int, string), path string) {
		if code, out := call("PUT", "/v1/settings/search/exa", `{"always":true}`); code != http.StatusNoContent {
			t.Fatalf("%d %s", code, out)
		}
		code, out := call("GET", "/v1/settings/search/status?model=openai:m", "")
		var got SearchStatus
		if code != http.StatusOK || json.Unmarshal([]byte(out), &got) != nil || len(got.List) != 2 || got.List[0].Name != "exa" {
			t.Fatalf("exa ticked, not first: %d %s", code, out)
		}
		if code, _ := call("PUT", "/v1/settings/search/brave", `{"always":true}`); code != http.StatusBadRequest {
			t.Errorf("one not in the list ticked: %d", code)
		}
		if code, _ := call("PUT", "/v1/settings/search", `{"order":["tavily"]}`); code != http.StatusNoContent {
			t.Fatal(code)
		}
		if b, _ := os.ReadFile(path); strings.Contains(string(b), "search_always") {
			t.Errorf("the mark outlived the list:\n%s", b)
		}
	})
}
