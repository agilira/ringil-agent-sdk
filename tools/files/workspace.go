// workspace.go: directories granted to the agent's file tools
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package files gives an agent tools for the directories the host grants:
// read_file, read_document, list_directory, glob and grep to read,
// write_file and edit_file to change, write_sheet and edit_sheet for Excel
// workbooks, edit_pdf for PDFs, edit_images for pictures, organize_files for folders, moves and copies.
//
// Changes follow three rules. A file is changed only if the model read it
// and it has not changed since (someone else's edit is never lost). A
// write is whole or nothing: a temporary file renamed over the old one.
// Protected paths (DefaultProtected: other agents' rules, editor and CI
// settings, .git) are written only with Config.ConfirmProtected's yes.
//
// Paths may be absolute host paths inside any granted directory, or
// relative to the first one, so "read /home/me/notes/todo.md" works as the
// user said it. A path outside every grant is either refused or, when the
// host sets Config.Ask, offered to the user.
//
// Security does not rest on the path the model asked for. Every file and
// directory is opened through os.Root and then asked where it really is
// (/proc/self/fd, F_GETPATH, GetFinalPathNameByHandle); that real path must
// lie inside a grant and outside the excluded secrets. A symlink with an
// innocent name, or a file swapped for a link mid-search, therefore reads
// nothing it should not.
package files

import (
	"context"
	"crypto/sha256"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agilira/ringil-agent-sdk/dirs"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/pathsec"
)

// ErrConfig is returned for an unusable workspace configuration.
const ErrConfig errors.ErrorCode = "FILES_CONFIG"

// Model-facing error codes.
const (
	ErrOutside  errors.ErrorCode = "FILE_OUTSIDE"
	ErrExcluded errors.ErrorCode = "FILE_EXCLUDED"
	ErrNotFound errors.ErrorCode = "FILE_NOT_FOUND"
	ErrInput    errors.ErrorCode = "FILE_INPUT"
	ErrBinary   errors.ErrorCode = "FILE_BINARY"
	ErrIO       errors.ErrorCode = "FILE_IO"
	ErrReadOnly errors.ErrorCode = "FILE_READ_ONLY"
	// ErrCannot: the file is good, and what was asked of it is right, but the
	// tool has no way to do it: the host may have another. Never a file that
	// is damaged or closed.
	ErrCannot errors.ErrorCode = "FILE_CANNOT"
)

