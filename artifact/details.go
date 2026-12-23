// details.go: what a person says of a work, kept with it (T3b)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package artifact

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/agilira/go-errors"
	"github.com/agilira/ringil-agent-sdk/internal/atomicfile"
)

// Details are what a person says of a work (Antonio 19/12, the Canvas's
// «Edit details»): its description, and the files of its context, their
// text told to the agent with the document. A folder's work keeps them
// by its folder, a set by its ID, a file of no work by its path: they
// follow a rename or a move as the work does.
type Details struct {
	Description string    `json:"description,omitempty"`
	Context     []Context `json:"context,omitempty"`
}

// Context is a file of a work's context: its name as it was given, its
// size, and its ID, the name of its copy and of its text in the store's
// folder of contexts (never in the work's folder: there it would be one
// of its files). A picture (21/12), a sound or a video (23/12) has its
// media type and no text: the agent looks at its copy, or reads its words.
type Context struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	MediaType string `json:"media_type,omitempty"`
	Ref
}

// Ref says a context's file is not one given but one kept elsewhere,
// read where it is and never copied (23/12, Antonio: what is changed
// there is what the work sees); of the two, one; neither, a file given.
type Ref struct {
	// Artifact is a work's of the library, by its key (Works.Key): its
	// folder, its set's ID or a lone file's path. It follows a rename or a
	// move, which change the artifacts' IDs; no file of it stands for it.
	Artifact string `json:"artifact,omitempty"`
	// Gallery is the ID of a gallery's item.
	Gallery string `json:"gallery,omitempty"`
}

// Linked says whether r refers to something.
func (r Ref) Linked() bool { return r != Ref{} }

// Recording says whether k is a sound or a video.
func (k Context) Recording() bool {
	return strings.HasPrefix(k.MediaType, "audio/") || strings.HasPrefix(k.MediaType, "video/")
}

// NewContext is a file given to a work's context: its name, its bytes,
// and its text (the caller reads it: a PDF's, a sheet's); a picture, a
// sound or a video its media type instead; one kept elsewhere its Ref
// and its name, with no bytes.
type NewContext struct {
	Name      string
	Data      []byte
	Text      string
	MediaType string
	Ref
}

// Bounds of a work's details.
const (
	// MaxDescription bounds a description, in characters (runes).
	MaxDescription = 4000
	// MaxContext bounds the files of a context.
	MaxContext = 20
	// MaxContextText bounds a context file's text kept, in bytes.
	MaxContextText = 1 << 20
)

// contextDir is the store's folder of the contexts' files.
const contextDir = "context"

// DetailsOf returns the details of the work of the artifact id, none
// said empty.
func (l *Local) DetailsOf(ctx context.Context, id string) (Details, error) {
	idx, err := l.snapshot(ctx)
	if err != nil {
		return Details{}, err
	}
	a, ok := idx.artifact(id)
	if !ok {
		return Details{}, errors.New(ErrNotFound, "no such artifact")
	}
	d := idx.Details[NewWorks(idx.Works, idx.Sets, idx.Orders).Key(a.Path)]
	d.Context = slices.Clone(d.Context)
	return d, nil
}

// SetDetails gives the work of the artifact id its details, whole: the
// description, the files of its context kept (keep, by their IDs, in
// that order), then add. Everything runs under the index lock so a
// concurrent sweep never removes newly written files; a refusal writes
// nothing, and files no longer kept are swept once the new index lands.
func (l *Local) SetDetails(ctx context.Context, id, description string, keep []string, add []NewContext) (Details, error) {
	if err := checkDetails(description, keep, add); err != nil {
		return Details{}, err
	}
	var out Details
	var added []Context
	err := l.lockedRoot(ctx, func(root *os.Root, idx *index) (bool, error) {
		a, ok := idx.artifact(id)
		if !ok {
			return false, errors.New(ErrNotFound, "no such artifact")
		}
		key := NewWorks(idx.Works, idx.Sets, idx.Orders).Key(a.Path)
		was := idx.Details[key]
		held, err := kept(was.Context, keep)
		if err != nil {
			return false, err
		}
		next := Details{Description: description, Context: held}
		added, err = writeContextRoot(root, notLinked(next.Context, add))
		if err != nil {
			return false, err
		}
		next.Context = append(next.Context, added...)
		idx.setDetails(key, next)
		out = next
		return true, nil
	})
	if err != nil {
		if len(added) > 0 {
			l.removeContext(added)
		}
		return Details{}, err
	}
	return out, nil
}

