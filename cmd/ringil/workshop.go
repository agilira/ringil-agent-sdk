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
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/agilira/orpheus/pkg/orpheus"
	agent "github.com/agilira/ringil-agent-sdk"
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
	git  string // the git program, "" without one
	mu   sync.Mutex
	// touched are the artifact folders written in this run, by name.
	touched map[string]bool
}

// newWorkshop is the workshop of root; git is looked up once.
func newWorkshop(root string) *workshop {
	g, err := exec.LookPath("git")
	if err != nil {
		g = ""
	}
	return &workshop{root: pathsec.Real(root), git: g, touched: map[string]bool{}}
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
	return out + w.initGit(ctx, name), nil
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
func (w *workshop) initGit(ctx context.Context, name string) string {
	if w.git == "" {
		return ""
	}
	if w.insideRepo(ctx) {
		// a repository in a repository is a trap: the person's own history
		// is theirs to keep
		return " The working folder is inside a git repository, so the work has no history of its own."
	}
	if _, err := w.gitIn(ctx, name, "init", "-q"); err != nil {
		return ""
	}
	// Ringil commits only in the repositories it made: a person's own
	// clone in the working folder is theirs (audit 05/12)
	if _, err := w.gitIn(ctx, name, "config", artifactMark, "true"); err != nil {
		return ""
	}
	_ = os.WriteFile(filepath.Join(w.root, name, ".gitignore"), []byte(artifactIgnore), 0o600) // #nosec G306 -- best effort: without it the history only grows
	return " Its changes are saved in its own git history when your turn ends: do not run git yourself."
}

// insideRepo: the working folder is in a repository already.
func (w *workshop) insideRepo(ctx context.Context) bool {
	out, err := w.gitIn(ctx, "", "rev-parse", "--is-inside-work-tree")
	return err == nil && strings.TrimSpace(out) == "true"
}

// artifactMark is the git setting that marks a repository Ringil made.
const artifactMark = "ringil.artifact"

// artifactIgnore keeps out of an artifact's history what is made again
// or secret: a dependency folder in it made git add slow past its time.
const artifactIgnore = "node_modules/\n.venv/\nvenv/\n__pycache__/\ndist/\nbuild/\n.env\n*.log\n"

// gitTimeout bounds one git command.
const gitTimeout = 20 * time.Second

// gitIn runs git in the folder name of the working folder ("" for the
// working folder), as Ringil: no hooks, no signing, no person's identity
// or environment pointing it elsewhere.
func (w *workshop) gitIn(ctx context.Context, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	base := []string{"-c", "core.hooksPath=" + os.DevNull, "-c", "core.fsmonitor=false", "-c", "commit.gpgSign=false", "-c", "init.defaultBranch=main", "-c", "init.templateDir="}
	cmd := exec.CommandContext(ctx, w.git, append(base, args...)...) // #nosec G204 -- git, found on PATH, with our own arguments
	cmd.Dir = filepath.Join(w.root, name)
	cmd.Env = gitEnv(os.Environ())
	// stopped, git is asked to end first: killed, it leaves its index
	// locked and every later commit fails (audit 05/12)
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 5 * time.Second
	out, err := cmd.Output()
	if err != nil && ctx.Err() != nil {
		stoppedRepos.Store(cmd.Dir, true)
	}
	return string(out), err
}

// gitEnv is the environment without what would send git elsewhere, and
// Ringil as the author of its commits.
func gitEnv(env []string) []string {
	out := make([]string, 0, len(env)+4)
	for _, e := range env {
		if !strings.HasPrefix(e, "GIT_") {
			out = append(out, e)
		}
	}
	return append(out, "GIT_AUTHOR_NAME=Ringil", "GIT_AUTHOR_EMAIL=ringil@localhost",
		"GIT_COMMITTER_NAME=Ringil", "GIT_COMMITTER_EMAIL=ringil@localhost", "GIT_TERMINAL_PROMPT=0")
}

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
	if w.git == "" {
		return nil
	}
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
	ours, err := w.ours(ctx, name)
	if err != nil {
		return errors.New(name + ": " + err.Error())
	}
	if !ours {
		return nil // not a repository Ringil made, or one in the middle of something
	}
	dir := filepath.Join(w.root, name)
	unlock := lockRepo(dir)
	defer unlock()
	clearStaleLock(dir)
	if _, err := w.gitIn(ctx, name, "add", "-A"); err != nil {
		return errors.New(name + ": git add: " + err.Error())
	}
	status, err := w.gitIn(ctx, name, "diff", "--cached", "--name-status", "--no-renames")
	if err != nil {
		return errors.New(name + ": git diff: " + err.Error())
	}
	if strings.TrimSpace(status) == "" {
		return nil
	}
	if _, err := w.gitIn(ctx, name, "commit", "-q", "-m", commitMessage(status)); err != nil {
		return errors.New(name + ": git commit: " + err.Error())
	}
	return nil
}

