// tabs.go: a work's file added beside another, moved, named (T2)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package artifact

import (
	"cmp"
	"context"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/agilira/go-errors"
	"golang.org/x/text/unicode/norm"
)

// AddBeside implements Store: under one lock, a listed and joined, or
// nothing (T2 #9: never added, then gathered: the set could be gone in
// between).
func (l *Local) AddBeside(ctx context.Context, a Artifact, anchor string) (Artifact, error) {
	if err := check(a); err != nil {
		return Artifact{}, err
	}
	if !Written(a) {
		return Artifact{}, errors.New(ErrInput, "a picture, a video, a sound is the gallery's, of no work")
	}
	a.Title = cleanTitle(a.Title)
	if a.Title == "" {
		a.Title = filepath.Base(a.Path)
	}
	a.ID = idOf(a.Scope, a.Path)
	a.Updated = l.now().UTC()
	a.Created = a.Updated
	err := l.locked(ctx, func(idx *index) (bool, error) {
		at := slices.IndexFunc(idx.Artifacts, func(x Artifact) bool { return x.ID == anchor })
		if at < 0 {
			return false, errors.New(ErrNotFound, "no such artifact").WithUserMessage("The artifact is no longer there.")
		}
		by := idx.Artifacts[at]
		if !Written(by) {
			return false, errors.New(ErrInput, "a file is added beside a written one")
		}
		if slices.ContainsFunc(idx.Artifacts, func(x Artifact) bool { return x.Path == a.Path }) {
			return false, errors.New(ErrInput, "a file added beside another is a new one")
		}
		l.put(idx, &a, true)
		return true, idx.join(a.Path, by)
	})
	if err != nil {
		return Artifact{}, err
	}
	return a, nil
}

// join puts the file at path, listed, in the work of by: in its folder's
// only when in that folder; in its set, last; of none, a new set of
// by's title, the two in it.
func (idx *index) join(path string, by Artifact) error {
	works := NewWorks(idx.Works, idx.Sets, idx.Orders)
	w, ok := works.Of(by.Path)
	switch {
	case ok && w.Dir != "":
		if in, _ := works.Of(path); in.ID != w.ID {
			return errors.New(ErrInput, "a file of a folder's work is in its folder")
		}
		return nil
	case ok:
		at := slices.IndexFunc(idx.Sets, func(s Set) bool { return s.ID == w.ID })
		if len(idx.Sets[at].Paths) >= maxSet {
			return errors.New(ErrInput, "a set has at most 100 files")
		}
		idx.Sets[at].Paths = append(idx.Sets[at].Paths, path)
		return nil
	}
	if in, folder := works.Of(path); folder {
		return errors.New(ErrInput, "a file of "+in.Title+" is that work's")
	}
	idx.Sets = append(idx.Sets, Set{ID: newSetID(), Title: by.Title, Paths: []string{by.Path, path}})
	return nil
}

