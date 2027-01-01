// benchgives.go: which files commands are given on the bench
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"cmp"
	"context"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/agilira/ringil-agent-sdk/dirs"
	"github.com/agilira/ringil-agent-sdk/pathsec"
)

// Commands are given all the files of the folder that are of the job, not only
// those they name: code finds files in a hundred ways, and a sum done on the
// files that were guessed came out wrong with no word (audit 31/12). Past
// these, only what is named, and it is said.
const (
	maxLent      = 3000    // the files given unnamed
	maxLentBytes = 2 << 30 // their bytes
	maxWalked    = 50000   // the entries of the folder looked at
	maxByName    = 10000   // the files a folder or a pattern named gives
)

// namedIn finds in a command what may be a file's name: between quotes, or a
// word, its spaces escaped, that may start with a disk of Windows.
var namedIn = regexp.MustCompile("\"([^\"\n]+)\"|'([^'\n]+)'|((?:\\b[A-Za-z]:[\\\\/])?(?:\\\\ |[^\\s\"'`()<>|&;,=:${}])+)")

// mayBeNames are the names in text, each once: in what is between quotes too,
// a script or a filter.
func mayBeNames(text string) []string {
	var out []string
	for _, m := range namedIn.FindAllStringSubmatch(strings.ReplaceAll(text, `\"`, "'"), -1) {
		out = append(out, m[1], m[2], strings.ReplaceAll(m[3], `\ `, " "))
		if q := m[1] + m[2]; strings.ContainsAny(q, " ('\"") {
			out = append(out, mayBeNames(q)...)
		}
	}
	slices.Sort(out)
	return slices.DeleteFunc(slices.Compact(out), func(n string) bool { return strings.Trim(n, "./~\\") == "" })
}

// giver gives a bench the files for one command.
type giver struct {
	b     *bench
	c     *cli
	o     *openTo
	start string   // the folder commands start in, as it really is
	left  []string // the files of the job past the most given
	more  bool     // the folder was not looked at whole
	notes []string // what is not given, and why
	lacks bool     // commands name what they are not given
}

func newGiver(b *bench, c *cli, o *openTo) *giver {
	jobs := len(o.jobs)
	if o.asked {
		jobs++
	}
	if b.jobs != jobs {
		b.jobs, b.others = jobs, map[string]fileStamp{}
	}
	return &giver{b: b, c: c, o: o, start: pathsec.Real(c.terminalStart())}
}

func (g *giver) note(said string) {
	if !slices.Contains(g.notes, said) {
		g.notes = append(g.notes, said)
	}
}

// fill gives the files the terminal was opened on, those of the folder, and
// those command names, or the code it runs. It fails only if it is stopped.
func (g *giver) fill(ctx context.Context, command string) error {
	g.changed(ctx)
	for _, p := range slices.Sorted(maps.Keys(g.o.files)) {
		g.named(ctx, p)
	}
	for _, p := range slices.Sorted(maps.Keys(g.o.tried)) {
		g.give(ctx, p)
	}
	if len(g.o.jobs) > 0 || g.o.asked {
		g.folder(ctx)
	}
	names := g.namesIn(command)
	g.names(ctx, names)
	for _, n := range names {
		if text, ok := g.b.codeAt(g.rel(g.path(n))); ok {
			g.names(ctx, g.namesIn(text))
		}
	}
	return ctx.Err()
}

// changed takes up what the user, or a tool of ours, did since: a file that
// commands made and was changed is from then on the user's, and one that is no
// more in their folder is no more here. Each file of theirs is here once, or a
// sum of all would count it twice (audit 31/12).
func (g *giver) changed(ctx context.Context) {
	b := g.b
	for rel, real := range b.at {
		own := filepath.Join(g.start, rel)
		newer := real != own && b.over[rel] != stampAt(own) // the user's own of that name: each goes by its own
		if !newer && b.asMade(rel, real) {
			continue
		}
		ours := !newer && g.c.ws.MadeHere(ctx, real) // a tool of ours worked on it
		delete(b.at, rel)
		delete(b.made, real)
		_ = b.root.Remove(rel)
		if !newer {
			b.again(ctx, rel, real, ours)
		}
	}
	b.forgetGone()
}

