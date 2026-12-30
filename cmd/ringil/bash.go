// bash.go: the bash tool in the CLI
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"

	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus/pkg/orpheus"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/dirs"
	"github.com/agilira/ringil-agent-sdk/egress"
	"github.com/agilira/ringil-agent-sdk/tools/bash"
)

// bashTool runs commands in the first workspace directory; the others
// are readable. Network domains are allowed by --allow-domains or asked
// about (openNetwork); commands outside the sandbox and dangerous ones are confirmed.
func (c *cli) bashTool(ctx *orpheus.Context, dirs []string) ([]agent.Tool, error) {
	box, err := c.newSandbox()
	if err != nil {
		box = nil // the tool finds none either: every command is confirmed
	}
	cfg := bash.Config{
		Dir:     dirs[0],
		Sandbox: box,
		Read:    slices.Concat(bash.ReadDefaults(), dirs[1:], c.links),
		Proxy:   c.network,
		Confirm: c.confirmCommand,
		// ringil.yaml and active instructions stay read-only in the sandbox too.
		Protected: bashProtected(dirs[0], c.protectedFiles(ctx)),
		Kept:      func(ctx context.Context) []string { return append(c.sentFolders(), c.otherFolders(ctx)...) },
		Parts:     c.parts,
	}
	if c.movable() && c.ws != nil {
		cfg.Start = c.ws.Start // the work begun (14/12)
	}
	if base, err := c.configDir(); err == nil {
		cfg.Never = []string{filepath.Join(base, "ringil")}
	}
	cfg.Never = append(cfg.Never, c.keptDirs()...) // what the project knows comes in its context
	sh, err := bash.New(cfg)
	if err != nil {
		return nil, err
	}
	// Its background commands end with the session or the server's run,
	// checked (audit 21/11: they outlived both).
	held, atEnd := c.holdRules(sh.Tools(), dirs[0])
	c.addCloser(func() error {
		err := sh.Close()
		atEnd() // what a background command left
		return err
	})
	return held, nil
}

func bashProtected(dir string, extra []string) []string {
	out := slices.Clone(protectedPatterns)
	base := absReal(dir)
	for _, p := range extra {
		target := absReal(p)
		if !dirs.Within(target, base) {
			continue
		}
		if rel, err := filepath.Rel(base, target); err == nil && rel != "." {
			out = append(out, filepath.ToSlash(rel))
		}
	}
	return out
}

func splitList(s string) []string {
	var out []string
	for _, f := range strings.Split(s, ",") {
		if f = strings.TrimSpace(f); f != "" {
			out = append(out, f)
		}
	}
	return out
}

// confirmCommand asks about a command outside the sandbox or a dangerous
// one: in the terminal, or under serve through the API.
func (c *cli) confirmCommand(ctx context.Context, req bash.Request) (bool, error) {
	if _, decided := c.triggerAllowed("bash"); decided {
		// a trigger's runs run commands in the sandbox only: no one sees the others
		return false, agent.ToolError(bash.ErrRefused, "Not run: this command needs the user's approval, and there is no one to ask now. Do the work without it, or say what is missing.")
	}
	if c.unasked() {
		return true, nil
	}
	if checking(ctx) {
		c.note("a check may not ask to run commands: refused")
		return false, nil
	}
	if c.server != nil {
		input, err := json.Marshal(map[string]any{"command": req.Command, "reason": req.Reason, "why": req.Why, "explanation": req.Explanation})
		if err != nil {
			return false, err
		}
		return c.yesTo(ctx, agent.ToolCall{ID: "bash-" + rand.Text()[:8], Name: "bash_" + string(req.Reason), Input: input})
	}
	if !c.holdTerminal(ctx) {
		return false, ctx.Err()
	}
	defer c.askMu.Unlock()
	return c.confirm(ctx, commandPrompt(ctx, req)+"  Allow? [y/N] ")
}

func commandPrompt(ctx context.Context, req bash.Request) string {
	q := "\n  ! " + asker(ctx) + " wants to run:\n      " + clean(req.Command) + "\n"
	if req.Reason == bash.Unsandboxed {
		q += "    outside the sandbox, with your rights"
		if req.Explanation != "" {
			q += " (" + clean(req.Explanation) + ")"
		}
		q += ".\n"
	}
	for _, w := range req.Why {
		q += "    " + w + ".\n"
	}
	return q
}

// openNetwork makes the egress proxy the agent's commands and its skills'
// scripts share: a domain is asked about once, whichever needs it.
func (c *cli) openNetwork(ctx *orpheus.Context) (err error) {
	c.network, err = egress.New(egress.Config{Allow: splitList(c.flagString(ctx, "allow-domains")), Ask: c.askDomain})
	return err
}

// askDomain asks whether a command or a script may reach a domain.
func (c *cli) askDomain(ctx context.Context, host string) (bool, error) {
	if _, decided := c.triggerAllowed(""); decided {
		// An error, not a no: a no is kept, and the user never answered.
		return false, errors.New(ErrUsage, "a trigger's run reaches only --allow-domains")
	}
	if c.unasked() {
		return true, nil
	}
	if checking(ctx) {
		c.note("a check may not ask for network access: " + clean(host) + " refused")
		// An error, not a no: a no is kept, and the user never answered.
		return false, errors.New(ErrUsage, "a check may not ask for network access")
	}
	if c.server != nil {
		input, err := json.Marshal(map[string]string{"domain": host})
		if err != nil {
			return false, err
		}
		return c.yesTo(ctx, agent.ToolCall{ID: "net-" + rand.Text()[:8], Name: "network_domain", Input: input})
	}
	if !c.holdTerminal(ctx) {
		return false, ctx.Err()
	}
	defer c.askMu.Unlock()
	return c.confirm(ctx, "\n  ! A command or script run by "+strings.ToLower(asker(ctx))+" wants to reach "+clean(host)+" — allow it for this session? [y/N] ")
}
