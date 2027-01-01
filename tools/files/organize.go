// organize.go: the organize_files tool: folders, moves, copies, the trash
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"context"
	stderrors "errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/pathsec"
)

// What organize_files does.
const (
	DoFolder = "folder"
	DoMove   = "move"
	DoCopy   = "copy"
	DoTrash  = "trash"
	DoZip    = "zip"
	DoUnzip  = "unzip"
)

// maxTold bounds the changes its answer names one by one.
const maxTold = 100

// Organized is a change organize_files made: From and To are real paths, From
// empty for a folder made, To for what went to the trash.
type Organized struct{ Do, From, To string }

type organizeIn struct {
	Changes []fileChange `json:"changes" min:"1" max:"500" desc:"What to do, in order: all of it, or nothing"`
}

type fileChange struct {
	Do   string `json:"do" enum:"folder,move,copy,zip,unzip,trash" desc:"folder makes one; move also renames; zip puts a file or folder in an archive, and the next ones of the same to in the same; unzip opens one; trash is the computer's trash, where the user can take it back from"`
	Path string `json:"path" desc:"The file or folder; for folder, the one to make. Absolute, or relative to the first granted directory"`
	To   string `json:"to,omitempty" desc:"For move and copy: its new path, name included; or a folder that is there, to put it in with the name it has. For zip, the new .zip file; for unzip, the new folder"`
}

func (w *workspace) organizeTool() agent.Tool {
	return agent.NewTool("organize_files",
		"Make folders, and move, rename, copy, zip, unzip or trash files and folders of any kind, many in one call. "+
			"Folders missing on the way are made. Nothing is ever written over: a name taken is refused. Granted directories: "+w.dirList()+".",
		w.organize, agent.Edits())
}

// step is a change made, and how it is taken back; undo is nil when it cannot.
type step struct {
	Organized
	undo func()
	kept string // what a copy left out
}

func (w *workspace) organize(ctx context.Context, in organizeIn) (string, error) {
	w.organizing.Lock()
	defer w.organizing.Unlock()
	var done []step
	for i := 0; i < len(in.Changes); {
		parts := in.Changes[i : i+1]
		if in.Changes[i].Do == DoZip {
			parts = zipped(in.Changes, i)
		}
		s, err := w.change(ctx, parts)
		if err != nil {
			return "", w.takenBack(done, i, in.Changes, err)
		}
		done, i = append(done, s), i+len(parts)
	}
	said := w.organizedSaid(done)
	if w.organized != nil {
		all := make([]Organized, len(done))
		for i, s := range done {
			all[i] = s.Organized
		}
		said += w.organized(ctx, all)
	}
	return said, nil
}

// change makes one change; more than one, those that go in one archive.
func (w *workspace) change(ctx context.Context, all []fileChange) (step, error) {
	c := all[0]
	if err := ctx.Err(); err != nil {
		return step{}, err
	}
	if alone := c.Do == DoFolder || c.Do == DoTrash; alone != (c.To == "") {
		return step{}, agent.ToolError(ErrInput, "move, copy, zip and unzip need to, the new path; folder and trash take only path.")
	}
	switch c.Do {
	case DoFolder:
		return w.makeFolder(ctx, c.Path)
	case DoZip:
		return w.zipAll(ctx, all)
	}
	return w.changeOf(ctx, c)
}

// changeOf makes a change of a file or folder there is.
func (w *workspace) changeOf(ctx context.Context, c fileChange) (step, error) {
	from, info, err := w.source(ctx, c.Path)
	if err != nil {
		return step{}, err
	}
	switch c.Do {
	case DoMove:
		return w.move(ctx, from, c.To, info)
	case DoCopy:
		return w.duplicate(ctx, from, c.To, info)
	case DoUnzip:
		return w.unzip(ctx, from, c.To)
	default:
		return w.discard(ctx, from, info)
	}
}

