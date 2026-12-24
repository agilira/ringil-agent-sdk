// heldrules.go: rules a command leaves, not followed until the user says so
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/dirs"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/project"
	"github.com/agilira/ringil-agent-sdk/rules"
)

// A rules file (AGENTS.md, CLAUDE.md, .cursor/rules) tells every chat of
// its folder what to do. The file tools ask before they write one; a
// command makes a new one without a question, on the word of whatever the
// agent has read (audit 24/12). Such a file stays where it is, for a
// repository's git pull may have brought it, but is not followed: until
// the user allows it to be written, or changes it.

// heldMu guards the file of the rules held, one for all the runs.
var heldMu sync.Mutex

// rulesAllowed marks the text the user said yes to, by its hash: another
// text at that path is another yes (audit 24/12).
func rulesAllowed(text string) string { return fmt.Sprintf("allowed %x", sha256.Sum256([]byte(text))) }

// heldLink marks a link: what it leads to a command may write at any
// time, so it is never followed.
const heldLink = "link"

func (c *cli) heldFile() (string, error) {
	if c.dataDir == nil {
		return "", os.ErrNotExist
	}
	dir, err := c.dataDir()
	return filepath.Join(dir, "held-rules.json"), err
}

// heldRules are the texts of the rules held, by path.
func (c *cli) heldRules() map[string]string {
	held := map[string]string{}
	if at, err := c.heldFile(); err == nil {
		if data, err := os.ReadFile(at); err == nil { // #nosec G304 -- the app's own file
			_ = json.Unmarshal(data, &held)
		}
	}
	return held
}

// changeHeld changes the rules held.
func (c *cli) changeHeld(change func(held map[string]string)) error {
	heldMu.Lock()
	defer heldMu.Unlock()
	at, err := c.heldFile()
	if err != nil {
		return err
	}
	held := c.heldRules()
	change(held)
	if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
		return err
	}
	return writeAtomic(at, []byte(saidJSON(held)), 0o600)
}

// rulesKey is a rules file's path, its folder resolved and itself not: a
// link is held as the link it is.
func rulesKey(p string) string {
	return filepath.Join(pathsec.Real(filepath.Dir(p)), filepath.Base(p))
}

// notFollowed: the rules file at p is held as it is now.
func (c *cli) notFollowed() func(p, text string) bool {
	held := c.heldRules()
	return func(p, text string) bool {
		was, ok := held[rulesKey(p)]
		return ok && (was == text || was == heldLink)
	}
}

// allowRules: the user said yes to p being written as it is now.
func (c *cli) allowRules(p string) {
	data, err := os.ReadFile(p) // #nosec G304 -- the file the user just allowed
	if err != nil {
		return
	}
	text := strings.TrimSpace(string(data))
	for at, is := range c.rulesIn(filepath.Dir(p)) { // as it is loaded, when it is
		if at == rulesKey(p) {
			text = is
		}
	}
	_ = c.changeHeld(func(held map[string]string) { held[rulesKey(p)] = rulesAllowed(text) }) // not kept: held, and asked again
}

// rulesIn are the rules files there are in dir, the project folders
// inside it too.
func (c *cli) rulesIn(dir string) map[string]string {
	all := []string{dir}
	made := map[string]bool{}
	for _, p := range c.allProjects() {
		if at := pathsec.Real(p.Folder); dirs.Within(at, pathsec.Real(dir)) {
			all = append(all, p.Folder)
			made[at] = project.OwnMap(p.Folder)
		}
	}
	found := map[string]string{}
	for _, d := range all {
		for _, f := range rules.Load(rules.Config{Dir: d, MaxTotal: 1 << 30}) {
			key := rulesKey(f.Path)
			if filepath.Base(key) != project.AgentsFile || !made[filepath.Dir(key)] {
				found[key] = f.Text
			}
		}
	}
	return found
}

// rulesHolding is bash, the rules files that appear while it runs held.
type rulesHolding struct {
	agent.Tool
	c     *cli
	dir   string
	known map[string]string // there before the first command, and as they were before this one
}

// holdRules wraps the commands' tools, which run in dir.
func (c *cli) holdRules(tools []agent.Tool, dir string) ([]agent.Tool, func()) {
	h := rulesHolding{c: c, dir: dir, known: c.rulesIn(dir)}
	out := make([]agent.Tool, len(tools))
	for i, t := range tools {
		out[i] = rulesHolding{Tool: t, c: c, dir: dir, known: h.known}
	}
	return out, func() { // the paths new since then: a text changed since the last command may be the user's
		h.known = h.asNow()
		h.hold()
	}
}

// heldAs is what is kept of the rules at p to hold them.
func heldAs(p, text string) string {
	if info, err := os.Lstat(p); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return heldLink
	}
	return text
}

// asNow are the rules there before, with the texts they have now; one
// that is gone is new when it comes back.
func (h rulesHolding) asNow() map[string]string {
	now, out := h.c.rulesIn(h.dir), map[string]string{}
	for p := range h.known {
		if text, ok := now[p]; ok {
			out[p] = text
		}
	}
	return out
}

func (h rulesHolding) Call(ctx context.Context, input json.RawMessage) (agent.ToolOutput, error) {
	h.known = h.asNow() // the user may have changed them since
	out, err := h.Tool.Call(ctx, input)
	if made := h.hold(); len(made) > 0 && err == nil {
		out.Content += "\n[New here and not followed, for no one but a command wrote it: " + strings.Join(made, ", ") +
			". It holds rules for every chat of this folder: if the user asked for them, write the file with write_file, which asks for their yes.]"
	}
	return out, err
}

// hold keeps from being followed the rules new since the first command, or
// that this one changed (through a link to them, audit 24/12),
// and answers those it had not held yet.
func (h rulesHolding) hold() []string {
	if h.c.unasked() {
		return nil // the user asked for no questions
	}
	found := h.c.rulesIn(h.dir)
	maps.DeleteFunc(found, func(p, text string) bool {
		was, ok := h.known[p]
		return ok && was == text
	})
	if len(found) == 0 {
		return nil
	}
	var made []string
	_ = h.c.changeHeld(func(held map[string]string) {
		for p, text := range found {
			if as := heldAs(p, text); held[p] != rulesAllowed(text) && held[p] != as {
				held[p], made = as, append(made, filepath.Base(p))
			}
		}
	})
	slices.Sort(made)
	return made
}
