// project.go: projects several agents share — a folder, a wiki, cards
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package project keeps projects that several agents, and people, work
// on in turn. What a project knows is in its folder, kept in git with the
// person's files, where any agent finds it:
//
//	<folder>/AGENTS.md          its instructions, read at every session
//	<folder>/.ringil/wiki/      what lasts: state, decisions, tone (index.md first)
//	<folder>/.ringil/cards/     the work, a card a file, its status in front
//
// The store keeps only what Ringil shows of a project (name, brief, folder,
// icon), a private directory each under its root:
//
//	<root>/<id>/project.json
//
// An agent that works on a project gets its Context at every run: the
// brief, the wiki's pages and the board, so the next agent knows what the
// last one did without being told. The agents only read them: after each
// session the host writes what it changed (ParseUpdate, WriteUpdate). Every change of the store is written
// whole (a reader never sees half of it), under the project's lock, so
// that several processes may share it.
package project

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	stderrors "errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/internal/atomicfile"
	"github.com/agilira/ringil-agent-sdk/internal/lockfile"
)

// Error codes.
const (
	// ErrInput: a project or card is not valid.
	ErrInput errors.ErrorCode = "PROJECT_INPUT"
	// ErrNotFound: no such project or card.
	ErrNotFound errors.ErrorCode = "PROJECT_NOT_FOUND"
	// ErrStore: the store cannot be read or written.
	ErrStore errors.ErrorCode = "PROJECT_STORE"
	// ErrExists: a project of that id is there already.
	ErrExists errors.ErrorCode = "PROJECT_EXISTS"
)

// Bounds.
const (
	MaxProjects = 1024
	MaxLinks    = 20
	maxName     = 120
	maxBrief    = 16 << 10
	maxFile     = 8 << 20 // project.json
	lockWait    = 10 * time.Second
)

// Files of a project.
const (
	projectFile = "project.json"
	lockFile    = "lock"
)

// Project is what a project is about, and where.
type Project struct {
	// ID names it: 1-80 letters, digits, . _ -, from a letter or digit.
	ID   string `json:"id"`
	Name string `json:"name"`
	// Brief is what every agent of the project is told it is for.
	Brief string `json:"brief,omitempty"`
	// Folder, when set, is the absolute path of the files the project
	// works on (a repository, a shared folder).
	Folder string `json:"folder,omitempty"`
	// Made: Ringil made Folder for it, and what is in it was given for the
	// project (its documents are read for its wiki); a person's own
	// folder chosen is not (11/12).
	Made bool `json:"made,omitempty"`
	// Links are folders the project reads where they are (a shared
	// folder, the photos), absolute; its agents never write in them.
	Links []string `json:"links,omitempty"`
	// Sources are files of its folder its wiki starts from, by their path
	// there (the CLAUDE.md, AGENTS.md, DESIGN.md, MOTION.md, README.md
	// found when the folder was chosen, 10/12).
	Sources []string `json:"sources,omitempty"`
	// Context is what the person gave for it that is kept elsewhere, the
	// library's works and the gallery's media (23/12): links, never copies
	// (what is copied is in its folder); SetContext writes it.
	Context []artifact.Context `json:"context,omitempty"`
	// Icon is the project's icon, by its name in the app's set.
	Icon string `json:"icon,omitempty"`
	// Color is its icon's colour, by its name in the app's set.
	Color    string    `json:"color,omitempty"`
	Created  time.Time `json:"created"`
	Updated  time.Time `json:"updated"`
	Archived bool      `json:"archived,omitempty"`
	// Workspace: a folder of the person's own Ringil works in (a
	// repository, a folder of theirs), chosen from the chat (14/12): no
	// brief, wiki, board or history of Ringil's; listed apart from the
	// projects, and its folder never goes with it.
	Workspace bool `json:"workspace,omitempty"`
	// Pinned keeps it at the top of its list (11/12); never archived
	// too: one makes the other go.
	Pinned bool `json:"pinned,omitempty"`
	// Hidden is when the person took it off the app's sidebar: back there
	// once a chat of it is worked on after (16/12); zero, never taken off.
	Hidden time.Time `json:"hidden,omitzero"`
	// Opened is when the person last chose it to work in, a new session
	// started there: the app's sidebar puts it up (16/12, Antonio), back
	// there if taken off; zero, never.
	Opened time.Time `json:"opened,omitzero"`
	// Changed is when anything in it last changed: the project itself, a
	// card, a page of its wiki. List fills it; it is never kept.
	Changed time.Time `json:"changed,omitzero"`
}

