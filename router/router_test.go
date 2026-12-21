// router_test.go: the model chosen by what a call needs
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package router

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/catalog"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/provider/fallback"
)

var down = errors.New(agent.ErrProviderUnavailable, "down").AsRetryable()

func named(name string, steps ...fake.Step) fake.Script {
	return fake.NewWithInfo(agent.ModelInfo{Name: name, ContextWindow: len(name)}, steps...)
}

var (
	text   = catalog.SetOf(catalog.Text)
	seeing = catalog.SetOf(catalog.Text, catalog.Images)
	pdf    = catalog.SetOf(catalog.Text, catalog.PDF)
)

func image() agent.Part { return agent.Part{Type: agent.PartImage, MIME: "image/png", Data: []byte{1}} }
func document() agent.Part {
	return agent.Part{Type: agent.PartDocument, MIME: "application/pdf", Data: []byte{1}}
}

func withImage(text string) agent.Message {
	m := agent.UserText(text)
	m.Parts = append(m.Parts, image())
	return m
}

// What a call needs is in its latest turn: an image there, the user's
// or a tool's, is needed; one in an earlier turn is a note by then; a PDF
// is preferred.
func TestNeeds(t *testing.T) {
	shot := agent.ToolMessage(agent.ToolResult{CallID: "1", Content: "a screenshot", Images: []agent.Part{image()}})
	docMsg := agent.UserText("read it")
	docMsg.Parts = append(docMsg.Parts, document())
	vidMsg := agent.UserText("watch it")
	vidMsg.Parts = append(vidMsg.Parts, agent.Part{Type: agent.PartVideo, MIME: "video/mp4", Data: []byte("v")})
	audMsg := agent.UserText("listen")
	audMsg.Parts = append(audMsg.Parts, agent.Part{Type: agent.PartAudio, MIME: "audio/mpeg", Data: []byte("a")})
	for _, c := range []struct {
		name         string
		msgs         []agent.Message
		need, prefer catalog.Set
	}{
		{"text", []agent.Message{agent.UserText("hi")}, text, 0},
		{"an image now", []agent.Message{withImage("look")}, seeing, 0},
		{"a tool's image now", []agent.Message{agent.UserText("shoot"), {Role: agent.RoleAssistant, Calls: []agent.ToolCall{{ID: "1", Name: "shot"}}}, shot}, seeing, 0},
		{"an image before", []agent.Message{withImage("look"), agent.AssistantText("a cat"), agent.UserText("thanks")}, text, 0},
		{"a PDF now", []agent.Message{docMsg}, text, catalog.SetOf(catalog.PDF)},
		{"a video now: rather, never only", []agent.Message{vidMsg}, text, catalog.SetOf(catalog.Video)},
		{"a sound now: rather, never only", []agent.Message{audMsg}, text, catalog.SetOf(catalog.Audio)},
		{"nothing at all", nil, text, 0},
	} {
		need, prefer := Needs(&agent.Request{Messages: c.msgs})
		if need != c.need || prefer != c.prefer {
			t.Errorf("%s: need %v prefer %v", c.name, need.List(), prefer.List())
		}
	}
}

// cand is a candidate "provider:model".
func cand(label string, caps catalog.Set, steps ...fake.Step) Candidate {
	prov, model, _ := strings.Cut(label, ":")
	return Candidate{Name: prov, Model: model, Provider: named(label, steps...), Caps: caps}
}

// who is the answer's "provider:model".
func who(r *agent.Response) string { return r.Provider + ":" + r.Model }

