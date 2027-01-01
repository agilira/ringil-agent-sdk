// config.go: ringil.yaml, the one file that sets ringil up
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"cmp"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/agilira/argus"
	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus/pkg/orpheus"

	"github.com/agilira/ringil-agent-sdk/catalog"
	"github.com/agilira/ringil-agent-sdk/channel"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
)

// config is ringil.yaml. A setting given as a flag wins for that command;
// --provider and --model (RINGIL_PROVIDER, RINGIL_MODEL) put a model of
// their own first. The providers are one ordered list (internal/providers): for
// each capability the first that has it answers, the others in order when
// it does not. Keys are the global flags' names with _ for -. Secrets are
// never in it: key and ${NAME} name the variables that hold them. A file
// of an earlier form is moved to this one when it is read (migrate.go).
type config struct {
	Providers providers.List `argus:"providers"`
	// Order is the models' order across providers ("ollama:nomic-embed"):
	// for each capability the first that has it answers. Models it does
	// not name follow, by provider in order; none, the providers' order.
	Order []string `argus:"order"`
	// Search are the search providers, in order (search.go): the first
	// with a key searches, the others stand in.
	Search []string `argus:"search"`
	// SearchAlways are the search providers that search for every model,
	// those with a search of their own too (search.go).
	SearchAlways  []string `argus:"search_always"`
	Instructions  string   `argus:"instructions"`
	MaxTurns      int      `argus:"max_turns"`
	ContextWindow int      `argus:"context_window"`
	// ServiceModel (provider:model) does the work around the sessions, in
	// the background: chats' titles, and the projects' wiki and cards. It
	// is ours, as the embedding model: none, the chat's model titles it.
	ServiceModel string `argus:"service_model"`
	// OpeningModel (provider:model) gives the first answer of the app's
	// chats (opening.go); none, the chat's model.
	OpeningModel string `argus:"opening_model"`
	// MaxContext bounds the context a conversation grows to before it is
	// shortened, in tokens; zero means defaultMaxContext.
	MaxContext     int      `argus:"max_context"`
	AllowHTTP      bool     `argus:"allow_http"`
	AllowDomains   []string `argus:"allow_domains"`
	NoTools        bool     `argus:"no_tools"`
	NoMemory       bool     `argus:"no_memory"`
	NoApprovals    bool     `argus:"no_approvals"`
	AcceptEdits    bool     `argus:"accept_edits"`
	WorkflowCalls  int      `argus:"workflow_calls"`
	WorkflowTokens int      `argus:"workflow_tokens"`
	// MaxCost and WorkflowCost are US dollars: a prompt's, a workflow's.
	MaxCost float64 `argus:"max_cost"`
	// MonthlyLimit is what the month's model calls may cost, in US
	// dollars, before the person is asked whether to go on; 0 none.
	MonthlyLimit float64 `argus:"monthly_limit"`
	WorkflowCost float64 `argus:"workflow_cost"`
	// Prices add or replace models' prices (cost.go).
	Prices      map[string]priceEntry `argus:"prices"`
	SessionsDir string                `argus:"sessions_dir"`
	// EmbedInputType sends the input type to the embedding model
	// (RINGIL_EMBED_INPUT_TYPE=1 too).
	EmbedInputType bool              `argus:"embed_input_type"`
	Proxy          proxyConfig       `argus:"proxy"`
	Permissions    permissionsConfig `argus:"permissions"`
	Memory         memoryStore       `argus:"memory_store"`
	Secrets        secretsConfig     `argus:"secrets"`
	Embedder       embedderConfig    `argus:"embedder"`
	// AuditFile is where every revision of the configuration is recorded
	// (default <config>/ringil/audit.db, SQLite with a hash chain; a .jsonl
	// file is plain lines, without it); NoAudit records none.
	AuditFile string `argus:"audit_file"`
	NoAudit   bool   `argus:"no_audit"`

	// Of the revision, not of the file: the instructions' text by path,
	// and the revision's digest (file, instructions and skills).
	texts  map[string]string
	digest string

	// Agent is the main agent's own, Ringil's: the model its sessions
	// start with, its thinking and its instructions (the rest of its
	// settings are above); never a title nor a description (10/12).
	Agent      profile                `argus:"agent"`
	Profiles   map[string]profile     `argus:"profiles"`
	MCPServers map[string]mcpEntry    `argus:"mcp_servers"`
	Agents     map[string]remoteEntry `argus:"agents"`
	Serve      serveConfig            `argus:"serve"`
	// Scratchpads keeps the runs' scratchpads for an audit (scratchkeep.go).
	Scratchpads scratchConfig `argus:"scratchpads"`
	// Hooks are the user's commands at fixed points (apphooks.go).
	Hooks hooksConfig `argus:"hooks"`
}

