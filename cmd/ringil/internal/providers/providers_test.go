// providers_test.go: what ringil.yaml may say of a provider, and where it leads
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package providers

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

func ownEntry(name string) Entry { return Entry{Name: name, Base: somewhere} }

func aModel(id string) Model { return Model{ID: id} }

// withModels is one's own provider, with these models.
func withModels(list ...Model) Entry {
	p := ownEntry("mine")
	p.Models = list
	return p
}

func TestProviderTaken(t *testing.T) {
	for _, p := range []Entry{
		{Name: "openai"}, {Name: "openai", Kind: "openai", Key: "OPENAI_API_KEY"}, {Name: "openai", Key: "MY_KEY", Base: somewhere}, {Name: "chatgpt"},
		{Name: "openai", Key: "openai_api_key"}, // Windows reads variables in any case
		{Name: "ollama", Base: "http://nas:11434/v1"},
		ownEntry("mine"), ownEntry(strings.Repeat("a", 64)), ownEntry("0_a-b"),
		{Name: "mine", Kind: "anthropic"}, {Name: "mine", Kind: "gemini"}, {Name: "mine", Kind: "vertex"}, {Name: "mine", Kind: "ollama", Base: "http://nas:1"},
		{Name: "mine", Base: somewhere, Title: strings.Repeat("t", 64), Voice: strings.Repeat("v", 128)},
		withModels(some(64, aModel)...),
		withModels(Model{ID: strings.Repeat("m", 256), Caps: []string{"text", "embed", "speech", "transcribe"}}),
		{Name: "mine", Kind: "gemini", Models: []Model{{ID: "m", Caps: []string{"speech"}}}},
		{Name: "google", Models: []Model{{ID: "m", Caps: []string{"embed"}}}},
		{Name: "anthropic", Models: []Model{{ID: "m", Caps: []string{"text", "images"}}}},
	} {
		if err := (List{p}).Check(); err != nil {
			t.Errorf("%+v: %v", p, err)
		}
	}
	if err := List(some(64, ownEntry)).Check(); err != nil {
		t.Errorf("64 of them: %v", err)
	}
}

// Each refusal says what is wrong, and with which provider.
func TestSecurityProviderRefused(t *testing.T) {
	for _, c := range []struct {
		p    Entry
		want string
	}{
		{ownEntry(""), "provider names are 1-64"}, {ownEntry("Mine"), "provider names are 1-64"}, {ownEntry("-a"), "provider names are 1-64"},
		{ownEntry("a\n"), "provider names are 1-64"}, {ownEntry(strings.Repeat("a", 65)), "provider names are 1-64"},
		{Entry{Name: "mine", Kind: "cohere", Base: somewhere}, "providers.mine: kind is openai (compatible), anthropic"},
		{Entry{Name: "mine"}, "providers.mine: not a native provider (anthropic, azure, "},
		{Entry{Name: "mine", Kind: "ollama"}, "one of your own needs its base"},
		{Entry{Name: "mine", Base: somewhere, Key: "OPENAI_API_KEY"}, "key OPENAI_API_KEY is a native provider's key (openai's): use openai"},
		{Entry{Name: "mine", Base: somewhere, Key: "ringil_api_key"}, "is a native provider's key; give this one's its own name"},
		{Entry{Name: "mine", Base: somewhere, Key: "a key"}, "providers.mine: key is not a valid variable name"},
		{Entry{Name: "openai", Kind: "anthropic"}, "a native provider keeps its kind (openai)"},
		{Entry{Name: "chatgpt", Key: "K"}, "it signs in (ringil login chatgpt)"}, {Entry{Name: "chatgpt", Base: somewhere}, "it signs in (ringil login chatgpt)"},
		{Entry{Name: "openai", Key: "DEEPSEEK_API_KEY"}, "key DEEPSEEK_API_KEY is another provider's key"},
		{Entry{Name: "openai", Base: somewhere}, "another base needs its key, even OPENAI_API_KEY"},
		{Entry{Name: "mine", Base: somewhere, Title: strings.Repeat("t", 65)}, "a title is at most 64"},
		{Entry{Name: "mine", Base: somewhere, Title: "a\x1b[31m"}, "a title is at most 64"},
		{Entry{Name: "mine", Base: somewhere, Voice: strings.Repeat("v", 129)}, "at most 64 models, and a voice"},
		{withModels(some(65, aModel)...), "at most 64 models"},
		{withModels(aModel("a"), aModel("a")), "providers.mine: a twice"},
		{withModels(aModel(" ")), "a model's id is 1-256"}, {withModels(aModel(strings.Repeat("m", 257))), "a model's id is 1-256"}, {withModels(aModel("a\nb")), `a model's id is 1-256 characters of text: "a\nb"`},
		{withModels(Model{ID: "m", Caps: []string{"text", "smell"}}), "providers.mine: m: no capability smell"},
		{Entry{Name: "mine", Kind: "anthropic", Models: []Model{{ID: "m", Caps: []string{"speech"}}}}, "mine speaks anthropic, which has no embedding or audio models"},
		{Entry{Name: "anthropic", Models: []Model{{ID: "m", Caps: []string{"text", "transcribe"}}}}, "anthropic speaks anthropic"},
		{Entry{Name: "azure"}, "params: {resource: <resource>}"},
		{Entry{Name: "openai", Params: map[string]string{"a": "b"}}, "params are the parts of a native's address"},
		{Entry{Name: "azure", Key: "K", Base: somewhere, Params: map[string]string{"resource": "r"}}, "a base of its own, or its params; not both"},
	} {
		if err := (List{c.p}).Check(); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: %v, want %q", c.p, err, c.want)
		}
	}
	for want, list := range map[string][]Entry{"at most 64": some(65, ownEntry), "mine twice": {ownEntry("mine"), ownEntry("mine")}} {
		if err := List(list).Check(); err == nil || !strings.Contains(err.Error(), want) {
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
		err := CheckEntry(Entry{Name: "mine", Base: base})
		if (err == nil) != good || err != nil && !strings.Contains(err.Error(), "providers.mine: base is an http:// or https:// address") {
			t.Errorf("%s: %v", base, err)
		}
	}
}

