// memorydir.go: the folder of the memory, chosen in the app, and its move
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/json"
	stderrors "errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/backup"
)

// memoryMoveFile holds a move of the memory asked in the app, done at
// serve's next start: ringil.yaml names the folder the memory is in, and
// changes only once it is there (the file is read again while serve runs,
// and a run in between must find the memory where it is).
const memoryMoveFile = "memory-move.json"

// memoryMove is the move asked: To, "" for the default folder; Error, the
// reason the last try failed (the memory stayed where it was).
type memoryMove struct {
	To    string `json:"to"`
	Error string `json:"error,omitzero"`
}

// memoryRoot is the folder of the memory: memory_store.dir, else memory in
// ringil's config directory. It holds the user's memory (a SQLite file
// with the sqlite store), its files (notes/) and the chats' own (chats/).
func (c *cli) memoryRoot() (string, error) {
	if d := c.conf().Memory.Dir; d != "" {
		return d, nil
	}
	return c.defaultMemoryRoot()
}

func (c *cli) defaultMemoryRoot() (string, error) {
	base, err := c.configDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "ringil", "memory"), nil
}

// memoryDirIO is the memory folder's API body.
type memoryDirIO struct {
	// Dir is where the memory is now; Default, the folder with none set.
	Dir     string `json:"dir"`
	Default string `json:"default"`
	// Next is the folder it moves to at serve's next start ("" none);
	// Failed why the last move did not happen.
	Next   string `json:"next,omitzero"`
	Failed string `json:"failed,omitzero"`
	// Remote names the server that keeps the short memories (chroma,
	// mem0): the folder then holds the memory's files only.
	Remote string `json:"remote,omitzero"`
	Pick   bool   `json:"pick,omitzero"`
	Fixed  string `json:"fixed,omitzero"`
}

// The memory folder's API, mounted with the settings:
//
//	GET /v1/settings/memory-dir   {"dir","default","next"?,"failed"?,"remote"?,"pick"?,"fixed"?}
//	PUT /v1/settings/memory-dir   {"dir"} move the memory there at serve's next start ("" the default; the folder it is in: no move)
func (c *cli) mountMemoryDir(srv interface {
	Mount(pattern string, h http.Handler)
}) {
	srv.Mount("GET /v1/settings/memory-dir", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		now, err := c.memoryDirNow()
		if err != nil {
			fail(w, http.StatusConflict, "SETTINGS_NO_FILE", describe(err))
			return
		}
		writeJSON(w, http.StatusOK, now)
	}))
	srv.Mount("PUT /v1/settings/memory-dir", http.HandlerFunc(c.putMemoryDir))
}

func (c *cli) memoryDirNow() (memoryDirIO, error) {
	dir, err := c.memoryRoot()
	if err != nil {
		return memoryDirIO{}, err
	}
	def, err := c.defaultMemoryRoot()
	if err != nil {
		return memoryDirIO{}, err
	}
	out := memoryDirIO{Dir: dir, Default: def, Pick: c.canPick()}
	if k := c.conf().Memory.Kind; k == "chroma" || k == "mem0" {
		out.Remote = k
	}
	if c.inContainer() {
		out.Fixed = "container"
	}
	if m, ok := c.pendingMemoryMove(); ok {
		out.Next, out.Failed = cmpOr(m.To, def), m.Error
	}
	return out, nil
}

