// cost_test.go: prices, dollar limits and the cost shown
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agilira/orpheus"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
	"github.com/agilira/ringil-agent-sdk/price"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

// testPrices is a list in OpenRouter's format, as the catalog gives it.
func testPrices(context.Context) (price.Table, error) {
	return price.Parse([]byte(`{"data":[
		{"id":"openai/gpt-5","pricing":{"prompt":"0.00000125","completion":"0.00001","input_cache_read":"0.000000125"}},
		{"id":"x-ai/grok-4.7","pricing":{"prompt":"0.000002","completion":"0.000006"}}]}`))
}

func usedStep(text string, input, output int) fake.Step {
	s := fake.Reply(text)
	s.Usage = agent.Usage{Input: input, Output: output}
	return s
}

// A model of the SDK's list is priced with no setting: the turn line
// shows what it cost.
func TestListPriceShown(t *testing.T) {
	h := newHarness(t, "", usedStep("ok", 1_000_000, 100_000))
	env(h, map[string]string{"RINGIL_PROVIDER": "openai", "RINGIL_MODEL": "gpt-5", "OPENAI_API_KEY": "k"})
	if code := h.run("run", "x"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if !strings.Contains(h.err.String(), "1000000 in / 100000 out tokens, $2.25]") {
		t.Fatalf("err %q", h.err)
	}
}

// ringil.yaml's price wins over the list; a model with neither shows no
// cost.
func TestConfiguredPrice(t *testing.T) {
	h := newHarness(t, "", usedStep("ok", 2_000_000, 0))
	writeConfig(t, h.dir, "prices:\n  m:\n    input: 0.5\n    output: 1\n")
	if code := h.run("run", "x"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if !strings.Contains(h.err.String(), "out tokens, $1.00]") {
		t.Fatalf("err %q", h.err)
	}
	h = newHarness(t, "", usedStep("ok", 2_000_000, 0))
	if code := h.run("run", "x"); code != exitOK || strings.Contains(h.err.String(), "$") {
		t.Fatalf("an unpriced model shows a cost: exit %d %q", code, h.err)
	}
}

// Audit 27/11: a price named as the vendor writes it (GPT-4.1) was never
// found, lookups being in the catalog's form (gpt-4-1).
func TestConfiguredPriceAnyCase(t *testing.T) {
	for _, name := range []string{`"GPT-4.1"`, "gpt-4-1", "Gpt-4-1"} {
		h := newHarness(t, "", usedStep("ok", 2_000_000, 0))
		env(h, map[string]string{"RINGIL_PROVIDER": "openai", "RINGIL_MODEL": "gpt-4.1", "OPENAI_API_KEY": "k"})
		h.c.prices = func(context.Context) (price.Table, error) { return price.Table{}, nil }
		writeConfig(t, h.dir, "prices:\n  "+name+":\n    input: 0.5\n    output: 1\n")
		if code := h.run("run", "x"); code != exitOK || !strings.Contains(h.err.String(), "out tokens, $1.00]") {
			t.Errorf("%s: exit %d %q", name, code, h.err)
		}
	}
	f := &config{Prices: map[string]priceEntry{"GPT-4.1": {Input: 1, Output: 2}, "gpt-4-1": {Input: 3, Output: 4}}}
	if err := f.Validate(); err == nil || !strings.Contains(err.Error(), "same model") {
		t.Fatalf("two prices of one model: %v", err)
	}
}

// --max-cost stops the prompt once it has cost that much: the call that
// crossed it is kept, the next one is not made.
func TestMaxCostStopsThePrompt(t *testing.T) {
	step := fake.Call("calculate", `{"a":2,"op":"*","b":21}`)
	step.Usage = agent.Usage{Input: 1_000_000}
	h := newHarness(t, "", step, step, fake.Reply("never"))
	env(h, map[string]string{"RINGIL_PROVIDER": "openai", "RINGIL_MODEL": "gpt-5", "OPENAI_API_KEY": "k"})
	if code := h.run("--max-cost", "$2", "run", "x"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if !strings.Contains(h.err.String(), "[max_cost, 2 model calls") || h.script.Remaining() != 1 {
		t.Fatalf("err %q, %d steps left", h.err, h.script.Remaining())
	}
}

func TestBadDollarFlag(t *testing.T) {
	for _, v := range []string{"-1", "abc", "Inf", "NaN"} {
		h := newHarness(t, "", fake.Reply("ok"))
		if code := h.run("--max-cost", v, "run", "x"); code == exitOK || !strings.Contains(h.err.String(), "US dollars") {
			t.Errorf("--max-cost %s: exit %d %q", v, code, h.err)
		}
	}
}

func TestCostSettingsChecked(t *testing.T) {
	for _, f := range []*config{
		{MaxCost: -1},
		{WorkflowCost: math.Inf(1)},
		{Prices: map[string]priceEntry{"m": {Input: -1}}},
		{Prices: map[string]priceEntry{"": {Input: 1}}},
	} {
		if err := f.Validate(); err == nil {
			t.Errorf("%+v accepted", f)
		}
	}
}

// The file's limits are used when no flag is given, and a cache price
// left out is the input price.
func TestCostSettingsFromTheFile(t *testing.T) {
	h := newHarness(t, "")
	env(h, map[string]string{})
	writeConfig(t, h.dir, "max_cost: 0.75\nworkflow_cost: 3\nprices:\n  m:\n    input: 2\n    output: 8\n")
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		mc, err := h.c.flagDollars(ctx, "max-cost")
		if err != nil || mc != 0.75 {
			t.Errorf("max-cost %v %v", mc, err)
		}
		b, err := h.c.workflowBudget(ctx)
		if err != nil || b.Cost != 3 {
			t.Errorf("workflow budget %+v %v", b, err)
		}
		if p, ok := h.c.priceOf(ctx.Context(), "m"); !ok || p.CacheRead != 2 || p.CacheWrite != 2 {
			t.Errorf("price %+v %v", p, ok)
		}
		return nil
	})
}

func TestUSD(t *testing.T) {
	for v, want := range map[float64]string{0.004: "$0.0040", 0.0000183: "$0.000018", 1e-15: "$0.0000000000", 0.01: "$0.01", 2.255: "$2.25", 12: "$12.00", 0: "$0.00"} {
		if got := usd(v); got != want {
			t.Errorf("usd(%v) = %s, want %s", v, got, want)
		}
	}
}

// A model of the list with a dotted name is found as its provider names
// it; a model on this machine costs nothing; OpenRouter is asked for its
// own cost.
func TestPricedEndpoints(t *testing.T) {
	h := newHarness(t, "", usedStep("ok", 1_000_000, 0))
	env(h, map[string]string{"RINGIL_PROVIDER": "xai", "RINGIL_MODEL": "grok-4.7", "XAI_API_KEY": "k"})
	if code := h.run("run", "x"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if !strings.Contains(h.err.String(), ", $2.00]") {
		t.Fatalf("grok: %q", h.err)
	}
	for base, free := range map[string]bool{"http://127.0.0.1:11434/v1": true, "http://localhost:8080/v1": true, "https://api.x.ai/v1": false} {
		if local(base) != free {
			t.Errorf("local(%s) = %v", base, !free)
		}
	}
	if !statesCost("https://openrouter.ai/api/v1") || statesCost("http://openrouter.ai/api/v1") || statesCost("https://router.requesty.ai/v1") {
		t.Error("only OpenRouter, over HTTPS, states its cost")
	}
}

// A dollar limit on a model with no price would never stop anything:
// refused, and said how to fix.
// A dollar limit on a model with no price is said, not refused: the
// spend is the person's (05/12).
func TestDollarLimitWithoutAPriceIsSaid(t *testing.T) {
	h := newHarness(t, "", fake.Reply("ok"))
	if code := h.run("--max-cost", "1", "run", "x"); code != exitOK || !strings.Contains(h.err.String(), "prices:") {
		t.Fatalf("exit %d %q", code, h.err)
	}
}

// When the list cannot be had, it is said once and the run goes on.
func TestPriceListDown(t *testing.T) {
	h := newHarness(t, "", fake.Reply("ok"))
	h.c.prices = func(context.Context) (price.Table, error) { return nil, errors.New("offline") }
	env(h, map[string]string{"RINGIL_PROVIDER": "openai", "RINGIL_MODEL": "gpt-5", "OPENAI_API_KEY": "k"})
	if code := h.run("run", "x"); code != exitOK || strings.Count(h.err.String(), "* prices:") != 1 {
		t.Fatalf("exit %d %q", code, h.err)
	}
}

func TestReadsPDF(t *testing.T) {
	for base, want := range map[string]bool{"https://api.openai.com/v1": true, "https://openrouter.ai/api/v1": true, "http://openrouter.ai/api/v1": false, "https://api.deepseek.com": false, "http://127.0.0.1:11434/v1": false} {
		if readsPDF(base) != want {
			t.Errorf("%s: %v", base, !want)
		}
	}
}

// A video goes inline only where the API takes it so: Google's, and
// OpenRouter's over https (C1a); never Z.ai's own, which takes links.
func TestTakesVideo(t *testing.T) {
	for _, c := range []struct {
		ep   providers.Endpoint
		want bool
	}{
		{providers.Endpoint{Kind: providers.Gemini}, true},
		{providers.Endpoint{Kind: providers.Vertex}, true},
		{providers.Endpoint{Kind: providers.OpenAI, Base: "https://openrouter.ai/api/v1"}, true},
		{providers.Endpoint{Kind: providers.OpenAI, Base: "http://openrouter.ai/api/v1"}, false},
		{providers.Endpoint{Kind: providers.OpenAI, Base: "https://api.z.ai/api/paas/v4"}, false},
		{providers.Endpoint{Kind: providers.Anthropic, Base: "https://openrouter.ai/api/v1"}, false},
	} {
		if takesVideo(c.ep) != c.want {
			t.Errorf("%+v: %v", c.ep, !c.want)
		}
	}
}

// What a run sees: a video only from a model that sees video served
// where its API takes it inline, never from its catalog alone (C1a).
func TestSeesVideoWhereItIsTaken(t *testing.T) {
	for conf, want := range map[string]seeing{
		"providers:\n  - name: openrouter\n    models: [{id: z-ai/glm-x, caps: [text, images, video]}]\n": {images: true, videos: true},
		"providers:\n  - name: zai\n    models: [{id: glm-x, caps: [text, images, video]}]\n":             {images: true},
		"providers:\n  - name: openrouter\n    models: [{id: some/text, caps: [text]}]\n":                 {},
	} {
		h := newHarness(t, "")
		env(h, map[string]string{"OPENROUTER_API_KEY": "k", "ZAI_API_KEY": "k"})
		writeConfig(t, h.dir, conf)
		loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
			if got := h.c.sees(ctx); got != want {
				t.Errorf("%s: %+v", conf, got)
			}
			return nil
		})
	}
}

