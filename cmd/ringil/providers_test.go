// providers_test.go: which API and which key each model gets
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/agilira/orpheus/pkg/orpheus"
	"go.yaml.in/yaml/v4"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/catalog"
	"github.com/agilira/ringil-agent-sdk/provider/anthropic"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/provider/openai"
)

// claude records the Anthropic config the CLI builds, and the key its
// KeyFunc reads.
func claude(h *harness) (*anthropic.Config, *string) {
	var got anthropic.Config
	key := "none"
	h.c.newAnthropic = func(cfg anthropic.Config) (agent.Provider, error) {
		got = cfg
		if cfg.KeyFunc != nil {
			key, _ = cfg.KeyFunc(context.Background())
		}
		return h.script, nil
	}
	return &got, &key
}

func env(h *harness, vars map[string]string) {
	h.c.getenv = func(k string) string { return vars[k] }
}

// A provider is chosen by name; each sends its own key to its own
// endpoint and no other (found live 21/11: the Anthropic key went to the
// OpenAI-compatible router).
func TestAnthropicMainModel(t *testing.T) {
	h := newHarness(t, "", fake.Reply("ciao"))
	cfg, key := claude(h)
	env(h, map[string]string{"RINGIL_MODEL": "claude-haiku-5-5", "OPENAI_API_KEY": "main", "ANTHROPIC_API_KEY": "sk-ant"})
	if code := h.run("--provider", "anthropic", "--no-tools", "run", "hi"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if cfg.Model != "claude-haiku-5-5" || cfg.BaseURL != "" || *key != "sk-ant" {
		t.Fatalf("config %+v, key %q", *cfg, *key)
	}
	h = newHarness(t, "", fake.Reply("ciao"))
	cfg, key = claude(h)
	env(h, map[string]string{"RINGIL_PROVIDER": "anthropic", "RINGIL_MODEL": "m", "MY_KEY": "mine", "ANTHROPIC_API_KEY": "default"})
	writeProfiles(t, h.dir, `{"providers":{"anthropic":{"base":"https://gw.example.com","key_env":"MY_KEY"}}}`)
	if code := h.run("--no-tools", "run", "hi"); code != exitOK || *key != "mine" || cfg.BaseURL != "https://gw.example.com" {
		t.Fatalf("exit %d, key %q, base %q: %s", code, *key, cfg.BaseURL, h.err)
	}
}

// Every built-in provider resolves to its documented endpoint and key;
// an entry of ringil.yaml adds one, or changes a built-in's base or key.
func TestBuiltinAndOwnProviders(t *testing.T) {
	f := &config{Providers: []providerEntry{
		{Name: "vllm", Base: "https://vllm.lan/v1", Key: "VLLM_KEY"},
		{Name: "gateway", Kind: providerAnthropic, Base: "https://gw.example.com"},
		{Name: "open", Base: "http://127.0.0.1:8000/v1"},
		{Name: "deepseek", Key: "TEAM_DEEPSEEK"},
		{Name: "own-ollama", Kind: providerOllama, Base: "http://gpu.lan:11434/v1"},
	}}
	for name, want := range map[string]endpoint{
		"google":     {"google", providerGemini, "https://generativelanguage.googleapis.com/v1beta", "GEMINI_API_KEY", false, ""},
		"moonshot":   {"moonshot", providerOpenAI, "https://api.moonshot.ai/v1", "MOONSHOT_API_KEY", false, ""},
		"xai":        {"xai", providerOpenAI, "https://api.x.ai/v1", "XAI_API_KEY", false, ""},
		"mistral":    {"mistral", providerOpenAI, "https://api.mistral.ai/v1", "MISTRAL_API_KEY", false, ""},
		"ollama":     {"ollama", providerOpenAI, ollamaBase, "", true, ""},
		"chatgpt":    {"chatgpt", providerChatGPT, "", "", false, ""},
		"vllm":       {"vllm", providerOpenAI, "https://vllm.lan/v1", "VLLM_KEY", false, ""},
		"gateway":    {"gateway", providerAnthropic, "https://gw.example.com", "", false, ""},
		"open":       {"open", providerOpenAI, "http://127.0.0.1:8000/v1", "", false, ""},
		"deepseek":   {"deepseek", providerOpenAI, "https://api.deepseek.com", "TEAM_DEEPSEEK", false, ""},
		"own-ollama": {"own-ollama", providerOpenAI, "http://gpu.lan:11434/v1", "", true, ""},
	} {
		got, err := f.endpointNamed(name)
		got.listURL = "" // below
		if err != nil || got != want {
			t.Errorf("%s: %+v %v", name, got, err)
		}
	}
	if err := f.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"google": "https://generativelanguage.googleapis.com/v1beta/models?pageSize=1000",
		"xai": "https://api.x.ai/v1/models", "deepseek": "https://api.deepseek.com/models", "vllm": "", "chatgpt": ""} {
		if got, _ := f.endpointNamed(name); got.listURL != want {
			t.Errorf("%s lists at %q", name, got.listURL)
		}
	}
	if _, err := f.endpointNamed("nowhere"); err == nil {
		t.Fatal("an unknown provider resolved")
	}
}