// Where requests go: the entry over the native, field by field, and the
// list only at the native's own address.
func TestEndpointOfAProvider(t *testing.T) {
	n, _ := Native("openai")
	f := List{
		{Name: "openai", Key: "MY_KEY", Base: n.Base + "/"}, {Name: "deepseek", Key: "K", Base: somewhere},
		{Name: "nas", Kind: "ollama", Base: "http://nas:1/v1"}, {Name: "mine", Base: somewhere, Key: "MINE"}, {Name: "claude", Kind: "anthropic"},
	}
	for name, want := range map[string]Endpoint{
		"openai":   {Name: "openai", Kind: "openai", Base: n.Base, KeyName: "MY_KEY", ListURL: strings.TrimRight(n.Base, "/") + "/models"},
		"deepseek": {Name: "deepseek", Kind: "openai", Base: somewhere, KeyName: "K"},
		"nas":      {Name: "nas", Kind: "openai", Base: "http://nas:1/v1", Ollama: true},
		"mine":     {Name: "mine", Kind: "openai", Base: somewhere, KeyName: "MINE"},
		"claude":   {Name: "claude", Kind: "anthropic"},
	} {
		if got, err := f.At(name); err != nil || got != want {
			t.Errorf("%s: %+v %v\nwant %+v", name, got, err, want)
		}
	}
	if got, err := f.At("anthropic"); err != nil || got.KeyName != "ANTHROPIC_API_KEY" || got.Kind != "anthropic" {
		t.Errorf("a native with no entry: %+v %v", got, err)
	}
	if _, err := f.At("none"); err == nil || !strings.Contains(err.Error(), "no provider none: a native one (anthropic, ") {
		t.Error(err)
	}
}

func TestKeysOfNatives(t *testing.T) {
	for name, owner := range map[string]string{"OPENAI_API_KEY": "openai", "openai_api_key": "openai", "RINGIL_API_KEY": "", "MINE": "", "": ""} {
		if got := KeyOwner(name); got != owner {
			t.Errorf("%q is of %q, want %q", name, got, owner)
		}
		if got := NativeKey(name); got != (owner != "" || name == "RINGIL_API_KEY") {
			t.Errorf("%q a native's: %v", name, got)
		}
	}
	if names := nativeNames(); !slices.IsSorted(names) || len(names) != len(Natives.Providers) || !slices.Contains(names, "ollama") {
		t.Errorf("%q", names)
	}
}

