// revision.go: a document's steps, for going back and forward
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package revision keeps the steps of a document: each one the state of
// its text files (the markdown and the style beside it) as an agent's
// turn, a person's writing or a program outside left them. Back and
// Forward walk them; nothing is ever lost: a write after going back
// keeps the steps ahead, the state gone back to becoming a step of its
// own after them (Documenti, F1, 16/12; audit 16/12: the agent still
// writing after the person went back dropped the person's text).
//
// The steps live in Ringil's own state folder, by the document's ID:
// never in the person's folder.
package revision

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/internal/atomicfile"
)

// Who made a step.
const (
	// Person: the person writing in the app; all the writing between two
	// turns of the agent is one step.
	Person = "person"
	// Agent: one turn of the agent (one run), however many edits.
	Agent = "agent"
	// Outside: the files as found, changed by something else (another
	// program, or there before the first write).
	Outside = "outside"
)

// Error codes.
const (
	ErrInput errors.ErrorCode = "REVISION_INPUT"
	ErrIO    errors.ErrorCode = "REVISION_IO"
	ErrNone  errors.ErrorCode = "REVISION_NO_STEP"
)

// ErrNoStep: no step there to go to.
var ErrNoStep = errors.New(ErrNone, "there is no step there")

// Files are a document's text files by their names in its folder.
type Files map[string]string

// Author is who writes: By (Person, Agent) and, for an agent, its Run.
// Alone: a change made at once (the app's style, 18/12), a step of its
// own, never joined to the writing before or after it.
type Author struct {
	By    string
	Run   string
	Alone bool
}

// Step is one state of the document.
type Step struct {
	By    string    `json:"by"`
	Run   string    `json:"run,omitempty"`
	Alone bool      `json:"alone,omitempty"`
	At    time.Time `json:"at"`
	Files Files     `json:"-"`
}

// DefaultMax is the number of steps kept by default.
const DefaultMax = 200

// Shelf keeps the documents' steps under one folder.
type Shelf struct {
	dir string
	// Max bounds the steps of a document: past it the oldest go.
	Max int
	mu  sync.Mutex
	now func() time.Time
	// held are the documents' writers' turns (Hold)
	held map[string]*sync.Mutex
}

var (
	openMu sync.Mutex
	opened = map[string]*Shelf{}
)

// Open opens dir, creating it private. A folder has one Shelf in the
// process, whoever opens it: its writers take turns on it (Hold), never
// on two (audit 16/12: a run's own Shelf beside the server's).
func Open(dir string) (*Shelf, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, errors.Wrap(err, ErrIO, "cannot create the revisions folder")
	}
	abs, err := filepath.Abs(dir)
	if err == nil {
		abs, err = filepath.EvalSymlinks(abs) // the folder itself, by whatever link named
	}
	if err != nil {
		return nil, errors.Wrap(err, ErrIO, "cannot find the revisions folder")
	}
	openMu.Lock()
	defer openMu.Unlock()
	if s, ok := opened[abs]; ok {
		return s, nil
	}
	s := &Shelf{dir: abs, Max: DefaultMax, now: time.Now}
	opened[abs] = s
	return s, nil
}

// Record says author wrote the document id: before is how its files were
// just before (nil when not known), after how the write left them. All
// the writes of one turn of the agent are one step, and so are a
// person's between two turns; files not as the last step left them are
// a step of their own first (Outside).
func (s *Shelf) Record(id string, author Author, before, after Files) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := s.open(id)
	if err != nil {
		return err
	}
	b.rejoin(s.now())
	if before != nil && (len(b.Steps) == 0 || !maps.Equal(b.top().Files, before)) {
		b.push(Step{By: Outside, At: s.now(), Files: before})
	}
	if b.same(author) {
		b.top().Files, b.top().At = after, s.now()
	} else {
		b.push(Step{By: author.By, Run: author.Run, Alone: author.Alone, At: s.now(), Files: after})
	}
	b.Moved = false
	b.keep(s.max())
	return b.save()
}

// Steps are the document's steps, oldest first, and the one it is at.
func (s *Shelf) Steps(id string) ([]Step, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := s.open(id)
	if err != nil {
		return nil, 0, err
	}
	return b.Steps, b.At, nil
}

// Back goes one step back: apply writes its files, and only when it
// did is the move kept (a failed write leaves the document where it was).
func (s *Shelf) Back(id string, apply func(Step) error) (Step, error) { return s.walk(id, -1, apply) }

// Forward goes one step forward again, the same way.
func (s *Shelf) Forward(id string, apply func(Step) error) (Step, error) {
	return s.walk(id, +1, apply)
}

