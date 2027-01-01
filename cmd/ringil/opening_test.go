// opening_test.go: the model that opens a chat
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus/pkg/orpheus"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/provider/openai"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// openings runs the messages in one chat, with the scripts of the chat's
// model m, its reserve n and the opening one, and returns the answers.
func openings(t *testing.T, conf string, scripts map[string]fake.Script, bodies ...string) string {
	t.Helper()
	var said []string
	appAPISetup(t, nil, conf, nil, func(c *cli) {
		c.newProvider = func(cfg openai.Config) (agent.Provider, error) { return scripts[cfg.Model], nil }
	}, func(_ *harness, _ *serve.Server, call appCall) {
		for _, b := range bodies {
			sn := settled(t, call, runID(must(t, call, "POST", "/v1/runs", profiled(b), http.StatusCreated)))
			said = append(said, sn.Text)
		}
	})
	return strings.Join(said, "|")
}

// profiled is a run's body: b in c-1, of the default profile when b says none.
func profiled(b string) string {
	if !strings.HasPrefix(b, `"profile"`) {
		b = `"profile":"default",` + b
	}
	return `{"conversation":"c-1",` + b + `}`
}

const openingConf = "models: [openai:m, openai:n]\nopening_model: openai:luna\n"

func TestTheOpeningModelGivesTheFirstAnswerAlone(t *testing.T) {
	m, luna := fake.New(fake.Reply("lavoro"), fake.Reply("ancora")), fake.New(fake.Reply("ciao!"))
	got := openings(t, openingConf, map[string]fake.Script{"m": m, "luna": luna, "n": fake.New()}, `"input":"ciao"`, `"input":"due"`, `"input":"tre"`)
	if got != "ciao!|lavoro|ancora" {
		t.Fatalf("%q", got)
	}
	if !strings.Contains(requestText(m.Requests()[0]), "ciao!") {
		t.Error("the chat's model does not see how it opened")
	}
}

// A first answer that starts to work leaves the work to the chat's model.
func TestTheWorkIsTheChatsModels(t *testing.T) {
	m, luna := fake.New(fake.Reply("fatto")), fake.New(fake.Call("details", `{}`))
	if got := openings(t, openingConf, map[string]fake.Script{"m": m, "luna": luna, "n": fake.New()}, `"input":"guarda"`); got != "fatto" {
		t.Fatalf("%q", got)
	}
}

func TestWhoOpensOtherwise(t *testing.T) {
	down := func() fake.Script {
		return fake.New(fake.Fail(unavailable), fake.Fail(unavailable), fake.Fail(unavailable), fake.Fail(unavailable))
	}
	for name, x := range map[string]struct {
		conf, body string
		luna       fake.Script
		want       string
	}{
		"it is down":            {openingConf, `"input":"ciao"`, down(), "da m"},
		"none set":              {"models: [openai:m, openai:n]\n", `"input":"ciao"`, fake.New(), "da m"},
		"another model chosen":  {openingConf, `"input":"ciao","model":"openai:n"`, fake.New(), "da n"},
		"the list's own chosen": {openingConf, `"input":"ciao","model":"openai:m"`, fake.New(fake.Reply("ciao!")), "ciao!"},
	} {
		s := map[string]fake.Script{"m": fake.New(fake.Reply("da m")), "n": fake.New(fake.Reply("da n")), "luna": x.luna}
		if got := openings(t, x.conf, s, x.body); got != x.want {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestOpeningModelStaysWithTheChatsPlace(t *testing.T) {
	h := newHarness(t, "")
	writeConfig(t, h.dir, "models: [ollama:q]\nopening_model: openai:luna\n")
	loaded(t, h.c, nil, func(*orpheus.Context) error {
		if h.c.opens(providers.Ref{Provider: "openai", Model: "luna"}, []providers.Ref{{Provider: "ollama", Model: "q"}}) {
			t.Error("a chat of this machine opened in the cloud")
		}
		return nil
	})
}

// Whatever goes wrong with the opening model, the chat's own answers.
func TestAChatOpensWhateverTheOpeningModelDoes(t *testing.T) {
	for name, err := range map[string]error{
		"input": errors.New(agent.ErrProviderInput, "400"), "context": errors.New(agent.ErrProviderContext, "too long"),
		"config": errors.New(agent.ErrProviderConfig, "no"), "auth": errors.New(agent.ErrProviderAuth, "401"), "plain": errors.New("X", "boh"),
	} {
		s := map[string]fake.Script{"m": fake.New(fake.Reply("da m")), "n": fake.New(), "luna": fake.New(fake.Fail(err))}
		if got := openings(t, openingConf, s, `"input":"ciao"`); got != "da m" {
			t.Errorf("%s: %q", name, got)
		}
	}
	cut := fake.Step{Chunks: []string{"Ciao, che "}, Err: errors.New(agent.ErrProviderInterrupted, "cut").AsRetryable()}
	m := fake.New(fake.Reply("bello!"))
	if got := openings(t, openingConf, map[string]fake.Script{"m": m, "n": fake.New(), "luna": fake.New(cut)}, `"input":"ciao"`); got != "Ciao, che bello!" {
		t.Errorf("cut in the middle: %q", got)
	}
	if sys := m.Requests()[0].System; !strings.Contains(sys, "Ciao, che ") || strings.Contains(sys, openingTold) {
		t.Error("not told where it was cut")
	}
}

// mute answers only when it is cancelled.
type mute struct{ agent.Provider }

func (mute) Generate(ctx context.Context, _ *agent.Request, _ agent.TextSink) (*agent.Response, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestAMuteOpeningModelIsLeft(t *testing.T) {
	m := fake.New(fake.Reply("da m"))
	o := chatOpener{m, mute{m}, time.Millisecond}
	req := &agent.Request{Messages: []agent.Message{agent.UserText("ciao")}}
	if resp, err := o.Generate(t.Context(), req, nil); err != nil || resp.Message.Text() != "da m" {
		t.Errorf("%v %v", resp, err)
	}
}

func TestWhoOpensAndIsTold(t *testing.T) {
	luna := fake.New(fake.Reply("ciao!"))
	conf := openingConf + "profiles:\n  p:\n    tools: [read_file]\n  q:\n    models: [openai:n]\n"
	s := map[string]fake.Script{"m": fake.New(fake.Reply("m")), "n": fake.New(fake.Reply("n")), "luna": luna}
	if got := openings(t, conf, s, `"input":"ciao"`); got != "ciao!" || !strings.Contains(luna.Requests()[0].System, openingTold) {
		t.Errorf("%q, or not told it opens", got)
	}
	for body, want := range map[string]string{`"profile":"p","input":"ciao"`: "ciao!", `"profile":"q","input":"ciao"`: "n"} {
		s := map[string]fake.Script{"m": fake.New(fake.Reply("m")), "n": fake.New(fake.Reply("n")), "luna": fake.New(fake.Reply("ciao!"))}
		if got := openings(t, conf, s, body); got != want {
			t.Errorf("%s: %q", body, got)
		}
	}
}

func TestOnlyTheAppsChatsAreOpened(t *testing.T) {
	h := newHarness(t, "")
	writeConfig(t, h.dir, openingConf)
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		if h.c.openingModel(ctx) != nil {
			t.Error("the terminal's run is opened as a chat of the app")
		}
		return nil
	})
}
