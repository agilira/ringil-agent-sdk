// profiles.go: roles with their own model, endpoint and prompt
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus/pkg/orpheus"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/channel"
)

// profile is a role: what it overrides of the command line's settings.
// Empty fields keep the flag or environment value.
type profile struct {
	// Title is the agent's name as people read it, free text; the key in
	// ringil.yaml stays the name requests choose it by.
	Title       string `argus:"title"`
	Description string `argus:"description"`
	// Models are the role's own, provider:model in order (models.go):
	// none, Automatic (the providers section); some, those and no other,
	// for every capability (its memories and voice too: they never go to
	// another provider). What each can do is the providers section's.
	Models []string `argus:"models"`
	// Model (default_model: model is an earlier form's, migrate.go) is the
	// one a chat with the role starts with (provider:model),
	// first of its models; "" the first. A chat that chose another keeps
	// it (models.go chosenFirst).
	Model string `argus:"default_model"`
	// Instructions is a file of the role's own instructions, added to
	// the prompt after the base and after --instructions; a relative
	// path is from the directory of ringil.yaml.
	Instructions string `argus:"instructions"`
	MaxTurns     int    `argus:"max_turns"`
	// Tools, when present, are the only tools the role has (by name; an
	// empty list, none): what a chat's members or the public may use.
	// Absent, every tool.
	Tools *[]string `argus:"tools"`
	// Memory is what the role remembers: "" the user's own memory,
	// "chat" a memory for each chat (its conversations share it, nobody
	// else sees it), "off" none.
	Memory string `argus:"memory"`
	// Thinking is how much its text models think before they answer:
	// low, medium, high, extra or max; "" the least the model takes (leastEffort). Its own,
	// the main agent's too: it holds whichever model the router picks.
	Thinking string `argus:"thinking"`
}

var profileName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// from makes the role's instructions file absolute, from dir (that of
// ringil.yaml).
func (p profile) from(dir string) profile {
	if p.Instructions != "" && !rooted(p.Instructions) {
		p.Instructions = filepath.Join(dir, p.Instructions)
	}
	return p
}

// rooted: path does not hang from a directory given (on Windows also
// \dir\x, /dir/x and C:x, which IsAbs calls relative).
func rooted(path string) bool {
	return filepath.IsAbs(path) || filepath.VolumeName(path) != "" || (path != "" && os.IsPathSeparator(path[0]))
}

func (p profile) check(name string) error {
	switch {
	case !profileName.MatchString(name) || strings.EqualFold(name, "default"):
		return errors.New(ErrUsage, "profile names are 1-64 letters, digits, - _, and not \"default\" in any case: "+name)
	case checkTitle(p.Title) != "":
		return errors.New(ErrUsage, "profile "+name+": "+checkTitle(p.Title))
	}
	return p.checkLimits(name)
}

// maxTitle is the longest title of an agent, in characters.
const maxTitle = 64

// checkTitle says what is wrong with an agent's title, "" for nothing:
// one line of at most maxTitle printable characters (no control, format
// or line-separator ones, which could break the line or turn the text).
func checkTitle(title string) string {
	if utf8.RuneCountInString(title) > maxTitle || !utf8.ValidString(title) ||
		strings.ContainsFunc(title, func(r rune) bool { return !unicode.IsPrint(r) }) || title != strings.TrimSpace(title) {
		return "a title is one line of at most " + strconv.Itoa(maxTitle) + " characters, without spaces at the ends"
	}
	return ""
}

// checkMain refuses in agent: what is not the main agent's own. Its
// models, tools, memory and limits are the settings at the top of the
// file, which every run without a profile takes.
func (p profile) checkMain() error {
	if msg := checkThinking(p.Thinking); msg != "" {
		return errors.New(ErrUsage, "agent: "+msg)
	}
	if p.hasNonMainSettings() {
		return errors.New(ErrUsage, "agent holds the main agent's start model, thinking and instructions; its models, tools, memory and limits are the settings at the top of the file")
	}
	return nil
}

func (p profile) hasNonMainSettings() bool {
	return len(p.Models) > 0 || p.hasOwnLimits()
}

func (p profile) hasOwnLimits() bool {
	return p.MaxTurns != 0 || p.Tools != nil || p.Memory != ""
}

func (p profile) checkLimits(name string) error {
	switch {
	case p.MaxTurns < 0:
		return errors.New(ErrUsage, "profile "+name+": max_turns cannot be negative")
	case p.Memory != "" && p.Memory != "chat" && p.Memory != "off":
		return errors.New(ErrUsage, "profile "+name+": memory is \"chat\" or \"off\", or left out for the user's own")
	case checkThinking(p.Thinking) != "":
		return errors.New(ErrUsage, "profile "+name+": "+checkThinking(p.Thinking))
	}
	return nil
}

// restricted: the role lists its tools, as a chat's members or the
// public need. It has no workers, skills, notebooks or project rules of
// the user, and none of the user's artifacts.
func (c *cli) restricted() bool {
	return c.role != nil && c.role.Tools != nil
}

// ownersOnly are tools a restricted role may not list: they reach what is
// the user's.
var ownersOnly = withNames(map[string]bool{startWorkTool: true}, artifact.ToolNames)

