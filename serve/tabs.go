// tabs.go: a work's tab made, renamed, deleted from the app (T2)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	goerrors "errors"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/agilira/go-errors"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/gallery"
	"github.com/agilira/ringil-agent-sdk/revision"
)

// maxNumbered bounds the names tried for a file or a folder: "Senza
// titolo 2.md"... past it, the folder is full of them.
const maxNumbered = 1000

// emptyDigest is the SHA-256 of a file with nothing in it.
var emptyDigest = func() string { sum := sha256.Sum256(nil); return hex.EncodeToString(sum[:]) }()

// createDocument adds a document to the work of the tab the path names
// (POST /v1/artifacts/{id}/documents, {"title"}: the «+» of a tab): an
// empty markdown file named as its title (Antonio 18/12: a title is the
// file's name), the next free name when it is taken, of the tab's chat;
// in its folder's work's folder, else beside it, in its set (one made of
// the two when it is of none). 201 with it as the list has it.
func (s *Server) createDocument(w http.ResponseWriter, r *http.Request) {
	a, ok := s.anchored(w, r)
	if !ok {
		return
	}
	var in struct {
		Title string `json:"title"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	name := artifact.FileName(in.Title, ".md", roomBeside(".md"))
	switch {
	case name == "":
		failure(w, http.StatusBadRequest, fail(ErrInput, "a document's title is its name: one is needed"))
		return
	case !artifact.Written(a):
		failure(w, http.StatusBadRequest, fail(ErrInput, "a document is added beside a written file"))
		return
	}
	s.places.Lock()
	defer s.places.Unlock()
	ctx := context.WithoutCancel(r.Context())
	a, err := s.cfg.Artifacts.Get(ctx, a.ID) // as it is now: a move done meanwhile took its ID
	if err != nil || artifact.StateOf(a) == artifact.Missing {
		failure(w, http.StatusNotFound, fail(ErrNotFound, "the file is not there"))
		return
	}
	path, err := newFile(cmp.Or(s.workDir(ctx, a), filepath.Dir(a.Path)), name)
	if err != nil {
		failure(w, http.StatusConflict, fail(ErrInput, "the document could not be made: "+err.Error()))
		return
	}
	added, err := s.cfg.Artifacts.AddBeside(ctx, artifact.Artifact{
		Path: path, Title: strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)), Kind: artifact.Markdown,
		MediaType: "text/markdown", Scope: a.Scope, SHA256: emptyDigest,
	}, a.ID)
	if err != nil {
		_ = os.Remove(path) // #nosec G703 -- newFile's, just made: a listed file's folder, a name of no separator (artifact.FileName)
		failure(w, artifactStatus(err), err)
		return
	}
	s.answer(w, r, added, http.StatusCreated, nil)
}

// newFile makes an empty file named name in dir, else name 2, name 3...
// the first free: made exclusively (never one written over; two at once
// are two), never beside a document's style left there (it would be the
// new one's).
func newFile(dir, name string) (string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	for n := 1; n <= maxNumbered; n++ {
		at := name
		if n > 1 {
			at = artifact.Numbered(name, n, roomBeside(filepath.Ext(name)))
		}
		if styled(root, at) {
			continue
		}
		f, err := root.OpenFile(at, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if goerrors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		return filepath.Join(dir, at), f.Close()
	}
	return "", goerrors.New("every name is taken")
}

// roomBeside is what a name of extension ext leaves for what goes beside
// it: a document's style's name is longer than its own (audit 19/12: a
// long one's could not be saved).
func roomBeside(ext string) int {
	doc := "a" + ext
	if kind, _ := artifact.KindOf(doc, ""); kind != artifact.Markdown {
		return 0
	}
	return max(0, len(revision.StyleOf(doc))-len(doc))
}

// styled: name, in root, is a document whose style file is there.
func styled(root *os.Root, name string) bool {
	if kind, _ := artifact.KindOf(name, ""); kind != artifact.Markdown {
		return false
	}
	_, err := root.Lstat(revision.StyleOf(name))
	return err == nil
}

// renameFile renames the file a is (Antonio 18/12: a title changed
// renames the file): its name its title's (artifact.FileName, its
// extension kept), refused when taken (ErrTaken); a document's style with
// it, its steps, every chat's row of it (each its new ID), the gallery's
// items saved from it; refused while a chat with it works, done
// later for a run that asks (renamesNow). It answers
// a as the list has it at its new place. The same name is a title only.
func (s *Server) renameFile(w http.ResponseWriter, r *http.Request, a artifact.Artifact, title string) {
	ext := filepath.Ext(a.Path)
	name, err := nameOf(a, title)
	if err != nil {
		failure(w, http.StatusBadRequest, err)
		return
	}
	s.places.Lock()
	defer s.places.Unlock()
	ctx := context.WithoutCancel(r.Context())
	a, err = s.cfg.Artifacts.Get(ctx, a.ID)
	if err != nil || artifact.StateOf(a) == artifact.Missing {
		failure(w, http.StatusNotFound, fail(ErrNotFound, "the file is not there"))
		return
	}
	if name == filepath.Base(a.Path) {
		s.cancelRename(r, a.ID)
		s.retitle(w, r, a, strings.TrimSuffix(name, ext))
		return
	}
	if !s.fileRenamesNow(w, r, a, title, filepath.Join(filepath.Dir(a.Path), name)) {
		return
	}
	ids, code, err := s.moveFile(ctx, a, name)
	if err != nil {
		failure(w, code, err)
		return
	}
	moved, err := s.cfg.Artifacts.Get(ctx, ids[a.ID])
	if err != nil {
		failure(w, artifactStatus(err), err)
		return
	}
	if gallery.Kept(moved.Kind) {
		s.renameAlike(ctx, moved.SHA256, moved.Title)
	}
	s.answer(w, r, moved, http.StatusOK, ids)
}

// fileRenamesNow is renamesNow for the file a, refused when to is taken.
func (s *Server) fileRenamesNow(w http.ResponseWriter, r *http.Request, a artifact.Artifact, title, to string) bool {
	if exists(to) && !samePath(a.Path, to) {
		failure(w, http.StatusConflict, taken())
		return false
	}
	return s.renamesNow(w, r, a, title, to, func(p string) bool { return p == a.Path })
}

// nameOf is the name title gives the file a (artifact.FileName, its
// extension kept, room left for a document's style): never none, never
// a document's style's for a file that is not one (audit 19/12: a JSON
// so renamed became Capitolo 1's style, its tab gone).
func nameOf(a artifact.Artifact, title string) (string, error) {
	ext := filepath.Ext(a.Path)
	name := artifact.FileName(title, ext, roomBeside(ext))
	switch {
	case name == "":
		return "", fail(ErrInput, "a file's title is its name: one is needed")
	case revision.IsStyle(strings.ToLower(name)) && !revision.IsStyle(strings.ToLower(a.Path)): // one on a disk of no case
		return "", fail(ErrInput, "that name is a document's style's: another is needed")
	}
	return name, nil
}

// moveFile gives the file a the name name in its folder (refused taken),
// and a document's style the same; the rows, the steps, the gallery
// follow. The rows not moved, the files are put back. Failing, it says
// the answer's code.
func (s *Server) moveFile(ctx context.Context, a artifact.Artifact, name string) (map[string]string, int, error) {
	stepped := s.cfg.Revisions != nil && a.Kind == artifact.Markdown
	if stepped {
		defer s.cfg.Revisions.Hold(revision.KeyOf(a.Path))() // no save of it meanwhile
	}
	to, err := s.renameOnDisk(a.Path, name)
	if err != nil {
		return nil, http.StatusConflict, renameFailed("file", err)
	}
	back := func() { _ = os.Rename(to, a.Path) } // #nosec G703 -- the file, back where it was
	styleBack, err := moveStyle(a, to)
	if err != nil {
		back()
		return nil, http.StatusConflict, fail(ErrInput, "the document's style could not be renamed: "+err.Error())
	}
	ids, err := s.cfg.Artifacts.MoveFile(ctx, a.Path, to, strings.TrimSuffix(filepath.Base(to), filepath.Ext(to)))
	if err != nil {
		styleBack()
		back()
		return nil, artifactStatus(err), err
	}
	if a.Kind == artifact.Markdown { // its style's rows, when an agent listed it; none is nothing to move
		styleIDs, _ := s.cfg.Artifacts.MoveFile(ctx, revision.StyleOf(a.Path), revision.StyleOf(to), "")
		maps.Copy(ids, styleIDs)
	}
	if stepped {
		_ = s.cfg.Revisions.MoveDocument(a.Path, to) // steps left behind only lose its Back
	}
	if s.cfg.Gallery != nil {
		_ = s.cfg.Gallery.Repoint(ctx, ids) // an item not followed keeps its copy
	}
	s.moved(a.Path, to)
	return ids, http.StatusOK, nil
}

// moveStyle gives the document a's style, when it has one, its name for
// the document at to; it says how to put it back (nothing, for none).
func moveStyle(a artifact.Artifact, to string) (func(), error) {
	from, at := revision.StyleOf(a.Path), revision.StyleOf(to)
	if a.Kind != artifact.Markdown || !exists(from) {
		return func() {}, nil
	}
	if err := os.Rename(from, at); err != nil { // #nosec G703 -- beside the listed file, its name ours
		return nil, err
	}
	return func() { _ = os.Rename(at, from) }, nil // #nosec G703 -- back where it was
}

// renameOnDisk renames the file at from to name in its folder, refused
// when it is taken, a document's style's name too (ErrTaken: claimName
// holds it, empty, until the file takes its place: never one written
// over); the same file by another case (a disk that tells none) is
// renamed in place. Within its folder
// alone (os.Root): name has no separator (artifact.FileName).
func (s *Server) renameOnDisk(from, name string) (string, error) {
	dir, old := filepath.Split(from)
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	if strings.EqualFold(name, old) && sameFile(root, old, name) {
		return filepath.Join(dir, name), root.Rename(old, name)
	}
	if err := claimName(root, name); err != nil {
		return "", err
	}
	if err := root.Rename(old, name); err != nil { // over the empty file claimName made for it
		_ = root.Remove(name)
		return "", err
	}
	return filepath.Join(dir, name), nil
}

// claimName makes name in root, empty, when nothing is at it nor at its
// style's name (a document's): else ErrTaken.
func claimName(root *os.Root, name string) error {
	if styled(root, name) {
		return taken()
	}
	f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if goerrors.Is(err, fs.ErrExist) {
		return taken()
	}
	if err != nil {
		return err
	}
	return f.Close()
}

// renameFailed is a rename of a file or folder (what) that failed: a
// name taken said as it is (ErrTaken), any other failure with it.
func renameFailed(what string, err error) error {
	if errors.HasCode(err, ErrTaken) {
		return err
	}
	return fail(ErrInput, "the "+what+" could not be renamed: "+err.Error())
}

// sameFile: a and b, in root, are one file.
func sameFile(root *os.Root, a, b string) bool {
	x, errA := root.Lstat(a)
	y, errB := root.Lstat(b)
	return errA == nil && errB == nil && os.SameFile(x, y)
}

// exists: something is at path.
func exists(path string) bool {
	_, err := os.Lstat(path) // #nosec G703 -- a look alone, beside a listed file, its name ours (artifact.FileName)
	return err == nil
}

// retitle gives a and every chat's row of its file title; a media of the
// gallery's the same everywhere (renameAlike). It answers a as the list
// has it.
func (s *Server) retitle(w http.ResponseWriter, r *http.Request, a artifact.Artifact, title string) {
	ctx := context.WithoutCancel(r.Context())
	renamed, err := s.cfg.Artifacts.Rename(ctx, a.ID, title)
	if err != nil {
		failure(w, artifactStatus(err), err)
		return
	}
	s.sameFile(ctx, renamed, func(x artifact.Artifact) {
		if x.Title != renamed.Title {
			_, _ = s.cfg.Artifacts.Rename(ctx, x.ID, renamed.Title)
		}
	})
	if renamed.Title != a.Title && gallery.Kept(renamed.Kind) {
		s.renameAlike(ctx, renamed.SHA256, renamed.Title)
	}
	s.answer(w, r, renamed, http.StatusOK, nil)
}

// forgetFile deletes the file a is (with del; none, it stays on disk):
// a document's style with it, every chat's row of it, its steps; its
// work forgotten when it was its last file (artifact.Store.ForgetWork).
// The file not deleted, nothing changes.
func (s *Server) forgetFile(w http.ResponseWriter, r *http.Request, a artifact.Artifact, del func(string) error) {
	ctx := context.WithoutCancel(r.Context())
	work, inWork := s.workOf(ctx, a)
	if del != nil && artifact.StateOf(a) != artifact.Missing {
		if err := del(a.Path); err != nil {
			failure(w, http.StatusConflict, fail(s.deleteCode(err), err.Error()))
			return
		}
	}
	s.dropStyle(ctx, a, del)
	if err := s.cfg.Artifacts.Remove(ctx, a.ID); err != nil {
		failure(w, artifactStatus(err), err)
		return
	}
	// the file is one, the other chats' rows of it go with it
	s.sameFile(ctx, a, func(x artifact.Artifact) { _ = s.cfg.Artifacts.Remove(ctx, x.ID) })
	s.forgetRevisions(a)
	if inWork {
		if err := s.cfg.Artifacts.ForgetWork(ctx, work.ID); err != nil {
			failure(w, artifactStatus(err), err)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// dropStyle deletes the style of the document a, when it has one (with
// del; none, it stays), and every chat's row of it: a document's, never
// left behind it (found writing T2's tests). It says the style's path,
// "" for none.
func (s *Server) dropStyle(ctx context.Context, a artifact.Artifact, del func(string) error) string {
	if a.Kind != artifact.Markdown {
		return ""
	}
	style := revision.StyleOf(a.Path)
	if del != nil && exists(style) {
		_ = del(style) // the document is deleted all the same: a style left is an orphan, no harm
	}
	if all, err := s.cfg.Artifacts.List(ctx, ""); err == nil {
		for _, x := range all {
			if x.Path == style {
				_ = s.cfg.Artifacts.Remove(ctx, x.ID)
			}
		}
	}
	return style
}

// answer is a as the list has it, with status; moved, the rows a rename
// moved (Artifact.Moved), nil for none.
func (s *Server) answer(w http.ResponseWriter, r *http.Request, a artifact.Artifact, status int, moved map[string]string) {
	var conv ConversationInfo
	if convs, err := s.Conversations(r.Context()); err == nil {
		if at := slices.IndexFunc(convs, func(c ConversationInfo) bool { return c.ID == a.Scope }); at >= 0 {
			conv = convs[at]
		}
	}
	works := s.works(r.Context())
	out := s.listedArtifact(a, conv, s.keptInGallery(r.Context()), works, s.projectFolders(r.Context()))
	s.readFile(&out, works)
	out.Moved = moved
	respond(w, status, out)
}

// orderTabs is a work's tabs dragged (T3, Antonio 19/12): the IDs of
// its files in the order given, a's work's; held as a rename is, so no
// path moves meanwhile.
func (s *Server) orderTabs(w http.ResponseWriter, r *http.Request) {
	a, ok := s.anchored(w, r)
	if !ok {
		return
	}
	var in struct {
		IDs []string `json:"ids"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	s.places.Lock()
	defer s.places.Unlock()
	ctx := context.WithoutCancel(r.Context())
	work, ok := s.workOf(ctx, a)
	if !ok {
		failure(w, http.StatusBadRequest, fail(ErrInput, "a file of no work has no order"))
		return
	}
	paths := make([]string, 0, len(in.IDs))
	for _, id := range in.IDs {
		x, err := s.cfg.Artifacts.Get(ctx, id)
		if err != nil {
			failure(w, artifactStatus(err), err)
			return
		}
		paths = append(paths, x.Path)
	}
	if err := s.cfg.Artifacts.OrderWork(ctx, work.ID, paths); err != nil {
		failure(w, artifactStatus(err), err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
