// appprojects_api.go: the projects' API (routes in appprojects.go)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/artifact"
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
		"GET /v1/projects/{id}/files":           c.findProjectFiles,
		"GET /v1/projects/{id}":                 c.getProject,
		"PATCH /v1/projects/{id}":               c.patchProject,
		"DELETE /v1/projects/{id}":              c.deleteProject,
		"GET /v1/projects/{id}/removal":         c.projectRemoval,
		"POST /v1/projects/{id}/wiki":           c.startWiki,
		"GET /v1/projects/{id}/context":         c.getProjectContext,
		"PUT /v1/projects/{id}/context":         c.putProjectContext,
		"GET /v1/sidebar":                       c.listSidebar(srv),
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
// The workspaces are a list of their own (?workspace=true, 14/12).
func (c *cli) listProjects(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	archived := q.Get("archived") == "true"
	workspaces := q.Get("workspace") == "true"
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
			if p.Workspace != workspaces {
				continue
			}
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
	// Hidden takes it off the app's sidebar (true), until a chat of it is
	// worked on, or puts it back (false); off it, it is pinned no more.
	Hidden *bool `json:"hidden,omitempty"`
	// Opened (true): a new session starts in it now, the sidebar puts it
	// up (16/12); no change of it.
	Opened bool `json:"opened,omitempty"`
	// at is when the change is made: the time a place hidden or opened
	// keeps.
	at time.Time
	// Git, at creation: make the folder chosen a git repository when it
	// is not one (the folder Ringil makes always is).
	Git bool `json:"git,omitempty"`
	// Workspace, at creation: Folder, there already, is one to work in
	// (project.Project.Workspace): the workspace of that folder if there
	// is one, else a new one named as the folder when no name is given.
	Workspace bool `json:"workspace,omitempty"`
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
			p.Archived, p.Hidden = false, time.Time{}
		}
	}
	in.hide(p)
	if in.Opened {
		p.Opened = in.at
	}
	if in.Archived != nil {
		p.Archived = *in.Archived
		if p.Archived {
			p.Pinned = false
		}
	}
}

// hide takes the place off the sidebar, at in's time, unpinned; or puts
// it back.
func (in projectIn) hide(p *project.Project) {
	switch {
	case in.Hidden == nil:
	case *in.Hidden:
		p.Hidden, p.Pinned = in.at, false
	default:
		p.Hidden = time.Time{}
	}
}

