// providersrules_test.go: what ringil.yaml may say of a provider, and where it leads
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

const somewhere = "https://x.example/v1"

// some are n entries, or models, each of its own name.
func some[T any](n int, of func(name string) T) []T {
	out := make([]T, n)
	for i := range out {
		out[i] = of(fmt.Sprintf("n%d", i))
	}
	return out
}

func ownEntry(name string) providerEntry { return providerEntry{Name: name, Base: somewhere} }

func aModel(id string) modelEntry { return modelEntry{ID: id} }

// withModels is one's own provider, with these models.
func withModels(list ...modelEntry) providerEntry {
	p := ownEntry("mine")
	p.Models = list
	return p
}

func TestProviderTaken(t *testing.T) {
	for _, p := range []providerEntry{
		{Name: "openai"}, {Name: "openai", Kind: "openai", Key: "OPENAI_API_KEY"}, {Name: "openai", Key: "MY_KEY", Base: somewhere}, {Name: "chatgpt"},
		{Name: "openai", Key: "openai_api_key"}, // Windows reads variables in any case
		{Name: "ollama", Base: "http://nas:11434/v1"},
		ownEntry("mine"), ownEntry(strings.Repeat("a", 64)), ownEntry("0_a-b"),
		{Name: "mine", Kind: "anthropic"}, {Name: "mine", Kind: "gemini"}, {Name: "mine", Kind: "vertex"}, {Name: "mine", Kind: "ollama", Base: "http://nas:1"},
		{Name: "mine", Base: somewhere, Title: strings.Repeat("t", 64), Voice: strings.Repeat("v", 128)},
		withModels(some(64, aModel)...),
		withModels(modelEntry{ID: strings.Repeat("m", 256), Caps: []string{"text", "embed", "speech", "transcribe"}}),
		{Name: "mine", Kind: "gemini", Models: []modelEntry{{ID: "m", Caps: []string{"speech"}}}},
		{Name: "google", Models: []modelEntry{{ID: "m", Caps: []string{"embed"}}}},
		{Name: "anthropic", Models: []modelEntry{{ID: "m", Caps: []string{"text", "images"}}}},
	} {
		if err := (&config{Providers: []providerEntry{p}}).checkProviders(); err != nil {
			t.Errorf("%+v: %v", p, err)
		}
	}
	if err := (&config{Providers: some(64, ownEntry)}).checkProviders(); err != nil {
		t.Errorf("64 of them: %v", err)
	}
}

