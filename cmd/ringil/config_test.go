// config_test.go: ringil.yaml
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/agilira/argus"
	"github.com/agilira/orpheus/pkg/orpheus"
	agent "github.com/agilira/ringil-agent-sdk"

	"github.com/agilira/ringil-agent-sdk/channel"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
	"github.com/agilira/ringil-agent-sdk/internal/eventually"
	"github.com/agilira/ringil-agent-sdk/memory/chroma"
	"github.com/agilira/ringil-agent-sdk/memory/mem0"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/provider/openai"
	"github.com/agilira/ringil-agent-sdk/secrets"
)

const fullConfig = `
models: [acme:file-model]
providers:
  acme: {base: "https://llm.acme.example/v1", key_env: ACME_KEY}
instructions: company.md
max_turns: 7
allow_domains: [pypi.org, "*.github.com"]
profiles:
  support:
    description: answers customers
    instructions: support.md
    tools: [read_file]
    memory: chat
mcp_servers:
  files:
    command: mcp-files
    args: [--root, /srv]
    env: {TOKEN: "${FILES_TOKEN}"}
agents:
  billing:
    url: https://billing.example
    headers: {X-Api-Key: "${BILLING_KEY}"}
serve:
  listen: 127.0.0.1:9000
  member_profile: support
  replies: text
  telegram:
    owners: ["1"]
    members: ["2", "3"]
`

// writeConfig writes ringil.yaml and the files it names in dir/ringil.
func writeConfig(t *testing.T, dir, body string) string {
	t.Helper()
	root := filepath.Join(dir, "ringil")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"company.md": "We are Acme.", "support.md": "Be kind."} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(root, "ringil.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// loaded runs fn after loading the configuration, as a command does.
func loaded(t *testing.T, c *cli, args []string, fn func(ctx *orpheus.Context) error) {
	t.Helper()
	probe(t, c, args, func(ctx *orpheus.Context) error {
		defer c.shutdown()
		if err := c.loadConfig(ctx); err != nil {
			return err
		}
		return fn(ctx)
	})
}

func TestConfigIsRead(t *testing.T) {
	h := newHarness(t, "")
	env(h, map[string]string{})
	writeConfig(t, h.dir, fullConfig)
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		f := h.c.conf()
		root := filepath.Join(h.dir, "ringil")
		switch {
		case f.Instructions != filepath.Join(root, "company.md") || f.Profiles["support"].Instructions != filepath.Join(root, "support.md"):
			t.Errorf("relative paths are not from the file's directory: %q %q", f.Instructions, f.Profiles["support"].Instructions)
		case f.MCPServers["files"].Env["TOKEN"] != "${FILES_TOKEN}" || f.Agents["billing"].Headers["X-Api-Key"] != "${BILLING_KEY}":
			t.Errorf("references must stay unexpanded: %+v %+v", f.MCPServers, f.Agents)
		case f.Serve.listen() != "127.0.0.1:9000" || f.Serve.replies() != "text" || len(f.Serve.Telegram.Members) != 2:
			t.Errorf("serve %+v", f.Serve)
		}
		checkSettings(t, h.c, ctx)
		return nil
	})
}

func checkSettings(t *testing.T, c *cli, ctx *orpheus.Context) {
	t.Helper()
	if c.flagString(ctx, "allow-domains") != "pypi.org,*.github.com" || c.flagInt(ctx, "max-turns") != 7 || keyEnvOf(c, ctx) != "ACME_KEY" {
		t.Errorf("settings %q %d %q", c.flagString(ctx, "allow-domains"), c.flagInt(ctx, "max-turns"), keyEnvOf(c, ctx))
	}
}

func TestServeDefaults(t *testing.T) {
	var s serveConfig
	if s.listen() != defaultListen || s.maxRuns() != defaultMaxRuns || s.maxPerHour() != defaultMaxPerHour ||
		s.language() != "en" || s.replies() != "voice" || s.newAfter() != "24h" {
		t.Errorf("defaults %+v", s)
	}
	none := -1
	if (serveConfig{MaxPerHour: &none}).maxPerHour() != -1 {
		t.Error("a negative max_per_hour (no bound) was not kept")
	}
	zero := 0
	if (serveConfig{MaxPerHour: &zero}).maxPerHour() != 0 {
		t.Error("max_per_hour: 0 was read as the default")
	}
}

