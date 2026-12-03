// security_test.go: the fake provider's boundaries under arbitrary input
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package fake_test

import (
	"context"
	"sync"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

// FuzzScript: whatever the steps, a script answers each in order, then
// refuses, never panics; the requests it keeps are copies the caller
// cannot change.
func FuzzScript(f *testing.F) {
	f.Add("ciao", "echo", `{"a":1}`, "q")
	f.Add("", "", "not json", "")
	f.Fuzz(func(t *testing.T, text, tool, input, query string) {
		s := fake.New(fake.Reply(text), fake.Call(tool, input), fake.Step{Searches: []agent.Part{agent.SearchPart(query, nil)}})
		req := &agent.Request{Messages: []agent.Message{agent.UserText(text)}}
		for range 3 {
			if _, err := s.Generate(context.Background(), req, nil); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := s.Generate(context.Background(), req, nil); err == nil {
			t.Fatal("a script past its steps answered")
		}
		got := s.Requests()
		got[0].Messages[0].Parts = nil
		if len(s.Requests()[0].Messages[0].Parts) == 0 {
			t.Fatal("a kept request was changed from outside")
		}
	})
}

// A script is safe for concurrent use: each step goes to one caller.
func TestScriptConcurrent(t *testing.T) {
	steps := make([]fake.Step, 50)
	for i := range steps {
		steps[i] = fake.Reply("x")
	}
	s := fake.New(steps...)
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() { _, _ = s.Generate(context.Background(), &agent.Request{}, nil) })
	}
	wg.Wait()
	if s.Remaining() != 0 || len(s.Requests()) != 50 {
		t.Fatalf("remaining %d, requests %d", s.Remaining(), len(s.Requests()))
	}
}
