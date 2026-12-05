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
