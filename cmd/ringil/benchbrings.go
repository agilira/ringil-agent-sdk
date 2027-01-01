// benchbrings.go: what commands made on the bench, put in the user's folder
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"context"
	"encoding/hex"
	stderrors "errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/workbook"
	"github.com/agilira/ringil-agent-sdk/dirs"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/sheet"
)

// maxBrought bounds the files one command gives back.
const maxBrought = 20000

// bringer puts back what one command made.
type bringer struct {
	*giver
	before map[string]fileStamp
	books  map[string]workbook.Then
	opened bool   // what is made may come out of an archive: code too is the user's
	line   string // the command
	python bool   // it is code of Python's
	kept   bool   // something it made is not for the user
	halted bool   // it was stopped before its end
	// open are the files a session of Python has not ended yet, closed those it
	// had not and now has.
	open, closed map[string]bool
}

func (g *giver) before(line string, opened bool) *bringer {
	r := &bringer{giver: g, before: g.b.there(opened), opened: opened, line: line}
	r.books = workbook.In(r.sheets(r.before))
	return r
}

// sheets are the workbooks among files of the bench, as books.go takes them.
func (r *bringer) sheets(files map[string]fileStamp) map[string]int64 {
	out := map[string]int64{}
	for rel, s := range files {
		if sheet.Is(rel) {
			out[filepath.Join(r.b.dir, rel)] = s.size
		}
	}
	return out
}

// stoppedSaid is how bash says a command was stopped, or killed, and not what
// one of its own may print.
var stoppedSaid = regexp.MustCompile(`^(?:Stopped after \S+ \(timeout\)|Exit status 137)\.(?:\n|$)`)

// after deals with what the command made, once it answered.
func (r *bringer) after(ctx context.Context) string {
	if r.halted {
		return r.stopped()
	}
	return r.bringBack(ctx)
}

// bringBack puts in the user's folder what the command made or changed; code
// stays. It answers what the model is to know.
func (r *bringer) bringBack(ctx context.Context) string {
	said := workbook.Calculated(ctx, workbook.Written(r.books, r.sheets(r.b.there(false))), r.books) // before they are the user's
	fresh, kept := r.fresh()
	if len(fresh) > maxBrought {
		return said + "\n\nNothing was put in the user's folder: the command made " + strconv.Itoa(len(fresh)) + " files, too many at once. Make fewer, a folder at a time."
	}
	var names, not []string
	for _, rel := range fresh {
		switch name, err := r.bring(ctx, rel); {
		case err != nil:
			not = append(not, filepath.Base(rel)+": "+toldOf(err)) // the others go on
		case name == "": // as the user's was
		case name != rel:
			names = append(names, name+" (commands go on finding it as "+rel+")")
		default:
			names = append(names, name)
		}
	}
	if len(names) > 0 {
		said += "\n\nPut in the user's folder: " + listedSome(names) + "."
	} else if kept > 0 {
		said += "\n\nCode stays here, and is not in the user's folder: if they asked for it, write it with write_file."
	}
	if r.kept = len(not) > 0; r.kept {
		said += "\n\nNot put in the user's folder. " + listedSome(not)
	}
	return said + r.stillOpen() + r.takenAway(ctx)
}

func (r *bringer) stillOpen() string {
	if len(r.open) == 0 {
		return ""
	}
	return "\n\nNot put in the user's folder yet: " + listedSome(slices.Sorted(maps.Keys(r.open))) + ". The code holds it open, and it is whole only once closed: close it, or write it in a with block."
}

// fresh are the files made or changed, and how many of them are code, left
// where they are.
func (r *bringer) fresh() (fresh []string, kept int) {
	for rel, now := range r.b.there(r.opened) {
		switch {
		case r.before[rel] == now && !r.closed[rel], r.open[rel], inWork(rel) && !exists(filepath.Join(r.start, workDir)):
		case !r.opened && r.isScrap(rel):
		case !r.opened && meansKinds[strings.ToLower(filepath.Ext(rel))]:
			kept++
		default:
			fresh = append(fresh, rel)
		}
	}
	slices.Sort(fresh)
	return fresh, kept
}

// workDir is the folder on the bench for what is not a result.
const workDir = "tmp"

// scraps are files programs keep for themselves.
var scraps = setOf("package.json package-lock.json pnpm-lock.yaml yarn.lock tsconfig.json requirements.txt thumbs.db desktop.ini")

// inWork: rel is in workDir.
func inWork(rel string) bool {
	return strings.HasPrefix(filepath.ToSlash(rel), workDir+"/")
}

