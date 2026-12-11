// appprojects_api.go: the projects' API (routes in appprojects.go)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"net/http"
	"os"
	"strconv"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/project"
	"github.com/agilira/ringil-agent-sdk/serve"
	"github.com/agilira/ringil-agent-sdk/trash"
)

func (c *cli) mountProjects(srv *serve.Server) {
	routes := map[string]http.HandlerFunc{
		"GET /v1/projects":                      c.listProjects,
		"POST /v1/projects":                     c.createProject,
		"POST /v1/projects/pick":                c.pickProjectFolder,
		"POST /v1/projects/folder":              c.checkProjectFolder,
		"PUT /v1/projects/{id}/files/{path...}": c.putProjectFile,
		"GET /v1/projects/{id}":                 c.getProject,
		"PATCH /v1/projects/{id}":               c.patchProject,
		"DELETE /v1/projects/{id}":              c.deleteProject,
		"GET /v1/projects/{id}/removal":         c.projectRemoval,
		"POST /v1/projects/{id}/wiki":           c.startWiki,
	}
	for pattern, h := range routes {
		srv.Mount(pattern, h)
	}
}

// withProjects runs fn on the store, or says why it cannot be opened.
func (c *cli) withProjects(w http.ResponseWriter, fn func(*project.Store)) {
	s, err := c.projectStore()
	if err != nil {
		projectFail(w, err)
		return
	}
	defer closeQuietly(s)
	fn(s)
}

// projectFail answers a project package error with its status.
func projectFail(w http.ResponseWriter, err error) {
	code := http.StatusInternalServerError
	switch {
	case errors.HasCode(err, project.ErrNotFound):
		code = http.StatusNotFound
	case errors.HasCode(err, project.ErrInput):
		code = http.StatusBadRequest
	case errors.HasCode(err, project.ErrExists):
		code = http.StatusConflict
	}
	fail(w, code, "PROJECT", describe(err))
}

// listProjects is the projects, the archived ones (?archived=true) or
// the others, in the order asked (?sort=), a page at a time (?offset=,
// ?limit=, as the conversations): the count of them in X-Total-Count,
// the archived ones' in X-Archived-Count (the app's switch to them).
func (c *cli) listProjects(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	archived := q.Get("archived") == "true"
	by, good := project.ParseOrder(q.Get("sort"))
	if !good {
		fail(w, http.StatusBadRequest, "PROJECT", "sort is changed, created or name")
		return
	}
	offset, limit, err := serve.ListPage(q)
	if err != nil {
		fail(w, http.StatusBadRequest, "PROJECT", describe(err))
		return
	}
	c.withProjects(w, func(s *project.Store) {
		list, err := s.List()
		if err != nil {
			projectFail(w, err)
			return
		}
		out, gone := []project.Project{}, 0
		for _, p := range list {
			if p.Archived {
				gone++
			}
			if p.Archived == archived {
				out = append(out, p)
			}
		}
		project.Sort(out, by)
		w.Header().Set("X-Total-Count", strconv.Itoa(len(out)))
		w.Header().Set("X-Archived-Count", strconv.Itoa(gone))
		writeJSON(w, http.StatusOK, serve.Page(out, offset, limit))
	})
}

type projectIn struct {
	Name     *string   `json:"name,omitempty"`
	Brief    *string   `json:"brief,omitempty"`
	Folder   *string   `json:"folder,omitempty"`
	Links    *[]string `json:"links,omitempty"`
	Sources  *[]string `json:"sources,omitempty"`
	Icon     *string   `json:"icon,omitempty"`
	Color    *string   `json:"color,omitempty"`
	Archived *bool     `json:"archived,omitempty"`
	Pinned   *bool     `json:"pinned,omitempty"`
	// Git, at creation: make the folder chosen a git repository when it
	// is not one (the folder Ringil makes always is).
	Git bool `json:"git,omitempty"`
}

// applyFolders applies what the project reads: its linked folders, and
// the files of its folder its wiki starts from.
func (in projectIn) applyFolders(p *project.Project) {
	if in.Links != nil {
		p.Links = *in.Links
	}
	if in.Sources != nil {
		p.Sources = *in.Sources
	}
}

func (in projectIn) apply(p *project.Project) {
	if in.Name != nil {
		p.Name = *in.Name
	}
	if in.Brief != nil {
		p.Brief = *in.Brief
	}
	if in.Folder != nil && *in.Folder != p.Folder {
		p.Folder, p.Made = *in.Folder, false // another folder: the person's
	}
	in.applyFolders(p)
	if in.Icon != nil {
		p.Icon = *in.Icon
	}
	if in.Color != nil {
		p.Color = *in.Color
	}
	in.place(p)
}

// place: pinned, a project is back in the list; archived, it leaves the
// top of it too: never both (one archived and pinned would come back
// pinned), as a chat (11/12).
func (in projectIn) place(p *project.Project) {
	if in.Pinned != nil {
		p.Pinned = *in.Pinned
		if p.Pinned {
			p.Archived = false
		}
	}
	if in.Archived != nil {
		p.Archived = *in.Archived
		if p.Archived {
			p.Pinned = false
		}
	}
}