// onlyTools keeps the role's tools, when it lists them; a name that is
// no tool is an error, not a silent gap.
func (c *cli) onlyTools(tools agent.Registry) (agent.Registry, error) {
	if !c.restricted() {
		return tools, nil
	}
	if tools == nil {
		tools, _ = agent.NewRegistry()
	}
	for _, name := range *c.role.Tools {
		switch {
		case ownersOnly[name]:
			return nil, errors.New(ErrUsage, "a profile that lists its tools cannot have "+name+": it reaches the user's own artifacts")
		case !tools.Has(name):
			return nil, errors.New(ErrUsage, "the profile lists a tool it does not have: "+name)
		}
	}
	return tools.Select(withCompanions(*c.role.Tools)...)
}

// companions come with a tool listed: bash's background commands are read
// and stopped by two tools of their own.
var companions = map[string][]string{"bash": {"bash_output", "bash_kill"}}

func withCompanions(names []string) []string {
	out := append([]string(nil), names...)
	for _, n := range names {
		out = append(out, companions[n]...)
	}
	return out
}

// checkChatProfile accepts a profile for a chat's members or the public:
// one of ringil.yaml, listing its tools, with memory per chat or
// none: never the user's own agent, tools or memory.
func checkChatProfile(roles map[string]profile, name string) error {
	p, ok := roles[name]
	switch {
	case name == "":
		return nil
	case !ok:
		return errors.New(ErrUsage, "no profile "+name+" in ringil.yaml (and not default: it is the owner's)")
	case p.Tools == nil:
		return errors.New(ErrUsage, "profile "+name+" serves chats: list its tools (\"tools\": [] for none)")
	case p.Memory != "chat" && p.Memory != "off":
		return errors.New(ErrUsage, "profile "+name+" serves chats: its memory must be \"chat\" or \"off\"")
	}
	return nil
}

// chooseProfile applies --profile: the named role's settings. A role
// already set (a profile served) stays; under serve --profile only names
// the profile serve.a2a offers.
func (c *cli) chooseProfile(ctx *orpheus.Context) error {
	name := ctx.GetGlobalFlagString("profile")
	if c.role != nil || c.server != nil || name == "" || name == "default" {
		return nil
	}
	p, ok := c.conf().Profiles[name]
	if !ok {
		return errors.New(ErrUsage, "no profile "+name+" in "+c.configName())
	}
	c.role = &p
	return nil
}

// names lists the profiles, sorted.
func names(all map[string]profile) []string {
	out := make([]string, 0, len(all))
	for n := range all {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Overrides of the role, when there is one.

// instructions are what the operator adds to the agent's prompt: the
// file of --instructions or of ringil.yaml (for every role), then the
// role's own. They follow the base prompt and do not replace it. They
// come from the revision in force, so that serve's runs take an edit at
// once, and a run's are those of one revision.
func (c *cli) instructions() (string, error) {
	return c.instructionsWith(c.roleInstructions())
}

// instructionsWith is the global instructions with an agent's own (the
// file role): a run's, or one of the user's agents working for it.
func (c *cli) instructionsWith(role string) (string, error) {
	f := c.conf()
	global := f.Instructions
	if c.settings != nil && c.settings.instructions != "" {
		global = c.settings.instructions
	}
	var parts []string
	for _, path := range []string{global, role} {
		if path == "" {
			continue
		}
		text, ok := f.texts[path]
		if !ok {
			return "", errors.New(ErrUsage, "the instructions in "+path+" are not loaded (restart to follow a file named only now)")
		}
		if text != "" {
			parts = append(parts, text)
		}
	}
	text := strings.Join(parts, "\n\n")
	if len(text) > agent.MaxInstructions {
		return "", errors.New(ErrUsage, "the instructions together are at most 64 KiB")
	}
	return text, nil
}

// roleInstructions is the file of the run's own instructions: its
// profile's, or the main agent's (agent.instructions) for a run without.
func (c *cli) roleInstructions() string {
	if c.role == nil {
		return c.conf().Agent.Instructions
	}
	return c.role.Instructions
}

// commandsSystem adds how commands run, when the agent has them.
func (c *cli) commandsSystem(system string) string {
	if c.finalTools == nil || !c.finalTools.Has("bash") {
		return system
	}
	return system + "\n\n" + commandsPrompt
}

// chatSystem is system with what an agent should know to talk in a chat
// app, in a run of a Telegram chat.
// memorySystem adds how to use the memory, when the agent has its tools
// (a profile may list others: audit 05/12).
func (c *cli) memorySystem(system string) string {
	if c.finalTools == nil || !c.finalTools.Has("remember") {
		return system
	}
	system += "\n\n" + memoryPrompt
	if c.memoryNotesOn && c.finalTools.Has("notes") {
		system += memoryNotesPrompt
	}
	return system
}

func (c *cli) chatSystem(system string) string {
	if !c.chatRun() {
		return system
	}
	return system + "\n\n" + channel.Style
}

func (c *cli) maxTurns(ctx *orpheus.Context) int {
	if c.role != nil && c.role.MaxTurns > 0 {
		return c.role.MaxTurns
	}
	return c.flagInt(ctx, "max-turns")
}
