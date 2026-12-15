// compact_manual_test.go: compacting a conversation when the person asks
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent_test

import (
	"context"
	"strings"
	"testing"

	"github.com/agilira/go-errors"
	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

// talk is n turns of a question and its answer.
func talk(n int, word string) []agent.Message {
	var out []agent.Message
	for range n {
		out = append(out, agent.UserText(word+" domanda"), agent.AssistantText(word+" risposta"))
	}
	return out
}

func compacter(t *testing.T, a agent.Agent) agent.Compacter {
	t.Helper()
	c, ok := a.(agent.Compacter)
	if !ok {
		t.Fatal("the agent does not compact")
	}
	return c
}

// /compact: the summary is kept in the conversation, and from then on the
// model sees it in place of what it sums up, whatever the window (none
// known here: no automatic compaction would ever start).
func TestCompactKeepsTheSummaryInTheConversation(t *testing.T) {
	conv := agent.NewConversation(talk(3, "vecchia")...)
	cheap := fake.New(fake.Reply("RIASSUNTO"))
	chat := fake.New(fake.Reply("ok"))
	a := newAgent(t, agent.Config{Provider: chat, Compaction: agent.Compaction{Summarizer: cheap}})
	got, err := compacter(t, a).Compact(context.Background(), conv, "il budget")
	if err != nil {
		t.Fatal(err)
	}
	if got.Messages != 6 || got.Summary != "RIASSUNTO" {
		t.Fatalf("%+v", got)
	}
	checkCompacted(t, cheap, conv)
	if _, err := a.Run(context.Background(), conv, agent.UserText("nuova")); err != nil {
		t.Fatal(err)
	}
	checkSentAfter(t, chat.Requests()[0].Messages)
}

// checkCompacted: the summary was asked with the talk and the focus, and
// kept after its notice.
func checkCompacted(t *testing.T, cheap fake.Script, conv agent.Conversation) {
	t.Helper()
	asked := cheap.Requests()[0].Messages[0].Text()
	if !strings.Contains(asked, "vecchia domanda") || !strings.Contains(asked, "il budget") || !strings.Contains(asked, "language the user writes in") {
		t.Fatalf("the summary request: %q", asked)
	}
	msgs := conv.Messages()
	if len(msgs) != 8 || agent.CompactionOf(msgs[7]) != "RIASSUNTO" || !agent.CompactAsked(msgs[6]) {
		t.Fatalf("the conversation: %d messages", len(msgs))
	}
}

// checkSentAfter: after the summary the model sees it and the new
// message, nothing it sums up.
func checkSentAfter(t *testing.T, sent []agent.Message) {
	t.Helper()
	if len(sent) != 1 {
		t.Fatalf("%d messages sent, want the new one alone", len(sent))
	}
	text := sent[0].ModelText()
	if !strings.Contains(text, "RIASSUNTO") || !strings.Contains(text, "nuova") || strings.Contains(text, "vecchia") {
		t.Fatalf("sent %q", text)
	}
}

// A second /compact sums up the first summary with what came after it.
func TestCompactExtendsTheLastSummary(t *testing.T) {
	conv := agent.NewConversation(talk(2, "prima")...)
	cheap := fake.New(fake.Reply("UNO"), fake.Reply("DUE"))
	chat := fake.New(fake.Reply("ok"))
	a := newAgent(t, agent.Config{Provider: chat, Compaction: agent.Compaction{Summarizer: cheap}})
	c := compacter(t, a)
	if _, err := c.Compact(context.Background(), conv, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Run(context.Background(), conv, agent.UserText("dopo")); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Compact(context.Background(), conv, ""); err != nil {
		t.Fatal(err)
	}
	asked := cheap.Requests()[1].Messages[0].Text()
	if !strings.Contains(asked, "UNO") || !strings.Contains(asked, "dopo") || strings.Contains(asked, "prima domanda") {
		t.Fatalf("the second request: %q", asked)
	}
}

// Nothing to compact: no call, and the conversation as it was.
func TestCompactNothing(t *testing.T) {
	cheap := fake.New()
	a := newAgent(t, agent.Config{Provider: fake.New(), Compaction: agent.Compaction{Summarizer: cheap}})
	c := compacter(t, a)
	empty := agent.NewConversation()
	if _, err := c.Compact(context.Background(), empty, ""); !errors.HasCode(err, agent.ErrNothingToCompact) {
		t.Fatalf("empty: %v", err)
	}
	conv := agent.NewConversation(talk(1, "x")...)
	cheap2 := fake.New(fake.Reply("S"))
	a2 := newAgent(t, agent.Config{Provider: fake.New(), Compaction: agent.Compaction{Summarizer: cheap2}})
	if _, err := compacter(t, a2).Compact(context.Background(), conv, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := compacter(t, a2).Compact(context.Background(), conv, ""); !errors.HasCode(err, agent.ErrNothingToCompact) {
		t.Fatalf("again: %v", err)
	}
	if len(conv.Messages()) != 4 || len(empty.Messages()) != 0 {
		t.Fatal("the conversation changed")
	}
}

// A failed summary leaves the conversation as it was.
func TestCompactFailedSummary(t *testing.T) {
	conv := agent.NewConversation(talk(2, "x")...)
	a := newAgent(t, agent.Config{Provider: fake.New(), Compaction: agent.Compaction{Summarizer: fake.New(fake.Reply("  "))}})
	if _, err := compacter(t, a).Compact(context.Background(), conv, ""); !errors.HasCode(err, agent.ErrCompaction) {
		t.Fatalf("%v", err)
	}
	if len(conv.Messages()) != 4 {
		t.Fatal("the conversation changed")
	}
}

// A conversation with a run going is not compacted.
func TestCompactBusy(t *testing.T) {
	conv := agent.NewConversation(talk(2, "x")...)
	end, err := conv.(agent.RunGuard).BeginRun()
	if err != nil {
		t.Fatal(err)
	}
	defer end()
	a := newAgent(t, agent.Config{Provider: fake.New(), Compaction: agent.Compaction{Summarizer: fake.New(fake.Reply("S"))}})
	if _, err := compacter(t, a).Compact(context.Background(), conv, ""); !errors.HasCode(err, agent.ErrSessionBusy) {
		t.Fatalf("%v", err)
	}
}

// Observers see EventCompacted with the summary's model, provider, and
// usage; a panicking observer does not abort compaction.
func TestCompactNotifiesObservers(t *testing.T) {
	conv := agent.NewConversation(talk(2, "x")...)
	cheap := says{fake.New(fake.Step{Chunks: []string{"RIASSUNTO"}, Usage: agent.Usage{Input: 100, Output: 20, Cost: 0.42}})}
	var seen []agent.Event
	panicObs := func(agent.Event) { panic("boom") }
	recordObs := func(ev agent.Event) { seen = append(seen, ev) }
	a := newAgent(t, agent.Config{
		Provider:   fake.New(),
		Compaction: agent.Compaction{Summarizer: cheap},
		Observers:  []agent.Observer{panicObs, recordObs},
	})
	if _, err := compacter(t, a).Compact(context.Background(), conv, ""); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 1 {
		t.Fatalf("got %d events, want 1: %+v", len(seen), seen)
	}
	ev := seen[0]
	if ev.Kind != agent.EventCompacted || ev.Usage.Cost != 0.42 || ev.Model == "" || ev.Provider == "" || ev.Run == "" || ev.Seq != 1 {
		t.Fatalf("unexpected event: %+v", ev)
	}
}
