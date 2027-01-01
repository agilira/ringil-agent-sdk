// security_test.go: fuzz and validation/hardening security tests for ringil.yaml
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/agilira/argus"
	"github.com/agilira/orpheus/pkg/orpheus"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/secrets"
)

func FuzzConfigYAML(f *testing.F) {
	seeds := []string{
		fullConfig,
		"models: [openai:test]\n",
		"modle: x\n",
		"mcp_servers:\n  f: {comand: x}\n",
		"models: [openai:a]\n---\nmodels: [openai:b]\n",
		"defaults: &d\n  models: [openai:x]\nprofiles:\n  w: *d\n",
		"profiles: null\n",
		`instructions: "*.md"` + "\n",
		"transcribe:\n  provider: anthropic\n",
		"proxy: {url: \"http://u:p@proxy:3128\"}\n",
		"proxy: {no_proxy: [x]}\n",
		"providers:\n  x: {base: \"https://u:p@h/v1\", key_env: \"A B\"}\n",
		"providers:\n  openai: {kind: anthropic}\nmodels: [openai:m]\n",
		"models: [x:m]\nprofiles:\n  w: {models: [y:m], embed_model: e}\n",
		"serve:\n  max_runs: -1\n",
		"serve:\n  replies: shout\n",
		"serve:\n  language: fr\n",
		"serve:\n  no_triggers: true\n  webhooks: 127.0.0.1:1\n",
		"serve:\n  new_after: soon\n",
		"profiles:\n  default: {}\n",
		"mcp_servers:\n  f: {command: x, url: https://example.com}\n",
		"\x00\xff\xfe",
	}
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	base := f.TempDir()
	var seq atomic.Uint64
	var dirs sync.Pool
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) > 8192 {
			return
		}
		_, _ = argus.ParseConfig(raw, argus.FormatYAML)
		dir := borrowFuzzDir(&dirs, base, &seq)
		defer dirs.Put(dir)
		fuzzBindConfig(t, *dir, raw)
	})
}

func borrowFuzzDir(pool *sync.Pool, base string, seq *atomic.Uint64) *string {
	if v := pool.Get(); v != nil {
		return v.(*string)
	}
	dir := filepath.Join(base, strconv.FormatUint(seq.Add(1), 10))
	_ = os.MkdirAll(dir, 0o700)
	return &dir
}

func fuzzBindConfig(t *testing.T, dir string, raw []byte) {
	t.Helper()
	path := filepath.Join(dir, "ringil.yaml")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return
	}
	watched, err := argus.Setup("ringil").File(path).MaxStaleness(time.Hour).Start()
	if err != nil {
		return
	}
	defer func() { _ = watched.Close() }()
	bound, err := argus.Bind[config](watched, argus.Strict())
	if err != nil {
		return
	}
	cfg := bound.Value()
	resolved := cfg.from(dir)
	_ = resolved.shortDigest()
	_ = resolved.Serve.people(false)
	_ = restartFor(resolved, resolved)
	checkAcceptedConfig(t, cfg)
}

func checkAcceptedConfig(t *testing.T, cfg *config) {
	t.Helper()
	if strings.ContainsAny(cfg.Instructions, "*?[") {
		t.Fatalf("glob instructions accepted: %q", cfg.Instructions)
	}
	checkAcceptedProfiles(t, cfg)
	checkAcceptedServe(t, cfg)
	for _, p := range cfg.Providers {
		if providers.CheckEntry(p) != nil {
			t.Fatalf("bad provider %q accepted: %+v", p.Name, p)
		}
	}
	for name, m := range cfg.MCPServers {
		if m.check(name) != nil {
			t.Fatalf("bad mcp_server %q accepted: %+v", name, m)
		}
	}
}

func checkAcceptedProfiles(t *testing.T, cfg *config) {
	t.Helper()
	for name, p := range cfg.Profiles {
		if name == "default" || p.MaxTurns < 0 || strings.ContainsAny(p.Instructions, "*?[") {
			t.Fatalf("bad profile %q accepted: %+v", name, p)
		}
		if p.Memory != "" && p.Memory != "chat" && p.Memory != "off" {
			t.Fatalf("bad profile memory %q accepted in %q", p.Memory, name)
		}
	}
}

func checkAcceptedServe(t *testing.T, cfg *config) {
	t.Helper()
	s := cfg.Serve
	if s.MaxRuns < 0 || (s.NoTriggers && s.Webhooks != "") {
		t.Fatalf("bad serve config accepted: %+v", s)
	}
	if !slices.Contains([]string{"", "voice", "text"}, s.Replies) || !slices.Contains([]string{"", "en", "it"}, s.Language) {
		t.Fatalf("bad serve replies/lang accepted: %+v", s)
	}
	checkChatRoles(t, cfg.Profiles, s.MemberProfile, s.PublicProfile)
}

