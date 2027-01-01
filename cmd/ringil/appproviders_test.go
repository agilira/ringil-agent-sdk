// appproviders_test.go: the providers an app lists, orders, adds and verifies
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/catalog"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
	"github.com/agilira/ringil-agent-sdk/internal/eventually"
)

type callFn = func(method, path, body string) (int, string)

// The list in its order, each model with what it can do and the model
// that answers for each capability; keys said set, never shown.
func TestProvidersList(t *testing.T) {
	body := "providers:\n  - name: openai\n    voice: alloy\n    models:\n      - {id: big, caps: [text, images]}\n      - {id: mine, caps: [text], only_chosen: true}\n      - {id: w, caps: [transcribe]}\n" +
		"  - name: deepseek\n    models:\n      - id: deepseek-chat\n"
	settingsAPI(t, body, map[string]string{"OPENAI_API_KEY": "sk-the-secret-value"}, func(call callFn, _ string) {
		code, out := call("GET", "/v1/settings/providers", "")
		if code != http.StatusOK || strings.Contains(out, "sk-the-secret-value") {
			t.Fatalf("%d %s", code, out)
		}
		var got struct{ Providers []ProviderView }
		if err := json.Unmarshal([]byte(out), &got); err != nil || len(got.Providers) != 2 {
			t.Fatalf("%v %s", err, out)
		}
		checkListed(t, got.Providers[0], got.Providers[1])
	})
}

func checkListed(t *testing.T, o, d ProviderView) {
	t.Helper()
	type seen struct {
		name, voice, text, transcribe     string
		native, keySet, declared, mineOwn bool
	}
	got := []seen{
		{o.Name, o.Voice, o.Defaults["text"], o.Defaults["transcribe"], o.Native, o.KeySet, o.Models[0].Declared, o.Models[1].OnlyChosen},
		{d.Name, d.Voice, d.Defaults["text"], d.Defaults["transcribe"], d.Native, d.KeySet, d.Models[0].Declared, false},
	}
	want := []seen{{"openai", "alloy", "big", "w", true, true, true, true}, {"deepseek", "", "deepseek-chat", "", true, false, false, false}}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got %+v, want %+v", got[i], want[i])
		}
	}
}

// The catalog: every capability, every native with how it is reached, and
// whether its key is there already (its hint, never the key).
func TestCatalog(t *testing.T) {
	settingsAPI(t, "", map[string]string{"ANTHROPIC_API_KEY": "sk-ant-0123456789abcdefXYZW"}, func(call callFn, _ string) {
		code, out := call("GET", "/v1/catalog", "")
		if !strings.Contains(out, `"key_hint":"sk-a••••••••XYZW"`) || strings.Contains(out, "0123456789") {
			t.Errorf("a key there: %s", out)
		}
		for _, want := range []string{`"capabilities":["text","images"`, `"name":"chatgpt"`, `"signin":true`, `"key":"ELEVENLABS_API_KEY"`, `"name":"ollama"`, `"local":true`} {
			if code != http.StatusOK || !strings.Contains(out, want) {
				t.Errorf("missing %s: %d %s", want, code, out)
			}
		}
	})
}

// A provider replaced stays where it is, a new one goes last. A model's
// capabilities are written as said: what it is used for.
func TestProvidersPut(t *testing.T) {
	body := "providers:\n  - name: openai\n    models:\n      - id: a\n  - name: deepseek\n    models:\n      - id: deepseek-chat\n"
	settingsAPI(t, body, map[string]string{"OPENAI_API_KEY": "k"}, func(call callFn, path string) {
		must(t, call, "PUT", "/v1/settings/providers/openai", `{"voice":"nova","models":[{"id":"b","caps":["text"]},{"id":"w","caps":["transcribe","speech"]}]}`, http.StatusNoContent)
		must(t, call, "PUT", "/v1/settings/providers/work", `{"base":"https://llm.example.com/v1","key":"WORK_KEY","models":[{"id":"q","caps":["text","images"]}]}`, http.StatusNoContent)
		fileHas(t, path, "- name: openai\n    voice: nova\n    models:\n      - id: b\n        caps: [text]\n      - id: w\n        caps: [transcribe, speech]\n  - name: deepseek", "- name: work\n    base: https://llm.example.com/v1\n    key: WORK_KEY")
		for _, bad := range []string{
			`{"models":[{"id":"w","caps":["transcribe"]}]}`, // Anthropic has no audio models here
			`{"key":"OPENAI_API_KEY","base":"https://evil.example"}`,
		} {
			must(t, call, "PUT", "/v1/settings/providers/anthropic", bad, http.StatusBadRequest)
		}
		must(t, call, "PUT", "/v1/settings/providers/mine", `{"base":"https://evil.example","key":"OPENAI_API_KEY"}`, http.StatusBadRequest)
	})
}

