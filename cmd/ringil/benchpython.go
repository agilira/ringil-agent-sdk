// benchpython.go: Ringil's own Python on the bench, for data and Office files
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	stderrors "errors"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/dirs"
	"github.com/agilira/ringil-agent-sdk/sandbox"
	"github.com/agilira/ringil-agent-sdk/tools/python"
)

const runPythonTool = "run_python"

const (
	// codeTime is what a piece of code has when it does not say, and maxCodeTime
	// the most it may ask for.
	codeTime    = 2 * time.Minute
	maxCodeTime = 10 * time.Minute
)

type runPythonIn struct {
	Code    string `json:"code" desc:"The code to run"`
	Timeout int    `json:"timeout,omitempty" desc:"Seconds it may take: 120 unless said, 600 at most"`
}

// runPython is the tool: the same on every system, where commands are bash's on
// two and PowerShell's on the third.
func (c *cli) runPython(sees bool) agent.Tool {
	return agent.NewTool(runPythonTool, "Run Python on the files of a job opened with "+openTerminalTool+" (data, office). It stays on for the whole request: what one call reads, defines or imports is there at the next, so read a file once and go on from it. "+
		"The value of the last line is shown; print what is needed, not whole tables. Each call starts in the folder you work in, and a file goes to the user once it is closed: write in a with block. Numbers you give the user come from what it shows, never from your head. "+
		"A new workbook is made with "+writeSheetTool+": work its rows out here, write them with to_csv('"+workDir+"/rows.csv', index=False), and give it that path in rows_from. Only one with charts is made here, with XlsxWriter. "+
		"It has pandas, numpy, python-docx, python-pptx, pypdf, pdfplumber, reportlab, matplotlib, seaborn, Pillow, lxml, beautifulsoup4, markdown, jinja2. There is no network, and nothing to install.",
		func(ctx context.Context, in runPythonIn) (agent.ToolOutput, error) {
			return c.callPython(ctx, in, sees)
		}, agent.SelfConfirms())
}

func (c *cli) callPython(ctx context.Context, in runPythonIn, sees bool) (agent.ToolOutput, error) {
	o := c.terminal.view(ctx, c)
	switch {
	case !o.open():
		return agent.ToolOutput{}, o.closedError()
	case !o.inPython():
		return agent.ToolOutput{}, agent.ToolError(ErrTerminal, "Not run: what is open now is done with commands: call bash.")
	}
	if why := c.answered(&o, in.Code); why != "" {
		return agent.ToolOutput{}, agent.ToolError(ErrTerminal, "Not run: "+why)
	}
	limit := codeTime
	if in.Timeout > 0 {
		limit = min(time.Duration(in.Timeout)*time.Second, maxCodeTime)
	}
	return c.onBench(ctx, in.Code, true, func(on *bench, r *bringer) (agent.ToolOutput, error) {
		p, err := c.startPython(ctx, on, agent.RunID(ctx))
		if err != nil {
			return agent.ToolOutput{}, err
		}
		defer on.restLater()
		bound, cancel := context.WithTimeout(ctx, limit)
		defer cancel()
		got, err := p.Run(bound, r.here(in.Code))
		again := got.Fresh && p.ran
		p.ran = true
		if got.Fresh {
			r.lost(p)
		}
		r.ended(p, got.Open)
		if err != nil {
			r.halted = true
			return c.pythonEnded(ctx, err, limit)
		}
		return pythonSaid(got, again, sees), nil
	})
}

// pythonOf is an agent's own session: with one for all, what a worker called df
// took the place of another's (audit 1/1).
type pythonOf struct {
	*python.Session
	ran  bool            // it ran some code: started again, it holds nothing of it
	open map[string]bool // the files of the bench it has not ended
}

// lost takes away the files that p was started again without closing, and this
// code did not write anew: nobody can make them whole.
func (r *bringer) lost(p *pythonOf) {
	for rel := range p.open {
		if is, there := r.before[rel]; there && is == stampAt(filepath.Join(r.b.dir, rel)) {
			_ = r.b.root.Remove(rel)
			delete(r.b.given, rel) // copied anew
			delete(r.before, rel)
		}
	}
	p.open = nil
}

