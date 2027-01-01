// opening.go: the model that opens a chat
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agilira/orpheus/pkg/orpheus"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/catalog"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
	"github.com/agilira/ringil-agent-sdk/provider/retry"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// The first answer of a chat sets its mood, and a warmer model gives it;
// the work, and all that follows, is the chat's model's, which reads that
// answer as its own (Antonio, 24/12). opening_model says which: none, the
// chat's model opens too.

// opened is model, with the chat's first answer the opening model's. When
// that one does not answer, model does.
func (c *cli) opened(ctx *orpheus.Context, model agent.Provider) agent.Provider {
	if first := c.openingModel(ctx); first != nil {
		return chatOpener{model, first, openingWait}
	}
	return model
}

// openingModel is the opening model with the chat's own behind it; nil
// when there is none for this run: not the app's chat, one whose person
// chose another model than the list's first, or one kept on this machine
// or on its agent's models.
func (c *cli) openingModel(ctx *orpheus.Context) agent.Provider {
	f := c.conf()
	first, err := providers.ParseRef(f.OpeningModel)
	if strings.TrimSpace(f.OpeningModel) == "" || err != nil || !c.ownersChat() {
		return nil
	}
	res, err := c.resolver(ctx)
	if err != nil {
		return nil
	}
	list, err := c.runModels(ctx, res)
	if err != nil || !c.opens(first, list) {
		return nil
	}
	list = slices.DeleteFunc(slices.Clone(list), func(m providers.Ref) bool { return m == first })
	p, err := c.chain(ctx, res, append([]providers.Ref{first}, list...), c.thinking())
	if err != nil {
		if c.log != nil {
			c.log.Warn("opening model", "model", f.OpeningModel, "error", describeHere(err))
		}
		return nil
	}
	return retry.Wrap(p, retry.Config{})
}

// opens: first may open a chat answered by list.
func (c *cli) opens(first providers.Ref, list []providers.Ref) bool {
	if len(list) == 0 || len(c.withinRun([]providers.Ref{first})) == 0 || c.onPremises(list[0]) && !c.onPremises(first) {
		return false
	}
	models := c.capModels(catalog.Text)
	return c.chosenModel == "" || len(models) > 0 && models[0].String() == c.chosenModel
}

// openingTold: a first answer that is a tool's call alone left the user's
// hello unanswered (24/12).
const openingTold = "This is the first message of the chat. Before any tool, answer the person in a sentence, warmly and to the point, about what they told you; then, when there is work to do, start on it. Only a tool that says to write nothing with it goes alone."

// openingWait is how long the opening model may be silent: past it the
// chat's own answers.
const openingWait = 20 * time.Second

// chatOpener gives a chat's first answer to first, and to the chat's own
// model whenever that one fails, whatever the reason: a chat begins.
type chatOpener struct {
	agent.Provider
	first agent.Provider
	wait  time.Duration
}

func (o chatOpener) Generate(ctx context.Context, req *agent.Request, sink agent.TextSink) (*agent.Response, error) {
	if !begins(ctx, req) {
		return o.Provider.Generate(ctx, req, sink)
	}
	own := *req
	own.System += "\n\n" + openingTold
	within, cancel := context.WithCancel(ctx)
	defer cancel()
	silent := time.AfterFunc(o.wait, cancel)
	defer silent.Stop()
	h := saidSoFar{sink: sink, spoke: silent.Stop}
	resp, err := o.first.Generate(within, &own, h.take)
	switch {
	case err == nil || ctx.Err() != nil || h.lost != nil:
		return resp, err
	case h.said.Len() == 0:
		return o.Provider.Generate(ctx, req, sink)
	}
	return o.goOn(ctx, req, sink, h.said.String())
}

// goOn has the chat's model finish an answer cut in the middle, which the
// user is already reading.
func (o chatOpener) goOn(ctx context.Context, req *agent.Request, sink agent.TextSink, said string) (*agent.Response, error) {
	own := *req
	own.System += "\n\nYour answer was cut while the user was reading it. They have read this much: " + strconv.Quote(said) + ". Go on from its last character, repeating none of it."
	resp, err := o.Provider.Generate(ctx, &own, sink)
	if err != nil {
		return nil, err
	}
	whole := *resp
	whole.Message = resp.Message.Clone()
	at := slices.IndexFunc(whole.Message.Parts, func(p agent.Part) bool { return p.Type == agent.PartText })
	if at < 0 {
		whole.Message.Parts = append(whole.Message.Parts, agent.Part{Type: agent.PartText})
		at = len(whole.Message.Parts) - 1
	}
	whole.Message.Parts[at].Text = said + whole.Message.Parts[at].Text
	return &whole, nil
}

// begins: nothing was answered yet in this chat.
func begins(ctx context.Context, req *agent.Request) bool {
	return !slices.ContainsFunc(req.Messages, func(m agent.Message) bool { return m.Role == agent.RoleAssistant }) &&
		!slices.ContainsFunc(serve.ChatOf(ctx), func(m serve.HistoryMessage) bool { return m.Role == agent.RoleAssistant })
}

// saidSoFar keeps what an answer said on its way to the user.
type saidSoFar struct {
	sink  agent.TextSink
	spoke func() bool
	said  strings.Builder
	lost  error // the user's side is gone
}

func (h *saidSoFar) take(text string) error {
	h.spoke()
	if h.sink == nil {
		return nil
	}
	if h.lost = h.sink(text); h.lost == nil {
		h.said.WriteString(text)
	}
	return h.lost
}
