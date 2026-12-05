// permissions.go: ringil.yaml's permissions, on the SDK's Policy
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"net/http"
	"slices"
	"sync"

	"github.com/agilira/argus"
	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus/pkg/orpheus"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/channel"
	"github.com/agilira/ringil-agent-sdk/delegate"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// permissionsConfig is ringil.yaml's permissions, as coding agents write
// them: a mode, and rules that allow, ask or deny (deny wins, then ask,
// then allow; then the mode). --accept-edits and --no-approvals win over
// the mode for one command.
type permissionsConfig struct {
	// Mode is default, accept-edits, plan or bypass.
	Mode  string   `argus:"mode"`
	Allow []string `argus:"allow"`
	Ask   []string `argus:"ask"`
	Deny  []string `argus:"deny"`
	// ChatMode is the approvals a new chat of the app starts with, the
	// last the person chose: accept-edits (Auto, when empty) or default
	// (Manual). Each conversation keeps its own (agent.Labels.Mode).
	ChatMode string `argus:"chat_mode"`
}

var modes = map[string]agent.Mode{"": agent.ModeDefault, "default": agent.ModeDefault, "accept-edits": agent.ModeAcceptEdits,
	"plan": agent.ModePlan, "bypass": agent.ModeBypass}

// chatModes are those a chat may start with: Auto or Manual.
var chatModes = map[string]bool{"": true, string(agent.ModeAcceptEdits): true, string(agent.ModeDefault): true}

// chatMode is the approvals a new chat starts with: Auto unless the
// person last chose Manual.
func (c *cli) chatMode() agent.Mode {
	if m := c.conf().Permissions.ChatMode; m != "" {
		return agent.Mode(m)
	}
	return agent.ModeAcceptEdits
}

// chatModeIO is the chat mode's API answer. Host is the host's own mode
// (default or accept-edits, for conversations with no label of their
// own); Fixed is set when the person cannot choose (plan or bypass, from
// ringil.yaml or --no-approvals).
type chatModeIO struct {
	Mode  agent.Mode `json:"mode"`
	Host  agent.Mode `json:"host,omitzero"`
	Fixed agent.Mode `json:"fixed,omitzero"`
}