// isScrap: rel is no result: a program's own, or a piece of an Office file or a
// book taken apart.
func (r *bringer) isScrap(rel string) bool {
	if scraps[strings.ToLower(filepath.Base(rel))] {
		return true
	}
	for dir := filepath.Dir(rel); dir != "."; dir = filepath.Dir(dir) {
		at := filepath.Join(r.b.dir, dir)
		if exists(filepath.Join(at, "[Content_Types].xml")) || exists(filepath.Join(at, "META-INF", "container.xml")) {
			return true
		}
	}
	return false
}

// stopped takes away what a command stopped halfway made: it is no result.
func (r *bringer) stopped() string {
	now := r.b.there(r.opened)
	for rel, is := range now {
		if r.before[rel] != is {
			_ = r.b.root.Remove(rel)
			delete(r.b.given, rel) // copied anew
		}
	}
	for rel := range r.before {
		if _, still := now[rel]; !still {
			delete(r.b.given, rel)
		}
	}
	return "\n\nNothing was put in the user's folder: the command was stopped before its end. Give it the timeout it needs, or less to do."
}

// takenAway deals with what commands took away, or gave another name: what they
// made themselves goes from the user's folder too, the user's own stays.
func (r *bringer) takenAway(ctx context.Context) string {
	var still []string
	for rel := range r.before {
		if exists(filepath.Join(r.b.dir, rel)) {
			continue
		}
		r.b.gone[rel] = true
		if real := r.b.at[rel]; real != "" {
			// what was not put there may be this one under its new name
			if r.kept || !r.c.ws.TakeBack(ctx, real) {
				still = append(still, r.nameOf(real))
			}
			r.b.gone[r.nameOf(real)] = true
			delete(r.b.at, rel)
		} else if l := r.b.given[rel]; l != nil {
			still = append(still, r.nameOf(l.from))
		}
		delete(r.b.given, rel)
	}
	if len(still) == 0 {
		return ""
	}
	slices.Sort(still)
	return "\n\nStill in the user's folder, from before: " + listedSome(still) + ". " + organizeTool + " renames, moves, and puts in the trash what is not wanted."
}

func (r *bringer) nameOf(real string) string {
	if name, err := filepath.Rel(r.start, real); err == nil {
		return name
	}
	return filepath.Base(real)
}

func toldOf(err error) string {
	var e *errors.Error
	if stderrors.As(err, &e) && e.UserMessage() != "" {
		return strings.TrimSuffix(e.UserMessage(), ".")
	}
	return "it could not be used"
}

// listedSome are names, the first of many.
func listedSome(names []string) string {
	const most = 20
	if len(names) <= most {
		return strings.Join(names, ", ")
	}
	return strings.Join(names[:most], ", ") + " and " + strconv.Itoa(len(names)-most) + " more"
}

// bring puts the file rel of the bench in the user's folder, over the one
// commands made before if that was not touched since, and says its name there;
// "" for one that is as the user's.
func (r *bringer) bring(ctx context.Context, rel string) (string, error) {
	b := r.b
	if err := r.unfit(rel); err != nil {
		return "", err
	}
	to := r.placeOf(rel)
	if b.at[rel] == "" && sameBenchFile(b.root, rel, to) {
		if l := b.given[rel]; l != nil {
			l.is = rootStampAt(b.root, rel)
		}
		return "", nil
	}
	r.makeRoom(ctx, rel, to)
	f, err := b.root.Open(rel)
	if err != nil {
		return "", errors.Wrap(err, ErrTerminal, "it is no longer there")
	}
	defer func() { _ = f.Close() }()
	real, info, err := r.c.ws.Bring(ctx, r.theirPaths(f), to, b.same(rel))
	if err != nil {
		return "", err
	}
	r.c.madeHere(real)
	delete(b.given, rel)
	b.at[rel], b.made[real] = real, info
	b.over[rel] = stampAt(filepath.Join(r.start, rel))
	return r.nameOf(real), nil
}

func rootStampAt(root *os.Root, rel string) fileStamp {
	info, err := root.Lstat(rel)
	if err != nil {
		return fileStamp{}
	}
	return leftAs(info)
}

// sameBenchFile: the file rel of root holds the same as to. A link is none.
func sameBenchFile(root *os.Root, rel, to string) bool {
	if size, ok := sizeIn(root, rel); !ok || !exists(to) || size != stampAt(to).size {
		return false
	}
	sum := sumIn(root, rel)
	return sum != "" && sum == fileSum(to)
}

// sizeIn is how long the file rel of root is, if it is one and no link.
func sizeIn(root *os.Root, rel string) (int64, bool) {
	info, err := root.Lstat(rel)
	if err != nil || !info.Mode().IsRegular() {
		return 0, false
	}
	return info.Size(), true
}