// Config grants directories to the file tools.
type Config struct {
	// Dirs are the granted directories; relative paths in tool calls are
	// resolved against the first one.
	Dirs []string
	// ReadOnly are directories granted to read and never written: a
	// write, an edit or a new file inside one is refused, wherever the
	// path came from (a link included). They are searched after Dirs.
	ReadOnly []string
	// Kept are directories read as their grant says and never written,
	// there or not yet: unlike ReadOnly, they grant nothing (ringil's: the
	// files the person sent, 30/12). CopyNew copies out of them.
	Kept []string
	// Exclude replaces DefaultExclude when not nil; an empty, non-nil
	// slice excludes nothing.
	Exclude []string
	// Own are the agent's own directories, never shown, read or offered:
	// nil is the program's (dirs.Program().Own(): its configuration and
	// state); an empty, non-nil slice is none.
	Own []string
	// OwnRead are files inside Own the agent reads and never writes
	// (ringil's: the context of the work open beside its chat, given by
	// the person, 20/12): each read-only, the rest of Own, their folder
	// included, still never shown. One outside Own, or no regular file,
	// is refused: it is no opening.
	OwnRead []string
	// ReadFiles are files granted alone, to read and never written, by
	// their absolute paths (ringil's: what a work's context refers to,
	// chosen by the person, 23/12): nothing beside one is granted with
	// it. One inside a granted directory is as that directory is; one
	// excluded, or no regular file, is refused.
	ReadFiles []string
	// Ask, when set, is called for a path outside every granted directory
	// with the directory that would be granted; true grants it for the
	// workspace's life. The CLI asks in the terminal, an app shows a
	// dialog. Nil refuses such paths. Excluded directories are never
	// offered.
	Ask func(ctx context.Context, dir string) (bool, error)
	// AllowFile, when set, is called for a regular file outside every granted
	// directory before Ask; true grants only that file, to be read and
	// changed, without granting its parent directory.
	AllowFile func(ctx context.Context, file string) bool
	// Protected replaces DefaultProtected when not nil.
	Protected []string
	// ProtectedFiles are files protected as well, by their exact path, not
	// as patterns: a path with [ or * in it means itself. They are
	// matched where they really are (through symbolic links), as the
	// file system compares names (case, a Windows drive).
	ProtectedFiles []string
	// ConfirmProtected is asked before every write to a protected path,
	// whatever else was allowed; nil refuses them.
	ConfirmProtected func(ctx context.Context, path string) (bool, error)
	// Movable says relative paths start where the host says (SetStart, a
	// work of its own), the first grant until then: the tools'
	// descriptions then name no folder they start in.
	Movable bool
	// Reveal, when set, is given what write_file and edit_file are to
	// write or replace, and the file as it is now ("" for a new one), and
	// returns it with the secrets the model saw as marks (package redact):
	// a file read with a key hidden is written back with its key. ok false
	// refuses the write: the text has a mark whose value is not known.
	Reveal func(text, file string) (out string, ok bool)
	// Hide, when set, is given a file read_file or grep shows a piece of,
	// and returns what hides its secrets in that piece: a table's row with
	// its heads on another page. It adds to what the host hides of every
	// result; files over 1 MB are not given.
	Hide func(file string) func(piece string) string
	// Closed, when set, is why the agent may not see what is at abs, a real
	// path in a grant, now; nil when it may. Asked at every look, it may
	// change; what it closes is not listed either (ringil's: the works of
	// the user's other chats, 25/12).
	Closed func(abs string) error
	// Blind: the model sees no pictures. read_document and edit_pdf give
	// it none, and say so: sent one, the run would end there.
	Blind bool
	// Print makes a PDF of the page (HTML, SVG) at path, a real one, that holds
	// data: edit_pdf then takes pages too. Nil where nothing prints.
	Print func(ctx context.Context, path string, data []byte) (Printed, error)
	// PrintedFrom, when set, is the page the PDF at a real path was printed
	// from, "" for none, and whether the PDF was changed itself since. The
	// model is told, and prints it again in its place.
	PrintedFrom func(ctx context.Context, real string) (page string, reworked bool)
	// Trash moves a real path to the computer's trash (trash.Move); nil,
	// organize_files deletes nothing.
	Trash func(path string) error
	// Organized, when set, is told what organize_files did, once it is all
	// done, and returns what to add to its answer (ringil's: the works and
	// the chats' files follow).
	Organized func(ctx context.Context, done []Organized) string
}

// ownOf is own, or the program's own places when nil.
func ownOf(own []string) []string {
	if own != nil {
		return own
	}
	d, err := dirs.Program()
	if err != nil {
		return nil
	}
	return d.Own()
}

