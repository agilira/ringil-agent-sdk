// fallback_test.go: other models when the main one does not answer
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus/pkg/orpheus"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/catalog"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/provider/openai"
)

// models gives each model its own script, and records the endpoints asked.
func models(h *harness, scripts map[string]fake.Script) *[]openai.Config {
	var asked []openai.Config
	h.c.newProvider = func(cfg openai.Config) (agent.Provider, error) {
		asked = append(asked, cfg)
		return scripts[cfg.Model], nil
	}
	return &asked
}

var unavailable = errors.New(agent.ErrProviderUnavailable, "down").AsRetryable()

// The main model down: the next of the list answers at once, and the
// terminal says so.
func TestFallbackAnswers(t *testing.T) {
	h := newHarness(t, "")
	env(h, map[string]string{"RINGIL_PROVIDER": "openai", "RINGIL_MODEL": "m", "OPENAI_API_KEY": "k", "DEEPSEEK_API_KEY": "dk"})
	main := fake.NewWithInfo(agent.ModelInfo{Name: "m"}, fake.Fail(unavailable))
	other := fake.NewWithInfo(agent.ModelInfo{Name: "deepseek-chat"}, fake.Reply("from deepseek"))
	asked := models(h, map[string]fake.Script{"m": main, "deepseek-chat": other})
	writeConfig(t, h.dir, "providers: [{name: openai, models: [{id: m}]}, {name: deepseek, models: [{id: deepseek-chat}]}]\n")
	if code := h.run("run", "x"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.out.String() != "from deepseek" || !strings.Contains(h.err.String(), "* openai:m did not answer") || !strings.Contains(h.err.String(), "trying deepseek:deepseek-chat") {
		t.Fatalf("out %q err %q", h.out, h.err)
	}
	if len(*asked) != 2 || (*asked)[1].BaseURL != "https://api.deepseek.com" || (*asked)[1].KeyFunc == nil {
		t.Fatalf("endpoints %+v", *asked)
	}
}

// Without a fallback, or with only models it cannot reach, the main
// model is alone: nothing changes.
func TestFallbackOnlyWhenReachable(t *testing.T) {
	h := newHarness(t, "")
	env(h, map[string]string{"RINGIL_PROVIDER": "openai", "RINGIL_MODEL": "m", "OPENAI_API_KEY": "k"})
	asked := models(h, map[string]fake.Script{"m": fake.New(fake.Reply("ok"))})
	writeConfig(t, h.dir, "providers: [{name: openai, models: [{id: m}]}, {name: deepseek, models: [{id: deepseek-chat}]}]\n")
	if code := h.run("run", "x"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if len(*asked) != 1 || !strings.Contains(h.err.String(), "no key for deepseek, left out") {
		t.Fatalf("%d endpoints, err %q", len(*asked), h.err)
	}
}

// A request the model refuses is not sent to another.
func TestFallbackKeepsRequestErrors(t *testing.T) {
	h := newHarness(t, "")
	env(h, map[string]string{"RINGIL_PROVIDER": "openai", "RINGIL_MODEL": "m", "OPENAI_API_KEY": "k", "DEEPSEEK_API_KEY": "dk"})
	other := fake.New(fake.Reply("never"))
	models(h, map[string]fake.Script{"m": fake.New(fake.Fail(errors.New(agent.ErrProviderInput, "bad"))), "d": other})
	writeConfig(t, h.dir, "providers: [{name: openai, models: [{id: m}]}, {name: deepseek, models: [{id: d}]}]\n")
	if code := h.run("run", "x"); code == exitOK || other.Remaining() != 1 {
		t.Fatalf("exit %d, the request went to the fallback", code)
	}
}

func TestModelsChecked(t *testing.T) {
	for _, f := range []*config{
		{Profiles: map[string]profile{"p": {Models: []string{"no-colon"}}}},
		{Profiles: map[string]profile{"p": {Models: []string{"openai:"}}}},
		{Providers: providersOf("nowhere:m")},
		{Profiles: map[string]profile{"p": {Models: []string{"nowhere:m"}}}},
		{Providers: []providers.Entry{{Name: "openai", Models: []providers.Model{{ID: " "}}}}},
	} {
		if err := f.Validate(); err == nil {
			t.Errorf("%+v accepted", f)
		}
	}
}

// A role with its own model sends its conversations nowhere else unless
// it lists its own fallback.
func TestFallbackOfARole(t *testing.T) {
	h := newHarness(t, "")
	env(h, map[string]string{"RINGIL_PROVIDER": "openai", "RINGIL_MODEL": "m", "OPENAI_API_KEY": "k", "DEEPSEEK_API_KEY": "dk"})
	writeConfig(t, h.dir, "providers: [{name: openai, models: [{id: m}]}, {name: deepseek, models: [{id: d}]}]\nprofiles:\n  p:\n    models: [openai:own]\n")
	asked := models(h, map[string]fake.Script{"own": fake.New(fake.Reply("ok")), "d": fake.New()})
	if code := h.run("--profile", "p", "run", "x"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if len(*asked) != 1 || (*asked)[0].Model != "own" {
		t.Fatalf("the role's conversation reached %+v", *asked)
	}
}

// fileModel is the file's main model's name.
func fileModel(f *config) string {
	list := f.listed()
	if len(list) == 0 {
		return ""
	}
	return list[0].Model
}

// providersOf is the providers list of models given as provider:model,
// in order, as the migration makes it.
func providersOf(entries ...string) []providers.Entry {
	var out []providers.Entry
	for _, e := range entries {
		m, err := providers.ParseRef(e)
		if err != nil {
			panic(err)
		}
		i := slices.IndexFunc(out, func(p providers.Entry) bool { return p.Name == m.Provider })
		if i < 0 {
			out, i = append(out, providers.Entry{Name: m.Provider}), len(out)
		}
		out[i].Models = append(out[i].Models, providers.Model{ID: m.Model})
	}
	return out
}

// --provider and --model choose the main model; the list follows it,
// without it twice.
func TestMainModelRules(t *testing.T) {
	for _, tc := range []struct {
		env  map[string]string
		args []string
		want string
	}{
		{map[string]string{}, nil, "openai:m,deepseek:d"},
		{map[string]string{"RINGIL_MODEL": "other"}, nil, "openai:other,openai:m,deepseek:d"},
		{map[string]string{"RINGIL_PROVIDER": "openai"}, nil, "openai:m,deepseek:d"},
		{map[string]string{}, []string{"--provider", "deepseek", "--model", "d"}, "deepseek:d,openai:m"},
		{map[string]string{}, []string{"--provider", "deepseek"}, "error"},
	} {
		h := newHarness(t, "")
		vars := map[string]string{"OPENAI_API_KEY": "k", "DEEPSEEK_API_KEY": "dk"}
		for k, v := range tc.env {
			vars[k] = v
		}
		env(h, vars)
		writeConfig(t, h.dir, "models: [openai:m, deepseek:d]\n")
		var got string
		loaded(t, h.c, tc.args, func(ctx *orpheus.Context) error {
			res, err := h.c.resolver(ctx)
			if err != nil {
				return err
			}
			list, err := h.c.runModels(ctx, res)
			if err != nil {
				got = "error"
				return nil
			}
			names := make([]string, len(list))
			for i, m := range list {
				names[i] = m.String()
			}
			got = strings.Join(names, ",")
			return nil
		})
		if got != tc.want {
			t.Errorf("%v %v: %s, want %s", tc.env, tc.args, got, tc.want)
		}
	}
}

// The model chosen for a chat answers first, the list after it as
// reserve; one the run does not have is never reached: the list's first answers.
func TestChosenModelGoesFirst(t *testing.T) {
	for chosen, want := range map[string]string{
		"":                 "openai:m,deepseek:d,ollama:q:8b",
		"deepseek:d":       "deepseek:d,openai:m,ollama:q:8b",
		"ollama:q:8b":      "ollama:q:8b,openai:m,deepseek:d",
		"openai:m":         "openai:m,deepseek:d,ollama:q:8b",
		"deepseek: d":      "deepseek:d,openai:m,ollama:q:8b",
		"anthropic:claude": "openai:m,deepseek:d,ollama:q:8b",
		"deepseek:D":       "openai:m,deepseek:d,ollama:q:8b",
	} {
		h := newHarness(t, "")
		env(h, map[string]string{"OPENAI_API_KEY": "k", "DEEPSEEK_API_KEY": "dk"})
		writeConfig(t, h.dir, "models: [openai:m, deepseek:d, ollama:q:8b]\n")
		h.c.chosenModel = chosen
		var got string
		loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
			res, err := h.c.resolver(ctx)
			if err != nil {
				return err
			}
			list, err := h.c.runModels(ctx, res)
			if err != nil {
				got = "error"
				return nil
			}
			names := make([]string, len(list))
			for i, m := range list {
				names[i] = m.String()
			}
			got = strings.Join(names, ",")
			return nil
		})
		if got != want {
			t.Errorf("%q: %s, want %s", chosen, got, want)
		}
	}
}

// A profile kept on its own models stays on them whatever the chat
// chose: a model of the providers section is never reached.
func TestChosenModelStaysInTheProfile(t *testing.T) {
	h := newHarness(t, "")
	env(h, map[string]string{"OPENAI_API_KEY": "k", "DEEPSEEK_API_KEY": "dk"})
	writeConfig(t, h.dir, "models: [openai:m, deepseek:d]\nprofiles:\n  local:\n    models: [ollama:q, ollama:r]\n")
	for chosen, want := range map[string]string{"ollama:r": "ollama:r,ollama:q", "openai:m": "ollama:q,ollama:r", "": "ollama:q,ollama:r"} {
		h.c.chosenModel = chosen
		var got string
		loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
			p := h.c.conf().Profiles["local"]
			h.c.role = &p
			res, err := h.c.resolver(ctx)
			if err != nil {
				return err
			}
			list, err := h.c.runModels(ctx, res)
			if err != nil {
				return err
			}
			names := make([]string, len(list))
			for i, m := range list {
				names[i] = m.String()
			}
			got = strings.Join(names, ",")
			return nil
		})
		if got != want {
			t.Errorf("%q: %s, want %s", chosen, got, want)
		}
	}
}