// A flag wins over the file; the model in the environment too.
func TestFlagsAndEnvironmentWin(t *testing.T) {
	h := newHarness(t, "", fake.Reply("ok"))
	writeConfig(t, h.dir, fullConfig)
	if code := h.run("--no-tools", "run", "hi"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.config.Model != "m" { // RINGIL_MODEL, from the harness's environment
		t.Errorf("the environment did not win over the file: %q", h.config.Model)
	}
	h = newHarness(t, "", fake.Reply("ok"))
	h.c.getenv = func(k string) string {
		return map[string]string{"ACME_KEY": "k"}[k]
	}
	writeConfig(t, h.dir, fullConfig)
	if code := h.run("--no-tools", "run", "hi"); code != 0 || h.config.Model != "file-model" || h.config.BaseURL != "https://llm.acme.example/v1" || h.key(t) != "k" {
		t.Fatalf("the file's model: %d %q %s", code, h.config.Model, h.err)
	}
	h = newHarness(t, "", fake.Reply("ok"))
	writeConfig(t, h.dir, fullConfig)
	if code := h.run("--model", "flag-model", "--no-tools", "run", "hi"); code != 0 || h.config.Model != "flag-model" {
		t.Fatalf("the flag's model: %d %q", code, h.config.Model)
	}
}

func TestConfigRefused(t *testing.T) {
	for name, body := range map[string]string{
		"a typo":                       "modle: x\n",
		"a typo deep down":             "mcp_servers:\n  f: {comand: x}\n",
		"a profile named default":      "profiles:\n  default: {}\n",
		"a profile named Default":      "profiles:\n  Default: {}\n",
		"a title on two lines":         "profiles:\n  w: {title: \"a\\nb\"}\n",
		"the main agent's models":      "agent:\n  models: [openai:x]\n",
		"the main agent's tools":       "agent:\n  tools: []\n",
		"a bad profile":                "profiles:\n  w: {max_turns: -1}\n",
		"a chat profile with all":      "profiles:\n  w: {memory: chat}\nserve:\n  member_profile: w\n",
		"a chat profile not there":     "serve:\n  public_profile: nobody\n",
		"bad replies":                  "serve:\n  replies: shout\n",
		"webhooks without triggers":    "serve:\n  no_triggers: true\n  webhooks: 127.0.0.1:1\n",
		"a bad new_after":              "serve:\n  new_after: soon\n",
		"two documents":                "models: [openai:a]\n---\nmodels: [openai:b]\n",
		"the old JSON of the profiles": `{"profiles":{"w":{"system":"x"}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, "", fake.Reply("ok"))
			writeConfig(t, h.dir, body)
			if code := h.run("--no-tools", "run", "hi"); code == 0 {
				t.Errorf("accepted %q", body)
			}
		})
	}
}

func TestConfigFiles(t *testing.T) {
	h := newHarness(t, "", fake.Reply("ok"), fake.Reply("ok"))
	if code := h.run("--no-tools", "run", "hi"); code != 0 {
		t.Fatalf("no file is no configuration: %d %s", code, h.err)
	}
	h.c.settings = nil // one command per process: a new one reads again
	missing := filepath.Join(h.dir, "nowhere.yaml")
	if code := h.run("--config", missing, "--no-tools", "run", "hi"); code == 0 {
		t.Error("a missing --config was accepted")
	}
	other := filepath.Join(t.TempDir(), "acme.yaml")
	if err := os.WriteFile(other, []byte("models: [openai:acme-model]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.c.settings = nil
	h.c.getenv = func(k string) string { return map[string]string{"RINGIL_PROVIDER": "openai"}[k] }
	if code := h.run("--config", other, "--no-tools", "run", "hi"); code != 0 || h.config.Model != "acme-model" {
		t.Errorf("--config: %d %q %s", code, h.config.Model, h.err)
	}
	if runtime.GOOS == "windows" {
		return
	}
	if err := os.Chmod(other, 0o666); err != nil {
		t.Fatal(err)
	}
	h.c.settings = nil
	if code := h.run("--config", other, "--no-tools", "run", "hi"); code == 0 {
		t.Error("a configuration others can write was accepted")
	}
}

// An edit is applied to what starts next; one that fails a check is not,
// and the last good file stays.
func TestConfigReloads(t *testing.T) {
	h := newHarness(t, "")
	h.c.configEvery = 20 * time.Millisecond
	path := writeConfig(t, h.dir, "models: [openai:one]\nprofiles:\n  w: {models: [openai:a]}\n")
	loaded(t, h.c, nil, func(*orpheus.Context) error {
		rewrite := func(body string) {
			t.Helper()
			if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		rewrite("models: [openai:two]\nprofiles:\n  w: {models: [openai:b]}\n")
		waitFor(t, func() bool {
			return fileModel(h.c.conf()) == "two" && fileModel(&config{Providers: providersOf(h.c.conf().Profiles["w"].Models...)}) == "b"
		})

		for _, bad := range []string{"models: [openai:three]\nmodle: x\n", "models: [openai:three]\ninstructions: missing.md\n"} {
			rewrite(bad)
			waitFor(t, func() bool { return strings.Contains(h.c.errOutText(), "not applied") })
			if fileModel(h.c.conf()) != "two" {
				t.Fatalf("a refused edit was applied: %q", fileModel(h.c.conf()))
			}
			h.c.resetErrOut()
		}
		if runtime.GOOS != "windows" {
			rewrite("models: [openai:four]\n")
			waitFor(t, func() bool { return fileModel(h.c.conf()) == "four" })
			if err := os.Chmod(path, 0o666); err != nil {
				t.Fatal(err)
			}
			rewrite("models: [openai:five]\n")
			waitFor(t, func() bool { return strings.Contains(h.c.errOutText(), "not applied") })
			if fileModel(h.c.conf()) != "four" {
				t.Fatal("an edit to a file others can write was applied")
			}
		}
		return nil
	})
}

// A file changed less than half a tick ago may be half-written (a save
// empties it first): the watcher waits; one still, or dated ahead (a
// clock moved), is read.
func TestConfigWriting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ringil.yaml")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s := &settings{path: path, every: time.Hour}
	if !s.writing() {
		t.Error("a file just written was read")
	}
	for _, at := range []time.Time{time.Now().Add(-time.Hour), time.Now().Add(time.Hour)} {
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
		if s.writing() {
			t.Errorf("a file dated %v waits", at)
		}
	}
	if (&settings{every: time.Hour}).writing() {
		t.Error("no file waits")
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	eventually.True(t, "the condition", ok)
}

// A run of serve takes its profile from the file as it is now.
func TestServedRoleIsReadAtEachRun(t *testing.T) {
	h := newHarness(t, "")
	h.c.settings = &settings{}
	h.c.settings.current.Store(&config{Profiles: map[string]profile{"w": {Models: []string{"openai:a"}}}})
	if r, err := h.c.servedRole("w"); err != nil || fileModel(&config{Providers: providersOf(r.Models...)}) != "a" {
		t.Fatalf("%+v %v", r, err)
	}
	h.c.settings.current.Store(&config{Profiles: map[string]profile{"w": {Models: []string{"openai:b"}}}})
	if r, err := h.c.servedRole("w"); err != nil || fileModel(&config{Providers: providersOf(r.Models...)}) != "b" {
		t.Fatalf("the edit did not reach the run: %+v %v", r, err)
	}
	h.c.settings.current.Store(&config{})
	if _, err := h.c.servedRole("w"); err == nil {
		t.Fatal("a profile taken out of the file still ran")
	}
	if r, err := h.c.servedRole("default"); err != nil || r != nil {
		t.Fatalf("default: %+v %v", r, err)
	}
}

func TestWhatNeedsARestart(t *testing.T) {
	old := &config{Profiles: map[string]profile{"w": {}}, Serve: serveConfig{Listen: "a"}, Providers: providersOf("openai:a")}
	if got := restartFor(old, &config{Profiles: map[string]profile{"w": {Models: []string{"openai:x"}}}, Serve: serveConfig{Listen: "a"}, Providers: providersOf("openai:a")}); got != "" {
		t.Errorf("an edit applied at once was told to need a restart: %q", got)
	}
	people := &config{Profiles: map[string]profile{"w": {}}, Providers: providersOf("openai:a"), Serve: serveConfig{Listen: "a", MemberProfile: "w", Telegram: telegramConfig{Owners: []string{"1"}, Members: []string{"2"}}}}
	if got := restartFor(old, people); got != "" {
		t.Errorf("who the chats talk with was told to need a restart: %q", got)
	}
	got := restartFor(old, &config{Profiles: map[string]profile{"v": {}}, Serve: serveConfig{Listen: "b"}, MCPServers: map[string]mcpEntry{"f": {}}})
	for _, want := range []string{"mcp_servers", "serve"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q does not name %s", got, want)
		}
	}
	if strings.Contains(got, "profiles") { // serve takes a new list at once
		t.Errorf("the list of profiles was told to need a restart: %q", got)
	}
}

func TestTheConfigurationIsProtected(t *testing.T) {
	h := newHarness(t, "")
	writeConfig(t, h.dir, fullConfig)
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		got := strings.Join(h.c.protectedFiles(ctx), "\n")
		root := filepath.Join(h.dir, "ringil")
		for _, want := range []string{"ringil.yaml", "company.md", "support.md"} {
			if !strings.Contains(got, filepath.Join(root, want)) {
				t.Errorf("%s is not protected", want)
			}
		}
		return nil
	})
}

// Audit 20/11: relative paths of the file, from the file's directory.
func TestRelativePathsAreFromTheFile(t *testing.T) {
	f := (config{SessionsDir: "sess", Instructions: "/abs.md"}).from("/etc/ringil")
	if f.SessionsDir != filepath.Join("/etc/ringil", "sess") || f.Instructions != "/abs.md" {
		t.Errorf("%q %q", f.SessionsDir, f.Instructions)
	}
}

// Audit 20/11: what needs a restart is told against what serve started
// with: an edit taken back is no change.
func TestRestartIsToldAgainstTheStart(t *testing.T) {
	h := newHarness(t, "")
	h.c.configEvery = 20 * time.Millisecond
	path := writeConfig(t, h.dir, "serve:\n  listen: 127.0.0.1:1\n")
	loaded(t, h.c, nil, func(*orpheus.Context) error {
		write := func(body string) {
			if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		write("serve:\n  listen: 127.0.0.1:2\n")
		waitFor(t, func() bool { return strings.Contains(h.c.errOutText(), "next start") })
		h.c.resetErrOut()
		write("serve:\n  listen: 127.0.0.1:1\n")
		waitFor(t, func() bool { return strings.Contains(h.c.errOutText(), "applied") })
		if strings.Contains(h.c.errOutText(), "next start") {
			t.Error("an edit taken back was told to need a restart")
		}
		return nil
	})
}

// Audit 20/11: no_approvals reaches the chats at a reload; the flag wins.
func TestNoApprovalsFollowsTheFile(t *testing.T) {
	on := serveConfig{}.people(true)
	if !on.NoApprovals || (serveConfig{}).people(false).NoApprovals {
		t.Fatal("people does not carry no_approvals")
	}
	h := newHarness(t, "")
	writeConfig(t, h.dir, "no_approvals: true\n")
	loaded(t, h.c, nil, func(*orpheus.Context) error {
		if !h.c.settings.noApprovals(&config{NoApprovals: true}) || h.c.settings.noApprovals(&config{}) {
			t.Error("the file's no_approvals is not followed")
		}
		return nil
	})
	h = newHarness(t, "")
	writeConfig(t, h.dir, "no_approvals: true\n")
	loaded(t, h.c, []string{"--no-approvals=false"}, func(*orpheus.Context) error {
		if h.c.settings.noApprovals(&config{NoApprovals: true}) {
			t.Error("the flag did not win over the file")
		}
		return nil
	})
}

func TestBadMCPEntriesAreRefused(t *testing.T) {
	f := &config{MCPServers: map[string]mcpEntry{"x": {Type: "ws", URL: "https://x"}}}
	if err := f.Validate(); err == nil || !strings.Contains(err.Error(), "mcp_servers.x") {
		t.Errorf("%v", err)
	}
}

func (c *cli) errOutText() string {
	c.outMu.Lock()
	defer c.outMu.Unlock()
	return c.errOut.(*bytes.Buffer).String()
}

func (c *cli) resetErrOut() {
	c.outMu.Lock()
	defer c.outMu.Unlock()
	c.errOut.(*bytes.Buffer).Reset()
}

// The example in docs is the schema: it binds strictly and passes Validate.
func TestTheExampleIsValid(t *testing.T) {
	watched, err := argus.Setup("ringil").File(filepath.Join("docs", "ringil.example.yaml")).Start()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = watched.Close() }()
	b, err := argus.Bind[config](watched, argus.Strict())
	if err != nil {
		t.Fatal(err)
	}
	f := b.Value()
	if f.Profiles["support"].Tools == nil || f.MCPServers["crm"].OAuth == nil || len(f.Serve.Telegram.Owners) == 0 || f.Serve.Telegram.Owners[0] != "123456789" {
		t.Errorf("example %+v", f)
	}
}

// Instructions and skills are read with the file, as one revision: an
// edit to any of them is a new revision with its own digest, and a file
// named only by an edit is followed from then on.
func TestInstructionsAndSkillsAreOfTheRevision(t *testing.T) {
	h := newHarness(t, "")
	h.c.configEvery = 20 * time.Millisecond
	path := writeConfig(t, h.dir, fullConfig)
	root := filepath.Dir(path)
	write := func(p, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	loaded(t, h.c, nil, func(*orpheus.Context) error {
		f := h.c.conf()
		if f.texts[filepath.Join(root, "company.md")] != "We are Acme." || f.digest == "" {
			t.Fatalf("texts %v digest %q", f.texts, f.digest)
		}
		first := f.digest

		write(filepath.Join(root, "company.md"), "We are Acme, since 1990.")
		waitFor(t, func() bool { return h.c.conf().texts[filepath.Join(root, "company.md")] == "We are Acme, since 1990." })
		second := h.c.conf().digest
		if second == first {
			t.Error("an instructions edit kept the digest")
		}

		write(filepath.Join(root, "skills", "greet", "SKILL.md"), "---\nname: greet\ndescription: d\n---\nSay hi.\n")
		waitFor(t, func() bool { return h.c.conf().digest != second })

		write(filepath.Join(root, "sales.md"), "Sell.")
		write(path, fullConfig+"\n  # x\n")
		body := strings.Replace(fullConfig, "profiles:\n", "profiles:\n  sales:\n    instructions: sales.md\n", 1)
		write(path, body)
		waitFor(t, func() bool { return h.c.conf().texts[filepath.Join(root, "sales.md")] == "Sell." })
		write(filepath.Join(root, "sales.md"), "Sell more.")
		waitFor(t, func() bool { return h.c.conf().texts[filepath.Join(root, "sales.md")] == "Sell more." })
		return nil
	})
}

// Every revision goes to the audit file, by name and hash, never the
// text of the instructions.
func TestRevisionsAreAudited(t *testing.T) {
	h := newHarness(t, "")
	h.c.configEvery = 20 * time.Millisecond
	path := writeConfig(t, h.dir, fullConfig)
	audit := filepath.Join(filepath.Dir(path), "audit.db")
	loaded(t, h.c, nil, func(*orpheus.Context) error {
		if err := os.WriteFile(filepath.Join(filepath.Dir(path), "company.md"), []byte("A secret plan."), 0o600); err != nil {
			t.Fatal(err)
		}
		waitFor(t, func() bool {
			return strings.Contains(h.c.conf().texts[filepath.Join(filepath.Dir(path), "company.md")], "secret")
		})
		return nil
	})
	data := auditRecords(t, audit)
	if !strings.Contains(data, "company") {
		t.Fatalf("audit %q", data)
	}
	if strings.Contains(data, "secret plan") || strings.Contains(data, "We are Acme") {
		t.Error("the audit holds the instructions' text")
	}
}

// auditRecords are the records of the trail at path, its chain checked
// (22/11: SQLite, pure Go, by default).
func auditRecords(t *testing.T, path string) string {
	t.Helper()
	logger, err := argus.NewAuditLogger(argus.AuditConfig{Enabled: true, OutputFile: path, MinLevel: argus.AuditInfo})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = logger.Close() }()
	if err := logger.VerifyAuditChain(); err != nil {
		t.Fatalf("the chain: %v", err)
	}
	events, err := logger.Query(argus.AuditEventFilter{})
	if err != nil || len(events) == 0 {
		t.Fatalf("%d records %v", len(events), err)
	}
	data, _ := json.Marshal(events)
	return string(data)
}

func TestNoAudit(t *testing.T) {
	h := newHarness(t, "")
	path := writeConfig(t, h.dir, "no_audit: true\n")
	loaded(t, h.c, nil, func(*orpheus.Context) error { return nil })
	if _, err := os.Stat(filepath.Join(filepath.Dir(path), "audit.db")); err == nil {
		t.Error("an audit file with no_audit")
	}
}

// A run of serve reads one revision from start to end.
func TestARunIsPinnedToARevision(t *testing.T) {
	s := &settings{}
	s.current.Store(&config{Providers: providersOf("openai:a"), digest: "1"})
	p := s.pinned()
	s.current.Store(&config{Providers: providersOf("openai:b"), digest: "2"})
	if fileModel(p.get()) != "a" {
		t.Error("a pinned run saw the next revision")
	}
}

func TestPatternsAreNotInstructionsPaths(t *testing.T) {
	for _, f := range []*config{{Instructions: "a*.md"}, {Profiles: map[string]profile{"w": {Instructions: "x[1].md"}}}} {
		if err := f.Validate(); err == nil {
			t.Errorf("accepted %+v", f)
		}
	}
	if err := (&config{Providers: []providers.Entry{{Name: "anthropic", Models: []providers.Model{{ID: "t", Caps: []string{"speech"}}}}}}).Validate(); err == nil {
		t.Error("speech at a provider without audio models")
	}
}

// Audit 20/11 (revisions): a refusal whose reason goes away is applied
// without another edit: an instructions file named before it existed, a
// file made private again.
func TestARefusalIsRetried(t *testing.T) {
	h := newHarness(t, "")
	h.c.configEvery = 20 * time.Millisecond
	path := writeConfig(t, h.dir, "instructions: company.md\n")
	root := filepath.Dir(path)
	loaded(t, h.c, nil, func(*orpheus.Context) error {
		if err := os.WriteFile(path, []byte("instructions: later.md\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		waitFor(t, func() bool { return strings.Contains(h.c.errOutText(), "not applied") })
		if err := os.WriteFile(filepath.Join(root, "later.md"), []byte("Later."), 0o600); err != nil {
			t.Fatal(err)
		}
		waitFor(t, func() bool { return h.c.conf().texts[filepath.Join(root, "later.md")] == "Later." })
		if runtime.GOOS == "windows" {
			return nil
		}
		// open to others first, then written: written first, the watcher
		// could read "Shared." while still private, and rightly apply it
		// (seen on macOS CI, 11/12)
		later := filepath.Join(root, "later.md")
		if err := os.Chmod(later, 0o666); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(later, []byte("Shared."), 0o600); err != nil {
			t.Fatal(err)
		}
		waitFor(t, func() bool { return strings.Contains(h.c.errOutText(), "not writable by others") })
		if h.c.conf().texts[later] != "Later." {
			t.Fatal("instructions others can write were applied")
		}
		if err := os.Chmod(later, 0o600); err != nil {
			t.Fatal(err)
		}
		waitFor(t, func() bool { return h.c.conf().texts[later] == "Shared." })
		return nil
	})
}

// Audit 20/11 (revisions): --instructions is a path, not a pattern, and
// works without a user config directory.
func TestTheInstructionsFlag(t *testing.T) {
	dir := t.TempDir()
	odd := filepath.Join(dir, "x[1].md")
	if err := os.WriteFile(odd, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, "")
	app := h.c.app()
	app.AddCommand(orpheus.NewCommand("probe", "p").SetHandler(h.c.withConfig(func(*orpheus.Context) error { return nil })))
	if err := app.RunContext(t.Context(), []string{"--instructions", odd, "probe"}); err == nil {
		t.Error("a pattern was taken as the instructions' path")
	}

	plain := filepath.Join(dir, "i.md")
	if err := os.WriteFile(plain, []byte("Be brief."), 0o600); err != nil {
		t.Fatal(err)
	}
	h = newHarness(t, "")
	h.c.configDir = func() (string, error) { return "", os.ErrNotExist }
	loaded(t, h.c, []string{"--instructions", plain}, func(*orpheus.Context) error {
		if got, err := h.c.instructions(); err != nil || got != "Be brief." {
			t.Errorf("without a config directory: %q %v", got, err)
		}
		return nil
	})
}

func TestMemoryStoreChecked(t *testing.T) {
	for _, m := range []memoryStore{{Kind: "redis"}, {Kind: "chroma"}, {Kind: "chroma", URL: "http://x", Prefix: "-bad"}, {Kind: "mem0"}, {Raw: true}, {Kind: "chroma", URL: "http://x", Raw: true}} {
		if err := (&config{Memory: m}).Validate(); err == nil {
			t.Errorf("accepted %+v", m)
		}
	}
	if err := (&config{Memory: memoryStore{Kind: "chroma", URL: "http://127.0.0.1:8000", Prefix: "acme.it"}}).Validate(); err != nil {
		t.Errorf("a good store: %v", err)
	}
}

// Each memory in a collection of its own: the user's, and a chat's.
func TestChromaCollections(t *testing.T) {
	var names []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name     string         `json:"name"`
			Metadata map[string]any `json:"metadata"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		names = append(names, body.Name)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "00000000-0000-4000-8000-000000000001", "metadata": body.Metadata,
			"configuration_json": map[string]any{"hnsw": map[string]any{"space": "cosine"}}})
	}))
	defer srv.Close()
	h := newHarness(t, "")
	h.c.newEmbedder = func(cfg openai.Config) (agent.Embedder, error) { return fakeEmbedder{cfg.Model}, nil }
	writeConfig(t, h.dir, "embed_model: emb\nmemory_store:\n  kind: chroma\n  url: "+srv.URL+"\n  collection_prefix: acme\n")
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		if _, err := h.c.memory(ctx); err != nil {
			t.Fatal(err)
		}
		r := h.c.forRun()
		r.settings = h.c.settings
		r.role, r.runConversation = &profile{Memory: "chat"}, "telegram-42_3"
		if _, err := r.memory(ctx); err != nil {
			t.Fatal(err)
		}
		// on a project: its own beside the person's
		p := h.c.forRun()
		p.settings, p.project = h.c.settings, "p1"
		if _, err := p.placeMemory(ctx); err != nil {
			t.Fatal(err)
		}
		return nil
	})
	if strings.Join(names, " ") != "acme-user acme-chat-telegram-42 acme-user acme-project-p1" {
		t.Fatalf("collections %v", names)
	}
}

