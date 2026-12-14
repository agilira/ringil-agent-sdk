// plan.go: plan mode in a chat — the agent reads and plans, changes
// nothing, and presents the plan; the person's yes carries it out
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	"strings"
	"sync"

	"github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/delegate"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// planTool presents the plan: the person approves it (the app's card, the
// terminal's question) and the conversation leaves plan mode.
const planTool = "present_plan"

// maxPlan bounds a plan: a plan is a page, not a book.
const maxPlan = 32 << 10

// The mode said to the model, a context block: sent again only when its
// text changes, so plan mode and its end alternate (a plan mode said
// earlier is never taken as still in force, nor a second one missed).
const (
	planOn = "Plan mode: the user chose to plan before acting. Read, search and think; memory and notes are yours as always. Do not change files, run commands or reach outside: those calls are refused. When the plan is ready, call present_plan with it: the user approves it there, and then you carry it out."
	// planWorker: a worker plans too, and reports; the plan is presented
	// by the agent the user talks to
	planWorker = "Plan mode: read, search and think; do not change files, run commands or reach outside: those calls are refused. Report what you found and what you would do."
	planOff    = "Plan mode is off: carry out the work as asked."
)

type planIn struct {
	Plan string `json:"plan" desc:"The plan, in Markdown: the steps, the files each one changes, how the result will be checked"`
}

// planBlock is the mode said to the model. Out of plan mode it is one
// line, sent once: a conversation that never planned holds only that.
func (c *cli) planBlock(ctx context.Context) agent.ContextBlock {
	switch {
	case c.modeNow(ctx) != agent.ModePlan:
		return agent.ContextBlock{Name: "mode", Text: planOff}
	case isWorker(ctx):
		return agent.ContextBlock{Name: "mode", Text: planWorker}
	}
	return agent.ContextBlock{Name: "mode", Text: planOn}
}

// planTools is present_plan.
func (c *cli) planTools() []agent.Tool {
	return []agent.Tool{agent.NewTool(planTool,
		"In plan mode only: present the plan you made to the user. They approve it, and then you carry it out, or say what to change. Outside plan mode, do the work instead.",
		// it changes nothing: it asks, and only the person's yes moves the
		// conversation out of plan mode
		c.presentPlan, agent.Internal())}
}

func (c *cli) presentPlan(ctx context.Context, in planIn) (string, error) {
	plan := strings.TrimSpace(in.Plan)
	if why := c.cannotPresent(ctx, plan); why != "" {
		return why, nil
	}
	input, _ := json.Marshal(planIn{Plan: plan})
	call := agent.ToolCall{ID: agent.ToolCallID(ctx), Name: planTool, Input: input}
	// no rule to keep: each plan is approved on its own
	answer, err := c.askPerson(ctx, call, agent.ToolSpec{})
	switch {
	case err != nil:
		return "", err
	case !answer.Allow && answer.Message != "":
		return "The user wants to keep planning. They said: " + answer.Message, nil
	case !answer.Allow:
		return "The user wants to keep planning: wait for what they say.", nil
	}
	return c.leavePlan(ctx)
}

// cannotPresent is why the plan is not asked about, "" when it is.
func (c *cli) cannotPresent(ctx context.Context, plan string) string {
	switch {
	case c.modeNow(ctx) != agent.ModePlan:
		return "You are not in plan mode: carry the work out."
	case isWorker(ctx):
		return "Only the agent the user talks to presents a plan: give yours in your report."
	case plan == "":
		return "The plan is empty: write it, then present it."
	case len(plan) > maxPlan:
		return "The plan is too long: at most 32 KiB. Keep its steps, cut the rest."
	case !c.canAskBudget(ctx):
		return "No one can approve a plan now: give it as your answer."
	case c.server == nil || serve.ConversationOf(ctx) == "" || !c.personChooses(c.mode()):
		// the host's own plan mode (permissions.mode): only the one who
		// started Ringil lifts it, so a yes here could change nothing
		return "Plan mode is set where Ringil was started: give the plan as your answer; the user starts Ringil without plan mode to carry it out."
	}
	return ""
}

// leavePlan moves the conversation back to the mode it acted in before
// planning (Auto, or Manual set through the API), else Auto: its next call
// is decided by it, never by a wider mode chosen in another chat.
func (c *cli) leavePlan(ctx context.Context) (string, error) {
	conv := serve.ConversationOf(ctx)
	mode := c.actedIn.before(conv, agent.ModeAcceptEdits)
	if err := c.server.ChangeConversation(ctx, conv, serve.ConversationChange{Mode: &mode}); err != nil {
		return "", err
	}
	return "The user approved the plan. Plan mode is over: carry the plan out now, without presenting it again.", nil
}

// actModes are the conversations' last modes before plan, by id.
type actModes struct {
	mu   sync.Mutex
	last map[string]agent.Mode
}

// maxActModes bounds them: past it, the oldest knowledge goes and a plan
// approved there takes the mode chats start with.
const maxActModes = 1024

// saw keeps the mode a conversation's call was decided by, plan aside.
func (a *actModes) saw(conv string, m agent.Mode) {
	if a == nil || conv == "" || (m != agent.ModeDefault && m != agent.ModeAcceptEdits) {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.last == nil || len(a.last) >= maxActModes {
		a.last = map[string]agent.Mode{}
	}
	a.last[conv] = m
}

// before is conv's mode before plan, else otherwise.
func (a *actModes) before(conv string, otherwise agent.Mode) agent.Mode {
	if a == nil {
		return otherwise
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if m, ok := a.last[conv]; ok {
		return m
	}
	return otherwise
}

func isWorker(ctx context.Context) bool {
	_, ok := delegate.Current(ctx)
	return ok
}
