// sets.go: the works there are, of a folder or of files kept together
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package artifact

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"

	"github.com/agilira/go-errors"
)

// A work is one artifact of many files (13/12, Antonio), in one of two
// forms (18/12, Antonio: one idea of a work): a folder an agent started
// it in, its files in it or in folders of it (a site); or, where Ringil
// makes no folder (a workspace, the person's own), a set of files kept
// together by name (a CV and its letter, a report and its appendix).

// Work is the work a file is of: its ID, the same while it is where it
// is (a folder's, moved, has a new one, as its files' IDs); its folder,
// "" for a set; its title.
type Work struct {
	ID    string
	Dir   string
	Title string
}

// Set is a work of files kept together, none of a folder's: its ID,
// given once and kept, its title, its files (the one it began with
// first).
type Set struct {
	ID    string   `json:"id"`
	Title string   `json:"title"`
	Paths []string `json:"paths"`
}

// maxSet bounds the files of a set.
const maxSet = 100

// Works are the works there are: of a folder, their titles by their
// folders, and the sets. Read only.
type Works struct {
	folders map[string]string
	sets    []Set
	member  map[string]int // a set's file, its set's index in sets
	orders  map[string][]string
	begun   map[string]string // the scope each folder's was started in
}

// NewWorks are the works of folders (titles by folder) and sets, as an
// index keeps them, with the orders given folders' works (by folder).
func NewWorks(folders map[string]string, sets []Set, orders map[string][]string) Works {
	w := Works{folders: folders, sets: sets, member: map[string]int{}, orders: orders}
	for i, s := range sets {
		for _, p := range s.Paths {
			w.member[p] = i
		}
	}
	return w
}

// Folders are the works of a folder, their titles by their folders
// (the agent's workshop, the moves into a project: never a set's).
func (w Works) Folders() map[string]string { return w.folders }

// BegunIn are the folders of the works started in scope.
func (w Works) BegunIn(scope string) []string {
	var out []string
	for dir, in := range w.begun {
		if in == scope && scope != "" {
			out = append(out, dir)
		}
	}
	slices.Sort(out)
	return out
}

// Sets are the works of files kept together.
func (w Works) Sets() []Set { return w.sets }

// Of is the work of the file at path: the set it is in, by its exact
// path, before a folder's (18/12: a set's file in a folder made a work
// later stays the set's); else the folder's it is in, at any depth (a
// file in css/ is the site's: 16/12). ok false for none.
func (w Works) Of(path string) (Work, bool) {
	if i, ok := w.member[path]; ok {
		return Work{ID: w.sets[i].ID, Title: w.sets[i].Title}, true
	}
	return w.folderOf(path)
}

// folderOf is the work of a folder path is in, sets aside.
func (w Works) folderOf(path string) (Work, bool) {
	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		if title, ok := w.folders[dir]; ok {
			return Work{ID: FolderID(dir), Dir: dir, Title: title}, true
		}
		if filepath.Dir(dir) == dir {
			return Work{}, false
		}
	}
}

// FolderID is the ID of the work in folder dir.
func FolderID(dir string) string {
	sum := sha256.Sum256([]byte("work\x00" + dir))
	return "d-" + hex.EncodeToString(sum[:12])
}

// newSetID is a new set's ID, never derived from its files (they come
// and go; the work stays the same).
func newSetID() string {
	var b [12]byte
	_, _ = rand.Read(b[:]) // crypto/rand never fails (Go 1.24)
	return "s-" + hex.EncodeToString(b[:])
}

// setID: an ID a set can have (newSetID's).
func setID(id string) bool {
	hexPart, ok := strings.CutPrefix(id, "s-")
	b, err := hex.DecodeString(hexPart)
	return ok && err == nil && len(b) == 12 && hex.EncodeToString(b) == hexPart
}

// Gather implements Store.
func (l *Local) Gather(ctx context.Context, title string, paths ...string) (Work, error) {
	title = cleanTitle(title)
	if len(paths) == 0 {
		return Work{}, errors.New(ErrInput, "a set needs its files")
	}
	var got Work
	err := l.locked(ctx, func(idx *index) (bool, error) {
		works := NewWorks(idx.Works, idx.Sets, idx.Orders)
		at, err := idx.gatherable(works, paths)
		if err != nil {
			return false, err
		}
		if at < 0 {
			if title == "" {
				return false, errors.New(ErrInput, "a new set needs a title")
			}
			idx.Sets = append(idx.Sets, Set{ID: newSetID(), Title: title})
			at = len(idx.Sets) - 1
		}
		s := &idx.Sets[at]
		for _, p := range paths {
			if !slices.Contains(s.Paths, p) {
				s.Paths = append(s.Paths, p)
			}
		}
		if len(s.Paths) > maxSet {
			return false, errors.New(ErrInput, "a set has at most 100 files")
		}
		got = Work{ID: s.ID, Title: s.Title}
		return true, nil
	})
	return got, err
}