// The order is the models', across providers: Ollama first for the
// embeddings, NVIDIA's after it, and NVIDIA's text before Ollama's. Each
// model once; one taken out of its provider leaves the order.
func TestProvidersModelOrder(t *testing.T) {
	body := "providers:\n  - name: nvidia\n    models:\n      - {id: glm, caps: [text]}\n      - {id: nv-embed, caps: [embed]}\n" +
		"  - name: ollama\n    models:\n      - {id: nomic, caps: [embed]}\n      - {id: qwen, caps: [text]}\n"
	settingsAPI(t, body, map[string]string{"NVIDIA_API_KEY": "k"}, func(call callFn, path string) {
		for _, bad := range []string{`{"order":["ollama:nomic","nvidia:glm"]}`, `{"order":["ollama:nomic","nvidia:glm","nvidia:nv-embed","ollama:nomic"]}`, `{"order":["ollama:nomic","nvidia:glm","nvidia:nv-embed","ollama:nope"]}`} {
			must(t, call, "PUT", "/v1/settings/providers", bad, http.StatusBadRequest)
		}
		must(t, call, "PUT", "/v1/settings/providers", `{"order":["ollama:nomic","nvidia:glm","nvidia:nv-embed","ollama:qwen"]}`, http.StatusNoContent)
		fileHas(t, path, "order:", "ollama:nomic")
		if out := must(t, call, "GET", "/v1/settings/providers", "", http.StatusOK); !strings.Contains(out, `"order":["ollama:nomic","nvidia:glm","nvidia:nv-embed","ollama:qwen"]`) {
			t.Errorf("order: %s", out)
		}
		must(t, call, "PUT", "/v1/settings/providers/ollama", `{"models":[{"id":"qwen","caps":["text"]}]}`, http.StatusNoContent)
		out := must(t, call, "GET", "/v1/settings/providers", "", http.StatusOK)
		if !strings.Contains(out, `"order":["nvidia:glm","nvidia:nv-embed","ollama:qwen"]`) {
			t.Errorf("a model taken out stayed in the order: %s", out)
		}
	})
}

// A model of the list taken out alone: its provider keeps the others,
// and goes with the last; a name with a slash is one model.
func TestProvidersModelTakenOut(t *testing.T) {
	body := "providers:\n  - name: nvidia\n    title: NVIDIA\n    models:\n      - {id: z-ai/glm, caps: [text]}\n      - {id: nv-embed, caps: [embed]}\n" +
		"order: [\"nvidia:nv-embed\", \"nvidia:z-ai/glm\"]\n"
	settingsAPI(t, body, map[string]string{"NVIDIA_API_KEY": "k"}, func(call callFn, path string) {
		must(t, call, "DELETE", "/v1/settings/providers/nvidia/models/nope", "", http.StatusNotFound)
		must(t, call, "DELETE", "/v1/settings/providers/ollama/models/x", "", http.StatusNotFound)
		must(t, call, "DELETE", "/v1/settings/providers/nvidia/models/z-ai/glm", "", http.StatusNoContent)
		out := must(t, call, "GET", "/v1/settings/providers", "", http.StatusOK)
		if strings.Contains(out, "glm") || !strings.Contains(out, `"order":["nvidia:nv-embed"]`) || !strings.Contains(out, `"title":"NVIDIA"`) {
			t.Errorf("after taking glm out: %s", out)
		}
		must(t, call, "DELETE", "/v1/settings/providers/nvidia/models/nv-embed", "", http.StatusNoContent)
		if out := must(t, call, "GET", "/v1/settings/providers", "", http.StatusOK); strings.Contains(out, "nvidia") {
			t.Errorf("a provider without models stayed: %s", out)
		}
	})
}