// Four OpenAI-compatible providers side by side: the main model on one,
// a role on another, each with its own key.
func TestManyCompatibleProviders(t *testing.T) {
	for role, want := range map[string]string{"": "https://a.test/v1 m a", "coder": "https://api.deepseek.com deepseek-chat ds",
		"glm": "https://api.z.ai/api/paas/v4 glm z", "other": "https://b.test/v1 x b"} {
		h := newHarness(t, "", fake.Reply("ok"))
		env(h, map[string]string{"A_KEY": "a", "B_KEY": "b", "DEEPSEEK_API_KEY": "ds", "ZAI_API_KEY": "z"})
		writeProfiles(t, h.dir, `{"models":["a:m"],"providers":{"a":{"base":"https://a.test/v1","key_env":"A_KEY"},"b":{"base":"https://b.test/v1","key_env":"B_KEY"}},
			"profiles":{"coder":{"models":["deepseek:deepseek-chat"]},"glm":{"models":["zai:glm"]},"other":{"models":["b:x"]}}}`)
		args := []string{"--no-tools", "run", "hi"}
		if role != "" {
			args = append([]string{"--profile", role}, args...)
		}
		if code := h.run(args...); code != exitOK {
			t.Fatalf("%s: exit %d: %s", role, code, h.err)
		}
		if got := h.config.BaseURL + " " + h.config.Model + " " + h.key(t); got != want {
			t.Errorf("%s: %q, want %q", role, got, want)
		}
	}
}

// A role on Anthropic, the main model elsewhere: Anthropic's endpoint and
// key, never the main ones.
func TestAnthropicRole(t *testing.T) {
	for body, want := range map[string]string{
		`{"profiles":{"claude":{"models":["anthropic:claude-haiku-5-5"]}}}`:                                                                        " claude-haiku-5-5 sk-ant",
		`{"providers":{"team":{"kind":"anthropic","key_env":"TEAM_KEY"}},"profiles":{"claude":{"models":["team:claude-haiku-5-5"]}}}`:              " claude-haiku-5-5 team",
		`{"providers":{"gw":{"kind":"anthropic","base":"https://gw.example.com","key_env":"TEAM_KEY"}},"profiles":{"claude":{"models":["gw:c"]}}}`: "https://gw.example.com c team",
	} {
		h := newHarness(t, "", fake.Reply("ok"))
		cfg, key := claude(h)
		env(h, map[string]string{"RINGIL_PROVIDER": "openrouter", "RINGIL_MODEL": "m", "OPENROUTER_API_KEY": "main",
			"ANTHROPIC_API_KEY": "sk-ant", "TEAM_KEY": "team"})
		writeProfiles(t, h.dir, body)
		if code := h.run("--profile", "claude", "--no-tools", "run", "hi"); code != exitOK {
			t.Fatalf("%s: exit %d: %s", body, code, h.err)
		}
		if got := cfg.BaseURL + " " + cfg.Model + " " + *key; got != want {
			t.Errorf("%s: %q, want %q", body, got, want)
		}
	}
}

