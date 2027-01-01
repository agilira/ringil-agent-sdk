// memory.go: what the agent remembers across conversations
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus/pkg/orpheus"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/catalog"
	"github.com/agilira/ringil-agent-sdk/channel"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
	"github.com/agilira/ringil-agent-sdk/memory"
	"github.com/agilira/ringil-agent-sdk/memory/chroma"
	"github.com/agilira/ringil-agent-sdk/memory/mem0"
	"github.com/agilira/ringil-agent-sdk/memory/sqlite"
	"github.com/agilira/ringil-agent-sdk/provider/gemini"
	"github.com/agilira/ringil-agent-sdk/provider/ollama"
	"github.com/agilira/ringil-agent-sdk/provider/openai"
	"github.com/agilira/ringil-agent-sdk/secrets"
)

// memory opens the user's memory, or returns nil with --no-memory. It is on
// by default: a complete agent remembers what the user told it. It lives
// in a SQLite database in the config directory, or on a Chroma or Mem0
// server (memory_store); with an embedding model it also finds memories by
// meaning (Mem0 always does, with its own). The database is closed when the run ends.
func (c *cli) memory(ctx *orpheus.Context) (agent.Memory, error) {
	if c.memoryOff(ctx) {
		return nil, nil
	}
	root, err := c.memoryRoot()
	if err != nil {
		return nil, errors.Wrap(err, clierr.Usage, "no user config directory; use --no-memory")
	}
	dir, ok := c.memoryDir(root)
	if !ok {
		return nil, nil
	}
	store := c.conf().Memory
	if store.Kind == "mem0" {
		return c.mem0Memory(ctx, store)
	}
	emb, err := c.embedder(ctx)
	if err != nil {
		return nil, err
	}
	if store.Kind == "chroma" {
		return c.chromaMemory(ctx, store, emb)
	}
	m, err := sqlite.New(dir, emb)
	if err != nil {
		return nil, err
	}
	c.addCloser(m.Close)
	return m, nil
}

// placeMemory is the memory of a run where it works: a project's facts are
// recalled in that project alone (28/12: a bakery's closing day, said in its
// project, came up in every chat); nil as memory.
func (c *cli) placeMemory(ctx *orpheus.Context) (agent.Memory, error) {
	mem, err := c.memory(ctx)
	if err != nil || mem == nil {
		return nil, err
	}
	if m, ok := mem.(*sqlite.Store); ok {
		return m.In(c.project), nil
	}
	if c.project == "" || c.role != nil && c.role.Memory == "chat" {
		return mem, nil
	}
	// a server's: the project's own collection, or user, beside
	c.memoryProject = c.project
	defer func() { c.memoryProject = "" }()
	own, err := c.memory(ctx)
	if err != nil {
		return nil, err
	}
	return memory.Pair(mem, own), nil
}

// outside is mem as seen in no project: what another assistant knew is of
// none of them, and what one holds is not known outside it.
func outside(mem agent.Memory) agent.Memory {
	if m, ok := mem.(*sqlite.Store); ok {
		return m.In("")
	}
	return memory.General(mem)
}

// memoryName is a memory's collection, or Mem0 user: <prefix>-user, or a
// chat's or a project's own.
func (c *cli) memoryName(prefix string, valid func(string) bool) string {
	switch {
	case c.role != nil && c.role.Memory == "chat": // memoryDir made sure of the chat
		return ownMemory(prefix, "chat", channel.ChatOf(c.runConversation), valid)
	case c.memoryProject != "":
		return ownMemory(prefix, "project", c.memoryProject, valid)
	}
	return prefix + "-user"
}

// ownMemory is <prefix>-<of>-<id>, or, for one the server would refuse
// (valid), the same with a hash of id.
func ownMemory(prefix, of, id string, valid func(string) bool) string {
	if name := prefix + "-" + of + "-" + id; valid(name) {
		return name
	}
	sum := sha256.Sum256([]byte(id))
	return prefix + "-" + of + "-" + hex.EncodeToString(sum[:8])
}

// dropProjectMemory forgets a removed project's facts. Those on a server
// stay in its own collection, which nothing reads any more.
func (c *cli) dropProjectMemory(ctx context.Context, id string) {
	if k := c.conf().Memory.Kind; k == "mem0" || k == "chroma" {
		return
	}
	root, err := c.memoryRoot()
	if err != nil {
		return
	}
	if _, err := os.Stat(filepath.Join(root, sqlite.File)); err != nil {
		return // no memory yet
	}
	m, err := sqlite.New(root, nil)
	if err == nil {
		defer closeQuietly(m)
		err = m.DropProject(ctx, id)
	}
	if err != nil && c.log != nil {
		c.log.Warn("the project's memories not removed", "project", id, "error", describeHere(err))
	}
}

// chromaMemory is the memory memoryDir chose (the user's, or a chat's) in
// a Chroma collection of its own.
func (c *cli) chromaMemory(ctx *orpheus.Context, store memoryStore, emb agent.Embedder) (agent.Memory, error) {
	if emb == nil {
		return nil, errors.New(clierr.Usage, "memory_store chroma finds memories by meaning: give a provider a model that embeds (caps: [embed])")
	}
	res, err := c.resolver(ctx)
	if err != nil {
		return nil, err
	}
	name := c.memoryName(store.prefix(), chroma.ValidCollection)
	return chroma.New(ctx.Context(), chroma.Config{URL: store.URL, Tenant: store.Tenant, Database: store.Database,
		Collection: name, Embedder: emb, Headers: headerFunc(store.Headers, res), AllowHTTP: c.flagBool(ctx, "allow-http")})
}