// takenBack undoes what was done before the change i that failed with err, and
// says so.
func (w *workspace) takenBack(done []step, i int, all []fileChange, err error) error {
	var stays []string
	for _, s := range slices.Backward(done) {
		if s.undo != nil {
			s.undo()
		} else if s.Do == DoTrash {
			stays = append(stays, w.display(s.From))
		}
	}
	if stderrors.Is(err, context.Canceled) || stderrors.Is(err, context.DeadlineExceeded) {
		return err
	}
	code, why := ErrIO, "The system refused it: a folder that cannot be written, a file in use, or a full disk."
	var coded *errors.Error
	if stderrors.As(err, &coded) && coded.UserMsg != "" {
		code, why = coded.Code, coded.UserMsg
	}
	return errors.Wrap(err, code, "files not organized").WithUserMessage(noneMade(i, all, stays) + why)
}

// noneMade says which of many changes stopped them all, and what stays done.
func noneMade(i int, all []fileChange, stays []string) string {
	if len(all) == 1 {
		return ""
	}
	said := "Change " + strconv.Itoa(i+1) + " of " + strconv.Itoa(len(all)) + " (" + all[i].Do + " " + quoteName(all[i].Path) + ") cannot be made, so none was"
	if len(stays) > 0 {
		said += ", but for what is in the trash already: " + strings.Join(stays, ", ")
	}
	return said + ". "
}

