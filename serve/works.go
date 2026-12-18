// works.go: a work, the folder an agent writes its files in, one artifact
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"net/http"
	"path/filepath"
	"slices"
	"strings"

	"github.com/agilira/ringil-agent-sdk/artifact"
)

// Work is a work as the app shows it (13/12, Antonio: the artifact is the
// work; its files, its tabs, keep their names): its title, given when
// it was started or renamed; how many files it has; its main page, the
// one it opens on (mainPage).
type Work struct {
	// ID is the work's (artifact.Work): the app tells a work's files by
	// it, never by a folder (a set has none).
	ID string `json:"id"`
	// Dir is the work's folder, its files in it or in folders of it
	// (css/style.css); none for a set of files kept together (18/12).
	Dir   string `json:"dir,omitempty"`
	Title string `json:"title"`
	Files int    `json:"files"`
	Main  string `json:"main,omitempty"`
}

// workIn is a's work among works, ok false for none: a text's, in a set
// (artifact.Store.Gather) or in a folder a work was started in
// (artifact.Store.StartWork) or a folder of it; any other folder holds
// files of their own (14/12, Antonio: a project's folder of reports is
// not one work).
func workIn(a artifact.Artifact, works artifact.Works) (artifact.Work, bool) {
	if !artifact.Written(a) {
		return artifact.Work{}, false
	}
	return works.Of(a.Path)
}

// workOf is a's work, by the works there are now; ok false for none.
func (s *Server) workOf(ctx context.Context, a artifact.Artifact) (artifact.Work, bool) {
	if s.cfg.Artifacts == nil {
		return artifact.Work{}, false
	}
	works, err := s.cfg.Artifacts.Works(ctx)
	if err != nil {
		return artifact.Work{}, false
	}
	return workIn(a, works)
}

// workDir is the folder of a's work, "" for none or a set's (a set has
// no folder: what is done to a work's folder, a move, a page's files
// read beside it, is never done to one).
func (s *Server) workDir(ctx context.Context, a artifact.Artifact) string {
	w, _ := s.workOf(ctx, a)
	return w.Dir
}

// Named is what the app names it by: its work's title, else its own.
func (a Artifact) Named() string {
	if a.Work != nil {
		return a.Work.Title
	}
	return a.Title
}

// listedWorks are the works of every chat as the app lists them, by
// their IDs, and the works there are, each file's told by them.
type listedWorks struct {
	all  artifact.Works
	byID map[string]Work
}

// of is a's work as listed, nil for none.
func (l listedWorks) of(a artifact.Artifact) *Work {
	w, ok := workIn(a, l.all)
	if !ok {
		return nil
	}
	if listed, ok := l.byID[w.ID]; ok {
		return &listed
	}
	return &Work{ID: w.ID, Dir: w.Dir, Title: w.Title, Files: 1}
}

// works are the works of every chat.
func (s *Server) works(ctx context.Context) listedWorks {
	out := listedWorks{byID: map[string]Work{}}
	all, err := s.cfg.Artifacts.List(ctx, "")
	if err != nil {
		return out
	}
	out.all, _ = s.cfg.Artifacts.Works(ctx)
	works := map[string]artifact.Work{}
	files := map[string][]artifact.Artifact{}
	for _, a := range all {
		w, ok := workIn(a, out.all)
		if ok && !slices.ContainsFunc(files[w.ID], func(x artifact.Artifact) bool { return x.Path == a.Path }) {
			works[w.ID], files[w.ID] = w, append(files[w.ID], a)
		}
	}
	for id, in := range files {
		w := works[id]
		out.byID[id] = Work{ID: id, Dir: w.Dir, Title: w.Title, Files: len(in), Main: mainPage(in, s.links.of)}
	}
	return out
}

// home: a site's home page, by its name.
func home(path string) bool {
	name := strings.ToLower(filepath.Base(path))
	return name == "index.html" || name == "index.htm"
}

// onePerWork is list with one row per work (13/12, Antonio: a page and
// its style were three artifacts): of a folder's files, its main page,
// else the one made first, changed and opened when any of them was; a
// media stays its own row. The order is list's.
func onePerWork(list []Artifact) []Artifact {
	head := map[string]int{} // a work's row, by its index in list
	latest := map[string]Artifact{}
	for i, a := range list {
		if a.Work == nil {
			continue
		}
		id := a.Work.ID
		if at, ok := head[id]; !ok || headBefore(a, list[at]) {
			head[id] = i
		}
		latest[id] = latestWork(latest[id], a)
	}
	out := make([]Artifact, 0, len(list))
	for i, a := range list {
		switch {
		case a.Work == nil:
			out = append(out, a)
		case head[a.Work.ID] == i:
			a.Updated, a.Opened = latest[a.Work.ID].Updated, latest[a.Work.ID].Opened
			out = append(out, a)
		}
	}
	return out
}

// latestWork keeps the latest Updated and Opened across a work's files.
func latestWork(cur, a Artifact) Artifact {
	if a.Updated.After(cur.Updated) {
		cur.Updated = a.Updated
	}
	if a.Opened.After(cur.Opened) {
		cur.Opened = a.Opened
	}
	return cur
}

// headBefore: a stands for its work before b: its main page, else the
// file made first.
func headBefore(a, b Artifact) bool {
	if main := a.Work.Main; main != "" && (a.Path == main) != (b.Path == main) {
		return a.Path == main
	}
	return a.Created.Before(b.Created)
}

// renameWork gives the work workID title: the work is renamed, never a file of
// it (a page's style renamed would break it; 13/12, Antonio); a as it is
// listed now, its work's new title in it.
func (s *Server) renameWork(w http.ResponseWriter, r *http.Request, workID, title string) {
	if err := s.cfg.Artifacts.RenameWork(r.Context(), workID, title); err != nil {
		failure(w, artifactStatus(err), err)
		return
	}
	s.oneArtifact(w, r)
}

// forgetWork deletes the work workID: each of its files (with del; none, they
// stay on disk), every chat's rows of them with it. A file that cannot be
// deleted stops it there, said; the ones before it are gone.
func (s *Server) forgetWork(w http.ResponseWriter, r *http.Request, workID string, del func(string) error) {
	all, err := s.cfg.Artifacts.List(r.Context(), "")
	if err != nil {
		failure(w, artifactStatus(err), err)
		return
	}
	gone := map[string]bool{}
	for _, x := range s.workFiles(r.Context(), all, workID) {
		if del != nil && !gone[x.Path] && artifact.StateOf(x) != artifact.Missing {
			if err := del(x.Path); err != nil {
				failure(w, http.StatusConflict, fail(s.deleteCode(err), err.Error()))
				return
			}
		}
		gone[x.Path] = true
		if err := s.cfg.Artifacts.Remove(context.WithoutCancel(r.Context()), x.ID); err != nil {
			failure(w, artifactStatus(err), err)
			return
		}
		s.forgetRevisions(x)
	}
	if err := s.cfg.Artifacts.ForgetWork(context.WithoutCancel(r.Context()), workID); err != nil {
		failure(w, artifactStatus(err), err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// workFiles are the rows of the work id, every chat's.
func (s *Server) workFiles(ctx context.Context, all []artifact.Artifact, id string) []artifact.Artifact {
	works, _ := s.cfg.Artifacts.Works(ctx)
	return slices.DeleteFunc(all, func(x artifact.Artifact) bool {
		w, ok := workIn(x, works)
		return id == "" || !ok || w.ID != id
	})
}
