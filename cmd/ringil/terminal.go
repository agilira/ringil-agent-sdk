// terminal.go: the terminal opens only for what no tool does
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	"maps"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/dirs"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/tools/files"
)

const openTerminalTool = "use_terminal"

// ErrTerminal: a command is not run, the terminal not being open for it.
const ErrTerminal errors.ErrorCode = "TERMINAL_CLOSED"

// maxLastTry is how many commands may be run on a file a tool of ours cannot
// work on: with no bound a model went on for twenty (31/12).
const maxLastTry = 6

// maxTries is how many times in a request it opens so.
const maxTries = 3

// terminal is where the terminal is open, by the request of the user it is
// for (agent.RootRunID): the agent and its workers have the same. It is closed
// at each new one.
type terminal struct {
	mu    sync.Mutex
	runs  map[string]*openTo
	order []string

	noPython atomic.Bool // Ringil's does not start on this computer
}

// openTo is what the terminal is open to in a request.
type openTo struct {
	run   string
	asked bool // the user asked for it, and it works on all there is
	aside bool // on the bench: they asked for a program that works on files, not to build
	jobs  []*work
	own   bool // Ringil's Python is there for the jobs done in it
	// noPython: and it does not start (terminal.noPython)
	noPython bool
	files    map[string]bool // named, by their paths
	tried    map[string]bool // those a tool of ours could not work on
	left     int             // the commands left for tried
	spent    map[string]bool // the files whose commands are used up
	tries    int             // how many times it was opened for tried
	runs     int             // the commands run aside, for the program asked for
	over     bool            // and they were too many: not opened for it again
	bench    *bench          // where the jobs' commands work; nil before the first
}

// maxRuns is how many requests are remembered: a long session's old ones are
// over.
const maxRuns = 32

// of is the request's openTo, made at its first look.
func (t *terminal) of(ctx context.Context, c *cli) *openTo {
	id := agent.RootRunID(ctx)
	if o := t.runs[id]; o != nil {
		return o
	}
	if t.runs == nil {
		t.runs = map[string]*openTo{}
	}
	o := &openTo{run: id, files: map[string]bool{}, tried: map[string]bool{}, spent: map[string]bool{}}
	if said := c.wantsTerminal(ctx); said != "" {
		o.asked, o.aside = true, c.worksOnFiles(said)
	}
	t.runs[id], t.order = o, append(t.order, id)
	t.clear(id)
	if len(t.order) > maxRuns {
		old := t.runs[t.order[0]]
		var evict *bench
		if old != nil {
			evict, old.bench = old.bench, nil
		}
		delete(t.runs, t.order[0])
		t.order = t.order[1:]
		if evict != nil {
			if evict.mu.TryLock() {
				_ = evict.close()
				evict.mu.Unlock()
			} else {
				go func() {
					evict.mu.Lock()
					_ = evict.close()
					evict.mu.Unlock()
				}()
			}
		}
	}
	return o
}

func (o *openTo) open() bool {
	return o.asked || len(o.jobs) > 0 || len(o.tried) > 0
}

// inFolder: commands work in the user's folder itself.
func (o *openTo) inFolder() bool { return o.asked && !o.aside }

// view is a copy of what is open, for one command.
func (t *terminal) view(ctx context.Context, c *cli) openTo {
	t.mu.Lock()
	defer t.mu.Unlock()
	o := *t.of(ctx, c)
	o.noPython = t.noPython.Load()
	o.jobs, o.files, o.tried = slices.Clone(o.jobs), maps.Clone(o.files), maps.Clone(o.tried)
	return o
}

// clear takes away the benches of other requests no longer at work; mu is held.
func (t *terminal) clear(but string) {
	for id, o := range t.runs {
		if id == but || o.bench == nil || !o.bench.mu.TryLock() {
			continue
		}
		if o.bench.idle() > benchLife {
			_ = o.bench.close()
			o.bench.mu.Unlock()
			o.bench = nil
			continue
		}
		o.bench.mu.Unlock()
	}
}

// close takes away all benches.
func (t *terminal) close() error {
	t.mu.Lock()
	var benches []*bench
	for _, o := range t.runs {
		if o.bench != nil {
			benches = append(benches, o.bench)
			o.bench = nil
		}
	}
	t.mu.Unlock()
	var first error
	for _, b := range benches {
		b.mu.Lock()
		if err := b.close(); first == nil {
			first = err
		}
		b.mu.Unlock()
	}
	return first
}

// benchOf is the request's bench, made at its first command.
func (t *terminal) benchOf(ctx context.Context, c *cli) (*bench, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	o := t.of(ctx, c)
	if o.bench == nil {
		b, err := c.newBench(ctx, o.asked)
		if err != nil {
			return nil, err
		}
		o.bench = b
	}
	o.bench.touch()
	return o.bench, nil
}

