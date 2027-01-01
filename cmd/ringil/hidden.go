// hidden.go: the person's keys never reach a model
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"

	goerrors "github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/redact"
)

// hiding keeps API keys, passwords and private keys from the models (23/12:
// a key was the name of a file in the person's home, and listing it gave it
// away). Three places, one filter:
//
//   - every model's client (newModel, the embedders): whatever is sent, from
//     wherever it came, passes the filter, a title's and a worker's too;
//   - whatever a conversation records (Hooks.Record), and what a run says
//     of a tool's result and of the person's message;
//   - write_file and edit_file, the only way back: a mark becomes its key
//     again in the file that has it, or where the person asks for one they
//     typed in this chat. Never in a command, a web page or a message.
type hiding struct {
	keyFile func() (string, error)
	once    sync.Once
	filter  *redact.Filter
	mu      sync.Mutex
	typed   map[string][]string // by conversation, in memory alone
	order   []string
}

// Bounds of what is kept of the keys typed.
const (
	maxTypedChats = 64
	maxTyped      = 16
)

// newHiding is a filter whose marks stay the same as long as the file
// keyFile names: a chat of yesterday keeps its marks good.
func newHiding(keyFile func() (string, error)) *hiding {
	return &hiding{keyFile: keyFile, typed: map[string][]string{}}
}

// filter is the process's filter.
func (c *cli) filter() *redact.Filter {
	h := c.hiding()
	h.once.Do(func() {
		if key, ok := h.key(); ok {
			h.filter = redact.WithKey(key)
			return
		}
		h.filter = redact.New() // marks good until ringil ends
	})
	return h.filter
}

const markKeySize = 32

// key reads the marks' key, made the first time, or again when what is
// there is no key (the disk was full).
func (h *hiding) key() ([]byte, bool) {
	path, err := h.keyFile()
	if err != nil || os.MkdirAll(filepath.Dir(path), 0o700) != nil {
		return nil, false
	}
	if key, ok := readMarkKey(path); ok {
		return key, true
	}
	if err := makeMarkKey(path); err != nil {
		return nil, false
	}
	return readMarkKey(path)
}

func readMarkKey(path string) ([]byte, bool) {
	key, err := os.ReadFile(path) // #nosec G304 G703 -- our own data directory
	return key, err == nil && len(key) == markKeySize
}

// makeMarkKey puts a new key at path, whole from the first moment it is
// there: of two ringils that start together, one makes it.
func makeMarkKey(path string) error {
	f, err := os.CreateTemp(filepath.Dir(path), "marks-*.tmp") // 0600
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }() // #nosec G703 -- the file made above
	key := make([]byte, markKeySize)
	_, _ = rand.Read(key) // never fails (crypto/rand)
	_, err = f.Write(key)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err := os.Link(f.Name(), path); err == nil {
		return nil
	}
	if _, ok := readMarkKey(path); ok {
		return nil // the other's
	}
	return os.Rename(f.Name(), path) // #nosec G703 -- our own data directory
}

// keep remembers a text of conversation chat that holds keys.
func (h *hiding) keep(chat, text string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, known := h.typed[chat]; !known {
		if len(h.order) >= maxTypedChats {
			delete(h.typed, h.order[0])
			h.order = h.order[1:]
		}
		h.order = append(h.order, chat)
	}
	h.typed[chat] = lastOf(append(h.typed[chat], text))
}

func lastOf(list []string) []string { return list[max(0, len(list)-maxTyped):] }

func (h *hiding) of(chat string) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.typed[chat])
}

// hiding is shared by a process's runs (newCLI; a cli made by hand in a
// test has its own).
func (c *cli) hiding() *hiding {
	if c.hidden == nil {
		c.hidden = newHiding(func() (string, error) { return "", os.ErrNotExist })
	}
	return c.hidden
}

// markKeyFile is where the marks' key is kept, in ringil's data.
func (c *cli) markKeyFile() (string, error) {
	dir, err := c.dataDir()
	return filepath.Join(dir, "marks.key"), err
}