// A role on the main provider stays on the main endpoint and key.
func TestRoleOnTheMainProvider(t *testing.T) {
	h := newHarness(t, "", fake.Reply("ok"))
	writeProfiles(t, h.dir, `{"profiles":{"same":{"models":["openai:other"]}}}`)
	if code := h.run("--profile", "same", "--no-tools", "run", "hi"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.config.BaseURL != "https://api.openai.com/v1" || h.config.Model != "other" || h.key(t) != "k" {
		t.Fatalf("config %+v", h.config)
	}
}

func TestProvidersChecked(t *testing.T) {
	for body, want := range map[string]string{
		`{"models":["gemini:m"]}`:                                                          "gemini: not a native provider",
		`{"profiles":{"x":{"models":["cohere:m"]}}}`:                                       "no provider cohere",
		`{"base":"https://x.test/v1"}`:                                                     "base and key_env are gone: name a provider",
		`{"profiles":{"x":{"key_env":"K"}}}`:                                               "profiles.x: base and key_env are gone",
		`{"speech":{"model":"t","base":"https://x.test/v1"}}`:                              "speech: base and key_env are gone",
		`{"providers":{"gemini":{"base":"https://gemini/v1","key_env":"GEMINI_API_KEY"}}}`: "is a native provider's key",
		`{"providers":{"my-azure":{"base":"https://x.openai.azure.com/openai/v1","key_env":"AZURE_OPENAI_API_KEY"}}}`: "is a native provider's key (azure's): use azure",
		`{"providers":{"mine":{"base":"https://mine/v1","key_env":"RINGIL_API_KEY"}}}`:                                "is a native provider's key",
		`{"providers":{"openrouter":{"base":"https://gw.internal/v1"}}}`:                                              "another base needs its key",
		`{"providers":{"chatgpt":{"base":"https://other.example/v1"}}}`:                                               "at its own address and with no key",
		`{"providers":{"openrouter":{"key_env":"OPENAI_API_KEY"}}}`:                                                   "is another provider's key",
		`{"providers":{"ollama":{"key_env":"OPENAI_API_KEY"}}}`:                                                       "is another provider's key",
		`{"providers":{"google":{"base":"https://x.test/v1","key_env":"DEEPSEEK_API_KEY"}}}`:                          "is another provider's key",
		`{"providers":{"mine":{"base":"https://x.test/v1","key_env":"openai_api_key"}}}`:                              "is a native provider's key",
	} {
		h := newHarness(t, "", fake.Reply("ok"))
		writeProfiles(t, h.dir, body)
		if code := h.run("--no-tools", "run", "hi"); code == exitOK || !strings.Contains(h.err.String(), want) {
			t.Errorf("%s: exit %d: %s", body, code, h.err)
		}
	}
	h := newHarness(t, "", fake.Reply("ok"))
	env(h, map[string]string{"ANTHROPIC_API_KEY": "k"})
	claude(h)
	h.c.newEmbedder = func(openai.Config) (agent.Embedder, error) { t.Fatal("an embedder at Anthropic"); return nil, nil }
	writeProfiles(t, h.dir, `{"providers":[{"name":"anthropic","models":[{"id":"m"},{"id":"e","caps":["embed"]}]}]}`)
	if code := h.run("run", "hi"); code == exitOK || !strings.Contains(h.err.String(), "no embedding or audio models") {
		t.Fatalf("exit %d: %s", code, h.err)
	}
}

// Audit 23/11: a role on its own provider runs without a main one.
func TestRoleWithoutAMainProvider(t *testing.T) {
	h := newHarness(t, "", fake.Reply("ok"))
	env(h, map[string]string{"LAN_KEY": "lk"})
	writeProfiles(t, h.dir, `{"providers":{"lan":{"base":"http://localhost:9/v1","key_env":"LAN_KEY"}},"profiles":{"local":{"models":["lan:x"]}}}`)
	if code := h.run("--profile", "local", "--no-tools", "run", "hi"); code != exitOK || h.config.BaseURL != "http://localhost:9/v1" || h.key(t) != "lk" {
		t.Fatalf("exit %d, %+v: %s", code, h.config, h.err)
	}
}

// Each audio model gets its own provider's endpoint and key: the first
// provider that has one, in order (audit 23/11: no test held it); one at
// a provider without an audio API is passed over.
func TestAudioKeysGoToTheirProviders(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{`{"providers":[{"name":"a","base":"https://a.test/v1","key":"A_KEY","models":[{"id":"m"},{"id":"tts","caps":["speech"]}]}]}`, "https://a.test/v1 tts a"},
		{`{"providers":[{"name":"a","base":"https://a.test/v1","key":"A_KEY","models":[{"id":"m"}]},{"name":"openai","models":[{"id":"tts","caps":["speech"]}]}]}`, "https://api.openai.com/v1 tts oai"},
		{`{"providers":[{"name":"openai","models":[{"id":"tts","caps":["speech"]}]},{"name":"a","base":"https://a.test/v1","key":"A_KEY","models":[{"id":"tts2","caps":["speech"]}]}]}`, "https://api.openai.com/v1 tts oai"},
		{`{"providers":[{"name":"anthropic","models":[{"id":"m"}]},{"name":"openai","models":[{"id":"tts","caps":["speech"]}]}]}`, "https://api.openai.com/v1 tts oai"},
	} {
		h := newHarness(t, "")
		env(h, map[string]string{"A_KEY": "a", "OPENAI_API_KEY": "oai", "ANTHROPIC_API_KEY": "ant"})
		writeProfiles(t, h.dir, tc.body)
		loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
			res, err := h.c.resolver(ctx)
			if err != nil {
				return err
			}
			list := h.c.audioConfigs(ctx, res, catalog.Speech)
			if len(list) == 0 {
				t.Errorf("%s: no speech", tc.body)
				return nil
			}
			cfg := list[0].cfg
			k, _ := cfg.KeyFunc(context.Background())
			if got := cfg.BaseURL + " " + cfg.Model + " " + k; got != tc.want {
				t.Errorf("%s: %q, want %q", tc.body, got, tc.want)
			}
			return nil
		})
	}
	h := newHarness(t, "")
	env(h, map[string]string{"ANTHROPIC_API_KEY": "ant"})
	writeProfiles(t, h.dir, `{"providers":[{"name":"anthropic","models":[{"id":"m"}]}]}`)
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		res, _ := h.c.resolver(ctx)
		if len(h.c.audioConfigs(ctx, res, catalog.Speech)) > 0 {
			t.Error("speech at Anthropic, with its key")
		}
		return nil
	})
}

