// workshop.go: each artifact in a folder of its own, with its history
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/agilira/orpheus/pkg/orpheus"
	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/gitrepo"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"golang.org/x/text/unicode/norm"
)

// The working folder of serve's chats is where the agent works when the
// person names no folder and no project (Antonio 05/12: "gli artefatti
// esistono per quando l'utente non specifica né una cartella né un
// progetto"). Each work is an artifact with a folder of its own, so two
// never write over each other's files; with git on the machine the
// folder is a repository, and Ringil commits what a run changed in it,
// so the work has its history whatever the model remembers to do.

// newArtifactTool is the tool that makes an artifact's folder.
const newArtifactTool = "new_artifact"

// workshopPrompt tells the model where its work goes.
const workshopPrompt = `## Where your work goes
When the user names no folder and no project, each piece of work you make (a page, a document, an app, a comparison) is an artifact with a folder of its own in the working folder: call new_artifact first and write its files inside the folder it gives. A new request is a new work, with a new folder, even when it looks like one made before: never change an earlier work unless the user asks to change that work. When they do, change it in its own folder (list_artifacts finds it), editing its files in place: never a copy under another name (the open view shows each change; a copy is one more artifact). Never write files loose in the working folder.`

// workshop is the working folder of one run: the artifact folders it
// made or wrote in, committed when the run ends.
type workshop struct {
	root string // the working folder, resolved
	mu   sync.Mutex
	// touched are the artifact folders written in this run, by name.
	touched map[string]bool
}

// newWorkshop is the workshop of root.
func newWorkshop(root string) *workshop {
	return &workshop{root: pathsec.Real(root), touched: map[string]bool{}}
}

// slugOf makes a folder name from a title: letters and digits without
// accents, lower case, words joined by -, at most 48; "work" if nothing
// is left.
func slugOf(title string) string {
	var b strings.Builder
	dash := false
	for _, r := range norm.NFD.String(strings.ToLower(title)) {
		switch {
		case unicode.Is(unicode.Mn, r): // an accent, apart from its letter
		case r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
		default:
			dash = true
		}
	}
	return capSlug(b.String())
}

// capSlug keeps a name to 48 letters, "work" if it has none.
func capSlug(s string) string {
	if len(s) > 48 {
		s = strings.TrimRight(s[:48], "-")
	}
	if s == "" {
		return "work"
	}
	return s
}

type newArtifactIn struct {
	Title string `json:"title" desc:"A short name for the work, as the user would call it: Counter comparison"`
}

// tool is new_artifact: a new folder, its name made unique, a repository
// when git is there.
func (w *workshop) tool() agent.Tool {
	return agent.NewTool(newArtifactTool,
		"When the user names no folder and no project: make the folder of a new piece of work (an artifact) in the working folder, before writing its files: they go inside it. Use it once for each new request, even one like an earlier work; only when the user asks to change a work you made, write in its existing folder instead.",
		// asked for a work, its folder is asked too (Antonio 05/12: "il
		// permesso è implicito"): it runs without asking, as it only makes
		// an empty folder of a free name; never in plan mode, where nothing
		// is made
		w.make, agent.SelfConfirms())
}

func (w *workshop) make(ctx context.Context, in newArtifactIn) (string, error) {
	name, err := w.mkdir(slugOf(in.Title))
	if err != nil {
		return "", err
	}
	w.mark(name)
	out := "Your artifact's folder is " + name + "/ (" + filepath.Join(w.root, name) + "): write its files there, as " + name + "/<file>."
	return out + w.initGit(name), nil
}

// maxSame bounds the folders of one name: name, name-2, … name-99.
const maxSame = 99

// mkdir makes the first free folder of the name.
func (w *workshop) mkdir(base string) (string, error) {
	for i := 1; i <= maxSame; i++ {
		name := base
		if i > 1 {
			name += "-" + strconv.Itoa(i)
		}
		err := os.Mkdir(filepath.Join(w.root, name), 0o750)
		if err == nil {
			return name, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return "", agent.ToolError(agent.ErrToolInput, "The folder could not be made: "+err.Error())
		}
	}
	return "", agent.ToolError(agent.ErrToolInput, "There are already "+strconv.Itoa(maxSame)+" works of that name: choose another title.")
}

// initGit makes the folder a repository, and says why not when it is not.
func (w *workshop) initGit(name string) string {
	if gitrepo.Inside(w.root) {
		// a repository in a repository is a trap: the person's own history
		// is theirs to keep
		return " The working folder is inside a git repository, so the work has no history of its own."
	}
	// Ringil commits only in the repositories it made: a person's own
	// clone in the working folder is theirs (audit 05/12)
	if _, err := gitrepo.Init(filepath.Join(w.root, name), artifactMark, artifactIgnore); err != nil {
		return ""
	}
	return " Its changes are saved in its own git history when your turn ends: do not run git yourself."
}

// artifactMark marks a repository Ringil made for a work (ringil.artifact
// in its config).
const artifactMark = "artifact"

// artifactIgnore keeps out of an artifact's history what is made again
// or secret: a dependency folder in it made git add slow past its time.
const artifactIgnore = "node_modules/\n.venv/\nvenv/\n__pycache__/\ndist/\nbuild/\n.env\n*.log\n"

// historyTimeout bounds the commits at a run's end: a commit is not
// stopped once begun, so the time left is checked between them.
const historyTimeout = 80 * time.Second

// ringilSignature makes Ringil's commits.
var ringilSignature = gitrepo.Signature{Name: "Ringil", Email: "ringil@localhost"}

func (w *workshop) mark(name string) {
	w.mu.Lock()
	w.touched[name] = true
	w.mu.Unlock()
}