// asMade: rel is there, and its file in the user's folder is as it was put there.
func (b *bench) asMade(rel, real string) bool {
	return b.made[real] != nil && stampAt(real) == leftAs(b.made[real]) && b.own(rel)
}

// again copies the file at real anew as rel: commands', if ours, or the user's.
func (b *bench) again(ctx context.Context, rel, real string, ours bool) {
	was := stampAt(real)
	switch {
	case !exists(real) || b.copyIn(ctx, real, rel) != nil:
	case ours:
		b.at[rel], b.made[real] = real, onDisk(real)
	default:
		b.given[rel] = &lent{from: real, was: was, is: stampAt(filepath.Join(b.dir, rel))}
	}
}

// forgetGone takes away what is no more in the user's folder.
func (b *bench) forgetGone() {
	for rel, l := range b.given {
		if !exists(l.from) {
			_ = b.root.Remove(rel)
			delete(b.given, rel)
		}
	}
}

// madeAs is the name on the bench of the user's file at real, that commands
// made; "" for none.
func (b *bench) madeAs(real string) string {
	for rel, at := range b.at {
		if at == real && b.own(rel) {
			return rel
		}
	}
	return ""
}

// namesIn are the names in text, and those of the files in the folder commands
// start in that it says however it is written: names have spaces.
func (g *giver) namesIn(text string) []string {
	names := mayBeNames(text)
	there, _ := os.ReadDir(g.start)
	for _, d := range there {
		if !d.IsDir() && mentionsToken(text, d.Name()) {
			names = append(names, d.Name())
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// path is where in the user's folder name is.
func (g *giver) path(name string) string {
	if !filepath.IsAbs(name) {
		return filepath.Join(g.start, filepath.FromSlash(name))
	}
	return filepath.Clean(name)
}

// rel is where on the bench the user's file at path goes: where it is in the
// folder commands start in; by its name from elsewhere, or by another where
// the folder has one of that name.
func (g *giver) rel(path string) string {
	if rel, err := filepath.Rel(g.start, pathsec.Real(path)); err == nil && filepath.IsLocal(rel) {
		return rel
	}
	rel, real := filepath.Base(path), pathsec.Real(path)
	for exists(filepath.Join(g.start, rel)) || g.b.given[rel] != nil && g.b.given[rel].from != real {
		rel = "other-" + rel
	}
	return rel
}

// names gives what commands name in the folder the agent works in.
func (g *giver) names(ctx context.Context, names []string) {
	work := pathsec.Real(g.c.terminalDirs[0])
	for _, n := range names {
		p := g.path(n)
		if dirs.Within(pathsec.Real(p), work) {
			g.name(ctx, n, p)
		} else if filepath.IsAbs(n) && !dirs.Within(p, g.b.dir) && isUsersPath(g.c.homeOr(), p) && g.b.lentFrom(pathsec.Real(p)) == "" {
			g.note(p + " is not in the folder you work in: to have it here, name it in files of " + openTerminalTool)
		}
	}
}

// name gives what is at path, that commands call n: a pattern, a file or a
// folder; or makes the folder something is to be made in.
func (g *giver) name(ctx context.Context, n, path string) {
	switch {
	case exists(path):
		g.named(ctx, path)
	case strings.ContainsAny(n, "*?["):
		found, _ := filepath.Glob(path)
		for _, f := range found[:min(len(found), maxByName)] {
			if !isDir(f) {
				g.some(ctx, f)
			}
		}
	case isDir(filepath.Dir(path)):
		_ = g.b.root.MkdirAll(g.rel(filepath.Dir(path)), 0o700)
	}
}

// isUsersPath: path is there, in the home.
func isUsersPath(home, path string) bool {
	return home != "" && dirs.Within(path, home) && path != filepath.Clean(home) && exists(path)
}

// lentFrom is where on the bench the user's file at real is; "" for nowhere.
func (b *bench) lentFrom(real string) string {
	for rel, l := range b.given {
		if l.from == real {
			return rel
		}
	}
	return ""
}

// named gives the file at path, or those of the job in the folder there, and
// says of what is not given.
func (g *giver) named(ctx context.Context, path string) {
	if isDir(path) {
		if pathsec.Real(path) != g.start {
			g.folderNamed(ctx, path)
		}
		return
	}
	rel, name := g.rel(path), filepath.Base(path)
	if as := g.b.madeAs(pathsec.Real(path)); as != "" {
		if as != rel {
			g.note(name + " is here as " + as + ": call it so")
		}
		return
	}
	if kind := kindOfFile(path); !g.mayHave(path, rel, kind) {
		g.lacks = true
		g.note(name + " is not worked on in the terminal. " + kindTools[kind] + otherJob(kind))
		return
	}
	g.give(ctx, path)
	if g.b.given[rel] != nil && rel != name && strings.HasPrefix(filepath.Base(rel), "other-") {
		g.note(path + " is here as " + rel)
	}
}

// mayHave: commands may have the file at path, rel on the bench, of that kind.
func (g *giver) mayHave(path, rel string, kind fileKind) bool {
	return g.o.shows(kind) || g.o.tried[pathsec.Real(path)] || g.b.own(rel)
}

// otherJob says which job is for a kind of file no tool changes.
func otherJob(kind fileKind) string {
	for _, w := range workTable {
		if w.job != "" && slices.Contains(w.shows, kind) {
			return "; or call " + openTerminalTool + " for the job " + w.job + " too"
		}
	}
	return ""
}

func (g *giver) folderNamed(ctx context.Context, dir string) {
	_ = g.b.root.MkdirAll(g.rel(dir), 0o700)
	given := 0
	g.walk(dir, func(p string) bool {
		if !g.some(ctx, p) {
			g.lacks = true
			return true
		}
		given++
		return given < maxByName && ctx.Err() == nil
	})
}

// folder gives the files of the job in the folder commands start in.
func (g *giver) folder(ctx context.Context) {
	size, here := int64(0), map[string]bool{}
	for _, l := range g.b.given {
		size += l.is.size
		here[l.from] = true
	}
	for _, p := range slices.Sorted(maps.Keys(here)) { // those changed since
		g.give(ctx, p)
	}
	for _, real := range g.b.at {
		here[real] = true
	}
	files := len(here)
	g.walk(g.start, func(p string) bool {
		now := stampAt(p)
		if here[p] || g.b.taken(g.rel(p)) || !g.shown(p, now) {
			return ctx.Err() == nil
		}
		if files++; files > maxLent || size+now.size > maxLentBytes {
			g.left = append(g.left, p)
			return ctx.Err() == nil
		}
		size += now.size
		told := len(g.notes)
		g.give(ctx, p)
		g.notes = g.notes[:told] // no one named it: another chat's, one with keys
		return ctx.Err() == nil
	})
}

// taken: rel is a file commands took away, or one they made in its place.
func (b *bench) taken(rel string) bool { return b.gone[rel] || b.given[rel] != nil || b.own(rel) }

// shown: the file at path, as it is now, is of the job; looked at once.
func (g *giver) shown(path string, now fileStamp) bool {
	if g.b.others[path] == now {
		return false
	}
	if g.o.shows(kindOfFile(path)) {
		return true
	}
	g.b.others[path] = now
	return false
}

// walk calls fn on the files in dir, not the hidden ones nor what tools
// install, until it says false.
func (g *giver) walk(dir string, fn func(path string) bool) {
	seen := 0
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if seen++; seen > maxWalked {
			g.more = true
			return fs.SkipAll
		}
		if err != nil || p != dir && (strings.HasPrefix(d.Name(), ".") || unlistedDirs[d.Name()] || g.ofPrograms(p)) {
			return skipEntry(d)
		}
		if d.Type().IsRegular() && !fn(p) {
			return fs.SkipAll
		}
		return nil
	})
}

// ofPrograms: the folder at path is the one where macOS or Windows programs
// keep what is theirs, in the home.
func (g *giver) ofPrograms(path string) bool {
	name := filepath.Base(path)
	return (name == "Library" || name == "AppData") && filepath.Dir(path) == pathsec.Real(g.c.homeOr())
}

// some gives the file at path if it is of the job; false where it is not.
func (g *giver) some(ctx context.Context, path string) bool {
	if g.b.own(g.rel(path)) {
		return true
	}
	if !g.o.shows(kindOfFile(path)) {
		return false
	}
	g.give(ctx, path)
	return true
}

// give copies the user's file at path on the bench; one that is there is
// copied anew if the user's is no longer what it was. The file tools' rules
// say whether it may be read.
func (g *giver) give(ctx context.Context, path string) {
	info, err := g.c.ws.Stat(ctx, path)
	name := filepath.Base(path)
	if err != nil {
		g.note(name + ": " + toldOf(err))
		return
	}
	if hiddenAt(info.Path, pathsec.Real(g.c.terminalDirs[0])) {
		g.note(name + " is what a program keeps for itself, and is not worked on")
		return
	}
	b, rel := g.b, cmp.Or(g.b.lentFrom(info.Path), g.rel(info.Path))
	if b.has(rel, info.Path) {
		return
	}
	if b.held+info.Size > maxHeld {
		g.note(name + " is not given: these files are too large to work on together")
		return
	}
	was := stampAt(info.Path) // before: it may be saved meanwhile
	if err := b.copyIn(ctx, info.Path, rel); err != nil {
		g.note(name + " could not be copied")
		return
	}
	b.held += info.Size
	at := filepath.Join(b.dir, rel)
	if text, ok := b.codeAt(rel); ok { // it names the files here, not those in the user's folder
		if here := g.here(text); here != text {
			_ = b.root.WriteFile(rel, []byte(here), 0o600)
		}
	}
	delete(b.gone, rel)
	b.given[rel] = &lent{from: info.Path, was: was, is: stampAt(at)}
}

// toolsHere says of the first files in the folder which tool works on each: a
// model whose commands found nothing went on looking for them (31/12).
func (g *giver) toolsHere() []string {
	var out []string
	there, _ := os.ReadDir(g.start)
	for _, d := range there {
		if how := kindTools[kindOfFile(filepath.Join(g.start, d.Name()))]; how != "" && !d.IsDir() && !strings.HasPrefix(d.Name(), ".") {
			out = append(out, d.Name()+" is in the folder, and is not for the terminal: "+how)
		}
		if len(out) == 5 {
			break
		}
	}
	return out
}

// has: the user's file from is lent as rel, there still, and is not to be
// copied anew; or another took its place, that commands made, or made of it.
func (b *bench) has(rel, from string) bool {
	if b.own(rel) || b.madeAs(from) != "" {
		return true
	}
	was, at := b.given[rel], filepath.Join(b.dir, rel)
	return was != nil && exists(at) && (was.from != from || was.was == stampAt(from) || was.is != stampAt(at))
}

// own: rel is what commands made, there still.
func (b *bench) own(rel string) bool {
	return b.at[rel] != "" && exists(filepath.Join(b.dir, rel))
}

// hiddenAt: path, outside work, is in a hidden folder, or is hidden.
func hiddenAt(path, work string) bool {
	if dirs.Within(path, work) {
		return false
	}
	return slices.ContainsFunc(strings.Split(filepath.ToSlash(path), "/"), func(s string) bool { return strings.HasPrefix(s, ".") })
}

// here is text with the user's folder, and the files given from elsewhere,
// told as they are on the bench.
func (g *giver) here(text string) string {
	for _, rel := range slices.Sorted(maps.Keys(g.b.given)) {
		if from := g.b.given[rel].from; !dirs.Within(from, g.start) {
			text = g.moved(text, from, filepath.Join(g.b.dir, rel))
		}
	}
	return g.moved(g.moved(text, g.c.terminalStart(), g.b.dir), g.start, g.b.dir)
}

// theirs is text with the bench told as the user's folder.
func (g *giver) theirs(text string) string {
	text = replacePath(text, g.b.dir, g.start)
	if runtime.GOOS == "windows" { // as Python writes it, and writes again what it wrote
		from, to := g.b.dir, g.start
		for range 2 {
			from, to = strings.ReplaceAll(from, `\`, `\\`), strings.ReplaceAll(to, `\`, `\\`)
			text = replacePath(text, from, to)
		}
	}
	return text
}

// moved is text with to in place of from, however it is written.
func (g *giver) moved(text, from, to string) string {
	if in, err := filepath.Rel(g.c.homeOr(), from); err == nil && filepath.IsLocal(in) && in != "." {
		text = replacePath(text, "~/"+filepath.ToSlash(in), filepath.ToSlash(to))
	}
	text = replacePath(text, from, to)
	if runtime.GOOS == "windows" {
		text = replacePath(text, filepath.ToSlash(from), filepath.ToSlash(to))
		text = replacePath(text, strings.ReplaceAll(from, `\`, `\\`), strings.ReplaceAll(to, `\`, `\\`))
	}
	return text
}

// replacePath puts to in place of the path from in text, where it ends there
// or goes on into it.
func replacePath(text, from, to string) string {
	if from == "" || from == to {
		return text
	}
	var out strings.Builder
	for {
		i := strings.Index(text, from)
		if i < 0 {
			out.WriteString(text)
			return out.String()
		}
		end := i + len(from)
		out.WriteString(text[:i])
		if end < len(text) && isTokenRune(rune(text[end])) {
			out.WriteString(from)
		} else {
			out.WriteString(to)
		}
		text = text[end:]
	}
}

// leftOut says of the files past the most given, but those named since.
func (g *giver) leftOut() []string {
	here := map[string]bool{}
	for _, l := range g.b.given {
		here[l.from] = true
	}
	if !g.more && !slices.ContainsFunc(g.left, func(p string) bool { return !here[p] }) {
		return nil
	}
	return []string{"This folder has more files than are here, they are too many: what the command says is not of all. Name the others, or the folders they are in"}
}

// asideTold is what the model knows of the bench when the user asked for a program.
const asideTold = "Commands work on copies: a result they make is put in the user's folder by itself. What is not the result (scripts, trials, pages drawn to check) make with commands in the folder " + workDir + ", that stays here; view_media sees it there. Write a script with write_file only if the user asked for the script itself"

// said is what the model is to know of what was not given, each thing once:
// told again at every command it is a distraction.
func (g *giver) said() string {
	notes := slices.Concat(g.notes, g.leftOut())
	if g.o.aside && len(g.o.jobs) == 0 {
		notes = append(notes, asideTold)
	}
	if len(g.b.given)+len(g.b.at) == 0 {
		notes = append(append(notes, "The command had no file of the user's: there is none of this job in the folder. One that is elsewhere is to be named in files of "+openTerminalTool), g.toolsHere()...)
	}
	notes = slices.DeleteFunc(notes, func(n string) bool { return g.b.told[n] })
	if len(notes) == 0 {
		return ""
	}
	for _, n := range notes {
		g.b.told[n] = true
	}
	return "\n\n" + strings.Join(notes[:min(len(notes), 10)], ".\n") + "."
}
