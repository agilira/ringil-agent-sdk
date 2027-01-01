// migrate_test.go
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/agilira/orpheus/pkg/orpheus"

	"github.com/agilira/argus"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/yamlval"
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
		want            []providers.Entry
		profiles        map[string][]string
		note            string
	}{
		{name: "models in order, grouped by provider",
			body: "models: [anthropic:claude-opus-5-5, ollama:qwen3:8b, anthropic:claude-haiku-5-5]\n",
			want: []providers.Entry{{Name: "anthropic", Models: []providers.Model{{ID: "claude-opus-5-5"}, {ID: "claude-haiku-5-5"}}},
				{Name: "ollama", Models: []providers.Model{{ID: "qwen3:8b"}}}},
			note: "cannot be kept"},
		{name: "own providers, key_env to key, the unused after",
			body: "models: [work:m]\nproviders:\n  work: {base: \"https://w.example/v1\", key_env: WORK_KEY}\n  gw: {kind: anthropic, base: \"https://gw.example\", key_env: GW_KEY}\n",
			want: []providers.Entry{{Name: "work", Base: "https://w.example/v1", Key: "WORK_KEY", Models: []providers.Model{{ID: "m"}}},
				{Name: "gw", Kind: "anthropic", Base: "https://gw.example", Key: "GW_KEY"}}},
		{name: "images for compatible models only",
			body: "models: [work:m, anthropic:c]\nimages: true\nproviders:\n  work: {base: \"https://w.example/v1\"}\n",
			want: []providers.Entry{{Name: "work", Base: "https://w.example/v1", Models: []providers.Model{{ID: "m", Caps: []string{"text", "images"}}}},
				{Name: "anthropic", Models: []providers.Model{{ID: "c"}}}}},
		{name: "voice to its provider, else the main one",
			body: "models: [openai:m]\ntranscribe: {model: whisper-1}\nspeech: {model: tts, voice: alloy, provider: work}\nproviders:\n  work: {base: \"https://w.example/v1\"}\n",
			want: []providers.Entry{{Name: "openai", Models: []providers.Model{{ID: "m"}, {ID: "whisper-1", Caps: []string{"transcribe"}}}},
				{Name: "work", Base: "https://w.example/v1", Voice: "alloy", Models: []providers.Model{{ID: "tts", Caps: []string{"speech"}}}}}},
		{name: "embed_model at the main provider",
			body: "models: [openai:m]\nembed_model: e\n",
			want: []providers.Entry{{Name: "openai", Models: []providers.Model{{ID: "m"}, {ID: "e", Caps: []string{"embed"}}}}}},
		{name: "embed_model at the environment's provider",
			body: "embed_model: e\n", env: "openai",
			want: []providers.Entry{{Name: "openai", Models: []providers.Model{{ID: "e", Caps: []string{"embed"}}}}}},
		{name: "embed_model with no provider at all", body: "embed_model: e\n", note: "left out"},
		{name: "Ollama's embedder, at another address",
			body: "models: [openai:m]\nembed_model: ignored\nembedder: {kind: ollama, url: \"http://gpu.lan:11434\", model: qwen3-embedding, document_prefix: \"d: \"}\n",
			want: []providers.Entry{{Name: "openai", Models: []providers.Model{{ID: "m"}}},
				{Name: "ollama", Base: "http://gpu.lan:11434/v1", Models: []providers.Model{{ID: "qwen3-embedding", Caps: []string{"embed"}}}}}},
		{name: "Ollama chats here, embeds there: each keeps its host (audit 01/12)",
			body: "models: [ollama:qwen3:8b]\nembedder: {kind: ollama, url: \"http://gpu.lan:11434\", model: e}\n",
			want: []providers.Entry{{Name: "ollama", Models: []providers.Model{{ID: "qwen3:8b"}}},
				{Name: "ollama-embed", Kind: "ollama", Base: "http://gpu.lan:11434/v1", Models: []providers.Model{{ID: "e", Caps: []string{"embed"}}}}}},
		{name: "Ollama chats there, embeds here (audit 01/12)",
			body: "models: [ollama:q]\nproviders:\n  ollama: {base: \"http://gpu.lan:11434/v1\"}\nembedder: {kind: ollama, model: e}\n",
			want: []providers.Entry{{Name: "ollama", Base: "http://gpu.lan:11434/v1", Models: []providers.Model{{ID: "q"}}},
				{Name: "ollama-embed", Kind: "ollama", Base: providers.OllamaBase, Models: []providers.Model{{ID: "e", Caps: []string{"embed"}}}}}},
		{name: "the new form with an old key pasted in keeps its providers (audit 01/12)",
			body: "providers:\n  - name: anthropic\n    models:\n      - id: c\n  - name: work\n    base: \"https://w.example/v1\"\n    key: W\nembed_model: e\n", env: "work",
			want: []providers.Entry{{Name: "anthropic", Models: []providers.Model{{ID: "c"}}},
				{Name: "work", Base: "https://w.example/v1", Key: "W", Models: []providers.Model{{ID: "e", Caps: []string{"embed"}}}}}},
		{name: "a profile's images without models goes (audit 01/12)",
			body: "models: [openai:m]\nprofiles:\n  p: {images: true}\n",
			want: []providers.Entry{{Name: "openai", Models: []providers.Model{{ID: "m"}}}}, profiles: map[string][]string{"p": nil}},
		{name: "voice at a provider without audio is left out (audit 01/12)",
			body: "models: [anthropic:c]\ntranscribe: {model: whisper-1}\n",
			want: []providers.Entry{{Name: "anthropic", Models: []providers.Model{{ID: "c"}}}}, note: "never answered"},
		{name: "the environment's provider is the main one, as at a run",
			body: "models: [anthropic:c]\nembed_model: e\n", env: "openai",
			want: []providers.Entry{{Name: "anthropic", Models: []providers.Model{{ID: "c"}}}, {Name: "openai", Models: []providers.Model{{ID: "e", Caps: []string{"embed"}}}}}},
		{name: "under a secrets store the environment names no provider (audit 01/12)",
			body: "secrets: {store: file}\nmodels: [anthropic:c]\nembed_model: e\n", env: "deepseek",
			want: []providers.Entry{{Name: "anthropic", Models: []providers.Model{{ID: "c"}}}}, note: "left out"},
		{name: "a role at the main provider keeps the embedding model it used (audit 01/12)",
			body:     "models: [openai:m]\nembed_model: e\nprofiles:\n  w: {models: [\"openai:mini\"]}\n  o: {models: [\"deepseek:d\"]}\n",
			want:     []providers.Entry{{Name: "openai", Models: []providers.Model{{ID: "m"}, {ID: "e", Caps: []string{"embed"}}}}},
			profiles: map[string][]string{"w": {"openai:mini", "openai:e"}}},
		{name: "a profile's embed_model at a provider without embeddings is left out",
			body: "profiles:\n  x: {models: [\"anthropic:m\"], embed_model: e}\n",
			want: nil, profiles: map[string][]string{"x": {"anthropic:m"}}, note: "has no embedding models"},
		{name: "Ollama used by a profile keeps its host; the embedder gets its own (audit 01/12)",
			body: "models: [openai:m]\nembedder: {kind: ollama, url: \"gpu.lan:11434\", model: e}\nprofiles:\n  local: {models: [\"ollama:q\"]}\n",
			want: []providers.Entry{{Name: "openai", Models: []providers.Model{{ID: "m"}}}, {Name: "ollama"},
				{Name: "ollama-embed", Kind: "ollama", Base: "http://gpu.lan:11434/v1", Models: []providers.Model{{ID: "e", Caps: []string{"embed"}}}}},
			profiles: map[string][]string{"local": {"ollama:q", "ollama-embed:e"}}},
		{name: "an address ending in /v1 is not doubled",
			body: "models: [openai:m]\nembedder: {kind: ollama, url: \"http://gpu.lan:11434/v1/\", model: e}\n",
			want: []providers.Entry{{Name: "openai", Models: []providers.Model{{ID: "m"}}},
				{Name: "ollama", Base: "http://gpu.lan:11434/v1", Models: []providers.Model{{ID: "e", Caps: []string{"embed"}}}}}},
		{name: "Ollama's embedder wins over a role's embed_model, as before (audit 01/12)",
			body:     "models: [openai:m]\nembedder: {kind: ollama, model: e}\nprofiles:\n  p: {models: [\"openai:mini\"], embed_model: x}\n",
			want:     []providers.Entry{{Name: "openai", Models: []providers.Model{{ID: "m"}}}, {Name: "ollama", Models: []providers.Model{{ID: "e", Caps: []string{"embed"}}}}},
			profiles: map[string][]string{"p": {"openai:mini", "ollama:e"}}, note: "x left out"},
		{name: "a role at the main provider kept the main embedding model, not its own (audit 01/12)",
			body:     "models: [openai:m]\nembed_model: small\nprofiles:\n  p: {models: [\"openai:mini\"], embed_model: large}\n",
			want:     []providers.Entry{{Name: "openai", Models: []providers.Model{{ID: "m"}, {ID: "small", Caps: []string{"embed"}}}}},
			profiles: map[string][]string{"p": {"openai:mini", "openai:small"}}, note: "large left out"},
		{name: "the new form with an old key and no other hint: its first provider (audit 01/12)",
			body: "providers:\n  - name: openai\n    models:\n      - id: m\nembed_model: e\n",
			want: []providers.Entry{{Name: "openai", Models: []providers.Model{{ID: "m"}, {ID: "e", Caps: []string{"embed"}}}}}},
		{name: "a voice without its model is said", body: "models: [openai:m]\nspeech: {voice: nova}\n",
			want: []providers.Entry{{Name: "openai", Models: []providers.Model{{ID: "m"}}}}, note: "speech.voice"},
		{name: "Ollama's embedder was every role's",
			body:     "models: [openai:m]\nembedder: {kind: ollama, model: e}\nprofiles:\n  o: {models: [\"deepseek:d\"]}\n",
			want:     []providers.Entry{{Name: "openai", Models: []providers.Model{{ID: "m"}}}, {Name: "ollama", Models: []providers.Model{{ID: "e", Caps: []string{"embed"}}}}},
			profiles: map[string][]string{"o": {"deepseek:d", "ollama:e"}}},
		{name: "a profile's images and embed_model, kept to it",
			body: "models: [openai:m]\nprofiles:\n  local: {models: [\"ollama:l\"], images: true, embed_model: le}\n",
			want: []providers.Entry{{Name: "openai", Models: []providers.Model{{ID: "m"}}},
				{Name: "ollama", Models: []providers.Model{{ID: "l", Caps: []string{"text", "images"}, OnlyChosen: true}, {ID: "le", Caps: []string{"embed"}, OnlyChosen: true}}}},
			profiles: map[string][]string{"local": {"ollama:l", "ollama:le"}}},
		{name: "a model that writes, hears and speaks is one, with all",
			body: "models: [openai:m]\ntranscribe: {model: m}\nspeech: {model: m}\n",
			want: []providers.Entry{{Name: "openai", Models: []providers.Model{{ID: "m", Caps: []string{"text", "transcribe", "speech"}}}}}},
		{name: "a main model that reads images for a profile reads them for all",
			body: "models: [openai:m]\nprofiles:\n  p: {models: [\"openai:m\"], images: true}\n",
			want: []providers.Entry{{Name: "openai", Models: []providers.Model{{ID: "m", Caps: []string{"text", "images"}}}}}, profiles: map[string][]string{"p": {"openai:m"}}, note: "for every agent"},
		{name: "a profile's images at a provider that reads them anyway",
			body: "profiles:\n  p: {models: [\"anthropic:c\"], images: true}\n", profiles: map[string][]string{"p": {"anthropic:c"}}},
		{name: "images with the environment's model", body: "images: true\n", note: "no models to give it to"},
		{name: "an embedder at no address",
			body: "models: [openai:m]\nembedder: {kind: ollama, url: \"ftp://gpu.lan\", model: e}\n",
			want: []providers.Entry{{Name: "openai", Models: []providers.Model{{ID: "m"}}}}, note: "ftp://gpu.lan is not one"},
		{name: "ollama-embed was somewhere else",
			body: "models: [ollama:q]\nproviders:\n  ollama-embed: {kind: ollama, base: \"http://old:1/v1\"}\nembedder: {kind: ollama, url: \"http://gpu.lan:11434\", model: e}\n",
			want: []providers.Entry{{Name: "ollama", Models: []providers.Model{{ID: "q"}}},
				{Name: "ollama-embed", Kind: "ollama", Base: "http://gpu.lan:11434/v1", Models: []providers.Model{{ID: "e", Caps: []string{"embed"}}}}}, note: "was at http://old:1/v1"},
		{name: "a role's embed_model at the main provider, which had none",
			body: "models: [openai:m]\nprofiles:\n  p: {models: [\"openai:mini\"], embed_model: x}\n",
			want: []providers.Entry{{Name: "openai", Models: []providers.Model{{ID: "m"}}}}, profiles: map[string][]string{"p": {"openai:mini"}}, note: "(none) was used"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, notes, err := migrated(t, tc.body, tc.env)
			if err != nil {
				t.Fatal(err)
			}
			if got := providers.From(w.GetValue("providers")); !reflect.DeepEqual(nilIfEmpty(got), tc.want) {
				t.Errorf("providers\n got %+v\nwant %+v", got, tc.want)
			}
			checkMoved(t, w, tc.profiles)
			if err := (&config{Providers: providers.From(w.GetValue("providers"))}).Providers.Check(); err != nil {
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
		if got := yamlval.Texts(w.GetValue("profiles." + name + ".models")); !reflect.DeepEqual(got, want) {
			t.Errorf("profile %s: %v, want %v", name, got, want)
		}
		if w.GetValue("profiles."+name+".images") != nil || w.GetValue("profiles."+name+".embed_model") != nil {
			t.Errorf("profile %s keeps images or embed_model", name)
		}
	}
}

func nilIfEmpty(list []providers.Entry) []providers.Entry {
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
	list := providers.From(w.GetValue("providers"))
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
	list := providers.From(w.GetValue("providers"))
	if len(list) == 0 || list[0].Name != "google" || list[0].Base != "" || list[0].Models[0].ID != "gemini-x" {
		t.Errorf("%q: %+v", body, list)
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

// fileMoved writes body as a file of mode, has it moved, and answers the
// file after it, what was said and the error.
func fileMoved(t *testing.T, body string, mode os.FileMode) (path, now, said string, err error) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "ringil.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	out := &strings.Builder{}
	err = newCLI(strings.NewReader(""), &strings.Builder{}, out).migrateConfig(path, runProvider{})
	b, rerr := os.ReadFile(path)
	if rerr != nil {
		t.Fatal(rerr)
	}
	return path, string(b), out.String(), err
}

// Settings that are gone are taken out and said, always in one order; the
// rest of the file stays, and the old one is kept beside it.
func TestGoneSettingsAreTakenOut(t *testing.T) {
	const body = "# mine\nsummarize: true\nagent:\n  title: T\n  description: D\n  default_model: 'openai:m'\nmax_turns: 3\n"
	inOrder := regexp.MustCompile(`(?s)agent\.description removed.*agent\.title removed.*summarize removed`)
	gone := regexp.MustCompile(`summarize|title|description`)
	stays := regexp.MustCompile(`(?s)# mine.*default_model.*max_turns: 3`)
	for range 5 {
		path, now, said, err := fileMoved(t, body, 0o600)
		if err != nil || gone.MatchString(now) || !stays.MatchString(now) || !inOrder.MatchString(said) {
			t.Fatalf("%v\n%s\nsaid %q", err, now, said)
		}
		baks, _ := filepath.Glob(path + ".bak-*")
		if len(baks) != 1 {
			t.Fatalf("%q", baks)
		}
		if old, _ := os.ReadFile(baks[0]); string(old) != body {
			t.Fatalf("kept %q", old)
		}
	}
}

// What is not there, or cannot be read as YAML, is left to the reading,
// which says what is wrong.
func TestGoneSettingsLeftAlone(t *testing.T) {
	c := newCLI(strings.NewReader(""), &strings.Builder{}, &strings.Builder{})
	if err := c.migrateConfig(filepath.Join(t.TempDir(), "none.yaml"), runProvider{}); err != nil {
		t.Error("no file:", err)
	}
	const broken = "summarize: [\n"
	if _, now, said, err := fileMoved(t, broken, 0o600); err != nil || now != broken || said != "" {
		t.Errorf("not YAML: %v, %q, said %q", err, now, said)
	}
}

// A file others can write is not changed, even to take out what is gone.
func TestSecurityGoneSettingsOfAFileOthersCanWrite(t *testing.T) {
	if os.PathSeparator == '\\' {
		t.Skip("no such mode bits on Windows")
	}
	if _, now, _, err := fileMoved(t, "summarize: true\n", 0o666); err == nil || !strings.Contains(err.Error(), "cannot read the configuration") || now != "summarize: true\n" {
		t.Errorf("%v, %q", err, now)
	}
}
