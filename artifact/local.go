// local.go: the artifacts' anchors in a private directory
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package artifact

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/internal/atomicfile"
	"github.com/agilira/ringil-agent-sdk/internal/indexcache"
	"github.com/agilira/ringil-agent-sdk/internal/lockfile"
)

// Local keeps the artifacts in one index of a private directory, written
// atomically under its lock. The files themselves are never copied.
type Local struct {
	dir string
	// MaxArtifacts bounds the artifacts kept; adding past it forgets the
	// one updated longest ago. Default 10000.
	MaxArtifacts int
	// now is the clock, for tests.
	now func() time.Time
	// kept is the index as last read, for the reads (snapshot)
	kept indexcache.Cache[*index]
}

const (
	indexFile = "index.json"
	lockName  = ".lock"
	// maxIndex bounds the index file read back.
	maxIndex = 64 << 20
	// maxScope and maxPath bound a scope's name and a path, in bytes.
	maxScope = 256
	maxPath  = 4096
)

// NewLocal opens dir, creating it private.
func NewLocal(dir string) (*Local, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, errors.Wrap(err, ErrIO, "cannot create the artifact directory")
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || lockfile.CheckPrivate(info) != nil {
		return nil, errors.New(ErrIO, "the artifact directory must be a real directory of yours, not writable by others")
	}
	return &Local{dir: dir, now: time.Now}, nil
}

func (l *Local) maxArtifacts() int {
	if l.MaxArtifacts > 0 {
		return l.MaxArtifacts
	}
	return 10000
}

type index struct {
	Version   int        `json:"version"`
	Artifacts []Artifact `json:"artifacts"`
	// Works are the titles given to works, by their folder. Never
	// changed in type: an index read with another would lose them all.
	Works map[string]string `json:"works,omitempty"`
	// Sets are the works of files kept together (18/12), a field of
	// their own for that reason.
	Sets []Set `json:"sets,omitempty"`
	// Orders are the orders a person gave a folder's work's files (T3:
	// tabs dragged), by its folder; a set's is its files'.
	Orders map[string][]string `json:"orders,omitempty"`
	// Details are what a person said of works (T3b), by Works.Key.
	Details map[string]Details `json:"details,omitempty"`
	// Begun are the scopes (conversations) works were started in, by their
	// folder: one with no artifact yet is its chat's by this.
	Begun map[string]string `json:"begun,omitempty"`
}

// idOf is the ID of the file at path in scope: the same file added again
// there has the same.
func idOf(scope, path string) string {
	sum := sha256.Sum256([]byte(scope + "\x00" + path))
	return hex.EncodeToString(sum[:12])
}

// Add implements Store.
func (l *Local) Add(ctx context.Context, a Artifact) (Artifact, error) {
	if err := check(a); err != nil {
		return Artifact{}, err
	}
	a.Title = cleanTitle(a.Title)
	titled := a.Title != "" // added again without one, it keeps its own
	if !titled {
		a.Title = filepath.Base(a.Path)
	}
	a.ID = idOf(a.Scope, a.Path)
	a.Updated = l.now().UTC()
	a.Created = a.Updated
	err := l.locked(ctx, func(idx *index) (bool, error) {
		l.put(idx, &a, titled)
		return true, nil
	})
	if err != nil {
		return Artifact{}, err
	}
	return a, nil
}