// MoveFile implements Store: under one lock, every row of from or none.
func (l *Local) MoveFile(ctx context.Context, from, to, title string) (map[string]string, error) {
	if !cleanPath(to) || !cleanPath(from) {
		return nil, errors.New(ErrInput, "a file moves between clean absolute paths")
	}
	title = cleanTitle(title)
	var ids map[string]string
	err := l.locked(ctx, func(idx *index) (bool, error) {
		if slices.ContainsFunc(idx.Artifacts, func(a Artifact) bool { return a.Path == to }) {
			return false, errors.New(ErrInput, "another file is listed at that path")
		}
		ids = idx.moveFile(from, to, title)
		if len(ids) == 0 {
			return false, errors.New(ErrNotFound, "no such artifact").WithUserMessage("The artifact is no longer there.")
		}
		return true, nil
	})
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// moveFile puts every row of from at to, each its ID of the place
// (idOf, as a work moved: MoveWork), titled title ("" keeps its), and
// from's path in a set; it says each new ID by its old.
func (idx *index) moveFile(from, to, title string) map[string]string {
	ids := map[string]string{}
	for i, a := range idx.Artifacts {
		if a.Path != from {
			continue
		}
		idx.Artifacts[i].Before = keptBefore(a.Before, a.Path)
		idx.Artifacts[i].Path, idx.Artifacts[i].ID = to, idOf(a.Scope, to)
		idx.Artifacts[i].Title = cmp.Or(title, a.Title)
		ids[a.ID] = idx.Artifacts[i].ID
	}
	idx.movePages(placesOf(map[string]string{from: to}).now)
	for i := range idx.Sets {
		if at := slices.Index(idx.Sets[i].Paths, from); at >= 0 {
			idx.Sets[i].Paths[at] = to
		}
	}
	idx.moveOrders(from, to)
	idx.moveDetails(from, to)
	return ids
}

// maxName bounds a file's name, in bytes: the three systems' bound.
const maxName = 255

// FileName is the name a file titled title has (Antonio 18/12: a title
// is the file's name), ext its extension (".md"; one the title ends in
// already, in any case, is the title's): the same on the three systems,
// nothing one of them refuses (/ \ : * ? " < > |, a control), each
// letter written one way (NFC: never two names that look alike), no mark
// that turns the text round (U+202E), no hidden file (a leading dot), no
// trailing dot or space, no device's name (Windows': CON, NUL, COM1...),
// within maxName bytes less room (what a name beside it adds: a
// document's style); "" when nothing is left.
func FileName(title, ext string, room int) string {
	name := strings.Join(strings.FieldsFunc(norm.NFC.String(strings.ToValidUTF8(title, "")), refused), " ")
	if ext != "" && len(name) >= len(ext) && strings.EqualFold(name[len(name)-len(ext):], ext) {
		name, ext = name[:len(name)-len(ext)], name[len(name)-len(ext):]
	}
	name = strings.Trim(name, " .")
	if name == "" {
		return ""
	}
	return bounded(undevice(name), ext, room)
}

// refused: r is no part of a file's name on one of the systems, a mark
// of the text's direction, or a space (the name's words are joined by
// one).
func refused(r rune) bool {
	return unicode.IsControl(r) || unicode.IsSpace(r) || unicode.Is(unicode.Bidi_Control, r) || strings.ContainsRune(`/\:*?"<>|`, r)
}

// undevice is name, a device's on Windows (its part before the first dot
// is: "Com1.txt" too, audit 19/12), with a "_" after that part.
func undevice(name string) string {
	base, rest, dotted := strings.Cut(name, ".")
	if !device(strings.ToUpper(base)) {
		return name
	}
	if dotted {
		return base + "_." + rest
	}
	return base + "_"
}

// device: base, upper case, is a device's name on Windows: CON, PRN,
// AUX, NUL, COM and LPT with a digit (¹ ² ³ too).
func device(base string) bool {
	switch base {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	for _, prefix := range []string{"COM", "LPT"} {
		if digit, ok := strings.CutPrefix(base, prefix); ok && utf8.RuneCountInString(digit) == 1 && strings.Contains("0123456789¹²³", digit) {
			return true
		}
	}
	return false
}

// bounded is name+ext within maxName bytes less room: name cut at a
// character's start, its trailing dots and spaces trimmed again.
func bounded(name, ext string, room int) string {
	limit := maxName - room - len(ext)
	if limit <= 0 {
		return ""
	}
	if len(name) > limit {
		for limit > 0 && !utf8.RuneStart(name[limit]) {
			limit--
		}
		name = strings.TrimRight(name[:limit], " .")
	}
	if name == "" {
		return ""
	}
	return name + ext
}

// Numbered is name the nth of its kind (n from 2): "Senza titolo 2.md",
// within the bound less room (FileName's).
func Numbered(name string, n, room int) string {
	ext := filepath.Ext(name)
	return bounded(strings.TrimSuffix(name, ext), " "+strconv.Itoa(n)+ext, room)
}