// Mem0 keeps each memory under a user_id of its own, and needs no
// embedder of ours.
func TestMem0Users(t *testing.T) {
	var users []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		users = append(users, r.URL.Query().Get("user_id"))
		_ = json.NewEncoder(w).Encode(map[string]any{"results": []any{}})
	}))
	defer srv.Close()
	h := newHarness(t, "")
	writeConfig(t, h.dir, "memory_store:\n  kind: mem0\n  url: "+srv.URL+"\n  collection_prefix: acme\n")
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		if _, err := h.c.memory(ctx); err != nil {
			t.Fatal(err)
		}
		r := h.c.forRun()
		r.settings = h.c.settings
		r.role, r.runConversation = &profile{Memory: "chat"}, "telegram-42_3"
		if _, err := r.memory(ctx); err != nil {
			t.Fatal(err)
		}
		return nil
	})
	if strings.Join(users, " ") != "acme-user acme-chat-telegram-42" {
		t.Fatalf("users %q", users)
	}
	long := ownMemory(strings.Repeat("p", 64), "chat", strings.Repeat("c", 64), mem0.ValidUser)
	if !mem0.ValidUser(long) { // the longest prefix and chat: hashed to fit
		t.Fatalf("%q", long)
	}
}

func TestChromaNeedsAnEmbedder(t *testing.T) {
	h := newHarness(t, "")
	writeConfig(t, h.dir, "memory_store:\n  kind: chroma\n  url: http://127.0.0.1:1\n")
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		if _, err := h.c.memory(ctx); err == nil || !strings.Contains(err.Error(), "caps: [embed]") {
			t.Errorf("chroma without an embedder: %v", err)
		}
		return nil
	})
}

