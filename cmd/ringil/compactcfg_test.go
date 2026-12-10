// compactcfg_test.go: the context a conversation grows to
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/agilira/orpheus/pkg/orpheus"
	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

// 400k unless ringil.yaml or the flag says otherwise.
func TestMaxContext(t *testing.T) {
	h := newHarness(t, "")
	env(h, map[string]string{})
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		if got := h.c.compaction(ctx).MaxContext; got != defaultMaxContext {
			t.Errorf("default %d", got)
		}
		return nil
	})
	h = newHarness(t, "")
	env(h, map[string]string{})
	writeConfig(t, h.dir, "max_context: 200000\n")
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		if c := h.c.compaction(ctx); c.MaxContext != 200_000 || c.NoSummary {
			t.Errorf("from the file %+v", c)
		}
		return nil
	})
	h = newHarness(t, "")
	env(h, map[string]string{})
	loaded(t, h.c, []string{"--max-context", "100000"}, func(ctx *orpheus.Context) error {
		if got := h.c.compaction(ctx).MaxContext; got != 100_000 {
			t.Errorf("from the flag %d", got)
		}
		return nil
	})
}

// 10/12: the turns left out are summarized by default, by the service
// model when there is one; a file of before with summarize: loses it.
func TestServiceModelSummarizes(t *testing.T) {
	h := newHarness(t, "", fake.Reply("RIASSUNTO"))
	path := writeConfig(t, h.dir, "models: [openai:m]\nservice_model: openai:svc\nsummarize: true\n")
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		c := h.c.compaction(ctx)
		if c.NoSummary || c.Summarizer == nil {
			t.Fatalf("%+v", c)
		}
		if _, err := c.Summarizer.Generate(context.Background(), &agent.Request{Messages: []agent.Message{agent.UserText("x")}}, nil); err != nil || h.config.Model != "svc" {
			t.Fatalf("%v, asked %q", err, h.config.Model)
		}
		return nil
	})
	if data, _ := os.ReadFile(path); strings.Contains(string(data), "summarize") {
		t.Fatalf("%s", data)
	}
	h = newHarness(t, "")
	writeConfig(t, h.dir, "models: [openai:m]\n")
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		if c := h.c.compaction(ctx); c.NoSummary || c.Summarizer != nil {
			t.Fatalf("without a service model the chat's writes it: %+v", c)
		}
		return nil
	})
}

// A chat on a model of this machine keeps its transcript here: the cloud
// service model does not summarize it (audit 10/12).
func TestLocalChatIsNotSummarizedInTheCloud(t *testing.T) {
	h := newHarness(t, "")
	writeConfig(t, h.dir, "models: [ollama:q, openai:m]\nservice_model: openai:svc\n")
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		h.c.chosenModel = "ollama:q"
		if c := h.c.compaction(ctx); c.Summarizer != nil || c.NoSummary {
			t.Fatalf("local chat %+v", c)
		}
		h.c.chosenModel = "openai:m"
		if c := h.c.compaction(ctx); c.Summarizer == nil {
			t.Fatalf("cloud chat %+v", c)
		}
		return nil
	})
	// no model chosen: the one that answers first decides (a trigger, the CLI)
	h = newHarness(t, "")
	env(h, map[string]string{"OPENAI_API_KEY": "k"})
	writeConfig(t, h.dir, "models: [ollama:q]\nservice_model: openai:svc\n")
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		if c := h.c.compaction(ctx); c.Summarizer != nil {
			t.Fatalf("local run with no choice %+v", c)
		}
		return nil
	})
}