// mem0Memory is the memory memoryDir chose (the user's, or a chat's)
// under a Mem0 user_id of its own. The vectors are the server's: Ringil's
// embedder is not used.
func (c *cli) mem0Memory(ctx *orpheus.Context, store memoryStore) (agent.Memory, error) {
	res, err := c.resolver(ctx)
	if err != nil {
		return nil, err
	}
	name := c.memoryName(store.prefix(), mem0.ValidUser)
	return mem0.New(ctx.Context(), mem0.Config{URL: store.URL, User: name, Raw: store.Raw,
		Headers: headerFunc(store.Headers, res), AllowHTTP: c.flagBool(ctx, "allow-http")})
}

// memoryOff: no memory here: --no-memory, or turned off in the settings
// (no_memory), which the settings' own list of memories passes by.
func (c *cli) memoryOff(ctx *orpheus.Context) bool {
	if c.managing {
		return ctx.GetGlobalFlagBool("no-memory")
	}
	return c.flagBool(ctx, "no-memory")
}

// memoryDir is where the role remembers: the user's memory, or a chat's
// own (the chat of the run's conversation); not ok for none.
func (c *cli) memoryDir(user string) (string, bool) {
	if c.noMemory {
		return "", false // the person turned it off for this chat (16/12)
	}
	if c.role == nil || c.role.Memory == "" {
		return user, true
	}
	chat := channel.ChatOf(c.runConversation)
	if c.role.Memory == "off" || chat == "" {
		return "", false // without a chat, nothing of its own to remember
	}
	return filepath.Join(user, "chats", chat), true
}

// embedder is the run's first model that embeds (the role's own, for a
// role that lists them: memories go to no other provider), with that
// provider's key; nil when none does. On Ollama it is the server's own
// API, which takes embedder's prefixes and dimensions.
func (c *cli) embedder(ctx *orpheus.Context) (agent.Embedder, error) {
	list := c.capModels(catalog.Embed)
	if len(list) == 0 {
		return nil, nil
	}
	m := list[0]
	ep, err := c.conf().Providers.At(m.Provider)
	switch {
	case err != nil:
		return nil, err
	case !providers.HearsAndSpeaks(ep.Kind):
		return nil, errors.New(clierr.Usage, m.String()+": "+ep.Name+" speaks "+ep.Kind+", which has no embedding models here")
	case ep.Ollama:
		e := c.conf().Embedder
		emb, err := ollama.NewEmbedder(ollama.Config{URL: strings.TrimSuffix(strings.TrimRight(ep.Base, "/"), "/v1"), Model: m.Model,
			QueryPrefix: e.QueryPrefix, DocumentPrefix: e.DocumentPrefix, Dimensions: e.Dimensions, AllowHTTP: c.flagBool(ctx, "allow-http")})
		if err != nil {
			return nil, err
		}
		return c.guarded(ep, m.Model).Embedder(c.filter().Embedder(emb)), nil
	}
	res, err := c.resolver(ctx)
	if err != nil {
		return nil, err
	}
	return c.endpointEmbedder(ctx, res, ep, m.Model)
}

// endpointEmbedder is model at ep, with its key, guarded.
func (c *cli) endpointEmbedder(ctx *orpheus.Context, res secrets.Resolver, ep providers.Endpoint, model string) (agent.Embedder, error) {
	emb, err := c.bareEmbedder(ctx, res, ep, model)
	if err != nil {
		return nil, err
	}
	return c.guarded(ep, model).Embedder(c.filter().Embedder(emb)), nil
}

func (c *cli) bareEmbedder(ctx *orpheus.Context, res secrets.Resolver, ep providers.Endpoint, model string) (agent.Embedder, error) {
	if ep.Kind == providers.Gemini {
		cfg := c.geminiConfig(ctx, res, ep, model)
		cfg.Dimensions = c.conf().Embedder.Dimensions
		return gemini.NewEmbedder(cfg)
	}
	inputType, hasInputType, _ := secrets.Lookup(ctx.Context(), res, "RINGIL_EMBED_INPUT_TYPE")
	return c.newEmbedder(openai.Config{
		BaseURL:   ep.Base,
		Model:     model,
		KeyFunc:   keyFunc(res, ep.KeyName),
		AllowHTTP: c.flagBool(ctx, "allow-http"),
		// Asymmetric models (NVIDIA NIM) need input_type.
		EmbedInputType: (hasInputType && strings.TrimSpace(inputType) == "1") || c.conf().EmbedInputType,
	})
}

func (c *cli) cmdMemory(ctx *orpheus.Context) error {
	m, err := c.memory(ctx)
	if err != nil || m == nil {
		return err
	}
	recs, err := m.Search(ctx.Context(), strings.Join(ctx.Positional(), " "), 1000)
	switch {
	case errors.HasCode(err, agent.ErrMemoryPartial):
		c.note(err.Error()) // which part worked, in the memory's words
	case err != nil:
		return err
	}
	if len(recs) == 0 {
		return c.line("nothing remembered")
	}
	for _, r := range recs {
		if err := c.line(fmt.Sprintf("%s  %s  %s", clean(r.ID), r.Created.Format("2006-01-02"), short(r.Content))); err != nil {
			return err
		}
	}
	return nil
}

func (c *cli) cmdMemoryRemove(ctx *orpheus.Context) error {
	ids := ctx.Positional()
	if len(ids) == 0 {
		return errors.New(clierr.Usage, "name the memories to delete (see: ringil memory)")
	}
	m, err := c.memory(ctx)
	if err != nil || m == nil {
		return err
	}
	for _, id := range ids {
		if err := m.Delete(ctx.Context(), id); err != nil {
			return err
		}
		c.note("forgot " + id)
	}
	return nil
}