// folderOf is the artifact folder a path is in ("" if none), and whether
// the path is loose in the working folder itself.
func (w *workshop) folderOf(path string) (name string, loose bool) {
	abs := path
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(w.root, abs)
	}
	dir := pathsec.Real(filepath.Dir(filepath.Clean(abs)))
	rel, err := filepath.Rel(w.root, dir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false // elsewhere: a folder the person named
	}
	if rel == "." {
		return "", true
	}
	return strings.Split(rel, string(filepath.Separator))[0], false
}

// guard wraps write_file and edit_file: a new file loose in the working
// folder is refused (it goes in an artifact's folder); a write in an
// artifact's folder is remembered for its commit. edit_file may still
// change a loose file that is already there: the person points at it.
func (w *workshop) guard(t agent.Tool) agent.Tool {
	return guarded{Tool: t, w: w}
}

type guarded struct {
	agent.Tool
	w *workshop
}

func (g guarded) Call(ctx context.Context, input json.RawMessage) (agent.ToolOutput, error) {
	var in struct {
		Path string `json:"path"`
	}
	if json.Unmarshal(input, &in) != nil || in.Path == "" {
		return g.Tool.Call(ctx, input) // the tool says what is wrong
	}
	name, loose := g.w.folderOf(in.Path)
	if loose && g.Spec().Name == "write_file" {
		return agent.ToolOutput{}, agent.ToolError(agent.ErrToolInput, "Files are not written loose in the working folder: call "+newArtifactTool+" for this work's folder and write inside it (or, to change a work you made, in its folder).")
	}
	out, err := g.Tool.Call(ctx, input)
	if err == nil && name != "" {
		g.w.mark(name)
	}
	return out, err
}

// commit saves, in each artifact folder written in the run that is a
// repository of its own, what changed: one commit each, named by what it
// added and changed.
func (w *workshop) commit(ctx context.Context) error {
	w.mu.Lock()
	names := make([]string, 0, len(w.touched))
	for n := range w.touched {
		names = append(names, n)
	}
	w.mu.Unlock()
	var errs []error
	for _, n := range names {
		if ctx.Err() != nil {
			// out of time: what is left is said, not dropped (audit 05/12)
			errs = append(errs, errors.New(n+": not saved, the time for the history ran out"))
			continue
		}
		errs = append(errs, w.commitOne(ctx, n))
	}
	return errors.Join(errs...)
}

func (w *workshop) commitOne(ctx context.Context, name string) error {
	dir := filepath.Join(w.root, name)
	ours, err := gitrepo.Ours(dir, artifactMark)
	if err != nil {
		return errors.New(name + ": " + err.Error())
	}
	if !ours {
		return nil // not a repository Ringil made, or one in the middle of something
	}
	if _, err := gitrepo.Commit(ctx, dir, ringilSignature, nil, commitMessage); err != nil {
		return errors.New(name + ": " + err.Error())
	}
	return nil
}

// maxSubject bounds a commit's first line.
const maxSubject = 72

// commitMessage says what a commit adds, changes and removes:
// "Add index.html, style.css; update app.js".
func commitMessage(changes []gitrepo.Change) string {
	verbs := map[gitrepo.Op]string{gitrepo.Added: "add", gitrepo.Modified: "update", gitrepo.Deleted: "remove"}
	by := map[gitrepo.Op][]string{}
	for _, c := range changes {
		by[c.Op] = append(by[c.Op], path.Base(c.Path))
	}
	var parts []string
	for _, op := range []gitrepo.Op{gitrepo.Added, gitrepo.Modified, gitrepo.Deleted} {
		if len(by[op]) > 0 {
			parts = append(parts, verbs[op]+" "+strings.Join(by[op], ", "))
		}
	}
	msg := strings.Join(parts, "; ")
	if msg == "" || len(msg) > maxSubject {
		msg = "update " + strconv.Itoa(len(changes)) + " files"
		if len(changes) == 1 {
			msg = "update 1 file"
		}
	}
	return strings.ToUpper(msg[:1]) + msg[1:]
}

// openShop opens the run's workshop under serve, in its working folder
// (the first granted directory): serve's own, the artifacts' folder; a
// --workspace is a folder the person named, written as they say, and the
// terminal works where it was started.
func (c *cli) openShop(ctx *orpheus.Context, dirs []string) {
	if c.server == nil || len(dirs) == 0 || c.shop != nil || len(ctx.GetFlagStringSlice("workspace")) > 0 {
		return
	}
	c.shop = newWorkshop(dirs[0])
	c.addCloser(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), historyTimeout)
		defer cancel()
		err := c.shop.commit(ctx)
		if err != nil && c.log != nil {
			// a run's own output goes nowhere: the log is where it is read
			c.log.Warn("artifact history not saved", "error", err.Error())
		}
		return err
	})
}

// shopTools is new_artifact, when the run has a workshop.
func (c *cli) shopTools() []agent.Tool {
	if c.shop == nil {
		return nil
	}
	return []agent.Tool{c.shop.tool()}
}

// shopWrites are the write tools, guarded by the workshop when there is one.
func (c *cli) shopWrites(tools []agent.Tool) []agent.Tool {
	if c.shop == nil {
		return tools
	}
	out := make([]agent.Tool, len(tools))
	for i, t := range tools {
		out[i] = c.shop.guard(t)
	}
	return out
}

// workshopSystem tells the model where its work goes, when it can make
// artifact folders.
func (c *cli) workshopSystem(system string) string {
	if c.shop == nil || c.finalTools == nil || !c.finalTools.Has(newArtifactTool) {
		return system
	}
	return system + "\n\n" + workshopPrompt
}
