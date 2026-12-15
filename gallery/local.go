// local.go: the gallery in a private directory
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package gallery

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/internal/atomicfile"
	"github.com/agilira/ringil-agent-sdk/internal/indexcache"
	"github.com/agilira/ringil-agent-sdk/internal/lockfile"
)

// Local keeps the gallery in a private directory: its index, written
// atomically under its lock, and the copies in files/, each named by its
// ID.
type Local struct {
	dir string
	// MaxItems bounds the items kept: past it a save is refused, never
	// one kept forgotten. Default 10000.
	MaxItems int
	// MaxSize bounds a file saved, in bytes. Default 1 GiB.
	MaxSize int64
	now     func() time.Time
	// kept is the index as last read, for the reads (snapshot)
	kept indexcache.Cache[*index]
	// thumbs makes the small copies (thumb.go)
	thumbs thumbWork
	// sized makes the sized copies (sized.go), apart: a large one takes
	// seconds, and the grid's small copies never wait for it
	sized thumbWork
}

const (
	indexFile = "index.json"
	lockName  = ".lock"
	filesDir  = "files"
	// maxIndex bounds the index read back.
	maxIndex = 32 << 20
	// idLen is an ID's length: its content's SHA-256, in part.
	idLen = 24
	// maxName bounds a file's name sent, in bytes.
	maxName = 255
)

// NewLocal opens dir, creating it private.
func NewLocal(dir string) (*Local, error) {
	if err := os.MkdirAll(filepath.Join(dir, filesDir), 0o700); err != nil {
		return nil, errors.Wrap(err, ErrIO, "cannot create the gallery directory")
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || lockfile.CheckPrivate(info) != nil {
		return nil, errors.New(ErrIO, "the gallery directory must be a real directory of yours, not writable by others")
	}
	for _, sub := range []string{filesDir, thumbsDir} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o700); err != nil {
			return nil, errors.Wrap(err, ErrIO, "cannot create the gallery directory")
		}
		if err := removeLeftovers(filepath.Join(dir, sub), time.Now()); err != nil {
			return nil, errors.Wrap(err, ErrIO, "cannot clean the gallery directory")
		}
	}
	l := &Local{dir: dir, now: time.Now, thumbs: newThumbWork(), sized: newThumbWork()}
	if err := l.sweepThumbs(); err != nil {
		return nil, errors.Wrap(err, ErrIO, "cannot clean the gallery directory")
	}
	return l, nil
}

// leftoverAge is how old a copy cut short is before it is removed: a
// save of another process (the terminal's, the app's) under way is
// younger.
const leftoverAge = time.Hour

