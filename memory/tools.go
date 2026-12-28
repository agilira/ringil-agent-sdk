// tools.go: tools that let the model manage its own memory
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package memory gives an agent tools over an agent.Memory: remember,
// recall and forget. Backends are in sub-packages (memory/local).
//
// Granting these tools lets the model write what later conversations will
// see. What it stores is still recalled as reference data, never as
// instructions, so a fact planted through a hostile document cannot later
// pose as the user's or the host's wish.
package memory

import (
	"context"
	"strings"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
)

type rememberIn struct {
	About   string `json:"about,omitempty" ask:"true" enum:"person,work" desc:"person: true of the user whatever they are doing (who they are, their health and tastes, how they want every answer); it comes with every conversation. work: about one client, project, piece of work or date; it comes back only when it is about what is being done, and what is remembered in a project stays in that project. In doubt, work"`
	Content string `json:"content" desc:"One fact worth keeping across conversations: a preference, a decision, a name, a deadline"`
	ID      string `json:"id,omitempty" desc:"To correct or update a fact you remembered: its ID, as shown by recall; the new content replaces it"`
}

type recallIn struct {
	Query string `json:"query,omitempty" desc:"Words to look for; empty lists the most recent"`
	Limit int    `json:"limit,omitempty" min:"1" max:"100" desc:"How many; default 10"`
}

type forgetIn struct {
	ID string `json:"id" desc:"ID of the memory, as shown by recall"`
}

// Option changes the tools.
type Option func(*options)

type options struct {
	notes    string
	importer bool
}

// WithNotes tells the model that the details of what it remembers go in
// files under dir (a notes scope, "/memory/"): a memory stays one short
// line recall finds, pointing to its file, and many memories on one
// subject are merged into one (05/12: memory kept small however much it
// knows; the files are read only when needed).
func WithNotes(dir string) Option { return func(o *options) { o.notes = dir } }

const rememberDesc = "Keep a fact for future conversations. Store what the user would expect you to know next time (a preference, a person, a decision, a deadline, a fact about a client or a project), on your own when you learn it, without being asked; one fact per call. " +
	"When a fact changes, update it (its id) instead of adding one that contradicts it."

// WithImport tells the model that what another assistant remembers,
// pasted by the user, goes to import_memory (ImportTool), not to
// remember a fact at a time (16/12: a model saved a pasted export line by
// line).
func WithImport() Option { return func(o *options) { o.importer = true } }

// rememberText is remember's description: with notes, how the details
// are kept; with the import, where a pasted memory goes.
func rememberText(o options) string {
	desc := rememberDesc
	if o.importer {
		desc += " When the user pastes what another assistant remembers about them, use " + ImportToolName + " instead."
	}
	if o.notes == "" {
		return desc
	}
	return desc + " Keep each memory one short line. When a subject needs details (a client, a project, a person), write them in a Markdown file under " + o.notes +
		" with the notes tool and keep one memory for the subject: it is what recall finds, so it names the subject and the words someone would ask about (people, places, topics) and points to the file, e.g. " +
		"\"Ferretti Srl, client: Marco Bellini, Giulia Neri, maintenance contract, plants; details in " + o.notes + "ferretti-srl.md\". " +
		"When you move facts into a file, update the subject's memory with them and forget the memories the file now holds. Read a file when its subject comes up."
}

// Tools returns remember, recall and forget over m.
func Tools(m agent.Memory, opts ...Option) []agent.Tool {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	return []agent.Tool{
		agent.NewTool("remember", rememberText(o),
			func(ctx context.Context, in rememberIn) (string, error) {
				if in.ID != "" {
					return update(ctx, m, in)
				}
				rec, err := m.Put(ctx, agent.MemoryRecord{Content: in.Content, Always: in.About == "person"})
				if err != nil {
					return "", err
				}
				return "Remembered as " + rec.ID + ".", nil
			}, agent.Internal()), // the agent's own memory: it remembers without asking, as assistants do
		agent.NewTool("recall", "Search what you remembered in earlier conversations.",
			func(ctx context.Context, in recallIn) (string, error) {
				limit := in.Limit
				if limit == 0 {
					limit = 10
				}
				recs, err := m.Search(ctx, in.Query, limit)
				if err != nil && !errors.HasCode(err, agent.ErrMemoryPartial) {
					return "", err
				}
				return format(recs), nil
			}, agent.ReadOnly()),
		agent.NewTool("forget", "Delete a remembered fact that is wrong or no longer wanted.",
			func(ctx context.Context, in forgetIn) (string, error) {
				if err := m.Delete(ctx, in.ID); err != nil {
					return "", err
				}
				return "Forgotten.", nil
			}, agent.Destructive(), agent.Internal()), // its own memory, as remember: what it forgets is shown in the chat, not asked (05/12)
	}
}

// updater is a memory that changes a fact in place: it stays whose it
// was, a project's or nobody's (28/12, audit: one corrected in a project
// became the project's); always, when said, whether it is about the person.
type updater interface {
	Update(ctx context.Context, id, content string, always *bool) (agent.MemoryRecord, error)
}

// update replaces the fact in.ID with in.Content. An ID that names no
// memory is refused, so an ID the model made up never becomes a fact of
// its own beside the old one (audit 05/12).
func update(ctx context.Context, m agent.Memory, in rememberIn) (string, error) {
	content := agent.MemoryText(in.Content)
	if err := agent.CheckMemoryRecord(agent.MemoryRecord{ID: in.ID, Content: content}); err != nil {
		return "", err // checked before the old one goes
	}
	var always *bool
	if in.About != "" {
		is := in.About == "person"
		always = &is
	}
	rec, err := changed(ctx, m, in.ID, content, always)
	if errors.HasCode(err, agent.ErrMemoryNotFound) {
		return "", agent.ToolError(agent.ErrMemoryNotFound, "No memory with that ID: find it with recall, or remember the fact without an id.")
	}
	if err != nil {
		return "", err
	}
	return "Updated, now " + rec.ID + ".", nil
}

// changed is the fact changed; where the memory has no Update, the old
// one goes, then the new one is stored: every backend can delete, not
// every one can read by ID.
func changed(ctx context.Context, m agent.Memory, id, content string, always *bool) (agent.MemoryRecord, error) {
	if u, ok := m.(updater); ok {
		return u.Update(ctx, id, content, always)
	}
	if err := m.Delete(ctx, id); err != nil {
		return agent.MemoryRecord{}, err
	}
	return m.Put(ctx, agent.MemoryRecord{Content: content, Always: always != nil && *always})
}

func format(recs []agent.MemoryRecord) string {
	if len(recs) == 0 {
		return "Nothing remembered matches."
	}
	var b strings.Builder
	for _, r := range recs {
		// one line each: a fact written on several would read as more,
		// one starting "[x]" as a fact of its own (audit 05/12)
		b.WriteByte('[')
		b.WriteString(r.ID)
		b.WriteString("] ")
		b.WriteString(strings.Join(strings.Fields(r.Content), " "))
		b.WriteString(" (")
		b.WriteString(r.Created.Format("2006-01-02"))
		b.WriteString(")\n")
	}
	return b.String()
}