// Regression: audioConfigs skips a keyless/unreachable first provider so
// GET /v1/audio never advertises broken voice and fallback works cleanly.
func TestAudioConfigsSkipsUnreachableFirst(t *testing.T) {
	h := newHarness(t, "")
	env(h, map[string]string{"OPENAI_API_KEY": "oai"})
	writeProfiles(t, h.dir, `{"providers":[{"name":"a","base":"https://a.test/v1","key":"MISSING_KEY","models":[{"id":"tts1","caps":["speech"]}]},{"name":"openai","models":[{"id":"tts2","caps":["speech"]}]}]}`)
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		res, err := h.c.resolver(ctx)
		if err != nil {
			return err
		}
		list := h.c.audioConfigs(ctx, res, catalog.Speech)
		if len(list) != 1 || list[0].cfg.Model != "tts2" {
			t.Fatalf("expected only reachable openai:tts2, got %+v", list)
		}
		return nil
	})

	h2 := newHarness(t, "")
	env(h2, map[string]string{})
	writeProfiles(t, h2.dir, `{"providers":[{"name":"a","base":"https://a.test/v1","key":"MISSING_KEY","models":[{"id":"tts1","caps":["speech"]}]}]}`)
	loaded(t, h2.c, nil, func(ctx *orpheus.Context) error {
		res, _ := h2.c.resolver(ctx)
		if got := h2.c.audioConfigs(ctx, res, catalog.Speech); len(got) != 0 {
			t.Fatalf("expected empty audioConfigs when no provider has a key, got %+v", got)
		}
		return nil
	})
}