// kept are the files of was that keep names by ID, in its order, each at
// most once.
func kept(was []Context, keep []string) ([]Context, error) {
	seen := make(map[string]bool, len(keep))
	var out []Context
	for _, k := range keep {
		if seen[k] {
			return nil, errors.New(ErrInput, "a context's file is kept twice")
		}
		seen[k] = true
		at := slices.IndexFunc(was, func(c Context) bool { return c.ID == k })
		if at < 0 {
			return nil, errors.New(ErrInput, "a context's file kept is not of this work")
		}
		out = append(out, was[at])
	}
	return out, nil
}

// Relink is a context of links alone (a project's: its files are in its
// folder) as SetDetails makes one: those of was kept (by ID, in that
// order), then add, each thing once.
func Relink(was []Context, keep []string, add []NewContext) ([]Context, error) {
	if err := checkDetails("", keep, add); err != nil {
		return nil, err
	}
	out, err := kept(was, keep)
	if err != nil {
		return nil, err
	}
	for _, c := range notLinked(out, add) {
		if !c.Linked() {
			return nil, errors.New(ErrInput, "a context of links keeps no copy")
		}
		out = append(out, newContext(c))
	}
	return out, nil
}

// Follow is cs with the artifacts moved from from to to (a file, or a
// folder with what is in it) followed there, and whether one was.
func Follow(cs []Context, from, to string) ([]Context, bool) {
	out, moved := slices.Clone(cs), false
	for i, c := range out {
		if c.Artifact == "" {
			continue
		}
		if p, ok := under(c.Artifact, from, to); ok {
			out[i].Artifact, moved = p, true
		}
	}
	return out, moved
}

// newContext is c as a context keeps it, under a new ID.
func newContext(c NewContext) Context {
	var b [12]byte
	_, _ = rand.Read(b[:]) // crypto/rand never fails (Go 1.24)
	return Context{ID: hex.EncodeToString(b[:]), Name: contextName(c.Name), Size: int64(len(c.Data)), MediaType: c.MediaType, Ref: c.Ref}
}

// notLinked is add without what held refers to already, each once.
func notLinked(held []Context, add []NewContext) []NewContext {
	has := map[Ref]bool{}
	for _, c := range held {
		has[c.Ref] = true
	}
	return slices.DeleteFunc(slices.Clone(add), func(c NewContext) bool {
		twice := c.Linked() && has[c.Ref]
		has[c.Ref] = true
		return twice
	})
}

// ContextDir is the folder of the contexts' texts: the agent reads it,
// never writes it (the store's, SetDetails).
func (l *Local) ContextDir() string { return filepath.Join(l.dir, contextDir) }

// ContextPath is where the text of the context's file id is kept.
func (l *Local) ContextPath(id string) (string, error) {
	if !contextID(id) {
		return "", errors.New(ErrInput, "no such context file")
	}
	return filepath.Join(l.ContextDir(), id+".txt"), nil
}

// ContextCopy is where the copy of the context's file id is kept: a
// picture's, for an agent to look at it.
func (l *Local) ContextCopy(id string) (string, error) {
	if !contextID(id) {
		return "", errors.New(ErrInput, "no such context file")
	}
	return filepath.Join(l.ContextDir(), id), nil
}

// ContextText returns the text kept of the context's file id.
func (l *Local) ContextText(id string) (string, error) {
	if !contextID(id) {
		return "", errors.New(ErrInput, "no such context file")
	}
	root, err := os.OpenRoot(l.dir)
	if err != nil {
		return "", errors.Wrap(err, ErrIO, "cannot open the artifact directory")
	}
	defer closeRoot(root)
	data, err := atomicfile.Read(root, contextDir+"/"+id+".txt", MaxContextText)
	if err != nil {
		return "", errors.Wrap(err, ErrIO, "cannot read a context's text")
	}
	return string(data), nil
}