// A video turn goes to the model that takes it inline: GLM at OpenRouter,
// not the same GLM at Z.ai's own API, first in the list; only the first
// is built to send it (an audit, 20/12).
func TestVideoGoesWhereItIsTaken(t *testing.T) {
	h := newHarness(t, "")
	env(h, map[string]string{"OPENROUTER_API_KEY": "k", "ZAI_API_KEY": "k"})
	writeConfig(t, h.dir, "providers:\n  - name: zai\n    models: [{id: glm-x, caps: [text, images, video]}]\n  - name: openrouter\n    models: [{id: z-ai/glm-x, caps: [text, images, video]}]\n")
	asked := models(h, map[string]fake.Script{"glm-x": fake.New(fake.Reply("from zai")), "z-ai/glm-x": fake.New(fake.Reply("from openrouter"))})
	video, err := agent.Video([]byte{0, 0, 0, 24, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm', 0, 0, 2, 0})
	if err != nil {
		t.Fatal(err)
	}
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		res, err := h.c.resolver(ctx)
		if err != nil {
			return err
		}
		p, err := h.c.chain(ctx, res, []providers.Ref{{Provider: "zai", Model: "glm-x"}, {Provider: "openrouter", Model: "z-ai/glm-x"}}, "")
		if err != nil {
			return err
		}
		resp, err := p.Generate(ctx.Context(), &agent.Request{Messages: []agent.Message{agent.UserMessage("watch", video)}}, nil)
		if err != nil {
			return err
		}
		if got := resp.Message.Text(); got != "from openrouter" {
			t.Errorf("the video turn went %q", got)
		}
		return nil
	})
	for _, cfg := range *asked {
		if cfg.Videos != (cfg.Model == "z-ai/glm-x") {
			t.Errorf("%s built with Videos %v", cfg.Model, cfg.Videos)
		}
	}
}

