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

// ProjectFolder is a project's folder, absolute and real, and whether the
// project is archived (Config.ProjectFolders).
type ProjectFolder struct {
	Dir      string
	Archived bool
	// Tag is what a media made in the project's chats is found by in the
	// gallery: the project's name, "" for none (a workspace).
	Tag string
}

// projectFolders are the projects' folders, by project (Config.ProjectFolders);
// none when it is not set or cannot say.
func (s *Server) projectFolders(ctx context.Context) map[string]ProjectFolder {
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
func projectAt(path string, folders map[string]ProjectFolder) string {
	best, at := "", ""
	for id, f := range folders {
		dir := f.Dir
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

// projectsDir is where the projects' folders are, in the working folder.
const projectsDir = "Projects"

// MediaFolder is the folder, in the working folder and beside projectsDir,
// of the images made in the chats of no project that are no work's.
const MediaFolder = "Media"

// Reserved: name, whatever its case, is a folder's of the working folder
// that no work may have (audit 24/12: a work renamed Media took every
// chat's images in, and with it into a project).
func Reserved(name string) bool {
	return strings.EqualFold(name, MediaFolder) || strings.EqualFold(name, projectsDir)
}

// generic: the work in folder dir ("" for none) is one in the working
// folder itself (Documents/Ringil/<work>): one made for no project, the
// only kind moved into one (13/12, Antonio); a project's, a workspace's
// stay.
func (s *Server) generic(dir string) bool {
	if dir == "" || s.cfg.Workdir == "" {
		return false
	}
	rel, ok := placeIn(dir, s.cfg.Workdir)
	return ok && rel != "." && filepath.Dir(rel) == "."
}

// moves are the projects the work in folder dir can be moved into: those
// whose folder Ringil keeps among the projects' of the working folder
// (Projects/<x>); one elsewhere (a repository) is a workspace, not one
// of them.
func (s *Server) moves(dir string, folders map[string]ProjectFolder) []string {
	if !s.generic(dir) || workspace(dir, folders) {
		return nil
	}
	var out []string
	for id, f := range folders {
		if rel, ok := placeIn(f.Dir, filepath.Join(s.cfg.Workdir, projectsDir)); ok && !f.Archived && rel != "." && filepath.Dir(rel) == "." {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

// workspace: dir is a project's folder (an archived one's too), in one,
// or holds one: someone's place, never moved (audit 13/12: two projects'
// folder was offered).
func workspace(dir string, folders map[string]ProjectFolder) bool {
	for _, f := range folders {
		if _, ok := placeIn(f.Dir, dir); ok {
			return true
		}
		if _, ok := placeIn(dir, f.Dir); ok {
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
	s.places.Lock()
	defer s.places.Unlock()
	ctx := context.WithoutCancel(r.Context())
	now, err := s.cfg.Artifacts.Get(ctx, a.ID) // as it is now: a rename or move done meanwhile took its ID
	if err != nil {
		failure(w, artifactStatus(err), err)
		return
	}
	a = now
	folders := s.projectFolders(ctx)
	// a work's folder; a set has none and moves nowhere (18/12): moves
	// says none for ""
	from := s.workDir(ctx, a)
	if !slices.Contains(s.moves(from, folders), in.Project) {
		failure(w, http.StatusConflict, fail(ErrInput, "this artifact cannot be moved into that project"))
		return
	}
	if s.workBusy(ctx, from, "") {
		failure(w, http.StatusConflict, fail(ErrBusy, "a session is working on this artifact: move it when it is done"))
		return
	}
	to := freeFolder(filepath.Join(folders[in.Project].Dir, filepath.Base(from)))
	ids, code, err := s.relocateLocked(ctx, from, to)
	if err != nil {
		failure(w, code, err)
		return
	}
	rel, _ := filepath.Rel(from, a.Path) // a is in from: its work's
	s.movedArtifact(w, r, a, filepath.Join(to, rel), ids)
}

// relocate moves the work in folder from to folder to, not taken: its
// files, its rows (each file's new ID by its old, returned), the
// gallery's items saved from them (16/12: they follow the file) and its
// own history away in a repository. Failing, it says the answer's code.
func (s *Server) relocate(ctx context.Context, from, to string) (map[string]string, int, error) {
	s.places.Lock()
	defer s.places.Unlock()
	return s.relocateLocked(ctx, from, to)
}

// relocateLocked is relocate with s.places held.
func (s *Server) relocateLocked(ctx context.Context, from, to string) (map[string]string, int, error) {
	// from is a work's folder of the artifacts' rows, to a project's
	// folder of the host's: never a path a request gave
	if err := os.Rename(from, to); err != nil { // #nosec G703 -- folders of the server's own stores
		return nil, http.StatusConflict, fail(ErrInput, "the folder could not be moved: "+err.Error())
	}
	ids, err := s.cfg.Artifacts.MoveWork(ctx, from, to)
	if err != nil {
		// as it was: the rows still say from; that failing too, where
		// the files are now is said
		if back := os.Rename(to, from); back != nil { // #nosec G703 -- the same two folders, back
			return nil, http.StatusConflict, fail(ErrInput, "the artifact was moved to "+to+" but could not be listed there: "+err.Error())
		}
		return nil, artifactStatus(err), err
	}
	if s.cfg.Gallery != nil {
		// the work is moved all the same: an item not followed keeps its
		// copy, only its way back to the file is lost
		_ = s.cfg.Gallery.Repoint(ctx, ids)
	}
	s.moved(from, to)
	if s.cfg.Revisions != nil {
		_ = s.cfg.Revisions.MoveFolder(from, to) // a document whose steps stay behind only loses its Back
	}
	s.ownHistoryAway(to)
	return ids, http.StatusOK, nil
}

// moved tells the host of a file or a folder moved (Config.Moved).
func (s *Server) moved(from, to string) {
	if s.cfg.Moved != nil {
		s.cfg.Moved(from, to)
	}
}

// ownHistoryAway takes a work's own .git, moved into a project kept in
// git, to the trash (Config.Delete): the project's repository keeps it
// from then on, as git keeps no repository in another (audit 13/12: its
// files were never saved, and said unsaved at each run). In the trash,
// not gone: it can be put back. None taken (no trash, none asked), it
// stays.
func (s *Server) ownHistoryAway(dir string) {
	own := filepath.Join(dir, ".git")
	if _, err := os.Lstat(own); err != nil || s.cfg.Delete == nil || !inGit(filepath.Dir(dir)) {
		return
	}
	_ = s.cfg.Delete(own) // the work is moved all the same
}

// workBusy: a chat with a file in dir, but the one that moves ("" for
// none), is running (its agent may write there still: the work would be
// split, audit 13/12).
func (s *Server) workBusy(ctx context.Context, dir, but string) bool {
	return s.busy(ctx, but, inFolder(dir))
}

func inFolder(dir string) func(path string) bool {
	return func(path string) bool {
		_, in := placeIn(path, dir)
		return in
	}
}

// busy: a chat with a file at a path of them, or with one open beside it,
// but the one named, is running; not knowing is busy.
func (s *Server) busy(ctx context.Context, but string, of func(path string) bool) bool {
	convs, err := s.Conversations(ctx)
	if err != nil {
		return true
	}
	running := map[string]bool{}
	for _, c := range convs {
		running[c.ID] = c.Running && (but == "" || c.ID != but)
	}
	all, err := s.cfg.Artifacts.List(ctx, "")
	if err != nil {
		return true
	}
	open := s.openInRuns(but)
	return slices.ContainsFunc(all, func(x artifact.Artifact) bool { return of(x.Path) && (running[x.Scope] || open[x.ID]) })
}

// openInRuns are the artifacts open beside the chats running, but the one
// named: its agent is told to change them where they are.
func (s *Server) openInRuns(but string) map[string]bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]bool{}
	for _, j := range s.runs {
		if j.finished() || but != "" && j.conversation == but {
			continue
		}
		j.mu.Lock()
		if j.open.Artifact != "" {
			out[j.open.Artifact] = true
		}
		for _, id := range j.open.Tabs {
			if id != "" {
				out[id] = true
			}
		}
		j.mu.Unlock()
	}
	return out
}

// movedArtifact answers a, of its chat, now at path, with ids, each
// moved row's new ID by its old (Artifact.Moved).
func (s *Server) movedArtifact(w http.ResponseWriter, r *http.Request, a artifact.Artifact, path string, ids map[string]string) {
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
	moved := list.Artifacts[at]
	moved.Moved = ids
	respond(w, http.StatusOK, moved)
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

// inGit: dir is in a git repository (its own .git, or a folder's above).
func inGit(dir string) bool {
	for d := filepath.Clean(dir); ; d = filepath.Dir(d) {
		if _, err := os.Lstat(filepath.Join(d, ".git")); err == nil { // #nosec G703 -- a look alone: whether a chat's own work folder, or one above, has a .git
			return true
		}
		if filepath.Dir(d) == d {
			return false
		}
	}
}