// embedderConfig tunes the model that finds memories by meaning (the
// first with embed): asymmetric models want a prefix on the questions, or
// on both; some shorten their vectors. Only an Ollama server's own API
// takes them.
type embedderConfig struct {
	QueryPrefix    string `argus:"query_prefix"`
	DocumentPrefix string `argus:"document_prefix"`
	Dimensions     int    `argus:"dimensions"`
}

func (e embedderConfig) check() error {
	if e.Dimensions < 0 {
		return errors.New(clierr.Usage, "embedder.dimensions cannot be negative")
	}
	return nil
}

// memoryStore is where memories are kept: a SQLite database in the config
// directory (kind "" or sqlite), a Chroma server (kind chroma) or a Mem0
// server (kind mem0), each memory (the user's, a chat's) in a collection,
// or under a Mem0 user_id, of its own: <prefix>-user and
// <prefix>-chat-<chat>. Chroma needs a model that embeds (caps: [embed]);
// Mem0 makes its own vectors, and Raw keeps texts without its extraction.
// Headers go with every request, ${NAME} read from the secrets each time.
type memoryStore struct {
	// Dir is the folder of the memory (memorydir.go), an absolute path
	// chosen in the app; default memory in ringil's config directory.
	Dir      string            `argus:"dir"`
	Kind     string            `argus:"kind"`
	URL      string            `argus:"url"`
	Tenant   string            `argus:"tenant"`
	Database string            `argus:"database"`
	Prefix   string            `argus:"collection_prefix"`
	Headers  map[string]string `argus:"headers"`
	Raw      bool              `argus:"raw"`
}

var collectionPrefix = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

func (m memoryStore) prefix() string { return cmp.Or(m.Prefix, "ringil") }

func (m memoryStore) check() error {
	server, known := map[string]bool{"": false, "sqlite": false, "chroma": true, "mem0": true}[m.Kind]
	switch {
	case !known:
		return errors.New(clierr.Usage, "memory_store.kind is sqlite, chroma or mem0")
	case server && m.URL == "":
		return errors.New(clierr.Usage, "memory_store: "+m.Kind+" needs its url")
	case m.Raw && m.Kind != "mem0":
		return errors.New(clierr.Usage, "memory_store.raw is for mem0")
	case m.Prefix != "" && !collectionPrefix.MatchString(m.Prefix):
		return errors.New(clierr.Usage, "memory_store.collection_prefix is 1-64 letters, digits, . _ -, starting with a letter or digit")
	}
	return checkDirKey("memory_store.dir", m.Dir)
}

// checkDirKey: a folder set in the file is an absolute path through the
// gate ("" for the default).
func checkDirKey(key, dir string) error {
	if dir != "" && !filepath.IsAbs(dir) {
		return errors.New(clierr.Usage, key+" is an absolute path")
	}
	return gatePath(key, dir)
}