// For each capability, the first model of the order that has it.
func TestListedFollowsTheOrder(t *testing.T) {
	f := &config{
		Providers: []providers.Entry{
			{Name: "nvidia", Models: []providers.Model{{ID: "glm", Caps: []string{"text"}}, {ID: "nv-embed", Caps: []string{"embed"}}}},
			{Name: "ollama", Models: []providers.Model{{ID: "nomic", Caps: []string{"embed"}}, {ID: "qwen", Caps: []string{"text"}}, {ID: "own", OnlyChosen: true}}},
		},
		Order: []string{"ollama:nomic", "nvidia:glm", "ollama:own"},
	}
	if err := f.checkOrder(); err != nil {
		t.Fatal(err)
	}
	if got := refs(f.listed()); got != "ollama:nomic nvidia:glm nvidia:nv-embed ollama:qwen" {
		t.Errorf("listed: %s", got)
	}
	if got := refs(f.withCap(catalog.Known{}, f.listed(), catalog.Embed)); got != "ollama:nomic nvidia:nv-embed" {
		t.Errorf("embeddings: %s", got)
	}
	if got := refs(f.withCap(catalog.Known{}, f.listed(), catalog.Text)); got != "nvidia:glm ollama:qwen" {
		t.Errorf("text: %s", got)
	}
	for _, bad := range [][]string{{"ollama:nope"}, {"x"}, {"nvidia:glm", "nvidia:glm"}} {
		if err := (&config{Providers: f.Providers, Order: bad}).checkOrder(); err == nil {
			t.Errorf("%v: accepted", bad)
		}
	}
}

// The hint tells a key from another, and never shows a short one.
func TestKeyHint(t *testing.T) {
	for key, want := range map[string]string{
		"nvapi-0123456789abcdefWXYZ": "nvap••••••••WXYZ",
		"short-key-1234":             "••••••••",
	} {
		if got := keyHint(key); got != want {
			t.Errorf("%s: %s, want %s", key, got, want)
		}
	}
}

func refs(list []providers.Ref) string {
	out := make([]string, 0, len(list))
	for _, m := range list {
		out = append(out, m.String())
	}
	return strings.Join(out, " ")
}

// fakeLister lists models: Anthropic's shape with x-api-key, else
// OpenAI's; a key with "wrong" in it is refused; down, it does not answer.
type fakeLister struct {
	key  string
	down bool
}

func (f *fakeLister) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.key = r.Header.Get("x-api-key") + r.Header.Get("Authorization")
	switch {
	case f.down:
		w.WriteHeader(http.StatusServiceUnavailable)
	case strings.Contains(f.key, "wrong"):
		w.WriteHeader(http.StatusUnauthorized)
	case r.Header.Get("x-api-key") != "":
		_, _ = io.WriteString(w, `{"data":[{"id":"claude-test","created_at":"2026-11-01T00:00:00Z"}]}`)
	default:
		_, _ = io.WriteString(w, `{"data":[{"id":"qwen3-32b"},{"id":"bge-m3-embed"}]}`)
	}
}

// Verify asks the provider for its models with its key, where its API
// takes it, and answers each with what it can do; a provider that does
// not answer gives the list last seen.
func TestProvidersVerify(t *testing.T) {
	fl := &fakeLister{}
	srv := httptest.NewServer(fl)
	defer srv.Close()
	body := "providers:\n  - name: custom\n    kind: anthropic\n    base: \"" + srv.URL + "\"\n    key: CUSTOM_KEY\n" +
		"  - name: remotehttp\n    base: \"http://llm.example.com/v1\"\n    key: CUSTOM_KEY\n"
	settingsAPI(t, body, map[string]string{"CUSTOM_KEY": "ant-custom"}, func(call callFn, _ string) {
		must(t, call, "POST", "/v1/settings/providers/chatgpt/verify", "", http.StatusBadRequest) // no secrets store: no sign-in
		out := must(t, call, "POST", "/v1/settings/providers/custom/verify", "", http.StatusOK)
		if fl.key != "ant-custom" || !strings.Contains(out, `"id":"claude-test"`) || !strings.Contains(out, `"images"`) {
			t.Fatalf("custom anthropic: key=%q %s", fl.key, out)
		}
		must(t, call, "POST", "/v1/settings/providers/remotehttp/verify", "", http.StatusBadGateway)
		// Not saved yet: the form's own address and key.
		out = must(t, call, "POST", "/v1/settings/providers/work/verify", `{"base":"`+srv.URL+`/v1","key":"CUSTOM_KEY"}`, http.StatusOK)
		if fl.key != "Bearer ant-custom" || !strings.Contains(out, "qwen3-32b") || !strings.Contains(out, `"defaults":{`) {
			t.Fatalf("compatible: key=%q %s", fl.key, out)
		}
		fl.down = true
		if out := must(t, call, "POST", "/v1/settings/providers/custom/verify", "", http.StatusOK); !strings.Contains(out, `"saved":true`) || !strings.Contains(out, "claude-test") {
			t.Fatalf("the list last seen: %s", out)
		}
	})
}

