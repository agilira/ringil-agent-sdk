// workmove.go: a work of the working folder moved into a project's
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/agilira/ringil-agent-sdk/artifact"
)

// projectFolders are the projects' folders, by project (Config.ProjectFolders);
// none when it is not set or cannot say.
func (s *Server) projectFolders(ctx context.Context) map[string]string {
	if s.cfg.ProjectFolders == nil {
		return nil
	}
	folders, err := s.cfg.ProjectFolders(ctx)
	if err != nil {
		return nil
	}
	return folders
}

// projectAt is the project whose folder path is in (13/12, Antonio: where
// a work is says its project, not the chat that made it); "" for none.
func projectAt(path string, folders map[string]string) string {
	best, at := "", ""
	for id, dir := range folders {
		_, ok := placeIn(path, dir)
		// the nearest folder; two projects of one, the first by id, the
		// same each time (audit 13/12)
		if ok && (len(dir) > len(best) || len(dir) == len(best) && (at == "" || id < at)) {
			best, at = dir, id
		}
	}
	return at
}

// placeIn: path is dir or in it, rel its place there.
func placeIn(path, dir string) (string, bool) {
	rel, err := filepath.Rel(dir, path)
	if err != nil || filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return rel, true
}

// generic: a is a file of a work of the working folder itself
// (Documents/Ringil/<work>): one made for no project, the only kind moved
// into one (13/12, Antonio); a project's, a workspace's stay.
func (s *Server) generic(a artifact.Artifact) bool {
	if !s.inWork(a) {
		return false
	}
	rel, _ := placeIn(filepath.Dir(a.Path), s.cfg.Workdir)
	return filepath.Dir(rel) == "."
}

// moves are the projects a's work can be moved into: those whose folder
// Ringil keeps among the projects' of the working folder (Projects/<x>);
// one elsewhere (a repository) is a workspace, not one of them.
func (s *Server) moves(a artifact.Artifact, folders map[string]string) []string {
	if !s.generic(a) || workspace(filepath.Dir(a.Path), folders) {
		return nil
	}
	var out []string
	for id, dir := range folders {
		if rel, ok := placeIn(dir, filepath.Join(s.cfg.Workdir, projectsDir)); ok && rel != "." && filepath.Dir(rel) == "." {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

// workspace: dir is a project's folder, in one, holds one, or is a
// repository (its own .git): someone's place, never moved (audit 13/12:
// two projects' folder was offered, its .git and AGENTS.md with it).
func workspace(dir string, folders map[string]string) bool {
	if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
		return true
	}
	for _, f := range folders {
		if _, ok := placeIn(f, dir); ok {
			return true
		}
		if _, ok := placeIn(dir, f); ok {
			return true
		}
	}
	return false
}

// moveArtifact moves a's work into a project's folder (POST
// /v1/artifacts/{id}/move): its folder whole, its files' rows with it,
// and answers a at its new place (its ID new: an ID is its place's).
func (s *Server) moveArtifact(w http.ResponseWriter, r *http.Request) {
	a, ok := s.anchored(w, r)
	if !ok {
		return
	}
	var in struct {
		Project string `json:"project"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	folders := s.projectFolders(r.Context())
	if !slices.Contains(s.moves(a, folders), in.Project) {
		failure(w, http.StatusConflict, fail(ErrInput, "this artifact cannot be moved into that project"))
		return
	}
	from := filepath.Dir(a.Path)
	if s.workBusy(r.Context(), from) {
		failure(w, http.StatusConflict, fail(ErrBusy, "a session is working on this artifact: move it when it is done"))
		return
	}
	to := freeFolder(filepath.Join(folders[in.Project], filepath.Base(from)))
	if err := os.Rename(from, to); err != nil {
		failure(w, http.StatusConflict, fail(ErrInput, "the folder could not be moved: "+err.Error()))
		return
	}
	if err := s.cfg.Artifacts.MoveWork(context.WithoutCancel(r.Context()), from, to); err != nil {
		// as it was: the rows still say from; that failing too, where
		// the files are now is said
		if back := os.Rename(to, from); back != nil {
			failure(w, http.StatusConflict, fail(ErrInput, "the artifact was moved to "+to+" but could not be listed there: "+err.Error()))
			return
		}
		failure(w, artifactStatus(err), err)
		return
	}
	s.movedArtifact(w, r, a, filepath.Join(to, filepath.Base(a.Path)))
}

// workBusy: a chat with a file in dir is running (its agent may write
// there still: the work would be split, audit 13/12).
func (s *Server) workBusy(ctx context.Context, dir string) bool {
	convs, err := s.Conversations(ctx)
	if err != nil {
		return true
	}
	running := map[string]bool{}
	for _, c := range convs {
		running[c.ID] = c.Running
	}
	all, err := s.cfg.Artifacts.List(ctx, "")
	if err != nil {
		return true
	}
	return slices.ContainsFunc(all, func(x artifact.Artifact) bool {
		_, in := placeIn(x.Path, dir)
		return in && running[x.Scope]
	})
}

// movedArtifact answers a, of its chat, now at path.
func (s *Server) movedArtifact(w http.ResponseWriter, r *http.Request, a artifact.Artifact, path string) {
	list, err := s.ListArtifacts(r.Context(), a.Scope)
	if err != nil {
		failure(w, artifactStatus(err), err)
		return
	}
	at := slices.IndexFunc(list.Artifacts, func(x Artifact) bool { return x.Path == path })
	if at < 0 {
		failure(w, http.StatusNotFound, fail(ErrNotFound, "the artifact is no longer there"))
		return
	}
	respond(w, http.StatusOK, list.Artifacts[at])
}

// freeFolder is dir, else dir-2, dir-3... the first not taken.
func freeFolder(dir string) string {
	at := dir
	for n := 2; ; n++ {
		if _, err := os.Lstat(at); os.IsNotExist(err) {
			return at
		}
		at = dir + "-" + strconv.Itoa(n)
	}
}
