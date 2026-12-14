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
// folder; its files, its tabs, keep their names): its title, given when
// it was started or renamed; how many files it has; its main page, the
// one it opens on (mainPage).
type Work struct {
	Title string `json:"title"`
	Files int    `json:"files"`
	Main  string `json:"main,omitempty"`
}

// textual: a file an agent writes (a page, a document, code, a drawing in
// SVG), a work's; a picture, a video, a sound are made, the gallery's.
func textual(a artifact.Artifact) bool {
	return a.Kind == artifact.SVG || !artifact.CategoryOf(a.Kind, a.Path).Media()
}

// inWork: a is a file of a work: a text, in a folder a work was started
// in (artifact.Store.StartWork); any other folder holds files of their
// own (14/12, Antonio: a project's folder of reports is not one work).
func inWork(a artifact.Artifact, works map[string]string) bool {
	_, ok := works[filepath.Dir(a.Path)]
	return ok && textual(a)
}

// isWork: a is a file of a work, by the works there are now.
func (s *Server) isWork(ctx context.Context, a artifact.Artifact) bool {
	works, err := s.cfg.Artifacts.Works(ctx)
	return err == nil && inWork(a, works)
}

// Named is what the app names it by: its work's title, else its own.
func (a Artifact) Named() string {
	if a.Work != nil {
		return a.Work.Title
	}
	return a.Title
}

// works are the works of every chat, by their folder.
func (s *Server) works(ctx context.Context) map[string]Work {
	out := map[string]Work{}
	all, err := s.cfg.Artifacts.List(ctx, "")
	if err != nil {
		return out
	}
	titles, _ := s.cfg.Artifacts.Works(ctx)
	files := map[string][]artifact.Artifact{}
	for _, a := range all {
		dir := filepath.Dir(a.Path)
		if inWork(a, titles) && !slices.ContainsFunc(files[dir], func(x artifact.Artifact) bool { return x.Path == a.Path }) {
			files[dir] = append(files[dir], a)
		}
	}
	for dir, in := range files {
		out[dir] = Work{Title: titles[dir], Files: len(in), Main: mainPage(in, s.links.of)}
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
		dir := filepath.Dir(a.Path)
		if at, ok := head[dir]; !ok || headBefore(a, list[at]) {
			head[dir] = i
		}
		latest[dir] = latestWork(latest[dir], a)
	}
	out := make([]Artifact, 0, len(list))
	for i, a := range list {
		dir := filepath.Dir(a.Path)
		switch {
		case a.Work == nil:
			out = append(out, a)
		case head[dir] == i:
			a.Updated, a.Opened = latest[dir].Updated, latest[dir].Opened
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

// renameWork gives a's work title: the work is renamed, never a file of
// it (a page's style renamed would break it; 13/12, Antonio); a as it is
// listed now, its work's new title in it.
func (s *Server) renameWork(w http.ResponseWriter, r *http.Request, a artifact.Artifact, title string) {
	if err := s.cfg.Artifacts.RenameWork(r.Context(), filepath.Dir(a.Path), title); err != nil {
		failure(w, artifactStatus(err), err)
		return
	}
	s.oneArtifact(w, r)
}

// forgetWork deletes a's work: each of its files (with del; none, they
// stay on disk), every chat's rows of them with it. A file that cannot be
// deleted stops it there, said; the ones before it are gone.
func (s *Server) forgetWork(w http.ResponseWriter, r *http.Request, a artifact.Artifact, del func(string) error) {
	all, err := s.cfg.Artifacts.List(r.Context(), "")
	if err != nil {
		failure(w, artifactStatus(err), err)
		return
	}
	gone := map[string]bool{}
	for _, x := range s.workFiles(r.Context(), all, filepath.Dir(a.Path)) {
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
	}
	w.WriteHeader(http.StatusNoContent)
}

// workFiles are the rows of the work in dir, every chat's.
func (s *Server) workFiles(ctx context.Context, all []artifact.Artifact, dir string) []artifact.Artifact {
	works, _ := s.cfg.Artifacts.Works(ctx)
	return slices.DeleteFunc(all, func(x artifact.Artifact) bool { return filepath.Dir(x.Path) != dir || !inWork(x, works) })
}
