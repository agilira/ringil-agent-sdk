// keychecks_test.go: what each key answered last
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
	"github.com/agilira/ringil-agent-sdk/secrets"
)

// A key's last answer is kept by its fingerprint, on disk: a new key
// starts unknown, the key itself is never written.
func TestKeyChecks(t *testing.T) {
	dir := t.TempDir()
	k := &keyChecks{}
	at := func() string { return filepath.Join(dir, "key-checks.json") }
	if got := k.state(at, "X_KEY", "secret-one"); got != "" {
		t.Fatalf("unknown at first: %q", got)
	}
	k.note(at, "X_KEY", "secret-one", keyGood)
	k.note(at, "Y_KEY", "secret-two", keyBad)
	fresh := &keyChecks{} // read again from the disk
	if fresh.state(at, "X_KEY", "secret-one") != keyGood || fresh.state(at, "Y_KEY", "secret-two") != keyBad {
		t.Fatalf("%+v", fresh.seen)
	}
	if fresh.state(at, "X_KEY", "secret-three") != "" || fresh.state(at, "Y_KEY", "secret-one") != "" {
		t.Error("another key, or the same under another name, is not known")
	}
	b, _ := os.ReadFile(at())
	if strings.Contains(string(b), "secret") || strings.Contains(string(b), "_KEY") {
		t.Errorf("written: %s", b)
	}
}

// The register is bounded: the oldest marks go first.
func TestKeyChecksBounded(t *testing.T) {
	at := func() string { return "" } // in memory only
	k := &keyChecks{}
	for i := range maxKeyChecks + 10 {
		k.note(at, "K", strings.Repeat("x", i+1), keyGood)
	}
	if len(k.seen) != maxKeyChecks || k.state(at, "K", "x") != "" || k.state(at, "K", strings.Repeat("x", maxKeyChecks+10)) != keyGood {
		t.Fatalf("%d", len(k.seen))
	}
	// on a clock that gives them all the same time (Windows), the same
	k2 := &keyChecks{last: 1 << 62}
	for i := range maxKeyChecks + 10 {
		k2.note(at, "K", strings.Repeat("x", i+1), keyGood)
	}
	if len(k2.seen) != maxKeyChecks || k2.state(at, "K", strings.Repeat("x", 10)) != "" || k2.state(at, "K", strings.Repeat("x", 11)) != keyGood {
		t.Fatal("not the oldest gone first")
	}
}

// A model's answer marks the key it was called with: an answer, good; the
// key refused, refused; a 403 (a model the key may not reach), the key not
// read, anything else (down, cut) says nothing of the key (audit 03/12).
func TestCheckedModelMarks(t *testing.T) {
	for _, c := range []struct {
		err  error
		want string
	}{
		{nil, keyGood},
		{errors.New(agent.ErrProviderAuth, "credential refused (401)"), keyBad},
		{errors.New(agent.ErrProviderAuth, "credential refused (403)"), ""},
		{errors.New(agent.ErrProviderAuth, "key source failed"), ""},
		{errors.New(agent.ErrProviderAuth, "key source returned no key"), ""},
		{errors.New(agent.ErrProviderUnavailable, "down"), ""},
		{context.Canceled, ""},
	} {
		var got, with string
		key := "first"
		m := checkedModel{Provider: answering{c.err}, key: func(context.Context) string { return key }, note: func(k, state string) { with, got = k, state }}
		_, _ = m.Generate(context.Background(), &agent.Request{}, nil)
		if got != c.want || (got != "" && with != "first") {
			t.Errorf("%v: %q with %q", c.err, got, with)
		}
	}
}

type answering struct{ err error }

func (a answering) Generate(context.Context, *agent.Request, agent.TextSink) (*agent.Response, error) {
	if a.err != nil {
		return nil, a.err
	}
	return &agent.Response{}, nil
}
func (answering) Info() agent.ModelInfo { return agent.ModelInfo{Name: "m"} }

// Google and xAI say a key refused with 400, in their own words; another
// 400 is not about the key.
func TestKeyNotValid(t *testing.T) {
	for body, want := range map[string]bool{
		`{"error":{"code":400,"message":"API key not valid. Please pass a valid API key.","details":[{"reason":"API_KEY_INVALID"}]}}`: true,
		`{"code":"invalid-argument","error":"Incorrect API key provided."}`:                                                           true,
		`{"error":"model is required"}`: false,
	} {
		if keyNotValid(strings.NewReader(body)) != want {
			t.Errorf("%s", body)
		}
	}
}