// serveConfig is what `ringil serve` does beside running agents.
type serveConfig struct {
	Listen        string         `argus:"listen"`
	MaxRuns       int            `argus:"max_runs"`
	A2A           bool           `argus:"a2a"`
	NoTriggers    bool           `argus:"no_triggers"`
	Webhooks      string         `argus:"webhooks"`
	Language      string         `argus:"language"`
	MemberProfile string         `argus:"member_profile"`
	PublicProfile string         `argus:"public_profile"`
	MaxPerHour    *int           `argus:"max_per_hour"`
	NewAfter      string         `argus:"new_after"`
	Replies       string         `argus:"replies"`
	Telegram      telegramConfig `argus:"telegram"`
	Slack         slackConfig    `argus:"slack"`
	// App is a folder holding a browser app's build (its index.html),
	// served at the address with the API; a relative path is from the
	// directory of ringil.yaml.
	App string `argus:"app"`
	// Container: serve runs in a container (also RINGIL_CONTAINER=1, as
	// the image sets): it listens on every interface of the container's
	// own network, by default 0.0.0.0:8765. Publish the port on the
	// host's loopback only: docker run -p 127.0.0.1:8765:8765.
	Container bool `argus:"container"`
	// Peers are the networks (CIDR) serve answers in a container besides
	// the loopback; default the container's gateway, which is the host.
	Peers []string `argus:"peers"`
}

// slackConfig is who the Slack app talks with, by member ID (U…); its
// tokens are SLACK_BOT_TOKEN (xoxb-) and SLACK_APP_TOKEN (xapp-).
type slackConfig struct {
	Owners  []string `argus:"owners"`
	Members []string `argus:"members"`
}

// telegramConfig is who the Telegram bot talks with; its token is
// RINGIL_TELEGRAM_TOKEN.
type telegramConfig struct {
	Owners       []string `argus:"owners"`
	Members      []string `argus:"members"`
	CompanyGroup string   `argus:"company_group"`
	MemberPhones []string `argus:"member_phones"`
}

// Defaults of serve, for what the file leaves out.
const (
	defaultListen     = "127.0.0.1:8765"
	containerListen   = "0.0.0.0:8765"
	defaultMaxRuns    = 4
	defaultMaxPerHour = 30
)

func (s serveConfig) listen() string {
	if s.Listen == "" {
		return defaultListen
	}
	return s.Listen
}

func (s serveConfig) maxRuns() int {
	if s.MaxRuns == 0 {
		return defaultMaxRuns
	}
	return s.MaxRuns
}

func (s serveConfig) maxPerHour() int {
	if s.MaxPerHour == nil {
		return defaultMaxPerHour
	}
	return *s.MaxPerHour
}

func (s serveConfig) language() string {
	if s.Language == "" {
		return "en"
	}
	return s.Language
}

func (s serveConfig) replies() string {
	if s.Replies == "" {
		return "voice"
	}
	return s.Replies
}

func (s serveConfig) newAfter() string {
	if s.NewAfter == "" {
		return "24h"
	}
	return s.NewAfter
}

// checkPaths refuses an instructions or audit path that would read as a pattern or escape.
func (f *config) checkPaths() error {
	if f.AuditFile != "" {
		if err := argus.ValidateSecurePath(f.AuditFile); err != nil {
			return errors.New(clierr.Usage, "audit_file is not a path ringil writes: "+f.AuditFile)
		}
	}
	for what, p := range map[string]string{"audit_file": f.AuditFile, "sessions_dir": f.SessionsDir, "serve.app": f.Serve.App} {
		if err := gatePath(what, p); err != nil {
			return err
		}
	}
	paths := []string{f.Instructions, f.Agent.Instructions}
	for _, name := range names(f.Profiles) {
		paths = append(paths, f.Profiles[name].Instructions)
	}
	for _, p := range paths {
		if err := checkInstructionsPath(p); err != nil {
			return err
		}
	}
	return nil
}

func checkInstructionsPath(p string) error {
	if strings.ContainsAny(p, "*?[") {
		return errors.New(clierr.Usage, "an instructions file's path cannot hold * ? or [: "+p)
	}
	if p != "" {
		if err := argus.ValidateSecurePath(p); err != nil {
			return errors.New(clierr.Usage, "an instructions file's path is not one ringil reads: "+p)
		}
	}
	return gatePath("an instructions file", p)
}

// shortDigest names the revision in a log line.
func (f *config) shortDigest() string {
	return f.digest[:min(12, len(f.digest))]
}