// Workspace is a set of granted directories.
type Workspace interface {
	// ReadTools returns read_file, read_document, list_directory, glob and grep.
	ReadTools() []agent.Tool
	// WriteTools returns write_file, edit_file, write_sheet, edit_sheet, edit_pdf, edit_images and organize_files. Hosts usually confirm
	// these calls (the CLI does unless --accept-edits).
	WriteTools() []agent.Tool
	// Dirs returns the granted directories, resolved.
	Dirs() []string
	// ReadFile reads a whole file under read_file's rules (a grant, the
	// exclusions, the descriptor checked), at most max bytes, with its
	// media type and real path: a host hands it to tools that take a file
	// the agent made, such as artifact.Access.Files.
	ReadFile(ctx context.Context, path string, max int64) (Content, error)
	// Stat is a file's real path and size, under read_file's rules, never
	// reading it: a host sizes its read by it (a video too large to be
	// shown is not read whole to be refused), or hands the path to what
	// reads it a piece at a time (a recording transcribed).
	Stat(ctx context.Context, path string) (FileInfo, error)
	// Bring writes what from gives to a new file at path, as SaveNew does and
	// of any size. One the run made (MadeHere) that over says to be the same is
	// replaced; nil replaces none. It returns the real path, and how the file
	// was left there.
	Bring(ctx context.Context, from io.Reader, path string, over func(real string) bool) (string, os.FileInfo, error)
	// MadeHere reports whether the file at real, a real path, was made by the
	// run of ctx, by these tools or by Bring, and no one changed it since.
	MadeHere(ctx context.Context, real string) bool
	// TakeBack deletes a file MadeHere, that turned out not to be a result; false
	// where it is not one.
	TakeBack(ctx context.Context, real string) bool
	// SaveNew writes data to a new file at path, under write_file's rules
	// (a grant, the exclusions, never a protected path), never over a file
	// that is there: a name taken gets -2, -3… before its extension. It
	// returns the file's real path. A host hands it to the tools that make
	// files (an image made).
	SaveNew(ctx context.Context, path string, data []byte) (string, error)
	// CopyNew copies what is at from, a file or a folder there, to a new
	// one at path, as SaveNew does (never over another: -2, -3…). What the
	// model has read of it counts as read in the copy. Of a folder, what
	// no tool may write (links, exclusions, protected files) is left out.
	CopyNew(ctx context.Context, from, path string) (string, error)
	// LookedAt are the pages of the PDF at path, holding data, that edit_pdf
	// already showed the run of ctx as they are now: a host has no need to
	// show them again.
	LookedAt(ctx context.Context, path string, data []byte) []int
	// Shut are the PDFs a tool could not open, as they still are: a host
	// may keep a model from taking them apart with commands.
	Shut() []string
	// Settled are the names of the PDFs the run was told are not made lighter:
	// it is not to try in some other way.
	Settled(run string) []string
	// Ours says that the PDF at path was made here, with no mark of edit_pdf.
	Ours(path string)
	// Seen reports whether the model has read the file at path, or wrote it.
	Seen(path string) bool
	// CanSave reports whether SaveNew would accept path (inside a grant,
	// not excluded, not protected, a valid name, in a folder that takes
	// files); it leaves nothing behind. Asked before paying for the data.
	CanSave(ctx context.Context, path string) error
	// SetStart makes dir, a directory there inside a grant written to,
	// where relative paths and searches start: the work a host has the
	// agent on. Only with Config.Movable.
	SetStart(dir string) error
	// Start is where relative paths start now, resolved.
	Start() string
	// MarkSeen records data as what the model already knows path holds
	// (e.g. a document placed whole in the system prompt), so edit_file
	// and write_file work without a prior read_file while still detecting
	// later changes on disk.
	MarkSeen(path string, data []byte)
}

// New checks the configuration and resolves the granted directories.
func New(cfg Config) (Workspace, error) {
	if len(cfg.Dirs) == 0 {
		return nil, errors.New(ErrConfig, "grant at least one directory")
	}
	patterns := cfg.Exclude
	if patterns == nil {
		patterns = DefaultExclude
	}
	pol, err := newPolicy(patterns)
	if err != nil {
		return nil, errors.New(ErrConfig, "bad exclude pattern")
	}
	pol = pol.withRoots(ownOf(cfg.Own))
	if pol, err = pol.withOpenings(cfg.OwnRead); err != nil {
		return nil, err
	}
	protectedPatterns := cfg.Protected
	if protectedPatterns == nil {
		protectedPatterns = DefaultProtected
	}
	prot, err := newPolicy(protectedPatterns)
	if err != nil {
		return nil, errors.New(ErrConfig, "bad protected pattern")
	}
	w := &workspace{policy: pol, ask: cfg.Ask, allowFile: cfg.AllowFile, protected: prot, files: exactFiles(cfg.ProtectedFiles), confirmProtected: cfg.ConfirmProtected, movable: cfg.Movable, revealed: cfg.Reveal, hide: cfg.Hide, closed: cfg.Closed, blind: cfg.Blind, trash: cfg.Trash, print: cfg.Print, printedFrom: cfg.PrintedFrom, organized: cfg.Organized}
	if err := w.grant(cfg); err != nil {
		return nil, err
	}
	return w, nil
}

// grant gives w what cfg grants: its directories, those only read, the
// openings' folders and the files alone.
func (w *workspace) grant(cfg Config) (err error) {
	if w.dirs, err = grantedDirs(w.policy, cfg.Dirs); err != nil {
		return err
	}
	if w.readOnly, err = grantedDirs(w.policy, cfg.ReadOnly); err != nil {
		return err
	}
	w.readOnly = withFolders(w.readOnly, w.policy.openings)
	w.dirs = append(w.dirs, w.readOnly...)
	for _, d := range cfg.Kept {
		w.kept = append(w.kept, pathsec.Real(d))
	}
	w.alone, err = w.grantedFiles(cfg.ReadFiles)
	return err
}

