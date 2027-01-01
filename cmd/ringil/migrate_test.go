// migrate_test.go: an earlier ringil.yaml, met by a run
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agilira/orpheus/pkg/orpheus"

	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

// The main provider of a run (RINGIL_PROVIDER in an --env-file, as in a
// container) is where embed_model goes, as the run used it; the old
// variables of the environment are said (audit 01/12).
func TestMigrateFollowsTheRunsProvider(t *testing.T) {
	h := newHarness(t, "", fake.Reply("ok"))
	path := writeConfig(t, h.dir, "models: [anthropic:c]\nembed_model: e\n")
	file := envFile(t, 0o600, "RINGIL_PROVIDER=openai\nRINGIL_MODEL=m\nRINGIL_IMAGES=1\nOPENAI_API_KEY=k\n")
	if code := h.run("--env-file", file, "--no-tools", "run", "x"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), "- name: openai\n    models:\n      - id: e\n        caps: [embed]") {
		t.Errorf("embed_model not at the run's provider:\n%s", b)
	}
	if !strings.Contains(h.err.String(), "RINGIL_IMAGES is gone") {
		t.Errorf("the old variable was not said: %s", h.err)
	}
}

// 10/12: the main agent is Ringil, ours: a file of before with its title
// and description loses them, its model and instructions kept.
func TestMainAgentTitleIsDropped(t *testing.T) {
	h := newHarness(t, "")
	mine := filepath.Join(t.TempDir(), "mine.md")
	if err := os.WriteFile(mine, []byte("Be brief."), 0o600); err != nil {
		t.Fatal(err)
	}
	path := writeConfig(t, h.dir, "models: [openai:m]\nagent:\n  title: Vendite\n  description: segue i clienti\n  default_model: 'openai:m'\n  instructions: '"+filepath.ToSlash(mine)+"'\n")
	loaded(t, h.c, nil, func(*orpheus.Context) error {
		if a := h.c.conf().Agent; a.Title != "" || a.Description != "" || a.Model != "openai:m" || filepath.Base(a.Instructions) != "mine.md" {
			t.Fatalf("agent %+v", a)
		}
		return nil
	})
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), "Vendite") || strings.Contains(string(data), "segue") || !strings.Contains(string(data), "mine.md") {
		t.Fatalf("%s", data)
	}
}
