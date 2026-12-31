// globals.go: ringil's global flags, in one table
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package globals holds ringil's global flags: what each is, and those a
// run was given.
package globals

import (
	"strconv"

	"github.com/agilira/orpheus/pkg/orpheus"
)

type flagKind int

const (
	flagString flagKind = iota
	flagInt
	flagBool
)

// globalFlag is one of ringil's global flags; each defaults to its kind's
// zero value.
type globalFlag struct {
	name, short string
	kind        flagKind
	help        string
}

// globals are ringil's global flags: registered from here, and given on
// from here to a serve ringil starts in the background.
var globals = []globalFlag{
	{"model", "m", flagString, "model name (default: $RINGIL_MODEL)"},
	{"provider", "", flagString, "the model's provider, by name: a native one (anthropic, chatgpt, openai, google, mistral, elevenlabs, replicate, openrouter, deepseek, xai, moonshot, zai, nvidia, requesty, huggingface, vercel, qwen, minimax, bytedance, groq, cerebras, together, fireworks, perplexity, cloudflare, vertex, azure, bedrock, ollama, lmstudio, llamacpp, whispercpp, kokoro) or one of ringil.yaml's providers (or RINGIL_PROVIDER); with --model, that model answers first"},
	{"workflow-calls", "", flagInt, "most successful model calls one workflow may make, across resumes; 0 is no limit"},
	{"workflow-tokens", "", flagInt, "most tokens one workflow may use, across resumes; 0 is no limit"},
	{"workflow-cost", "", flagString, "most US dollars one workflow may spend, across resumes (5.00); empty is no limit"},
	{"max-cost", "", flagString, "stop a prompt once its model calls have cost this many US dollars (0.50), and each worker's task the same; empty is no limit"},
	{"config", "c", flagString, "the configuration (default: <config>/ringil/ringil.yaml): settings, profiles, MCP servers, remote agents, serve; the flags win over it"},
	{"env-file", "e", flagString, "private env file (mode 600) read for settings and secrets; the environment wins over it, and a key in the secrets store must be in neither"},
	{"instructions", "", flagString, "a file of instructions added to the agent's prompt (tone, procedures, purpose): after the base prompt, which keeps its rules"},
	{"profile", "", flagString, "a role from the profiles of ringil.yaml: its model, endpoint, key and prompt (serve: the one serve.a2a offers)"},
	{"max-turns", "", flagInt, "stop after this many model calls per prompt (0: no limit)"},
	{"allow-http", "", flagBool, "allow plain HTTP to a non-loopback host"},
	{"no-tools", "", flagBool, "do not offer the built-in tools"},
	{"no-approvals", "", flagBool, "never ask before a tool call: in the terminal, through the API and, for the runs an owner starts, in the chats (the others' calls are still refused)"},
	{"accept-edits", "", flagBool, "write and edit files without asking (files holding your rules and settings are still confirmed)"},
	{"allow-domains", "", flagString, "domains commands and skills' scripts reach without asking, comma-separated (pypi.org,*.github.com); others are asked about"},
	{"no-memory", "", flagBool, "do not recall or keep memories across conversations"},
	{"context-window", "", flagInt, "model context size in tokens; compaction starts near it or near max-context, the smaller (0: the model's own, else max-context)"},
	{"max-context", "", flagInt, "most tokens a conversation grows to before it is shortened, even under a larger context-window: cost and attention (0: 400000)"},
	{"session", "S", flagString, "save the conversation under this name and resume it next time"},
	{"sessions-dir", "", flagString, "where sessions are stored (default: the user config directory)"},
}

// Add registers them all on app.
func Add(app *orpheus.App) {
	for _, g := range globals {
		switch g.kind {
		case flagInt:
			app.AddGlobalIntFlag(g.name, g.short, 0, g.help)
		case flagBool:
			app.AddGlobalBoolFlag(g.name, g.short, false, g.help)
		default:
			app.AddGlobalFlag(g.name, g.short, "", g.help)
		}
	}
}

// Given are the global flags this run was given, as arguments
// (--name=value), in the table's order.
func Given(ctx *orpheus.Context) []string {
	var out []string
	for _, g := range globals {
		if !ctx.GlobalFlagChanged(g.name) {
			continue
		}
		switch g.kind {
		case flagInt:
			out = append(out, "--"+g.name+"="+strconv.Itoa(ctx.GetGlobalFlagInt(g.name)))
		case flagBool: // false too: it may say no to ringil.yaml's yes
			out = append(out, "--"+g.name+"="+strconv.FormatBool(ctx.GetGlobalFlagBool(g.name)))
		default:
			out = append(out, "--"+g.name+"="+ctx.GetGlobalFlagString(g.name))
		}
	}
	return out
}