// withFolders adds to readOnly the folders of the openings: of what is
// in one, the policy lets only its opening through.
func withFolders(readOnly, openings []string) []string {
	for _, o := range openings {
		if d := filepath.Dir(o); !slices.Contains(readOnly, d) {
			readOnly = append(readOnly, d)
		}
	}
	return readOnly
}

// grantedDirs are the directories given, resolved; one the policy
// excludes is refused.
func grantedDirs(pol policy, dirs []string) ([]string, error) {
	var out []string
	for _, d := range dirs {
		real, err := resolveDir(d)
		if err != nil {
			return nil, err
		}
		if pol.excluded(real) {
			return nil, errors.New(ErrConfig, "granted directory is excluded by policy: "+d)
		}
		out = append(out, real)
	}
	return out, nil
}

// grantedFiles are the files granted alone, by their real paths: those in
// no granted directory.
func (w *workspace) grantedFiles(paths []string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, p := range paths {
		if !filepath.IsAbs(p) {
			return nil, errors.New(ErrConfig, "a file granted alone is an absolute path: "+p)
		}
		info, err := os.Lstat(filepath.Clean(p)) // the path given: a link is no file
		if os.IsNotExist(err) {
			continue // gone since it was granted: nothing to read, the run goes on
		}
		real := filepath.Clean(pathsec.Real(p))
		if err != nil || !info.Mode().IsRegular() || w.policy.excluded(real) {
			return nil, errors.New(ErrConfig, "a file granted alone is a regular file the policy lets be read: "+p)
		}
		if _, ok := w.grantOf(real); !ok {
			out[real] = true
		}
	}
	return out, nil
}

// exactFiles indexes ProtectedFiles by where they are: their path and,
// when it differs, their real one.
func exactFiles(paths []string) map[string]bool {
	out := map[string]bool{}
	for _, p := range paths {
		if p == "" {
			continue
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			continue
		}
		out[fileKey(abs)] = true
		if real, err := filepath.EvalSymlinks(abs); err == nil {
			out[fileKey(real)] = true
		} else if dir, err := filepath.EvalSymlinks(filepath.Dir(abs)); err == nil {
			out[fileKey(filepath.Join(dir, filepath.Base(abs)))] = true // not made yet
		}
	}
	return out
}

func fileKey(abs string) string { return strings.Join(components(abs), "/") }

// readOnlyAt: real is inside a directory granted only to read or kept, or
// a file granted alone.
func (w *workspace) readOnlyAt(real string) bool {
	if w.alone[real] {
		return true
	}
	return within(w.readOnly, real) || w.keptAt(real)
}

// keptAt: real is inside one of Config.Kept.
func (w *workspace) keptAt(real string) bool { return within(w.kept, real) }

// within: real is one of folders, or inside one.
func within(folders []string, real string) bool {
	return slices.ContainsFunc(folders, func(d string) bool {
		rel, err := filepath.Rel(d, real)
		return err == nil && (rel == "." || filepath.IsLocal(rel))
	})
}

// readOnlyError says a path is in a folder only read.
func readOnlyError() error {
	return agent.ToolError(ErrReadOnly, "That folder is only read: nothing is written there. To change a file of it, change a copy in your work.")
}

// protects: real is protected, by a pattern or as one of ProtectedFiles.
func (w *workspace) protects(real string) bool {
	return w.protected.excluded(real) || w.files[fileKey(real)]
}

func resolveDir(d string) (string, error) {
	abs, err := filepath.Abs(d)
	if err != nil {
		return "", errors.New(ErrConfig, "cannot resolve "+d)
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", errors.New(ErrConfig, "granted directory does not exist: "+d)
	}
	info, err := os.Stat(real)
	if err != nil || !info.IsDir() {
		return "", errors.New(ErrConfig, "granted path is not a directory: "+d)
	}
	return real, nil
}

