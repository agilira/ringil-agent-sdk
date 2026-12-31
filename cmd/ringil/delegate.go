// delegate.go: sub-agents in the terminal agent
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/agilira/orpheus/pkg/orpheus"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/baseprompt"
	"github.com/agilira/ringil-agent-sdk/delegate"
	"github.com/agilira/ringil-agent-sdk/notes"
	"github.com/agilira/ringil-agent-sdk/todo"
	"github.com/agilira/ringil-agent-sdk/workflow"
)

const exploreRole = "You are a research sub-agent. Search and read to answer the task you are given, then report what you found: concrete facts, file paths and line numbers, and what you could not establish. Do not guess. Your report is all the asking agent will see."

const generalRole = "You are a sub-agent working on one task for another agent. Do the task with your tools, then report concisely what you did, what you found and anything left open. Your report is all the asking agent will see."

// workerRules are Ringil's rules for work a worker does in its place: it
// is told no others (audit 24/12: a site given to one could have prices
// made up and pictures of stock).
const workerRules = "Do what the task asks and nothing more. Do not invent facts, prices, dates or names: write the text without them, and say in your report what is missing. " +
	"Do not leave placeholders. Say you did something only if you did it. " + baseprompt.DataTold

// delegateTool gives the agent two kinds of worker: explore, read-only,
// for searches that would fill its context, and general, with the same
// tools as the parent but no delegation of its own. Each task gets a
// scratchpad of its own and reads the project notes and rules.
func (c *cli) delegateCrew(ctx *orpheus.Context, p agent.Provider, parentTools agent.Registry) (*delegate.Crew, error) {
	explore, err := agent.NewRegistry(c.readTools...)
	if err != nil {
		return nil, err
	}
	general, err := sharedTools(parentTools)
	if err != nil {
		return nil, err
	}
	instructions, err := c.instructions() // the company's rules hold for delegated work too
	if err != nil {
		return nil, err
	}
	c.workerAdds = map[string]bool{"general": true}
	mine := c.agentWorkers(general, takenNames(parentTools))
	crew, err := delegate.NewCrew(delegate.Team{
		Config: agent.Config{
			Instructions: instructions,
			Provider:     p,
			Approve:      c.decide,
			Hooks:        c.agentHooks(), // a worker's calls pass the user's hooks too
			MaxTurns:     c.maxTurns(ctx),
			MaxCost:      c.maxCost,
			Observers:    append([]agent.Observer{c.showWorker}, c.observers(ctx.Context())...),
			KeepImages:   c.keepImages(ctx),
			// a fork starts from the whole talk: compacted as the run's
			ContextWindow: c.flagInt(ctx, "context-window"),
			Compaction:    c.compaction(ctx),
			LastResort:    c.lastResort(), // as open to them as to the agent
		},
		Workers: append([]delegate.Worker{
			{Name: "explore", Description: "searches and reads files, read-only; for questions like where is X, how does Y work", Role: exploreRole + " " + baseprompt.DataTold, Tools: explore, Prepare: c.prepareWorker(false, false)},
			{Name: "general", Description: "does a self-contained task with your tools for files, commands, images and the web; it writes in the work you have open", Role: generalRole + "\n\n" + workerRules, Tools: general, Prepare: c.prepareWorker(true, false)},
		}, mine...),
		Model: c.modelMaker(ctx),
	})
	if err != nil {
		return nil, err
	}
	c.crew = crew
	c.addCloser(func() error { crew.Close(); return nil })
	return crew, nil
}

// takenNames are the names a user's agent cannot take as a worker: the
// built-in workers' and the parent's tools'.
func takenNames(parent agent.Registry) map[string]bool {
	taken := map[string]bool{"explore": true, "general": true, workflow.ToolName: true}
	for _, s := range parent.Specs() {
		taken[s.Name] = true
	}
	return taken
}

// personal are the parent's own: its notebooks, task list and memory, the
// works it starts (a worker writes in the one the parent is on: audit
// 14/12, two workers starting their own moved each other's files). A
// worker gets its own scratchpad and list instead, and no memory.
var personal = withNames(map[string]bool{notes.DefaultName: true, todo.ToolName: true, "remember": true, "recall": true, "forget": true, "import_memory": true, startWorkTool: true, useAppTool: true, startProject: true, createProjectTool: true, detailsTool: true},
	artifact.ToolNames)

// withNames is set with names added.
func withNames(set map[string]bool, names []string) map[string]bool {
	for _, n := range names {
		set[n] = true
	}
	return set
}

func sharedTools(parent agent.Registry) (agent.Registry, error) {
	var names []string
	for _, s := range parent.Specs() {
		if !personal[s.Name] {
			names = append(names, s.Name)
		}
	}
	return parent.Select(names...)
}

// prepareWorker gives a task its own scratchpad, the project notes read
// only, and the project rules. Only writable workers (general) may add
// artifacts.
// restricted: one of the user's agents kept to its tools gets no more as a
// worker than as itself (restricted): no artifacts, no project rules.
func (c *cli) prepareWorker(canAdd, restricted bool) func(context.Context, string) (delegate.Setup, error) {
	return func(context.Context, string) (delegate.Setup, error) {
		dir, err := os.MkdirTemp("", "ringil-worker-")
		if err != nil {
			return delegate.Setup{}, err
		}
		scopes := []notes.Scope{{Name: "scratchpad", Dir: filepath.Join(dir, "scratch")}}
		if c.projectNotes.Dir != "" {
			s := c.projectNotes
			s.ReadOnly = true
			scopes = append(scopes, s)
		}
		nb, err := notes.New(scopes...)
		if err != nil {
			if rerr := os.RemoveAll(dir); rerr != nil {
				return delegate.Setup{}, rerr
			}
			return delegate.Setup{}, err
		}
		return delegate.Setup{
			Tools:   append([]agent.Tool{nb.Tool(), todo.Tool()}, c.workerArtifacts(canAdd, restricted)...),
			Context: c.runContext(nb, !restricted, true, seeing{}), // its task is the agent's, not the owner's word
			Done:    func() error { return os.RemoveAll(dir) },
		}, nil
	}
}

// workerArtifacts are a worker's artifact tools: none for a restricted one.
func (c *cli) workerArtifacts(canAdd, restricted bool) []agent.Tool {
	if restricted {
		return nil
	}
	return c.artifactTools(true, canAdd)
}

// showWorker prints what a worker does, indented under the parent's call.
func (c *cli) showWorker(ev agent.Event) {
	tag := "    [" + ev.Worker + " " + strconv.Itoa(ev.Task) + "] "
	switch ev.Kind {
	case agent.EventToolStart:
		c.note(strings.TrimPrefix(tag, "  ") + "-> " + ev.Call.Name + " " + short(string(ev.Call.Input)))
	case agent.EventDone:
		c.workerIn.Add(int64(ev.Result.Usage.Input))
		c.workerOut.Add(int64(ev.Result.Usage.Output))
		c.workerCost.Add(int64(ev.Result.Usage.Cost * 1e9)) // nano-dollars: an atomic integer
		c.note(strings.TrimPrefix(tag, "  ") + "done, " + strconv.Itoa(ev.Result.Turns) + " model calls")
	}
}