// people is who the chats talk with: changed while serve runs.
// noApprovals says whether the owners' runs in the chats ask nothing.
func (s serveConfig) people(noApprovals bool) channel.People {
	return channel.People{Owners: s.Telegram.Owners, Members: s.Telegram.Members, MemberProfile: s.MemberProfile,
		MemberPhones: s.Telegram.MemberPhones, PublicProfile: s.PublicProfile, MaxPerHour: s.maxPerHour(),
		NoApprovals: noApprovals}
}

// slackPeople is who the Slack app hears: its owners and members, and
// the profiles and limits shared with Telegram.
func (s serveConfig) slackPeople(noApprovals bool) channel.People {
	p := s.people(noApprovals)
	p.Owners, p.Members, p.MemberPhones = s.Slack.Owners, s.Slack.Members, nil
	return p
}

// fixed is what serve sets up once: all but people (and replies, checked separately).
func (s serveConfig) fixed() serveConfig {
	s.Telegram.Owners, s.Telegram.Members, s.Telegram.MemberPhones = nil, nil, nil
	s.Slack.Owners, s.Slack.Members = nil, nil
	s.MemberProfile, s.PublicProfile, s.MaxPerHour, s.Replies = "", "", nil, ""
	return s
}

// Validate is what a file must be to be applied at all: a reload that
// fails it is refused and the last good file stays.
func (f *config) Validate() error {
	checks := []func() error{f.Proxy.check, f.Permissions.check, f.Providers.Check, f.checkOrder, f.checkSearch, f.checkProfiles, f.checkPaths, f.Memory.check, f.Scratchpads.check, f.Embedder.check, f.checkMCP, f.Serve.check, f.Secrets.check, f.checkCosts, f.checkAllModels, f.Hooks.check}
	for _, check := range checks {
		if err := check(); err != nil {
			return err
		}
	}
	return nil
}

func (f *config) checkProfiles() error {
	if err := f.Agent.checkMain(); err != nil {
		return err
	}
	for _, name := range names(f.Profiles) {
		if err := f.Profiles[name].check(name); err != nil {
			return err
		}
	}
	for _, name := range []string{f.Serve.MemberProfile, f.Serve.PublicProfile} {
		if err := checkChatProfile(f.Profiles, name); err != nil {
			return err
		}
	}
	return nil
}

func (f *config) checkMCP() error {
	for _, name := range sortedKeys(f.MCPServers) {
		if err := f.MCPServers[name].check(name); err != nil {
			return errors.New(clierr.Usage, "mcp_servers."+name+": "+clierr.Said(err))
		}
	}
	return nil
}

func (s serveConfig) check() error {
	switch {
	case !slices.Contains([]string{"", "voice", "text"}, s.Replies):
		return errors.New(clierr.Usage, "serve.replies is voice or text")
	case !slices.Contains([]string{"", "en", "it"}, s.Language):
		return errors.New(clierr.Usage, "serve.language is en or it")
	case s.MaxRuns < 0:
		return errors.New(clierr.Usage, "serve.max_runs cannot be negative")
	case s.NoTriggers && s.Webhooks != "":
		return errors.New(clierr.Usage, "serve.webhooks sets off triggers: it does not go with serve.no_triggers")
	}
	_, err := newAfter(s.newAfter())
	return err
}

// from makes the file's relative paths absolute, from dir (the file's).
func (f config) from(dir string) *config {
	f.Instructions = fromDir(dir, f.Instructions)
	f.SessionsDir = fromDir(dir, f.SessionsDir)
	f.AuditFile = fromDir(dir, f.AuditFile)
	f.Serve.App = fromDir(dir, f.Serve.App)
	f.Agent = f.Agent.from(dir)
	profiles := make(map[string]profile, len(f.Profiles))
	for name, p := range f.Profiles {
		profiles[name] = p.from(dir)
	}
	f.Profiles = profiles
	return &f
}

// fromDir is path from dir, when relative.
func fromDir(dir, path string) string {
	if path == "" || rooted(path) {
		return path
	}
	return filepath.Join(dir, path)
}

