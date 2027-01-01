// lookcost_test.go: nothing paid twice for another chat's things
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
	"github.com/agilira/ringil-agent-sdk/price"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// A page written in another chat's folder, its name guessed, goes in the
// chat's own work, and is not refused: it was written whole twice (28/12).
// One the user meant stays theirs to change.
func TestAGuessedFolderIsTheChatsOwn(t *testing.T) {
	const page = "<!DOCTYPE html><title>V</title><p>mio</p>"
	for _, asked := range []bool{false, true} {
		steps := []fake.Step{fake.Call("start_work", `{"title":"Logo Aurora Milano"}`), {}, lookSays(1, asked), fake.Reply("ecco")}
		judged1(t, steps, func(h *harness, _ *serve.Server, call appCall) {
			other := filepath.Dir(otherLogo(t, h.c))
			steps[1] = fake.Call("write_file", saidJSON(map[string]string{"path": filepath.Join(other, "index.html"), "content": page}))
			inChat(t, call, "un logo")
			mine, _ := os.ReadFile(filepath.Join(other+"-milano", "index.html"))
			if (string(mine) == page) == asked {
				t.Errorf("asked %v: in its own %q", asked, mine)
			}
			if there(filepath.Join(other, "index.html")) != asked {
				t.Errorf("asked %v: in the other's folder %v", asked, !asked)
			}
			if !asked {
				wantIn(t, lastTold(h), "is in this chat's work", "Shown to the user")
			}
		})
	}
}

// Written again by the same guessed path, it is the same file of its own
// (audit 28/12: refused, after the whole page was written).
func TestAGuessedFolderTwice(t *testing.T) {
	steps := []fake.Step{fake.Call("start_work", `{"title":"Logo Aurora Milano"}`), {}, lookSays(1, false), {}, fake.Reply("ecco")}
	judged1(t, steps, func(h *harness, _ *serve.Server, call appCall) {
		other := filepath.Dir(otherLogo(t, h.c))
		write := func(page string) fake.Step {
			return fake.Call("write_file", saidJSON(map[string]string{"path": filepath.Join(other, "index.html"), "content": page}))
		}
		steps[1], steps[3] = write("<p>uno</p>"), write("<p>due</p>")
		inChat(t, call, "un logo")
		if mine, _ := os.ReadFile(filepath.Join(other+"-milano", "index.html")); string(mine) != "<p>due</p>" {
			t.Errorf("%q: %s", mine, lastTold(h))
		}
		if there(filepath.Join(other, "index.html")) {
			t.Error("written in the other's folder")
		}
	})
}

// Of many works the judge is given so many: the latest, and an old one
// whose title the user said.
func TestTheJudgeIsGivenTheLikely(t *testing.T) {
	var works []otherWork
	for i := range 500 {
		works = append(works, otherWork{Title: "Lavoro " + strconv.Itoa(i), Made: strconv.Itoa(9000 - i)})
	}
	works[499].Title = "Il Fiorista"
	got := likely(works, map[string]bool{"fiorista": true})
	if len(got) != maxOtherWorks || got[0].Title != "Lavoro 0" || got[maxOtherWorks-1].Title != "Il Fiorista" {
		t.Fatalf("%d, first %q, last %q", len(got), got[0].Title, got[len(got)-1].Title)
	}
	if few := likely(works[:3], nil); len(few) != 3 {
		t.Errorf("%d of 3", len(few))
	}
}

// Only OpenRouter's Claude and the Qwen that charge to write their cache
// have it marked; the chat is named to OpenRouter alone, never by its ID.
func TestWhoWantsCacheMarks(t *testing.T) {
	c := &cli{runConversation: "c-abc"}
	c.prices = func(context.Context) (price.Table, error) {
		return price.Table{"claude-x": {Input: 1, CacheWrite: 1.25}, "qwen-max": {Input: 1, CacheWrite: 1.25}, "qwen-small": {Input: 1, CacheWrite: 1}, "gpt-x": {Input: 1, CacheWrite: 1.25}}, nil
	}
	router, other := providers.Endpoint{Base: "https://openrouter.ai/api/v1"}, providers.Endpoint{Base: "https://api.groq.com/openai/v1"}
	for model, want := range map[string]bool{"anthropic/claude-x": true, "~anthropic/claude-x": true, "qwen/qwen-max": true, "qwen/qwen-small": false, "openai/gpt-x": false, "qwen/unknown": false} {
		if got := c.wantsCacheMarks(t.Context(), router, model); got != want {
			t.Errorf("%s: %v", model, got)
		}
	}
	if c.wantsCacheMarks(t.Context(), other, "anthropic/claude-x") || c.routedSession(other.Base) != "" {
		t.Error("another server was told")
	}
	if s := c.routedSession(router.Base); s == "" || strings.Contains(s, "c-abc") || s != c.routedSession(router.Base) {
		t.Errorf("session %q", s)
	}
}
