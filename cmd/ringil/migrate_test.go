// migrate_test.go
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"github.com/agilira/orpheus/pkg/orpheus"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/agilira/argus"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

// migrated moves body as a file would be moved, and gives the writer
// after it with the lines said.
func migrated(t *testing.T, body, envProvider string) (*argus.ConfigWriter, []string, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ringil.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	w, err := argus.NewConfigWriter(path, argus.FormatYAML, nil)
	if err != nil {
		t.Fatal(err)
	}
	notes, err := migrateFile(w, runProvider{name: envProvider, fromEnv: envProvider != ""})
	return w, notes, err
}

// Each form of the file seen since the models list (23/11) moves to the
// providers list as written here by hand.
func TestMigrateForms(t *testing.T) {
	for _, tc := range []struct {
		name, body, env string
		want            []providerEntry
		profiles        map[string][]string
		note            string
	}{
		{name: "models in order, grouped by provider",
			body: "models: [anthropic:claude-opus-5-5, ollama:qwen3:8b, anthropic:claude-haiku-5-5]\n",
			want: []providerEntry{{Name: "anthropic", Models: []modelEntry{{ID: "claude-opus-5-5"}, {ID: "claude-haiku-5-5"}}},
				{Name: "ollama", Models: []modelEntry{{ID: "qwen3:8b"}}}},
			note: "cannot be kept"},
		{name: "own providers, key_env to key, the unused after",
			body: "models: [work:m]\nproviders:\n  work: {base: \"https://w.example/v1\", key_env: WORK_KEY}\n  gw: {kind: anthropic, base: \"https://gw.example\", key_env: GW_KEY}\n",
			want: []providerEntry{{Name: "work", Base: "https://w.example/v1", Key: "WORK_KEY", Models: []modelEntry{{ID: "m"}}},
				{Name: "gw", Kind: "anthropic", Base: "https://gw.example", Key: "GW_KEY"}}},
		{name: "images for compatible models only",
			body: "models: [work:m, anthropic:c]\nimages: true\nproviders:\n  work: {base: \"https://w.example/v1\"}\n",
			want: []providerEntry{{Name: "work", Base: "https://w.example/v1", Models: []modelEntry{{ID: "m", Caps: []string{"text", "images"}}}},
				{Name: "anthropic", Models: []modelEntry{{ID: "c"}}}}},
		{name: "voice to its provider, else the main one",
			body: "models: [openai:m]\ntranscribe: {model: whisper-1}\nspeech: {model: tts, voice: alloy, provider: work}\nproviders:\n  work: {base: \"https://w.example/v1\"}\n",
			want: []providerEntry{{Name: "openai", Models: []modelEntry{{ID: "m"}, {ID: "whisper-1", Caps: []string{"transcribe"}}}},
				{Name: "work", Base: "https://w.example/v1", Voice: "alloy", Models: []modelEntry{{ID: "tts", Caps: []string{"speech"}}}}}},
		{name: "embed_model at the main provider",
			body: "models: [openai:m]\nembed_model: e\n",
			want: []providerEntry{{Name: "openai", Models: []modelEntry{{ID: "m"}, {ID: "e", Caps: []string{"embed"}}}}}},
		{name: "embed_model at the environment's provider",
			body: "embed_model: e\n", env: "openai",
			want: []providerEntry{{Name: "openai", Models: []modelEntry{{ID: "e", Caps: []string{"embed"}}}}}},
		{name: "embed_model with no provider at all", body: "embed_model: e\n", note: "left out"},
		{name: "Ollama's embedder, at another address",
			body: "models: [openai:m]\nembed_model: ignored\nembedder: {kind: ollama, url: \"http://gpu.lan:11434\", model: qwen3-embedding, document_prefix: \"d: \"}\n",
			want: []providerEntry{{Name: "openai", Models: []modelEntry{{ID: "m"}}},
				{Name: "ollama", Base: "http://gpu.lan:11434/v1", Models: []modelEntry{{ID: "qwen3-embedding", Caps: []string{"embed"}}}}}},
		{name: "Ollama chats here, embeds there: each keeps its host (audit 01/12)",
			body: "models: [ollama:qwen3:8b]\nembedder: {kind: ollama, url: \"http://gpu.lan:11434\", model: e}\n",
			want: []providerEntry{{Name: "ollama", Models: []modelEntry{{ID: "qwen3:8b"}}},
				{Name: "ollama-embed", Kind: "ollama", Base: "http://gpu.lan:11434/v1", Models: []modelEntry{{ID: "e", Caps: []string{"embed"}}}}}},
		{name: "Ollama chats there, embeds here (audit 01/12)",
			body: "models: [ollama:q]\nproviders:\n  ollama: {base: \"http://gpu.lan:11434/v1\"}\nembedder: {kind: ollama, model: e}\n",
			want: []providerEntry{{Name: "ollama", Base: "http://gpu.lan:11434/v1", Models: []modelEntry{{ID: "q"}}},
				{Name: "ollama-embed", Kind: "ollama", Base: ollamaBase, Models: []modelEntry{{ID: "e", Caps: []string{"embed"}}}}}},
		{name: "the new form with an old key pasted in keeps its providers (audit 01/12)",
			body: "providers:\n  - name: anthropic\n    models:\n      - id: c\n  - name: work\n    base: \"https://w.example/v1\"\n    key: W\nembed_model: e\n", env: "work",
			want: []providerEntry{{Name: "anthropic", Models: []modelEntry{{ID: "c"}}},
				{Name: "work", Base: "https://w.example/v1", Key: "W", Models: []modelEntry{{ID: "e", Caps: []string{"embed"}}}}}},
		{name: "a profile's images without models goes (audit 01/12)",
			body: "models: [openai:m]\nprofiles:\n  p: {images: true}\n",
			want: []providerEntry{{Name: "openai", Models: []modelEntry{{ID: "m"}}}}, profiles: map[string][]string{"p": nil}},
		{name: "voice at a provider without audio is left out (audit 01/12)",
			body: "models: [anthropic:c]\ntranscribe: {model: whisper-1}\n",
			want: []providerEntry{{Name: "anthropic", Models: []modelEntry{{ID: "c"}}}}, note: "never answered"},
		{name: "the environment's provider is the main one, as at a run",
			body: "models: [anthropic:c]\nembed_model: e\n", env: "openai",
			want: []providerEntry{{Name: "anthropic", Models: []modelEntry{{ID: "c"}}}, {Name: "openai", Models: []modelEntry{{ID: "e", Caps: []string{"embed"}}}}}},
		{name: "under a secrets store the environment names no provider (audit 01/12)",
			body: "secrets: {store: file}\nmodels: [anthropic:c]\nembed_model: e\n", env: "deepseek",
			want: []providerEntry{{Name: "anthropic", Models: []modelEntry{{ID: "c"}}}}, note: "left out"},
		{name: "a role at the main provider keeps the embedding model it used (audit 01/12)",
			body:     "models: [openai:m]\nembed_model: e\nprofiles:\n  w: {models: [\"openai:mini\"]}\n  o: {models: [\"deepseek:d\"]}\n",
			want:     []providerEntry{{Name: "openai", Models: []modelEntry{{ID: "m"}, {ID: "e", Caps: []string{"embed"}}}}},
			profiles: map[string][]string{"w": {"openai:mini", "openai:e"}}},
		{name: "a profile's embed_model at a provider without embeddings is left out",
			body: "profiles:\n  x: {models: [\"anthropic:m\"], embed_model: e}\n",
			want: nil, profiles: map[string][]string{"x": {"anthropic:m"}}, note: "has no embedding models"},
		{name: "Ollama used by a profile keeps its host; the embedder gets its own (audit 01/12)",
			body: "models: [openai:m]\nembedder: {kind: ollama, url: \"gpu.lan:11434\", model: e}\nprofiles:\n  local: {models: [\"ollama:q\"]}\n",
			want: []providerEntry{{Name: "openai", Models: []modelEntry{{ID: "m"}}}, {Name: "ollama"},
				{Name: "ollama-embed", Kind: "ollama", Base: "http://gpu.lan:11434/v1", Models: []modelEntry{{ID: "e", Caps: []string{"embed"}}}}},
			profiles: map[string][]string{"local": {"ollama:q", "ollama-embed:e"}}},
		{name: "an address ending in /v1 is not doubled",
			body: "models: [openai:m]\nembedder: {kind: ollama, url: \"http://gpu.lan:11434/v1/\", model: e}\n",
			want: []providerEntry{{Name: "openai", Models: []modelEntry{{ID: "m"}}},
				{Name: "ollama", Base: "http://gpu.lan:11434/v1", Models: []modelEntry{{ID: "e", Caps: []string{"embed"}}}}}},
		{name: "Ollama's embedder wins over a role's embed_model, as before (audit 01/12)",
			body:     "models: [openai:m]\nembedder: {kind: ollama, model: e}\nprofiles:\n  p: {models: [\"openai:mini\"], embed_model: x}\n",
			want:     []providerEntry{{Name: "openai", Models: []modelEntry{{ID: "m"}}}, {Name: "ollama", Models: []modelEntry{{ID: "e", Caps: []string{"embed"}}}}},
			profiles: map[string][]string{"p": {"openai:mini", "ollama:e"}}, note: "x left out"},
		{name: "a role at the main provider kept the main embedding model, not its own (audit 01/12)",
			body:     "models: [openai:m]\nembed_model: small\nprofiles:\n  p: {models: [\"openai:mini\"], embed_model: large}\n",
			want:     []providerEntry{{Name: "openai", Models: []modelEntry{{ID: "m"}, {ID: "small", Caps: []string{"embed"}}}}},
			profiles: map[string][]string{"p": {"openai:mini", "openai:small"}}, note: "large left out"},
		{name: "the new form with an old key and no other hint: its first provider (audit 01/12)",
			body: "providers:\n  - name: openai\n    models:\n      - id: m\nembed_model: e\n",
			want: []providerEntry{{Name: "openai", Models: []modelEntry{{ID: "m"}, {ID: "e", Caps: []string{"embed"}}}}}},
		{name: "a voice without its model is said", body: "models: [openai:m]\nspeech: {voice: nova}\n",
			want: []providerEntry{{Name: "openai", Models: []modelEntry{{ID: "m"}}}}, note: "speech.voice"},
		{name: "Ollama's embedder was every role's",
			body:     "models: [openai:m]\nembedder: {kind: ollama, model: e}\nprofiles:\n  o: {models: [\"deepseek:d\"]}\n",
			want:     []providerEntry{{Name: "openai", Models: []modelEntry{{ID: "m"}}}, {Name: "ollama", Models: []modelEntry{{ID: "e", Caps: []string{"embed"}}}}},
			profiles: map[string][]string{"o": {"deepseek:d", "ollama:e"}}},
		{name: "a profile's images and embed_model, kept to it",
			body: "models: [openai:m]\nprofiles:\n  local: {models: [\"ollama:l\"], images: true, embed_model: le}\n",
			want: []providerEntry{{Name: "openai", Models: []modelEntry{{ID: "m"}}},
				{Name: "ollama", Models: []modelEntry{{ID: "l", Caps: []string{"text", "images"}, OnlyChosen: true}, {ID: "le", Caps: []string{"embed"}, OnlyChosen: true}}}},
			profiles: map[string][]string{"local": {"ollama:l", "ollama:le"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, notes, err := migrated(t, tc.body, tc.env)
			if err != nil {
				t.Fatal(err)
			}
			if got := providersFrom(w.GetValue("providers")); !reflect.DeepEqual(nilIfEmpty(got), tc.want) {
				t.Errorf("providers\n got %+v\nwant %+v", got, tc.want)
			}
			checkMoved(t, w, tc.profiles)
			if err := (&config{Providers: providersFrom(w.GetValue("providers"))}).checkProviders(); err != nil {
				t.Errorf("the file moved is refused: %v", err)
			}
			if tc.note != "" && !strings.Contains(strings.Join(notes, "\n"), tc.note) {
				t.Errorf("notes %q lack %q", notes, tc.note)
			}
		})
	}
}

// checkMoved: no setting of the earlier form is left, and the profiles'
// models are profiles'.
func checkMoved(t *testing.T, w *argus.ConfigWriter, profiles map[string][]string) {
	t.Helper()
	for _, k := range oldKeys {
		if w.GetValue(k) != nil {
			t.Errorf("%s left", k)
		}
	}
	for name, want := range profiles {
		if got := stringsOf(w.GetValue("profiles." + name + ".models")); !reflect.DeepEqual(got, want) {
			t.Errorf("profile %s: %v, want %v", name, got, want)
		}
		if w.GetValue("profiles."+name+".images") != nil || w.GetValue("profiles."+name+".embed_model") != nil {
			t.Errorf("profile %s keeps images or embed_model", name)
		}
	}
}

func nilIfEmpty(list []providerEntry) []providerEntry {
	if len(list) == 0 {
		return nil
	}
	return list
}

// A file already of the providers list's form is not touched.
func TestMigrateLeavesTheNewForm(t *testing.T) {
	for _, body := range []string{
		"providers:\n  - name: openai\n    models:\n      - id: m\nmax_turns: 3\n",
		"max_turns: 3\n",
		"",
	} {
		w, notes, err := migrated(t, body, "")
		if err != nil || w.HasChanges() || len(notes) != 0 {
			t.Errorf("%q: changed %v, %v, %v", body, w.HasChanges(), notes, err)
		}
	}
}

// A file moved, moved again, stays as it is: one backup, its comments
// and other settings kept.
func TestMigrateIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ringil.yaml")
	if err := os.WriteFile(path, []byte("# mine\nmodels: [openai:m, deepseek:d]\nembed_model: e\nmax_turns: 3\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := newCLI(strings.NewReader(""), &strings.Builder{}, &strings.Builder{})
	if err := c.migrateConfig(path, runProvider{}); err != nil {
		t.Fatal(err)
	}
	once, _ := os.ReadFile(path)
	if err := c.migrateConfig(path, runProvider{}); err != nil {
		t.Fatal(err)
	}
	twice, _ := os.ReadFile(path)
	baks, _ := filepath.Glob(path + ".bak-*")
	if string(once) != string(twice) || len(baks) != 1 || !strings.Contains(string(once), "# mine") || !strings.Contains(string(once), "max_turns: 3") {
		t.Fatalf("%d backups\n%s\n---\n%s", len(baks), once, twice)
	}
}

// The forms of before the models list are refused, saying what to do;
// the file is not written.
func TestMigrateRefusesTheOlderForms(t *testing.T) {
	for body, want := range map[string]string{
		"model: m\nprovider: openai\n":                    "model and provider are gone",
		"base: https://x.example/v1\n":                    "base and key_env are gone",
		"speech: {model: t, key_env: K}\n":                "speech: base and key_env are gone",
		"profiles:\n  p: {provider: openai, model: m}\n":  "profiles.p: model and provider are gone",
		"profiles:\n  p: {base: \"https://x.example\"}\n": "profiles.p: base and key_env are gone",
	} {
		w, _, err := migrated(t, body, "")
		if err == nil || !strings.Contains(err.Error(), want) || w.HasChanges() {
			t.Errorf("%q: %v (changed %v)", body, err, w.HasChanges())
		}
	}
}

// A file others can write is not moved: it is refused, as its reading is.
func TestMigrateRefusesAFileOthersCanWrite(t *testing.T) {
	if os.PathSeparator == '\\' {
		t.Skip("no such mode bits on Windows")
	}
	path := filepath.Join(t.TempDir(), "ringil.yaml")
	if err := os.WriteFile(path, []byte("models: [openai:m]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o666); err != nil {
		t.Fatal(err)
	}
	c := newCLI(strings.NewReader(""), &strings.Builder{}, &strings.Builder{})
	if err := c.migrateConfig(path, runProvider{}); err == nil {
		t.Fatal("a file others can write was moved")
	}
	if b, _ := os.ReadFile(path); string(b) != "models: [openai:m]\n" {
		t.Fatalf("written: %q", b)
	}
}

// The main provider of a run (RINGIL_PROVIDER in an --env-file, as in a
// container) is where embed_model goes, as the run used it; the old
// variables of the environment are said (audit 01/12).
func TestMigrateFollowsTheRunsProvider(t *testing.T) {
	h := newHarness(t, "", fake.Reply("ok"))
	path := writeConfig(t, h.dir, "models: [anthropic:c]\nembed_model: e\n")
	file := envFile(t, 0o600, "RINGIL_PROVIDER=openai\nRINGIL_MODEL=m\nRINGIL_IMAGES=1\nOPENAI_API_KEY=k\n")
	if code := h.run("--env-file", file, "--no-tools", "run", "x"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), "- name: openai\n    models:\n      - id: e\n        caps: [embed]") {
		t.Errorf("embed_model not at the run's provider:\n%s", b)
	}
	if !strings.Contains(h.err.String(), "RINGIL_IMAGES is gone") {
		t.Errorf("the old variable was not said: %s", h.err)
	}
}

// 02/12: google at its OpenAI-compatible address goes to its own API, at
// its own address; the rest of the file stays.
func TestMigrateGoogleToItsAPI(t *testing.T) {
	for _, body := range []string{
		"providers:\n  - name: google\n    base: https://generativelanguage.googleapis.com/v1beta/openai/\n    key: GEMINI_API_KEY\n    models:\n      - id: gemini-x\n        caps: [text, images]\n  - name: openai\n    models:\n      - id: m\nmax_turns: 3\n",
		"models: [google:gemini-x]\nproviders:\n  google: {base: \"https://generativelanguage.googleapis.com/v1beta/openai\"}\n",
	} {
		movedGoogle(t, body)
	}
	w, _, _ := migrated(t, "providers:\n  - name: google\n    base: https://generativelanguage.googleapis.com/v1beta/openai\n    key: GEMINI_API_KEY\n    models:\n      - id: gemini-x\n        caps: [text, images]\nmax_turns: 3\n", "")
	list := providersFrom(w.GetValue("providers"))
	if list[0].Key != "GEMINI_API_KEY" || !reflect.DeepEqual(list[0].Models[0].Caps, []string{"text", "images"}) || w.GetValue("max_turns") != 3 {
		t.Errorf("%+v %v", list, w.GetValue("max_turns"))
	}
}

// movedGoogle moves body and wants google first, at its own address.
func movedGoogle(t *testing.T, body string) {
	t.Helper()
	w, notes, err := migrated(t, body, "")
	if err != nil || !w.HasChanges() || !strings.Contains(strings.Join(notes, " "), "Google's own API") {
		t.Fatalf("%q: %v %v", body, notes, err)
	}
	list := providersFrom(w.GetValue("providers"))
	if len(list) == 0 || list[0].Name != "google" || list[0].Base != "" || list[0].Models[0].ID != "gemini-x" {
		t.Errorf("%q: %+v", body, list)
	}
}

// A file of before with serve.replies (voice answers, gone: the chats are
// text only) loses it, the rest and a backup kept, and loads.
func TestRepliesIsDropped(t *testing.T) {
	h := newHarness(t, "")
	path := writeConfig(t, h.dir, "# mine\nserve:\n  replies: voice\n  language: it\nmax_turns: 3\n")
	loaded(t, h.c, nil, func(*orpheus.Context) error {
		if h.c.conf().Serve.Language != "it" {
			t.Fatalf("serve %+v", h.c.conf().Serve)
		}
		return nil
	})
	data, _ := os.ReadFile(path)
	baks, _ := filepath.Glob(path + ".bak-*")
	if strings.Contains(string(data), "replies") || !strings.Contains(string(data), "# mine") || !strings.Contains(string(data), "language: it") || len(baks) != 1 {
		t.Fatalf("%d backups\n%s", len(baks), data)
	}
}

// 10/12: the main agent is Ringil, ours: a file of before with its title
// and description loses them, its model and instructions kept.
func TestMainAgentTitleIsDropped(t *testing.T) {
	h := newHarness(t, "")
	mine := filepath.Join(t.TempDir(), "mine.md")
	if err := os.WriteFile(mine, []byte("Be brief."), 0o600); err != nil {
		t.Fatal(err)
	}
	path := writeConfig(t, h.dir, "models: [openai:m]\nagent:\n  title: Vendite\n  description: segue i clienti\n  default_model: 'openai:m'\n  instructions: '"+filepath.ToSlash(mine)+"'\n")
	loaded(t, h.c, nil, func(*orpheus.Context) error {
		if a := h.c.conf().Agent; a.Title != "" || a.Description != "" || a.Model != "openai:m" || filepath.Base(a.Instructions) != "mine.md" {
			t.Fatalf("agent %+v", a)
		}
		return nil
	})
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), "Vendite") || strings.Contains(string(data), "segue") || !strings.Contains(string(data), "mine.md") {
		t.Fatalf("%s", data)
	}
}