// 02/12: Cloudflare, Azure and Bedrock take a part of their address in
// params; the address and the list are composed with it, a missing or
// bad one is refused, and only these natives take params.
func TestNativeParams(t *testing.T) {
	f := &config{Providers: []providerEntry{
		{Name: "azure", Params: map[string]string{"resource": "my-res"}},
		{Name: "cloudflare", Params: map[string]string{"account": "0123abcd"}},
		{Name: "bedrock", Params: map[string]string{"region": "eu-west-1"}},
	}}
	if err := f.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string][2]string{
		"azure":      {"https://my-res.openai.azure.com/openai/v1", "https://my-res.openai.azure.com/openai/v1/models"},
		"cloudflare": {"https://api.cloudflare.com/client/v4/accounts/0123abcd/ai/v1", "https://api.cloudflare.com/client/v4/accounts/0123abcd/ai/models/search?per_page=100"},
		"bedrock":    {"https://bedrock-mantle.eu-west-1.api.aws/v1", "https://bedrock-mantle.eu-west-1.api.aws/v1/models"},
	} {
		ep, err := f.endpointNamed(name)
		if err != nil || ep.base != want[0] || ep.listURL != want[1] {
			t.Errorf("%s: %+v %v", name, ep, err)
		}
	}
}

// A missing or bad part, params where none are wanted, or both params and
// a base of its own: refused.
func TestNativeParamsRefused(t *testing.T) {
	for _, bad := range []providerEntry{
		{Name: "azure"},
		{Name: "azure", Params: map[string]string{"resource": "evil.example"}},
		{Name: "azure", Params: map[string]string{"resource": "r", "region": "x"}},
		{Name: "azure", Params: map[string]string{"resource": "r"}, Base: "https://proxy.example/v1", Key: "AZURE_OPENAI_API_KEY"},
		{Name: "openai", Params: map[string]string{"resource": "r"}},
		{Name: "mine", Base: "https://x.example/v1", Params: map[string]string{"resource": "r"}},
	} {
		if err := checkProvider(bad); err == nil {
			t.Errorf("taken: %+v", bad)
		}
	}
	// named but not in the file: no part, no address
	if _, err := (&config{}).endpointNamed("bedrock"); err == nil {
		t.Error("bedrock resolved without its region")
	}
	// another base of its own replaces the composed one
	own := &config{Providers: []providerEntry{{Name: "azure", Base: "https://proxy.example/v1", Key: "AZURE_OPENAI_API_KEY"}}}
	if ep, err := own.endpointNamed("azure"); err != nil || ep.base != "https://proxy.example/v1" || ep.listURL != "" {
		t.Errorf("own base: %+v %v", ep, err)
	}
}

// params survive ringil.yaml: written in flow, read back the same.
func TestParamsYAML(t *testing.T) {
	list := []providerEntry{{Name: "azure", Params: map[string]string{"resource": "my-res"}}}
	out, err := yaml.Marshal(providersYAML(list))
	if err != nil || !strings.Contains(string(out), "params: {resource: my-res}") {
		t.Fatalf("%s %v", out, err)
	}
	var back interface{}
	if err := yaml.Unmarshal(out, &back); err != nil {
		t.Fatal(err)
	}
	if got := providersFrom(back); len(got) != 1 || got[0].Params["resource"] != "my-res" {
		t.Errorf("read back %+v", got)
	}
}

// Audit 02/12: verifying a native's parts keeps the file's entry (its own
// key's name); one's own provider is the body whole; no body, the file's.
func TestVerifyEntry(t *testing.T) {
	f := &config{Providers: []providerEntry{{Name: "azure", Key: "AZURE_KEY_PROD", Params: map[string]string{"resource": "r"}}}}
	e, ok := verifyEntry(f, "azure", verifyIn{Params: map[string]string{"resource": "s"}})
	if !ok || e.Key != "AZURE_KEY_PROD" || e.Params["resource"] != "s" {
		t.Errorf("native: %+v %v", e, ok)
	}
	f.Providers = append(f.Providers, e)
	if ep, err := f.endpointNamed("azure"); err == nil && ep.keyName != "AZURE_KEY_PROD" {
		t.Errorf("key %s", ep.keyName)
	}
}