func (c *cli) createProject(w http.ResponseWriter, r *http.Request) {
	var in projectIn
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Workspace {
		c.openWorkspace(w, in)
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
	in.at = time.Now()
	if err := c.checkPlaces(&in, false); err != nil {
		projectFail(w, err)
		return
	}
	c.withProjects(w, func(s *project.Store) {
		var was string
		p, err := s.Update(r.PathValue("id"), func(p *project.Project) error {
			if err := checkWorkspacePatch(*p, in); err != nil {
				return err
			}
			was = p.Folder
			in.apply(p)
			return nil
		})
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

// ProjectContext is a project's links as the API says them.
type ProjectContext struct {
	Context []serve.ContextFile `json:"context"`
}

func (c *cli) getProjectContext(w http.ResponseWriter, r *http.Request) {
	c.withProjects(w, func(s *project.Store) {
		p, err := s.Get(r.PathValue("id"))
		if err != nil {
			projectFail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, ProjectContext{Context: c.serving.Load().srv.ContextNow(r.Context(), p.Context)})
	})
}

// putProjectContext gives a project its links, whole: those kept, by ID,
// and the ones added, of the library or of the gallery.
func (c *cli) putProjectContext(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Keep []string     `json:"keep"`
		Link []serve.Link `json:"link"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if len(in.Keep)+len(in.Link) > artifact.MaxContext {
		fail(w, http.StatusBadRequest, "PROJECT", "a context is of at most 20 files")
		return
	}
	srv := c.serving.Load().srv
	c.withProjects(w, func(s *project.Store) {
		var p project.Project
		code, err := srv.KeepLinks(r.Context(), in.Link, "", func(add []artifact.NewContext) (err error) {
			p, err = s.SetContext(r.PathValue("id"), in.Keep, add)
			return err
		})
		switch {
		case code == 0:
			projectFail(w, err)
			return
		case err != nil:
			fail(w, code, "PROJECT", describe(err))
			return
		}
		writeJSON(w, http.StatusOK, ProjectContext{Context: srv.ContextNow(r.Context(), p.Context)})
	})
}

// projectsFollow is serve's Config.Moved: the projects' links to a file
// moved follow it; one that cannot be written says its work gone.
func (c *cli) projectsFollow(from, to string) {
	s, err := c.projectStore()
	if err != nil {
		return
	}
	defer closeQuietly(s)
	_ = s.Moved(from, to)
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

// checkWorkspacePatch rejects changes a workspace does not allow: its
// folder is fixed and it has neither linked folders nor wiki sources.
func checkWorkspacePatch(p project.Project, in projectIn) error {
	if !p.Workspace {
		return nil
	}
	if in.Folder != nil && *in.Folder != p.Folder {
		return errors.New(project.ErrInput, "a workspace is its folder: open another one for another folder")
	}
	if in.Links != nil || in.Sources != nil {
		// its context names its folder only, and it has no wiki
		// to start from files (audit 14/12)
		return errors.New(project.ErrInput, "a workspace is its folder alone: no linked folders, no wiki sources")
	}
	return nil
}

// openWorkspace answers POST /v1/projects with "workspace": the workspace
// of the folder, there already, back from the archive if it was there
// (200); else a new one (201), named as the folder unless named. Never a
// folder made, a repository started, a wiki written: the folder is the
// person's own (14/12).
func (c *cli) openWorkspace(w http.ResponseWriter, in projectIn) {
	dir, ok := c.checkWorkspaceDir(w, in)
	if !ok {
		return
	}
	c.withProjects(w, func(s *project.Store) {
		list, err := s.List()
		if err != nil {
			projectFail(w, err)
			return
		}
		existing, conflict := findWorkspace(list, dir)
		if conflict != "" {
			fail(w, http.StatusConflict, "PROJECT", "this folder is the project "+strconv.Quote(conflict)+"'s: open the project")
			return
		}
		saveWorkspace(w, s, existing, dir, in)
	})
}

// checkWorkspaceDir validates in.Folder as a workspace directory outside
// Ringil's own chats folder.
func (c *cli) checkWorkspaceDir(w http.ResponseWriter, in projectIn) (string, bool) {
	if in.Folder == nil || *in.Folder == "" {
		fail(w, http.StatusBadRequest, "PROJECT", "a workspace is a folder: choose it")
		return "", false
	}
	dir, err := c.checkPlace("the workspace's folder", *in.Folder, false)
	if err != nil {
		projectFail(w, err)
		return "", false
	}
	// a folder of the person's own: never Ringil's chats' folder, one in
	// it (a project's, a work) or one holding it (audit 14/12: every work
	// there became the workspace's)
	if chats, err := c.cwd(); err == nil && foldersOverlap(dir, chats) {
		fail(w, http.StatusBadRequest, "PROJECT", "a workspace is a folder of your own, not Ringil's: "+dir)
		return "", false
	}
	return dir, true
}

// findWorkspace looks for an existing workspace at dir, or a project
// whose folder overlaps dir.
func findWorkspace(list []project.Project, dir string) (existing *project.Project, conflict string) {
	for _, p := range list {
		// a project's own folder, or one holding it or in it: its wiki
		// and history are there; it is opened as the project (audit 14/12)
		if !p.Workspace && p.Folder != "" && foldersOverlap(dir, p.Folder) {
			return nil, p.Name
		}
	}
	want := absReal(dir)
	for i := range list {
		if list[i].Workspace && absReal(list[i].Folder) == want {
			return &list[i], ""
		}
	}
	return nil, ""
}

// saveWorkspace unarchives an existing workspace or creates a new one.
func saveWorkspace(w http.ResponseWriter, s *project.Store, existing *project.Project, dir string, in projectIn) {
	if existing != nil {
		back, err := s.Update(existing.ID, func(p *project.Project) error {
			p.Archived = false
			return nil
		})
		if err != nil {
			projectFail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, back)
		return
	}
	name := filepath.Base(dir)
	if in.Name != nil && *in.Name != "" {
		name = *in.Name
	}
	made, err := s.Create(project.Project{Name: name, Folder: dir, Workspace: true})
	if err != nil {
		projectFail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, made)
}
