// tool.go: the notes tool and its commands
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package notes

import (
	"context"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/internal/atomicfile"
	"github.com/agilira/ringil-agent-sdk/internal/lockfile"
)

type input struct {
	Command    string `json:"command" enum:"view,create,str_replace,insert,delete,rename" desc:"What to do"`
	Path       string `json:"path,omitempty" desc:"File or directory, such as /scratchpad/plan.md or /project"`
	FileText   string `json:"file_text,omitempty" desc:"create: the whole content"`
	OldStr     string `json:"old_str,omitempty" desc:"str_replace: text that appears exactly once"`
	NewStr     string `json:"new_str,omitempty" desc:"str_replace: its replacement"`
	InsertLine int    `json:"insert_line,omitempty" min:"0" desc:"insert: the line after which to insert; 0 is the top"`
	InsertText string `json:"insert_text,omitempty" desc:"insert: the text"`
	ViewStart  int    `json:"view_start,omitempty" min:"0" desc:"view: first line to show"`
	ViewEnd    int    `json:"view_end,omitempty" min:"0" desc:"view: last line to show"`
	NewPath    string `json:"new_path,omitempty" desc:"rename: the new path, in the same scope"`
}

// Tool returns the notes tool.
func (n *Notes) Tool() agent.Tool {
	desc := "Your notebooks of Markdown files: " + n.describeScopes() + ". " +
		"Keep working notes there: progress, findings, decisions, open questions, next steps; keep each scope's index short and current, it is shown to you every turn. " +
		"Never store credentials. Commands: view (a directory lists its files, a file shows numbered lines), create, str_replace, insert, delete, rename. " +
		"To save or write a note, call this tool with command create, the path and file_text; to add to a file, str_replace or insert."
	return agent.NewTool(DefaultName, desc, n.run)
}

func (n *Notes) run(ctx context.Context, in input) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if in.Path == "" && in.NewPath != "" && in.Command != "rename" {
		// new_path matters only to rename; models given a create often
		// put the note's path there (three runs of three on Qwen 3B).
		in.Path, in.NewPath = in.NewPath, ""
	}
	s, rel, err := n.resolve(in.Path)
	if err != nil {
		return "", err
	}
	if in.Command == "view" {
		return view(s, rel, in)
	}
	if s.ReadOnly {
		return "", agent.ToolError(ErrDenied, "/"+s.Name+" is read-only for you.")
	}
	return change(ctx, s, rel, in, n)
}

