package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/delegate"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/revision"
)

// showMade wraps the write tools: a new file write_file, write_sheet or edit_pdf makes is kept as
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
		case "write_file", "write_sheet":
			t = showing{Tool: t, c: c}
		case "edit_pdf":
			t = showingPDF{showing{Tool: t, c: c}}
		case "edit_file", "edit_sheet":
			t = following{Tool: t, c: c}
		case editImagesTool:
			t = showingAll{Tool: t, c: c}
		case "bash", runPythonTool:
			_, done := t.(benchBash) // it works its workbooks out itself
			done = done || t.Spec().Name == runPythonTool
			t = bashShowing{Tool: t, c: c, dir: dir, big: new(atomic.Bool), done: done}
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
		out.Content += s.c.shownHere(ctx, path)
		return out, nil
	}
	if a, ok := s.c.keepOne(ctx, path, title); ok {
		out.Content += " Shown to the user (" + s.c.shownName(a.Path) + ")."
	}
	return out, nil
}

// showingPDF is showing of edit_pdf: a PDF remembers the page it was printed
// from, and one that is only a step is not shown.
type showingPDF struct{ showing }

func (s showingPDF) Call(ctx context.Context, input json.RawMessage) (agent.ToolOutput, error) {
	var in struct {
		Path string `json:"path"`
	}
	_ = json.Unmarshal(input, &in)
	if in.Path != "" && s.c.forWork(s.c.absPath(in.Path)) {
		plain, _ := withoutTitle(input)
		return s.Tool.Call(ctx, plain)
	}
	was := s.c.originOf(ctx, input) // before: a PDF that was a step to this one is gone after
	out, err := s.showing.Call(ctx, input)
	if err == nil { // a worker that shows nothing may still change what is shown
		s.c.keepOrigin(ctx, input, s.c.absPath(in.Path), was)
	}
	return out, err
}

// showingAll shows each new file of a call that makes many.
type showingAll struct {
	agent.Tool
	c *cli
}

func (s showingAll) Call(ctx context.Context, input json.RawMessage) (agent.ToolOutput, error) {
	out, err := s.Tool.Call(ctx, input)
	if err != nil {
		return out, err
	}
	made := madeSaid(out.Content)
	for i, p := range made {
		made[i] = s.c.absPath(p)
		s.c.madeHere(made[i])
	}
	if s.c.mayShow(ctx) {
		out.Content += s.c.showNew(ctx, made[:min(len(made), maxShownAtOnce)])
	}
	return out, nil
}

// madeSaid are the files edit_images says it made.
func madeSaid(content string) []string {
	var out []string
	for line := range strings.Lines(content) {
		if name, ok := strings.CutPrefix(line, "Made "); ok {
			if at := strings.LastIndex(name, ": "); at > 0 {
				out = append(out, name[:at])
			}
		}
	}
	return out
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
	out.Content += f.c.shownHere(ctx, path)
	return out, nil
}

// shownHere shows in this chat a file there already, changed here, and says
// so: a work of another chat (24/12: a newsletter of a project, done again
// from a new chat, was not to be seen in it), or one the user had; "" for
// this chat's own, and for what is no document, page or media.
func (c *cli) shownHere(ctx context.Context, path string) string {
	scope, _ := artifact.ScopeOf(ctx)
	store, err := c.artifacts()
	if err != nil || scope == "" {
		return ""
	}
	path = pathsec.Real(path)
	title, here, work := workAt(ctx, store, path, scope)
	if here || !work && !c.isUsersFile(path) {
		return ""
	}
	a, ok := c.keepOne(ctx, path, title)
	if !ok {
		return ""
	}
	return " Shown to the user (" + c.shownName(a.Path) + ")."
}

// workAt is the title of the work at path, whether it is one of scope, and
// whether it is one at all.
func workAt(ctx context.Context, store artifact.Store, path, scope string) (title string, here, work bool) {
	all, _ := store.List(ctx, "")
	for _, a := range all {
		if a.Path == path {
			title, work, here = a.Title, true, here || a.Scope == scope
		}
	}
	return title, here, work
}

// isUsersFile checks usersFile relative to the workspace root when possible.
func (c *cli) isUsersFile(path string) bool {
	if c.cwd != nil {
		if root, err := c.cwd(); err == nil && root != "" {
			if rel, err := filepath.Rel(pathsec.Real(root), pathsec.Real(path)); err == nil && filepath.IsLocal(rel) {
				return usersFile(rel)
			}
		}
	}
	return usersFile(path)
}

// usersFile: the file at path is a document, a page or a media of the
// user's: no code, nothing hidden (at any level), not the agent's instructions.
func usersFile(path string) bool {
	base := filepath.Base(path)
	if strings.EqualFold(base, "AGENTS.md") || strings.EqualFold(base, "CLAUDE.md") {
		return false
	}
	return !hiddenPath(path) && shownKind(path)
}

// hiddenPath: a part of path is hidden, or a directory never listed.
func hiddenPath(path string) bool {
	clean := filepath.Clean(path)
	parts := strings.Split(filepath.ToSlash(clean[len(filepath.VolumeName(clean)):]), "/")
	return slices.ContainsFunc(parts, func(part string) bool {
		return unlistedDirs[part] || strings.HasPrefix(part, ".") && part != "." && part != ".."
	})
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
	c.madeHere(path)
	sent := c.sent.sentAs(path)
	if sent != "" {
		title = stemOf(sent) // the copy keeps the name of the file sent
	}
	by := "agent"
	if _, ok := delegate.Current(ctx); ok {
		by = "worker"
	}
	a, err := artifact.Keep(ctx, store, artifact.Access{By: by, Files: c.madeFile, CopyOf: sent}, path, title) // the conversation's, from ctx
	if err != nil {
		if c.log != nil {
			c.log.Warn("file not kept as an artifact", "error", err.Error())
		}
		return artifact.Artifact{}, false
	}
	if sent == "" {
		c.nameLater(a)
	}
	return a, true
}