// Each refusal says what is wrong, and with which provider.
func TestSecurityProviderRefused(t *testing.T) {
	for _, c := range []struct {
		p    providerEntry
		want string
	}{
		{ownEntry(""), "provider names are 1-64"}, {ownEntry("Mine"), "provider names are 1-64"}, {ownEntry("-a"), "provider names are 1-64"},
		{ownEntry("a\n"), "provider names are 1-64"}, {ownEntry(strings.Repeat("a", 65)), "provider names are 1-64"},
		{providerEntry{Name: "mine", Kind: "cohere", Base: somewhere}, "providers.mine: kind is openai (compatible), anthropic"},
		{providerEntry{Name: "mine"}, "providers.mine: not a native provider (anthropic, azure, "},
		{providerEntry{Name: "mine", Kind: "ollama"}, "one of your own needs its base"},
		{providerEntry{Name: "mine", Base: somewhere, Key: "OPENAI_API_KEY"}, "key OPENAI_API_KEY is a native provider's key (openai's): use openai"},
		{providerEntry{Name: "mine", Base: somewhere, Key: "ringil_api_key"}, "is a native provider's key; give this one's its own name"},
		{providerEntry{Name: "mine", Base: somewhere, Key: "a key"}, "providers.mine: key is not a valid variable name"},
		{providerEntry{Name: "openai", Kind: "anthropic"}, "a native provider keeps its kind (openai)"},
		{providerEntry{Name: "chatgpt", Key: "K"}, "it signs in (ringil login chatgpt)"}, {providerEntry{Name: "chatgpt", Base: somewhere}, "it signs in (ringil login chatgpt)"},
		{providerEntry{Name: "openai", Key: "DEEPSEEK_API_KEY"}, "key DEEPSEEK_API_KEY is another provider's key"},
		{providerEntry{Name: "openai", Base: somewhere}, "another base needs its key, even OPENAI_API_KEY"},
		{providerEntry{Name: "mine", Base: somewhere, Title: strings.Repeat("t", 65)}, "a title is at most 64"},
		{providerEntry{Name: "mine", Base: somewhere, Title: "a\x1b[31m"}, "a title is at most 64"},
		{providerEntry{Name: "mine", Base: somewhere, Voice: strings.Repeat("v", 129)}, "at most 64 models, and a voice"},
		{withModels(some(65, aModel)...), "at most 64 models"},
		{withModels(aModel("a"), aModel("a")), "providers.mine: a twice"},
		{withModels(aModel(" ")), "a model's id is 1-256"}, {withModels(aModel(strings.Repeat("m", 257))), "a model's id is 1-256"}, {withModels(aModel("a\nb")), `a model's id is 1-256 characters of text: "a\nb"`},
		{withModels(modelEntry{ID: "m", Caps: []string{"text", "smell"}}), "providers.mine: m: no capability smell"},
		{providerEntry{Name: "mine", Kind: "anthropic", Models: []modelEntry{{ID: "m", Caps: []string{"speech"}}}}, "mine speaks anthropic, which has no embedding or audio models"},
		{providerEntry{Name: "anthropic", Models: []modelEntry{{ID: "m", Caps: []string{"text", "transcribe"}}}}, "anthropic speaks anthropic"},
		{providerEntry{Name: "azure"}, "params: {resource: <resource>}"},
		{providerEntry{Name: "openai", Params: map[string]string{"a": "b"}}, "params are the parts of a native's address"},
		{providerEntry{Name: "azure", Key: "K", Base: somewhere, Params: map[string]string{"resource": "r"}}, "a base of its own, or its params; not both"},
	} {
		if err := (&config{Providers: []providerEntry{c.p}}).checkProviders(); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: %v, want %q", c.p, err, c.want)
		}
	}
	for want, list := range map[string][]providerEntry{"at most 64": some(65, ownEntry), "mine twice": {ownEntry("mine"), ownEntry("mine")}} {
		if err := (&config{Providers: list}).checkProviders(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%d: %v, want %q", len(list), err, want)
		}
	}
}

// An address holds nothing of a person's, and is the web's.
func TestSecurityProviderBase(t *testing.T) {
	for base, good := range map[string]bool{
		somewhere: true, "http://nas:11434/v1": true, "https://[::1]:1/": true,
		"ftp://x.example/": false, "x.example/v1": false, "https://": false, "https:///v1": false, "https://a:b@x.example/": false,
		"https://x.example/?key=a": false, "https://x.example/#a": false, "https://x.example/%zz": false, "file:///etc/passwd": false,
	} {
		err := checkProvider(providerEntry{Name: "mine", Base: base})
		if (err == nil) != good || err != nil && !(strings.Contains(err.Error(), "providers.mine: base is") && strings.Contains(err.Error(), "an http:// or https:// address")) {
			t.Errorf("%s: %v", base, err)
		}
	}
}