// put lists a, made (its ID, its dates) and checked, in idx: in place of
// the same file added before in its chat, its dates and card kept (and
// its title, a not titled); the oldest dropped past the bound.
func (l *Local) put(idx *index, a *Artifact, titled bool) {
	at := slices.IndexFunc(idx.Artifacts, func(x Artifact) bool { return x.ID == a.ID })
	if at >= 0 && a.Sent { // looked at again: as it was, its file as it is
		was := idx.Artifacts[at]
		was.Size, was.SHA256 = a.Size, a.SHA256
		*a, idx.Artifacts[at] = was, was
		return
	}
	if at >= 0 {
		a.Sent = idx.Artifacts[at].Sent // the person's own file never enters the library
		a.Created, a.Opened, a.Before = idx.Artifacts[at].Created, idx.Artifacts[at].Opened, idx.Artifacts[at].Before
		a.CopyOf = cmp.Or(a.CopyOf, idx.Artifacts[at].CopyOf)
		a.PrintedFrom, a.Reworked = idx.Artifacts[at].PrintedFrom, idx.Artifacts[at].Reworked
		// its chat shows it where it was made (audit 14/12: an
		// add_artifact after took its card away)
		a.Call = cmp.Or(idx.Artifacts[at].Call, a.Call)
		if !titled {
			a.Title = idx.Artifacts[at].Title
		}
		idx.Artifacts = slices.Delete(idx.Artifacts, at, at+1)
	}
	idx.Artifacts = append(idx.Artifacts, *a)
	if over := len(idx.Artifacts) - l.maxArtifacts(); over > 0 {
		// the files sent go first: looking at them empties no library
		slices.SortStableFunc(idx.Artifacts, func(x, y Artifact) int {
			if x.Sent != y.Sent {
				return map[bool]int{true: -1, false: 1}[x.Sent]
			}
			return x.Updated.Compare(y.Updated)
		})
		idx.Artifacts = idx.Artifacts[over:]
		idx.keepWorks()
	}
}

// check refuses an artifact the index cannot keep.
func check(a Artifact) error {
	switch {
	case a.Scope == "" || len(a.Scope) > maxScope || !validText(a.Scope):
		return errors.New(ErrInput, "an artifact's scope is 1-256 bytes of text")
	case !cleanPath(a.Path):
		return errors.New(ErrInput, "an artifact's path is a clean absolute path")
	case !validDigest(a.SHA256) || a.Size < 0:
		return errors.New(ErrInput, "an artifact has its file's size and SHA-256")
	}
	return checkOthers(a)
}

// checkOthers refuses the other paths of an artifact the index cannot keep.
func checkOthers(a Artifact) error {
	switch {
	case a.CopyOf != "" && !cleanPath(a.CopyOf):
		return errors.New(ErrInput, "the file an artifact is a copy of is a clean absolute path")
	case len(a.Before) > maxBefore || slices.ContainsFunc(a.Before, func(p string) bool { return !cleanPath(p) }):
		return errors.New(ErrInput, "an artifact's paths before are clean absolute paths, a few")
	}
	return nil
}

// maxBefore bounds the paths kept of an artifact moved again and again:
// the oldest go first.
const maxBefore = 16

// cleanPath is an absolute, clean path of text, bounded.
func cleanPath(p string) bool {
	return filepath.IsAbs(p) && len(p) <= maxPath && validText(p) && filepath.Clean(p) == p
}

// List implements Store.
func (l *Local) List(ctx context.Context, scope string) ([]Artifact, error) {
	idx, err := l.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	var out []Artifact
	for _, a := range idx.Artifacts {
		if !a.Sent && (scope == "" || a.Scope == scope) {
			out = append(out, a)
		}
	}
	slices.SortStableFunc(out, func(x, y Artifact) int { return y.Updated.Compare(x.Updated) })
	return out, nil
}

// Get implements Store.
func (l *Local) Get(ctx context.Context, id string) (Artifact, error) {
	idx, err := l.snapshot(ctx)
	if err != nil {
		return Artifact{}, err
	}
	at := slices.IndexFunc(idx.Artifacts, func(x Artifact) bool { return x.ID == id })
	if at < 0 {
		return Artifact{}, errors.New(ErrNotFound, "no such artifact")
	}
	return idx.Artifacts[at], nil
}