// busyStates are what git keeps while an operation of the person's is
// half done: a commit then would close it for them.
var busyStates = []string{"MERGE_HEAD", "rebase-merge", "rebase-apply", "CHERRY_PICK_HEAD", "REVERT_HEAD", "sequencer", "BISECT_LOG"}

// ours: name is a repository of its own that Ringil made, not in the
// middle of an operation; an error is git failing, not a no.
func (w *workshop) ours(ctx context.Context, name string) (bool, error) {
	git := filepath.Join(w.root, name, ".git")
	if info, err := os.Lstat(git); err != nil || !info.IsDir() {
		return false, nil
	}
	for _, busy := range busyStates {
		if _, err := os.Lstat(filepath.Join(git, busy)); err == nil {
			return false, nil
		}
	}
	out, err := w.gitIn(ctx, name, "config", "--local", "--get", artifactMark)
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return false, nil // no such setting: not one of Ringil's
	}
	if err != nil {
		return false, errors.New("git config: " + err.Error())
	}
	return strings.TrimSpace(out) == "true", nil
}

// repoLocks: one commit at a time in a repository, whichever run makes it
// (two chats on the same work end together).
var repoLocks sync.Map // dir → *sync.Mutex

func lockRepo(dir string) func() {
	m, _ := repoLocks.LoadOrStore(dir, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// stoppedRepos are the repositories where a git of Ringil's was stopped
// in this process: its index lock may be left (always on Windows, where
// a stopped git is killed).
var stoppedRepos sync.Map // dir → true

// staleLockAge: a lock this old is a crash's, even of a git Ringil did
// not stop here (before a restart); the person's own git holds one for
// as long as their commit's editor is open, so not a minute (audit 05/12).
const staleLockAge = time.Hour

// clearStaleLock removes the index lock a stopped git of Ringil's left,
// or one older than any editor stays open. It runs under lockRepo, so no
// git of Ringil's is in the repository meanwhile.
func clearStaleLock(dir string) {
	path := filepath.Join(dir, ".git", "index.lock")
	info, err := os.Lstat(path) // #nosec G703 -- the index lock of an artifact's own repository
	if err != nil || !info.Mode().IsRegular() {
		return
	}
	if _, stopped := stoppedRepos.LoadAndDelete(dir); stopped || time.Since(info.ModTime()) > staleLockAge {
		_ = os.Remove(path) // #nosec G703 -- as above: a regular file, the lock git left
	}
}

// maxSubject bounds a commit's first line.
const maxSubject = 72

// commitMessage says what a commit adds, changes and removes, from git's
// name-status: "Add index.html, style.css; update app.js".
func commitMessage(status string) string {
	verbs := map[string]string{"A": "add", "M": "update", "D": "remove"}
	order := []string{"A", "M", "D"}
	by := map[string][]string{}
	n := 0
	for _, line := range strings.Split(strings.TrimSpace(status), "\n") {
		code, file, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		k := code[:1]
		if verbs[k] == "" {
			k = "M"
		}
		by[k] = append(by[k], filepath.Base(file))
		n++
	}
	var parts []string
	for _, k := range order {
		if len(by[k]) > 0 {
			parts = append(parts, verbs[k]+" "+strings.Join(by[k], ", "))
		}
	}
	msg := strings.Join(parts, "; ")
	if msg == "" || len(msg) > maxSubject {
		msg = "update " + strconv.Itoa(n) + " files"
		if n == 1 {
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
		ctx, cancel := context.WithTimeout(context.Background(), 4*gitTimeout)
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