type fakeEmbedder struct{ model string }

func (e fakeEmbedder) Model() string { return e.model }

func (e fakeEmbedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i := range out {
		out[i] = []float32{1, 0}
	}
	return out, nil
}

func TestOllamaEmbedder(t *testing.T) {
	for _, e := range []embedderConfig{{Dimensions: -1}} {
		if err := (&config{Embedder: e}).Validate(); err == nil {
			t.Errorf("accepted %+v", e)
		}
	}
	h := newHarness(t, "")
	writeConfig(t, h.dir, "embedder:\n  kind: ollama\n  model: qwen3-embedding:0.6b\n  document_prefix: \"doc: \"\n")
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		e, err := h.c.embedder(ctx)
		if err != nil || e == nil || e.Model() != "qwen3-embedding:0.6b#doc: " {
			t.Fatalf("%v %v", e, err)
		}
		return nil
	})
}

// Audit 20/11: a chat whose name Chroma would refuse still has a collection.
func TestChatCollectionNames(t *testing.T) {
	if got := ownMemory("acme", "chat", "telegram-42", chroma.ValidCollection); got != "acme-chat-telegram-42" {
		t.Errorf("%q", got)
	}
	for _, chat := range []string{"support-", "team_x_", "a..b"} {
		if got := ownMemory("acme", "chat", chat, chroma.ValidCollection); !chroma.ValidCollection(got) || !strings.HasPrefix(got, "acme-chat-") {
			t.Errorf("%s: %q", chat, got)
		}
	}
	if ownMemory("acme", "chat", "support-", chroma.ValidCollection) == ownMemory("acme", "chat", "support_", chroma.ValidCollection) {
		t.Error("two chats share a collection")
	}
}

