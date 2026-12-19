// works.go: a work, the folder an agent writes its files in, one artifact
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	goerrors "errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/agilira/go-errors"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/revision"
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
	// Order is the order of its files a person gave (T3: tabs dragged),
	// by paths; a file not in it comes after.
	Order []string `json:"order,omitempty"`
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
		if ok && !revision.IsStyle(a.Path) && !slices.ContainsFunc(files[w.ID], func(x artifact.Artifact) bool { return x.Path == a.Path }) {
			works[w.ID], files[w.ID] = w, append(files[w.ID], a)
		}
	}
	for id, in := range files {
		w := works[id]
		out.byID[id] = Work{ID: id, Dir: w.Dir, Title: w.Title, Files: len(in), Main: mainPage(in, s.links.of), Order: out.all.Order(w)}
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
	head, latest := workHeads(list)
	out := make([]Artifact, 0, len(list))
	for i, a := range list {
		if a.Work == nil {
			out = append(out, a)
			continue
		}
		if at, ok := head[a.Work.ID]; ok && at == i {
			a.Updated, a.Opened = latest[a.Work.ID].Updated, latest[a.Work.ID].Opened
			out = append(out, a)
		}
	}
	return out
}

// workHeads is, by work, its row's index in list (never a document's
// style: T2 #22) and its files' latest Updated and Opened.
func workHeads(list []Artifact) (map[string]int, map[string]Artifact) {
	head := map[string]int{}
	latest := map[string]Artifact{}
	for i, a := range list {
		if a.Work == nil || revision.IsStyle(a.Path) {
			continue
		}
		id := a.Work.ID
		if at, ok := head[id]; !ok || headBefore(a, list[at]) {
			head[id] = i
		}
		latest[id] = latestWork(latest[id], a)
	}
	return head, latest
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

// renameWork gives work, a's, title: the work is renamed, never a file of
// it (a page's style renamed would break it; 13/12, Antonio). A folder's
// folder is renamed with it (Antonio 18/12: a title changed renames
// what it names), its name its title's, the next free when taken, its
// title that name; refused while a chat with a file in it works. A set
// has no folder: its title alone. It answers a as it is listed now.
func (s *Server) renameWork(w http.ResponseWriter, r *http.Request, a artifact.Artifact, work artifact.Work, title string) {
	name := artifact.FileName(title, "", 0)
	switch {
	case work.Dir == "":
		name = title // a set's title is only a title
	case name == "":
		failure(w, http.StatusBadRequest, fail(ErrInput, "a work's title is its folder's name: one is needed"))
		return
	case name != filepath.Base(work.Dir):
		s.renameFolder(w, r, a, work, name)
		return
	}
	if err := s.cfg.Artifacts.RenameWork(r.Context(), work.ID, name); err != nil {
		failure(w, artifactStatus(err), err)
		return
	}
	s.oneArtifact(w, r)
}

// renameFolder gives the folder of work, a's, the name name in its
// folder, the next free when taken (same folder by another case on a
// disk that tells none is renamed in place): its files, rows, steps,
// gallery's items follow (relocateLocked, as a move); the work titled
// as it is named.
func (s *Server) renameFolder(w http.ResponseWriter, r *http.Request, a artifact.Artifact, work artifact.Work, name string) {
	s.places.Lock()
	defer s.places.Unlock()
	ctx := context.WithoutCancel(r.Context())
	a, work, err := s.folderNow(ctx, a)
	if err != nil {
		failure(w, http.StatusNotFound, err)
		return
	}
	if name == filepath.Base(work.Dir) {
		if err := s.cfg.Artifacts.RenameWork(ctx, work.ID, name); err != nil {
			failure(w, artifactStatus(err), err)
			return
		}
		s.oneArtifact(w, r)
		return
	}
	if s.workBusy(ctx, work.Dir) {
		failure(w, http.StatusConflict, fail(ErrBusy, "a session is working on this artifact: rename it when it is done"))
		return
	}
	to, err := folderTo(work.Dir, name)
	if err != nil {
		failure(w, http.StatusConflict, fail(ErrInput, "the folder could not be renamed: "+err.Error()))
		return
	}
	ids, code, err := s.relocateLocked(ctx, work.Dir, to)
	if err != nil {
		failure(w, code, err)
		return
	}
	if err := s.cfg.Artifacts.RenameWork(ctx, artifact.FolderID(to), filepath.Base(to)); err != nil {
		failure(w, artifactStatus(err), err)
		return
	}
	rel, _ := filepath.Rel(work.Dir, a.Path) // a is in its work's folder
	s.movedArtifact(w, r, a, filepath.Join(to, rel), ids)
}

// folderNow is a and its folder work as they are now (a move or rename
// done meanwhile took its ID): an error when either is gone.
func (s *Server) folderNow(ctx context.Context, a artifact.Artifact) (artifact.Artifact, artifact.Work, error) {
	now, err := s.cfg.Artifacts.Get(ctx, a.ID)
	if err != nil || artifact.StateOf(now) == artifact.Missing {
		return now, artifact.Work{}, fail(ErrNotFound, "the file is not there")
	}
	work, ok := s.workOf(ctx, now)
	if !ok || work.Dir == "" {
		return now, work, fail(ErrNotFound, "the work is no longer there")
	}
	return now, work, nil
}

// folderTo is where the folder dir renamed name goes: beside it, the
// next free name when taken; the same folder by another case (a disk
// that tells none) in place.
func folderTo(dir, name string) (string, error) {
	to := filepath.Join(filepath.Dir(dir), name)
	if strings.EqualFold(name, filepath.Base(dir)) && samePath(dir, to) {
		return to, nil
	}
	return freeName(filepath.Dir(dir), name)
}

// samePath: a and b are one file or folder on disk.
func samePath(a, b string) bool {
	x, errA := os.Lstat(a)
	y, errB := os.Lstat(b)
	return errA == nil && errB == nil && os.SameFile(x, y)
}

// freeName is name in dir, else name 2, name 3... the first nothing is
// at.
func freeName(dir, name string) (string, error) {
	for n := 1; n <= maxNumbered; n++ {
		at := name
		if n > 1 {
			at = artifact.Numbered(name, n, 0)
		}
		if !exists(filepath.Join(dir, at)) {
			return filepath.Join(dir, at), nil
		}
	}
	return "", goerrors.New("every name is taken")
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
	ctx := context.WithoutCancel(r.Context())
	for _, x := range s.workFiles(r.Context(), all, workID) {
		if code, err := s.dropWorkFile(ctx, x, del, gone); err != nil {
			failure(w, code, err)
			return
		}
	}
	if err := s.cfg.Artifacts.ForgetWork(ctx, workID); err != nil {
		failure(w, artifactStatus(err), err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// dropWorkFile deletes the row x of a work deleted and its file (with
// del, once: gone are the paths deleted), a document's style with it;
// its steps forgotten. Failing, it says the answer's code.
func (s *Server) dropWorkFile(ctx context.Context, x artifact.Artifact, del func(string) error, gone map[string]bool) (int, error) {
	if del != nil && !gone[x.Path] && artifact.StateOf(x) != artifact.Missing {
		if err := del(x.Path); err != nil {
			return http.StatusConflict, fail(s.deleteCode(err), err.Error())
		}
	}
	gone[x.Path] = true
	if style := s.dropStyle(ctx, x, del); style != "" { // its document's: its rows too
		gone[style] = true
	}
	// a style's row dropStyle took is gone already: nothing to do
	if err := s.cfg.Artifacts.Remove(ctx, x.ID); err != nil && !errors.HasCode(err, artifact.ErrNotFound) {
		return artifactStatus(err), err
	}
	s.forgetRevisions(x)
	return http.StatusOK, nil
}

// workFiles are the rows of the work id, every chat's.
func (s *Server) workFiles(ctx context.Context, all []artifact.Artifact, id string) []artifact.Artifact {
	works, _ := s.cfg.Artifacts.Works(ctx)
	return slices.DeleteFunc(all, func(x artifact.Artifact) bool {
		w, ok := workIn(x, works)
		return id == "" || !ok || w.ID != id
	})
}
