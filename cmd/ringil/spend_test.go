// spend_test.go: the month's spend, and the question at the limit
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

func TestLedgerCountsTheMonth(t *testing.T) {
	dir := t.TempDir()
	at := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	l := newLedger(dir)
	l.now = func() time.Time { return at }
	l.Observe(agent.Event{Kind: agent.EventModel, Provider: "google", Model: "flash", Usage: agent.Usage{Cost: 1.5}})
	l.Observe(agent.Event{Kind: agent.EventText, Usage: agent.Usage{Cost: 9}}) // not a model call
	l.allow(1)
	if _, over := l.over(1); over {
		t.Fatal("asked again after a yes")
	}
	if _, over := l.over(2); over {
		t.Fatal("under a higher limit, over")
	}
	again := newLedger(dir) // a restart keeps the month
	again.now = l.now
	if s := again.Spent(); s.Total != 1.5 || s.Models["google:flash"] != 1.5 || s.Allowed != 1 {
		t.Fatalf("after a restart: %+v", s)
	}
}

// A new month starts from zero, and the months before are kept.
func TestLedgerKeepsTheMonths(t *testing.T) {
	l := newLedger(t.TempDir())
	at := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	l.now = func() time.Time { return at }
	l.Observe(agent.Event{Kind: agent.EventModel, Usage: agent.Usage{Cost: 1.5}})
	l.now = func() time.Time { return at.AddDate(0, 1, 0) }
	if s := l.Spent(); s.Total != 0 || s.Month != "2027-01" {
		t.Fatalf("a new month: %+v", s)
	}
	l.Observe(agent.Event{Kind: agent.EventModel, Usage: agent.Usage{Cost: 0.5}})
	if m := l.Months(); len(m) != 2 || m[0].Month != "2026-12" || m[0].Total != 1.5 || m[1].Total != 0.5 {
		t.Fatalf("the months kept: %+v", m)
	}
}

// A file that cannot be read is kept aside, not written over.
func TestLedgerKeepsABrokenFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, spendFile), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	l := newLedger(dir)
	l.Observe(agent.Event{Kind: agent.EventModel, Usage: agent.Usage{Cost: 1}})
	if b, err := os.ReadFile(filepath.Join(dir, spendFile+".bad")); err != nil || string(b) != "{broken" {
		t.Fatalf("not kept: %q %v", b, err)
	}
}

// At the limit the person is asked: no ends the run, said; yes goes on
// and is not asked again this month.
func TestTheLimitAsks(t *testing.T) {
	for _, tc := range []struct {
		answer string
		ok     bool
	}{{"n\n", false}, {"y\n", true}} {
		h := newHarness(t, tc.answer, fake.Reply("ok"))
		h.c.interactive = func() bool { return true }
		writeProfiles(t, h.dir, `{"monthly_limit":1}`)
		env(h, map[string]string{"RINGIL_PROVIDER": "openai", "RINGIL_MODEL": "m", "OPENAI_API_KEY": "k"})
		data := filepath.Join(h.dir, "data")
		if err := os.MkdirAll(data, 0o700); err != nil {
			t.Fatal(err)
		}
		month := time.Now().Format("2006-01")
		if err := os.WriteFile(filepath.Join(data, spendFile), []byte(`{"months":{"`+month+`":{"total":3}}}`), 0o600); err != nil {
			t.Fatal(err)
		}
		code := h.run("run", "x")
		if (code == exitOK) != tc.ok || (!tc.ok && !strings.Contains(h.err.String(), "you stopped here")) {
			t.Fatalf("%q: exit %d %q", tc.answer, code, h.err)
		}
	}
}

// An automation, or a run with no terminal, is not asked: it goes on, the
// log says why.
func TestNoOneToAskGoesOn(t *testing.T) {
	h := newHarness(t, "", fake.Reply("ok"))
	writeProfiles(t, h.dir, `{"monthly_limit":1}`)
	data := filepath.Join(h.dir, "data")
	if err := os.MkdirAll(data, 0o700); err != nil {
		t.Fatal(err)
	}
	month := time.Now().Format("2006-01")
	if err := os.WriteFile(filepath.Join(data, spendFile), []byte(`{"months":{"`+month+`":{"total":3}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := h.run("run", "x"); code != exitOK || !strings.Contains(h.err.String(), "no one to ask") {
		t.Fatalf("exit %d %q", code, h.err)
	}
}

// Two processes add to one month: neither loses the other's spend.
func TestTwoLedgersShareTheMonth(t *testing.T) {
	dir := t.TempDir()
	a, b := newLedger(dir), newLedger(dir)
	ev := agent.Event{Kind: agent.EventModel, Provider: "p", Model: "m", Usage: agent.Usage{Cost: 1}}
	a.Observe(ev)
	b.Observe(ev)
	a.Observe(agent.Event{Kind: agent.EventCompacted, Provider: "p", Model: "m", Usage: agent.Usage{Cost: 1}})
	if s := b.Spent(); s.Total != 3 {
		t.Fatalf("%+v", s)
	}
}

// After a yes at one limit, a lower limit is asked again.
func TestALowerLimitAsksAgain(t *testing.T) {
	l := newLedger(t.TempDir())
	l.Observe(agent.Event{Kind: agent.EventModel, Usage: agent.Usage{Cost: 25}})
	l.allow(20)
	if _, over := l.over(10); !over {
		t.Fatal("a lower limit after a yes is not asked")
	}
}

// A no stops the run's other calls (its workers') without asking again.
func TestANoStopsTheWholeRun(t *testing.T) {
	h := newHarness(t, "n\n", fake.Reply("ok"))
	h.c.interactive = func() bool { return true }
	h.c.settings = &settings{}
	h.c.settings.current.Store(&config{MonthlyLimit: 1})
	h.c.ledger().Observe(agent.Event{Kind: agent.EventModel, Usage: agent.Usage{Cost: 2}})
	gate := h.c.budgetGate()
	ctx := context.Background()
	if err := gate(ctx, agent.ModelCall{}); err == nil {
		t.Fatal("a no went on")
	}
	if err := gate(ctx, agent.ModelCall{}); err == nil || strings.Count(h.err.String()+h.out.String(), "Go on past it?") != 1 {
		t.Fatalf("asked again, or went on: %v", err)
	}
	h.c.newTurnBudget()
	if h.c.budgetStopped() {
		t.Fatal("a new prompt is still stopped")
	}
}

// The limit raised while the question waits answers it: the run goes on.
func TestARaisedLimitAnswersTheQuestion(t *testing.T) {
	r, w := io.Pipe() // no one types
	t.Cleanup(func() { _ = w.Close() })
	h := newHarness(t, "", fake.Reply("ok"))
	h.c.in = r
	h.c.interactive = func() bool { return true }
	h.c.settings = &settings{}
	h.c.settings.current.Store(&config{MonthlyLimit: 1})
	h.c.ledger().poll = 10 * time.Millisecond
	h.c.ledger().Observe(agent.Event{Kind: agent.EventModel, Usage: agent.Usage{Cost: 2}})
	done := make(chan error, 1)
	go func() { done <- h.c.budgetGate()(context.Background(), agent.ModelCall{}) }()
	time.Sleep(50 * time.Millisecond)
	h.c.settings.current.Store(&config{MonthlyLimit: 5})
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("still asking under a raised limit")
	}
}