func (c *cli) createProject(w http.ResponseWriter, r *http.Request) {
	var in projectIn
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := c.checkPlaces(&in, true); err != nil {
		projectFail(w, err)
		return
	}
	var p project.Project
	in.apply(&p)
	own := p.Folder == ""
	made, err := c.makeProjectFolder(&p)
	if err != nil {
		projectFail(w, err)
		return
	}
	// the folder Ringil made is a repository of its own (one around it, a
	// home kept in git, is not the project's); one chosen, if asked
	git := func(folder string) bool { return own || (in.Git && !isGitRepo(folder)) }
	if !c.storeProject(w, p, git) && made != "" {
		_ = os.Remove(made) // empty: just made, for a project not made
	}
}

// storeProject keeps the new project p, said on w, its folder made a
// repository when git says so; false when not kept.
func (c *cli) storeProject(w http.ResponseWriter, p project.Project, git func(folder string) bool) bool {
	kept := false
	c.withProjects(w, func(s *project.Store) {
		created, err := s.Create(p)
		if err != nil {
			projectFail(w, err)
			return
		}
		kept = true
		if git(created.Folder) {
			gitInit(created.Folder)
		}
		// the wiki waits for POST /wiki: the context the app copies in
		// after this is what it is written from (10/12)
		writeJSON(w, http.StatusCreated, created)
	})
	return kept
}

// makeProjectFolder makes the folder a new project is made with: the one
// chosen, when written by hand and not there, else its own (once the
// project would be taken). It answers the folder it made, "" for none:
// the caller removes it if the project is not made.
func (c *cli) makeProjectFolder(p *project.Project) (string, error) {
	if p.Folder != "" {
		if isDir(p.Folder) {
			return "", nil
		}
		if err := os.Mkdir(p.Folder, 0o755); err != nil { // #nosec G301 -- the folder the person named for their project
			return "", errors.Wrap(err, project.ErrInput, "cannot make "+p.Folder)
		}
		return p.Folder, nil
	}
	if err := (project.Project{ID: "p", Name: p.Name, Brief: p.Brief, Icon: p.Icon, Color: p.Color, Links: p.Links, Sources: p.Sources}).Check(); err != nil {
		return "", err // refused before a folder is made for it
	}
	dir, err := c.newProjectFolder(p.Name)
	if err != nil {
		return "", err
	}
	p.Folder, p.Made = dir, true
	return dir, nil
}

// ProjectOut is a project with its board, and its wiki's state while it
// is written in the background ("writing", "failed"; none once there).
type ProjectOut struct {
	project.Project
	Cards []project.Card `json:"cards"`
	Wiki  string         `json:"wiki,omitempty"`
}

func (c *cli) getProject(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	c.withProjects(w, func(s *project.Store) {
		p, err := s.Get(id)
		if err != nil {
			projectFail(w, err)
			return
		}
		// a folder not there (renamed, a drive away) shows no cards: the
		// page still opens, to give the project its folder again
		cards, _ := project.Cards(p.Folder)
		if p.Folder != "" && isDir(p.Folder) {
			rescan(scanKey(p.Folder), s.Seen(id)) // the page opened: a run comes, git is read meanwhile
		}
		writeJSON(w, http.StatusOK, ProjectOut{Project: p, Cards: append([]project.Card{}, cards...), Wiki: c.wikiState(p)})
	})
}

func (c *cli) patchProject(w http.ResponseWriter, r *http.Request) {
	var in projectIn
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := c.checkPlaces(&in, false); err != nil {
		projectFail(w, err)
		return
	}
	c.withProjects(w, func(s *project.Store) {
		var was string
		p, err := s.Update(r.PathValue("id"), func(p *project.Project) error { was = p.Folder; in.apply(p); return nil })
		if err != nil {
			projectFail(w, err)
			return
		}
		if was != p.Folder && was != "" {
			forgetScans(was) // what changed there is no more this project's
		}
		writeJSON(w, http.StatusOK, p)
	})
}

// deleteProject deletes a project and its folder (09/12: Delete deletes,
// as in any desktop program): the folder goes first, so a folder that
// cannot go leaves the project as it was.
func (c *cli) deleteProject(w http.ResponseWriter, r *http.Request) {
	c.withProjects(w, func(s *project.Store) {
		id := r.PathValue("id")
		p, err := s.Get(id)
		// keep: the project only, its files where they are (10/12: a
		// folder of the person's own, with more in it)
		if err == nil && !keepFolder(r) {
			err = c.removeProjectFolder(s, p, r.URL.Query().Get("forever") == "true")
		}
		if err == nil {
			err = s.Remove(id)
		}
		switch {
		case errors.HasCode(err, trash.ErrNoTrash):
			// a disk without a trash: the app asks to delete it for good
			fail(w, http.StatusConflict, string(serve.ErrNoTrash), describe(err))
			return
		case errors.HasCode(err, trash.ErrCancelled):
			fail(w, http.StatusConflict, string(serve.ErrCancelled), describe(err))
			return
		}
		if err != nil {
			projectFail(w, err)
			return
		}
		c.wikis.forget(id)
		if p.Folder != "" {
			forgetScans(p.Folder)
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

// keepFolder: the delete keeps the project's folder (?keep=); any value
// but none or "false" keeps it, so a client's "1" never trashes it.
func keepFolder(r *http.Request) bool {
	k := r.URL.Query().Get("keep")
	return k != "" && k != "false"
}