func checkChatRoles(t *testing.T, profiles map[string]profile, names ...string) {
	t.Helper()
	for _, roleName := range names {
		if roleName == "" {
			continue
		}
		p, ok := profiles[roleName]
		if !ok || p.Tools == nil || (p.Memory != "chat" && p.Memory != "off") {
			t.Fatalf("bad chat profile %q accepted: %+v", roleName, p)
		}
	}
}

func TestSecurityConfigValidationBoundaries(t *testing.T) {
	badConfigs := map[string]config{
		"globGlobal":    {Instructions: "*.md"},
		"qmarkGlobal":   {Instructions: "a?b.md"},
		"bracketGlobal": {Instructions: "[a].md"},
		"globProfile":   {Profiles: map[string]profile{"w": {Instructions: "*.md"}}},
		"speechChatGPT": {Providers: []providers.Entry{{Name: "chatgpt", Models: []providers.Model{{ID: "t", Caps: []string{"speech"}}}}}},
		"badCap":        {Providers: []providers.Entry{{Name: "openai", Models: []providers.Model{{ID: "m", Caps: []string{"telepathy"}}}}}},
		"badModelID":    {Providers: []providers.Entry{{Name: "openai", Models: []providers.Model{{ID: "a\nb"}}}}},
		"twice":         {Providers: []providers.Entry{{Name: "openai"}, {Name: "openai"}}},
		"badProvKey":    {Providers: []providers.Entry{{Name: "w", Base: "https://a.test", Key: "A B"}}},
		"provNoBase":    {Providers: []providers.Entry{{Name: "w", Key: "MY_KEY"}}},
		"provBadName":   {Providers: []providers.Entry{{Name: "W x", Base: "https://a.test"}}},
		"provBadKind":   {Providers: []providers.Entry{{Name: "w", Kind: "grpc", Base: "https://a.test"}}},
		"provRekind":    {Providers: []providers.Entry{{Name: "openai", Kind: providers.Anthropic}}},
		"provCreds":     {Providers: []providers.Entry{{Name: "w", Base: "https://u:p@a.test"}}},
		"provScheme":    {Providers: []providers.Entry{{Name: "w", Base: "file:///etc"}}},
		"chatgptKey":    {Providers: []providers.Entry{{Name: "chatgpt", Key: "K"}}},
		"roleUnknown":   {Profiles: map[string]profile{"w": {Models: []string{"nowhere:m"}}}},
		"embedClaude":   {Providers: []providers.Entry{{Name: "anthropic", Models: []providers.Model{{ID: "e", Caps: []string{"embed"}}}}}},
		"mcpBadType":    {MCPServers: map[string]mcpEntry{"m": {Type: "grpc", Command: "x"}}},
		"mcpCmdAndURL":  {MCPServers: map[string]mcpEntry{"m": {Command: "x", URL: "https://x.test"}}},
	}
	for name, cfg := range badConfigs {
		if err := cfg.Validate(); err == nil {
			t.Errorf("%s: Validate accepted invalid config", name)
		}
	}
	for _, d := range []string{"", "abc", strings.Repeat("a", 64)} {
		if got := (&config{digest: d}).shortDigest(); len(got) > 12 || got != d[:min(12, len(d))] {
			t.Errorf("shortDigest(%q) = %q", d, got)
		}
	}
	checkProtectedFilesList(t)
}

func checkProtectedFilesList(t *testing.T) {
	t.Helper()
	h := newHarness(t, "")
	writeConfig(t, h.dir, fullConfig)
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		got := h.c.protectedFiles(ctx)
		root := filepath.Join(h.dir, "ringil")
		for _, want := range []string{
			filepath.Join(root, "ringil.yaml"),
			filepath.Join(root, "company.md"),
			filepath.Join(root, "support.md"),
		} {
			if !slices.Contains(got, want) {
				t.Errorf("protectedFiles missing %q in %v", want, got)
			}
		}
		return nil
	})
}

func TestSecurityInstructionsFileHardening(t *testing.T) {
	for name, content := range map[string][]byte{
		"oversized":   []byte(strings.Repeat("a", agent.MaxInstructions+1)),
		"invalidUTF8": []byte("ok\xff"),
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, "", fake.Reply("ok"))
			writeConfig(t, h.dir, fullConfig)
			inst := filepath.Join(h.dir, "ringil", "company.md")
			if err := os.WriteFile(inst, content, 0o600); err != nil {
				t.Fatal(err)
			}
			if code := h.run("--no-tools", "run", "hi"); code == 0 {
				t.Errorf("%s instructions file accepted", name)
			}
		})
	}
	checkInstructionsPermsNonWindows(t)
}

func checkInstructionsPermsNonWindows(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		return
	}
	h := newHarness(t, "", fake.Reply("ok"))
	writeConfig(t, h.dir, fullConfig)
	inst := filepath.Join(h.dir, "ringil", "company.md")
	if err := os.Chmod(inst, 0o666); err != nil {
		t.Fatal(err)
	}
	if code := h.run("--no-tools", "run", "hi"); code == 0 {
		t.Error("world-writable instructions file accepted")
	}

	h2 := newHarness(t, "", fake.Reply("ok"))
	writeConfig(t, h2.dir, fullConfig)
	inst2 := filepath.Join(h2.dir, "ringil", "company.md")
	target := filepath.Join(t.TempDir(), "real.md")
	if err := os.WriteFile(target, []byte("real"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(inst2); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, inst2); err != nil {
		t.Fatal(err)
	}
	if code := h2.run("--no-tools", "run", "hi"); code == 0 {
		t.Error("symlink instructions file accepted")
	}
}