// putMemoryDir keeps the move asked for serve's next start, once the
// folder can take the memory: empty or not there yet.
func (c *cli) putMemoryDir(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Dir string `json:"dir"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if c.inContainer() {
		fail(w, http.StatusConflict, "SETTINGS_FIXED", "in a container the memory stays in the configuration volume")
		return
	}
	now, err := c.memoryDirNow()
	if err != nil {
		fail(w, http.StatusConflict, "SETTINGS_NO_FILE", describe(err))
		return
	}
	to, err := c.checkMemoryDir(in.Dir, now)
	if err != nil {
		fail(w, http.StatusBadRequest, "SETTINGS_INPUT", describe(err))
		return
	}
	if err := c.keepMemoryMove(to, now); err != nil {
		fail(w, http.StatusInternalServerError, "SETTINGS_WRITE", describe(err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// checkMemoryDir is the folder asked as kept: "" for the default; the
// folder the memory is in already is no move (the same "").
func (c *cli) checkMemoryDir(raw string, now memoryDirIO) (string, error) {
	if raw == "" || filepath.Clean(raw) == filepath.Clean(now.Default) {
		return "", nil
	}
	if !filepath.IsAbs(raw) {
		return "", errors.New(ErrUsage, "the folder is an absolute path")
	}
	if err := gatePath("the memory's folder", raw); err != nil {
		return "", err
	}
	dir := filepath.Clean(raw)
	if dir == filepath.Clean(now.Dir) {
		return dir, nil
	}
	if err := cmp.Or(c.notOwn(dir, "the memory's folder"), c.outsideWorkdirs(dir)); err != nil {
		return "", err
	}
	if inside(dir, now.Dir) || inside(now.Dir, dir) {
		return "", errors.New(ErrUsage, "the memory's folder and the new one cannot hold each other")
	}
	return dir, emptyOrAbsent(dir)
}

// inside: p is in dir, or is dir, links followed as far as they exist.
func inside(p, dir string) bool {
	rel, err := filepath.Rel(realOrSelf(dir), realOrSelf(p))
	return err == nil && filepath.IsLocal(rel)
}

// realOrSelf is p with its links resolved, from its nearest folder there.
func realOrSelf(p string) string {
	tail := ""
	for cur := filepath.Clean(p); ; cur = filepath.Dir(cur) {
		if real, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(real, tail)
		}
		if filepath.Dir(cur) == cur {
			return filepath.Clean(p)
		}
		tail = filepath.Join(filepath.Base(cur), tail)
	}
}

// emptyOrAbsent: dir can take the memory, nothing in it to mix with.
func emptyOrAbsent(dir string) error {
	entries, err := os.ReadDir(dir)
	switch {
	case stderrors.Is(err, fs.ErrNotExist):
		if !isDir(filepath.Dir(dir)) {
			return errors.New(ErrUsage, "the folder that would hold it is not there: "+filepath.Dir(dir))
		}
		return nil
	case err != nil:
		return errors.Wrap(err, ErrUsage, "the folder cannot be read: "+dir)
	case len(entries) > 0:
		return errors.New(ErrUsage, "choose an empty folder: "+dir+" holds files already")
	}
	return nil
}

// keepMemoryMove writes the move for the next start; to the folder the
// memory is in, it takes a move asked before back.
func (c *cli) keepMemoryMove(to string, now memoryDirIO) error {
	path, err := c.memoryMovePath()
	if err != nil {
		return err
	}
	if cmpOr(to, now.Default) == filepath.Clean(now.Dir) {
		if err := os.Remove(path); err != nil && !stderrors.Is(err, fs.ErrNotExist) {
			return errors.Wrap(err, ErrUsage, "cannot take the move back")
		}
		return nil
	}
	data, err := json.Marshal(memoryMove{To: to})
	if err != nil {
		return errors.Wrap(err, ErrUsage, "cannot keep the move")
	}
	return writePrivateFile(path, data)
}

func (c *cli) memoryMovePath() (string, error) {
	root, err := c.stateRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, memoryMoveFile), nil
}

func (c *cli) pendingMemoryMove() (memoryMove, bool) {
	path, err := c.memoryMovePath()
	if err != nil {
		return memoryMove{}, false
	}
	data, err := os.ReadFile(path) // #nosec G304 -- ringil's own file in its config directory
	if err != nil {
		return memoryMove{}, false
	}
	var m memoryMove
	if json.Unmarshal(data, &m) != nil {
		return memoryMove{}, false
	}
	return m, true
}

// finishMemoryMove does the move asked, at serve's start before any run,
// with the state to itself: another ringil using the memory (a run in a
// terminal, a second serve) would write into the folder copied and then
// removed; with one running, the move waits for the next start. An
// error: serve could not hold the state again, and stops.
func (c *cli) finishMemoryMove() (err error) {
	m, ok := c.pendingMemoryMove()
	if !ok || m.Error != "" {
		return nil
	}
	back, err := c.stateAlone()
	if err != nil {
		if stderrors.Is(err, errStateLost) {
			return err
		}
		c.note("  * the memory moves at a start with no other ringil running: " + describe(err))
		return nil
	}
	defer func() { err = back() }()
	from, merr := c.memoryRoot()
	if merr == nil {
		merr = c.moveMemoryTo(from, m.To)
	}
	c.memoryMoved(m, from, merr)
	return nil
}

// memoryMoved records how the move went: done, the request goes; failed,
// it stays with the reason, for the app to say.
func (c *cli) memoryMoved(m memoryMove, from string, err error) {
	path, perr := c.memoryMovePath()
	if perr != nil {
		return
	}
	var left *leftBehind
	switch {
	case stderrors.As(err, &left):
		_ = os.Remove(path)
		c.note("  * the memory moved; " + describe(err))
	case err != nil:
		m.Error = describe(err)
		if data, jerr := json.Marshal(m); jerr == nil {
			_ = writePrivateFile(path, data)
		}
		c.note("  * the memory stays in " + from + ": " + m.Error)
	default:
		_ = os.Remove(path)
		c.note("  * the memory moved to " + cmpOr(m.To, "its default folder"))
	}
}

// leftBehind is a move done whose old folder could not be removed whole.
type leftBehind struct{ dir string }

func (l *leftBehind) Error() string {
	return "its old folder could not be removed whole, remove it by hand: " + l.dir
}

// stateAlone gives up this process's shared hold on the state and takes
// it alone; back gives it up and holds it shared again. Between the two
// an import may take the state: serve waits for it to end, and stops
// (errStateLost) rather than run without its hold.
func (c *cli) stateAlone() (back func() error, err error) {
	root, err := c.stateRoot()
	if err != nil {
		return nil, err
	}
	c.releaseState()
	alone, err := backup.Alone(root)
	if err != nil {
		return nil, cmp.Or(c.holdStateAgain(), err)
	}
	return func() error {
		_ = alone()
		return c.holdStateAgain()
	}, nil
}

// errStateLost: serve could not take its shared hold on the state back.
var errStateLost = stderrors.New("ringil could not hold its state again (an import of it is running): start it again when the import ends")

// holdStateAgain takes the shared hold back, waiting up to a minute for
// an import that took the state meanwhile.
func (c *cli) holdStateAgain() error {
	for range 120 {
		if c.useState() == nil {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return errStateLost
}

// memoryRootOr is the memory's folder (the one chosen for it, if one is),
// else def.
func (c *cli) memoryRootOr(def string) string {
	if mem, err := c.memoryRoot(); err == nil {
		return mem
	}
	return def
}

// moveMemoryTo copies the memory, names the new folder in ringil.yaml and,
// once that is in force, removes the original. Until then nothing is
// lost: a failure removes only what the copy made.
func (c *cli) moveMemoryTo(from, to string) error {
	dest, err := c.moveTarget(to)
	if err != nil {
		return err
	}
	made, err := copyInto(from, dest)
	if err != nil {
		made()
		return err
	}
	if err := c.nameMemoryDir(to); err != nil {
		made() // ringil.yaml unchanged: the copy goes
		return err
	}
	if c.conf().Memory.Dir != to {
		// written but not read back yet: both copies stay, the next start
		// uses the new one
		return &leftBehind{dir: from}
	}
	if err := os.RemoveAll(from); err != nil {
		return &leftBehind{dir: from}
	}
	return nil
}

// moveTarget is the folder the memory goes to, checked again: empty or
// not there.
func (c *cli) moveTarget(to string) (string, error) {
	if c.settings == nil || c.settings.path == "" {
		return "", errors.New(ErrUsage, "there is no ringil.yaml to name the new folder in")
	}
	def, err := c.defaultMemoryRoot()
	if err != nil {
		return "", err
	}
	dest := cmpOr(to, def)
	if err := c.outsideWorkdirs(dest); err != nil {
		return "", err
	}
	return dest, emptyOrAbsent(dest)
}

// outsideWorkdirs: dir neither holds nor is inside the folder the chats
// work in, now or from the next start (serve would refuse a working folder
// holding ringil's own, and not start).
func (c *cli) outsideWorkdirs(dir string) error {
	var works []string
	if now, err := c.cwd(); err == nil {
		works = append(works, now)
	}
	if next, _, err := c.workdir(c.conf().Serve.Workdir); err == nil {
		works = append(works, next)
	}
	for _, w := range works {
		if inside(dir, w) || inside(w, dir) {
			return errors.New(ErrUsage, "the memory's folder cannot hold or be inside the folder the chats work in ("+w+"): choose one outside it")
		}
	}
	return nil
}

// copyInto copies from into dest; undo removes what it made: dest if it
// made it, else what it put in it (a folder the user chose stays).
func copyInto(from, dest string) (undo func(), err error) {
	existed := isDir(dest)
	undo = func() {
		if !existed {
			_ = os.RemoveAll(dest)
			return
		}
		entries, _ := os.ReadDir(dest)
		for _, e := range entries {
			_ = os.RemoveAll(filepath.Join(dest, e.Name()))
		}
	}
	return undo, copyTree(from, dest)
}

// nameMemoryDir writes memory_store.dir (to, "" for the default) and waits
// for it to be in force; a memory_store left empty goes.
func (c *cli) nameMemoryDir(to string) error {
	defer c.lockKeep()()
	err := c.changeLocked(func(next *config) { next.Memory.Dir = to }, func(ed *edit) {
		if to != "" {
			ed.set("memory_store.dir", to)
			return
		}
		ed.set("memory_store.dir", nil)
		dropEmpty(ed, "memory_store")
	})
	if err != nil {
		return err
	}
	_ = c.settings.settle(settleWait) // not read back in time: moveMemoryTo keeps both copies
	return nil
}

// dropEmpty removes key when nothing is left under it.
func dropEmpty(ed *edit, key string) {
	if m, ok := ed.w.GetValue(key).(map[string]interface{}); ok && len(m) == 0 {
		ed.set(key, nil)
	}
}

// copyTree copies the folder from into to (made private), file by file,
// each read back and compared; a link is refused: the memory holds none.
func copyTree(from, to string) error {
	if !isDir(from) {
		return os.MkdirAll(to, 0o700) // nothing remembered yet
	}
	return filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, p)
		if err != nil {
			return err
		}
		dst := filepath.Join(to, rel)
		switch {
		case d.IsDir():
			return os.MkdirAll(dst, 0o700)
		case d.Type()&fs.ModeSymlink != 0 || !d.Type().IsRegular():
			return errors.New(ErrUsage, "the memory holds something that is not a file: "+p)
		}
		return copyChecked(p, dst)
	})
}

// copyChecked copies one file and reads it back: the same bytes, or an
// error.
func copyChecked(src, dst string) error {
	want, err := copyFile(src, dst)
	if err != nil {
		return err
	}
	f, err := os.Open(dst) // #nosec G304 -- the copy just made
	if err != nil {
		return err
	}
	defer closeQuietly(f)
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if !bytes.Equal(h.Sum(nil), want) {
		return errors.New(ErrUsage, "the copy of "+src+" differs from it")
	}
	return nil
}

// copyFile copies src to dst, private, and returns src's SHA-256.
func copyFile(src, dst string) ([]byte, error) {
	in, err := os.Open(src) // #nosec G304 -- a file of the memory's own folder
	if err != nil {
		return nil, err
	}
	defer closeQuietly(in)
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) // #nosec G304 -- in the folder chosen, checked empty
	if err != nil {
		return nil, err
	}
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(out, h), in); err != nil {
		_ = out.Close()
		return nil, err
	}
	return h.Sum(nil), out.Close()
}
