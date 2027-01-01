// thinking.go: how much an agent's models think before they answer
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"slices"
	"strings"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/catalog"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
)

// checkThinking says what is wrong with a level, "" for nothing: one of
// agent.ThinkingLevels, "" the least the model takes (leastEffort).
func checkThinking(level string) string {
	if level == "" || slices.Contains(agent.ThinkingLevels, level) {
		return ""
	}
	return "thinking is low, medium, high, extra or max, or left out for the least the work needs"
}

// effortFor is level in the words of a provider of kind, for a model
// that reasons (the catalog's word); "" for one that does not, which
// keeps its own way: a level it does not take would fail its every
// answer. Each provider is given no more than it takes: Anthropic has
// all five (extra is its xhigh), ChatGPT goes to xhigh, Google's and the
// OpenAI-compatible APIs stop at high. Claude Haiku 4.5 and the Claude 3
// models take no effort.
func effortFor(kind, model, level string, reasons bool) string {
	if !reasons || level == "" || level == agent.ThinkingAuto || noEffort(kind, model) {
		return ""
	}
	words := topWords[kind]
	if words == nil {
		words = topWords[""]
	}
	if w, ok := words[level]; ok {
		return w
	}
	if !slices.Contains(agent.ThinkingLevels, level) {
		return "" // not a level: never sent to a provider as it is
	}
	return level
}

// topWords are, for each provider, its words for extra and max; "" are
// those of a provider not listed (Google's, OpenAI-compatible ones).
var topWords = map[string]map[string]string{
	providers.Anthropic: {"extra": "xhigh", "max": "max"},
	providers.ChatGPT:   {"extra": "xhigh", "max": "xhigh"},
	"":                  {"extra": "high", "max": "high"},
}

// noEffort: a model that takes no effort (old Claude models, and
// Gemini models before 3, which take a thinking budget, not a level).
func noEffort(kind, model string) bool {
	m := strings.ToLower(model)
	switch kind {
	case providers.Anthropic:
		return strings.Contains(m, "haiku-4") || strings.Contains(m, "claude-3")
	case providers.Gemini, providers.Vertex:
		return strings.HasPrefix(m, "gemini-1") || strings.HasPrefix(m, "gemini-2")
	}
	return false
}

// thinking is this run's level: the one the person chose for the chat,
// else its agent's (its role's, else the main agent's).
func (c *cli) thinking() string {
	if c.chosenThinking != "" {
		return c.chosenThinking
	}
	if c.role != nil {
		return c.role.Thinking
	}
	return c.conf().Agent.Thinking
}

// thinkingNamed is the level of the model a task names: an agent's own
// (@agent:name), else the run's.
func (c *cli) thinkingNamed(name string) string {
	if agentName, ok := strings.CutPrefix(name, agentModel); ok {
		return c.conf().Profiles[agentName].Thinking
	}
	return c.thinking()
}

// takesThinking: model at ep takes a level (effortFor gives it one).
func (c *cli) takesThinking(ep providers.Endpoint, model string) bool {
	reasons := c.conf().knownCaps(c.caps.get(c), providers.Ref{Provider: ep.Name, Model: model}).Has(catalog.Reasoning)
	return effortFor(ep.Kind, model, "high", reasons) != ""
}

// leastEffort is the least a model at ep says it can think, for one no one
// chose a level for: told nothing it thinks at high or max, the whole of a
// small page drafted in its thoughts, two minutes, and then written again
// (24/12; at low as much). Only OpenRouter says what each model takes; for
// another place, or a model that does not say, "": its own default, as a
// level it refuses would fail its every answer.
func (c *cli) leastEffort(ep providers.Endpoint, model string) string {
	if !statesCost(ep.Base) {
		return ""
	}
	takes := c.conf().knownCaps(c.caps.get(c), providers.Ref{Provider: ep.Name, Model: model})
	switch {
	case takes.Has(catalog.EffortNone):
		return "none"
	case takes.Has(catalog.EffortLow):
		return "low"
	}
	return ""
}

// effortAt is thinking in the words of model at ep, "" when it takes no
// level (the catalog's word, never a choice saved with the provider).
func (c *cli) effortAt(ep providers.Endpoint, model, thinking string) string {
	if !c.takesThinking(ep, model) {
		return ""
	}
	if thinking == "" || thinking == "auto" {
		return c.leastEffort(ep, model)
	}
	return effortFor(ep.Kind, model, thinking, true)
}