// A provider's check marks its key: refused, or good when the list
// answered for it now; not good from a list anyone gets (by its host,
// whatever the provider's name), nor one saved.
func TestNoteVerified(t *testing.T) {
	c := newCLI(nil, io.Discard, io.Discard)
	dir := t.TempDir()
	c.dataDir = func() (string, error) { return dir, nil }
	at := c.keyChecksPath
	c.noteVerified(providers.Endpoint{Name: "openai", KeyName: "OPENAI_API_KEY"}, "k1", false, nil)
	c.noteVerified(providers.Endpoint{Name: "mistral", KeyName: "MISTRAL_API_KEY"}, "k2", false, errors.New(errKeyRefused, "no"))
	c.noteVerified(providers.Endpoint{Name: "openrouter", KeyName: "OPENROUTER_API_KEY"}, "k3", false, nil)
	c.noteVerified(providers.Endpoint{Name: "groq", KeyName: "GROQ_API_KEY"}, "k4", true, nil)
	c.noteVerified(providers.Endpoint{Name: "myrouter", Base: "https://OpenRouter.ai/api/v1", KeyName: "MY_KEY"}, "k5", false, nil)
	m := c.keyMarks
	if m.state(at, "OPENAI_API_KEY", "k1") != keyGood || m.state(at, "MISTRAL_API_KEY", "k2") != keyBad ||
		m.state(at, "OPENROUTER_API_KEY", "k3") != "" || m.state(at, "GROQ_API_KEY", "k4") != "" || m.state(at, "MY_KEY", "k5") != "" {
		t.Fatalf("%+v", m.seen)
	}
}

// A model on this machine has its dot by whether its server listens: a
// server off, or not installed, is down (03/12).
func TestReachOf(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	up := "http://" + l.Addr().String() + "/v1"
	if got := reachOf(context.Background(), up); got != "up" {
		t.Errorf("listening: %q", got)
	}
	_ = l.Close()
	if got := reachOf(context.Background(), up); got != "down" {
		t.Errorf("closed: %q", got)
	}
	if got := reachOf(context.Background(), "::not an address"); got != "" {
		t.Errorf("no address: %q", got)
	}
}

// One's own provider remembered goes flat in the catalog, with its key's
// state.
func TestCustomViewJSON(t *testing.T) {
	b, err := json.Marshal(CustomView{customProvider: customProvider{Name: "x", Base: "http://h", Key: "K"}, KeySet: true, KeyCheck: keyGood})
	if err != nil || string(b) != `{"name":"x","base":"http://h","key":"K","key_set":true,"key_check":"ok"}` {
		t.Fatalf("%s %v", b, err)
	}
}

// A provider taking no key is dialled only on this machine: one elsewhere
// has no dot rather than a wrong one.
func TestReachOnlyHere(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	c := newCLI(nil, io.Discard, io.Discard)
	eps := []providers.Endpoint{{Name: "here", Kind: "openai", Base: "http://" + l.Addr().String() + "/v1"}, {Name: "there", Kind: "openai", Base: "http://192.0.2.1:8080/v1"}}
	out := make([]ProviderView, 2)
	c.keyViews(context.Background(), secrets.Map{}, eps, out)
	if out[0].Reach != "up" || out[1].Reach != "" {
		t.Fatalf("%+v", out)
	}
}

// atOnce runs everything it is given, never more than atOnceMax together.
func TestAtOnceBounded(t *testing.T) {
	var now, most, ran atomic.Int32
	do := make([]func(), 40)
	for i := range do {
		do[i] = func() {
			n := now.Add(1)
			for m := most.Load(); n > m && !most.CompareAndSwap(m, n); m = most.Load() {
			}
			time.Sleep(time.Millisecond)
			now.Add(-1)
			ran.Add(1)
		}
	}
	atOnce(do)
	if ran.Load() != 40 || most.Load() > atOnceMax || most.Load() < 2 {
		t.Fatalf("ran %d, at most %d together", ran.Load(), most.Load())
	}
}

// A panic in one is the caller's, after the others ended: the request's,
// recovered as any, not the server's (audit 04/12).
func TestAtOncePanicIsTheCallers(t *testing.T) {
	var ran atomic.Int32
	defer func() {
		if recover() == nil || ran.Load() != 3 {
			t.Fatalf("ran %d", ran.Load())
		}
	}()
	atOnce([]func(){func() { ran.Add(1) }, func() { ran.Add(1); panic("boom") }, func() { ran.Add(1) }})
}