// checkDetails checks what SetDetails is given.
func checkDetails(description string, keep []string, add []NewContext) error {
	switch {
	case utf8.RuneCountInString(description) > MaxDescription || !utf8.ValidString(description):
		return errors.New(ErrInput, "a description is text of at most 4000 characters")
	case len(keep)+len(add) > MaxContext:
		return errors.New(ErrInput, "a context is of at most 20 files")
	}
	for i, k := range keep {
		if !contextID(k) || slices.Contains(keep[:i], k) {
			return errors.New(ErrInput, "a context's file is kept once")
		}
	}
	for _, c := range add {
		if err := checkAdded(c); err != nil {
			return err
		}
	}
	return nil
}

// checkAdded checks a file given to a context: it has a name; a picture,
// a sound or a video is of a kind kept, with no text.
func checkAdded(c NewContext) error {
	switch {
	case contextName(c.Name) == "":
		return errors.New(ErrInput, "a context's file has a name")
	case c.Linked():
		return checkLinked(c)
	case c.MediaType != "" && (!contextMedia[c.MediaType] || c.Text != ""):
		return errors.New(ErrInput, "a context's picture, sound or video is of a kind kept, with no text")
	}
	return nil
}

// checkLinked checks what a context is to refer to: one thing, with no
// bytes of its own, a work by its key.
func checkLinked(c NewContext) error {
	switch {
	case c.Artifact != "" && c.Gallery != "", c.Text != "", len(c.Data) > 0:
		return errors.New(ErrInput, "a context refers to one thing, and keeps no copy of it")
	case c.Artifact != "" && !filepath.IsAbs(c.Artifact) && !setID(c.Artifact):
		return errors.New(ErrInput, "a context refers to a work by its key")
	}
	return nil
}

// contextMedia are the media types a context keeps with no text.
var contextMedia = map[string]bool{
	"audio/wav": true, "audio/mpeg": true, "audio/aiff": true, "audio/aac": true, "audio/ogg": true, "audio/flac": true, "audio/mp4": true,
	"video/mp4": true, "video/quicktime": true, "video/webm": true,
	"image/jpeg": true, "image/png": true, "image/gif": true, "image/webp": true}

// contextName is a context file's name as kept: its last part, one line.
func contextName(name string) string {
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	return cleanTitle(name)
}

// contextID says id is one of the IDs writeContext gives.
func contextID(id string) bool {
	_, err := hex.DecodeString(id)
	return len(id) == 24 && err == nil && strings.ToLower(id) == id
}

// writeContextRoot writes the files of add into root, each its copy and
// its text (bounded), under a new ID, one that refers to something its ID
// alone; on a failure, none.
func writeContextRoot(root *os.Root, add []NewContext) ([]Context, error) {
	if len(add) == 0 {
		return nil, nil
	}
	if err := root.Mkdir(contextDir, 0o700); err != nil && !os.IsExist(err) {
		return nil, errors.Wrap(err, ErrIO, "cannot make the folder of contexts")
	}
	var out []Context
	for _, c := range add {
		k := newContext(c)
		out = append(out, k)
		if c.Linked() {
			continue // kept where it is
		}
		if err := writeContextFile(root, k.ID, c); err != nil {
			removeContextRoot(root, out)
			return nil, err
		}
	}
	return out, nil
}

// writeContextFile writes one context file's copy and its text, the text
// cut at MaxContextText on a rune's edge; one with a media type its copy alone.
func writeContextFile(root *os.Root, id string, c NewContext) error {
	text := c.Text
	if len(text) > MaxContextText {
		cut := MaxContextText
		for cut > 0 && !utf8.RuneStart(text[cut]) {
			cut--
		}
		text = text[:cut]
	}
	if err := atomicfile.Write(root, contextDir+"/"+id, c.Data); err != nil {
		return errors.Wrap(err, ErrIO, "cannot write a context's file")
	}
	if c.MediaType != "" {
		return nil
	}
	if err := atomicfile.Write(root, contextDir+"/"+id+".txt", []byte(text)); err != nil {
		return errors.Wrap(err, ErrIO, "cannot write a context's text")
	}
	return nil
}