type workspace struct {
	revealed         func(text, file string) (string, bool) // Config.Reveal
	hide             func(file string) func(string) string  // Config.Hide
	closed           func(abs string) error                 // Config.Closed
	blind            bool                                   // Config.Blind
	trash            func(string) error                     // Config.Trash
	print            func(context.Context, string, []byte) (Printed, error)
	printedFrom      func(context.Context, string) (string, bool)
	organized        func(context.Context, []Organized) string
	organizing       sync.Mutex // one organize_files at a time
	policy           policy
	ask              func(context.Context, string) (bool, error)
	allowFile        func(context.Context, string) bool
	protected        policy
	files            map[string]bool // ProtectedFiles, by their components
	confirmProtected func(context.Context, string) (bool, error)
	// mu guards dirs, which grows when the user grants a directory; it is
	// held while asking, so one request is never asked twice.
	mu   sync.Mutex
	dirs []string
	// readOnly are the grants (in dirs too) never written, resolved.
	readOnly []string
	// kept are Config.Kept, resolved.
	kept []string
	// alone are the files granted by themselves (Config.ReadFiles), by
	// their real paths; never changed.
	alone map[string]bool
	// named are those Config.AllowFile granted, by their real paths: changed too.
	named map[string]bool
	// start is where relative paths start, set by SetStart ("": dirs[0]);
	// movable, it may be (Config.Movable).
	start   string
	movable bool
	// seen is what the model knows each file holds: read or written last.
	seen map[string]stamp
	made map[string]madeFile // by real path
	// copies are the files made by CopyNew, as they were made: edit_pdf
	// changes them where they are.
	copies map[string][sha256.Size]byte
	// looks are the PDFs edit_pdf made, by their real paths.
	looks map[string]looked
	noted map[string]looked    // the PDFs whose notes a run was told, as they were then
	shuts map[string]time.Time // the PDFs that cannot be opened, and when they were written
	// settled are the PDFs not made lighter, by the run that was told so
	settled map[string][]string
	// found are the PDFs of edit_pdf that were there before, changed since or not
	found map[string]bool
	ours  map[string]bool // those the host says were made here (Ours)
	// locks hold a file during one write.
	locks map[string]*fileLock
}

func (w *workspace) Dirs() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.dirs...)
}

// first is where relative paths and searches start: the start set, else
// the first grant.
func (w *workspace) first() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.start != "" {
		return w.start
	}
	return w.dirs[0]
}

func (w *workspace) Start() string { return w.first() }

func (w *workspace) SetStart(dir string) error {
	if !w.movable {
		return errors.New(ErrConfig, "the start does not move: Config.Movable")
	}
	real, err := resolveDir(dir)
	if err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, ok := w.grantLocked(real); !ok || w.readOnlyAt(real) || w.policy.excluded(real) {
		return errors.New(ErrConfig, "the start is not in a directory written to: "+dir)
	}
	w.start = real
	return nil
}

// dirList describes the grants in tool descriptions.
func (w *workspace) dirList() string {
	dirs := w.Dirs()
	// The first is the working directory: said so, a model that is not
	// told searches the home first (measured 21/11: a minute lost).
	list := dirs[0] + " (the working directory: relative paths and searches start here)"
	if w.movable {
		// it moves with the host's work: no folder named, a file of the
		// work is named alone (14/12, Antonio: the agent told the person
		// of its folders)
		list = "your current work (relative paths and searches start there: name its files alone, such as index.html)"
	}
	if len(dirs) > 1 {
		list += ", " + strings.Join(dirs[1:], ", ")
	}
	if w.ask != nil {
		list += " (for any other directory use its absolute path: the user will be asked)"
	}
	return list
}

// display is how a real path is shown to the model: relative to the first
// grant when inside it, absolute otherwise, so it can be passed back as is.
func (w *workspace) display(real string) string {
	first := w.first()
	if w.keptAt(real) {
		return quoteName(real) // whole: the start moves, and it stays (audit 30/12)
	}
	if real == first {
		return "."
	}
	if rel, err := filepath.Rel(first, real); err == nil && filepath.IsLocal(rel) {
		return quoteName(filepath.ToSlash(rel))
	}
	return quoteName(real)
}

// grantOf returns the granted directory holding the real path p.
func (w *workspace) grantOf(p string) (string, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.grantLocked(p)
}

func (w *workspace) grantLocked(p string) (string, bool) {
	for _, d := range w.dirs {
		if rel, err := filepath.Rel(d, p); err == nil && (rel == "." || filepath.IsLocal(rel)) {
			return d, true
		}
	}
	if w.alone[p] || w.named[p] {
		return filepath.Dir(p), true
	}
	return "", false
}