// What is written in ringil.yaml is read back the same, each field.
func TestProvidersWrittenAndRead(t *testing.T) {
	list := []Entry{
		{Name: "b", Title: "B: the \"one\"", Kind: "gemini", Base: somewhere, Key: "K", Voice: "v", Params: map[string]string{"region": "eu"},
			Models: []Model{{ID: "z", Caps: []string{"text", "images"}, OnlyChosen: true}, {ID: "a"}}},
		{Name: "a"},
	}
	out, err := yaml.Marshal(YAML(list))
	if err != nil {
		t.Fatal(err)
	}
	var back interface{}
	if err := yaml.Unmarshal(out, &back); err != nil {
		t.Fatal(err)
	}
	if got := From(back); !reflect.DeepEqual(got, list) {
		t.Errorf("%s\nread back %+v\nwant %+v", out, got, list)
	}
	if !strings.Contains(string(out), "caps: [text, images]") || strings.Contains(string(out), "false") || strings.Contains(string(out), `""`) {
		t.Errorf("%s", out)
	}
	if got := YAML(nil); got != nil {
		t.Errorf("none: %v", got)
	}
}

// A file written by hand may hold anything: what is not of its shape is
// left out, and nothing stops.
func TestProvidersReadFromAnything(t *testing.T) {
	for _, v := range []interface{}{nil, "a", 3, map[string]interface{}{"name": "a"}} {
		if got := From(v); len(got) != 0 {
			t.Errorf("%v: %+v", v, got)
		}
	}
	got := From([]interface{}{"a", map[string]interface{}{
		"name": 3, "base": "b", "params": map[string]interface{}{"a": "b", "c": 4}, "models": []interface{}{nil, map[string]interface{}{"id": "m", "caps": []interface{}{"text", 5, true}, "only_chosen": "yes"}},
	}})
	want := []Entry{{}, {Base: "b", Params: map[string]string{"a": "b"}, Models: []Model{{}, {ID: "m", Caps: []string{"text", "5"}}}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%+v\nwant %+v", got, want)
	}
}

// 02/12: Cloudflare, Azure and Bedrock take a part of their address in
// params; the address and the list are composed with it, a missing or
// bad one is refused, and only these natives take params.
func TestNativeParams(t *testing.T) {
	f := List{
		{Name: "azure", Params: map[string]string{"resource": "my-res"}},
		{Name: "cloudflare", Params: map[string]string{"account": "0123abcd"}},
		{Name: "bedrock", Params: map[string]string{"region": "eu-west-1"}},
	}
	if err := f.Check(); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string][2]string{
		"azure":      {"https://my-res.openai.azure.com/openai/v1", "https://my-res.openai.azure.com/openai/v1/models"},
		"cloudflare": {"https://api.cloudflare.com/client/v4/accounts/0123abcd/ai/v1", "https://api.cloudflare.com/client/v4/accounts/0123abcd/ai/models/search?per_page=100"},
		"bedrock":    {"https://bedrock-mantle.eu-west-1.api.aws/v1", "https://bedrock-mantle.eu-west-1.api.aws/v1/models"},
	} {
		ep, err := f.At(name)
		if err != nil || ep.Base != want[0] || ep.ListURL != want[1] {
			t.Errorf("%s: %+v %v", name, ep, err)
		}
	}
}

// A missing or bad part, params where none are wanted, or both params and
// a base of its own: refused.
func TestNativeParamsRefused(t *testing.T) {
	for _, bad := range []Entry{
		{Name: "azure"},
		{Name: "azure", Params: map[string]string{"resource": "evil.example"}},
		{Name: "azure", Params: map[string]string{"resource": "r", "region": "x"}},
		{Name: "azure", Params: map[string]string{"resource": "r"}, Base: "https://proxy.example/v1", Key: "AZURE_OPENAI_API_KEY"},
		{Name: "openai", Params: map[string]string{"resource": "r"}},
		{Name: "mine", Base: "https://x.example/v1", Params: map[string]string{"resource": "r"}},
	} {
		if err := CheckEntry(bad); err == nil {
			t.Errorf("taken: %+v", bad)
		}
	}
	// named but not in the file: no part, no address
	if _, err := List(nil).At("bedrock"); err == nil {
		t.Error("bedrock resolved without its region")
	}
	// another base of its own replaces the composed one
	own := List{{Name: "azure", Base: "https://proxy.example/v1", Key: "AZURE_OPENAI_API_KEY"}}
	if ep, err := own.At("azure"); err != nil || ep.Base != "https://proxy.example/v1" || ep.ListURL != "" {
		t.Errorf("own base: %+v %v", ep, err)
	}
}