// The settings of before the list are refused, saying where they went.
func TestOldModelSettingsSayWhereTheyWent(t *testing.T) {
	h := newHarness(t, "", fake.Reply("ok"))
	writeConfig(t, h.dir, "model: m\nprovider: openai\n")
	if code := h.run("run", "x"); code == exitOK || !strings.Contains(h.err.String(), "model and provider are gone: the providers list holds the models") {
		t.Fatalf("exit %d %q", code, h.err)
	}
}

// What a declared model is used for is the user's; what it sees, hears or
// reads (images, video, audio, PDF, its own web search) the catalog adds
// to, read live, never takes away: a list saved when the catalog knew
// less does not keep a model deaf (21/12: a model saved as [text] when
// the catalog had no audio); a sense declared for a model known only by a family's rule
// stays (an audit, 21/12: Ollama's llava, a Claude not listed yet).
func TestSensesAreTheCatalogs(t *testing.T) {
	h := newHarness(t, "")
	env(h, map[string]string{"OPENAI_API_KEY": "k", "OPENROUTER_API_KEY": "k"})
	writeConfig(t, h.dir, "providers:\n  - name: openai\n    models: [{id: gpt-image-9, caps: [image_gen]}]\n"+
		"  - name: openrouter\n    models: [{id: acme/unknown-1, caps: [text, images]}, {id: google/gemini-3.5-flash-lite, caps: [text]}]\n"+
		"  - name: ollama\n    models: [{id: \"llava:13b\", caps: [text, images]}, {id: \"qwen3:8b\", caps: [text, images, video]}]\n"+
		"  - name: anthropic\n    models: [{id: claude-future-9, caps: [text, images, pdf, web_search]}]\n")
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		for _, c := range []struct {
			m    providers.Ref
			want catalog.Set
		}{
			{providers.Ref{Provider: "openai", Model: "gpt-image-9"}, catalog.SetOf(catalog.ImageGen)},
			{providers.Ref{Provider: "openrouter", Model: "acme/unknown-1"}, catalog.SetOf(catalog.Text, catalog.Images)},
			{providers.Ref{Provider: "ollama", Model: "llava:13b"}, catalog.SetOf(catalog.Text, catalog.Images)},
			{providers.Ref{Provider: "ollama", Model: "qwen3:8b"}, catalog.SetOf(catalog.Text, catalog.Images, catalog.Video)},
			{providers.Ref{Provider: "anthropic", Model: "claude-future-9"}, catalog.SetOf(catalog.Text, catalog.Images, catalog.PDF, catalog.WebSearch)},
		} {
			if got := h.c.capsOf(c.m); got != c.want {
				t.Errorf("%v: %v, want %v", c.m, got.List(), c.want.List())
			}
		}
		// OpenRouter's list says the model hears: saved as [text], it hears
		hears := catalog.SetOf(catalog.Text, catalog.Images, catalog.Video, catalog.Audio)
		known := catalog.Known{OpenRouter: catalog.Modalities{"google/gemini-3.5-flash-lite": hears, "gemini-3.5-flash-lite": hears}}
		m := providers.Ref{Provider: "openrouter", Model: "google/gemini-3.5-flash-lite"}
		if got := h.c.conf().capsOf(known, m); got != hears {
			t.Errorf("%v: %v, want %v", m, got.List(), hears.List())
		}
		return nil
	})
}

// A voice model saved without capabilities is no text model: the catalog
// knows it does nothing ringil uses (an audit, 21/12: gpt-audio fell back
// to text); one it does not know still writes text.
func TestVoiceModelIsNoChat(t *testing.T) {
	h := newHarness(t, "")
	env(h, map[string]string{"OPENAI_API_KEY": "k"})
	writeConfig(t, h.dir, "providers:\n  - name: openai\n    models: [{id: gpt-audio-2}, {id: mystery-1}]\n")
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		if got := h.c.capsOf(providers.Ref{Provider: "openai", Model: "gpt-audio-2"}); got != 0 {
			t.Errorf("gpt-audio-2: %v", got.List())
		}
		if got := h.c.capsOf(providers.Ref{Provider: "openai", Model: "mystery-1"}); got != catalog.SetOf(catalog.Text) {
			t.Errorf("mystery-1: %v", got.List())
		}
		return nil
	})
}