// One's own provider is the verify body whole; no body, the file's entry.
func TestVerifyEntryOwn(t *testing.T) {
	f := &config{Providers: []providerEntry{{Name: "azure", Params: map[string]string{"resource": "r"}}}}
	if e, ok := verifyEntry(f, "mine", verifyIn{Base: "https://x.example/v1"}); !ok || e.Base != "https://x.example/v1" || e.Key != "" {
		t.Errorf("own: %+v %v", e, ok)
	}
	if _, ok := verifyEntry(f, "azure", verifyIn{}); ok {
		t.Error("an empty body replaced the file's entry")
	}
}

// Audit 02/12: a list kept at one address is not another's (Azure's
// other resource); one kept before lists said their address still is.
func TestSavedListingByBase(t *testing.T) {
	dir := t.TempDir()
	c := &cli{dataDir: func() (string, error) { return dir, nil }}
	c.saveListing("azure", "https://a.openai.azure.com/openai/v1", catalog.FormatOpenAI, []byte(`{"data":[{"id":"m"}]}`))
	if got, ok := c.savedListing("azure", "https://a.openai.azure.com/openai/v1"); !ok || len(got) != 1 {
		t.Errorf("same address: %v %v", got, ok)
	}
	if _, ok := c.savedListing("azure", "https://b.openai.azure.com/openai/v1"); ok {
		t.Error("another resource got the list")
	}
	c.saveListing("xai", "", catalog.FormatOpenAI, []byte(`{"data":[{"id":"g"}]}`))
	if _, ok := c.savedListing("xai", "https://api.x.ai/v1"); !ok {
		t.Error("a list without its address was lost")
	}
}

// Azure lists the models it offers; a chat takes a deployment's name: its
// verify proposes none, and says the user adds them (audit 02/12).
func TestAzureModelsByHand(t *testing.T) {
	listed := []catalog.Listed{{ID: "gpt-4o-2024-08-06"}}
	v := (&cli{}).verified("azure", endpoint{}, listed, false, catalog.Known{})
	if !v.ByHand || len(v.Models) != 0 || len(v.Defaults) != 0 {
		t.Fatalf("%+v", v)
	}
	if v := (&cli{}).verified("openai", endpoint{}, listed, false, catalog.Known{}); v.ByHand || len(v.Models) != 1 {
		t.Fatalf("openai %+v", v)
	}
}

// googleServer answers as Google's API would, to the key "g" alone, and
// keeps the paths asked.
func googleServer(t *testing.T) (*httptest.Server, *[]string) {
	t.Helper()
	var mu sync.Mutex
	paths := &[]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		*paths = append(*paths, r.URL.Path)
		mu.Unlock()
		if r.Header.Get("x-goog-api-key") != "g" || r.Header.Get("Authorization") != "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, geminiReady)
	}))
	t.Cleanup(srv.Close)
	return srv, paths
}

// googleHarness has Google at srv, with a model for text, one for
// speech, one for embeddings.
func googleHarness(t *testing.T, srv *httptest.Server) *harness {
	t.Helper()
	h := newHarness(t, "")
	env(h, map[string]string{"GEMINI_API_KEY": "g"})
	writeProfiles(t, h.dir, `{"providers":[{"name":"google","base":"`+srv.URL+`","key":"GEMINI_API_KEY","models":[{"id":"gemini-x","caps":["text"]},{"id":"gemini-x-tts","caps":["speech"]},{"id":"gemini-embedding-2","caps":["embed"]}]}]}`)
	return h
}

// 02/12: Google speaks its own API: a run and its memory's embeddings go
// there, with Google's key.
func TestGoogleRunsOnItsOwnAPI(t *testing.T) {
	srv, paths := googleServer(t)
	h := googleHarness(t, srv)
	if code := h.run("--no-tools", "--allow-http", "run", "hi"); code != exitOK || !strings.Contains(h.out.String(), "ready") {
		t.Fatalf("exit %d: %s %s", code, h.out.String(), h.err)
	}
	if !slices.Contains(*paths, "/interactions") || !slices.Contains(*paths, "/models/gemini-embedding-2:batchEmbedContents") {
		t.Errorf("paths %v", *paths)
	}
}

