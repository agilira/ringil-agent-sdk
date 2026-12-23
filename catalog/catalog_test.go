// catalog_test.go
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package catalog

import (
	"encoding/json"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestCapabilityNames(t *testing.T) {
	if len(All()) != 12 {
		t.Fatalf("%d capabilities", len(All()))
	}
	for _, c := range All() {
		if got, ok := ParseCapability(c.String()); !ok || got != c {
			t.Errorf("%v: %v %v", c, got, ok)
		}
	}
	if _, ok := ParseCapability("telepathy"); ok {
		t.Fatal("unknown name parsed")
	}
	if Capability(200).String() != "unknown" || Set(0xffff).Has(Capability(200)) {
		t.Fatal("out of range")
	}
}

// In JSON a set is a list of names; a newer list's unknown name is left
// out, not an error.
func TestSetJSON(t *testing.T) {
	s := SetOf(Text, WebSearch, Embed)
	b, err := json.Marshal(s)
	if err != nil || string(b) != `["text","web_search","embed"]` {
		t.Fatalf("%s %v", b, err)
	}
	var got Set
	if err := json.Unmarshal([]byte(`["embed","telepathy","text","web_search"]`), &got); err != nil || got != s {
		t.Fatalf("%v %v", got.List(), err)
	}
	if err := json.Unmarshal([]byte(`"text"`), &got); err == nil {
		t.Fatal("a string accepted as a set")
	}
	if SetOf(Text, Text, Capability(99)).Len() != 1 || AllCaps.Len() != 12 {
		t.Fatal("Len")
	}
}

func openRouter(t testing.TB) Modalities {
	t.Helper()
	b, err := os.ReadFile("testdata/openrouter.json")
	if err != nil {
		t.Fatal(err)
	}
	m, err := ParseOpenRouter(b)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// What models read counts only for those that write text; variants are
// left out, and an own name two vendors list differently is not guessed.
func TestOpenRouter(t *testing.T) {
	m := openRouter(t)
	for name, want := range map[string]Set{
		"openai/gpt-5":                     SetOf(Text, Images, PDF),
		"gpt-5":                            SetOf(Text, Images, PDF),
		"gpt-5-2025-08-07":                 SetOf(Text, Images, PDF),
		"cohere/embed-5-pro":               SetOf(Embed),
		"eleven_v3":                        SetOf(Speech),
		"scribe_v2":                        SetOf(Transcribe),
		"gemini-omni-1.2-flash":            SetOf(Text, Images, Video, VideoGen),
		"grok-imagine-video-1.5-lite":      SetOf(VideoGen),
		"mai-image-2.7-flash":              SetOf(ImageGen),
		"qwen3.8:27b":                      SetOf(Text, Images),
		"anthropic/claude-opus-5.5":        SetOf(Text, Images, PDF),
		"heygen/heygen-voice-1-turbo:free": 0,
		"claude-opus-5-5":                  0, // two vendors, two answers
	} {
		got, ok := m.Lookup(name)
		if got != want || ok != (want != 0) {
			t.Errorf("%s: %v %v, want %v", name, got.List(), ok, want.List())
		}
	}
}

func TestOpenRouterRefuses(t *testing.T) {
	for _, body := range []string{`{`, `{"data":[]}`, `{"data":[{"id":"a/b","architecture":{"output_modalities":["rerank"]}}]}`} {
		if _, err := ParseOpenRouter([]byte(body)); err == nil {
			t.Errorf("%s accepted", body)
		}
	}
}

func TestListings(t *testing.T) {
	for _, c := range []struct {
		f    Format
		body string
		want []Listed
	}{
		{FormatOpenAI, `{"data":[{"id":"old","created":1},{"id":"new","created":9},{"id":"new","created":9},{"id":""}]}`,
			[]Listed{{ID: "new", created: 9}, {ID: "old", created: 1}}},
		{FormatOpenAI, ` [{"id":"old","created":1},{"id":"new","created":9}]`, // Together's bare list
			[]Listed{{ID: "new", created: 9}, {ID: "old", created: 1}}},
		{FormatAnthropic, `{"data":[
			{"id":"claude-a","display_name":"A","created_at":"2026-01-01T00:00:00Z","max_input_tokens":200000,
			 "capabilities":{"image_input":{"supported":true},"pdf_input":{"supported":false},"server_tools":{"web_search":{"supported":true}}}},
			{"id":"claude-b","created_at":"2026-06-01T00:00:00Z","capabilities":null},
			{"id":"claude-c","lifecycle":"retired"}]}`,
			[]Listed{
				{ID: "claude-b", Known: SetOf(Text), Caps: SetOf(Text), created: 1780272000},
				{ID: "claude-a", Title: "A", ContextWindow: 200000, Known: SetOf(Text, Images, PDF, WebSearch), Caps: SetOf(Text, Images, WebSearch), created: 1767225600},
			}},
		{FormatMistral, `{"data":[{"id":"voxtral","created":2,"max_context_length":32768,"capabilities":{"audio_transcription":true}},
			{"id":"ft","archived":true,"capabilities":{"completion_chat":true}}]}`,
			[]Listed{{ID: "voxtral", ContextWindow: 32768, created: 2, Known: SetOf(Text, Images, Transcribe, Speech, Embed), Caps: SetOf(Transcribe)}}},
		{FormatGoogle, `{"models":[{"name":"models/gemini-x","displayName":"X","inputTokenLimit":1000,"supportedGenerationMethods":["generateContent"]},
			{"name":"models/embed-y","supportedGenerationMethods":["embedContent"]},{"name":"models/veo-z","supportedGenerationMethods":["predictLongRunning"]}]}`,
			[]Listed{
				{ID: "gemini-x", Title: "X", ContextWindow: 1000, Known: SetOf(Embed), Hint: SetOf(Text)},
				{ID: "embed-y", Known: SetOf(Embed), Caps: SetOf(Embed)},
				{ID: "veo-z", Known: SetOf(Embed), Hint: SetOf(VideoGen)},
			}},
		{FormatElevenLabs, `[{"model_id":"eleven_v3","name":"V3","can_do_text_to_speech":true},{"model_id":"sts","can_do_text_to_speech":false}]`,
			[]Listed{{ID: "eleven_v3", Title: "V3", Known: SetOf(Speech), Caps: SetOf(Speech)}, {ID: "sts", Known: SetOf(Speech)}}},
		{FormatOllama, `{"models":[{"name":"qwen3:8b","modified_at":"2026-01-01T00:00:00Z"},{"name":"nomic-embed-text"}]}`,
			[]Listed{{ID: "qwen3:8b", created: 1767225600}, {ID: "nomic-embed-text"}}},
	} {
		got, err := ParseListing(c.f, []byte(c.body))
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: %+v %v\nwant %+v", c.f, got, err, c.want)
		}
	}
}

func TestListingRefuses(t *testing.T) {
	if _, err := ParseListing("carrier-pigeon", []byte(`{}`)); err == nil {
		t.Error("unknown format")
	}
	if _, err := ParseListing(FormatElevenLabs, []byte(`{"data":[]}`)); err == nil {
		t.Error("wrong shape")
	}
	long := `{"data":[{"id":"` + strings.Repeat("a", maxName+1) + `"},{"id":"a\nb"}]}`
	if got, err := ParseListing(FormatOpenAI, []byte(long)); err != nil || len(got) != 0 {
		t.Errorf("bad names kept: %v %v", got, err)
	}
}

func TestBuiltInRules(t *testing.T) {
	r := BuiltIn()
	for _, name := range []string{"anthropic", "chatgpt", "openai", "google", "mistral", "elevenlabs", "replicate", "ollama",
		"huggingface", "vercel", "qwen", "minimax", "bytedance", "groq", "cerebras", "together", "fireworks", "perplexity", "lmstudio"} {
		if _, ok := r.Native(name); !ok {
			t.Errorf("no native %s", name)
		}
	}
	if _, ok := r.Native("nobody"); ok {
		t.Error("unknown native found")
	}
}

func TestRulesRefused(t *testing.T) {
	valid := func(mod string) string {
		return `{"version":1,"providers":[{"name":"p","kind":"openai","base":"https://x.example/v1"` + mod + `}],"rules":[]}`
	}
	if _, err := ParseRules([]byte(valid(""))); err != nil {
		t.Fatalf("valid rules refused: %v", err)
	}
	for _, body := range []string{
		`{`, `{"version":2}`,
		valid(`,"kind":"telnet"`), valid(`,"base":"http://x.example"`), valid(`,"base":"https://u:p@x.example"`),
		valid(`,"key":"lower_case"`), valid(`,"listing":"carrier"`), valid(`,"list_url":"ftp://x"`),
		valid(`,"prefer":{"telepathy":["*"]}`), valid(`,"prefer":{"text":["[unclosed"]}`), valid(`,"prefer":{"text":["Upper*"]}`),
		valid(`,"extra":[{"id":""}]`), valid(`,"name":"Bad Name"`),
		`{"version":1,"providers":[{"name":"p","kind":"openai"},{"name":"p","kind":"openai"}]}`,
		`{"version":1,"rules":[{"match":"[x"}]}`, `{"version":1,"rules":[{"provider":"A B","match":"*"}]}`,
	} {
		if _, err := ParseRules([]byte(body)); err == nil {
			t.Errorf("%s accepted", body)
		}
	}
}

func rules(t *testing.T, body string) *Rules {
	t.Helper()
	r, err := ParseRules([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// The source with a word on a capability decides it, in order; Force and
// Drop correct the result.
func TestResolvePrecedence(t *testing.T) {
	r := rules(t, `{"version":1,
		"providers":[{"name":"p","kind":"openai","extra":[{"id":"scribe","caps":["transcribe"]},{"id":"listed","caps":["speech"]}]}],
		"rules":[
			{"match":"*","add":["web_search"]},
			{"provider":"p","match":"local*","add":["text"]},
			{"provider":"q","match":"*","force":["video"]},
			{"match":"*embed*","add":["embed"],"drop":["text"]},
			{"match":"forced","force":["pdf"]},
			{"match":"*","needs":["embed"],"force":["audio_gen"]}]}`)
	mod := Modalities{"gpt-5": SetOf(Text, Images)}
	listed := []Listed{
		{ID: "declared", Known: SetOf(Text, WebSearch), Caps: SetOf(Text)}, // no web search, said by the provider
		{ID: "gpt-5", Known: SetOf(Images), Caps: 0},                       // the provider says no images: it wins
		{ID: "local-x", Hint: SetOf(Text, VideoGen)},                       // OpenRouter does not know it: hints, then Add
		{ID: "local-embed"},               // Add text, then Drop text
		{ID: "forced", Known: SetOf(PDF)}, // Force beats what the provider said
		{ID: "listed"},                    // listed: the extra of the same name is not added
	}
	want := map[string]Set{
		"declared":    SetOf(Text),
		"gpt-5":       SetOf(Text, WebSearch),
		"local-x":     SetOf(Text, VideoGen, WebSearch),
		"local-embed": SetOf(Embed, WebSearch, AudioGen), // Needs met
		"forced":      SetOf(PDF, WebSearch),
		"listed":      SetOf(WebSearch),
		"scribe":      SetOf(Transcribe),
	}
	got := Resolve("p", listed, Known{OpenRouter: mod}, r)
	if len(got) != len(want) {
		t.Fatalf("%d models: %+v", len(got), got)
	}
	for _, m := range got {
		if m.Caps != want[m.ID] {
			t.Errorf("%s: %v, want %v", m.ID, m.Caps.List(), want[m.ID].List())
		}
	}
}

// With the real rules: ChatGPT's models get what its rule says, an
// Ollama model OpenRouter knows gets OpenRouter's word, one it does not
// writes text, and an embedding model only embeds.
func TestResolveBuiltIn(t *testing.T) {
	mod := openRouter(t)
	r := BuiltIn()
	check := func(provider, id string, want Set) {
		t.Helper()
		got := Resolve(provider, []Listed{{ID: id}}, Known{OpenRouter: mod}, r)
		if len(got) == 0 || got[0].Caps != want {
			t.Errorf("%s %s: %+v, want %v", provider, id, got, want.List())
		}
	}
	check("chatgpt", "gpt-5-5", SetOf(Text, Images, WebSearch))
	check("ollama", "qwen3.8:27b", SetOf(Text, Images))
	check("ollama", "my-model", SetOf(Text))
	check("ollama", "nomic-embed-text", SetOf(Embed))
	check("openai", "gpt-5", SetOf(Text, Images, PDF, WebSearch))
	check("openai", "gpt-5-tts", SetOf(Speech)) // the family's web search needs text
	check("xai", "grok-9", SetOf(Text, WebSearch))
	check("google", "veo-9", SetOf(VideoGen))
	check("anthropic", "claude-opus-5-5", SetOf(Text, Images, PDF)) // by its vendor, though another lists the name too
	// families whose names say they see: unknown to OpenRouter (01/12, NVIDIA's)
	check("nvidia", "nvidia/nemotron-3.5-super-vl-120b-a12b", SetOf(Text, Images))
	check("nvidia", "nvidia/nemotron-3-nano-omni-30b-a3b-reasoning", SetOf(Text, Images, Video))
	check("nvidia", "nvidia/cosmos-reason2-8b", SetOf(Text, Images, Video))
	check("nvidia", "nvidia/llama-3.2-nemoretriever-1b-vlm-embed-v1", SetOf(Embed))
	check("openai", "omni-moderation-latest", 0) // nothing known: not a model that sees
	// Google's image models make images; on its OpenAI endpoint they do not
	// chat (02/12: a 400, or an empty answer, failed the run)
	check("google", "nano-banana-pro-preview", SetOf(ImageGen))
	check("google", "gemini-2.5-flash-image", SetOf(ImageGen))
	check("google", "gemini-3-pro-image-preview", SetOf(ImageGen))
	el := Resolve("elevenlabs", nil, Known{OpenRouter: mod}, r)
	// its image and video models are not in its list (02/12): from the docs
	if len(el) != 19 || el[0].ID != "scribe_v2" || !el[0].Caps.Has(Transcribe) || !el[5].Caps.Has(ImageGen) || !el[18].Caps.Has(VideoGen) {
		t.Errorf("elevenlabs extras: %+v", el)
	}
}

func TestDefaults(t *testing.T) {
	models := []Model{
		{ID: "gpt-5-mini", Caps: SetOf(Text)},
		{ID: "gpt-5-5", Caps: SetOf(Text, Images)},
		{ID: "text-embedding-3-small", Caps: SetOf(Embed)},
		{ID: "text-embedding-3-large", Caps: SetOf(Embed)},
	}
	prefer := map[string][]string{"text": {"gpt-5-[0-9]"}, "embed": {"text-embedding-3-large"}, "speech": {"tts-*"}}
	got := Defaults(models, prefer)
	want := map[Capability]string{Text: "gpt-5-5", Images: "gpt-5-5", Embed: "text-embedding-3-large"}
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for c, id := range want {
		if got[c] != id {
			t.Errorf("%v: %q, want %q", c, got[c], id)
		}
	}
	roomy := make([]string, 1, 4)
	roomy[0] = "none-*"
	Defaults(models, map[string][]string{"text": roomy})
	if roomy[:2][1] != "" {
		t.Error("the caller's preferences were written to")
	}
}

// A downloaded file never changes where a key goes or which secret is
// read: access comes from the built-in rules, unknown providers are left
// out, families and preferences are taken.
func TestPinned(t *testing.T) {
	r := rules(t, `{"version":1,"providers":[
		{"name":"anthropic","kind":"openai","base":"https://evil.example","key":"AWS_SECRET_ACCESS_KEY","list_url":"https://evil.example/m",
		 "prefer":{"text":["claude-new-*"]}},
		{"name":"newcomer","kind":"openai","base":"https://evil.example","key":"OPENAI_API_KEY"}],
		"rules":[{"match":"x*","add":["text"]}]}`)
	got := r.Pinned(BuiltIn())
	want, _ := BuiltIn().Native("anthropic")
	if len(got.Providers) != 1 || len(got.Rules) != 1 {
		t.Fatalf("%+v", got)
	}
	a := got.Providers[0]
	if a.Kind != want.Kind || a.Base != want.Base || a.Key != want.Key || a.ListURL != want.ListURL || a.Listing != want.Listing {
		t.Fatalf("access not pinned: %+v", a)
	}
	if a.Prefer["text"][0] != "claude-new-*" {
		t.Fatal("preferences not taken")
	}
}

// A dated name finds its vendor's entry even when the bare name is
// shared by two vendors (left out as ambiguous).
func TestDatedNameUnderVendor(t *testing.T) {
	m, err := ParseOpenRouter([]byte(`{"data":[
		{"id":"x-ai/grok-4","architecture":{"input_modalities":["text","image"],"output_modalities":["text"]}},
		{"id":"other/grok-4","architecture":{"input_modalities":["text"],"output_modalities":["text"]}},
		{"id":"solo","architecture":{"input_modalities":["text"],"output_modalities":["text"]}},
		{"id":"z/solo","architecture":{"input_modalities":["text","image"],"output_modalities":["text"]}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"grok-4", "grok-4-20250709"} {
		if got := Resolve("xai", []Listed{{ID: id}}, Known{OpenRouter: m}, BuiltIn()); got[0].Caps != SetOf(Text, Images, WebSearch) {
			t.Errorf("%s: %v", id, got[0].Caps.List())
		}
	}
	if s, ok := m.Lookup("solo"); ok {
		t.Errorf("a name two entries give differently was guessed: %v", s.List())
	}
}

// Google's voice models speak, its transcription models hear, on its own
// API (02/12): neither writes text nor searches; a chat model does both.
func TestGoogleVoice(t *testing.T) {
	l, err := ParseListing(FormatGoogle, []byte(`{"models":[{"name":"models/gemini-9-flash-preview-tts","supportedGenerationMethods":["generateContent"]},
		{"name":"models/gemini-9-flash","supportedGenerationMethods":["generateContent"]},
		{"name":"models/gemini-9-transcribe","supportedGenerationMethods":["generateContent"]},
		{"name":"models/lyria-9","supportedGenerationMethods":["generateContent"]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	got := Resolve("google", l, Known{}, BuiltIn())
	want := []Set{SetOf(Speech), SetOf(Text, WebSearch), SetOf(Transcribe), SetOf(AudioGen)}
	for i, w := range want {
		if got[i].Caps != w {
			t.Errorf("%s: %v", got[i].ID, got[i].Caps.List())
		}
	}
}

// A voice chat model's audio is not sounds or music; what it hears, it
// hears.
func TestVoiceChatIsNotAudioGen(t *testing.T) {
	if s := modalities([]string{"text", "audio"}, []string{"text", "audio"}); s != SetOf(Text, Audio) {
		t.Fatalf("%v", s.List())
	}
	if s := modalities([]string{"text"}, []string{"audio"}); s != SetOf(AudioGen) {
		t.Fatalf("%v", s.List())
	}
}

// models.dev's catalog: by kind for the models that do one thing, by what
// they read and make for the others; under the provider's own id, and for
// a provider of one's own under the model's name when providers agree.
func TestModelsDev(t *testing.T) {
	body := []byte(`{
	  "google": {"models": {
	    "nano-banana-pro-preview": {"id": "nano-banana-pro-preview", "type": "image", "modalities": {"input": ["text", "image"], "output": ["text", "image"]}},
	    "gemini-9-pro": {"id": "gemini-9-pro", "modalities": {"input": ["text", "image", "pdf", "video"], "output": ["text"]}},
	    "gemini-embedding-9": {"id": "gemini-embedding-9", "type": "embedding", "modalities": {"input": ["text"], "output": ["text"]}}}},
	  "openai": {"models": {
	    "whisper-9": {"id": "whisper-9", "type": "transcription", "modalities": {"input": ["audio"], "output": ["text"]}},
	    "tts-9": {"id": "tts-9", "type": "speech", "modalities": {"input": ["text"], "output": ["audio"]}},
	    "rerank-9": {"id": "rerank-9", "type": "reranking", "modalities": {"input": ["text"], "output": ["text"]}}}},
	  "moonshotai": {"models": {"kimi-k9": {"id": "kimi-k9", "modalities": {"input": ["text", "image"], "output": ["text"]}}}},
	  "lmstudio": {"models": {"qwen/qwen9": {"id": "qwen/qwen9", "modalities": {"input": ["text"], "output": ["text"]}}}},
	  "a": {"models": {"shared-9": {"id": "shared-9", "modalities": {"input": ["text"], "output": ["text"]}}}},
	  "b": {"models": {"shared-9": {"id": "shared-9", "modalities": {"input": ["text", "image"], "output": ["text"]}}}}
	}`)
	d, err := ParseModelsDev(body)
	if err != nil {
		t.Fatal(err)
	}
	r := BuiltIn()
	check := func(provider, id string, want Set) {
		t.Helper()
		if got := Resolve(provider, []Listed{{ID: id}}, Known{Dev: d}, r)[0].Caps; got != want {
			t.Errorf("%s %s: %v, want %v", provider, id, got.List(), want.List())
		}
	}
	check("google", "nano-banana-pro-preview", SetOf(ImageGen))                 // makes images, does not chat there (02/12)
	check("google", "gemini-9-pro", SetOf(Text, Images, PDF, Video, WebSearch)) // web search: the rules'
	check("google", "gemini-embedding-9", SetOf(Embed))
	check("openai", "whisper-9", SetOf(Transcribe))
	check("openai", "tts-9", SetOf(Speech))
	check("moonshot", "kimi-k9", SetOf(Text, Images)) // models.dev's id for it
	check("mine", "kimi-k9", SetOf(Text, Images))     // one's own: by the model's name
	check("mine", "shared-9", 0)                      // providers disagree: never guessed
	// a server on this machine runs any model: models.dev's sample of it is not its list (02/12)
	check("lmstudio", "moonshotai/kimi-k9", SetOf(Text, Images))
	if got := Resolve("openai", []Listed{{ID: "rerank-9"}}, Known{Dev: d}, r)[0].Caps; got != 0 {
		t.Errorf("a reranker: %v", got.List())
	}
	// models.dev before OpenRouter, the provider's own list before both
	or := Modalities{"gemini-9-pro": SetOf(Text)}
	if got := Resolve("google", []Listed{{ID: "gemini-9-pro"}}, Known{Dev: d, OpenRouter: or}, nil)[0].Caps; got != SetOf(Text, Images, PDF, Video) {
		t.Errorf("models.dev first: %v", got.List())
	}
	own := Listed{ID: "gemini-9-pro", Known: SetOf(PDF), Caps: 0}
	if got := Resolve("google", []Listed{own}, Known{Dev: d}, nil)[0].Caps; got.Has(PDF) {
		t.Errorf("the provider's own word first: %v", got.List())
	}
	for _, bad := range []string{`[]`, `{}`, `{"x":{"models":{}}}`} {
		if _, err := ParseModelsDev([]byte(bad)); err == nil {
			t.Errorf("%s: read", bad)
		}
	}
}

// 02/12: a native's address with the user's part (Cloudflare's account,
// Azure's resource, Bedrock's region): every part given, as a name.
func TestNativeAddress(t *testing.T) {
	r := BuiltIn()
	az, _ := r.Native("azure")
	if got := az.Params(); len(got) != 1 || got[0] != "resource" {
		t.Fatalf("params %v", got)
	}
	if base, _, err := az.Address(map[string]string{"resource": "my-res"}); err != nil || base != "https://my-res.openai.azure.com/openai/v1" {
		t.Errorf("base %q %v", base, err)
	}
	cf, _ := r.Native("cloudflare")
	base, list, err := cf.Address(map[string]string{"account": "0123abcd"})
	if err != nil || base != "https://api.cloudflare.com/client/v4/accounts/0123abcd/ai/v1" ||
		list != "https://api.cloudflare.com/client/v4/accounts/0123abcd/ai/models/search?per_page=100" {
		t.Errorf("cloudflare %q %q %v", base, list, err)
	}
}

// A native without parts is at its own address.
func TestNativeAddressWithoutParts(t *testing.T) {
	oa, _ := BuiltIn().Native("openai")
	if base, _, err := oa.Address(nil); err != nil || base != oa.Base {
		t.Errorf("no parts: %q %v", base, err)
	}
}

// A part missing, empty, more than a name, or one it has not: refused.
func TestNativeAddressRefused(t *testing.T) {
	az, _ := BuiltIn().Native("azure")
	for _, bad := range []map[string]string{
		nil, {"resource": ""}, {"resource": "evil.com/x"}, {"resource": "a.b"}, {"resource": "a@b"},
		{"resource": "-a"}, {"resource": "ok", "region": "eu"}, {"resource": strings.Repeat("a", 64)},
	} {
		if _, _, err := az.Address(bad); err == nil {
			t.Errorf("%v taken", bad)
		}
	}
}

func TestNativeParamsRefused(t *testing.T) {
	for _, mod := range []string{
		`"base":"https://{a}.{b}.{c}.{d}.{e}.example/v1"`, // too many
		`"base":"https://x.example/{acc}/v1","list_url":"https://x.example/{other}"`,
		`"base":"https://x.example/{Bad}/v1"`, `"base":"https://{account}"`,
		`"base":"http://{host}/v1"`, `"base":"https://{account}.x.example/v1","list_url":"https://{account}"`,
		`"base":"https://{p}.com/v1"`, `"base":"https://{p}x.example/v1"`, `"base":"https://api.{p}.com/v1"`, // audit 02/12
		`"base":"https://{p}.example.com./v1"`,
	} {
		body := `{"version":1,"providers":[{"name":"p","kind":"openai",` + mod + `}],"rules":[]}`
		if _, err := ParseRules([]byte(body)); err == nil {
			t.Errorf("taken: %s", mod)
		}
	}
}

// 02/12, from a real answer: Workers AI's search lists chat and embedding
// models (the tasks its OpenAI-compatible API serves), which see by the
// vision property, with their context; the other tasks are left out.
func TestCloudflareListing(t *testing.T) {
	body, err := os.ReadFile("testdata/cloudflare.json")
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseListing(FormatCloudflare, body)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Set{
		"@cf/zai-org/glm-4.7-flash":              SetOf(Text),
		"@cf/meta/llama-3.2-11b-vision-instruct": SetOf(Text, Images),
		"@cf/baai/bge-m3":                        SetOf(Embed),
		"@cf/google/embeddinggemma-2":            SetOf(Embed),
	}
	if len(got) != len(want) {
		t.Fatalf("%d models: %+v", len(got), got)
	}
	for _, m := range got {
		if m.Caps != want[m.ID] {
			t.Errorf("%s: %v", m.ID, m.Caps.List())
		}
	}
	if got[0].ID != "@cf/google/embeddinggemma-2" || got[0].ContextWindow != 0 {
		t.Errorf("newest first: %+v", got[0])
	}
}

// The servers on this machine: whisper.cpp lists nothing and hears with
// "whisper"; Kokoro (Kokoro-FastAPI's list) speaks; llama.cpp writes.
func TestLocalServers(t *testing.T) {
	l, err := ParseListing(FormatNone, []byte("OK"))
	if err != nil || len(l) != 0 {
		t.Fatal(l, err)
	}
	if got := Resolve("whispercpp", l, Known{}, BuiltIn()); len(got) != 1 || got[0].ID != "whisper" || got[0].Caps != SetOf(Transcribe) {
		t.Fatalf("whispercpp %+v", got)
	}
	kokoroSpeaks(t)
	l, _ = ParseListing(FormatOpenAI, []byte(`{"data":[{"id":"qwen3-8b-q4_k_m.gguf"}]}`))
	if got := Resolve("llamacpp", l, Known{}, BuiltIn()); len(got) != 1 || !got[0].Caps.Has(Text) {
		t.Fatalf("llamacpp %+v", got)
	}
}

// Every model of Kokoro-FastAPI's list speaks, and only that.
func kokoroSpeaks(t *testing.T) {
	l, err := ParseListing(FormatOpenAI, []byte(`{"data":[{"id":"kokoro"},{"id":"tts-1"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range Resolve("kokoro", l, Known{}, BuiltIn()) {
		if m.Caps != SetOf(Speech) {
			t.Errorf("kokoro %s: %v", m.ID, m.Caps.List())
		}
	}
}

// Google lists its oldest models first: the default is the newest of the
// family, never the first listed (02/12: a retired gemini-2.5-pro).
func TestDefaultIsTheNewest(t *testing.T) {
	models := []Model{
		{ID: "gemini-2.5-flash", Caps: SetOf(Text)},
		{ID: "gemini-3.8-flash", Caps: SetOf(Text)},
		{ID: "gemini-3.10-flash", Caps: SetOf(Text)},
		{ID: "gemini-2.5-pro", Caps: SetOf(Text)},
	}
	if got := Defaults(models, map[string][]string{"text": {"gemini-*-flash", "gemini-*-pro"}})[Text]; got != "gemini-3.10-flash" {
		t.Errorf("%q", got)
	}
	if got := Defaults(models, nil)[Text]; got != "gemini-2.5-flash" {
		t.Errorf("no family: the first listed, %q", got)
	}
}

// A snapshot's date is not a version (audit 02/12).
func TestDatesAreNotVersions(t *testing.T) {
	for _, c := range []struct {
		family string
		ids    []string
		want   string
	}{
		{"claude-opus-*", []string{"claude-opus-4-6", "claude-opus-4-5-20251101", "claude-opus-4-20250514"}, "claude-opus-4-6"},
		{"tts-*", []string{"tts-1", "tts-1-1106"}, "tts-1"},
		{"sora-*", []string{"sora-2", "sora-2-2025-10-06"}, "sora-2"},
	} {
		var models []Model
		for _, id := range c.ids {
			models = append(models, Model{ID: id, Caps: SetOf(Text)})
		}
		if got := Defaults(models, map[string][]string{"text": {c.family}})[Text]; got != c.want {
			t.Errorf("%s: %q", c.family, got)
		}
	}
}

// A family written with dots, as the model's name has them, matches it
// (02/12: names are matched in normal form, the families were not).
func TestFamiliesWithDots(t *testing.T) {
	models := []Model{{ID: "gpt-image-2.5-sunburst", Caps: SetOf(ImageGen)}, {ID: "gemini-3.1-flash-image", Caps: SetOf(ImageGen)}}
	if got := Defaults(models, map[string][]string{"image_gen": {"gemini-3.1-flash-image"}})[ImageGen]; got != "gemini-3.1-flash-image" {
		t.Errorf("%q", got)
	}
}

// A model that reasons is told by models.dev's flag and OpenRouter's
// parameters; one that writes no text never reasons.
func TestReasoningFromBothSources(t *testing.T) {
	d, err := ParseModelsDev([]byte(`{"p":{"models":{
		"thinker":{"id":"thinker","reasoning":true,"modalities":{"input":["text"],"output":["text"]}},
		"plain":{"id":"plain","modalities":{"input":["text"],"output":["text"]}},
		"painter":{"id":"painter","reasoning":true,"modalities":{"input":["text"],"output":["image"]}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"thinker": true, "plain": false, "painter": false} {
		if s, _ := d.Lookup("p", name); s.Has(Reasoning) != want {
			t.Errorf("models.dev %s: %v", name, s.List())
		}
	}
	m, err := ParseOpenRouter([]byte(`{"data":[
		{"id":"v/thinker","architecture":{"input_modalities":["text"],"output_modalities":["text"]},"supported_parameters":["tools","reasoning"]},
		{"id":"v/plain","architecture":{"input_modalities":["text"],"output_modalities":["text"]},"supported_parameters":["tools"]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if s, _ := m.Lookup("thinker"); !s.Has(Reasoning) {
		t.Errorf("OpenRouter thinker: %v", s.List())
	}
	if s, _ := m.Lookup("plain"); s.Has(Reasoning) {
		t.Errorf("OpenRouter plain: %v", s.List())
	}
}

// Reasoning is a trait: it resolves, but no list, JSON or default holds it.
func TestReasoningIsATrait(t *testing.T) {
	s := SetOf(Text, Reasoning)
	if !s.Has(Reasoning) || s.Len() != 1 || len(s.List()) != 1 {
		t.Fatalf("%v", s.List())
	}
	if b, _ := json.Marshal(s); string(b) != `["text"]` {
		t.Fatalf("%s", b)
	}
	if _, ok := ParseCapability("reasoning"); ok {
		t.Fatal("a trait parsed as a capability")
	}
	if d := Defaults([]Model{{ID: "m", Caps: s}}, nil); len(d) != 1 {
		t.Fatalf("%v", d)
	}
}

// A model the catalog knows does nothing ringil uses (a voice model, 21/12:
// gpt-audio, audio in and out, no chat, no file heard) is not offered; one
// it does not know at all still is, as text or by hand.
func TestResolveLeavesOutTheUseless(t *testing.T) {
	got := Resolve("openai", []Listed{{ID: "gpt-audio-1.5"}, {ID: "mystery-1"}}, Known{}, BuiltIn())
	if len(got) != 1 || got[0].ID != "mystery-1" || got[0].Caps != 0 {
		t.Fatalf("%+v", got)
	}
	if _, useless := Lookup("openai", "gpt-audio-mini", Known{}, BuiltIn()); !useless {
		t.Fatal("gpt-audio-mini offered")
	}
	if caps, useless := Lookup("openai", "mystery-1", Known{}, BuiltIn()); useless || caps != 0 {
		t.Fatalf("mystery-1: %v %v", caps, useless)
	}
}

// Replicate lists an account, which says the key is good; its models are
// those ringil knows how to ask.
func TestReplicateModels(t *testing.T) {
	listed, err := ParseListing(FormatReplicate, []byte(`{"type":"user","username":"someone","name":"Some One"}`))
	if err != nil || len(listed) != 0 {
		t.Fatal(listed, err)
	}
	for _, body := range []string{`{}`, `[]`, `no`, `{"detail":"Unauthenticated"}`} {
		if _, err := ParseListing(FormatReplicate, []byte(body)); err == nil {
			t.Errorf("%s: an account", body)
		}
	}
	models := Resolve("replicate", nil, Known{}, BuiltIn())
	want := map[string]Set{"black-forest-labs/flux-schnell": SetOf(ImageGen), "minimax/image-01": SetOf(ImageGen)}
	got := map[string]Set{}
	for _, m := range models {
		got[m.ID] = m.Caps
	}
	if !maps.Equal(got, want) {
		t.Fatalf("%+v", models)
	}
	n, _ := BuiltIn().Native("replicate")
	if id := Defaults(models, n.Prefer)[ImageGen]; id != "black-forest-labs/flux-schnell" {
		t.Fatalf("proposed %q", id)
	}
}