// organizedSaid is the answer: each change, as it was made.
func (w *workspace) organizedSaid(done []step) string {
	var b strings.Builder
	for i, s := range done {
		if i == maxTold {
			b.WriteString("And " + strconv.Itoa(len(done)-i) + " more, all made.\n")
			break
		}
		b.WriteString(w.stepSaid(s) + "\n")
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func (w *workspace) stepSaid(s step) string {
	switch s.Do {
	case DoFolder:
		if s.undo == nil {
			return "The folder " + w.display(s.To) + " was there already."
		}
		return "Made the folder " + w.display(s.To) + "."
	case DoTrash:
		return w.display(s.From) + " is in the trash."
	case DoZip:
		return "Made the archive " + w.display(s.To) + "." + s.kept
	case DoUnzip:
		return "Opened " + w.display(s.From) + " in the folder " + w.display(s.To) + "." + s.kept
	case DoCopy:
		return "Copied " + w.display(s.From) + " to " + w.display(s.To) + "." + s.kept
	}
	return "Moved " + w.display(s.From) + " to " + w.display(s.To) + "."
}

// makeFolder makes the folder at path; one there already is left as it is.
func (w *workspace) makeFolder(ctx context.Context, path string) (step, error) {
	to, err := w.resolve(ctx, path)
	if err != nil {
		return step{}, err
	}
	s := step{Organized: Organized{Do: DoFolder, To: to}}
	if info, err := os.Lstat(to); err == nil {
		if !info.IsDir() {
			return step{}, agent.ToolError(ErrInput, w.display(to)+" is a file: the folder needs another name.")
		}
		return s, nil
	}
	undo := removesNew(to)
	p, err := w.place(ctx, to)
	if err != nil {
		undo()
		return step{}, err
	}
	defer closeRoot(p.dir)
	if err := p.dir.Mkdir(p.base, 0o755); err != nil { // #nosec G301 -- a folder of the person's own
		undo()
		return step{}, statError(err)
	}
	s.To, s.undo = p.real, undo
	return s, nil
}

// removesNew takes away the folders of path that are not there now, if still
// empty when it is called.
func removesNew(path string) func() {
	var made []string
	for d := path; !there(d) && filepath.Dir(d) != d; d = filepath.Dir(d) {
		made = append(made, d)
	}
	return func() {
		for _, d := range made {
			if info, err := os.Lstat(d); err == nil && info.IsDir() {
				_ = os.Remove(d) // only an empty one goes
			}
		}
	}
}

func there(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// source is the real path of a file or folder to move, copy or trash. A link
// is refused: followed, what it leads to would go.
func (w *workspace) source(ctx context.Context, path string) (string, os.FileInfo, error) {
	abs := filepath.Clean(path)
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(w.first(), abs)
	}
	real, err := w.resolve(ctx, path)
	if err != nil {
		return "", nil, err
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return "", nil, statError(err)
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return "", nil, agent.ToolError(ErrInput, quoteName(path)+" is a link or a device, not a file or a folder: it is left where it is.")
	}
	return real, info, nil
}

// place is a path where nothing is yet, its folder opened and made if missing.
type place struct {
	dir        *os.Root
	base, real string
}

// place opens the folder of the new thing at path; a name taken is refused.
func (w *workspace) place(ctx context.Context, path string) (place, error) {
	if len(filepath.Base(path)) > maxNewName {
		return place{}, agent.ToolError(ErrInput, "That name is too long: give a shorter one.")
	}
	dir, base, real, err := w.newPlace(ctx, path)
	if err != nil {
		return place{}, err
	}
	if err := w.isClosed(real); err != nil {
		closeRoot(dir)
		return place{}, err
	}
	if _, err := dir.Lstat(base); err == nil {
		closeRoot(dir)
		return place{}, agent.ToolError(ErrInput, "There is already "+w.display(real)+", and it is not written over: choose another name.")
	}
	return place{dir, base, real}, nil
}

// destination is where from goes when to is said: to itself, or in it when it
// is a folder there, or ends as one.
func (w *workspace) destination(ctx context.Context, from, to string) (string, error) {
	abs, err := w.resolve(ctx, to)
	if err != nil {
		return "", err
	}
	switch info, err := os.Stat(abs); {
	case sameFile(from, abs): // its own name, in other capitals
		abs = filepath.Join(filepath.Dir(abs), filepath.Base(filepath.Clean(to)))
	case err == nil && info.IsDir(), os.IsPathSeparator(to[len(to)-1]):
		abs = filepath.Join(abs, filepath.Base(from))
	}
	switch {
	case abs == from:
		return "", agent.ToolError(ErrInput, w.display(from)+" is there already: nothing to do.")
	case contains(from, abs) && !sameFile(from, abs): // Windows takes other capitals as the same path
		return "", agent.ToolError(ErrInput, "A folder does not go inside itself.")
	}
	return abs, nil
}

func sameFile(a, b string) bool {
	x, errX := os.Lstat(a)
	y, errY := os.Lstat(b)
	return errX == nil && errY == nil && os.SameFile(x, y)
}

// discard moves from to the trash.
func (w *workspace) discard(ctx context.Context, from string, info os.FileInfo) (step, error) {
	if w.trash == nil {
		return step{}, agent.ToolError(ErrInput, "There is no trash here, so nothing is deleted: tell the user.")
	}
	if err := w.mayLeave(ctx, from, "", info); err != nil {
		return step{}, err
	}
	unlock := w.lock(from)
	defer unlock()
	if err := w.trash(from); err != nil {
		return step{}, errors.Wrap(err, ErrIO, "not moved to the trash").WithUserMessage("The trash did not take " + w.display(from) + ": it is where it was. Tell the user.")
	}
	w.rebase(from, "")
	return step{Organized: Organized{Do: DoTrash, From: from}}, nil
}

// rebase follows what is known of from, and of what was in it, to its new
// place; with none, it is forgotten.
func (w *workspace) rebase(from, to string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	follow(w.seen, from, to)
	follow(w.copies, from, to)
	follow(w.looks, from, to)
	follow(w.shuts, from, to)
	follow(w.found, from, to)
	follow(w.noted, from, to)
	follow(w.made, from, to)
	if w.start != "" && to != "" && contains(from, w.start) {
		w.start = moved(w.start, from, to)
	}
}

func follow[V any](known map[string]V, from, to string) {
	went := map[string]V{}
	for p, v := range known {
		if contains(from, p) {
			went[p] = v
			delete(known, p)
		}
	}
	if to == "" {
		return
	}
	for p, v := range went {
		known[moved(p, from, to)] = v
	}
}

// moved is where p, that is from or in it, is once from is at to.
func moved(p, from, to string) string {
	rel, err := filepath.Rel(from, p)
	if err != nil {
		return p
	}
	return filepath.Join(to, rel)
}

// realParent is path by its folder's real path, itself as written.
func realParent(path string) string {
	return filepath.Join(pathsec.Real(filepath.Dir(path)), filepath.Base(path))
}