// Written: a file an agent writes (a page, a document, code, a drawing
// in SVG), a work's; a picture, a video, a sound are made, the
// gallery's, of no work.
func Written(a Artifact) bool {
	return a.Kind == SVG || !CategoryOf(a.Kind, a.Path).Media()
}

// gatherable checks paths can be one set: each a written file the index
// has (audit 18/12: a picture gathered was a member no list showed, and
// kept its set alive once the rest was gone), none a folder work's (its
// folder keeps it), none of two sets. It says the set they are of
// already, -1 for none.
func (idx *index) gatherable(works Works, paths []string) (int, error) {
	at := -1
	for _, p := range paths {
		if err := idx.gatherableFile(p); err != nil {
			return -1, err
		}
		i, in := works.member[p]
		if !in {
			if _, folder := works.folderOf(p); folder {
				return -1, errors.New(ErrInput, "a file of a folder's work is kept by its folder")
			}
			continue
		}
		if at >= 0 && at != i {
			return -1, errors.New(ErrInput, "these files are of two works")
		}
		at = i
	}
	return at, nil
}

// gatherableFile: p is a written file the index has.
func (idx *index) gatherableFile(p string) error {
	switch {
	case !cleanPath(p):
		return errors.New(ErrInput, "a set's file is a clean absolute path")
	case !slices.ContainsFunc(idx.Artifacts, func(a Artifact) bool { return a.Path == p }):
		return errors.New(ErrNotFound, "no such artifact").WithUserMessage("The artifact is no longer there.")
	case !slices.ContainsFunc(idx.Artifacts, func(a Artifact) bool { return a.Path == p && Written(a) }):
		return errors.New(ErrInput, "a picture, a video, a sound is the gallery's, of no work")
	}
	return nil
}

// readSets are the sets the index has: one it cannot read is none, a
// file a set before has already is left out of the later one, never
// the artifacts or the folders' titles with them.
func readSets(raw json.RawMessage) []Set {
	var read []Set
	if len(raw) == 0 || json.Unmarshal(raw, &read) != nil {
		return nil
	}
	var out []Set
	seen, ids := map[string]bool{}, map[string]bool{}
	for _, s := range read {
		if ids[s.ID] {
			continue
		}
		if kept, ok := s.read(seen); ok {
			ids[s.ID] = true
			out = append(out, kept)
		}
	}
	return out
}

// read is s as the index can keep it: its ID and title as Gather gives
// them, its files clean and none seen in a set before (seen gets them);
// ok false for none.
func (s Set) read(seen map[string]bool) (Set, bool) {
	if !setID(s.ID) || s.Title == "" || cleanTitle(s.Title) != s.Title {
		return Set{}, false
	}
	paths := cleanPaths(s.Paths, seen)
	if len(paths) == 0 || len(paths) > maxSet {
		return Set{}, false
	}
	// a set left out takes none of its files from the ones after it
	for _, p := range paths {
		seen[p] = true
	}
	return Set{ID: s.ID, Title: s.Title, Paths: paths}, true
}

// cleanPaths are paths clean, once each, none seen.
func cleanPaths(paths []string, seen map[string]bool) []string {
	var out []string
	for _, p := range paths {
		if cleanPath(p) && !seen[p] && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// Key is what the work of the file at path is known by, for what is said
// of it (its details, a link to it): its folder, its set's ID, else, of
// no work, the file's own path.
func (w Works) Key(path string) string {
	work, ok := w.Of(path)
	switch {
	case !ok:
		return path
	case work.Dir != "":
		return work.Dir
	}
	return work.ID
}

// Linked is the work a link's key (Ref.Artifact) is to, as it is now: its
// key, another's when a file linked alone is of a work since, and its
// files among rows still there, each once; none, it is gone. One rule for
// the app, which says so, and the agent, which reads them.
func (w Works) Linked(rows []Artifact, key string) (string, []Artifact) {
	if slices.ContainsFunc(rows, func(a Artifact) bool { return a.Path == key }) {
		key = w.Key(key)
	}
	var out []Artifact
	for _, a := range rows {
		if w.Key(a.Path) == key && !slices.ContainsFunc(out, func(x Artifact) bool { return x.Path == a.Path }) && isThere(a) {
			out = append(out, a)
		}
	}
	return key, out
}
