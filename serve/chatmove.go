// chatmove.go: a chat moved into a project or a workspace, with its works
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"cmp"
	"context"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"

	agent "github.com/agilira/ringil-agent-sdk"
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

// MovedWork is a work that went with its chat: its title, its folder now.
type MovedWork struct {
	Title  string `json:"title"`
	Folder string `json:"folder"`
}

// KeptWork is a work that stayed where it was, with why: exists (the
// place has a folder of its name: never written over), busy (another
// chat is working in it), no_folder (the project has none), failed (it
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
	return out, nil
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
