// bash.go: the bash tool in the CLI
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus/pkg/orpheus"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/dirs"
	"github.com/agilira/ringil-agent-sdk/egress"
	"github.com/agilira/ringil-agent-sdk/pathsec"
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
	if c.unasked() || c.convertsNow(ctx, req) {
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

// converts is LibreOffice turning documents into another format, and no more.
var converts = regexp.MustCompile(`^\s*(?:soffice|libreoffice)((?:\s+(?:--headless|--norestore|--nologo|--convert-to\s+[\w:]+|--outdir\s+(?:"[^"]*"|'[^']*'|[^\s"'-][^\s"']*)|"[^"-][^"]*"|'[^'-][^']*'|[^\s"'-][^\s"']*))+)\s*$`)

// convertsNow: the command turns a document into the PDF asked for, in the job for
// it. LibreOffice does not run in the sandbox: that is no reason to ask.
func (c *cli) convertsNow(ctx context.Context, req bash.Request) bool {
	if req.Reason != bash.Unsandboxed || len(req.Why) != 0 || c.terminal == nil {
		return false
	}
	inputs, outdirs, ok := convertPaths(req.Command)
	if !ok {
		return false
	}
	o := c.terminal.view(ctx, c)
	return !o.asked && !o.worksOnComputer() && o.mayLeave() && o.bench.runsIn(req.Dir) && o.bench.holdsPlain(inputs, outdirs)
}

// holdsPlain: nothing on the way to those paths is a link, and the inputs that
// are there are files.
func (b *bench) holdsPlain(inputs, outdirs []string) bool {
	linked := func(rel string) bool { return !noSymlinkPath(b.root, rel) }
	noFile := func(rel string) bool {
		info, err := b.root.Lstat(filepath.FromSlash(rel))
		return err == nil && !info.Mode().IsRegular()
	}
	return !slices.ContainsFunc(slices.Concat(inputs, outdirs), linked) && !slices.ContainsFunc(inputs, noFile)
}

// runsIn: a command started in dir runs on the bench.
func (b *bench) runsIn(dir string) bool {
	return b != nil && b.root != nil && pathsec.Real(dir) == b.dir
}

// onlyConverts: command is one call of LibreOffice that converts documents.
func onlyConverts(command string) bool {
	_, _, ok := convertPaths(command)
	return ok
}

// oneConversion: command is one call of LibreOffice that converts, with nothing
// in it for the shell.
func oneConversion(command string) bool {
	return !strings.ContainsAny(command, "\n;&|<>$`\\(){}~*?[]#!") && !strings.Contains(command, "://") &&
		strings.Contains(command, "--convert-to") && converts.MatchString(command)
}

// convertPaths parses a single LibreOffice conversion command, validating that
// no shell metacharacters, absolute paths, or parent traversals appear, and
// returns its relative input and --outdir paths.
func convertPaths(command string) (inputs, outdirs []string, ok bool) {
	if !oneConversion(command) {
		return nil, nil, false
	}
	to := &inputs
	for _, word := range convertWords.FindAllString(converts.FindStringSubmatch(command)[1], -1) {
		if word[0] == '"' || word[0] == '\'' {
			word = word[1 : len(word)-1]
		}
		switch {
		case convertFlag.MatchString(word):
		case word == "--outdir":
			to = &outdirs // the next word
		case !isLocalConvertPath(word):
			return nil, nil, false
		default:
			*to = append(*to, word)
			to = &inputs
		}
	}
	return inputs, outdirs, len(inputs) > 0
}

// convertWords are the words of a command converts matches, each format with
// its option.
var convertWords = regexp.MustCompile(`--convert-to\s+[\w:]+|"[^"]*"|'[^']*'|[^\s"']+`)

// convertFlag is one of them that is no path, nor comes before one.
var convertFlag = regexp.MustCompile(`^--(?:headless|norestore|nologo|convert-to\s.*)$`)

func isLocalConvertPath(arg string) bool {
	if arg == "" || filepath.IsAbs(arg) || strings.HasPrefix(arg, "/") || strings.HasPrefix(arg, `\`) {
		return false
	}
	return filepath.IsLocal(filepath.FromSlash(arg))
}

// noSymlinkPath reports whether rel inside root exists without traversing or
// ending at a symbolic link (or does not exist yet without traversing one).
func noSymlinkPath(root *os.Root, rel string) bool {
	clean := filepath.Clean(filepath.FromSlash(rel))
	if clean == "." {
		return true
	}
	cur := ""
	for part := range strings.SplitSeq(clean, string(filepath.Separator)) {
		if part == "" || part == "." {
			continue
		}
		if cur == "" {
			cur = part
		} else {
			cur = filepath.Join(cur, part)
		}
		info, err := root.Lstat(cur)
		if err != nil {
			return os.IsNotExist(err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return false
		}
	}
	return true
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

// packagePlaces are where the pieces of Python and Node come from: with the
// terminal open for what the user asked, they are a step of it, and not asked
// about (31/12: a logo asked for with Python stopped there).
var packagePlaces = map[string]bool{"pypi.org": true, "files.pythonhosted.org": true, "registry.npmjs.org": true}

// askDomain asks whether a command or a script may reach a domain.
func (c *cli) askDomain(ctx context.Context, host string) (bool, error) {
	if _, decided := c.triggerAllowed(""); decided {
		// An error, not a no: a no is kept, and the user never answered.
		return false, errors.New(clierr.Usage, "a trigger's run reaches only --allow-domains")
	}
	if c.unasked() {
		return true, nil
	}
	if packagePlaces[host] && c.terminalAsked(ctx) {
		return true, nil
	}
	if checking(ctx) {
		c.note("a check may not ask for network access: " + clean(host) + " refused")
		// An error, not a no: a no is kept, and the user never answered.
		return false, errors.New(clierr.Usage, "a check may not ask for network access")
	}
	if c.server != nil {
		input, err := json.Marshal(map[string]string{"domain": host, "for_the_command": commandRun(ctx)})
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
