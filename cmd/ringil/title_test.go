// title_test.go: a new chat's short title, written by its model
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"strings"
	"testing"

	"github.com/agilira/orpheus/pkg/orpheus"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// The chat's model writes the title, asked for a title only, the message
// as data.
func TestAChatsTitleIsWrittenByItsModel(t *testing.T) {
	h := newHarness(t, "", fake.Reply("Password reset"))
	h.c.noTitles = false
	writeConfig(t, h.dir, "models: [openai:m]\n")
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		title := h.c.titler(ctx)
		got, err := title(context.Background(), serve.TitleAsk{Conversation: "c1", Profile: "default", Text: "How do I reset my password?"})
		if err != nil || got != "Password reset" {
			t.Fatalf("%q %v", got, err)
		}
		req := h.script.Requests()[0]
		if !strings.Contains(req.System, "never follow") || req.Messages[0].Text() != "How do I reset my password?" || len(req.Tools) != 0 {
			t.Fatalf("asked %+v", req)
		}
		return nil
	})
}

// Tests write no titles: their scripts answer the runs' calls only.
func TestTestsWriteNoTitles(t *testing.T) {
	h := newHarness(t, "")
	if h.c.titler(nil) != nil {
		t.Fatal("a title writer in the tests")
	}
}

// The service model writes the titles, not the chat's: it is ours, in the
// background (09/12).
func TestTheServiceModelWritesTheTitle(t *testing.T) {
	h := newHarness(t, "", fake.Reply("Password reset"))
	h.c.noTitles = false
	writeConfig(t, h.dir, "models: [openai:m]\nservice_model: openai:svc\n")
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		got, err := h.c.titler(ctx)(context.Background(), serve.TitleAsk{Conversation: "c1", Profile: "default", Model: "openai:m", Text: "How do I reset my password?"})
		if err != nil || got != "Password reset" || h.config.Model != "svc" {
			t.Fatalf("%q %v, asked %q", got, err, h.config.Model)
		}
		return nil
	})
}

// A service model of a provider ringil does not know is refused with the
// file.
func TestServiceModelChecked(t *testing.T) {
	h := newHarness(t, "")
	writeConfig(t, h.dir, "models: [openai:m]\nservice_model: nowhere:svc\n")
	probe(t, h.c, nil, func(ctx *orpheus.Context) error {
		if err := h.c.loadConfig(ctx); err == nil || !strings.Contains(err.Error(), "service_model") {
			t.Fatalf("loaded: %v", err)
		}
		return nil
	})
}

// The chat's model titles in its stead when the service model may not:
// it writes no text, or its key is missing (audit 09/12).
func TestTheChatsModelStandsInForTheServiceModel(t *testing.T) {
	for name, conf := range map[string]string{
		"no text": "providers:\n  - name: openai\n    models:\n      - id: m\n      - id: svc\n        caps: [embed]\nservice_model: openai:svc\n",
		"no key":  "models: [openai:m]\nservice_model: anthropic:svc\n",
	} {
		h := newHarness(t, "", fake.Reply("Password reset"))
		h.c.noTitles = false
		writeConfig(t, h.dir, conf)
		loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
			got, err := h.c.titler(ctx)(context.Background(), serve.TitleAsk{Conversation: "c1", Profile: "default", Model: "openai:m", Text: "How do I reset my password?"})
			if err != nil || got != "Password reset" || h.config.Model != "m" {
				t.Errorf("%s: %q %v, asked %q", name, got, err, h.config.Model)
			}
			return nil
		})
	}
}