func keyEnvOf(c *cli, ctx *orpheus.Context) string {
	res, _ := c.resolver(ctx)
	ep, _ := c.runEndpoint(ctx, res)
	return ep.KeyName
}

// Audit 27/11: a run pinned to a revision still records where its keys
// came from, once per change, in the audit of the settings it came from.
func TestAPinnedRunRecordsKeySources(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.db")
	logger, err := argus.NewAuditLogger(argus.AuditConfig{Enabled: true, OutputFile: path, MinLevel: argus.AuditInfo})
	if err != nil {
		t.Fatal(err)
	}
	s := &settings{audit: logger}
	s.current.Store(&config{})
	s.pinned().keySource("OPENAI_API_KEY", "store")
	s.pinned().pinned().keySource("OPENAI_API_KEY", "store")
	if err := logger.Close(); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(auditRecords(t, path), "ringil_key_source"); n != 1 {
		t.Fatalf("%d records of the key's source", n)
	}
}

type peopleSpy struct {
	refuse error
	set    int
}

func (p *peopleSpy) CheckPeople(channel.People) error { return p.refuse }
func (p *peopleSpy) SetPeople(channel.People) error   { p.set++; return p.refuse }

// Audit 27/11: when Slack refuses a revision's people, Telegram keeps its
// own: the revision is in force on every bridge or on none.
func TestPeopleAreTakenByAllOrNone(t *testing.T) {
	tg, sl := &peopleSpy{}, &peopleSpy{refuse: errors.New("no")}
	if err := takePeople([]peopleFor{{tg, channel.People{}}, {sl, channel.People{}}}); err == nil || tg.set != 0 || sl.set != 0 {
		t.Fatalf("err %v, telegram set %d, slack set %d", err, tg.set, sl.set)
	}
	sl.refuse = nil
	if err := takePeople([]peopleFor{{tg, channel.People{}}, {sl, channel.People{}}}); err != nil || tg.set != 1 || sl.set != 1 {
		t.Fatalf("err %v, telegram set %d, slack set %d", err, tg.set, sl.set)
	}
}