// Any address the setup accepts names a provider ringil.yaml takes, with a
// key name the stores take.
func FuzzServerName(f *testing.F) {
	for _, s := range []string{"https://vllm.lan:8000/v1", "http://10.0.0.5/v1", "http://[::1]:8000/v1", "https://" + strings.Repeat("a.", 60) + "x/v1", "https://-/v1"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, base string) {
		if u, err := url.Parse(base); err != nil || u.Host == "" {
			return
		}
		name := serverName(base)
		if !providers.ValidName(name) || secrets.ValidateName(keyNameOf(name)) != nil {
			t.Fatalf("%q: name %q, key %q", base, name, keyNameOf(name))
		}
		if _, isNative := providers.Native(name); isNative {
			t.Fatalf("%q named as the native %s", base, name)
		}
	})
}

// A title the check accepts is one line of at most maxTitle characters,
// valid UTF-8, without spaces at the ends: what the app and the chat show.
func FuzzCheckTitle(f *testing.F) {
	for _, s := range []string{"", "Assistente Vendite", "a\nb", " x", "x y", "\x00", "\xff", strings.Repeat("è", maxTitle+1)} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, title string) {
		if checkTitle(title) != "" {
			return
		}
		if !utf8.ValidString(title) || utf8.RuneCountInString(title) > maxTitle || strings.ContainsAny(title, "\r\n\t\x00\u2028\u2029\u202e\u200b") ||
			title != strings.TrimSpace(title) {
			t.Fatalf("accepted %q", title)
		}
	})
}

// FuzzMigrate: whatever a file of the earlier form holds, moving it never
// panics, and when it moves no setting of that form is left.
func FuzzMigrate(f *testing.F) {
	for _, s := range []string{
		"models: [a:b, a:c, d:e]\nimages: true\nembed_model: x\n",
		"providers: {w: {base: 1, key_env: [2]}}\nmodels: [w:m]\n",
		"embedder: {kind: ollama, url: 7}\ntranscribe: {model: [x]}\n",
		"profiles: {p: {models: [\"o:l\"], images: true, embed_model: {a: 1}}}\nmodels: 3\n",
		"providers: [1, {name: 2}]\nspeech: {model: t, voice: v}\n",
	} {
		f.Add(s)
	}
	dir := f.TempDir()
	f.Fuzz(func(t *testing.T, body string) {
		path := filepath.Join(dir, "ringil.yaml")
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		w, err := argus.NewConfigWriter(path, argus.FormatYAML, nil)
		if err != nil {
			return
		}
		if _, err := migrateFile(w, runProvider{name: "env", fromEnv: true}); err != nil || !w.HasChanges() {
			return
		}
		for _, k := range oldKeys {
			if w.GetValue(k) != nil {
				t.Fatalf("%s left in %q", k, body)
			}
		}
	})
}

// The keys' register, whatever its file holds, is a bounded map of known
// states, and a note on it never panics (03/12).
func FuzzKeyMarks(f *testing.F) {
	for _, s := range []string{`null`, `{}`, `{"a":{"state":"ok","at":1}}`, `{"a":{"state":"maybe"}}`, `[]`, `{"a":null}`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		seen := readMarks(b)
		if seen == nil || len(seen) > maxKeyChecks {
			t.Fatalf("%v", seen)
		}
		for _, m := range seen {
			if m.State != keyGood && m.State != keyBad {
				t.Fatalf("%+v", m)
			}
		}
		k := &keyChecks{seen: seen, loaded: true}
		k.note(func() string { return "" }, "K", "key", keyGood)
	})
}

// A file's path given to a project is accepted only when saving it stays
// in the project's folder; a folder's name made of a project's name is
// always one name, never a path.
func FuzzProjectFilePath(f *testing.F) {
	for _, s := range []string{"a.png", "shots/a.png", "../x", "a/../../x", `a\b`, "CON", "x.", "/abs", "a//b", "ä/ü.jpg", "nul.txt"} {
		f.Add(s)
	}
	folder := f.TempDir()
	f.Fuzz(func(t *testing.T, rel string) {
		if name := folderName(rel); name == "" || strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
			t.Fatalf("folderName(%q) = %q", rel, name)
		}
		if !validUploadPath(rel) {
			return
		}
		full := filepath.Join(folder, filepath.FromSlash(rel))
		if r, err := filepath.Rel(folder, full); err != nil || !filepath.IsLocal(r) {
			t.Fatalf("validUploadPath(%q) leads out to %q", rel, full)
		}
	})
}