// ended takes up which files p has not ended, of their real paths.
func (r *bringer) ended(p *pythonOf, paths []string) {
	now := map[string]bool{}
	for _, at := range paths {
		if rel, err := filepath.Rel(r.b.dir, at); err == nil && filepath.IsLocal(rel) && !inWork(rel) {
			now[rel] = true
		}
	}
	r.open, r.closed = now, p.open
	p.open = now
}

// pythonEnded is what is said of code that did not come to its end. Where
// Python does not start at all, the jobs are done with commands from then on.
func (c *cli) pythonEnded(ctx context.Context, err error, limit time.Duration) (agent.ToolOutput, error) {
	const lost = " What it held is lost: the next call starts anew."
	switch {
	case ctx.Err() != nil: // the user stopped it all
		return agent.ToolOutput{}, ctx.Err()
	case stderrors.Is(err, context.DeadlineExceeded):
		return agent.ToolOutput{Content: "Stopped after " + limit.String() + " (timeout).\n" + lost[1:]}, nil
	case errors.HasCode(err, python.ErrStart):
		if c.log != nil {
			c.log.Warn("Ringil's Python does not start", "error", err.Error())
		}
		c.terminal.noPython.Store(true)
		return agent.ToolOutput{}, agent.ToolError(ErrTerminal, "Python does not start on this computer now. The same job is open for commands: call bash.")
	case errors.HasCode(err, python.ErrStopped):
		return agent.ToolOutput{Content: "Python ended before the code did.\nIt took too much memory, or a library failed." + lost}, nil
	}
	return agent.ToolOutput{}, err
}

// pythonSaid is a piece of code's answer.
func pythonSaid(r python.Result, again, sees bool) agent.ToolOutput {
	out := agent.ToolOutput{Content: strings.TrimRight(r.Text, "\n")}
	if out.Content == "" {
		out.Content = "Done: the code wrote nothing."
	}
	if again {
		out.Content = "Python was started again: nothing of the calls before is in it.\n" + out.Content
	}
	if n := len(r.Pictures); n > 0 {
		out.Content += "\n\nCharts drawn: " + strconv.Itoa(n) + ". The user has only what savefig put in a file."
		if sees {
			out.Content += " They are shown to you below: look at them before you say they are done."
			for _, p := range r.Pictures {
				out.Images = append(out.Images, agent.Part{Type: agent.PartImage, MIME: "image/png", Data: p})
			}
		}
	}
	return out
}

// ownPython is the program of Ringil's Python, waited for if it is on its way;
// "" where it cannot be had, or there is no sandbox for it.
func (c *cli) ownPython(ctx context.Context) string {
	if c.components == nil {
		return ""
	}
	if _, err := c.newSandbox(); err != nil {
		return ""
	}
	exe, err := c.components.python(ctx, true)
	if err != nil {
		return ""
	}
	return exe
}

// startPython is the session on b of the agent whose run is id; b.mu is held.
func (c *cli) startPython(ctx context.Context, b *bench, id string) (*pythonOf, error) {
	if p := b.pythons[id]; p != nil {
		return p, nil
	}
	exe := c.ownPython(ctx)
	if exe == "" {
		return nil, agent.ToolError(ErrTerminal, "Python cannot be started now.")
	}
	box, err := c.newSandbox()
	if err != nil {
		return nil, err
	}
	pyHome := wholePython(filepath.Dir(exe))
	var protected []string
	if base, err := c.configDir(); err == nil {
		if own := filepath.Join(base, "ringil"); !dirs.Within(pyHome, own) {
			protected = []string{own}
		}
	}
	p := &pythonOf{Session: python.New(python.Config{
		Python: exe, Sandbox: box, Dir: b.dir, Env: pythonEnv(b.dir),
		Mounts:    []sandbox.Mount{{Source: pyHome}},
		Protected: protected,
		Limits:    sandbox.Limits{FileSize: maxHeld},
	})}
	b.pythons[id] = p
	return p, nil
}

// restLater stops the sessions once nothing was asked of them for benchLife: a
// chat left there would keep their memory until the app is closed. b.mu is held.
func (b *bench) restLater() {
	b.touch()
	if b.rest != nil {
		b.rest.Stop()
	}
	b.rest = time.AfterFunc(benchLife, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if b.idle() >= benchLife {
			b.stopPython()
		}
	})
}

func (b *bench) stopPython() {
	if b.rest != nil {
		b.rest.Stop()
	}
	for _, p := range b.pythons {
		p.Close()
	}
	clear(b.pythons)
}