// params survive ringil.yaml: written in flow, read back the same.
func TestParamsYAML(t *testing.T) {
	list := []Entry{{Name: "azure", Params: map[string]string{"resource": "my-res"}}}
	out, err := yaml.Marshal(YAML(list))
	if err != nil || !strings.Contains(string(out), "params: {resource: my-res}") {
		t.Fatalf("%s %v", out, err)
	}
	var back interface{}
	if err := yaml.Unmarshal(out, &back); err != nil {
		t.Fatal(err)
	}
	if got := From(back); len(got) != 1 || got[0].Params["resource"] != "my-res" {
		t.Errorf("read back %+v", got)
	}
}

// Every built-in provider resolves to its documented endpoint and key;
// an entry of ringil.yaml adds one, or changes a built-in's base or key.
func TestBuiltinAndOwnProviders(t *testing.T) {
	f := List{
		{Name: "vllm", Base: "https://vllm.lan/v1", Key: "VLLM_KEY"},
		{Name: "gateway", Kind: Anthropic, Base: "https://gw.example.com"},
		{Name: "open", Base: "http://127.0.0.1:8000/v1"},
		{Name: "deepseek", Key: "TEAM_DEEPSEEK"},
		{Name: "own-ollama", Kind: Ollama, Base: "http://gpu.lan:11434/v1"},
	}
	for name, want := range map[string]Endpoint{
		"google":     {"google", Gemini, "https://generativelanguage.googleapis.com/v1beta", "GEMINI_API_KEY", false, ""},
		"moonshot":   {"moonshot", OpenAI, "https://api.moonshot.ai/v1", "MOONSHOT_API_KEY", false, ""},
		"xai":        {"xai", OpenAI, "https://api.x.ai/v1", "XAI_API_KEY", false, ""},
		"mistral":    {"mistral", OpenAI, "https://api.mistral.ai/v1", "MISTRAL_API_KEY", false, ""},
		"ollama":     {"ollama", OpenAI, OllamaBase, "", true, ""},
		"chatgpt":    {"chatgpt", ChatGPT, "", "", false, ""},
		"vllm":       {"vllm", OpenAI, "https://vllm.lan/v1", "VLLM_KEY", false, ""},
		"gateway":    {"gateway", Anthropic, "https://gw.example.com", "", false, ""},
		"open":       {"open", OpenAI, "http://127.0.0.1:8000/v1", "", false, ""},
		"deepseek":   {"deepseek", OpenAI, "https://api.deepseek.com", "TEAM_DEEPSEEK", false, ""},
		"own-ollama": {"own-ollama", OpenAI, "http://gpu.lan:11434/v1", "", true, ""},
	} {
		got, err := f.At(name)
		got.ListURL = "" // below
		if err != nil || got != want {
			t.Errorf("%s: %+v %v", name, got, err)
		}
	}
	if err := f.Check(); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"google": "https://generativelanguage.googleapis.com/v1beta/models?pageSize=1000",
		"xai": "https://api.x.ai/v1/models", "deepseek": "https://api.deepseek.com/models", "vllm": "", "chatgpt": ""} {
		if got, _ := f.At(name); got.ListURL != want {
			t.Errorf("%s lists at %q", name, got.ListURL)
		}
	}
	if _, err := f.At("nowhere"); err == nil {
		t.Fatal("an unknown provider resolved")
	}
}

func TestInProfiles(t *testing.T) {
	section := map[string]interface{}{
		"a": map[string]interface{}{"models": []interface{}{"openai:m"}},
		"b": map[string]interface{}{"models": []interface{}{"openai:m", "ollama:q"}},
		"c": "nothing",
	}
	for name, want := range map[string]bool{"openai": true, "ollama": true, "anthropic": false, "": false} {
		if got := InProfiles(section, name); got != want {
			t.Errorf("%q: %v", name, got)
		}
	}
	if InProfiles(nil, "openai") {
		t.Error("no section")
	}
}