// A refused key is said, without the provider's answer; a vendor's key
// never goes to another address, saved or not.
func TestProvidersVerifyKeys(t *testing.T) {
	fl := &fakeLister{}
	srv := httptest.NewServer(fl)
	defer srv.Close()
	settingsAPI(t, "", map[string]string{"WRONG_KEY": "wrong", "OPENAI_API_KEY": "sk-openai"}, func(call callFn, _ string) {
		if out := must(t, call, "POST", "/v1/settings/providers/work/verify", `{"base":"`+srv.URL+`/v1","key":"WRONG_KEY"}`, http.StatusBadRequest); !strings.Contains(out, "PROVIDER_KEY_REFUSED") || strings.Contains(out, "wrong") {
			t.Fatalf("refused: %s", out)
		}
		fl.key = ""
		must(t, call, "POST", "/v1/settings/providers/work/verify", `{"base":"`+srv.URL+`/v1","key":"OPENAI_API_KEY"}`, http.StatusBadRequest)
		must(t, call, "POST", "/v1/settings/providers/openai/verify", `{"base":"`+srv.URL+`/v1"}`, http.StatusBadRequest)
		if fl.key != "" {
			t.Fatalf("a vendor's key went elsewhere: %q", fl.key)
		}
	})
}

// One's own provider is remembered for the add list, with the name people
// read, until it is forgotten; taking it out of the list keeps it there.
// A native is never remembered: it is in the catalog already.
func TestCustomProvidersRemembered(t *testing.T) {
	settingsAPI(t, "", map[string]string{"OPENAI_API_KEY": "k"}, func(call callFn, path string) {
		must(t, call, "PUT", "/v1/settings/providers/routerhub", `{"title":"RouterHub","base":"https://routerhub.example/v1","key":"ROUTERHUB_API_KEY","models":[{"id":"m","caps":["text"]}]}`, http.StatusNoContent)
		must(t, call, "PUT", "/v1/settings/providers/openai", `{"models":[{"id":"gpt","caps":["text"]}]}`, http.StatusNoContent)
		fileHas(t, path, "- name: routerhub\n    title: RouterHub")
		must(t, call, "DELETE", "/v1/settings/providers/routerhub", "", http.StatusNoContent)
		out := must(t, call, "GET", "/v1/catalog", "", http.StatusOK)
		if !strings.Contains(out, `"custom":[{"name":"routerhub","title":"RouterHub","base":"https://routerhub.example/v1","key":"ROUTERHUB_API_KEY"}]`) {
			t.Fatalf("remembered: %s", out)
		}
		must(t, call, "DELETE", "/v1/catalog/custom/routerhub", "", http.StatusNoContent)
		must(t, call, "DELETE", "/v1/catalog/custom/routerhub", "", http.StatusNotFound)
		if out := must(t, call, "GET", "/v1/catalog", "", http.StatusOK); !strings.Contains(out, `"custom":[]`) {
			t.Fatalf("forgotten: %s", out)
		}
	})
}

// ChatGPT signs in from the app: in a container by a code typed on any
// device; with no secrets store yet the sign-in sets one up, as a first
// key does; the provider then reads as signed in, and signing out forgets it.
func TestChatGPTSignInFromTheApp(t *testing.T) {
	srv := fakeOpenAI(t)
	prep := func(h *harness) { h.c.chatgptIssuer, h.c.chatgptBase = srv.URL, srv.URL }
	settingsAPIWith(t, "serve:\n  container: true\nproviders:\n  - name: chatgpt\n    models:\n      - id: gpt-a\n", nil, prep, func(call callFn, path string) {
		if out := must(t, call, "GET", "/v1/settings/providers", "", http.StatusOK); !strings.Contains(out, `"key_set":false`) {
			t.Fatalf("signed in before: %s", out)
		}
		if out := must(t, call, "POST", "/v1/settings/providers/chatgpt/signin", "", http.StatusOK); !strings.Contains(out, `"code":"WXYZ-0000"`) {
			t.Fatalf("no code: %s", out)
		}
		if !eventually.Until(func() bool {
			return strings.Contains(must(t, call, "GET", "/v1/settings/providers/chatgpt/signin", "", http.StatusOK), `"done"`)
		}) {
			t.Fatal("never signed in: " + must(t, call, "GET", "/v1/settings/providers/chatgpt/signin", "", http.StatusOK))
		}
		if out := must(t, call, "GET", "/v1/settings/providers", "", http.StatusOK); !strings.Contains(out, `"key_set":true`) {
			t.Fatalf("not signed in after: %s", out)
		}
		fileHas(t, path, "secrets:")
		must(t, call, "POST", "/v1/settings/providers/chatgpt/signout", "", http.StatusNoContent)
		if out := must(t, call, "GET", "/v1/settings/providers", "", http.StatusOK); !strings.Contains(out, `"key_set":false`) {
			t.Fatalf("still signed in: %s", out)
		}
	})
}