func TestAuditFilePathResolvedAndChecked(t *testing.T) {
	if got := (&config{AuditFile: "audit.db"}).from("/tmp/cfg").AuditFile; got != filepath.Join("/tmp/cfg", "audit.db") {
		t.Fatalf("AuditFile = %q", got)
	}
	if err := (&config{AuditFile: "../escape.db"}).Validate(); err == nil {
		t.Fatal("accepted unsafe audit_file path")
	}
}

func TestEndpointEmbedderReadsInputTypeFromResolver(t *testing.T) {
	h := newHarness(t, "")
	env(h, map[string]string{})
	h.c.settings = &settings{}
	h.c.settings.current.Store(&config{Providers: providersOf("openai:m")})
	var gotCfg openai.Config
	h.c.newEmbedder = func(cfg openai.Config) (agent.Embedder, error) {
		gotCfg = cfg
		return nil, nil
	}
	app := orpheus.New("ringil").AddCommand(orpheus.NewCommand("run", "r").SetHandler(func(ctx *orpheus.Context) error {
		ep, _ := h.c.conf().Providers.At("openai")
		_, err := h.c.endpointEmbedder(ctx, secrets.Map{"RINGIL_EMBED_INPUT_TYPE": "1"}, ep, "embed")
		return err
	}))
	if err := app.Run([]string{"run"}); err != nil {
		t.Fatal(err)
	}
	if !gotCfg.EmbedInputType {
		t.Fatal("EmbedInputType was not read from resolver")
	}
}

