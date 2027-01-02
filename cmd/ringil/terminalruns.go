// terminalruns.go: the commands the terminal runs, once it is open
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	"path/filepath"
	"regexp"
	"slices"

	agent "github.com/agilira/ringil-agent-sdk"
)

// closedSaid answers a command while the terminal is closed.
const closedSaid = "Not run: the terminal is closed, and it is not needed for this. " +
	"list_directory, glob and grep find files, read_file and read_document read them, write_file and edit_file write them, organize_files makes folders, moves, renames, copies and zips, " +
	"edit_pdf, edit_sheet and edit_images change PDFs, workbooks and pictures. Call one of these now. Only for a job none of them does, call " + openTerminalTool + ". If the user asked for a program, a script, git or an app, its job is asked."

// closedError is that answer, or that the commands are used up.
func (o *openTo) closedError() error {
	if o.over {
		return agent.ToolError(ErrTerminal, overSaid)
	}
	return agent.ToolError(ErrTerminal, closedSaid)
}

// behindDoor puts use_terminal before bash, that runs only while it is open:
// in the user's folder when they asked to build there, else on the bench.
func (c *cli) behindDoor(sh []agent.Tool, dir string, sees bool) []agent.Tool {
	c.addCloser(c.terminal.close)
	sweepBenches()
	out := []agent.Tool{c.openTerminal()}
	if len(sh) > 0 {
		out = append(out, c.showMade([]agent.Tool{c.runPython(sees)}, dir)...)
	}
	for _, t := range c.showMade(sh, dir) {
		if t.Spec().Name == "bash" {
			t = doorBash{Tool: t, c: c, bench: c.showMade([]agent.Tool{benchBash{Tool: t, c: c}}, dir)[0]}
		}
		out = append(out, t)
	}
	return out
}

type doorBash struct {
	agent.Tool
	c     *cli
	bench agent.Tool
}

// bashIn is what is looked at of a call of bash.
type bashIn struct {
	Command     string `json:"command"`
	Background  bool   `json:"background"`
	Unsandboxed bool   `json:"unsandboxed"`
}

func (b doorBash) Call(ctx context.Context, input json.RawMessage) (agent.ToolOutput, error) {
	var in bashIn
	_ = json.Unmarshal(input, &in)
	o := b.c.terminal.view(ctx, b.c)
	if !o.open() {
		return agent.ToolOutput{}, o.closedError()
	}
	if why := b.c.notRun(&o, in); why != "" {
		return agent.ToolOutput{}, agent.ToolError(ErrTerminal, "Not run: "+why)
	}
	ctx = context.WithValue(ctx, commandKey{}, in.Command)
	if o.inFolder() || o.worksOnComputer() && in.Unsandboxed {
		return b.Tool.Call(ctx, input)
	}
	return b.bench.Call(ctx, input)
}

// commandKey keeps the command under way, for a question about where it goes.
type commandKey struct{}

func commandRun(ctx context.Context) string {
	line, _ := ctx.Value(commandKey{}).(string)
	return line
}

// terminalAsked: the user asked for the terminal, or a program, and it is open.
func (c *cli) terminalAsked(ctx context.Context) bool {
	return c.terminal != nil && c.terminal.view(ctx, c).asked
}

// notRun is why a command is not run though the terminal is open, "" where it
// is.
func (c *cli) notRun(o *openTo, in bashIn) string {
	if why := c.answered(o, in.Command); why != "" || o.inFolder() {
		return why
	}
	if o.onlyPython() && (!in.Unsandboxed || !o.mayLeave()) {
		return "this job is done in Python, and what it read and worked out is there: call " + runPythonTool + "."
	}
	return o.otherwise(in)
}

// otherwise is how a command is to be run instead, "" for as it is.
func (o *openTo) otherwise(in bashIn) string {
	switch {
	case in.Unsandboxed && !o.mayLeave():
		return "for this job commands run in the sandbox. Run it without unsandboxed."
	case !in.Unsandboxed && o.onComputer():
		return "in the sandbox this shows nothing of the user's computer. What you know of it was told when the terminal opened: if it is enough, answer the user now. Else give one command with unsandboxed true, and in reason say to the user what it does."
	case in.Background && !in.Unsandboxed:
		return "for this job commands do not run in the background. Run it without, with the timeout it needs."
	}
	return ""
}