// Its voice and its embedder are Google's own.
func TestGoogleVoiceAndMemory(t *testing.T) {
	srv, _ := googleServer(t)
	h := googleHarness(t, srv)
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		res, _ := h.c.resolver(ctx)
		list := h.c.audioConfigs(ctx, res, catalog.Speech)
		if len(list) != 1 || !list[0].gemini || list[0].cfg.Model != "gemini-x-tts" {
			t.Fatalf("speech %+v", list)
		}
		if s, err := list[0].synthesizer(); err != nil || s == nil {
			t.Errorf("synthesizer %v", err)
		}
		e, err := h.c.embedder(ctx)
		if err != nil || e == nil || e.Model() != "gemini-embedding-2" {
			t.Errorf("embedder %v %v", e, err)
		}
		return nil
	})
}

// One's own provider may speak Google's API, at Google's address when it
// gives none.
func TestOwnGeminiProvider(t *testing.T) {
	f := &config{Providers: []providerEntry{{Name: "mine", Kind: providerGemini, Key: "MINE_KEY", Models: []modelEntry{{ID: "gemini-x", Caps: []string{"text", "embed"}}}}}}
	if err := f.Validate(); err != nil {
		t.Fatal(err)
	}
	if ep, err := f.endpointNamed("mine"); err != nil || ep.kind != providerGemini || ep.base != "" {
		t.Errorf("%+v %v", ep, err)
	}
	f.Providers[0].Kind = "bard"
	if err := f.Validate(); err == nil {
		t.Error("an unknown kind")
	}
}

// 02/12: a Vertex model answers on Vertex's generateContent, with the key
// in Google's header.
func TestVertexRuns(t *testing.T) {
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		if r.Header.Get("x-goog-api-key") != "v" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, `data: {"candidates":[{"content":{"role":"model","parts":[{"text":"ready"}]},"finishReason":"STOP"}]}`+"\n\n")
	}))
	defer srv.Close()
	h := newHarness(t, "")
	env(h, map[string]string{"VX_KEY": "v"})
	writeProfiles(t, h.dir, `{"providers":[{"name":"vertex","base":"`+srv.URL+`","key":"VX_KEY","models":[{"id":"gemini-x","caps":["text"]}]}]}`)
	if code := h.run("--no-tools", "--no-memory", "--allow-http", "run", "hi"); code != exitOK || !strings.Contains(h.out.String(), "ready") || path != "/publishers/google/models/gemini-x:streamGenerateContent" {
		t.Fatalf("exit %d %s: %s %s", code, path, h.out.String(), h.err)
	}
}

// Regression: c.voice caches the transcriber while the resolved model list
// is unchanged (preserving fallback cooldowns across HTTP requests) and
// rebuilds it when the config changes.
func TestVoiceCachesTranscriberUntilConfigChanges(t *testing.T) {
	srv1, _ := googleServer(t)
	srv2, _ := googleServer(t)
	h := newHarness(t, "")
	env(h, map[string]string{"GEMINI_API_KEY": "g"})
	writeProfiles(t, h.dir, `{"providers":[{"name":"google","base":"`+srv1.URL+`","key":"GEMINI_API_KEY","models":[{"id":"gemini-x","caps":["text","transcribe"]}]}]}`)
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		v := h.c.voice(ctx)
		t1, err := v.Transcriber(context.Background())
		if err != nil || t1 == nil {
			t.Fatalf("first: %v %v", t1, err)
		}
		t2, err := v.Transcriber(context.Background())
		if err != nil || t2 != t1 {
			t.Fatalf("expected cached transcriber pointer, got %p vs %p (%v)", t1, t2, err)
		}
		next := *h.c.conf()
		next.Providers = append([]providerEntry(nil), next.Providers...)
		next.Providers[0].Base = srv2.URL
		h.c.settings.current.Store(&next)
		t3, err := v.Transcriber(context.Background())
		if err != nil || t3 == nil || t3 == t1 {
			t.Fatalf("expected rebuilt transcriber after config change, got %p vs %p (%v)", t1, t3, err)
		}
		return nil
	})
}