// snapshot is the index as it is, for a read: under no lock (the index
// is replaced whole, never written in place), decoded again only when it
// changed (11/12: each picture shown, each range of a video, queued on
// the lock and decoded the whole index). Read only: never changed.
func (l *Local) snapshot(ctx context.Context) (*index, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(l.dir)
	if err != nil {
		return nil, errors.Wrap(err, ErrIO, "cannot open the artifact directory")
	}
	defer closeRoot(root)
	return l.kept.Get(root, indexFile, func() (*index, error) { return readIndex(root) })
}

// Remove implements Store.
func (l *Local) Remove(ctx context.Context, id string) error {
	return l.locked(ctx, func(idx *index) (bool, error) {
		n := len(idx.Artifacts)
		idx.Artifacts = slices.DeleteFunc(idx.Artifacts, func(x Artifact) bool { return x.ID == id })
		if len(idx.Artifacts) == n {
			return false, errors.New(ErrNotFound, "no such artifact")
		}
		idx.keepWorks()
		return true, nil
	})
}

// Rename implements Store: the title is cleaned as one added, and an
// empty one is refused.
func (l *Local) Rename(ctx context.Context, id, title string) (Artifact, error) {
	title = cleanTitle(title)
	if title == "" {
		return Artifact{}, errors.New(ErrInput, "a title is needed")
	}
	return l.change(ctx, id, func(a *Artifact) bool {
		a.Title = title
		return true
	})
}

// Edited implements Store.
func (l *Local) Edited(ctx context.Context, id string, size int64, sha256 string) (Artifact, error) {
	if !validDigest(sha256) || size < 0 {
		return Artifact{}, errors.New(ErrInput, "an artifact has its file's size and SHA-256")
	}
	return l.change(ctx, id, func(a *Artifact) bool {
		a.Size, a.SHA256, a.Updated = size, sha256, l.now().UTC()
		return true
	})
}

// RenameFrom gives the artifact id names title, only while its title is
// from: a title given meanwhile (the person's) stays (audit 13/12).
func (l *Local) RenameFrom(ctx context.Context, id, from, title string) (Artifact, error) {
	title = cleanTitle(title)
	if title == "" {
		return Artifact{}, errors.New(ErrInput, "a title is needed")
	}
	return l.change(ctx, id, func(a *Artifact) bool {
		if a.Title != from {
			return false
		}
		a.Title = title
		return true
	})
}

// change applies fn to the artifact id names, under the lock, and keeps
// the index when fn changed it.
func (l *Local) change(ctx context.Context, id string, fn func(*Artifact) bool) (Artifact, error) {
	var got Artifact
	err := l.locked(ctx, func(idx *index) (bool, error) {
		at := slices.IndexFunc(idx.Artifacts, func(x Artifact) bool { return x.ID == id })
		if at < 0 {
			return false, errors.New(ErrNotFound, "no such artifact")
		}
		changed := fn(&idx.Artifacts[at])
		got = idx.Artifacts[at]
		return changed, nil
	})
	return got, err
}

// Opened implements Store.
func (l *Local) Opened(ctx context.Context, id string) (Artifact, error) {
	return l.change(ctx, id, func(a *Artifact) bool {
		a.Opened = l.now().UTC()
		return true
	})
}

// RemoveScope implements Store.
func (l *Local) RemoveScope(ctx context.Context, scope string) error {
	return l.locked(ctx, func(idx *index) (bool, error) {
		n := len(idx.Artifacts)
		idx.Artifacts = slices.DeleteFunc(idx.Artifacts, func(x Artifact) bool { return x.Scope == scope })
		idx.keepWorks()
		return len(idx.Artifacts) != n, nil
	})
}

// locked runs fn on the index under the directory's lock, saving the
// index when fn reports a change.
func (l *Local) locked(ctx context.Context, fn func(*index) (bool, error)) error {
	return l.lockedRoot(ctx, func(_ *os.Root, idx *index) (bool, error) {
		return fn(idx)
	})
}