// shows: files of that kind are given to commands; code, and what is of no
// kind, always.
func (o *openTo) shows(kind fileKind) bool {
	return kind == "" || o.asked || slices.ContainsFunc(o.jobs, func(w *work) bool { return slices.Contains(w.shows, kind) })
}

// mayLeave: commands may be run outside the sandbox.
func (o *openTo) mayLeave() bool {
	return o.asked || slices.ContainsFunc(o.jobs, func(w *work) bool { return w.free || w.outside })
}

// inPython: there is a job open that is done in Ringil's Python.
func (o *openTo) inPython() bool {
	return o.own && !o.noPython && slices.ContainsFunc(o.jobs, func(w *work) bool { return w.python })
}

// onlyPython: no job open is done with commands.
func (o *openTo) onlyPython() bool {
	return o.inPython() && !o.asked && len(o.tried) == 0 && !slices.ContainsFunc(o.jobs, func(w *work) bool { return !w.python })
}

func (o *openTo) worksOnComputer() bool {
	return slices.ContainsFunc(o.jobs, func(w *work) bool { return w.free })
}

// lastResort keeps the terminal from the model while it is closed.
func (c *cli) lastResort() agent.LastResort {
	return agent.LastResort{Tools: []string{runPythonTool, "bash", "bash_output", "bash_kill"}, Open: func(ctx context.Context, name string) bool {
		v := c.terminal.view(ctx, c)
		if name == runPythonTool {
			return v.open() && v.inPython()
		}
		return v.open() && (!v.onlyPython() || v.mayLeave())
	}}
}

type openTerminalIn struct {
	Job   string   `json:"job" enum:"data,office,media,archives,computer,asked" desc:"The work to do there"`
	Files []string `json:"files,omitempty" desc:"The files of the user the commands will read, by their paths: all those outside the folder you work in"`
	Said  string   `json:"said,omitempty" desc:"For the job asked: the user's words that ask for it, copied exactly from their message"`
}

// openTerminal is the door: a job of the table opens the terminal on its files.
func (c *cli) openTerminal() agent.Tool {
	_, said := jobsSaid()
	return agent.NewTool(openTerminalTool, "Open the terminal (bash, or Python for data and Office files) for the current request, only for a job no other tool does. The jobs: "+said+
		". Any other work is done with the other tools: the terminal is not for listing, reading, moving or writing files, and sees only the files of its job.",
		func(ctx context.Context, in openTerminalIn) (string, error) {
			before := c.terminal.view(ctx, c)
			said, err := c.openFor(ctx, in)
			if err == nil && jobNamed(in.Job).free && !before.worksOnComputer() && !c.inA2A && !c.inTrigger {
				said += computerTold + installs[runtime.GOOS] + "\n\nThe computer now:\n\n" + computerNow(ctx)
			}
			return said, err
		}, agent.ReadOnly())
}

// computerTold goes before the state of the computer.
const computerTold = " Give each command with unsandboxed true. What the user asked for is done at once, with no question of yours; what is your own idea is proposed to them first. What is below is known already: do not look again. " +
	"Clearing space is for caches and temporary files, never for the user's own files. Close or remove a program only if the user said so. When it is done, check that it worked. "

func (c *cli) openFor(ctx context.Context, in openTerminalIn) (string, error) {
	w := jobNamed(in.Job)
	if err := c.mayOpenFor(ctx, w, in.Said); err != nil {
		return "", err
	}
	named, err := c.namedFor(w, in.Files)
	if err != nil {
		return "", err
	}
	own := w.python && !c.terminal.noPython.Load() && c.ownPython(ctx) != "" // it may be on its way: waited for before the lock
	t := c.terminal
	t.mu.Lock()
	defer t.mu.Unlock()
	o := t.of(ctx, c)
	o.own, o.noPython = o.own || own, t.noPython.Load()
	if err := o.openAs(w, w.job == askedJob && c.worksOnFiles(in.Said)); err != nil {
		return "", err
	}
	for _, p := range named {
		o.files[p] = true
	}
	return openedSaid(w, o) + c.missing(named), nil
}

// missing says which of the files named are not there.
func (c *cli) missing(named []string) string {
	said, open := "", c.inOpenFolders()
	for _, p := range named {
		if open(pathsec.Real(p)) && !exists(p) {
			said += " There is no " + p + "."
		}
	}
	return said
}

// inOpenFolders says whether a real path is in the folders the user opened: of what is
// not, nothing is said, not even whether it is there.
func (c *cli) inOpenFolders() func(real string) bool {
	if c.ws == nil {
		return func(string) bool { return true }
	}
	granted := c.ws.Dirs()
	return func(real string) bool {
		return slices.ContainsFunc(granted, func(d string) bool { return dirs.Within(real, d) })
	}
}

