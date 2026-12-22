// open_test.go: tests for models passed over because their circuit is open
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package fallback

import (
	"context"
	"testing"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/circuit"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

// opened is steps behind a circuit already open, and what it is asked.
func opened(t *testing.T, name string, steps ...fake.Step) (agent.Provider, fake.Script) {
	t.Helper()
	b, err := circuit.New(circuit.Config{Failures: 1, OpenFor: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = b.Wrap(fake.New(fake.Fail(down))).Generate(context.Background(), &agent.Request{}, nil)
	inner := fake.NewWithInfo(agent.ModelInfo{Name: name}, steps...)
	return b.Wrap(inner), inner
}

func generate(p agent.Provider) (string, error) {
	resp, err := p.Generate(context.Background(), &agent.Request{}, nil)
	if err != nil {
		return "", err
	}
	return resp.Message.Text(), nil
}

func TestAnOpenCircuitIsPassedWhenAnotherAnswers(t *testing.T) {
	a, asked := opened(t, "a", fake.Reply("a"))
	got, err := generate(mustNew(t, []agent.Provider{a, named("b", fake.Reply("b"))}, Config{}))
	if got != "b" || err != nil || len(asked.Requests()) != 0 {
		t.Fatalf("%q %v, a asked %d times", got, err, len(asked.Requests()))
	}
}

// Audit 22/12: "b answers again" was said right after "trying b".
func TestASkipIsToldOnce(t *testing.T) {
	b, err := circuit.New(circuit.Config{Failures: 1, OpenFor: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	a := b.Wrap(fake.NewWithInfo(agent.ModelInfo{Name: "a"}, fake.Reply("a")))
	var told []agent.ModelSwitch
	p := mustNew(t, []agent.Provider{a, named("b", fake.Reply("b"))}, Config{OnSwitch: func(s agent.ModelSwitch) { told = append(told, s) }})
	if got, err := generate(p); got != "a" || err != nil {
		t.Fatalf("%q %v", got, err)
	}
	_, _ = b.Wrap(fake.New(fake.Fail(down))).Generate(context.Background(), &agent.Request{}, nil)
	if got, err := generate(p); got != "b" || err != nil {
		t.Fatalf("%q %v", got, err)
	}
	if len(told) != 1 || told[0].To != "b" || told[0].Reason == "" {
		t.Fatalf("told %+v", told)
	}
}

// Audit 22/12: with no other to answer, a refusal by the circuit failed
// chats the provider, back up, would have answered.
func TestAnOpenCircuitIsAskedWhenNoOtherAnswers(t *testing.T) {
	tooLong := errors.New(agent.ErrProviderContext, "too long")
	for name, others := range map[string][]agent.Provider{
		"alone": nil, "the other down": {named("b", fake.Fail(down))}, "the other cannot": {named("b", fake.Fail(tooLong))},
	} {
		a, _ := opened(t, "a", fake.Reply("a"))
		var told []agent.ModelSwitch
		p := mustNew(t, append([]agent.Provider{a}, others...), Config{OnSwitch: func(s agent.ModelSwitch) { told = append(told, s) }})
		if got, err := generate(p); got != "a" || err != nil {
			t.Errorf("%s: %q %v", name, got, err)
		}
		for _, s := range told {
			if s.From == s.To {
				t.Errorf("%s: a switch to itself said", name)
			}
		}
	}
}

// What is said in the end is the provider's own error, never the circuit's.
func TestTheProvidersOwnErrorIsSaid(t *testing.T) {
	for _, own := range []error{down, errors.New(agent.ErrProviderAuth, "key"), errors.New(agent.ErrProviderInput, "bad")} {
		a, _ := opened(t, "a", fake.Fail(own))
		if _, err := generate(mustNew(t, []agent.Provider{a}, Config{})); err == nil || errors.HasCode(err, circuit.ErrOpen) || err.Error() != own.Error() {
			t.Errorf("%v, want %v", err, own)
		}
	}
}

func TestAnOpenVoiceIsAskedWhenAlone(t *testing.T) {
	skip := errors.New(circuit.ErrOpen, "open").AsRetryable()
	a, b := &ear{errs: []error{skip}, said: "a"}, &ear{said: "b"}
	tr, _ := Transcriber([]agent.Transcriber{a, b}, []string{"a", "b"}, Config{})
	if got, err := tr.Transcribe(context.Background(), nil, ""); got != "b" || err != nil || a.n != 1 {
		t.Fatalf("with another: %q %v", got, err)
	}
	a = &ear{errs: []error{skip}, said: "a"}
	tr, _ = Transcriber([]agent.Transcriber{a}, []string{"a"}, Config{})
	if got, err := tr.Transcribe(context.Background(), nil, ""); got != "a" || err != nil || a.n != 2 {
		t.Fatalf("alone: %q %v", got, err)
	}
}

func TestPrimaryInputErrorNotSwallowedWhenBothOpen(t *testing.T) {
	bad := errors.New(agent.ErrProviderInput, "bad prompt")
	a, _ := opened(t, "a", fake.Fail(bad))
	b, bAsked := opened(t, "b", fake.Fail(down))
	_, err := generate(mustNew(t, []agent.Provider{a, b}, Config{}))
	if err == nil || !errors.HasCode(err, agent.ErrProviderInput) {
		t.Fatalf("err = %v, want ErrProviderInput from primary", err)
	}
	if len(bAsked.Requests()) != 0 {
		t.Fatalf("secondary asked %d times after primary input error", len(bAsked.Requests()))
	}
}