// removeContextRoot takes away the files of cs from root.
func removeContextRoot(root *os.Root, cs []Context) {
	for _, c := range cs {
		_ = root.Remove(contextDir + "/" + c.ID)
		_ = root.Remove(contextDir + "/" + c.ID + ".txt")
	}
}

// removeContext takes away the files of cs.
func (l *Local) removeContext(cs []Context) {
	root, err := os.OpenRoot(l.dir)
	if err != nil {
		return
	}
	defer closeRoot(root)
	removeContextRoot(root, cs)
}

// contextIDs are the IDs of all context files held by idx.Details.
func (idx *index) contextIDs() map[string]bool {
	var held map[string]bool
	for _, d := range idx.Details {
		for _, c := range d.Context {
			if held == nil {
				held = map[string]bool{}
			}
			held[c.ID] = true
		}
	}
	return held
}

// droppedContext says whether any ID in had is no longer held by idx.
func droppedContext(had map[string]bool, idx *index) bool {
	if len(had) == 0 {
		return false
	}
	now := idx.contextIDs()
	for id := range had {
		if !now[id] {
			return true
		}
	}
	return false
}

// sweepContextRoot takes away the contexts' files in root no details in
// idx hold (dropped, or of a work gone). Must be called under lock.
func sweepContextRoot(root *os.Root, idx *index) {
	held := idx.contextIDs()
	dir, err := root.Open(contextDir)
	if err != nil {
		return
	}
	names, _ := dir.Readdirnames(-1)
	_ = dir.Close()
	for _, n := range names {
		if !held[strings.TrimSuffix(n, ".txt")] {
			_ = root.Remove(contextDir + "/" + n)
		}
	}
}

// setDetails keeps d at key; empty, none.
func (idx *index) setDetails(key string, d Details) {
	if d.Description == "" && len(d.Context) == 0 {
		delete(idx.Details, key)
		return
	}
	if idx.Details == nil {
		idx.Details = map[string]Details{}
	}
	idx.Details[key] = d
}

// artifact is the artifact id, if the index has it.
func (idx *index) artifact(id string) (Artifact, bool) {
	at := slices.IndexFunc(idx.Artifacts, func(x Artifact) bool { return x.ID == id })
	if at < 0 {
		return Artifact{}, false
	}
	return idx.Artifacts[at], true
}

// moveDetails follows a file or a folder moved from from to to in the
// details kept by a path (a folder's, a file's of no work), and in what
// the contexts refer to.
func (idx *index) moveDetails(from, to string) {
	if len(idx.Details) == 0 {
		return
	}
	next := make(map[string]Details, len(idx.Details))
	for key, d := range idx.Details {
		if p, ok := under(key, from, to); ok {
			key = p
		}
		d.Context, _ = Follow(d.Context, from, to)
		next[key] = d
	}
	idx.Details = next
}

// keepDetails drops the details of works gone: a folder's no longer a
// work, a set's no longer kept, a file's of no work no longer listed
// (listed: the written ones' paths) or in a work now.
func (idx *index) keepDetails(listed map[string]bool) {
	works := NewWorks(idx.Works, idx.Sets, idx.Orders)
	for key := range idx.Details {
		_, folder := idx.Works[key]
		set := slices.ContainsFunc(idx.Sets, func(s Set) bool { return s.ID == key })
		_, inWork := works.Of(key)
		if !folder && !set && (!listed[key] || inWork) {
			delete(idx.Details, key)
		}
	}
	if len(idx.Details) == 0 {
		idx.Details = nil
	}
}

// readDetails are the details the index has: one it cannot read is
// none, each context's file of a valid ID.
func readDetails(raw json.RawMessage) map[string]Details {
	var read map[string]Details
	if len(raw) == 0 || json.Unmarshal(raw, &read) != nil {
		return nil
	}
	for key, d := range read {
		d.Context = slices.DeleteFunc(d.Context, func(c Context) bool { return !contextID(c.ID) })
		read[key] = d
	}
	return read
}
