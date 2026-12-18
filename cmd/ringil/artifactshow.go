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
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/revision"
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
		case "edit_file":
			t = following{Tool: t, c: c}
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

// Spec is write_file's, with the title of what it makes (12/12).
func (s showing) Spec() agent.ToolSpec {
	spec := s.Tool.Spec()
	spec.InputSchema = withTitle(spec.InputSchema)
	return spec
}

func (s showing) Call(ctx context.Context, input json.RawMessage) (agent.ToolOutput, error) {
	input, title := withoutTitle(input) // the file tool's own input
	var in struct {
		Path string `json:"path"`
	}
	_ = json.Unmarshal(input, &in)
	if !s.c.mayShow(ctx) {
		return s.Tool.Call(ctx, input)
	}
	path := s.c.absPath(in.Path)
	_, before := os.Lstat(path)
	out, err := s.c.asStep(ctx, path, func() (agent.ToolOutput, error) { return s.Tool.Call(ctx, input) })
	if err != nil || path == "" {
		return out, err
	}
	if doc := revision.DocumentOf(path); doc != "" && doc != path {
		return out, nil // a document's style: part of it, never an artifact of its own
	}
	if before == nil {
		s.c.followFile(ctx, path) // a file there already was shown when made: its artifact follows
		return out, nil
	}
	if a, ok := s.c.keepOne(ctx, path, title); ok {
		out.Content += " Shown to the user (" + s.c.shownName(a.Path) + ")."
	}
	return out, nil
}

// following wraps edit_file: the artifact of the file edited follows it
// (13/12: the agent's own edit read as "the file changed after the agent
// added it").
type following struct {
	agent.Tool
	c *cli
}

func (f following) Call(ctx context.Context, input json.RawMessage) (agent.ToolOutput, error) {
	var in struct {
		Path string `json:"path"`
	}
	_ = json.Unmarshal(input, &in)
	path := f.c.absPath(in.Path)
	out, err := f.c.asStep(ctx, path, func() (agent.ToolOutput, error) { return f.Tool.Call(ctx, input) })
	if err != nil {
		return out, err
	}
	f.c.followFile(ctx, path)
	return out, nil
}

// followFile brings the artifacts of the file at path along with it,
// after the agent's edit; one never kept changes nothing.
func (c *cli) followFile(ctx context.Context, path string) {
	if path == "" {
		return
	}
	store, err := c.artifacts()
	if err != nil {
		return
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	if err := artifact.Refresh(context.WithoutCancel(ctx), store, path); err != nil && c.log != nil {
		c.log.Warn("artifact not brought along", "error", err.Error())
	}
}

// absPath is path as the file tools take it: from the work folder when
// relative.
func (c *cli) absPath(path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	if c.ws != nil {
		return filepath.Join(c.ws.Start(), path) // the work begun (14/12)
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

// shownName is how a file shown is named to the agent: in a chat of no
// project, by its name and its work's title (14/12, Antonio: no folder
// told); else by its path from where relative paths start, else whole.
func (c *cli) shownName(path string) string {
	path = pathsec.Real(path) // as the works and the start are (CI 14/12: a Windows short name)
	if c.movable() {
		works := c.allWorks()
		if w, ok := works.Of(path); ok {
			// the work's title with it: a later request names the work by
			// it, never by a folder (14/12); a set's file by its name
			rel := filepath.Base(path)
			if w.Dir != "" {
				rel, _ = filepath.Rel(w.Dir, path)
			}
			return filepath.ToSlash(rel) + " in «" + w.Title + "»"
		}
	}
	if c.ws != nil {
		if rel, err := filepath.Rel(c.ws.Start(), path); err == nil && filepath.IsLocal(rel) {
			return filepath.ToSlash(rel)
		}
	}
	return path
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
// conversation the run is for, by the agent or the worker on ctx, under
// title; "" the service model names it after.
func (c *cli) keepOne(ctx context.Context, path, title string) (artifact.Artifact, bool) {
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
	a, err := artifact.Keep(ctx, store, artifact.Access{By: by, Files: c.madeFile}, path, title) // the conversation's, from ctx
	if err != nil {
		if c.log != nil {
			c.log.Warn("file not kept as an artifact", "error", err.Error())
		}
		return artifact.Artifact{}, false
	}
	c.nameLater(a)
	return a, true
}

// shownLine: in the app the files a run makes are shown under its reply,
// each in a box that opens it (11/12: the replies linked them as on a
// web page, "Apri la newsletter", in an app where the box is already
// there).
const shownLine = "The files you make are shown to the person under your reply, each in a box that opens it: name a file when it helps, never link it (no markdown link, no path to click, no \"open\" or \"download\" line). " +
	"Give each file you make for them a title as you write it (write_file's title): what it is, in their language, never the file's name."

// shownSystem adds shownLine to an app run's system.
func (c *cli) shownSystem(system string) string {
	if !c.shared {
		return system
	}
	return system + "\n\n" + shownLine
}