// removeLeftovers removes the copies a save cut short left (the program
// stopped while copying), hidden names all, never an item's (named by
// its ID): those older than leftoverAge.
func removeLeftovers(files string, now time.Time) error {
	entries, err := os.ReadDir(files)
	if err != nil {
		return err
	}
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || !strings.HasPrefix(e.Name(), ".") || now.Sub(info.ModTime()) < leftoverAge {
			continue // gone meanwhile, an item, or a save under way
		}
		if err := os.Remove(filepath.Join(files, e.Name())); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func (l *Local) maxItems() int {
	if l.MaxItems > 0 {
		return l.MaxItems
	}
	return 10000
}

func (l *Local) maxSize() int64 {
	if l.MaxSize > 0 {
		return l.MaxSize
	}
	return 1 << 30
}

type index struct {
	Version int    `json:"version"`
	Items   []Item `json:"items"`
}

// Save implements Store.
func (l *Local) Save(ctx context.Context, a artifact.Artifact, m Meta) (Item, bool, error) {
	if !Kept(a.Kind) {
		return Item{}, false, refuse("only an image, a video or a sound is kept in the gallery")
	}
	f, err := artifact.Open(a) // only the file at its very path, through no link
	if err != nil {
		return Item{}, false, errors.Wrap(err, ErrNotFound, "the file is no longer there")
	}
	defer closeFile(f)
	it := Item{Title: oneLine(a.Title, maxTitle), Tags: []string{}, Kind: a.Kind, MediaType: a.MediaType,
		Name: filepath.Base(a.Path), From: a.ID, Scope: a.Scope}
	if it.Title == "" {
		it.Title = it.Name
	}
	return l.add(ctx, it, f, m)
}

// Add implements Store.
func (l *Local) Add(ctx context.Context, name string, body io.Reader, m Meta) (Item, bool, error) {
	name = sentName(name)
	ext := strings.ToLower(filepath.Ext(name))
	mediaType := mediaTypes[ext]
	kind, _ := artifact.KindOf(name, mediaType)
	if name == "" || ext == name || mediaType == "" || !Kept(kind) {
		return Item{}, false, refuse("only an image, a video or a sound is kept in the gallery")
	}
	title := strings.TrimSpace(name[:len(name)-len(ext)])
	it := Item{Title: oneLine(title, maxTitle), Tags: []string{}, Kind: kind, MediaType: mediaType, Name: name}
	return l.add(ctx, it, body, m)
}

// sentName is the file's own name of a name sent (a path, of any
// system, kept to its last part), on one line, at most maxName bytes
// with its extension kept; "" for none.
func sentName(name string) string {
	if at := strings.LastIndexAny(name, `/\`); at >= 0 {
		name = name[at+1:]
	}
	name = oneLine(name, len(name))
	if name == "." || name == ".." {
		return ""
	}
	if ext := filepath.Ext(name); len(name) > maxName && len(ext) < maxName/2 {
		return cut(name[:len(name)-len(ext)], maxName-len(ext)) + ext
	}
	return cut(name, maxName)
}

// mediaTypes are the media sent from the computer, by extension: a
// fixed table, the same on every system (the system's own lacks some
// on Windows), of those the app shows (artifact.Inline).
var mediaTypes = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp",
	".avif": "image/avif", ".bmp": "image/bmp", ".svg": "image/svg+xml",
	".mp4": "video/mp4", ".m4v": "video/mp4", ".webm": "video/webm", ".ogv": "video/ogg",
	".mp3": "audio/mpeg", ".wav": "audio/wav", ".ogg": "audio/ogg", ".oga": "audio/ogg", ".m4a": "audio/mp4",
	".aac": "audio/aac", ".flac": "audio/flac",
}

// add keeps it, its copy read from src, with m.
func (l *Local) add(ctx context.Context, it Item, src io.Reader, m Meta) (Item, bool, error) {
	if err := apply(&it, m); err != nil {
		return Item{}, false, err
	}
	root, err := os.OpenRoot(l.dir)
	if err != nil {
		return Item{}, false, errors.Wrap(err, ErrIO, "cannot open the gallery")
	}
	defer closeRoot(root)
	tmp, err := l.copyIn(root, src, &it)
	if err != nil {
		return Item{}, false, err
	}
	kept, added, err := l.keep(ctx, root, tmp, it)
	if !added { // the same content was there, or the save failed
		err = cleanup(err, root, tmp)
	}
	return kept, added, err
}

// cleanup removes name, keeping err the first failure.
func cleanup(err error, root *os.Root, name string) error {
	rerr := root.Remove(name)
	if err == nil && rerr != nil && !os.IsNotExist(rerr) {
		return errors.Wrap(rerr, ErrIO, "cannot remove a copy")
	}
	return err
}

// copyIn copies src into files/ under a name of its own, reading it
// once: its size, SHA-256 and shape go to it. It returns that name. A
// chat's file edited since it was made is kept as it is now: what the
// person sees is what they keep.
func (l *Local) copyIn(root *os.Root, f io.Reader, it *Item) (string, error) {
	tmp := filepath.Join(filesDir, ".saving-"+strings.ToLower(rand.Text()[:12]))
	h := sha256.New()
	n := &counter{}
	src := io.TeeReader(io.LimitReader(f, l.maxSize()+1), io.MultiWriter(h, n))
	if err := atomicfile.WriteFrom(root, tmp, src); err != nil {
		return "", errors.Wrap(err, ErrIO, "cannot copy the file into the gallery")
	}
	if n.n == 0 {
		return "", cleanup(refuse("the file is empty"), root, tmp)
	}
	if n.n > l.maxSize() {
		return "", cleanup(refuse("the file is too large for the gallery"), root, tmp)
	}
	sum := hex.EncodeToString(h.Sum(nil))
	it.ID, it.SHA256, it.Size = sum[:idLen], sum, n.n
	var err error
	if it.Shape, err = shapeIn(root, tmp, n.n, it.Kind, it.MediaType); err != nil {
		return "", cleanup(errors.Wrap(err, ErrIO, "cannot read the copy in the gallery"), root, tmp)
	}
	return tmp, nil
}

// shapeIn reads the shape of the copy at name.
func shapeIn(root *os.Root, name string, size int64, kind, mediaType string) (artifact.Shape, error) {
	f, err := atomicfile.OpenRegular(root, name)
	if err != nil {
		return artifact.Shape{}, err
	}
	defer closeFile(f)
	return artifact.Probe(f, size, kind, mediaType)
}

// keep adds it to the index, its copy moved from tmp to its own name;
// the same content there already is that item, and the copy is not
// needed (added false).
func (l *Local) keep(ctx context.Context, root *os.Root, tmp string, it Item) (Item, bool, error) {
	var kept Item
	added := false
	err := l.locked(ctx, root, func(idx *index) (bool, error) {
		if at := slices.IndexFunc(idx.Items, func(x Item) bool { return x.ID == it.ID }); at >= 0 {
			kept = idx.Items[at]
			return false, nil
		}
		if len(idx.Items) >= l.maxItems() {
			return false, refuse("the gallery is full")
		}
		if err := moveIn(root, tmp, fileOf(it)); err != nil {
			return false, err
		}
		it.Created = l.now().UTC()
		it.Updated = it.Created
		idx.Items = append(idx.Items, it)
		kept, added = it, true
		return true, nil
	})
	if err != nil && added { // the index not written: no item, so no copy (audit 11/12)
		return Item{}, false, cleanup(err, root, fileOf(it))
	}
	return kept, added, err
}

// moveIn gives the copy its own name, durably: the rename synced before
// the index names it, so a crash never leaves an item without its file.
func moveIn(root *os.Root, tmp, name string) error {
	if err := root.Rename(tmp, name); err != nil {
		return errors.Wrap(err, ErrIO, "cannot keep the file in the gallery")
	}
	if err := atomicfile.SyncDir(root, filesDir); err != nil {
		return cleanup(errors.Wrap(err, ErrIO, "cannot keep the file in the gallery"), root, name)
	}
	return nil
}

// List implements Store.
func (l *Local) List(ctx context.Context) ([]Item, error) {
	idx, err := l.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	out := slices.Clone(idx.Items)
	slices.SortStableFunc(out, func(x, y Item) int { return y.Created.Compare(x.Created) })
	return out, nil
}

// Get implements Store.
func (l *Local) Get(ctx context.Context, id string) (Item, error) {
	idx, err := l.snapshot(ctx)
	if err != nil {
		return Item{}, err
	}
	at := slices.IndexFunc(idx.Items, func(x Item) bool { return x.ID == id })
	if at < 0 {
		return Item{}, errors.New(ErrNotFound, "no such item in the gallery")
	}
	return idx.Items[at], nil
}

// snapshot is the index as it is, for a read: under no lock (it is
// replaced whole, never written in place), decoded again only when it
// changed (11/12: each tile, each range of a video, queued on the lock).
// Read only: never changed (an item's tags are shared with it).
func (l *Local) snapshot(ctx context.Context) (*index, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(l.dir)
	if err != nil {
		return nil, errors.Wrap(err, ErrIO, "cannot open the gallery")
	}
	defer closeRoot(root)
	return l.kept.Get(root, indexFile, func() (*index, error) { return readIndex(root) })
}

// Update implements Store.
func (l *Local) Update(ctx context.Context, id string, m Meta) (Item, error) {
	var updated Item
	err := l.withIndex(ctx, func(idx *index) (bool, error) {
		at := slices.IndexFunc(idx.Items, func(x Item) bool { return x.ID == id })
		if at < 0 {
			return false, errors.New(ErrNotFound, "no such item in the gallery")
		}
		it := idx.Items[at]
		if err := apply(&it, m); err != nil {
			return false, err
		}
		now := l.now().UTC()
		if m.Saved != nil {
			it.Saved = time.Time{}
			if *m.Saved {
				it.Saved = now
			}
		}
		if m != (Meta{Saved: m.Saved}) {
			it.Updated = now
		}
		idx.Items[at], updated = it, it
		return true, nil
	})
	return updated, err
}

// Opened implements Store: its Opened, nothing else (not Updated).
func (l *Local) Opened(ctx context.Context, id string) (Item, error) {
	var seen Item
	err := l.withIndex(ctx, func(idx *index) (bool, error) {
		at := slices.IndexFunc(idx.Items, func(x Item) bool { return x.ID == id })
		if at < 0 {
			return false, errors.New(ErrNotFound, "no such item in the gallery")
		}
		idx.Items[at].Opened = l.now().UTC()
		seen = idx.Items[at]
		return true, nil
	})
	return seen, err
}

// Remove implements Store.
func (l *Local) Remove(ctx context.Context, id string) error {
	root, err := os.OpenRoot(l.dir)
	if err != nil {
		return errors.Wrap(err, ErrIO, "cannot open the gallery")
	}
	defer closeRoot(root)
	return l.locked(ctx, root, func(idx *index) (bool, error) {
		at := slices.IndexFunc(idx.Items, func(x Item) bool { return x.ID == id })
		if at < 0 {
			return false, errors.New(ErrNotFound, "no such item in the gallery")
		}
		if err := removeFiles(root, idx.Items[at]); err != nil {
			return false, err
		}
		idx.Items = slices.Delete(idx.Items, at, at+1)
		return true, nil
	})
}

// RemoveMany implements Store: under one lock, the index written once
// (audit 12/12: a list's all, one by one, rewrote it each time).
func (l *Local) RemoveMany(ctx context.Context, ids []string) ([]string, error) {
	root, err := os.OpenRoot(l.dir)
	if err != nil {
		return nil, errors.Wrap(err, ErrIO, "cannot open the gallery")
	}
	defer closeRoot(root)
	gone := []string{}
	var failed error
	err = l.locked(ctx, root, func(idx *index) (bool, error) {
		idx.Items = slices.DeleteFunc(idx.Items, func(it Item) bool {
			if failed != nil || !slices.Contains(ids, it.ID) {
				return false
			}
			if failed = removeFiles(root, it); failed != nil {
				return false
			}
			gone = append(gone, it.ID)
			return true
		})
		// the index written with those deleted, even when one failed (its
		// files gone, it must leave the index)
		return len(gone) > 0, nil
	})
	if err == nil {
		err = failed
	}
	return gone, err
}

// Unlink implements Store: under one lock, the index written once.
func (l *Local) Unlink(ctx context.Context, ids []string, project string) ([]string, error) {
	out := []string{}
	err := l.withIndex(ctx, func(idx *index) (bool, error) {
		for i, it := range idx.Items {
			if !slices.Contains(ids, it.ID) || !InProject(it, project) {
				continue
			}
			idx.Items[i].Projects = slices.DeleteFunc(slices.Clone(it.Projects), func(p string) bool { return p == project })
			if len(idx.Items[i].Projects) == 0 {
				idx.Items[i].Projects = nil
			}
			out = append(out, it.ID)
		}
		return len(out) > 0, nil
	})
	return out, err
}

// Repoint implements Store: under one lock, the index written only when
// an item follows.
func (l *Local) Repoint(ctx context.Context, ids map[string]string) error {
	if len(ids) == 0 {
		return nil
	}
	return l.withIndex(ctx, func(idx *index) (bool, error) {
		changed := false
		for i, it := range idx.Items {
			if to, ok := ids[it.From]; ok && it.From != "" {
				idx.Items[i].From, changed = to, true
			}
		}
		return changed, nil
	})
}

// removeFiles deletes an item's copy and its small copies.
func removeFiles(root *os.Root, it Item) error {
	if err := root.Remove(fileOf(it)); err != nil && !os.IsNotExist(err) {
		return errors.Wrap(err, ErrIO, "cannot delete the file")
	}
	for _, name := range copiesOf(it) {
		if err := root.Remove(name); err != nil && !os.IsNotExist(err) {
			return errors.Wrap(err, ErrIO, "cannot delete a copy")
		}
	}
	return nil
}

// Path implements Store.
func (l *Local) Path(it Item) string { return filepath.Join(l.dir, fileOf(it)) }

// Open opens the item's copy to be read: a regular file in the gallery,
// never a link out of it. The caller closes it.
func (l *Local) Open(it Item) (*os.File, error) {
	root, err := os.OpenRoot(l.dir)
	if err != nil {
		return nil, errors.Wrap(err, ErrIO, "cannot open the gallery")
	}
	defer closeRoot(root)
	f, err := atomicfile.OpenRegular(root, fileOf(it))
	if err != nil {
		return nil, errors.Wrap(err, ErrNotFound, "the gallery's file is no longer there")
	}
	return f, nil
}

// fileOf is the item's copy within the directory: its ID, and its
// file's extension (the computer's program opens it by it).
func fileOf(it Item) string {
	return filepath.Join(filesDir, it.ID+extension(it.Name))
}

// extension is name's, lower case, of letters and digits only: else none.
func extension(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	if len(ext) < 2 || len(ext) > 9 {
		return ""
	}
	for _, r := range ext[1:] {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return ""
		}
	}
	return ext
}

// withIndex runs fn on the index under the lock.
func (l *Local) withIndex(ctx context.Context, fn func(*index) (bool, error)) error {
	root, err := os.OpenRoot(l.dir)
	if err != nil {
		return errors.Wrap(err, ErrIO, "cannot open the gallery")
	}
	defer closeRoot(root)
	return l.locked(ctx, root, fn)
}

// locked runs fn on the index under the directory's lock, saving the
// index when fn reports a change.
func (l *Local) locked(ctx context.Context, root *os.Root, fn func(*index) (bool, error)) error {
	lock, err := lockfile.Open(root, lockName)
	if err != nil {
		return errors.Wrap(err, ErrIO, "cannot lock the gallery")
	}
	defer closeFile(lock)
	if err := lockfile.Lock(ctx, lock); err != nil {
		return err
	}
	idx, err := readIndex(root)
	if err != nil {
		return err
	}
	changed, err := fn(idx)
	if err != nil || !changed {
		return err
	}
	data, err := json.Marshal(idx)
	if err != nil {
		return errors.Wrap(err, ErrIO, "cannot encode the gallery")
	}
	if err := atomicfile.Write(root, indexFile, data); err != nil {
		return errors.Wrap(err, ErrIO, "cannot write the gallery")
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
		return nil, errors.Wrap(err, ErrIO, "cannot read the gallery")
	}
	if json.Unmarshal(data, idx) != nil || idx.Version != 1 {
		return nil, errors.New(ErrDamaged, "the gallery's index is damaged")
	}
	// an entry the index could not have written is left out (and gone at
	// the next write): never a file named out of files/
	idx.Items = slices.DeleteFunc(idx.Items, func(it Item) bool {
		return !validID(it.ID) || !Kept(it.Kind) || it.SHA256[:min(len(it.SHA256), idLen)] != it.ID
	})
	return idx, nil
}

// validID is idLen lower-case hex digits.
func validID(id string) bool {
	if len(id) != idLen {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil && strings.ToLower(id) == id
}

// counter counts the bytes written through it.
type counter struct{ n int64 }

func (c *counter) Write(p []byte) (int, error) {
	c.n += int64(len(p))
	return len(p), nil
}

// closeRoot and closeFile close what was only read or locked: a failure
// there loses nothing, as artifact's.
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