// Whether an agent reads images, for the app's warning: an
// OpenAI-compatible model when images is set, Anthropic's always; a
// profile with its own model by its own setting.
func TestReadsImages(t *testing.T) {
	h := newHarness(t, "")
	env(h, map[string]string{"NVIDIA_API_KEY": "k", "ANTHROPIC_API_KEY": "k"})
	writeConfig(t, h.dir, "models: ['nvidia:text-only']\nprofiles:\n  claude: {models: ['anthropic:claude-x']}\n  eyes: {models: ['nvidia:vl'], images: true}\n  same: {title: Same}\n")
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		for name, want := range map[string]bool{"default": false, "claude": true, "eyes": true, "same": false} {
			if got := h.c.readsImages(ctx, name)(); got != want {
				t.Errorf("%s: %v", name, got)
			}
		}
		if h.c.readsImages(ctx, "nope")() {
			t.Error("an agent not there reads images")
		}
		return nil
	})
	h = newHarness(t, "") // a fresh one: the settings are read once
	env(h, map[string]string{"NVIDIA_API_KEY": "k"})
	writeConfig(t, h.dir, "models: ['nvidia:vl']\nimages: true\nprofiles:\n  same: {title: Same}\n")
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		if !h.c.readsImages(ctx, "default")() || !h.c.readsImages(ctx, "same")() {
			t.Error("images: true, not read")
		}
		return nil
	})
	h = newHarness(t, "") // the main model reads no images, the next does: the router sends them there (audit 01/12)
	env(h, map[string]string{"NVIDIA_API_KEY": "k", "ANTHROPIC_API_KEY": "k"})
	writeConfig(t, h.dir, "providers:\n  - name: nvidia\n    models: [{id: text-only, caps: [text]}]\n  - name: anthropic\n    models: [{id: claude-x}]\n")
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		if !h.c.readsImages(ctx, "default")() {
			t.Error("a later model that sees was not counted")
		}
		return nil
	})
}