var (
	validID   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,79}$`)
	validIcon = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
)

// Check validates a project as the store keeps it.
func (p Project) Check() error {
	switch {
	case !validID.MatchString(p.ID):
		return errors.New(ErrInput, "a project's id is 1-80 letters, digits, . _ -, from a letter or digit")
	case !validName(p.Name):
		return errors.New(ErrInput, "a project's name is 1-120 bytes of text, on one line")
	case !text(p.Brief, maxBrief):
		return errors.New(ErrInput, "a project's brief is at most 16 KiB of text")
	case p.Folder != "" && !filepath.IsAbs(p.Folder):
		return errors.New(ErrInput, "a project's folder is an absolute path")
	case p.Workspace && p.Folder == "":
		return errors.New(ErrInput, "a workspace is a folder: choose it")
	}
	return cmp.Or(checkLooks(p.Icon, p.Color), checkLinks(p.Folder, p.Links), checkSources(p.Folder, p.Sources))
}

// checkLooks: a project's icon and colour are names, or none.
func checkLooks(icon, color string) error {
	switch {
	case icon != "" && !validIcon.MatchString(icon):
		return errors.New(ErrInput, "a project's icon is a name of 1-32 lowercase letters, digits and -")
	case color != "" && !validIcon.MatchString(color):
		return errors.New(ErrInput, "a project's colour is a name of 1-32 lowercase letters, digits and -")
	}
	return nil
}

// SeedNames are the files at the top of a project's folder its wiki starts
// from, in lower case: the agents' rules, the design, the motion, the
// readme (10/12).
var SeedNames = []string{"claude.md", "agents.md", "design.md", "motion.md", "readme.md"}

// checkSources: sources are seed files of the folder (SeedNames, any
// case), each once, and only with a folder.
func checkSources(folder string, sources []string) error {
	if len(sources) > 0 && folder == "" {
		return errors.New(ErrInput, "a project's sources are files of its folder: choose the folder")
	}
	seen := map[string]bool{}
	for _, s := range sources {
		key := strings.ToLower(s)
		switch {
		case !slices.Contains(SeedNames, key):
			return errors.New(ErrInput, "a source is one of the folder's CLAUDE.md, AGENTS.md, DESIGN.md, MOTION.md, README.md")
		case seen[key]:
			return errors.New(ErrInput, "a source is named once")
		}
		seen[key] = true
	}
	return nil
}

// checkLinks: at most MaxLinks absolute folders, each once, none holding
// or inside the project's folder (it would be read-only, or a part of it).
func checkLinks(folder string, links []string) error {
	if len(links) > MaxLinks {
		return errors.New(ErrInput, "a project links at most 20 folders")
	}
	seen := map[string]bool{}
	for _, l := range links {
		if err := checkLink(folder, l, seen); err != nil {
			return err
		}
		seen[filepath.Clean(l)] = true
	}
	return nil
}

// checkLink checks one linked folder, l, against the project's folder
// and those seen before it.
func checkLink(folder, l string, seen map[string]bool) error {
	switch {
	case !filepath.IsAbs(l) || strings.ContainsRune(l, 0) || len(l) > 4096:
		return errors.New(ErrInput, "a linked folder is an absolute path")
	case seen[filepath.Clean(l)]:
		return errors.New(ErrInput, "a folder is linked once")
	case folder != "" && (within(l, folder) || within(folder, l)):
		return errors.New(ErrInput, "a linked folder cannot hold or be inside the project's folder: "+l)
	}
	return nil
}

// within: p is dir or inside it, as paths (cleaned, not resolved).
func within(p, dir string) bool {
	rel, err := filepath.Rel(filepath.Clean(dir), filepath.Clean(p))
	return err == nil && (rel == "." || filepath.IsLocal(rel))
}

// validName: a name is some text on one line.
func validName(s string) bool {
	return text(s, maxName) && strings.TrimSpace(s) != "" && !strings.ContainsFunc(s, breaks)
}

// onOneLine is a name kept before names were of one line, as one.
func onOneLine(name string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if breaks(r) {
			return ' '
		}
		return r
	}, name))
}

// breaks: r ends a line, or turns the way the ones after it are read.
func breaks(r rune) bool {
	return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' || r >= '\u202a' && r <= '\u202e' || r >= '\u2066' && r <= '\u2069'
}

// text: s is UTF-8 of at most max bytes, without NUL.
func text(s string, max int) bool {
	return len(s) <= max && utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}

// Store keeps projects in a private directory, one directory each.
type Store struct {
	root *os.Root
	dir  string
	now  func() time.Time
}

// Open opens, creating it private, the store in dir.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, errors.Wrap(err, ErrStore, "cannot create the projects' directory")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, errors.Wrap(err, ErrStore, "cannot open the projects' directory")
	}
	info, err := root.Stat(".")
	if err == nil {
		err = lockfile.CheckPrivate(info)
	}
	if err != nil {
		_ = root.Close() // #nosec G104 -- refusing it anyway
		return nil, errors.Wrap(err, ErrStore, "the projects' directory must be private to you")
	}
	return &Store{root: root, dir: dir, now: func() time.Time { return time.Now().UTC() }}, nil
}

// Close releases the store.
func (s *Store) Close() error { return s.root.Close() }

// NewID is a new project's id from its name: its words, and a random part.
func NewID(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		switch {
		case b.Len() >= 40:
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		slug = "project"
	}
	return slug + "-" + strings.ToLower(rand.Text()[:6])
}

// Create makes a project: its id from its name when empty. ErrExists when
// a project of that id is there.
func (s *Store) Create(p Project) (Project, error) {
	p = s.fresh(p)
	if err := p.Check(); err != nil {
		return Project{}, err
	}
	unlock, err := s.storeLock()
	if err != nil {
		return Project{}, err
	}
	defer unlock()
	if err := s.room(p.ID); err != nil {
		return Project{}, err
	}
	if err := s.root.Mkdir(p.ID, 0o700); err != nil && !stderrors.Is(err, fs.ErrExist) {
		return Project{}, errors.Wrap(err, ErrStore, "cannot make project "+p.ID)
	}
	err = s.locked(p.ID, func() error {
		if _, err := s.root.Stat(filepath.Join(p.ID, projectFile)); err == nil {
			return errors.New(ErrExists, "a project "+p.ID+" is there already") // made meanwhile
		}
		return s.write(p.ID, projectFile, p)
	})
	if err != nil {
		return Project{}, err
	}
	return p, nil
}

// fresh is p as it is made: its id from its name when it has none, the
// times now.
func (s *Store) fresh(p Project) Project {
	if p.ID == "" {
		p.ID = NewID(p.Name)
	}
	p.Created, p.Updated, p.Changed = s.now(), s.now(), time.Time{}
	return p
}

// room: no project has the id, in any case, and the store has room.
func (s *Store) room(id string) error {
	ids, err := s.ids()
	if err != nil {
		return err
	}
	for _, other := range ids {
		if strings.EqualFold(other, id) {
			return errors.New(ErrExists, "a project "+other+" is there already")
		}
	}
	if err := s.dirCaseClash(id); err != nil {
		return err
	}
	if len(ids) >= MaxProjects {
		return errors.New(ErrInput, "the store holds at most 1024 projects")
	}
	return nil
}

// dirCaseClash refuses an id that matches an existing directory in
// another case.
func (s *Store) dirCaseClash(id string) error {
	f, err := s.root.Open(".")
	if err != nil {
		return errors.Wrap(err, ErrStore, "cannot list the projects")
	}
	defer func() { _ = f.Close() }()
	entries, err := f.ReadDir(-1)
	if err != nil {
		return errors.Wrap(err, ErrStore, "cannot list the projects")
	}
	for _, e := range entries {
		if e.IsDir() && e.Name() != id && strings.EqualFold(e.Name(), id) {
			return errors.New(ErrExists, "a project "+e.Name()+" is there already")
		}
	}
	return nil
}

// Get reads a project.
func (s *Store) Get(id string) (Project, error) {
	if !validID.MatchString(id) {
		return Project{}, errors.New(ErrNotFound, "no project "+id)
	}
	var p Project
	if err := s.read(id, projectFile, &p); err != nil {
		return Project{}, err
	}
	switch {
	case strings.EqualFold(p.ID, id) && p.ID != id: // another case of its id, on a system that does not tell them apart
		return Project{}, errors.New(ErrNotFound, "no project "+id+" (there is "+p.ID+")")
	case p.ID != id:
		return Project{}, errors.New(ErrStore, "project "+id+" is not valid: fix or remove "+filepath.Join(id, projectFile))
	}
	return p, nil
}

// List returns the projects, the latest changed first (anything in them:
// Changed). One that cannot be
// read is an error: a list that left it out would hide it.
func (s *Store) List() ([]Project, error) {
	ids, err := s.ids()
	if err != nil {
		return nil, err
	}
	out := make([]Project, 0, len(ids))
	for _, id := range ids {
		p, err := s.Get(id)
		if err != nil {
			return nil, err
		}
		p.Changed = lastChange(p)
		out = append(out, p)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Changed.After(out[j].Changed) })
	return out, nil
}

// lastChange is when p last changed: its own update, or the latest card
// or page of its wiki written since (by an agent, by a person, in an
// editor).
func lastChange(p Project) time.Time {
	last := p.Updated
	if p.Folder == "" {
		return last
	}
	for _, dir := range []string{CardsDir, WikiDir} {
		entries, err := os.ReadDir(filepath.Join(p.Folder, filepath.FromSlash(dir)))
		if err != nil {
			continue
		}
		for _, e := range entries {
			if info, err := e.Info(); err == nil && info.ModTime().After(last) {
				last = info.ModTime().UTC()
			}
		}
	}
	return last
}

// Update changes a project through change, which may edit its name,
// brief, folder, links, looks and archived flag; the rest stays.
func (s *Store) Update(id string, change func(*Project) error) (Project, error) {
	var out Project
	err := s.locked(id, func() error {
		p, err := s.Get(id)
		if err != nil {
			return err
		}
		next := p
		if err := change(&next); err != nil {
			return err
		}
		next.ID, next.Created, next.Changed = p.ID, p.Created, time.Time{}
		next.Updated = s.now()
		if placedOnly(p, next) {
			next.Updated = p.Updated // pinned or hidden is where it shows, not a change of it
		}
		if p.Archived && next.Archived {
			return errors.New(ErrInput, "project "+id+" is archived: unarchive it first")
		}
		if next.Name == p.Name {
			next.Name = onOneLine(p.Name)
		}
		if err := next.Check(); err != nil {
			return err
		}
		if err := s.write(id, projectFile, next); err != nil {
			return err
		}
		out = next
		return nil
	})
	return out, err
}

// SetContext gives the project its links: those kept (by ID, in that
// order), then add (artifact.Relink); a workspace, a folder alone, has none.
func (s *Store) SetContext(id string, keep []string, add []artifact.NewContext) (Project, error) {
	return s.Update(id, func(p *Project) error {
		if p.Workspace {
			return errors.New(ErrInput, "a workspace is its folder alone: no links")
		}
		next, err := artifact.Relink(p.Context, keep, add)
		if err != nil {
			return errors.Wrap(err, ErrInput, "the project's context is refused")
		}
		p.Context = next
		return nil
	})
}

// Moved has every project's links follow a file or a folder moved from
// from to to: no change of a project, an archived one's too. One that
// cannot be read or written stops none of the others: the first error.
func (s *Store) Moved(from, to string) error {
	ids, err := s.ids()
	for _, id := range ids {
		p, got := s.Get(id)
		if got == nil {
			if _, moved := artifact.Follow(p.Context, from, to); moved {
				got = s.follow(id, from, to)
			}
		}
		err = cmp.Or(err, got)
	}
	return err
}

// follow is Moved for the project id, read again under its lock.
func (s *Store) follow(id, from, to string) error {
	return s.locked(id, func() error {
		p, err := s.Get(id)
		if err != nil {
			return err
		}
		p.Context, _ = artifact.Follow(p.Context, from, to)
		return s.write(id, projectFile, p)
	})
}

// placedOnly: next is p but for where it shows, its pin, its time off
// the sidebar or the time it was last opened.
func placedOnly(p, next Project) bool {
	next.Pinned, next.Hidden, next.Opened, next.Updated, next.Changed = p.Pinned, p.Hidden, p.Opened, p.Updated, p.Changed
	return reflect.DeepEqual(p, next)
}

// Remove deletes a project from the store: what Ringil kept of it. Its
// folder, with its wiki and cards, is the caller's to keep or not.
func (s *Store) Remove(id string) error {
	unlock, err := s.storeLock()
	if err != nil {
		return err
	}
	defer unlock()
	// Its lock taken and let go: no change of it is halfway. Its folder is
	// then moved aside whole (a name no project has), and only then
	// removed: a move that fails (Windows, a file held open) leaves the
	// project as it was; one that works leaves nothing a project made
	// again with its id would take (audit 27/11).
	if err := s.locked(id, func() error { _, err := s.Get(id); return err }); err != nil {
		return err
	}
	aside := ".removed-" + id + "-" + strings.ToLower(rand.Text()[:6])
	if err := s.root.Rename(id, aside); err != nil {
		return errors.Wrap(err, ErrStore, "cannot remove project "+id+" now (a file of it is in use?): try again")
	}
	if err := s.root.RemoveAll(aside); err != nil {
		return errors.Wrap(err, ErrStore, "project "+id+" is removed; its files are left in "+aside)
	}
	return nil
}

// storeLock holds the store's own lock: projects are made and removed one
// at a time (two ids differing only in case are one on some systems).
func (s *Store) storeLock() (func(), error) {
	f, err := lockfile.Open(s.root, lockFile)
	if err != nil {
		return nil, errors.Wrap(err, ErrStore, "cannot open the projects' lock")
	}
	ctx, cancel := context.WithTimeout(context.Background(), lockWait)
	defer cancel()
	if err := lockfile.Lock(ctx, f); err != nil {
		_ = f.Close()
		return nil, errors.Wrap(err, ErrStore, "the projects are being changed elsewhere")
	}
	return func() { _ = lockfile.Unlock(f); _ = f.Close() }, nil
}

// ids are the projects' ids, from their directories, sorted.
func (s *Store) ids() ([]string, error) {
	f, err := s.root.Open(".")
	if err != nil {
		return nil, errors.Wrap(err, ErrStore, "cannot list the projects")
	}
	defer func() { _ = f.Close() }()
	entries, err := f.ReadDir(-1)
	if err != nil {
		return nil, errors.Wrap(err, ErrStore, "cannot list the projects")
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() || !validID.MatchString(e.Name()) {
			continue
		}
		if _, err := s.root.Stat(filepath.Join(e.Name(), projectFile)); err == nil {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out, nil
}

// seenFile keeps the commit of a project's folder its last run ended on.
const seenFile = "seen.json"

type seen struct {
	Head string `json:"head"`
}

var validHead = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

// Seen is the commit of its folder (a hash) the project's last run ended
// on: what changed since is told to the next. "" when none is known.
func (s *Store) Seen(id string) string {
	var v seen
	if s.read(id, seenFile, &v) != nil || !validHead.MatchString(v.Head) {
		return ""
	}
	return v.Head
}

// SetSeen keeps head, a commit's hash, as the one the project's last run
// ended on. It is not a change of the project: its order stays.
func (s *Store) SetSeen(id, head string) error {
	if !validHead.MatchString(head) {
		return errors.New(ErrInput, "a commit's hash is 40 or 64 hexadecimal digits")
	}
	return s.locked(id, func() error { return s.write(id, seenFile, seen{Head: head}) })
}

// locked runs fn holding the project's lock.
func (s *Store) locked(id string, fn func() error) error {
	if !validID.MatchString(id) {
		return errors.New(ErrNotFound, "no project "+id)
	}
	if _, err := s.root.Stat(id); err != nil {
		return errors.New(ErrNotFound, "no project "+id)
	}
	f, err := lockfile.Open(s.root, filepath.Join(id, lockFile))
	if err != nil {
		return errors.Wrap(err, ErrStore, "cannot open the lock of project "+id)
	}
	defer func() { _ = f.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), lockWait)
	defer cancel()
	if err := lockfile.Lock(ctx, f); err != nil {
		return errors.Wrap(err, ErrStore, "project "+id+" is being changed elsewhere")
	}
	defer func() { _ = lockfile.Unlock(f) }()
	return fn()
}

// read decodes a project's file; a file not there is ErrNotFound. A field
// it does not know is passed over: a project of before keeps opening.
func (s *Store) read(id, name string, v any) error {
	data, err := atomicfile.Read(s.root, filepath.Join(id, name), maxFile)
	switch {
	case stderrors.Is(err, fs.ErrNotExist):
		return errors.New(ErrNotFound, "no project "+id)
	case err != nil:
		return errors.Wrap(err, ErrStore, "cannot read "+filepath.Join(id, name))
	}
	if err := json.Unmarshal(data, v); err != nil {
		return errors.New(ErrStore, filepath.Join(id, name)+" is not valid: fix or remove it")
	}
	return nil
}

func (s *Store) write(id, name string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return errors.Wrap(err, ErrStore, "cannot encode "+name)
	}
	if len(data) >= maxFile {
		return errors.New(ErrInput, name+" would be larger than 8 MiB")
	}
	if err := atomicfile.Write(s.root, filepath.Join(id, name), append(data, '\n')); err != nil {
		return errors.Wrap(err, ErrStore, "cannot write "+filepath.Join(id, name))
	}
	return nil
}
