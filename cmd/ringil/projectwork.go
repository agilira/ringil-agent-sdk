// projectwork.go: what a run on a project changed in its folder, committed at its end
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/gitrepo"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/project"
	"github.com/agilira/ringil-agent-sdk/tools/files"
)

// projectWork is the paths a run changed in its project's folder: its
// commit takes those only, so two chats working on the project at once
// never commit each other's work half done.
type projectWork struct {
	folder string // its real path
	// startHead is the commit the run started from: what the run did not
	// commit itself after it is told to the next.
	startHead string
	// told: the run was told what changed since the last (since seenFrom);
	// if not, the next is told from the same commit.
	told     bool
	seenFrom string
	mu       sync.Mutex
	touched  map[string]bool
	// turn is what the person asked in the run and its last answer: what
	// the project's librarian keeps of it (keepKnown).
	turn sessionTurn
}

func newProjectWork(folder string) *projectWork {
	return &projectWork{folder: scanKey(folder), touched: map[string]bool{}}
}

// mark keeps p, absolute or from the folder, when it is in the folder.
// No work (nil), nothing.
func (w *projectWork) mark(p string) {
	if w == nil || p == "" {
		return
	}
	abs := filepath.FromSlash(p)
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(w.folder, abs)
	}
	abs = filepath.Clean(abs)
	real := filepath.Join(pathsec.Real(filepath.Dir(abs)), filepath.Base(abs)) // the file may be gone
	rel, err := filepath.Rel(w.folder, real)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return
	}
	w.mu.Lock()
	w.touched[filepath.ToSlash(rel)] = true
	w.mu.Unlock()
}

// paths are the paths marked, in order.
func (w *projectWork) paths() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make([]string, 0, len(w.touched))
	for p := range w.touched {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// commit commits what the run changed, by "Ringil · <agent>", when the
// folder is a repository Ringil made for the project: a person's own is
// theirs.
func (w *projectWork) commit(ctx context.Context, who string) (gitrepo.Committed, error) {
	paths := w.paths()
	if len(paths) == 0 {
		return gitrepo.Committed{}, nil
	}
	ours, err := gitrepo.Ours(w.folder, projectMark)
	if err != nil || !ours {
		return gitrepo.Committed{}, nil //nolint:nilerr // no repository of ours: nothing to commit, the files are written
	}
	sig := gitrepo.Signature{Name: "Ringil · " + who, Email: ringilSignature.Email}
	return gitrepo.Commit(ctx, w.folder, sig, paths, commitMessage)
}

// openProjectWork keeps what the run changes in folder, committed when
// it ends.
func (c *cli) openProjectWork(folder string) {
	w := newProjectWork(folder)
	w.startHead, _ = gitrepo.Head(w.folder)
	c.projectWork = w
	w.start()
	id := c.project
	c.addCloser(func() error {
		defer w.stop()
		ctx, cancel := context.WithTimeout(context.Background(), historyTimeout)
		defer cancel()
		own, err := w.commit(ctx, c.worker())
		if err != nil && c.log != nil {
			c.log.Warn("project history not saved", "error", err.Error())
		}
		if seen, ok := c.seenOf(id); ok && w.told {
			c.keepSeen(id, w.seenAfter(own, seen))
		}
		if seen, ok := c.seenOf(id); ok {
			rescan(w.folder, seen) // ready for the next run
		}
		c.keepKnown(id, w)
		return err
	})
}

// seenOf is the commit project id's last run ended on, from the store
// opened again: the run's own is closed before its work (11/12: a closed
// store answered "", and the next run's scan started from nothing).
func (c *cli) seenOf(id string) (string, bool) {
	s, err := c.projectStore()
	if err != nil {
		return "", false
	}
	defer closeQuietly(s)
	return s.Seen(id), true
}

// seenAfter is the commit the next run is told the changes since: the
// run's own, when it is on the commit the run started from or on seen,
// the one the project is at now (Ringil's keeping, committed meanwhile:
// never moved back before it); seen, when the run committed nothing and
// it moved since the run was told; else that start, so what another hand
// committed meanwhile is told.
func (w *projectWork) seenAfter(own gitrepo.Committed, seen string) string {
	switch {
	case own.Hash != "" && (own.Parent == w.startHead || seen != "" && own.Parent == seen):
		return own.Hash
	case own.Hash == "" && seen != "" && seen != w.seenFrom:
		return seen // moved by Ringil's keeping meanwhile: kept
	}
	return w.startHead
}

// keepSeen keeps head as the commit project id's last run ended on: the
// next is told what changed since.
func (c *cli) keepSeen(id, head string) {
	if head == "" {
		return
	}
	s, err := c.projectStore()
	if err != nil {
		return
	}
	defer closeQuietly(s)
	_ = s.SetSeen(id, head) // at worst the next run is told more
}

// keptDirs are the folders of the projects only Ringil writes: their
// .ringil, the wiki and the cards it keeps (11/12: an agent that wrote
// them told the person so). Read by the tools, never written.
func (c *cli) keptDirs() []string {
	var folders, out []string
	if c.projectWork != nil {
		folders = append(folders, c.projectWork.folder)
	}
	for _, p := range c.allProjects() { // a chat outside them wrote in their wikis (audit 24/12)
		if !p.Workspace { // the user's own folder: nothing of Ringil's in it
			folders = append(folders, p.Folder)
		}
	}
	for _, f := range folders {
		if _, err := project.WikiFolder(f); err != nil {
			continue // no .ringil of the folder's own: nothing kept there
		}
		if at := filepath.Join(f, filepath.FromSlash(ringilDir)); !slices.Contains(out, at) {
			out = append(out, at)
		}
	}
	return out[:min(len(out), maxOther)]
}

// excluded are the paths the file tools never show: the defaults, and in
// a project's run its .ringil, Ringil's own (11/12: the agent read and
// spoke of it; what it knows comes in the project's context).
func (c *cli) excluded() []string {
	return append(slices.Clone(files.DefaultExclude), ringilDir)
}

// projectWrites are the write tools, each path they write marked for the
// run's commit on its project.
func (c *cli) projectWrites(tools []agent.Tool) []agent.Tool {
	if c.projectWork == nil {
		return tools
	}
	out := make([]agent.Tool, len(tools))
	for i, t := range tools {
		out[i] = marking{Tool: t, w: c.projectWork}
	}
	return out
}

type marking struct {
	agent.Tool
	w *projectWork
}

func (m marking) Call(ctx context.Context, input json.RawMessage) (agent.ToolOutput, error) {
	out, err := m.Tool.Call(ctx, input)
	var in struct {
		Path string `json:"path"`
	}
	if err == nil && json.Unmarshal(input, &in) == nil {
		m.w.mark(in.Path)
	}
	return out, err
}

// historyTimeout bounds the commits at a run's end: a commit is not
// stopped once begun, so the time left is checked between them.
const historyTimeout = 80 * time.Second

// ringilSignature makes Ringil's commits.
var ringilSignature = gitrepo.Signature{Name: "Ringil", Email: "ringil@localhost"}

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