// mayBeEmpty are the kinds of files that with nothing in them are whole.
var mayBeEmpty = map[fileKind]bool{"": true, kindText: true, kindData: true, kindPage: true}

// unfit is why the file rel on the bench is not for the user, if so.
func (r *bringer) unfit(rel string) error {
	size, ok := sizeIn(r.b.root, rel)
	if !ok {
		return agent.ToolError(ErrTerminal, "it is no longer a regular file.")
	}
	kind := kindOfRoot(r.b.root, rel)
	switch {
	case r.lacks && kind == kindArchive && mentionsToken(r.line, filepath.Base(rel)):
		return agent.ToolError(ErrTerminal, "an archive made here lacks the files commands are not given. "+organizeTool+" makes a zip of all.")
	case r.ownBook(rel, size) && kind == kindBook:
		return agent.ToolError(ErrTerminal, "a workbook is made with "+writeSheetTool+", that gives it its look and works its formulas out. Write its rows with to_csv('"+workDir+"/rows.csv', index=False), then call "+writeSheetTool+" with that path in rows_from, a formula in each column that comes from others, the totals, and the charts.")
	case size == 0 && !mayBeEmpty[kind]:
		return agent.ToolError(ErrTerminal, "it is empty: what was to be in it was not written, or it was not closed.")
	}
	return nil
}

// ownBook: rel is a new file of Python's that, if it is a workbook, our own
// library makes better: a table written from nothing. One that comes from
// another, or has pictures, it could not make again.
func (r *bringer) ownBook(rel string, size int64) bool {
	return r.python && r.b.given[rel] == nil && r.b.at[rel] == "" && size > 0 && plainTableRoot(r.b.root, rel, r.b.born)
}

// same says whether the file of the user's at real is the one rel is of: what
// commands made of it, or a copy of it as it still is.
func (b *bench) same(rel string) func(real string) bool {
	return func(real string) bool {
		l := b.given[rel]
		return b.at[rel] == real || l != nil && l.from == real && l.was == stampAt(real)
	}
}

// makeRoom puts in the trash what Ringil made for an earlier request, that rel is
// a new version of: one file stays in the folder, and none is lost.
func (r *bringer) makeRoom(ctx context.Context, rel, to string) {
	l := r.b.given[rel]
	if l == nil || l.from != to || l.was != stampAt(to) || r.c.trash == nil || r.c.ws.MadeHere(ctx, to) || !r.c.madeBefore(ctx, to) {
		return
	}
	if err := r.c.trash(to); err != nil && r.c.log != nil {
		r.c.log.Warn("the version before stays in the folder", "error", err.Error())
	}
}

// madeBefore: the file at real is an artifact the agent made, as it left it.
func (c *cli) madeBefore(ctx context.Context, real string) bool {
	store, err := c.artifacts()
	if err != nil {
		return false
	}
	all, err := store.List(ctx, "")
	return err == nil && slices.ContainsFunc(all, func(a artifact.Artifact) bool {
		return a.Path == real && (a.By == "agent" || a.By == "worker") && a.Size == stampAt(real).size && a.SHA256 == hex.EncodeToString([]byte(fileSum(real)))
	})
}

// placeOf is where in the user's folder the file rel of the bench goes.
func (r *bringer) placeOf(rel string) string {
	if at := r.b.at[rel]; at != "" {
		return at
	}
	to := filepath.Join(r.start, rel)
	if slices.ContainsFunc(r.c.sentFolders(), func(d string) bool { return dirs.Within(to, pathsec.Real(d)) }) {
		return filepath.Join(r.start, filepath.Base(rel)) // what the user sent stays as it came
	}
	return to
}

// maxPaths is the largest file whose paths are looked at.
const maxPaths = 8 << 20

// theirPaths is what f holds, a list or a page that names files of the bench
// naming the user's.
func (r *bringer) theirPaths(f *os.File) io.Reader {
	info, err := f.Stat()
	if err != nil || info.Size() > maxPaths {
		return f
	}
	data, err := io.ReadAll(f)
	if err == nil && bytes.Contains(data, []byte(r.b.dir)) && !bytes.ContainsRune(data, 0) {
		data = []byte(replacePath(string(data), r.b.dir, r.start))
	}
	if err != nil {
		_, _ = f.Seek(0, io.SeekStart)
		return f
	}
	return bytes.NewReader(data)
}

// meansKinds are the endings of what a command is done with, and is no result.
var meansKinds = setOf(".py .js .mjs .cjs .sh .bash .ps1 .bat .rb .pl .php .go .rs .c .cpp .java .r .lua .sql .awk .sed .log .pyc .lock .pid .whl")