// resolve turns a path from a tool call into an absolute candidate inside
// a grant, asking for a new grant when needed. The candidate is only a
// starting point: open checks where the opened file really is.
func (w *workspace) resolve(ctx context.Context, p string) (string, error) {
	if p == "" || strings.ContainsRune(p, 0) {
		return "", agent.ToolError(ErrInput, "Give a file or directory path.")
	}
	abs := filepath.Clean(p)
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(w.first(), abs)
	}
	// where it leads, a new file's too: the part there with its links
	// followed (macOS's /var, a Windows short name), the rest as written
	abs = pathsec.Real(abs)
	if w.policy.excluded(abs) {
		return "", excludedError()
	}
	if err := w.isClosed(abs); err != nil {
		return "", err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, ok := w.grantLocked(abs); ok {
		return abs, nil
	}
	return abs, w.request(ctx, abs)
}

// isClosed is Config.Closed's answer for abs.
func (w *workspace) isClosed(abs string) error {
	if w.closed == nil {
		return nil
	}
	return w.closed(abs)
}

// allowed grants the file p alone when the host says so
// (Config.AllowFile). Called with mu held.
func (w *workspace) allowed(ctx context.Context, p string) bool {
	if w.allowFile == nil || w.policy.excluded(p) {
		return false
	}
	if info, err := os.Lstat(p); err != nil || !info.Mode().IsRegular() || !w.allowFile(ctx, p) {
		return false
	}
	if w.named == nil {
		w.named = map[string]bool{}
	}
	w.named[p] = true
	return true
}

// request asks the host to grant the directory holding p (p itself if it
// is a directory). Called with mu held.
func (w *workspace) request(ctx context.Context, p string) error {
	if w.allowed(ctx, p) {
		return nil
	}
	dir, err := nearestDir(p)
	if w.ask == nil || err != nil || w.policy.excluded(dir) {
		return w.outsideLocked()
	}
	if w.tooBroad(dir) {
		// A path that does not exist climbs to the root: one yes would
		// grant the whole disk (found live 21/11: a notes path, /project/...,
		// asked for /). Such a grant is never offered.
		return agent.ToolError(ErrOutside, "No such file or directory: "+quoteName(p)+". If it is a path of another tool (such as the notes), use that tool.")
	}
	ok, err := w.ask(ctx, dir)
	if err != nil {
		return errors.Wrap(err, ErrIO, "asking for access failed")
	}
	if !ok {
		return agent.ToolError(ErrOutside, "The user did not allow access to "+quoteName(dir)+".")
	}
	w.dirs = append(w.dirs, dir)
	return nil
}

// tooBroad: granting dir would grant the home or a granted directory
// with all around it: the root, the home, a directory above them.
func (w *workspace) tooBroad(dir string) bool {
	if filepath.Dir(dir) == dir {
		return true
	}
	if home, err := os.UserHomeDir(); err == nil {
		if real, err := filepath.EvalSymlinks(home); err == nil && contains(dir, real) {
			return true
		}
	}
	for _, d := range w.dirs {
		if contains(dir, d) {
			return true
		}
	}
	return false
}

// contains: inner is outer or inside it.
func contains(outer, inner string) bool {
	rel, err := filepath.Rel(outer, inner)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// nearestDir is p if it is a directory, else its closest existing parent,
// with symlinks resolved so the grant is the real location.
func nearestDir(p string) (string, error) {
	for {
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			return filepath.EvalSymlinks(p)
		}
		parent := filepath.Dir(p)
		if parent == p {
			return "", os.ErrNotExist
		}
		p = parent
	}
}

func (w *workspace) outside() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.outsideLocked()
}

func (w *workspace) outsideLocked() error {
	if w.movable {
		// no folder of the work told (audit 14/12)
		return agent.ToolError(ErrOutside, "That path is outside what you can reach. Relative paths start in your current work.")
	}
	return agent.ToolError(ErrOutside, "That path is outside the directories you can access: "+strings.Join(w.dirs, ", ")+
		". Relative paths are resolved against "+w.dirs[0]+".")
}

func excludedError() error {
	return agent.ToolError(ErrExcluded, "That path is excluded by policy (it may hold secrets).")
}

// ReadTools implements Workspace.
func (w *workspace) ReadTools() []agent.Tool {
	return []agent.Tool{w.readTool(), w.documentTool(), w.listTool(), w.globTool(), w.grepTool()}
}