// A model in the cloud has a minute of silence before the router leaves
// it; one on this machine or network keeps the provider's own wait.
func TestStallFor(t *testing.T) {
	for base, want := range map[string]time.Duration{
		"": cloudStall, // the provider's own address
		"https://bedrock-mantle.eu-north-1.api.aws/v1": cloudStall,
		"https://api.openai.com/v1":                    cloudStall,
		"https://8.8.8.8/v1":                           cloudStall,
		"https://ollama.example.com/v1":                cloudStall,
		"http://localhost:11434/v1":                    0,
		"http://127.0.0.1:8080/v1":                     0,
		"http://[::1]:8080/v1":                         0,
		"http://192.168.1.20:11434/v1":                 0,
		"http://10.0.0.5/v1":                           0,
		"http://ollama:11434/v1":                       0,
		"http://gpu.lan:8000/v1":                       0,
		"http://box.local/v1":                          0,
		"http://llm.internal/v1":                       0,
		"http://LOCALHOST./v1":                         0,
	} {
		if got := stallFor(base); got != want {
			t.Errorf("%q: %v, want %v", base, got, want)
		}
	}
}

// A sound goes inline only where the API takes it so, in the formats it
// takes: OpenAI's (GPT-6.3 Astra, in the Responses API) WAV, MP3, M4A and
// Ogg, OpenRouter more, Google's its
// own (its adapter says which); never Z.ai's, which documents none.
func TestAudioFormats(t *testing.T) {
	all := []string{"wav", "mp3", "aiff", "aac", "ogg", "flac", "m4a"}
	for _, c := range []struct {
		ep    providers.Endpoint
		want  []string
		takes bool
	}{
		{providers.Endpoint{Kind: providers.Gemini}, nil, true},
		{providers.Endpoint{Kind: providers.Vertex}, nil, true},
		{providers.Endpoint{Kind: providers.OpenAI, Base: "https://api.openai.com/v1"}, []string{"wav", "mp3", "m4a", "ogg"}, true},
		{providers.Endpoint{Kind: providers.OpenAI, Base: "https://API.OPENAI.COM/v1"}, []string{"wav", "mp3", "m4a", "ogg"}, true},
		{providers.Endpoint{Kind: providers.OpenAI, Base: "https://openrouter.ai/api/v1"}, all, true},
		{providers.Endpoint{Kind: providers.OpenAI, Base: "http://openrouter.ai/api/v1"}, nil, false},
		{providers.Endpoint{Kind: providers.OpenAI, Base: "https://api.z.ai/api/paas/v4"}, nil, false},
		{providers.Endpoint{Kind: providers.Anthropic, Base: "https://openrouter.ai/api/v1"}, nil, false},
	} {
		if got := audioFormats(c.ep); !slices.Equal(got, c.want) || takesAudio(c.ep) != c.takes {
			t.Errorf("%+v: %v, %v", c.ep, got, takesAudio(c.ep))
		}
	}
}