// The chat mode's API, mounted with the settings:
//
//	GET /v1/settings/chat_mode   {"mode","host"?,"fixed"?} a new chat's approvals: accept-edits (Auto) or default (Manual); a chat may also plan (its own label, never a new chat's); fixed: the host's plan or bypass, which the chats cannot change
//	PUT /v1/settings/chat_mode   {"mode"} keep it in ringil.yaml (permissions.chat_mode)
func (c *cli) mountChatMode(octx *orpheus.Context, srv interface {
	Mount(pattern string, h http.Handler)
}) {
	srv.Mount("GET /v1/settings/chat_mode", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		host := c.hostMode(octx)
		out := chatModeIO{Mode: c.chatMode()}
		if c.personChooses(host) {
			out.Host = host
		} else {
			out.Fixed = host
		}
		writeJSON(w, http.StatusOK, out)
	}))
	srv.Mount("PUT /v1/settings/chat_mode", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Mode agent.Mode `json:"mode"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		if in.Mode == "" || !chatModes[string(in.Mode)] {
			fail(w, http.StatusBadRequest, "SETTINGS_INPUT", "mode is accept-edits or default")
			return
		}
		c.change(w, func(f *config) *refusal { f.Permissions.ChatMode = string(in.Mode); return nil },
			func(ed *edit) { ed.set("permissions.chat_mode", string(in.Mode)) })
	}))
}

func (c *cli) hostMode(ctx *orpheus.Context) agent.Mode {
	switch {
	case c.flagBool(ctx, "no-approvals"):
		return agent.ModeBypass
	case c.flagBool(ctx, "accept-edits"):
		return agent.ModeAcceptEdits
	}
	return modes[c.conf().Permissions.Mode]
}

func (p permissionsConfig) check() error {
	if _, ok := modes[p.Mode]; !ok {
		return errors.New(ErrUsage, "permissions.mode is default, accept-edits, plan or bypass")
	}
	if !chatModes[p.ChatMode] {
		return errors.New(ErrUsage, "permissions.chat_mode is accept-edits or default")
	}
	_, err := p.rules()
	return err
}

// rules are the file's rules, read.
func (p permissionsConfig) rules() ([]agent.Rule, error) {
	var rules []agent.Rule
	for effect, texts := range map[agent.Effect][]string{agent.EffectAllow: p.Allow, agent.EffectAsk: p.Ask, agent.EffectDeny: p.Deny} {
		for _, text := range texts {
			r, err := agent.ParseRule(effect, text)
			if err != nil {
				return nil, errors.Wrap(err, ErrUsage, "permissions."+string(effect)+": "+err.Error())
			}
			rules = append(rules, r)
		}
	}
	return rules, nil
}

// mode is the run's: --no-approvals (outside the chats, whose owners
// decide), --accept-edits, else the file's.
func (c *cli) mode() agent.Mode {
	switch {
	case c.unasked():
		return agent.ModeBypass
	case c.acceptEdits:
		return agent.ModeAcceptEdits
	}
	return modes[c.conf().Permissions.Mode]
}

// policy is the Policy of one call: the file's rules, those the answers
// added for this asker (a worker's "always" is not the parent's), and in
// a conversation of serve's those its answers kept with it, and the mode
// the person chose for it (Auto or Manual in the app), read at each call
// so a change takes the next one.
func (c *cli) policy(ctx context.Context) *agent.Policy {
	rules, _ := c.conf().Permissions.rules() // checked when the file was read
	who := askerKey(ctx)
	rules = append(rules, c.learned.of(who)...)
	kept, chosen := c.conversationLabels(ctx, who)
	rules = append(rules, kept...)
	c.actedIn.saw(serve.ConversationOf(ctx), chosen)
	return &agent.Policy{Mode: c.modeWith(chosen), Rules: rules, Ask: c.askPerson,
		Remember: func(r agent.Rule, scope agent.Scope) error { return c.remember(ctx, who, r, scope) }}
}

// modeNow is the mode the run's next call is decided by: the host's, or
// the one the person chose for the conversation (Auto, Manual, Plan).
func (c *cli) modeNow(ctx context.Context) agent.Mode {
	_, chosen := c.conversationLabels(ctx, askerKey(ctx))
	return c.modeWith(chosen)
}

// modeWith is the run's mode with the conversation's chosen one ("" none).
func (c *cli) modeWith(chosen agent.Mode) agent.Mode {
	mode := c.mode()
	if chosen != "" && c.personChooses(mode) {
		mode = chosen
	}
	if c.inTrigger && (mode == agent.ModeBypass || mode == agent.ModeAcceptEdits) {
		mode = agent.ModeDefault // --no-approvals or --accept-edits never widens what an automation was allowed
	}
	return mode
}

// askerKey names who asks: the parent "", or a worker.
func askerKey(ctx context.Context) string {
	if info, ok := delegate.Current(ctx); ok {
		return info.Worker
	}
	return ""
}

// conversationLabels are what the conversation of serve's the run
// continues keeps for its approvals (its labels: they go with it,
// deleted, exported or imported): the rules the answers "yes, in this
// conversation" kept, and the mode the person chose ("" none).
func (c *cli) conversationLabels(ctx context.Context, who string) ([]agent.Rule, agent.Mode) {
	conv := serve.ConversationOf(ctx)
	if conv == "" || c.labels == nil || c.inTrigger { // an automation does only what it was allowed when it was made
		return nil, ""
	}
	l, err := c.labels.Labels(ctx, conv)
	if err != nil {
		return nil, "" // none read: the person is asked
	}
	var out []agent.Rule
	for _, t := range l.Allowed[who] {
		if r, err := agent.ParseRule(agent.EffectAllow, t); err == nil {
			out = append(out, r)
		}
	}
	if !agent.LabelMode(l.Mode) || ownedByChannel(conv) {
		// never bypass from a label; a channel's chat is its members' and
		// the public's: only its owner, there, approves
		return out, ""
	}
	return out, l.Mode
}

// ownedByChannel: conv is a chat of a channel's (Telegram, Slack).
func ownedByChannel(conv string) bool {
	for _, name := range chats {
		if channel.Owns(name, conv) {
			return true
		}
	}
	return false
}

// personChooses: the host's mode leaves the approvals to the person in
// the chat (Auto or Manual). Plan (reading only) and bypass (no
// approvals) are the host's own: a chat neither widens nor narrows them.
func (c *cli) personChooses(host agent.Mode) bool {
	return host == agent.ModeDefault || host == agent.ModeAcceptEdits
}

// maxLearned bounds the askers whose answers are kept in memory.
const maxLearned = 512

// learnedRules are the rules answers added in memory, by asker: the
// terminal's session; in serve, a run's own (forRun gives each its own:
// an "always" then lasts in ringil.yaml, where removing it revokes it).
type learnedRules struct {
	mu    sync.Mutex
	rules map[string][]agent.Rule
}

func (l *learnedRules) of(key string) []agent.Rule {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.rules[key])
}

func (l *learnedRules) add(key string, r agent.Rule) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.rules == nil {
		l.rules = map[string][]agent.Rule{}
	}
	if _, known := l.rules[key]; !known && len(l.rules) >= maxLearned {
		for k := range l.rules { // one forgotten asks again, nothing more
			delete(l.rules, k)
			break
		}
	}
	if !slices.ContainsFunc(l.rules[key], func(x agent.Rule) bool { return x.String() == r.String() }) {
		l.rules[key] = append(l.rules[key], r)
	}
}

// remember keeps an answer's rule: "yes, in this conversation" with the
// conversation of serve's; the terminal's session in memory; "always" in
// ringil.yaml's permissions.allow as well.
func (c *cli) remember(ctx context.Context, who string, r agent.Rule, scope agent.Scope) error {
	if conv := serve.ConversationOf(ctx); scope == agent.RememberSession && conv != "" && c.labels != nil {
		if err := c.keepInConversation(ctx, conv, who, r); err != nil {
			c.note("the answer could not be kept with the conversation: it held for this call only (" + describe(err) + ")")
		}
		return nil
	}
	c.learned.add(who, r)
	if scope != agent.RememberProject {
		return nil
	}
	if err := c.keepRule(r); err != nil {
		c.note(describe(err))
	}
	return nil
}

// keepInConversation adds r to the conversation's labels, for who.
func (c *cli) keepInConversation(ctx context.Context, conv, who string, r agent.Rule) error {
	return c.labels.Label(ctx, conv, func(l *agent.Labels) {
		if l.Allowed == nil {
			l.Allowed = map[string][]string{}
		}
		if !slices.Contains(l.Allowed[who], r.String()) && len(l.Allowed[who]) < agent.MaxAllowedRules {
			l.Allowed[who] = append(l.Allowed[who], r.String())
		}
	})
}

// keepRule adds r to ringil.yaml's permissions.allow, through argus's
// writer: the rest of the file stays as it is.
func (c *cli) keepRule(r agent.Rule) error {
	if c.settings == nil || c.settings.path == "" {
		return errors.New(ErrUsage, "no configuration file: the rule holds for this session only")
	}
	if err := c.writeRuleLocked(r); err != nil {
		return err
	}
	return c.settings.settle(settleWait)
}

func (c *cli) writeRuleLocked(r agent.Rule) error {
	defer c.lockKeep()()
	path := c.configName()
	w, err := argus.NewConfigWriter(path, argus.FormatYAML, nil)
	if err != nil {
		return errors.Wrap(err, ErrUsage, path+" cannot be edited: the rule holds for this session only ("+describe(err)+")")
	}
	allow := stringsOf(w.GetValue("permissions.allow"))
	if slices.Contains(allow, r.String()) {
		return nil
	}
	e := &edit{w: w}
	e.set("permissions.allow", append(allow, r.String()))
	if e.err != nil {
		return e.err
	}
	if err := keepBackup(path); err != nil {
		return err
	}
	return w.WriteConfig()
}