// hideTyped hides the keys in the person's message, after their own hook
// and before it is recorded, and remembers them for a file they ask for.
func (c *cli) hideTyped(next func(context.Context, agent.Message) (agent.Message, error)) func(context.Context, agent.Message) (agent.Message, error) {
	return func(ctx context.Context, in agent.Message) (agent.Message, error) {
		if next != nil {
			var err error
			if in, err = next(ctx, in); err != nil {
				return in, c.hideError(err)
			}
		}
		if text := in.Text(); !in.Notice() && len(redact.Find(text)) > 0 {
			c.keepTyped(text)
		}
		return c.filter().Message(in), nil
	}
}

// hideError is err without the keys its text names (a hook that says what
// it found).
func (c *cli) hideError(err error) error {
	text, hid := c.filter().Text(err.Error())
	if !hid {
		return err
	}
	code := errHookBlocked
	var coded *goerrors.Error
	if errors.As(err, &coded) {
		code = coded.ErrorCode()
		text, _ = c.filter().Text(coded.UserMessage())
	}
	return agent.ToolError(code, text)
}

// record is Hooks.Record. What the model wrote for the person stays as they
// read it: it was given no key, and one it made up (a new password) is
// theirs to keep, and to have in a file.
func (c *cli) record(m agent.Message) agent.Message {
	if m.Role != agent.RoleAssistant {
		return c.filter().Message(m)
	}
	said := slices.Clone(m.Parts)
	for i := range said {
		if said[i].Type == agent.PartReasoning {
			continue
		}
		if len(redact.Find(said[i].Text)) > 0 {
			c.keepTyped(said[i].Text)
		}
		said[i].Text = c.filter().Known(said[i].Text)
	}
	m = c.filter().Message(m)
	for i := range said {
		m.Parts[i].Text = said[i].Text
	}
	return m
}

// noMarks refuses a command with a mark in it, which would write the mark
// where the key is.
func (c *cli) noMarks(next func(context.Context, agent.ToolCall, agent.ToolSpec) (agent.ToolCall, error)) func(context.Context, agent.ToolCall, agent.ToolSpec) (agent.ToolCall, error) {
	return func(ctx context.Context, call agent.ToolCall, spec agent.ToolSpec) (agent.ToolCall, error) {
		if (call.Name == "bash" || call.Name == runPythonTool) && redact.HasMark(string(call.Input)) {
			return call, agent.ToolError(clierr.Usage, "Not run: the command has a [hidden-key:...] in it, which only stands for a key and would be used as it is. "+
				"To change a file that holds a key, use edit_file or write_file: they put the key back. A command that needs a key must read it from its file.")
		}
		if next == nil {
			return call, nil
		}
		out, err := next(ctx, call, spec)
		if err != nil {
			err = c.hideError(err)
		}
		return out, err
	}
}

func (c *cli) keepTyped(text string) {
	if c.runConversation == "" {
		c.typedMu.Lock()
		c.typed = lastOf(append(c.typed, text))
		c.typedMu.Unlock()
		return
	}
	c.hiding().keep(c.runConversation, text)
}

// hideResults hides the keys in a tool's result, after the person's hook.
func (c *cli) hideResults(next func(context.Context, agent.ToolCall, agent.ToolResult) agent.ToolResult) func(context.Context, agent.ToolCall, agent.ToolResult) agent.ToolResult {
	return func(ctx context.Context, call agent.ToolCall, res agent.ToolResult) agent.ToolResult {
		if next != nil {
			res = next(ctx, call, res)
		}
		return c.filter().Result(res)
	}
}

// reveal is files.Config.Reveal: the keys of the file itself, and those
// the person typed in this chat.
func (c *cli) reveal(text, file string) (string, bool) {
	if !redact.HasMark(text) {
		return text, true
	}
	c.typedMu.Lock()
	typed := slices.Clone(c.typed)
	c.typedMu.Unlock()
	from := append([]string{file}, typed...)
	if c.runConversation != "" {
		from = append(from, c.hiding().of(c.runConversation)...)
	}
	return c.filter().Restore(text, from...)
}