// searches: a command looks for a text in files.
var searches = regexp.MustCompile(`\b(?:grep|egrep|fgrep|rg|awk|sed)\b`)

// asRun is command as it runs on the bench.
func (g *giver) asRun(command string) string {
	run := g.here(command)
	if at := searches.FindStringIndex(command); at != nil && g.here(command[at[0]:]) != command[at[0]:] {
		g.note("In commands the user's folder has another path: to search for its path in the text of files, use grep, the tool")
	}
	return run
}

// benchBash is bash on the bench.
type benchBash struct {
	agent.Tool
	c *cli
}

func (b benchBash) Call(ctx context.Context, input json.RawMessage) (agent.ToolOutput, error) {
	var in map[string]any
	if err := json.Unmarshal(input, &in); err != nil {
		return agent.ToolOutput{}, agent.ToolError(ErrTerminal, "The command is not one.")
	}
	command, _ := in["command"].(string)
	return b.c.onBench(ctx, command, false, func(on *bench, r *bringer) (agent.ToolOutput, error) {
		in["command"] = r.asRun(command)
		input, err := json.Marshal(in)
		if err != nil {
			return agent.ToolOutput{}, err
		}
		out, err := on.bash.Call(ctx, input)
		r.halted = stoppedSaid.MatchString(out.Content)
		return out, err
	})
}

// onBench has run work on the bench, a command that is line, or code inPython,
// with the files it is given there, and puts what it makes in the user's folder.
func (c *cli) onBench(ctx context.Context, line string, inPython bool, run func(on *bench, r *bringer) (agent.ToolOutput, error)) (agent.ToolOutput, error) {
	t := c.terminal
	on, err := t.benchOf(ctx, c)
	if err != nil {
		return agent.ToolOutput{}, err
	}
	on.mu.Lock()
	defer on.mu.Unlock()
	o := t.view(ctx, c) // now: a worker's command may have been the last
	if !o.open() {
		return agent.ToolOutput{}, o.closedError()
	}
	g := newGiver(on, c, &o)
	if err := g.fill(ctx, line); err != nil {
		return agent.ToolOutput{}, err
	}
	r := g.before(line, o.opensArchives() && !inPython) // archives are opened with commands
	r.python = inPython
	out, err := run(on, r)
	if err != nil {
		r.stopped() // halfway, or never begun: nothing of it is taken for good
		return out, err
	}
	notes := g.said() // of what it was given, before that is copied anew
	out.Content = g.theirs(out.Content) + r.after(ctx) + notes
	if r.opened { // what comes out is worked on in the user's folder, by the tools for it
		on.keep(func(rel string) bool { return on.given[rel] != nil })
	}
	out.Content += t.ran(ctx, c, inPython)
	return out, nil
}

// answered is what is said of a command on a PDF that no other way opens, or
// that a tool of ours gave the answer on, or that is not there at all.
func (c *cli) answered(o *openTo, line string) string {
	for _, p := range c.shutFiles() {
		if name := filepath.Base(p); mentionsToken(line, name) {
			return name + " cannot be opened, and is not to be looked into or repaired. Answer the user now: say that it is damaged or closed, and ask for a good copy."
		}
	}
	if !o.asked && slices.ContainsFunc(c.settledPDFs(o.run), func(name string) bool { return mentionsToken(line, name) }) {
		return "edit_pdf said why that PDF is not made lighter, and that is the answer. Give it to the user now, in your own words, with what they can do."
	}
	return c.noPDFHere(o, line)
}

// onComputer: the terminal is open for the computer itself, and no more.
func (o *openTo) onComputer() bool {
	return len(o.jobs) == 1 && o.jobs[0].free && len(o.tried) == 0
}

// shutFiles are the PDFs closed or damaged: not opened in other ways, whoever
// asks.
func (c *cli) shutFiles() []string {
	if c.ws == nil {
		return nil
	}
	return c.ws.Shut()
}

func (c *cli) settledPDFs(run string) []string {
	if c.ws == nil {
		return nil
	}
	return c.ws.Settled(run)
}
