// live_test.go: a skill's script against the real internet
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build live

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/egress"
	"github.com/agilira/ringil-agent-sdk/sandbox"
	"github.com/agilira/ringil-agent-sdk/skills"
)

// TestLiveSkillOverHTTPS: ringil's own Python, downloaded as for a user,
// finds in the sandbox the system's certificate authorities.
func TestLiveSkillOverHTTPS(t *testing.T) {
	box, err := sandbox.New()
	if err != nil {
		t.Fatal(err)
	}
	c := newHarness(t, "").c
	c.newSandbox = func() (sandbox.Sandbox, error) { return box, nil }
	c.components = ownComponents(c.dataDir)
	if c.network, err = egress.New(egress.Config{Allow: []string{"example.com", "letsencrypt.org"}}); err != nil {
		t.Fatal(err)
	}
	cat := sitesSkill(t)
	opts := c.skillOptions()
	opts.NoOutput = true
	input, _ := json.Marshal(map[string]any{"skill": "sites", "script": "get.py", "args": []string{"https://example.com/", "https://letsencrypt.org/"}})
	for _, tool := range skills.Tools(cat, opts) {
		if tool.Spec().Name != "run_skill_script" {
			continue
		}
		out, err := tool.Call(t.Context(), input)
		if err != nil || strings.TrimSpace(strings.ReplaceAll(out.Content, "\r", "")) != "200\n200" {
			t.Fatalf("%q %s", out.Content, agent.ModelMessage(err))
		}
		return
	}
	t.Fatal("no run_skill_script")
}

// sitesSkill is a catalog of one skill, whose script says each site's
// status.
func sitesSkill(t *testing.T) *skills.Catalog {
	t.Helper()
	src, dir := filepath.Join(t.TempDir(), "sites"), t.TempDir()
	for name, text := range map[string]string{
		"SKILL.md":       "---\nname: sites\ndescription: Visit sites. Use when asked to.\n---\n# Sites\n",
		"scripts/get.py": "import sys, urllib.request\nfor u in sys.argv[1:]: print(urllib.request.urlopen(u, timeout=20).status)\n",
	} {
		p := filepath.Join(src, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := skills.Install(t.Context(), src, dir); err != nil {
		t.Fatal(err)
	}
	cat, err := skills.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return cat
}
