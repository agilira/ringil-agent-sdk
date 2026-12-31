// installed.go: what the person installs from a chat of the app
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"slices"
	"sync"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/mcp"
	"github.com/agilira/ringil-agent-sdk/secrets"
	"github.com/agilira/ringil-agent-sdk/skills"
)

// The tools that install what others made.
const (
	installSkillTool = "install_skill"
	addServerTool    = "add_mcp_server"
)

// installs: under serve, call installs something. When it is
// not what the person asked for (yesTo), it is theirs to decide each time,
// whatever the chat's rules: the idea may be a page's or a mail's. One
// question says what it is and what it may do.
func (c *cli) installs(call agent.ToolCall) bool {
	return c.server != nil && (call.Name == installSkillTool || call.Name == addServerTool)
}

// installed is what call installs, as the tool will read it.
func (c *cli) installed(call agent.ToolCall) (any, error) {
	if call.Name == installSkillTool {
		link, err := skills.InstallLink(call.Input, skills.GitHub{})
		return map[string]string{"link": link}, err
	}
	e, err := mcp.EntryOf(call.Input)
	if _, taken := c.conf().MCPServers[e.Name]; err == nil && (taken || c.added.has(e.Name)) {
		err = agent.ToolError(errMCPExists, "A server named "+e.Name+" is already configured: pick another name.")
	}
	return e, err
}

// confirmInstall asks the person, once; not about a call that would fail,
// which the model corrects by itself.
func (c *cli) confirmInstall(ctx context.Context, p *agent.Policy, call agent.ToolCall, spec agent.ToolSpec) (agent.Decision, error) {
	what, err := c.installed(call)
	if err != nil {
		return agent.Deny("Not asked, the call is not right: " + describe(err)), nil
	}
	askedByRule := p.AskedByRule(call, spec) // on the original call and real spec
	if call.Input, err = json.Marshal(what); err != nil {
		return agent.Decision{}, err
	}
	ask := c.yesTo
	if askedByRule {
		ask = c.putTo // their own rule: asked, whoever's the idea
	}
	ok, err := ask(ctx, call)
	if err != nil || ok {
		return agent.Decision{Allow: ok}, err
	}
	return agent.Deny("The user chose not to install it."), nil
}

type addedServer struct {
	entry mcpEntry
	tools []agent.Tool
	stop  func() error
}

// addedServers are the MCP servers added while serve runs: every run has
// their tools, and they stop with serve.
type addedServers struct {
	mu      sync.Mutex
	servers map[string]addedServer
	order   []string
	pending map[string]bool
	closed  bool
}

func (a *addedServers) has(name string) bool {
	if a == nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, ok := a.servers[name]; ok {
		return true
	}
	return a.pending[name]
}

// reserve marks name as being installed so two concurrent runs cannot start
// the same server or OAuth flow. It returns false if serve is closing or
// name is already present or pending.
func (a *addedServers) reserve(name string) (release func(), ok bool, closed bool) {
	if a == nil {
		return func() {}, false, true
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return func() {}, false, true
	}
	if _, exists := a.servers[name]; exists || a.pending[name] {
		return func() {}, false, false
	}
	if a.pending == nil {
		a.pending = map[string]bool{}
	}
	a.pending[name] = true
	var once sync.Once
	release = func() {
		once.Do(func() {
			a.mu.Lock()
			delete(a.pending, name)
			a.mu.Unlock()
		})
	}
	return release, true, false
}

// keep reports false when serve is ending: the caller stops the server.
func (a *addedServers) keep(name string, e mcpEntry, tools []agent.Tool, stop func() error) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return false
	}
	if a.servers == nil {
		a.servers = map[string]addedServer{}
	}
	if _, exists := a.servers[name]; !exists {
		a.order = append(a.order, name)
	}
	a.servers[name] = addedServer{entry: e, tools: slices.Clone(tools), stop: stop}
	delete(a.pending, name)
	return true
}

// drop removes a previously added server and stops it.
func (a *addedServers) drop(name string) error {
	if a == nil {
		return nil
	}
	a.mu.Lock()
	s, ok := a.servers[name]
	if ok {
		delete(a.servers, name)
		a.order = slices.DeleteFunc(a.order, func(n string) bool { return n == name })
	}
	a.mu.Unlock()
	if !ok || s.stop == nil {
		return nil
	}
	return s.stop()
}

func (a *addedServers) all() []agent.Tool {
	if a == nil {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []agent.Tool
	for _, name := range a.order {
		out = append(out, a.servers[name].tools...)
	}
	return out
}

// startedWith is f, as serve started, with the servers added since: they
// need no restart.
func (a *addedServers) startedWith(f *config) *config {
	if a == nil {
		return f
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.servers) == 0 {
		return f
	}
	next := *f
	next.MCPServers = make(map[string]mcpEntry, len(f.MCPServers)+len(a.servers))
	for name, e := range f.MCPServers {
		next.MCPServers[name] = e
	}
	for name, s := range a.servers {
		next.MCPServers[name] = s.entry
	}
	return &next
}

func (a *addedServers) close() error {
	a.mu.Lock()
	servers := make([]addedServer, 0, len(a.order))
	for _, name := range a.order {
		servers = append(servers, a.servers[name])
	}
	a.servers, a.order, a.pending, a.closed = nil, nil, nil, true
	a.mu.Unlock()
	var errs []error
	for _, s := range servers {
		if s.stop != nil {
			errs = append(errs, s.stop())
		}
	}
	return stderrors.Join(errs...)
}

// installServer starts the server and, once it answers, saves it: one that
// does not start leaves nothing behind. This run and the next ones have
// its tools.
func (c *cli) installServer(ctx context.Context, name string, e mcpEntry, res secrets.Resolver) (mcp.Added, error) {
	release, ok, closed := c.added.reserve(name)
	if !ok {
		if closed {
			return mcp.Added{}, errors.New(clierr.Usage, "the server is stopping")
		}
		return mcp.Added{}, agent.ToolError(errMCPExists, "A server named "+name+" is already configured: pick another name.")
	}
	defer release()
	if err := c.canSaveServer(name, e); err != nil {
		return mcp.Added{}, err
	}
	client, stopOAuth, err := c.startServer(ctx, name, e, res)
	if err != nil {
		return mcp.Added{}, agent.ToolError(mcp.ErrConnect, "The server did not start, and was not added: check its command or URL with the user. ("+describe(err)+")")
	}
	stop := func() error { return closeMCPClient(client, stopOAuth) }
	if err := c.saveServer(name, e); err != nil {
		return mcp.Added{}, stderrors.Join(err, stop())
	}
	tools := client.Tools()
	if !c.added.keep(name, e, tools, stop) {
		return mcp.Added{NextSession: true}, stop()
	}
	added := mcp.Added{Tools: toolNames(tools), NextSession: c.live == nil}
	if c.live != nil && c.live.Add(tools...) != nil {
		return added, errors.New(errMCPNextSession, "a tool's name is taken").
			WithUserMessage("The server is added, but a tool name clashes with one in use here: it comes in the next chat.")
	}
	return added, nil
}
