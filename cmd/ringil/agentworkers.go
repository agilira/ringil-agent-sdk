// agentworkers.go: the user's agents as sub-agents, and the models a task
// may run on
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus/pkg/orpheus"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/catalog"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
	"github.com/agilira/ringil-agent-sdk/delegate"
	"github.com/agilira/ringil-agent-sdk/provider/retry"
)

// agentModel marks a worker's own models by its agent's name: Team.Model
// makes the agent's list, not one model. No provider's name starts so
// (providerName), so a model picked cannot pass for an agent.
const agentModel = "@agent:"

const agentRole = "You are %s, one of the user's agents, working on a task another agent gave you. Do the task with your tools and your instructions, then report concisely what you did, what you found and anything left open. Your report is all the asking agent will see."

// agentWorkers are the user's agents (profiles) other than the run's own,
// each a worker named after it: its instructions, its tools (from those
// the general worker has), its models. An agent whose name cannot be a
// tool's, or clashes with one, is left out.
func (c *cli) agentWorkers(general agent.Registry, taken map[string]bool) []delegate.Worker {
	f := c.conf()
	names := make([]string, 0, len(f.Profiles))
	for n := range f.Profiles {
		names = append(names, n)
	}
	slices.Sort(names)
	var out []delegate.Worker
	for _, name := range names {
		w, ok, err := c.agentWorker(name, f.Profiles[name], general, taken)
		if err != nil { // one agent's fault: the others and the run go on
			_ = c.line("  * agent " + name + ": " + describe(err) + ", left out of the sub-agents")
			continue
		}
		if ok {
			taken[w.Name] = true
			c.workerAdds[w.Name] = f.Profiles[name].Tools == nil // prepareWorker's canAdd
			out = append(out, w)
		}
	}
	return out
}

func (c *cli) agentWorker(name string, p profile, general agent.Registry, taken map[string]bool) (delegate.Worker, bool, error) {
	wn := workerName(name)
	if name == c.roleName || wn == "" || taken[wn] {
		return delegate.Worker{}, false, nil
	}
	instructions, err := c.instructionsWith(p.Instructions)
	if err != nil {
		return delegate.Worker{}, false, err
	}
	tools, err := agentTools(general, p.Tools)
	if err != nil {
		return delegate.Worker{}, false, err
	}
	title := cmp.Or(p.Title, name)
	w := delegate.Worker{
		Name:         wn,
		Description:  cmp.Or(p.Description, "the user's agent "+title) + " (" + title + ", an agent the user made)",
		Role:         strings.Replace(agentRole, "%s", title, 1) + "\n\n" + workerRules,
		Instructions: instructions,
		Tools:        tools,
		MaxTurns:     p.MaxTurns,
		Prepare:      c.prepareWorker(p.Tools == nil, p.Tools != nil),
	}
	w.Model = c.ownModel(name, p)
	return w, true, nil
}

// ownModel is the name of an agent's own models for Team.Model, "" when it
// has none this run may use: it then works on the run's (a run kept on its
// models keeps its workers there, audit 05/12).
func (c *cli) ownModel(name string, p profile) string {
	if len(p.Models) == 0 && p.Model == "" {
		return ""
	}
	if list, err := c.modelsNamed(agentModel + name); err != nil || len(list) == 0 {
		return ""
	}
	return agentModel + name
}

// workerName is an agent's name as a worker's: lowercase, - for _; "" when
// it cannot be one.
func workerName(name string) string {
	n := strings.ReplaceAll(strings.ToLower(name), "_", "-")
	if n == "" || len(n) > 32 || strings.Trim(n, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {
		return ""
	}
	return n
}

// agentTools are those of general the agent lists; all of them when it
// lists none (nil).
func agentTools(general agent.Registry, only *[]string) (agent.Registry, error) {
	if only == nil {
		return general, nil
	}
	want := withCompanions(*only) // bash with bash_output, as the agent has them alone
	var names []string
	for _, s := range general.Specs() {
		if slices.Contains(want, s.Name) {
			names = append(names, s.Name)
		}
	}
	return general.Select(names...)
}

// modelMaker makes a task's model: an agent's own list (agentModel),
// routed and retried as the run's. The model is offered none to choose
// from: their names are not for it to know (24/12).
func (c *cli) modelMaker(ctx *orpheus.Context) func(context.Context, string) (agent.Provider, error) {
	return func(_ context.Context, name string) (agent.Provider, error) {
		list, err := c.modelsNamed(name)
		if err != nil {
			return nil, err
		}
		res, err := c.resolver(ctx)
		if err != nil {
			return nil, err
		}
		p, err := c.chain(ctx, res, list, c.thinkingNamed(name))
		if err != nil {
			return nil, err
		}
		return telling{retry.Wrap(p, retry.Config{}), c}, nil
	}
}

// modelsNamed is the list a name stands for: an agent's models (its own,
// else the providers section's, its chosen one first), or one model.
func (c *cli) modelsNamed(name string) ([]providers.Ref, error) {
	f := c.conf()
	if agentName, ok := strings.CutPrefix(name, agentModel); ok {
		p, found := f.Profiles[agentName]
		if !found {
			return nil, errors.New(clierr.Usage, "no agent "+agentName)
		}
		list := f.listed()
		if len(p.Models) > 0 {
			var err error
			if list, err = providers.ParseRefs(p.Models); err != nil {
				return nil, err
			}
		}
		list = chosenFirst(c.withinRun(f.withCap(c.caps.get(c), list, catalog.Text)), p.Model)
		if len(list) == 0 {
			return nil, errors.New(clierr.Usage, "the agent "+agentName+" has no model that writes text this run may use")
		}
		return list, nil
	}
	m, err := providers.ParseRef(name)
	return []providers.Ref{m}, err
}

// withinRun is list kept to the run's models when its role lists its own:
// a run kept on Ollama keeps its workers there (audit 25/11, 05/12).
func (c *cli) withinRun(list []providers.Ref) []providers.Ref {
	if _, own := c.roleModels(); !own {
		return list
	}
	allowed := c.capModels(catalog.Text)
	return slices.DeleteFunc(slices.Clone(list), func(m providers.Ref) bool { return !slices.Contains(allowed, m) })
}