func (s *Shelf) walk(id string, by int, apply func(Step) error) (Step, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := s.open(id)
	if err != nil {
		return Step{}, err
	}
	to := b.reach(by)
	if to < 0 {
		return Step{}, ErrNoStep
	}
	st := b.Steps[to]
	if err := apply(st); err != nil {
		return Step{}, err
	}
	b.At, b.Moved = to, true
	if err := b.save(); err != nil {
		return Step{}, err
	}
	return st, nil
}

// Reach says whether Back and Forward have a step to go to that changes
// the document (the bar's Undo and Redo, on or off).
func (s *Shelf) Reach(id string) (back, forward bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := s.open(id)
	if err != nil {
		return false, false, err
	}
	return b.reach(-1) >= 0, b.reach(+1) >= 0, nil
}

// reach is the step by steps away (-1 back, +1 forward) that leaves the
// files other than the step it is at does, the ones that leave them the
// same gone past (17/12: the person's writing undone back to the agent's
// text is such a step); -1 when there is none.
func (b *book) reach(by int) int {
	if b.At < 0 || b.At >= len(b.Steps) {
		return -1
	}
	now := b.Steps[b.At].Files
	for to := b.At + by; to >= 0 && to < len(b.Steps); to += by {
		if !maps.Equal(b.Steps[to].Files, now) {
			return to
		}
	}
	return -1
}

// Move gives the steps of the document from to the document to (a work
// moved gets new IDs, 13/12).
func (s *Shelf) Move(from, to string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !validID(from) || !validID(to) {
		return errors.New(ErrInput, "not a document's ID")
	}
	src := filepath.Join(s.dir, from)
	if from == to {
		return nil
	}
	if _, err := os.Lstat(src); os.IsNotExist(err) {
		return nil
	}
	dst := filepath.Join(s.dir, to)
	if err := os.RemoveAll(dst); err != nil { // the steps of a document no more there
		return errors.Wrap(err, ErrIO, "cannot move the steps")
	}
	if err := os.Rename(src, dst); err != nil {
		return errors.Wrap(err, ErrIO, "cannot move the steps")
	}
	return nil
}

// Forget takes the steps of the document id away.
func (s *Shelf) Forget(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !validID(id) {
		return errors.New(ErrInput, "not a document's ID")
	}
	if err := os.RemoveAll(filepath.Join(s.dir, id)); err != nil {
		return errors.Wrap(err, ErrIO, "cannot forget the steps")
	}
	return nil
}

func (s *Shelf) max() int {
	if s.Max > 0 {
		return s.Max
	}
	return DefaultMax
}

var idShape = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

// validID: an ID is a name of the shelf's folder, never a path.
func validID(id string) bool { return idShape.MatchString(id) && id != ".." }

// digest names a text by its content.
func digest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// book is one document's steps as kept: the texts apart, by digest, so
// that a text no step changed is kept once.
type book struct {
	dir   string
	Steps []Step `json:"steps"`
	At    int    `json:"at"`
	// Moved: the last thing done was Back or Forward, so the next write
	// starts a step even by the author of the step it is at.
	Moved bool `json:"moved,omitempty"`
}

// kept is a step on disk: its texts by digest.
type kept struct {
	Step
	Texts map[string]string `json:"texts"`
}

const (
	bookFile = "book.json"
	textsDir = "texts"
	maxBook  = 16 << 20
)

func (s *Shelf) open(id string) (*book, error) {
	if !validID(id) {
		return nil, errors.New(ErrInput, "not a document's ID")
	}
	b := &book{dir: filepath.Join(s.dir, id), At: -1}
	data, err := os.ReadFile(filepath.Join(b.dir, bookFile)) // #nosec G304 -- under the shelf, its name checked
	if os.IsNotExist(err) {
		return b, nil
	}
	if err != nil || len(data) > maxBook {
		return nil, errors.Wrap(err, ErrIO, "cannot read the steps")
	}
	return b, b.load(data)
}

func (b *book) load(data []byte) error {
	var disk struct {
		Steps []kept `json:"steps"`
		At    int    `json:"at"`
		Moved bool   `json:"moved"`
	}
	if err := json.Unmarshal(data, &disk); err != nil {
		return errors.Wrap(err, ErrIO, "the steps are damaged")
	}
	b.Moved = disk.Moved
	at := disk.At
	for i, k := range disk.Steps {
		st, ok := b.step(k)
		switch {
		case ok:
			b.Steps = append(b.Steps, st)
		case i < disk.At:
			at-- // a step whose text is gone is left out: the others stay
		}
	}
	b.At = min(max(at, -1), len(b.Steps)-1) // a book damaged by hand never panics
	return nil
}