var part = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,99}$`)

// resolve splits /<scope>/<rel> and checks every component: no hidden
// names, no traversal, nothing but plain names.
func (n *Notes) resolve(p string) (Scope, string, error) {
	if strings.TrimSpace(p) == "" {
		return Scope{}, "", agent.ToolError(ErrInput, "path is missing: give the note's path, starting with one of: "+n.describeScopes()+".")
	}
	clean := strings.Trim(p, "/")
	name, rel, _ := strings.Cut(clean, "/")
	s, ok := n.scopes[name]
	if !ok {
		return Scope{}, "", agent.ToolError(ErrInput, "Paths start with one of: "+n.describeScopes()+".")
	}
	if rel == "" {
		return s, ".", nil
	}
	for _, c := range strings.Split(rel, "/") {
		if !part.MatchString(c) {
			return Scope{}, "", agent.ToolError(ErrInput, "Use plain file names (letters, digits, _ - .), no hidden names or ..")
		}
	}
	return s, rel, nil
}

func view(s Scope, rel string, in input) (string, error) {
	root, err := os.OpenRoot(s.Dir)
	if err != nil {
		return "", errors.Wrap(err, ErrIO, "cannot open the notes")
	}
	defer closeRoot(root)
	info, err := root.Lstat(rel)
	if err != nil {
		return "", agent.ToolError(ErrInput, "No such note: /"+s.Name+"/"+strings.TrimPrefix(rel, "."))
	}
	if info.IsDir() {
		return listing(root, s, rel)
	}
	text, err := readFile(s, rel)
	if err != nil {
		return "", err
	}
	return numbered(text, in.ViewStart, in.ViewEnd), nil
}

// listing shows the files of a directory, two levels deep, with sizes.
func listing(root *os.Root, s Scope, rel string) (string, error) {
	var lines []string
	walkErr := fs.WalkDir(root.FS(), rel, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == rel {
			return nil
		}
		if skip(rel, p, d) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if line := entryLine(s, p, d); line != "" {
			lines = append(lines, line)
		}
		return nil
	})
	if walkErr != nil {
		return "", errors.Wrap(walkErr, ErrIO, "cannot list the notes")
	}
	if len(lines) == 0 {
		return "/" + s.Name + " is empty.", nil
	}
	return strings.Join(lines, "\n"), nil
}

// skip leaves out hidden entries and anything deeper than two levels.
func skip(rel, p string, d fs.DirEntry) bool {
	return strings.HasPrefix(d.Name(), ".") || strings.Count(strings.TrimPrefix(p, rel+"/"), "/") > 1
}

func entryLine(s Scope, p string, d fs.DirEntry) string {
	if d.IsDir() {
		return "/" + s.Name + "/" + p + "/"
	}
	info, err := d.Info()
	if err != nil || !d.Type().IsRegular() {
		return ""
	}
	return "/" + s.Name + "/" + p + "  " + strconv.FormatInt(info.Size(), 10) + " bytes"
}

// splitLines splits text into lines, without the empty "line" after a
// final newline, and reports the file's line ending.
func splitLines(text string) ([]string, string, bool) {
	eol := "\n"
	if strings.Contains(text, "\r\n") {
		eol = "\r\n"
	}
	final := strings.HasSuffix(text, eol)
	text = strings.TrimSuffix(text, eol)
	if text == "" {
		return nil, eol, final
	}
	return strings.Split(text, eol), eol, final
}

func numbered(text string, start, end int) string {
	lines, _, _ := splitLines(text)
	if start < 1 {
		start = 1
	}
	if end < 1 || end > len(lines) {
		end = len(lines)
	}
	var b strings.Builder
	for i := start; i <= end; i++ {
		b.WriteString(strconv.Itoa(i))
		b.WriteByte('\t')
		b.WriteString(lines[i-1])
		b.WriteByte('\n')
	}
	if b.Len() == 0 {
		return "(no lines in that range)"
	}
	return b.String()
}

// change runs a writing command under the scope's lock, so that two
// agents sharing a scope never lose each other's edits.
func change(ctx context.Context, s Scope, rel string, in input, n *Notes) (string, error) {
	unlock, err := Lock(ctx, s)
	if err != nil {
		return "", err
	}
	defer unlock()
	root, err := os.OpenRoot(s.Dir)
	if err != nil {
		return "", errors.Wrap(err, ErrIO, "cannot open the notes")
	}
	defer closeRoot(root)
	out, err := command(root, s, rel, in, n)
	if err == nil && s.Wrote != nil {
		s.Wrote(rel)
		if _, rel2, rerr := n.resolve(in.NewPath); in.Command == "rename" && rerr == nil {
			s.Wrote(rel2)
		}
	}
	return out, err
}

// Lock takes s's lock, the one its changes take, until unlock: a host
// writing in the scope by itself (a project's wiki, Ringil's) never
// interleaves with an agent's change, nor another host's. It waits until
// ctx ends.
func Lock(ctx context.Context, s Scope) (unlock func(), err error) {
	root, err := os.OpenRoot(s.Dir)
	if err != nil {
		return nil, errors.Wrap(err, ErrIO, "cannot open the notes")
	}
	defer closeRoot(root)
	lock, err := lockOf(s, root)
	if err != nil {
		return nil, errors.Wrap(err, ErrIO, "cannot lock the notes")
	}
	if err := lockfile.Lock(ctx, lock); err != nil {
		closeFile(lock)
		return nil, err
	}
	return func() { closeFile(lock) }, nil // closed, it is released
}

// lockOf opens the scope's lock: in its LockDir, else in its root.
func lockOf(s Scope, root *os.Root) (*os.File, error) {
	if s.LockDir == "" {
		return lockfile.Open(root, lockName)
	}
	dir, err := os.OpenRoot(s.LockDir)
	if err != nil {
		return nil, err
	}
	defer closeRoot(dir)
	return lockfile.Open(dir, lockName)
}

// command runs a writing command in the scope's root.
func command(root *os.Root, s Scope, rel string, in input, n *Notes) (string, error) {
	switch in.Command {
	case "create":
		return create(root, s, rel, in.FileText)
	case "str_replace":
		return edit(root, s, rel, func(t string) (string, error) { return replaceOnce(t, in.OldStr, in.NewStr) })
	case "insert":
		return insert(root, s, rel, in)
	case "delete":
		return remove(root, s, rel)
	case "rename":
		return rename(root, s, rel, in.NewPath, n)
	}
	return "", agent.ToolError(ErrInput, "Unknown command.")
}

// insert at the top of a note that does not exist yet creates it: models
// often start an INDEX.md this way.
func insert(root *os.Root, s Scope, rel string, in input) (string, error) {
	if _, err := root.Lstat(rel); os.IsNotExist(err) && in.InsertLine == 0 && rel != "." {
		return create(root, s, rel, in.InsertText)
	}
	return edit(root, s, rel, func(t string) (string, error) { return insertAt(t, in.InsertLine, in.InsertText) })
}

func create(root *os.Root, s Scope, rel, text string) (string, error) {
	if rel == "." {
		return "", agent.ToolError(ErrInput, "Give a file path.")
	}
	if err := checkText(text); err != nil {
		return "", err
	}
	if _, err := root.Lstat(rel); os.IsNotExist(err) && countFiles(root) >= maxFiles {
		return "", agent.ToolError(ErrInput, "This scope has too many files; merge or delete some.")
	}
	if dir := path.Dir(rel); dir != "." {
		if err := root.MkdirAll(dir, s.dirMode()); err != nil {
			return "", errors.Wrap(err, ErrIO, "cannot create the folder")
		}
	}
	if err := s.write(root, rel, []byte(text)); err != nil {
		return "", errors.Wrap(err, ErrIO, "cannot write the note")
	}
	return "Saved /" + s.Name + "/" + rel + ".", nil
}

func edit(root *os.Root, s Scope, rel string, fn func(string) (string, error)) (string, error) {
	if _, err := root.Lstat(rel); os.IsNotExist(err) {
		return "", agent.ToolError(ErrInput, "/"+s.Name+"/"+rel+" does not exist yet; to start it, use command create with file_text.")
	}
	text, err := readFile(s, rel)
	if err != nil {
		return "", err
	}
	next, err := fn(text)
	if err != nil {
		return "", err
	}
	if err := checkText(next); err != nil {
		return "", err
	}
	if err := s.write(root, rel, []byte(next)); err != nil {
		return "", errors.Wrap(err, ErrIO, "cannot write the note")
	}
	return "Updated /" + s.Name + "/" + rel + ".", nil
}

func replaceOnce(text, old, repl string) (string, error) {
	switch n := strings.Count(text, old); {
	case old == "":
		return "", agent.ToolError(ErrInput, "old_str is empty.")
	case n == 0:
		return "", agent.ToolError(ErrInput, "old_str does not appear in the note; view it and copy the text exactly.")
	case n > 1:
		return "", agent.ToolError(ErrInput, "old_str appears "+strconv.Itoa(n)+" times; include more context so it is unique.")
	}
	return strings.Replace(text, old, repl, 1), nil
}

func insertAt(text string, line int, add string) (string, error) {
	lines, eol, final := splitLines(text)
	if line < 0 || line > len(lines) {
		return "", agent.ToolError(ErrInput, "insert_line is past the end ("+strconv.Itoa(len(lines))+" lines).")
	}
	added := strings.Split(strings.TrimSuffix(strings.ReplaceAll(add, "\r\n", "\n"), "\n"), "\n")
	out := append(append(append([]string{}, lines[:line]...), added...), lines[line:]...)
	joined := strings.Join(out, eol)
	if final || text == "" {
		joined += eol
	}
	return joined, nil
}

func remove(root *os.Root, s Scope, rel string) (string, error) {
	if rel == "." {
		return "", agent.ToolError(ErrInput, "Give a file or folder inside the scope.")
	}
	if _, err := root.Lstat(rel); err != nil {
		return "", agent.ToolError(ErrInput, "No such note.")
	}
	if err := root.RemoveAll(rel); err != nil {
		return "", errors.Wrap(err, ErrIO, "cannot delete the note")
	}
	return "Deleted /" + s.Name + "/" + rel + ".", nil
}

func rename(root *os.Root, s Scope, rel, newPath string, n *Notes) (string, error) {
	s2, rel2, err := n.resolve(newPath)
	if err != nil {
		return "", err
	}
	if err := renameable(root, s, s2, rel, rel2); err != nil {
		return "", err
	}
	if dir := path.Dir(rel2); dir != "." {
		if err := root.MkdirAll(dir, s.dirMode()); err != nil {
			return "", errors.Wrap(err, ErrIO, "cannot create the folder")
		}
	}
	if err := root.Rename(rel, rel2); err != nil {
		return "", agent.ToolError(ErrInput, "Cannot rename: no such note.")
	}
	return "Renamed to /" + s.Name + "/" + rel2 + ".", nil
}

// renameable checks a rename before anything is created for it.
func renameable(root *os.Root, from, to Scope, rel, rel2 string) error {
	if to.Name != from.Name || rel == "." || rel2 == "." {
		return agent.ToolError(ErrInput, "Rename within one scope, file to file.")
	}
	if _, err := root.Lstat(rel2); err == nil {
		return agent.ToolError(ErrInput, "The new path is taken.")
	}
	if _, err := root.Lstat(rel); err != nil {
		return agent.ToolError(ErrInput, "Cannot rename: no such note.")
	}
	return nil
}

func checkText(text string) error {
	if len(text) > MaxFile {
		return agent.ToolError(ErrInput, "A note is at most "+strconv.Itoa(MaxFile/1024)+" KiB; split it or summarize.")
	}
	if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return agent.ToolError(ErrInput, "Notes are text.")
	}
	return nil
}

// readFile reads a note that is a regular file of sane size.
func readFile(s Scope, rel string) (string, error) {
	root, err := os.OpenRoot(s.Dir)
	if err != nil {
		return "", errors.Wrap(err, ErrIO, "cannot open the notes")
	}
	defer closeRoot(root)
	data, err := atomicfile.Read(root, rel, MaxFile)
	if err != nil {
		return "", agent.ToolError(ErrInput, "Cannot read /"+s.Name+"/"+rel+": no such note, or not a plain file.")
	}
	return string(data), nil
}

// countFiles counts files and folders: both are bounded, or a model could
// make folders without end.
func countFiles(root *os.Root) int {
	n := 0
	walkErr := fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && p != "." && !strings.HasPrefix(d.Name(), ".") {
			n++
		}
		return nil
	})
	if walkErr != nil {
		return maxFiles
	}
	return n
}

func closeRoot(r *os.Root) {
	if err := r.Close(); err != nil {
		return
	}
}

func closeFile(f *os.File) {
	if err := f.Close(); err != nil {
		return // the lock is released on close either way
	}
}