// openAs opens it for w; onFiles, the program asked for works on files.
func (o *openTo) openAs(w *work, onFiles bool) error {
	switch {
	case o.over:
		return agent.ToolError(ErrTerminal, overSaid)
	case w.job != askedJob:
		if !slices.Contains(o.jobs, w) {
			o.jobs = append(o.jobs, w)
		}
	default:
		o.aside = onFiles && !o.inFolder() // once in their folder, it stays there
		o.asked = true
	}
	return nil
}

// mayOpenFor says why the terminal is not opened for w, that the user asked for
// with the words said.
func (c *cli) mayOpenFor(ctx context.Context, w *work, said string) error {
	switch {
	case w == nil:
		return agent.ToolError(ErrTerminal, "There is no such job.")
	case w.free && c.inA2A:
		return agent.ToolError(ErrTerminal, "Not opened: this computer is not worked on for another agent.")
	case w.free && c.inTrigger:
		return agent.ToolError(ErrTerminal, "Not opened: this computer is not worked on in an automation.")
	case w.job == askedJob && !c.theirWords(ctx, said):
		return agent.ToolError(ErrTerminal, "Not opened: said is to be the user's own words, copied exactly from what they wrote, that ask for the terminal, a program, git or an app. If they did not ask, use the other tools.")
	}
	return nil
}

// openedSaid is what the model is told once the terminal is open.
func openedSaid(w *work, o *openTo) string {
	if w.free {
		return "The terminal is open on the user's computer: call bash."
	}
	said := "The terminal is open for this request: call bash."
	if w.python && o.inPython() {
		said = "Python is open for this request: call " + runPythonTool + "."
		if w.outside {
			said += " bash is for LibreOffice alone, with unsandboxed true."
		}
	}
	if o.inFolder() {
		return said
	}
	kinds := make([]string, len(w.shows))
	for i, k := range w.shows {
		kinds[i] = string(k)
	}
	of := "this job in the folder you work in (" + strings.Join(kinds, ", ") + ")"
	if o.asked {
		of = "the folder you work in"
	}
	return said + " Commands work on copies of the files of " + of + ", and of those you name in files. What they make is put in the user's folder by itself, never over a file of the user's: make what is not the result in the folder " + workDir + ", that stays here. Write the paths as they are in the folder you work in."
}

// namedFor are the files named for w, by their real paths, if they are of its
// kinds.
func (c *cli) namedFor(w *work, paths []string) ([]string, error) {
	var out []string
	open := c.inOpenFolders()
	for _, p := range paths {
		at := c.toolPath(p)
		real := pathsec.Real(at)
		if files.Excluded(real, c.excluded()) {
			return nil, agent.ToolError(ErrTerminal, "Not opened: "+filepath.Base(p)+" may hold keys or passwords, and is not read.")
		}
		if kind := kindOfFile(at); open(real) && w.leavesOut(kind) && !isDir(at) {
			return nil, agent.ToolError(ErrTerminal, "Not opened: "+filepath.Base(p)+" is not a file for this job. "+kindTools[kind]+".")
		}
		out = append(out, at)
	}
	return out, nil
}

// leavesOut: files of that kind are not for the job.
func (w *work) leavesOut(kind fileKind) bool {
	return kind != "" && !w.free && w.job != askedJob && !slices.Contains(w.shows, kind)
}

// lastTries has a tool of ours that cannot work on a file (files.ErrCannot)
// open the terminal on that file alone, for a few commands.
type lastTries struct {
	agent.Tool
	c *cli
}

func (c *cli) lastTries(tools []agent.Tool) []agent.Tool {
	out := make([]agent.Tool, len(tools))
	for i, t := range tools {
		out[i] = lastTries{t, c}
	}
	return out
}

func (l lastTries) Call(ctx context.Context, input json.RawMessage) (agent.ToolOutput, error) {
	out, err := l.Tool.Call(ctx, input)
	if err == nil || !errors.HasCode(err, files.ErrCannot) {
		return out, err
	}
	if _, there := specOf(l.c.finalTools, "bash"); !there || !l.c.openOn(ctx, l.c.pathsIn(l.Spec().Name, input, codeMessage(err, files.ErrCannot))) {
		return out, err
	}
	return out, agent.ToolError(files.ErrCannot, codeMessage(err, files.ErrCannot)+" The terminal is open for it, on a copy of this file alone: call bash, in at most "+strconv.Itoa(maxLastTry)+" commands. If that does not do it, tell the user.")
}

