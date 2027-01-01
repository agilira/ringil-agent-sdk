// doc.go: a document's files on disk, its text and its style
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package revision

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/internal/atomicfile"
)

// styleExt ends the name of a document's style: Preventivo.md has its
// layout in Preventivo.style.json beside it (the text is never copied
// to lay it out, PIANO §2).
const styleExt = ".style.json"

// MaxText bounds a file of a document, read or written.
const MaxText = 16 << 20

// KeyOf names the steps of the document at path: one book per file,
// whichever chats show it (an artifact per chat has an ID of its own).
func KeyOf(path string) string { return digest(filepath.Clean(path))[:32] }

// DocumentOf is the document a file the agent writes belongs to: a
// markdown file is its own, a style the markdown beside it; "" for any
// other file.
func DocumentOf(path string) string {
	switch {
	case strings.HasSuffix(path, styleExt):
		return siblingDoc(strings.TrimSuffix(path, styleExt))
	case isMarkdownExt(filepath.Ext(path)):
		return path
	}
	return ""
}

func isMarkdownExt(ext string) bool {
	return strings.EqualFold(ext, ".md") || strings.EqualFold(ext, ".markdown")
}

// siblingDoc is the markdown document paired with stem, by its name as
// it is in the folder (.md first, then .markdown, either in any case):
// never a name the disk only matches by case, so that one document has
// one key on every system (CI 16/12: macOS and Windows found NOTES.MD as
// notes.md). None yet, stem + ".md".
func siblingDoc(stem string) string {
	dir, base := filepath.Dir(stem), filepath.Base(stem)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return stem + ".md"
	}
	found := ""
	for _, e := range entries {
		name := e.Name()
		ext := filepath.Ext(name)
		if e.IsDir() || !isMarkdownExt(ext) || strings.TrimSuffix(name, ext) != base {
			continue
		}
		if strings.EqualFold(ext, ".md") {
			return filepath.Join(dir, name)
		}
		found = filepath.Join(dir, name)
	}
	if found != "" {
		return found
	}
	return stem + ".md"
}

// StyleOf is the path of the style of the document at path.
func StyleOf(path string) string {
	return strings.TrimSuffix(path, filepath.Ext(path)) + styleExt
}

// Read reads the document at path and its style, when it has one, by
// their names in its folder.
func Read(path string) (Files, error) {
	out := Files{}
	for _, p := range []string{path, StyleOf(path)} {
		data, err := readSmall(p)
		if os.IsNotExist(err) && p != path {
			continue
		}
		if err != nil {
			return nil, errors.Wrap(err, ErrIO, "cannot read the document")
		}
		out[filepath.Base(p)] = string(data)
	}
	return out, nil
}

func readSmall(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > MaxText {
		return nil, errors.New(ErrInput, "not a document's file")
	}
	return os.ReadFile(path) // #nosec G304 -- the document's own file, checked regular
}

// Apply writes the files of a step to the document at path, its style
// taken away when the step had none. Only the document's own two files
// are written, each atomically, keeping its mode.
func Apply(path string, step Files) error {
	text, style := filepath.Base(path), filepath.Base(StyleOf(path))
	if _, has := step[text]; !has {
		return errors.New(ErrInput, "a step without the document's text") // never a document taken away
	}
	for name := range step {
		if name != text && name != style {
			return errors.New(ErrInput, "a step names a file that is not the document's")
		}
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return errors.Wrap(err, ErrIO, "cannot open the document's folder")
	}
	defer func() { _ = root.Close() }()
	for _, name := range []string{text, style} {
		if err := applyOne(root, name, step); err != nil {
			return err
		}
	}
	return nil
}

func applyOne(root *os.Root, name string, step Files) error {
	content, has := step[name]
	info, err := root.Lstat(name)
	if !has {
		if err == nil {
			if err := root.Remove(name); err != nil {
				return errors.Wrap(err, ErrIO, "cannot take the style away")
			}
		}
		return nil
	}
	mode := os.FileMode(0o600)
	if err == nil {
		mode = info.Mode().Perm()
	}
	if err := atomicfile.WriteMode(root, name, []byte(content), mode); err != nil {
		return errors.Wrap(err, ErrIO, "cannot write the document")
	}
	return nil
}

// Hold makes the writers of the document id take turns (the person's
// save, the agent's edit, Back): it returns the release.
func (s *Shelf) Hold(id string) func() {
	m := s.turn(id)
	m.Lock()
	return m.Unlock
}

// TryHold is Hold for who does not wait: false when another writes it now.
func (s *Shelf) TryHold(id string) (release func(), ok bool) {
	m := s.turn(id)
	if !m.TryLock() {
		return nil, false
	}
	return m.Unlock, true
}

// turn is what the writers of the document id take.
func (s *Shelf) turn(id string) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.held == nil {
		s.held = map[string]*sync.Mutex{}
	}
	m := s.held[id]
	if m == nil {
		m = &sync.Mutex{}
		s.held[id] = m
	}
	return m
}

// maxMoved bounds the files of a folder looked at when it moves.
const maxMoved = 10000

// MoveDocument says the document at from is now at to: its steps follow
// it, their files named as it is now (audit 28/12: Back, after a rename,
// found no text in them).
func (s *Shelf) MoveDocument(from, to string) error {
	if err := s.Move(KeyOf(from), KeyOf(to)); err != nil || filepath.Base(from) == filepath.Base(to) {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := s.open(KeyOf(to))
	if err != nil || len(b.Steps) == 0 {
		return err
	}
	names := map[string]string{filepath.Base(from): filepath.Base(to), filepath.Base(StyleOf(from)): filepath.Base(StyleOf(to))}
	for i, st := range b.Steps {
		files := make(Files, len(st.Files))
		for name, text := range st.Files {
			files[cmp.Or(names[name], name)] = text
		}
		b.Steps[i].Files = files
	}
	return b.save()
}

// MoveFolder says the folder from is now to (its files moved there): the
// steps of each document in it follow it, each on its own.
func (s *Shelf) MoveFolder(from, to string) error {
	seen := 0
	return filepath.WalkDir(to, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || DocumentOf(p) != p {
			return nil // a folder unreadable is left: its documents keep their steps where they were
		}
		if seen++; seen > maxMoved {
			return filepath.SkipAll
		}
		rel, err := filepath.Rel(to, p)
		if err != nil {
			return nil
		}
		_ = s.Move(KeyOf(filepath.Join(from, rel)), KeyOf(p)) // one that cannot follow keeps its steps where they were: the others go on
		return nil
	})
}

// Version is a document's text's version: its digest. Two texts have one
// version only when they are the same, however fast they were written
// (audit 16/12: a file's time and inode repeat within a disk's tick).
func Version(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:16])
}

// IsStyle: path is a document's style, by its name (StyleOf's): it is
// the document's, never a tab of its own nor a file of its work (T2).
func IsStyle(path string) bool {
	base := filepath.Base(path)
	return len(base) > len(styleExt) && strings.HasSuffix(base, styleExt)
}