// lockedRoot runs fn on the open root and index under the directory's
// lock, saving the index when fn reports a change and sweeping any
// context files no longer referenced afterward (still under the lock).
func (l *Local) lockedRoot(ctx context.Context, fn func(*os.Root, *index) (bool, error)) error {
	root, err := os.OpenRoot(l.dir)
	if err != nil {
		return errors.Wrap(err, ErrIO, "cannot open the artifact directory")
	}
	defer closeRoot(root)
	lock, err := lockfile.Open(root, lockName)
	if err != nil {
		return errors.Wrap(err, ErrIO, "cannot lock the artifacts")
	}
	defer closeFile(lock)
	if err := lockfile.Lock(ctx, lock); err != nil {
		return err
	}
	idx, err := readIndex(root)
	if err != nil {
		return err
	}
	had := idx.contextIDs()
	changed, err := fn(root, idx)
	if err != nil || !changed {
		return err
	}
	if err := writeIndex(root, idx); err != nil {
		return err
	}
	if droppedContext(had, idx) {
		sweepContextRoot(root, idx)
	}
	return nil
}

// writeIndex saves idx in root, whole or not at all.
func writeIndex(root *os.Root, idx *index) error {
	data, err := json.Marshal(idx)
	if err != nil {
		return errors.Wrap(err, ErrIO, "cannot encode the index")
	}
	if err := atomicfile.Write(root, indexFile, data); err != nil {
		return errors.Wrap(err, ErrIO, "cannot write the index")
	}
	return nil
}

func readIndex(root *os.Root) (*index, error) {
	idx := &index{Version: 1}
	data, err := atomicfile.Read(root, indexFile, maxIndex)
	if os.IsNotExist(err) {
		return idx, nil
	}
	if err != nil {
		return nil, errors.Wrap(err, ErrIO, "cannot read the index")
	}
	var read struct {
		Version   int             `json:"version"`
		Artifacts []Artifact      `json:"artifacts"`
		Works     json.RawMessage `json:"works"`
		Sets      json.RawMessage `json:"sets"`
		Orders    json.RawMessage `json:"orders"`
		Details   json.RawMessage `json:"details"`
		Begun     json.RawMessage `json:"begun"`
	}
	if json.Unmarshal(data, &read) != nil || read.Version != 1 {
		return nil, errors.New(ErrDamaged, "the artifact index is damaged")
	}
	idx.Artifacts, idx.Works, idx.Sets = read.Artifacts, readWorks(read.Works), readSets(read.Sets)
	idx.Orders, idx.Details = readOrders(read.Orders), readDetails(read.Details)
	if json.Unmarshal(read.Begun, &idx.Begun) != nil {
		idx.Begun = nil
	}
	// An entry the index could not have written is left out (and gone at
	// the next write), so that one never blocks the others.
	idx.Artifacts = slices.DeleteFunc(idx.Artifacts, func(a Artifact) bool {
		return check(a) != nil || a.ID != idOf(a.Scope, a.Path)
	})
	for i, a := range idx.Artifacts {
		idx.Artifacts[i].Kind = kindNow(a)
	}
	return idx, nil
}

// kindNow is a kind known since a was kept (a video kept as a file
// before 06/12, an email before 11/12, an Office file before 28/12); else a's own.
func kindNow(a Artifact) string {
	if k, _ := KindOf(a.Path, a.MediaType); a.Kind == File && (Played(k) || k == Email || k == Office) {
		return k
	}
	return a.Kind
}

// validText is valid UTF-8 without control characters.
func validText(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func validDigest(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := range len(s) {
		b := s[i]
		if (b < '0' || b > '9') && (b < 'a' || b > 'f') {
			return false
		}
	}
	return true
}

func closeRoot(r *os.Root) {
	if err := r.Close(); err != nil {
		return
	}
}

func closeFile(f *os.File) {
	if err := f.Close(); err != nil {
		return
	}
}
