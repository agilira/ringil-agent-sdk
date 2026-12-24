// chatmove.go: a chat moved into a project or a workspace, with its works
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"

	goerrors "github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
)

// ConversationMoved says what moving a chat did (16/12, Antonio: a chat
// moved takes what it made with it): the works that went with it, those
// that stayed and why, and each moved file's new ID by its old one (an
// app showing one opens it again by it).
type ConversationMoved struct {
	Project string            `json:"project"`
	Moved   []MovedWork       `json:"moved"`
	Kept    []KeptWork        `json:"kept"`
	IDs     map[string]string `json:"ids"`
}

// MovedWork is a work that went with its chat: its title, its folder now;
// or an image of no work: its title, its file.
type MovedWork struct {
	Title  string `json:"title"`
	Folder string `json:"folder"`
}

// KeptWork is a work that stayed where it was, with why: exists (the
// place has a folder of its name: never written over), busy (another
// chat is working in it, or shows it), no_folder (the project has none), failed (it
// could not be moved).
type KeptWork struct {
	Title  string `json:"title"`
	Folder string `json:"folder"`
	Reason string `json:"reason"`
}

// Why a work stayed (KeptWork.Reason).
const (
	keptExists   = "exists"
	keptBusy     = "busy"
	keptNoFolder = "no_folder"
	keptFailed   = "failed"
)

// MoveConversation moves a chat that is not working into project (a
// project or a workspace) and its works with it: each one made in the
// working folder itself (Documents/Ringil/<work>), whole, into the
// place's folder. Into a folder Ringil keeps (Projects/<x>) a name taken
// goes beside it (-2); into a folder of the person's, never over one of
// theirs: that work stays, said. A project's works, files alone and
// those elsewhere stay where they are.
func (s *Server) MoveConversation(ctx context.Context, id, project string) (ConversationMoved, error) {
	folders, err := s.canMove(ctx, id, project)
	if err != nil {
		return ConversationMoved{}, err
	}
	if err := s.idle(ctx, id); err != nil {
		return ConversationMoved{}, err
	}
	return s.moveChat(ctx, id, project, folders)
}

// moveChat moves the chat id, its agent not at work, into project.
func (s *Server) moveChat(ctx context.Context, id, project string, folders map[string]ProjectFolder) (ConversationMoved, error) {
	// its works read first: that failing, the chat is where it was
	works, err := s.ownWorks(ctx, id)
	if err != nil {
		return ConversationMoved{}, err
	}
	images, err := s.ownImages(ctx, id)
	if err != nil {
		return ConversationMoved{}, err
	}
	if err := s.ChangeConversation(ctx, id, ConversationChange{Project: &project}); err != nil {
		return ConversationMoved{}, err
	}
	out := ConversationMoved{Project: project, Moved: []MovedWork{}, Kept: []KeptWork{}, IDs: map[string]string{}}
	place, ok := folders[project]
	for _, dir := range slices.Sorted(maps.Keys(works)) {
		if !ok {
			out.Kept = append(out.Kept, KeptWork{works[dir], dir, keptNoFolder})
			continue
		}
		s.moveWork(ctx, id, dir, works[dir], place.Dir, folders, &out)
	}
	s.moveImages(context.WithoutCancel(ctx), id, images, place.Dir, &out)
	return out, nil
}

// moveImages takes a chat's own images, of no work, into the folder of
// the media of place; those that stay are said in out (audit 24/12: they
// stayed behind, unsaid, and the agent could not read them any more).
func (s *Server) moveImages(ctx context.Context, id string, images []artifact.Artifact, place string, out *ConversationMoved) {
	s.places.Lock()
	defer s.places.Unlock()
	for _, a := range images {
		why, to := keptFailed, filepath.Join(place, MediaFolder, filepath.Base(a.Path))
		switch {
		case place == "":
			why = keptNoFolder
		case s.othersToo(ctx, id, a):
			why = keptBusy
		default:
			if ids, err := s.moveImage(ctx, a, place, to); err == nil {
				maps.Copy(out.IDs, ids)
				out.Moved = append(out.Moved, MovedWork{a.Title, to})
				continue
			} else if goerrors.HasCode(err, ErrTaken) {
				why = keptExists
			}
		}
		out.Kept = append(out.Kept, KeptWork{a.Title, a.Path, why})
	}
}

// othersToo: another chat than id shows a too, or has it open while running,
// and keeps it where it is.
func (s *Server) othersToo(ctx context.Context, id string, a artifact.Artifact) bool {
	if s.openInRuns(id)[a.ID] {
		return true
	}
	all, err := s.cfg.Artifacts.List(ctx, "")
	return err != nil || slices.ContainsFunc(all, func(x artifact.Artifact) bool { return x.Path == a.Path && x.Scope != id })
}

// moveImage moves a's file to to (inside place's real MediaFolder, never
// through a symlink or over an existing file), its rows and the gallery's
// item with it; the rows not moved, the file is put back.
func (s *Server) moveImage(ctx context.Context, a artifact.Artifact, place, to string) (map[string]string, error) {
	if err := mediaFolderIn(place); err != nil {
		return nil, err
	}
	if err := moveNew(a.Path, to); err != nil {
		return nil, err
	}
	ids, err := s.cfg.Artifacts.MoveFile(ctx, a.Path, to, "")
	if err != nil {
		return nil, errors.Join(err, os.Rename(to, a.Path)) // #nosec G703 -- the same file, back
	}
	if s.cfg.Gallery != nil {
		_ = s.cfg.Gallery.Repoint(ctx, ids) // an item not followed keeps its copy
	}
	s.moved(a.Path, to)
	return ids, nil
}

