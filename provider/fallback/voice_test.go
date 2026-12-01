// voice_test.go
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
)

type ear struct {
	errs []error
	said string
	n    int
}

func (e *ear) Transcribe(context.Context, []byte, string) (string, error) {
	e.n++
	if len(e.errs) > 0 {
		err := e.errs[0]
		e.errs = e.errs[1:]
		return "", err
	}
	return e.said, nil
}

type mouth struct{ err error }

func (m *mouth) Synthesize(context.Context, string) ([]byte, string, error) {
	if m.err != nil {
		return nil, "", m.err
	}
	return []byte("ok"), "audio/mpeg", nil
}

// A model that does not hear hands over and cools down.
func TestTranscriberHandsOver(t *testing.T) {
	clk := &clock{t: time.Unix(0, 0)}
	a, b := &ear{errs: []error{down}, said: "a"}, &ear{said: "b"}
	var told []agent.ModelSwitch
	tr, err := Transcriber([]agent.Transcriber{a, b}, []string{"x:a", "y:b"}, Config{Now: clk.now, OnSwitch: func(s agent.ModelSwitch) { told = append(told, s) }})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := tr.Transcribe(context.Background(), nil, "audio/ogg"); got != "b" || err != nil || len(told) != 1 || told[0].From != "x:a" {
		t.Fatalf("%q %v %+v", got, err, told)
	}
	if got, _ := tr.Transcribe(context.Background(), nil, "audio/ogg"); got != "b" || a.n != 1 {
		t.Fatalf("a not cooling down: %q, asked %d", got, a.n)
	}
}

// Audio a model refuses stays with it; one model is itself; a list
// without names or with a nil is refused.
func TestTranscriberRefusals(t *testing.T) {
	a, b := &ear{said: "a"}, &ear{said: "b"}
	bad := &ear{errs: []error{errors.New(agent.ErrProviderInput, "not audio")}}
	tr, _ := Transcriber([]agent.Transcriber{bad, b}, []string{"x:a", "y:b"}, Config{})
	if _, err := tr.Transcribe(context.Background(), nil, "audio/ogg"); !errors.HasCode(err, agent.ErrProviderInput) {
		t.Fatalf("a refused audio handed over: %v", err)
	}
	if one, _ := Transcriber([]agent.Transcriber{b}, []string{"y:b"}, Config{}); one != agent.Transcriber(b) {
		t.Fatal("one was wrapped")
	}
	for _, c := range []struct {
		ts    []agent.Transcriber
		names []string
	}{{nil, nil}, {[]agent.Transcriber{a}, nil}, {[]agent.Transcriber{nil, b}, []string{"a", "b"}}} {
		if _, err := Transcriber(c.ts, c.names, Config{}); !errors.HasCode(err, agent.ErrProviderConfig) {
			t.Errorf("%v: %v", c, err)
		}
	}
}

func TestSynthesizerHandsOver(t *testing.T) {
	sy, err := Synthesizer([]agent.Synthesizer{&mouth{err: down}, &mouth{}}, []string{"a", "b"}, Config{})
	if err != nil {
		t.Fatal(err)
	}
	if audio, mime, err := sy.Synthesize(context.Background(), "hi"); err != nil || string(audio) != "ok" || mime != "audio/mpeg" {
		t.Fatalf("%q %q %v", audio, mime, err)
	}
	sy, _ = Synthesizer([]agent.Synthesizer{&mouth{err: down}, &mouth{err: down}}, []string{"a", "b"}, Config{})
	if _, _, err := sy.Synthesize(context.Background(), "hi"); !errors.HasCode(err, agent.ErrProviderUnavailable) {
		t.Fatalf("%v", err)
	}
}

// A stand-in that cannot take the audio is passed and said; when none
// answers, nothing a failed model said comes back (audit 01/12).
func TestVoiceStandInsSaid(t *testing.T) {
	var told []agent.ModelSwitch
	a, b, c := &ear{errs: []error{down}}, &ear{errs: []error{errors.New(agent.ErrProviderInput, "no")}, said: "partial"}, &ear{said: "c"}
	tr, _ := Transcriber([]agent.Transcriber{a, b, c}, []string{"a", "b", "c"}, Config{OnSwitch: func(s agent.ModelSwitch) { told = append(told, s) }})
	if got, err := tr.Transcribe(context.Background(), nil, "audio/ogg"); got != "c" || err != nil || len(told) != 2 || told[1].From != "b" {
		t.Fatalf("%q %v %+v", got, err, told)
	}
	tr, _ = Transcriber([]agent.Transcriber{&ear{errs: []error{down}}, &partial{}}, []string{"a", "b"}, Config{})
	if got, err := tr.Transcribe(context.Background(), nil, "audio/ogg"); got != "" || err == nil {
		t.Fatalf("%q %v", got, err)
	}
}

// partial fails but says something.
type partial struct{}

func (partial) Transcribe(context.Context, []byte, string) (string, error) {
	return "half", errors.New(agent.ErrProviderInterrupted, "cut").AsRetryable()
}