// Where requests go: the entry over the native, field by field, and the
// list only at the native's own address.
func TestEndpointOfAProvider(t *testing.T) {
	n, _ := native("openai")
	f := &config{Providers: []providerEntry{
		{Name: "openai", Key: "MY_KEY", Base: n.Base + "/"}, {Name: "deepseek", Key: "K", Base: somewhere},
		{Name: "nas", Kind: "ollama", Base: "http://nas:1/v1"}, {Name: "mine", Base: somewhere, Key: "MINE"}, {Name: "claude", Kind: "anthropic"},
	}}
	for name, want := range map[string]endpoint{
		"openai":   {name: "openai", kind: "openai", base: n.Base, keyName: "MY_KEY", listURL: strings.TrimRight(n.Base, "/") + "/models"},
		"deepseek": {name: "deepseek", kind: "openai", base: somewhere, keyName: "K"},
		"nas":      {name: "nas", kind: "openai", base: "http://nas:1/v1", ollama: true},
		"mine":     {name: "mine", kind: "openai", base: somewhere, keyName: "MINE"},
		"claude":   {name: "claude", kind: "anthropic"},
	} {
		if got, err := f.endpointNamed(name); err != nil || got != want {
			t.Errorf("%s: %+v %v\nwant %+v", name, got, err, want)
		}
	}
	if got, err := f.endpointNamed("anthropic"); err != nil || got.keyName != "ANTHROPIC_API_KEY" || got.kind != "anthropic" {
		t.Errorf("a native with no entry: %+v %v", got, err)
	}
	if _, err := f.endpointNamed("none"); err == nil || !strings.Contains(err.Error(), "no provider none: a native one (anthropic, ") {
		t.Error(err)
	}
}

func TestKeysOfNatives(t *testing.T) {
	for name, owner := range map[string]string{"OPENAI_API_KEY": "openai", "openai_api_key": "openai", "RINGIL_API_KEY": "", "MINE": "", "": ""} {
		if got := keyOwner(name); got != owner {
			t.Errorf("%q is of %q, want %q", name, got, owner)
		}
		if got := nativeKey(name); got != (owner != "" || name == "RINGIL_API_KEY") {
			t.Errorf("%q a native's: %v", name, got)
		}
	}
	if names := nativeNames(); !slices.IsSorted(names) || len(names) != len(natives.Providers) || !slices.Contains(names, "ollama") {
		t.Errorf("%q", names)
	}
}

// What is written in ringil.yaml is read back the same, each field.
func TestProvidersWrittenAndRead(t *testing.T) {
	list := []providerEntry{
		{Name: "b", Title: "B: the \"one\"", Kind: "gemini", Base: somewhere, Key: "K", Voice: "v", Params: map[string]string{"region": "eu"},
			Models: []modelEntry{{ID: "z", Caps: []string{"text", "images"}, OnlyChosen: true}, {ID: "a"}}},
		{Name: "a"},
	}
	out, err := yaml.Marshal(providersYAML(list))
	if err != nil {
		t.Fatal(err)
	}
	var back interface{}
	if err := yaml.Unmarshal(out, &back); err != nil {
		t.Fatal(err)
	}
	if got := providersFrom(back); !reflect.DeepEqual(got, list) {
		t.Errorf("%s\nread back %+v\nwant %+v", out, got, list)
	}
	if !strings.Contains(string(out), "caps: [text, images]") || strings.Contains(string(out), "false") || strings.Contains(string(out), `""`) {
		t.Errorf("%s", out)
	}
	if got := providersYAML(nil); got != nil {
		t.Errorf("none: %v", got)
	}
}

// A file written by hand may hold anything: what is not of its shape is
// left out, and nothing stops.
func TestProvidersReadFromAnything(t *testing.T) {
	for _, v := range []interface{}{nil, "a", 3, map[string]interface{}{"name": "a"}} {
		if got := providersFrom(v); len(got) != 0 {
			t.Errorf("%v: %+v", v, got)
		}
	}
	got := providersFrom([]interface{}{"a", map[string]interface{}{
		"name": 3, "base": "b", "params": map[string]interface{}{"a": "b", "c": 4}, "models": []interface{}{nil, map[string]interface{}{"id": "m", "caps": []interface{}{"text", 5, true}, "only_chosen": "yes"}},
	}})
	want := []providerEntry{{}, {Base: "b", Params: map[string]string{"a": "b"}, Models: []modelEntry{{}, {ID: "m", Caps: []string{"text", "5"}}}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%+v\nwant %+v", got, want)
	}
}