func routed(t *testing.T, cfg Config, cands ...Candidate) agent.Provider {
	t.Helper()
	p, err := New(cands, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func ask(p agent.Provider, msgs ...agent.Message) (*agent.Response, error) {
	return p.Generate(context.Background(), &agent.Request{Messages: msgs}, nil)
}

// An image goes to the first model that sees it, past those that do not;
// text goes to the first; a PDF to the first that reads it, else as text.
func TestTheFirstThatCan(t *testing.T) {
	p := routed(t, Config{},
		cand("local:t", text, fake.Reply("t"), fake.Reply("t")),
		cand("cloud:v", seeing, fake.Reply("v")),
		cand("cloud:p", pdf, fake.Reply("p")))
	if r, err := ask(p, agent.UserText("hi")); err != nil || who(r) != "local:t" {
		t.Fatalf("text: %+v %v", r, err)
	}
	if r, err := ask(p, withImage("look")); err != nil || who(r) != "cloud:v" {
		t.Fatalf("image: %+v %v", r, err)
	}
	doc := agent.UserText("read")
	doc.Parts = append(doc.Parts, document())
	if r, err := ask(p, doc); err != nil || who(r) != "cloud:p" {
		t.Fatalf("pdf: %+v %v", r, err)
	}
	q := routed(t, Config{}, cand("local:t", text, fake.Reply("t")))
	if r, err := ask(q, doc); err != nil || who(r) != "local:t" {
		t.Fatalf("pdf as text: %+v %v", r, err)
	}
}

// A model that sees the image down: the call never goes to one that does
// not; with none left, the first's error comes back.
func TestNeverToOneThatCannot(t *testing.T) {
	textOnly := cand("local:t", text, fake.Reply("never"))
	p := routed(t, Config{}, cand("cloud:v", seeing, fake.Fail(down)), textOnly)
	if _, err := ask(p, withImage("look")); !errors.HasCode(err, agent.ErrProviderUnavailable) {
		t.Fatalf("got %v", err)
	}
	if textOnly.Provider.(fake.Script).Remaining() != 1 {
		t.Fatal("an image went to a model that cannot see it")
	}
}

// No model has what is needed: said, naming it; each somewhere but none
// with all, said too.
func TestNoModel(t *testing.T) {
	p := routed(t, Config{}, cand("a:t", text))
	if _, err := ask(p, withImage("look")); !errors.HasCode(err, ErrNoModel) || !strings.Contains(err.Error(), "images") {
		t.Fatalf("%v", err)
	}
	q := routed(t, Config{}, cand("a:v", catalog.SetOf(catalog.Images)), cand("b:t", text))
	if _, err := ask(q, withImage("look")); !errors.HasCode(err, ErrNoModel) || !strings.Contains(err.Error(), "together") {
		t.Fatalf("%v", err)
	}
}

// The answer names the model and the switches on the way, with why.
func TestTheAnswerSaysWho(t *testing.T) {
	var told []agent.ModelSwitch
	p := routed(t, Config{Fallback: fallback.Config{OnSwitch: func(s agent.ModelSwitch) { told = append(told, s) }}},
		cand("a:1", seeing, fake.Fail(down)), cand("b:2", text, fake.Reply("never")), cand("c:3", seeing, fake.Reply("c")))
	r, err := ask(p, withImage("look"))
	if err != nil || who(r) != "c:3" || len(r.Switched) != 1 || r.Switched[0].From != "a:1" || r.Switched[0].To != "c:3" || !strings.Contains(r.Switched[0].Reason, "down") {
		t.Fatalf("%+v %v", r, err)
	}
	if !slices.Equal(told, r.Switched) {
		t.Fatalf("told %+v", told)
	}
}

// Another strategy decides the order in the same place; indexes out of
// range or repeated are dropped.
func TestChooser(t *testing.T) {
	var asked catalog.Set
	last := func(need, _ catalog.Set, cands []Candidate) []int {
		asked = need
		return []int{-1, len(cands) - 1, 99, len(cands) - 1}
	}
	p := routed(t, Config{Choose: last}, cand("a:1", text, fake.Reply("a")), cand("b:2", text, fake.Reply("b")))
	if r, err := ask(p, agent.UserText("hi")); err != nil || who(r) != "b:2" || asked != text {
		t.Fatalf("%+v %v %v", r, err, asked.List())
	}
	none := routed(t, Config{Choose: func(catalog.Set, catalog.Set, []Candidate) []int { return nil }}, cand("a:1", text))
	if _, err := ask(none, agent.UserText("hi")); !errors.HasCode(err, ErrNoModel) {
		t.Fatalf("%v", err)
	}
}

// Info is the model a call of text would go to: an embedding model first
// in the list is not the agent's.
func TestInfo(t *testing.T) {
	p := routed(t, Config{}, cand("e:embed", catalog.SetOf(catalog.Embed)), cand("t:chat", text))
	if p.Info().Name != "t:chat" {
		t.Fatalf("%+v", p.Info())
	}
}

// A model down is passed over whatever the next call needs: the lists
// share one health; the answer names the model and the provider.
func TestOneHealthForEveryList(t *testing.T) {
	v := cand("cloud:v", seeing, fake.Fail(down), fake.Reply("never"))
	p := routed(t, Config{}, v, cand("local:t", text, fake.Reply("t")), cand("other:v", seeing, fake.Reply("o"), fake.Reply("o2")))
	if r, err := ask(p, withImage("look")); err != nil || who(r) != "other:v" {
		t.Fatalf("%+v %v", r, err)
	}
	if r, err := ask(p, agent.UserText("hi")); err != nil || who(r) != "local:t" {
		t.Fatalf("%+v %v", r, err)
	}
	if r, err := ask(p, withImage("again")); err != nil || who(r) != "other:v" || v.Provider.(fake.Script).Remaining() != 1 {
		t.Fatalf("a model down was asked again: %+v %v", r, err)
	}
}

// A single candidate's answer names it too.
func TestOneCandidate(t *testing.T) {
	p := routed(t, Config{}, cand("a:m", text, fake.Reply("x")))
	if r, err := ask(p, agent.UserText("hi")); err != nil || r.Model != "m" || r.Provider != "a" || r.Switched != nil {
		t.Fatalf("%+v %v", r, err)
	}
	for _, cands := range [][]Candidate{nil, {{Name: "a", Provider: named("a")}}, {{Name: "a", Model: "m"}}, make([]Candidate, maxCandidates+1)} {
		if _, err := New(cands, Config{}); !errors.HasCode(err, agent.ErrProviderConfig) {
			t.Errorf("%d candidates: %v", len(cands), err)
		}
	}
}

// Whatever a Chooser says, an image never goes to a model that cannot
// see it; the agent works with the smallest window of those that write
// (audit 01/12).
func TestChooserCannotSendAnImageBlind(t *testing.T) {
	blind := cand("local:t", text, fake.Reply("never"))
	all := func(_, _ catalog.Set, cands []Candidate) []int { return []int{0, 1} }
	p := routed(t, Config{Choose: all}, blind, cand("cloud:v", seeing, fake.Reply("v")))
	if r, err := ask(p, withImage("look")); err != nil || who(r) != "cloud:v" || blind.Provider.(fake.Script).Remaining() != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	small := Candidate{Name: "s", Model: "m", Provider: fake.NewWithInfo(agent.ModelInfo{Name: "m", ContextWindow: 8000}), Caps: seeing}
	big := Candidate{Name: "b", Model: "m", Provider: fake.NewWithInfo(agent.ModelInfo{Name: "m", ContextWindow: 200000}), Caps: text}
	if w := routed(t, Config{}, big, small).Info().ContextWindow; w != 8000 {
		t.Fatalf("window %d", w)
	}
}

// A model down for an image call stays down for a text call: lists of
// one candidate keep the shared health too (audit 01/12).
func TestAListOfOneKeepsHealth(t *testing.T) {
	a := cand("cloud:a", seeing, fake.Fail(down), fake.Reply("never"))
	p := routed(t, Config{}, a, cand("local:b", text, fake.Reply("b")))
	if _, err := ask(p, withImage("look")); err == nil {
		t.Fatal("a down answered")
	}
	if r, err := ask(p, agent.UserText("hi")); err != nil || who(r) != "local:b" || a.Provider.(fake.Script).Remaining() != 1 {
		t.Fatalf("%+v %v", r, err)
	}
}
