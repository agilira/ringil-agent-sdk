// ref_test.go: a model named with its provider, and Ollama's address
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package providers

import (
	"reflect"
	"testing"
)

func TestParseRef(t *testing.T) {
	for entry, want := range map[string]Ref{
		" ollama:qwen3:8b ":  {Provider: "ollama", Model: "qwen3:8b"},
		"openrouter: z-ai/g": {Provider: "openrouter", Model: "z-ai/g"},
		"no-colon":           {},
		":m":                 {},
		"openai: ":           {},
		"":                   {},
	} {
		got, err := ParseRef(entry)
		if got != want || (err != nil) != (want == Ref{}) {
			t.Errorf("%q: %+v, %v", entry, got, err)
		}
	}
	if got := (Ref{Provider: "ollama", Model: "qwen3:8b"}).String(); got != "ollama:qwen3:8b" {
		t.Errorf("said %q", got)
	}
}

func TestParseRefs(t *testing.T) {
	got, err := ParseRefs([]string{"b:1", "a:2"})
	if want := []Ref{{Provider: "b", Model: "1"}, {Provider: "a", Model: "2"}}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%+v, %v", got, err)
	}
	if got, err := ParseRefs([]string{"b:1", "no"}); err == nil || got != nil {
		t.Errorf("one wrong: %+v, %v", got, err)
	}
}

func TestOllamaAddress(t *testing.T) {
	for url, want := range map[string]string{
		"":                         OllamaBase,
		" / ":                      OllamaBase,
		"gpu.lan:11434":            "http://gpu.lan:11434/v1",
		"https://gpu.lan/":         "https://gpu.lan/v1",
		"http://gpu.lan:11434/v1/": "http://gpu.lan:11434/v1",
		"ftp://gpu.lan":            "",
		"http://u:p@gpu.lan":       "",
	} {
		if got, ok := OllamaAddress(url); got != want || ok != (want != "") {
			t.Errorf("%q: %q, %v", url, got, ok)
		}
	}
}