// 02/12: a scoped key that may not list the models (ElevenLabs) is said
// with the permission it lacks, not as a refused key, and no list last
// seen stands in for it.
func TestProvidersVerifyKeyPermission(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"detail":{"status":"missing_permissions","message":"The API key you used is missing the permission models_read to execute this operation."}}`)
	}))
	defer srv.Close()
	settingsAPI(t, "", map[string]string{"SCOPED_KEY": "k"}, func(call callFn, _ string) {
		out := must(t, call, "POST", "/v1/settings/providers/work/verify", `{"base":"`+srv.URL+`/v1","key":"SCOPED_KEY"}`, http.StatusBadRequest)
		if !strings.Contains(out, "PROVIDER_KEY_PERMISSION") || !strings.Contains(out, "the key lacks the permission models_read") {
			t.Fatalf("%s", out)
		}
	})
	for body, want := range map[string]string{
		`missing the permission voices_read.`: "voices_read",
		`missing the permission <script>`:     "",
		`{"error":"invalid key"}`:             "",
	} {
		if got := missingPermission(strings.NewReader(body)); got != want {
			t.Errorf("%s: %q", body, got)
		}
	}
}

// 02/12: Vertex AI lists no models to an API key: the key is tried by
// counting a word's tokens (a model the project lacks, 404, still says
// the key is good), its models are named by hand.
func TestProvidersVerifyVertex(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case !strings.HasSuffix(r.URL.Path, ":countTokens"):
			w.WriteHeader(http.StatusTeapot)
		case r.Header.Get("x-goog-api-key") != "good":
			w.WriteHeader(http.StatusUnauthorized)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	settingsAPI(t, "", map[string]string{"VX_GOOD": "good", "VX_BAD": "bad"}, func(call callFn, _ string) {
		out := must(t, call, "POST", "/v1/settings/providers/vertex/verify", `{"base":"`+srv.URL+`","key":"VX_GOOD"}`, http.StatusOK)
		if !strings.Contains(out, `"by_hand":true`) {
			t.Fatalf("good key: %s", out)
		}
		must(t, call, "POST", "/v1/settings/providers/vertex/verify", `{"base":"`+srv.URL+`","key":"VX_BAD"}`, http.StatusBadRequest)
	})
}

// A store another answer set up a moment ago, on disk but not yet in
// force, is put in force before the sign-in reads it: the sign-in does not
// ask for `ringil setup` because the watcher has not caught up.
func TestChatGPTSignInStoreNotYetInForce(t *testing.T) {
	srv := fakeOpenAI(t)
	var h *harness
	prep := func(x *harness) { h = x; h.c.chatgptIssuer, h.c.chatgptBase = srv.URL, srv.URL }
	body := "serve:\n  container: true\nproviders:\n  - name: chatgpt\n    models:\n      - id: gpt-a\n"
	settingsAPIWith(t, body, nil, prep, func(call callFn, path string) {
		must(t, call, "PUT", "/v1/settings/secrets/SOME_KEY", `{"value":"x"}`, http.StatusNoContent) // the store, on disk and in force
		withStore, err := os.ReadFile(path)                                                          // #nosec G304 -- the test's own file
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := h.c.settings.settle(settleWait); err != nil || h.c.conf().Secrets.Store != "" {
			t.Fatalf("store still in force: %v", err)
		}
		if err := os.WriteFile(path, withStore, 0o600); err != nil { // on disk again, the watcher not told
			t.Fatal(err)
		}
		if out := must(t, call, "POST", "/v1/settings/providers/chatgpt/signin", "", http.StatusOK); !strings.Contains(out, `"code":"WXYZ-0000"`) {
			t.Fatalf("no code: %s", out)
		}
	})
}