func TestExplicitConfigPathIsAbsolute(t *testing.T) {
	c := newCLI(strings.NewReader(""), nil, nil)
	var got string
	var explicit bool
	app := orpheus.New("ringil").AddGlobalFlag("config", "c", "", "cfg").
		AddCommand(orpheus.NewCommand("run", "r").SetHandler(func(ctx *orpheus.Context) error {
			got, explicit = c.configPath(ctx)
			return nil
		}))
	if err := app.Run([]string{"--config", "ringil.yaml", "run"}); err != nil {
		t.Fatal(err)
	}
	if !explicit || !filepath.IsAbs(got) {
		t.Fatalf("configPath = (%q, %v)", got, explicit)
	}
}

// Regression: restartFor detects changes to serve.replies and to fallback
// voice models, not only the primary one.
func TestRestartForRepliesAndFallbackVoice(t *testing.T) {
	base := &config{
		Providers: []providers.Entry{
			{Name: "openai", Models: []providers.Model{{ID: "tts-1", Caps: []string{"speech"}}, {ID: "tts-2", Caps: []string{"speech"}}}},
		},
		Serve: serveConfig{Replies: "voice"},
	}
	textReplies := *base
	textReplies.Serve.Replies = "text"
	if got := restartFor(base, &textReplies); got != "serve.replies" {
		t.Fatalf("expected exactly serve.replies in restartFor, got %q", got)
	}
	if got := restartFor(&config{Serve: serveConfig{Replies: ""}}, &config{Serve: serveConfig{Replies: "voice"}}); got != "" {
		t.Fatalf("expected no restart for default empty vs explicit voice replies, got %q", got)
	}

	altFallback := &config{
		Providers: []providers.Entry{
			{Name: "openai", Models: []providers.Model{{ID: "tts-1", Caps: []string{"speech"}}, {ID: "tts-hd", Caps: []string{"speech"}}}},
		},
		Serve: serveConfig{Replies: "voice"},
	}
	if got := restartFor(base, altFallback); !strings.Contains(got, "providers for the chats' voice") {
		t.Fatalf("expected voice provider change in restartFor for fallback model, got %q", got)
	}
}