// openOn opens the terminal on those files, once.
func (c *cli) openOn(ctx context.Context, paths []string) bool {
	t := c.terminal
	t.mu.Lock()
	defer t.mu.Unlock()
	o := t.of(ctx, c)
	opened := false
	if o.tries >= maxTries { // a copy of the file is another file
		return false
	}
	for _, p := range paths {
		if !o.spent[p] && !o.tried[p] {
			o.tried[p], opened = true, true
		}
	}
	if opened {
		o.left = maxLastTry
		o.tries++
	}
	return opened
}

// pathsIn are the files a call of tool could not work on, by their real paths:
// of many, those its answer names, and those of the same ending, that would
// fail as it did. All that a call named was opened once, a PDF beside the
// picture that was too large (audit 31/12).
func (c *cli) pathsIn(tool string, input json.RawMessage, said string) []string {
	var in struct {
		Path string `json:"path"`
		From []struct {
			Path string `json:"path"`
		} `json:"from"`
	}
	_ = json.Unmarshal(input, &in)
	named := []string{in.Path}
	switch tool {
	case editImagesTool, organizeTool:
		named = c.likeSaid(input, said)
	case "edit_pdf":
		named = nil
		for _, f := range in.From {
			named = append(named, f.Path)
		}
	}
	var out []string
	for _, p := range named {
		if at := pathsec.Real(c.toolPath(p)); p != "" && !isDir(at) && !files.Excluded(at, c.excluded()) {
			out = append(out, at)
		}
	}
	return out
}

// likeSaid are the files a call names whose ending is that of one said names.
func (c *cli) likeSaid(input json.RawMessage, said string) []string {
	all, _ := organizedPaths(input)
	ending := func(p string) string { return strings.ToLower(filepath.Ext(p)) }
	ends := map[string]bool{}
	for _, p := range all {
		if p != "" && strings.Contains(said, filepath.Base(p)) {
			ends[ending(p)] = true
		}
	}
	return slices.DeleteFunc(all, func(p string) bool { return p == "" || !ends[ending(p)] || !exists(c.toolPath(p)) })
}

// toolPath is a path as the file tools take it.
func (c *cli) toolPath(p string) string {
	if strings.HasPrefix(p, "~/") && c.home != nil {
		if home, err := c.home(); err == nil {
			return filepath.Join(home, p[2:])
		}
	}
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Join(c.terminalStart(), p)
}

// terminalStart is the folder commands start in.
func (c *cli) terminalStart() string {
	if c.movable() && c.ws != nil {
		return c.ws.Start()
	}
	if len(c.terminalDirs) == 0 {
		return ""
	}
	return c.terminalDirs[0]
}

// opensArchives: what commands make may come out of an archive.
func (o *openTo) opensArchives() bool {
	for p := range o.tried {
		if kindOfFile(p) == kindArchive {
			return true
		}
	}
	return slices.ContainsFunc(o.jobs, func(w *work) bool { return slices.Contains(w.shows, kindArchive) })
}

// maxAside is how many commands a program the user asked for takes: with no
// library for it, a model wrote a PDF by hand in 79 steps, and it was broken
// (31/12).
const maxAside = 30

// overSaid answers who goes on after the last.
const overSaid = "The terminal stays closed for this request, for a worker and a workflow too: its commands are used up. If one of your tools does the work, call it now; else answer the user."

// ranAside counts a command run for the program the user asked for, and says
// when it was the last: the terminal is then closed for every job.
func (o *openTo) ranAside() string {
	if o.runs++; o.runs < maxAside {
		return ""
	}
	o.asked, o.aside, o.over, o.jobs = false, false, true, nil
	return "\n\nThat was the last command, and the terminal is closed, for a worker and a workflow too. If what the user wants is not done and right, and one of your tools does it, do it now with that, without asking, and say in a line that you did it so, and why. " +
		"Only if none does: say plainly what could not be done, and ask whether to go on, or propose another way."
}

// ran counts a command run on the files tried, and says when it was the last;
// they are then off the bench, with what is like them.
func (t *terminal) ran(ctx context.Context, c *cli, inPython bool) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	o := t.of(ctx, c)
	if o.aside {
		return o.ranAside()
	}
	if len(o.tried) == 0 || inPython { // of its job, not a try on that file
		return ""
	}
	if o.left--; o.left > 0 {
		return ""
	}
	ends := map[string]bool{}
	for p := range o.tried {
		o.spent[p], ends[strings.ToLower(filepath.Ext(p))] = true, true
	}
	o.bench.keep(func(rel string) bool { return o.bench.given[rel] != nil && !ends[strings.ToLower(filepath.Ext(rel))] })
	o.tried = map[string]bool{}
	if len(o.jobs) > 0 {
		return "\n\nThat was the last command on that file, and it is no longer given. Say to the user what could not be done with it."
	}
	return "\n\nThat was the last command, and the terminal is closed. Answer the user now: say what is done, and what could not be done."
}
