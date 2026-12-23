// memory.go: what the agent remembers across conversations
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus/pkg/orpheus"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/catalog"
	"github.com/agilira/ringil-agent-sdk/channel"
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
		return nil, errors.Wrap(err, ErrUsage, "no user config directory; use --no-memory")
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

// chatCollection is a chat's collection, or Mem0 user: <prefix>-chat-<chat>,
// or, for a chat whose name the server would refuse (valid), the same with
// a hash of it.
func chatCollection(prefix, chat string, valid func(string) bool) string {
	if name := prefix + "-chat-" + chat; valid(name) {
		return name
	}
	sum := sha256.Sum256([]byte(chat))
	return prefix + "-chat-" + hex.EncodeToString(sum[:8])
}

// chromaMemory is the memory memoryDir chose (the user's, or a chat's) in
// a Chroma collection of its own.
func (c *cli) chromaMemory(ctx *orpheus.Context, store memoryStore, emb agent.Embedder) (agent.Memory, error) {
	if emb == nil {
		return nil, errors.New(ErrUsage, "memory_store chroma finds memories by meaning: give a provider a model that embeds (caps: [embed])")
	}
	res, err := c.resolver(ctx)
	if err != nil {
		return nil, err
	}
	name := store.prefix() + "-user"
	if c.role != nil && c.role.Memory == "chat" { // memoryDir made sure of the chat
		name = chatCollection(store.prefix(), channel.ChatOf(c.runConversation), chroma.ValidCollection)
	}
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
	name := store.prefix() + "-user"
	if c.role != nil && c.role.Memory == "chat" { // memoryDir made sure of the chat
		name = chatCollection(store.prefix(), channel.ChatOf(c.runConversation), mem0.ValidUser)
	}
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
	ep, err := c.conf().endpointNamed(m.provider)
	switch {
	case err != nil:
		return nil, err
	case !hearsAndSpeaks(ep.kind):
		return nil, errors.New(ErrUsage, m.String()+": "+ep.name+" speaks "+ep.kind+", which has no embedding models here")
	case ep.ollama:
		e := c.conf().Embedder
		emb, err := ollama.NewEmbedder(ollama.Config{URL: strings.TrimSuffix(strings.TrimRight(ep.base, "/"), "/v1"), Model: m.model,
			QueryPrefix: e.QueryPrefix, DocumentPrefix: e.DocumentPrefix, Dimensions: e.Dimensions, AllowHTTP: c.flagBool(ctx, "allow-http")})
		if err != nil {
			return nil, err
		}
		return c.guarded(ep, m.model).Embedder(c.filter().Embedder(emb)), nil
	}
	res, err := c.resolver(ctx)
	if err != nil {
		return nil, err
	}
	return c.endpointEmbedder(ctx, res, ep, m.model)
}

// endpointEmbedder is model at ep, with its key, guarded.
func (c *cli) endpointEmbedder(ctx *orpheus.Context, res secrets.Resolver, ep endpoint, model string) (agent.Embedder, error) {
	emb, err := c.bareEmbedder(ctx, res, ep, model)
	if err != nil {
		return nil, err
	}
	return c.guarded(ep, model).Embedder(c.filter().Embedder(emb)), nil
}

func (c *cli) bareEmbedder(ctx *orpheus.Context, res secrets.Resolver, ep endpoint, model string) (agent.Embedder, error) {
	if ep.kind == providerGemini {
		cfg := c.geminiConfig(ctx, res, ep, model)
		cfg.Dimensions = c.conf().Embedder.Dimensions
		return gemini.NewEmbedder(cfg)
	}
	inputType, hasInputType, _ := secrets.Lookup(ctx.Context(), res, "RINGIL_EMBED_INPUT_TYPE")
	return c.newEmbedder(openai.Config{
		BaseURL:   ep.base,
		Model:     model,
		KeyFunc:   keyFunc(res, ep.keyName),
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
		return errors.New(ErrUsage, "name the memories to delete (see: ringil memory)")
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
