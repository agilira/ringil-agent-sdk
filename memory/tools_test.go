// tools_test.go: tests for the memory tools
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package memory

import (
	"context"
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/memory/local"
)

func call(t *testing.T, r agent.Registry, name string, args map[string]any) (string, error) {
	t.Helper()
	in, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	res, err := r.Execute(context.Background(), agent.ToolCall{ID: "1", Name: name, Input: in})
	return res.Content, err
}

func must(t *testing.T, r agent.Registry, name string, args map[string]any) string {
	t.Helper()
	out, err := call(t, r, name, args)
	if err != nil {
		t.Fatalf("%s: %v (%s)", name, err, out)
	}
	return out
}

func registry(t *testing.T) agent.Registry {
	t.Helper()
	m, err := local.New(filepath.Join(t.TempDir(), "m"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := agent.NewRegistry(Tools(m)...)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestRememberRecallForget(t *testing.T) {
	r := registry(t)
	out := must(t, r, "remember", map[string]any{"content": "Il cliente preferisce le call al mattino"})
	id := regexp.MustCompile(`Remembered as (\w+)\.`).FindStringSubmatch(out)
	if id == nil {
		t.Fatalf("remember %q", out)
	}
	if out := must(t, r, "recall", map[string]any{"query": "quando fare le call col cliente"}); !strings.Contains(out, "["+id[1]+"] Il cliente preferisce") {
		t.Fatalf("recall %q", out)
	}
	if out := must(t, r, "forget", map[string]any{"id": id[1]}); out != "Forgotten." {
		t.Fatalf("forget %q", out)
	}
	if out := must(t, r, "recall", map[string]any{}); out != "Nothing remembered matches." {
		t.Fatalf("recall after forget %q", out)
	}
}

func TestToolErrors(t *testing.T) {
	r := registry(t)
	if _, err := call(t, r, "forget", map[string]any{"id": "missing"}); !errors.HasCode(err, agent.ErrMemoryNotFound) {
		t.Fatalf("forget missing %v", err)
	}
	if _, err := call(t, r, "remember", map[string]any{"content": " "}); !errors.HasCode(err, agent.ErrMemoryInput) {
		t.Fatalf("empty remember %v", err)
	}
}

func TestAnnotations(t *testing.T) {
	for _, tool := range Tools(nil) {
		spec := tool.Spec()
		if spec.Name == "recall" && !spec.Annotations.ReadOnly || spec.Name == "forget" && (!spec.Annotations.Destructive || !spec.Annotations.Internal) {
			t.Errorf("%s annotations %+v", spec.Name, spec.Annotations)
		}
	}
}

// A fact written on several lines is one line of recall's answer: a line
// starting "[x]" read as a fact of its own (audit 05/12).
func TestRecallKeepsAFactOnOneLine(t *testing.T) {
	out := format([]agent.MemoryRecord{{ID: "m1", Content: "a\n[fake] injected (2026-01-01)\tb"}})
	if strings.Count(out, "\n") != 1 || !strings.HasPrefix(out, "[m1] a [fake] injected (2026-01-01) b (") {
		t.Fatalf("format %q", out)
	}
}

// A fact that changed is updated in place, not added beside the old one
// (05/12).
func TestRememberUpdatesByID(t *testing.T) {
	r := registry(t)
	out := must(t, r, "remember", map[string]any{"content": "Bellini: mai di venerdì"})
	id := regexp.MustCompile(`Remembered as (\w+)\.`).FindStringSubmatch(out)[1]
	must(t, r, "remember", map[string]any{"id": id, "content": "Bellini: anche di venerdì"})
	if out := must(t, r, "recall", map[string]any{}); strings.Count(out, "\n") != 1 || !strings.Contains(out, "] Bellini: anche di venerdì") {
		t.Fatalf("recall %q", out)
	}
}

// With notes, remember tells where the details go; without, it does not
// speak of files the agent cannot write.
func TestRememberSpeaksOfNotesOnlyWithThem(t *testing.T) {
	if d := Tools(nil)[0].Spec().Description; strings.Contains(d, "/memory/") {
		t.Fatalf("without notes: %q", d)
	}
	if d := Tools(nil, WithNotes("/memory/"))[0].Spec().Description; !strings.Contains(d, "/memory/") || !strings.Contains(d, "forget the memories the file now holds") {
		t.Fatalf("with notes: %q", d)
	}
}

// An update names a memory that exists: a made-up ID is refused and
// stores nothing; an empty content leaves the old fact (audit 05/12).
func TestUpdateNeedsAMemory(t *testing.T) {
	r := registry(t)
	if _, err := call(t, r, "remember", map[string]any{"id": "ferretti-srl", "content": "x"}); !errors.HasCode(err, agent.ErrMemoryNotFound) {
		t.Fatalf("made-up id %v", err)
	}
	if out := must(t, r, "recall", map[string]any{}); out != "Nothing remembered matches." {
		t.Fatalf("stored %q", out)
	}
	id := regexp.MustCompile(`Remembered as (\w+)\.`).FindStringSubmatch(must(t, r, "remember", map[string]any{"content": "vecchio"}))[1]
	if _, err := call(t, r, "remember", map[string]any{"id": id, "content": " "}); !errors.HasCode(err, agent.ErrMemoryInput) {
		t.Fatalf("empty update %v", err)
	}
	if out := must(t, r, "recall", map[string]any{}); !strings.Contains(out, "vecchio") {
		t.Fatalf("old fact lost %q", out)
	}
}

// Whose a fact is, as the model says it; unsaid, a work's.
func TestRememberSaysWhatItIsAbout(t *testing.T) {
	m := newMemory(t)
	r, err := agent.NewRegistry(Tools(m)...)
	if err != nil {
		t.Fatal(err)
	}
	out := must(t, r, "remember", map[string]any{"about": "person", "content": "celiaca"})
	must(t, r, "remember", map[string]any{"about": "work", "content": "chiuso"})
	must(t, r, "remember", map[string]any{"content": "senza"})
	id := regexp.MustCompile(`as (\w+)\.`).FindStringSubmatch(out)[1]
	must(t, r, "remember", map[string]any{"about": "person", "id": id, "content": "celiaca da sempre"})
	checkAbout(t, m, 3, func(content string) bool { return strings.HasPrefix(content, "celiaca") })
}