// restartFor names what changed that serve set up once, at its start.
func restartFor(old, next *config) string {
	var changed []string
	if !reflect.DeepEqual(old.MCPServers, next.MCPServers) {
		changed = append(changed, "mcp_servers")
	}
	if !reflect.DeepEqual(old.Agents, next.Agents) {
		changed = append(changed, "agents")
	}
	if !reflect.DeepEqual(old.Serve.fixed(), next.Serve.fixed()) {
		changed = append(changed, "serve")
	}
	if old.AllowHTTP != next.AllowHTTP {
		changed = append(changed, "allow_http")
	}
	if old.Serve.replies() != next.Serve.replies() {
		changed = append(changed, "serve.replies")
	}
	if voiceOf(old) != voiceOf(next) {
		changed = append(changed, "providers for the chats' voice")
	}
	return strings.Join(changed, ", ")
}

// voiceOf is what the chats' voice is made of, set up at serve's start:
// all models that transcribe and all that speak (including fallbacks),
// where they are, with which key, and the voice.
func voiceOf(f *config) string {
	var parts []string
	for _, c := range []catalog.Capability{catalog.Transcribe, catalog.Speech} {
		list := f.withCap(catalog.Known{}, f.listed(), c)
		var models []string
		for _, m := range list {
			ep, _ := f.Providers.At(m.Provider)
			p, _ := f.Providers.Named(m.Provider)
			models = append(models, strings.Join([]string{m.String(), ep.Kind, ep.Base, ep.KeyName, p.Voice}, "|"))
		}
		parts = append(parts, strings.Join(models, ";"))
	}
	return strings.Join(parts, "\n")
}

// Global settings: the flag when given, else the file, else the flag's
// default.

func (c *cli) flagString(ctx *orpheus.Context, name string) string {
	if !ctx.GlobalFlagChanged(name) {
		if v := c.conf().stringOf(name); v != "" {
			return v
		}
	}
	return ctx.GetGlobalFlagString(name)
}

func (c *cli) flagBool(ctx *orpheus.Context, name string) bool {
	if ctx.GlobalFlagChanged(name) {
		return ctx.GetGlobalFlagBool(name)
	}
	return c.conf().boolOf(name) || ctx.GetGlobalFlagBool(name)
}

func (c *cli) flagInt(ctx *orpheus.Context, name string) int {
	if !ctx.GlobalFlagChanged(name) {
		if v := c.conf().intOf(name); v != 0 {
			return v
		}
	}
	return ctx.GetGlobalFlagInt(name)
}

func (f *config) stringOf(name string) string {
	switch name {
	case "instructions":
		return f.Instructions
	case "sessions-dir":
		return f.SessionsDir
	case "allow-domains":
		return strings.Join(f.AllowDomains, ",")
	}
	return ""
}

func (f *config) boolOf(name string) bool {
	return map[string]bool{
		"allow-http": f.AllowHTTP, "no-tools": f.NoTools,
		"no-memory": f.NoMemory, "no-approvals": f.NoApprovals, "accept-edits": f.AcceptEdits,
	}[name]
}

func (f *config) intOf(name string) int {
	return map[string]int{
		"max-turns": f.MaxTurns, "context-window": f.ContextWindow, "max-context": f.MaxContext,
		"workflow-calls": f.WorkflowCalls, "workflow-tokens": f.WorkflowTokens,
	}[name]
}

// protectedFiles are written by the file tools only with a yes:
// ringil.yaml wherever it is and every file of instructions, so that the
// agent does not rewrite its own rules unasked.
func (c *cli) protectedFiles(ctx *orpheus.Context) []string {
	f := c.conf()
	paths := []string{c.configName(), c.flagString(ctx, "instructions"), f.Agent.Instructions}
	for _, name := range names(f.Profiles) {
		paths = append(paths, f.Profiles[name].Instructions)
	}
	return slices.DeleteFunc(paths, func(p string) bool { return p == "" })
}

// withConfig loads ringil.yaml before a command runs.
func (c *cli) withConfig(run func(*orpheus.Context) error) func(*orpheus.Context) error {
	return func(ctx *orpheus.Context) error {
		if err := c.loadConfig(ctx); err != nil {
			return err
		}
		defer c.shutdown() // whatever the command: what it opened is closed, the audit flushed
		return run(ctx)
	}
}
