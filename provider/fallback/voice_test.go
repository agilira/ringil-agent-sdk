// voice_test.go
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package fallback

import (
	"context"
	"io"
	"strings"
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

func TestSpeechStreamHandsOver(t *testing.T) {
	sy, err := Synthesizer([]agent.Synthesizer{&mouth{err: down}, &mouth{}}, []string{"a", "b"}, Config{})
	if err != nil {
		t.Fatal(err)
	}
	audio, mime, err := agent.SpeechStream(context.Background(), sy, "hi")
	if err != nil || mime != "audio/mpeg" {
		t.Fatalf("%q %v", mime, err)
	}
	if got, err := io.ReadAll(audio); err != nil || string(got) != "ok" {
		t.Fatalf("%q %v", got, err)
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

// 03/12: Each hands any kind of model over as a chain does (a search
// service): the first that does not answer cools down, the next answers;
// a refused request stays with the first.
func TestEachHandsOver(t *testing.T) {
	type svc struct{ name string }
	list := []*svc{{"a"}, {"b"}}
	var switched []agent.ModelSwitch
	e, err := NewEach(list, []string{"a", "b"}, Config{OnSwitch: func(s agent.ModelSwitch) { switched = append(switched, s) }})
	if err != nil {
		t.Fatal(err)
	}
	var tried []string
	err = e.Try(context.Background(), func(i int) error {
		tried = append(tried, list[i].name)
		if i == 0 {
			return errors.New(agent.ErrProviderRate, "quota")
		}
		return nil
	})
	if err != nil || strings.Join(tried, ",") != "a,b" || len(switched) != 1 || switched[0].From != "a" {
		t.Fatalf("%v %v %+v", err, tried, switched)
	}
	tried = nil
	_ = e.Try(context.Background(), func(i int) error { tried = append(tried, list[i].name); return nil })
	if strings.Join(tried, ",") != "b" {
		t.Fatalf("a cooling down was asked first: %v", tried)
	}
	if _, err := NewEach(list, []string{"a"}, Config{}); err == nil {
		t.Error("a name missing")
	}
}

type warmEar struct {
	ear
	warmed int
}

func (w *warmEar) Warm(context.Context) { w.warmed++ }

// Warm reaches the first model, the one that answers; never the others.
func TestVoiceWarmsTheFirst(t *testing.T) {
	a, b := &warmEar{}, &warmEar{}
	tr, err := Transcriber([]agent.Transcriber{a, b}, []string{"x:a", "y:b"}, Config{})
	if err != nil {
		t.Fatal(err)
	}
	agent.Warm(context.Background(), tr)
	if a.warmed != 1 || b.warmed != 0 {
		t.Fatalf("warmed %d %d", a.warmed, b.warmed)
	}
}