// mediaFolderIn makes place's MediaFolder, a real folder, no symlink.
func mediaFolderIn(place string) error {
	root, err := os.OpenRoot(place)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	if err := root.MkdirAll(MediaFolder, 0o750); err != nil {
		return err
	}
	if info, err := root.Lstat(MediaFolder); err != nil || !info.IsDir() {
		return fail(ErrInput, "media folder is not a directory")
	}
	return nil
}

// moveNew moves the file from to to, never over one there: by a hard link,
// which refuses it, or a rename on a disk that has none.
func moveNew(from, to string) error {
	if exists(to) {
		return taken()
	}
	err := os.Link(from, to) // #nosec G703 -- a file of the artifacts' rows, into a checked MediaFolder
	switch {
	case err == nil:
		if err := os.Remove(from); err != nil { // #nosec G703 -- source of the link just created
			return errors.Join(err, os.Remove(to)) // #nosec G703 -- roll back new link
		}
		return nil
	case os.IsExist(err) || exists(to):
		return taken()
	}
	return os.Rename(from, to) // #nosec G703 -- the same, where there are no hard links
}

// ownImages are the chat id's images of no work, still there.
func (s *Server) ownImages(ctx context.Context, id string) ([]artifact.Artifact, error) {
	if s.cfg.Artifacts == nil {
		return nil, nil
	}
	list, err := s.cfg.Artifacts.List(ctx, id)
	return slices.DeleteFunc(list, func(a artifact.Artifact) bool {
		return !s.ownMedia(a) || artifact.StateOf(a) == artifact.Missing
	}), err
}

// canMove: chat id may go into project, named
// and not archived; the projects' folders, read for the move.
func (s *Server) canMove(ctx context.Context, id, project string) (map[string]ProjectFolder, error) {
	if err := agent.ValidateSessionID(id); err != nil {
		return nil, err
	}
	if project == "" {
		return nil, fail(ErrInput, "give the project to move it into")
	}
	folders := s.projectFolders(ctx)
	if folders[project].Archived {
		return nil, fail(ErrInput, "an archived project takes no chat")
	}
	return folders, nil
}

// moveWork moves the work in dir, of title, with its chat id into the
// folder place, or says why it stays, in out.
func (s *Server) moveWork(ctx context.Context, id, dir, title, place string, folders map[string]ProjectFolder, out *ConversationMoved) {
	to, why := s.workPlace(ctx, id, dir, place, folders)
	if why == "" {
		ids, _, err := s.relocate(context.WithoutCancel(ctx), dir, to)
		if err == nil {
			maps.Copy(out.IDs, ids)
			out.Moved = append(out.Moved, MovedWork{title, to})
			return
		}
		why = keptFailed
	}
	out.Kept = append(out.Kept, KeptWork{title, dir, why})
}

// idle: the chat id is there and not working (its agent may write in
// its works still: they would be split, as a work's own move).
func (s *Server) idle(ctx context.Context, id string) error {
	list, err := s.Conversations(ctx)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(list, func(c ConversationInfo) bool { return c.ID == id })
	switch {
	case at < 0 || !s.exists(ctx, id):
		return fail(ErrNotFound, "no conversation "+id)
	case list[at].Running:
		return fail(ErrBusy, "the chat is working: move it when it is done")
	}
	return nil
}

// ownWorks are the works the chat id has files in that were made in the
// working folder itself (generic), still there: their titles by their
// folders.
func (s *Server) ownWorks(ctx context.Context, id string) (map[string]string, error) {
	if s.cfg.Artifacts == nil {
		return nil, nil
	}
	list, err := s.cfg.Artifacts.List(ctx, id)
	if err != nil {
		return nil, err
	}
	works, err := s.cfg.Artifacts.Works(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, a := range list {
		// a set's files stay where they are (18/12): its Dir is ""
		w, _ := workIn(a, works)
		dir := w.Dir
		if _, seen := out[dir]; seen || !s.generic(dir) {
			continue
		}
		if info, err := os.Stat(dir); err == nil && info.IsDir() { // #nosec G703 -- a work's folder of the artifacts' rows, never a request's path
			out[dir] = cmp.Or(w.Title, filepath.Base(dir))
		}
	}
	return out, nil
}

// workPlace is where the work in dir goes in the place's folder, or why
// it stays: a folder of the person's is never written over; one that is
// a project's or holds one (a workspace's) moves nowhere; another chat
// working in it waits.
func (s *Server) workPlace(ctx context.Context, id, dir, place string, folders map[string]ProjectFolder) (string, string) {
	to := filepath.Join(place, filepath.Base(dir))
	switch {
	case workspace(dir, folders):
		return "", keptFailed
	case s.workBusy(ctx, dir, id):
		return "", keptBusy
	case s.ringils(place):
		return freeFolder(to), ""
	}
	if _, err := os.Lstat(to); !os.IsNotExist(err) {
		return "", keptExists
	}
	return to, ""
}

// ringils: dir is a project's folder Ringil keeps (Projects/<x> in the
// working folder).
func (s *Server) ringils(dir string) bool {
	if s.cfg.Workdir == "" {
		return false
	}
	rel, ok := placeIn(dir, filepath.Join(s.cfg.Workdir, projectsDir))
	return ok && rel != "." && filepath.Dir(rel) == "."
}

// moveConversation is POST /v1/conversations/{id}/move {"project"}.
func (s *Server) moveConversation(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Project string `json:"project"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	out, err := s.MoveConversation(r.Context(), r.PathValue("id"), in.Project)
	if err != nil {
		failure(w, status(err), err)
		return
	}
	respond(w, http.StatusOK, out)
}
