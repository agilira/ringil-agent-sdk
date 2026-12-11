package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync/atomic"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/delegate"
)

// showMade wraps the write tools: a new file write_file makes is kept as
// an artifact at once, so the chat shows it where it was made (11/12:
// the posts written were neither shown nor opened, the agent had to
// remember add_artifact; now it never has to), and so are the new files
// a bash command makes in dir, the work folder (prova 7: a newsletter made
// with a heredoc and cp was never shown). Only in the app's runs (shared,
// under serve): in the terminal there is no chat to show it in.
func (c *cli) showMade(tools []agent.Tool, dir string) []agent.Tool {
	if !c.shared {
		return tools
	}
	out := make([]agent.Tool, len(tools))
	for i, t := range tools {
		switch t.Spec().Name {
		case "write_file":
			t = showing{Tool: t, c: c}
		case "bash":
			t = bashShowing{Tool: t, c: c, dir: dir, big: new(atomic.Bool)}
		}
		out[i] = t
	}
	return out
}

type showing struct {
	agent.Tool
	c *cli
}

func (s showing) Call(ctx context.Context, input json.RawMessage) (agent.ToolOutput, error) {
	var in struct {
		Path string `json:"path"`
	}
	_ = json.Unmarshal(input, &in)
	if !s.c.mayShow(ctx) {
		return s.Tool.Call(ctx, input)
	}
	path := s.c.absPath(in.Path)
	_, before := os.Lstat(path)
	out, err := s.Tool.Call(ctx, input)
	if err != nil || before == nil || path == "" {
		return out, err // a file there already was shown when made
	}
	if a, ok := s.c.keepOne(ctx, path); ok {
		out.Content += " Shown to the user (" + a.Path + ")."
	}
	return out, nil
}

// absPath is path as the file tools take it: from the work folder when
// relative.
func (c *cli) absPath(path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	if c.cwd == nil {
		return ""
	}
	dir, err := c.cwd()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, path)
}

// mayShow: a call on ctx may keep what it makes as an artifact: a run
// with a conversation (a workflow's, a trigger's without one keep none),
// and not a worker that may add none (as add_artifact is given it).
func (c *cli) mayShow(ctx context.Context) bool {
	scope, _ := artifact.ScopeOf(ctx)
	info, isWorker := delegate.Current(ctx)
	return showsIn(scope, info.Worker, isWorker, c.workerAdds)
}

// showsIn: a call in scope, by worker when isWorker, keeps what it makes.
func showsIn(scope, worker string, isWorker bool, adds map[string]bool) bool {
	return scope != "" && (!isWorker || adds[worker])
}

// keepOne keeps path as one of the user's artifacts, with the app's
// conversation the run is for, by the agent or the worker on ctx.
func (c *cli) keepOne(ctx context.Context, path string) (artifact.Artifact, bool) {
	if !c.mayShow(ctx) {
		return artifact.Artifact{}, false
	}
	store, err := c.artifacts()
	if err != nil {
		return artifact.Artifact{}, false
	}
	by := "agent"
	if _, ok := delegate.Current(ctx); ok {
		by = "worker"
	}
	a, err := artifact.Keep(ctx, store, artifact.Access{By: by, Files: c.madeFile}, path, "") // the conversation's, from ctx
	if err != nil {
		if c.log != nil {
			c.log.Warn("file not kept as an artifact", "error", err.Error())
		}
		return artifact.Artifact{}, false
	}
	return a, true
}

// shownLine: in the app the files a run makes are shown under its reply,
// each in a box that opens it (11/12: the replies linked them as on a
// web page, "Apri la newsletter", in an app where the box is already
// there).
const shownLine = "The files you make are shown to the person under your reply, each in a box that opens it: name a file when it helps, never link it (no markdown link, no path to click, no \"open\" or \"download\" line)."

// shownSystem adds shownLine to an app run's system.
func (c *cli) shownSystem(system string) string {
	if !c.shared {
		return system
	}
	return system + "\n\n" + shownLine
}
