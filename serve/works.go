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
	"unicode"
	"unicode/utf8"

	"github.com/agilira/ringil-agent-sdk/artifact"
)

// Work is a work as the app shows it (13/12, Antonio: the artifact is the
// folder; its files, its tabs, keep their names): its title, the one
// given, else its home page's, its only file's, else its folder's name;
// how many files it has.
type Work struct {
	Title string `json:"title"`
	Files int    `json:"files"`
}

// textual: a file an agent writes (a page, a document, code, a drawing in
// SVG), a work's; a picture, a video, a sound are made, the gallery's.
func textual(a artifact.Artifact) bool {
	return a.Kind == artifact.SVG || !artifact.CategoryOf(a.Kind, a.Path).Media()
}

// inWork: a is a file of a work: a text, in a folder of the working
// folder that is neither the working folder itself, nor Projects, nor a
// project's own folder (Projects/<name>), where files of many works sit.
func (s *Server) inWork(a artifact.Artifact) bool {
	if s.cfg.Workdir == "" || !textual(a) {
		return false
	}
	rel, err := filepath.Rel(s.cfg.Workdir, filepath.Dir(a.Path))
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return false
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	return parts[0] != projectsDir || len(parts) > 2
}

// projectsDir is where the projects' folders are, in the working folder.
const projectsDir = "Projects"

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
		if s.inWork(a) && !slices.ContainsFunc(files[dir], func(x artifact.Artifact) bool { return x.Path == a.Path }) {
			files[dir] = append(files[dir], a)
		}
	}
	for dir, in := range files {
		title := titles[dir]
		if title == "" {
			title = workTitle(dir, in)
		}
		out[dir] = Work{Title: title, Files: len(in)}
	}
	return out
}

// workTitle is a work's title when none was given: its home page's, its
// only file's, else its folder's name as words (post-social-natale: Post
// social natale).
func workTitle(dir string, files []artifact.Artifact) string {
	if at := slices.IndexFunc(files, func(a artifact.Artifact) bool { return home(a.Path) }); at >= 0 {
		return files[at].Title
	}
	if len(files) == 1 {
		return files[0].Title
	}
	words := strings.Join(strings.FieldsFunc(filepath.Base(dir), func(r rune) bool { return r == '-' || r == '_' }), " ")
	first, size := utf8.DecodeRuneInString(words)
	return string(unicode.ToUpper(first)) + words[size:]
}

// home: a site's home page, by its name.
func home(path string) bool {
	name := strings.ToLower(filepath.Base(path))
	return name == "index.html" || name == "index.htm"
}

// onePerWork is list with one row per work (13/12, Antonio: a page and
// its style were three artifacts): of a folder's files, its home page,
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

// headBefore: a stands for its work before b: a home page, else the file
// made first.
func headBefore(a, b Artifact) bool {
	if home(a.Path) != home(b.Path) {
		return home(a.Path)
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
	for _, x := range s.workFiles(all, filepath.Dir(a.Path)) {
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
func (s *Server) workFiles(all []artifact.Artifact, dir string) []artifact.Artifact {
	return slices.DeleteFunc(all, func(x artifact.Artifact) bool { return filepath.Dir(x.Path) != dir || !s.inWork(x) })
}