// step is k with its texts, false when one is gone.
func (b *book) step(k kept) (Step, bool) {
	st := k.Step
	st.Files = Files{}
	for name, sum := range k.Texts {
		text, err := b.text(sum)
		if err != nil {
			return Step{}, false
		}
		st.Files[name] = text
	}
	return st, true
}

func (b *book) text(sum string) (string, error) {
	if !validID(sum) {
		return "", errors.New(ErrIO, "the steps are damaged")
	}
	data, err := os.ReadFile(filepath.Join(b.dir, textsDir, sum)) // #nosec G304 -- a digest under the shelf
	if err != nil {
		return "", errors.Wrap(err, ErrIO, "a step's text is missing")
	}
	return string(data), nil
}

func (b *book) top() *Step { return &b.Steps[len(b.Steps)-1] }

// rejoin makes the step it is at the last again, for a write after Back:
// a copy of it goes after the steps ahead, which stay, to Back to.
func (b *book) rejoin(now time.Time) {
	if b.At < 0 || b.At >= len(b.Steps)-1 {
		return
	}
	back := b.Steps[b.At]
	back.Files, back.At = maps.Clone(back.Files), now
	b.push(back)
	b.Moved = true // the next write is a step of its own
}

func (b *book) push(st Step) {
	b.Steps = append(b.Steps, st)
	b.At = len(b.Steps) - 1
}

// same says author's write goes on the last step: the same turn, or the
// person still writing, and not just come back to it.
func (b *book) same(a Author) bool {
	if len(b.Steps) == 0 || b.Moved {
		return false
	}
	t := b.top()
	return t.By == a.By && t.Run == a.Run && a.By != Outside && !a.Alone && !t.Alone
}

// keep drops the oldest steps past max.
func (b *book) keep(max int) {
	if over := len(b.Steps) - max; over > 0 {
		b.Steps = b.Steps[over:]
		b.At -= over
	}
}

// save writes the texts not yet kept, the book, then takes away the
// texts no step names any more.
func (b *book) save() error {
	root, err := b.root()
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	disk, used, err := b.writeTexts(root)
	if err != nil {
		return err
	}
	data, err := json.Marshal(disk)
	if err != nil {
		return errors.Wrap(err, ErrIO, "cannot write the steps")
	}
	if err := atomicfile.Write(root, bookFile, data); err != nil {
		return errors.Wrap(err, ErrIO, "cannot write the steps")
	}
	return sweep(root, used)
}

func (b *book) root() (*os.Root, error) {
	if err := os.MkdirAll(filepath.Join(b.dir, textsDir), 0o700); err != nil {
		return nil, errors.Wrap(err, ErrIO, "cannot write the steps")
	}
	root, err := os.OpenRoot(b.dir)
	if err != nil {
		return nil, errors.Wrap(err, ErrIO, "cannot write the steps")
	}
	return root, nil
}

func (b *book) writeTexts(root *os.Root) (any, map[string]bool, error) {
	used := map[string]bool{}
	steps := make([]kept, 0, len(b.Steps))
	for _, st := range b.Steps {
		k := kept{Step: st, Texts: map[string]string{}}
		for name, text := range st.Files {
			sum := digest(text)
			k.Texts[name] = sum
			if !used[sum] {
				if err := keepText(root, sum, text); err != nil {
					return nil, nil, err
				}
			}
			used[sum] = true
		}
		steps = append(steps, k)
	}
	return struct {
		Steps []kept `json:"steps"`
		At    int    `json:"at"`
		Moved bool   `json:"moved,omitempty"`
	}{steps, b.At, b.Moved}, used, nil
}

// keepText writes a text once: its name is its digest.
func keepText(root *os.Root, sum, text string) error {
	name := filepath.Join(textsDir, sum)
	if _, err := root.Lstat(name); err == nil {
		return nil
	}
	if err := atomicfile.Write(root, name, []byte(text)); err != nil {
		return errors.Wrap(err, ErrIO, "cannot write a step's text")
	}
	return nil
}

// sweep takes away the texts no step names.
func sweep(root *os.Root, used map[string]bool) error {
	dir, err := root.Open(textsDir)
	if err != nil {
		return errors.Wrap(err, ErrIO, "cannot read the steps' texts")
	}
	names, err := dir.Readdirnames(-1)
	_ = dir.Close()
	if err != nil {
		return errors.Wrap(err, ErrIO, "cannot read the steps' texts")
	}
	for _, n := range names {
		if !used[n] {
			_ = root.Remove(filepath.Join(textsDir, n))
		}
	}
	return nil
}