// What a run hears: a sound only from a model that hears, served where
// its API takes it inline, never from its catalog alone.
func TestHearsWhereItIsTaken(t *testing.T) {
	for conf, want := range map[string]seeing{
		"providers:\n  - name: openrouter\n    models: [{id: google/gemini-x, caps: [text, audio]}]\n": {audio: true},
		"providers:\n  - name: zai\n    models: [{id: glm-x, caps: [text, audio]}]\n":                  {},
	} {
		h := newHarness(t, "")
		env(h, map[string]string{"OPENROUTER_API_KEY": "k", "ZAI_API_KEY": "k"})
		writeConfig(t, h.dir, conf)
		loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
			if got := h.c.sees(ctx); got != want {
				t.Errorf("%s: %+v", conf, got)
			}
			return nil
		})
	}
}

// A model that does not hear is never sent a sound, even where its API
// takes sounds: no formats, whatever its endpoint (an audit, 21/12).
func TestHeardFormatsOnlyToAModelThatHears(t *testing.T) {
	h := newHarness(t, "")
	env(h, map[string]string{"OPENROUTER_API_KEY": "k"})
	writeConfig(t, h.dir, "providers:\n  - name: openrouter\n    models: [{id: some/text, caps: [text]}, {id: google/gemini-x, caps: [text, audio]}]\n")
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		ep, err := h.c.conf().Providers.At("openrouter")
		if err != nil {
			return err
		}
		if got := h.c.heardFormats(providers.Ref{Provider: "openrouter", Model: "some/text"}, ep); got != nil {
			t.Errorf("a model that does not hear given %v", got)
		}
		if got := h.c.heardFormats(providers.Ref{Provider: "openrouter", Model: "google/gemini-x"}, ep); len(got) == 0 {
			t.Error("a model that hears given no format")
		}
		return nil
	})
}

// A sound turn goes to the model that hears it where it is taken, and
// only that model is built to send it, in its API's formats.
func TestAudioGoesWhereItIsTaken(t *testing.T) {
	h := newHarness(t, "")
	env(h, map[string]string{"OPENROUTER_API_KEY": "k", "ZAI_API_KEY": "k"})
	writeConfig(t, h.dir, "providers:\n  - name: zai\n    models: [{id: glm-x, caps: [text, audio]}]\n  - name: openrouter\n    models: [{id: google/gemini-x, caps: [text, audio]}]\n")
	asked := models(h, map[string]fake.Script{"glm-x": fake.New(fake.Reply("from zai")), "google/gemini-x": fake.New(fake.Reply("from openrouter"))})
	sound, err := agent.Audio(append([]byte{0xff, 0xfb, 0x90, 0x64}, make([]byte, 16)...))
	if err != nil {
		t.Fatal(err)
	}
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		res, err := h.c.resolver(ctx)
		if err != nil {
			return err
		}
		p, err := h.c.chain(ctx, res, []providers.Ref{{Provider: "zai", Model: "glm-x"}, {Provider: "openrouter", Model: "google/gemini-x"}}, "")
		if err != nil {
			return err
		}
		resp, err := p.Generate(ctx.Context(), &agent.Request{Messages: []agent.Message{agent.UserMessage("listen", sound)}}, nil)
		if err != nil {
			return err
		}
		if got := resp.Message.Text(); got != "from openrouter" {
			t.Errorf("the sound turn went %q", got)
		}
		return nil
	})
	for _, cfg := range *asked {
		if hears := cfg.Model == "google/gemini-x"; (len(cfg.Audio) > 0) != hears {
			t.Errorf("%s built with Audio %v", cfg.Model, cfg.Audio)
		}
	}
}
