// appplaces.go: the places a chat works in, found by their folder or name
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"cmp"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/dirs"
	"github.com/agilira/ringil-agent-sdk/project"
)

// placeSep is between a workspace's folder and the one it belongs to, in
// its name: "argus / site".
const placeSep = " / "

// placeAt is what a folder is among the places: exactly one of a place
// known (place, and start, the folder in it), projects it holds, or a
// folder with no place yet.
type placeAt struct {
	dir   string
	place *project.Project
	// start is dir in the project's folder, "" that folder itself. A
	// folder in a workspace is a place of its own: argus/site is the
	// site, not argus's source (23/12, Antonio).
	start string
	holds []project.Project
	// all are the places there are.
	all []project.Project
}

// placeAt finds what dir, a folder checkPlace took, is: known by where it
// really is on the disk, never by how it is written.
func (c *cli) placeAt(s *project.Store, dir string) (placeAt, error) {
	all, err := s.List()
	if err != nil {
		return placeAt{}, err
	}
	at := placeAt{dir: dir, all: all}
	real := absReal(dir)
	if noPlace(real) {
		return at, errors.New(project.ErrInput, "a folder of the system's, or a repository's own records, is no place to work in: "+strconv.Quote(dir))
	}
	if i := workspaceAt(all, real); i >= 0 { // known, whatever it holds
		at.place = &all[i]
		return at, nil
	}
	at.inProject(real)
	if at.place != nil || len(at.holds) > 0 {
		return at, nil
	}
	// a folder of the person's own: never Ringil's chats' folder, one in
	// it (a work) or one holding it (audit 14/12: every work there became
	// the workspace's)
	if chats, err := c.chatsFolder(); err == nil && foldersOverlap(dir, chats) {
		return at, errors.New(project.ErrInput, "a workspace is a folder of your own, not Ringil's: "+strconv.Quote(dir))
	}
	return at, nil
}

// noPlace: real is the system's or its programs', holds them, or is
// in a repository's .git. Other places out of the home (a disk, /opt,
// /srv) are the person's to choose.
func noPlace(real string) bool {
	if slices.Contains(strings.Split(filepath.ToSlash(real), "/"), ".git") {
		return true
	}
	own := []string{"/etc", "/usr", "/bin", "/sbin", "/lib", "/lib64", "/boot", "/dev", "/proc", "/sys", "/root", "/var/lib", "/var/log",
		"/private/var/lib", "/private/var/log", "/System", "/Library", "/Applications", "/private/etc"}
	if runtime.GOOS == "windows" {
		own = nil
		for _, v := range []string{"SystemRoot", "ProgramFiles", "ProgramFiles(x86)", "ProgramData"} {
			if dir := os.Getenv(v); dir != "" {
				own = append(own, dir)
			}
		}
	}
	return slices.ContainsFunc(own, func(dir string) bool {
		r := absReal(dir)
		return dirs.Within(real, dir) || dirs.Within(dir, real) || dirs.Within(real, r) || dirs.Within(r, real)
	})
}

// workspaceAt is the index of the workspace of the folder real, -1 for
// none's.
func workspaceAt(all []project.Project, real string) int {
	return slices.IndexFunc(all, func(p project.Project) bool {
		return p.Workspace && dirs.Within(real, absReal(p.Folder)) && dirs.Within(absReal(p.Folder), real)
	})
}

// projects names the project the folder is opened as, when it cannot be
// as itself: one it is in or holds, or its own put away; "" none.
func (at placeAt) projects() string {
	if p := at.place; p != nil && !p.Workspace && (at.start != "" || p.Archived) {
		return p.Name
	}
	if len(at.holds) > 0 {
		return at.holds[0].Name
	}
	return ""
}

// inProject finds the project real is in, the nearest, or those it holds:
// a project keeps the work in its folder, a repository between or not,
// for its wiki and history are there.
func (at *placeAt) inProject(real string) {
	nearest, holds := "", []project.Project(nil)
	for i, p := range at.all {
		folder := absReal(p.Folder)
		switch {
		case p.Workspace || p.Folder == "":
		case dirs.Within(real, folder) && len(folder) > len(nearest):
			at.place, nearest = &at.all[i], folder
		case dirs.Within(folder, real):
			holds = append(holds, p)
		}
	}
	if at.place == nil {
		at.holds = holds
	} else if rel, _ := filepath.Rel(nearest, real); rel != "." {
		at.start = rel // both absolute, one in the other: never an error
	}
}

// chatsFolder is Ringil's own folder for the chats, in a run too.
func (c *cli) chatsFolder() (string, error) {
	if c.chatsDir != nil {
		return c.chatsDir()
	}
	return c.cwd()
}

// opening: a folder's place is looked for and made one at a time, by the
// app and by every chat, else a folder gets two (audit 23/12).
var opening sync.Mutex

// openPlace is the place of at, made if there is none (made): a workspace
// named name, else as its folder. One archived is back.
func (c *cli) openPlace(s *project.Store, at placeAt, name string) (p project.Project, made bool, err error) {
	if at.place == nil {
		if name == "" {
			name = c.placeName(at)
		}
		p, err = s.Create(project.Project{Name: name, Folder: at.dir, Workspace: true})
		return p, err == nil, err
	}
	if !at.place.Archived {
		return *at.place, false, nil
	}
	p, err = s.Update(at.place.ID, func(p *project.Project) error {
		p.Archived = false
		return nil
	})
	return p, false, err
}

// maxPlaceName bounds a workspace's name made here, as a project's is.
const maxPlaceName = 120

// placeName names a new workspace: its folder, after the one it belongs
// to when that says which it is ("argus / site").
func (c *cli) placeName(at placeAt) string {
	base := shortName(filepath.Base(at.dir))
	of := c.placeOf(at)
	if name := of + placeSep + base; of != "" && len(name) <= maxPlaceName {
		return name
	}
	return base
}

// shortName is name in what a place's may be, whole letters.
func shortName(name string) string {
	if len(name) <= maxPlaceName {
		return name
	}
	return strings.ToValidUTF8(name[:maxPlaceName], "")
}

// placeOf names the folder at.dir belongs to: going up from it, the first
// that is a workspace or a repository; with neither, the one right above.
// "" when dir is a repository itself, or the one above is only where the
// person keeps things (Desktop, Documents, a disk).
func (c *cli) placeOf(at placeAt) string {
	real := absReal(at.dir)
	if isRepoRoot(real) {
		return ""
	}
	home, never := c.keepers()
	above := filepath.Dir(real)
	for d := above; !never[d] && filepath.Dir(d) != d; d = filepath.Dir(d) {
		if name := knownName(at.all, d); name != "" {
			return name
		}
		if isRepoRoot(d) {
			return filepath.Base(d)
		}
	}
	// a folder right in the home or in the disk says nothing of what is in
	// it, however it is called ("Scaricati")
	if up := filepath.Dir(above); never[above] || up == home || filepath.Dir(up) == up {
		return ""
	}
	return filepath.Base(above)
}

// keepers are the person's home and the folders that belong to no work:
// it, the Desktop, the Documents.
func (c *cli) keepers() (home string, never map[string]bool) {
	never = map[string]bool{}
	if h, err := c.home(); err == nil && h != "" {
		home = absReal(h)
		never[home], never[filepath.Join(home, "Desktop")] = true, true
	}
	if c.documents != nil {
		if d, err := c.documents(); err == nil {
			never[absReal(d)] = true
		}
	}
	return home, never
}

// knownName is the name of the workspace of the folder real, alone
// ("site", of "argus / site"); "" when it is none's.
func knownName(all []project.Project, real string) string {
	if i := workspaceAt(all, real); i >= 0 {
		return ownName(all[i].Name)
	}
	return ""
}

// ownName is a place's name without the one it belongs to.
func ownName(name string) string {
	if i := strings.LastIndex(name, placeSep); i >= 0 {
		return name[i+len(placeSep):]
	}
	return name
}

// isRepoRoot: dir is a repository's own folder.
func isRepoRoot(dir string) bool { return exists(filepath.Join(dir, ".git")) }

// findPlace is the folder or the place the person called said: a path
// (from the home too, or from the folder worked in), else the name of a
// place known. A name of several is refused with them all, to ask which.
func (c *cli) findPlace(s *project.Store, said string) (placeAt, error) {
	said = c.fromHome(plainPath(said))
	if filepath.IsAbs(said) {
		return c.placeOfFolder(s, said)
	}
	// "docs", in argus, is argus's before any other
	if dir := folderIn(c.cwd, said); c.project != "" && dir != "" {
		return c.placeOfFolder(s, dir)
	}
	all, err := s.List()
	if err != nil {
		return placeAt{}, err
	}
	of := called(all, said)
	if len(of) == 1 {
		// its folder gone, or on a disk not plugged in: the run would work
		// in the chats' one, saying it is there (audit 23/12)
		if of[0].Folder != "" && !c.usableFolder(of[0].Folder) {
			return placeAt{}, errors.New(project.ErrInput, "the folder of "+placeList(of)+" is not there now: moved, deleted, or on a disk that is not connected. Tell the user, and ask where it is.")
		}
		return placeAt{dir: of[0].Folder, place: &of[0], all: all}, nil
	}
	if len(of) > 1 {
		return placeAt{}, errors.New(project.ErrInput, "several are called that: "+placeList(of)+". Ask the user which, by these names; then call again with its ID.")
	}
	return c.findFolder(s, all, said)
}

// plainPath is said with no space around its slashes: a place's name as
// it is shown ("argus / docs") is the path of its folder too. On Windows
// its own slashes are the same ones.
func plainPath(said string) string {
	parts := strings.Split(filepath.ToSlash(said), "/")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return strings.Join(parts, "/")
}

// folderOfKnown is the folder said of a place known, by the place's name
// ("argus/docs", argus being one); "" when there is none, or several.
func folderOfKnown(all []project.Project, said string) string {
	head, rest, ok := strings.Cut(said, "/")
	of := called(all, head)
	if !ok || len(of) != 1 || of[0].Folder == "" {
		return ""
	}
	return folderIn(func() (string, error) { return of[0].Folder, nil }, rest)
}

// findFolder is findPlace's for a folder not known yet: in a place of all
// or in the home as said, else looked for.
func (c *cli) findFolder(s *project.Store, all []project.Project, said string) (placeAt, error) {
	if dir := cmp.Or(folderOfKnown(all, said), folderIn(c.home, said)); dir != "" {
		return c.placeOfFolder(s, dir)
	}
	found, whole := c.lookFor(said)
	switch {
	case len(found) == 1 && whole:
		return c.placeOfFolder(s, found[0])
	case len(found) > 0:
		var names []string
		for _, dir := range found {
			names = append(names, quotedPath(dir))
		}
		return placeAt{}, errors.New(project.ErrInput, "these folders are called that, there may be more: "+strings.Join(names, "; ")+". Ask the user which; then call again with its whole path.")
	}
	return placeAt{}, errors.New(project.ErrInput, "the user has no folder or project called "+strconv.Quote(said)+
		". Do not search the computer for it. Say so in one short line, naming no others, and offer to make the folder "+quotedPath(c.newFolder(said))+
		" (say it as a person would: \"in Documents\"), or to go where they say it is. If they say to make it, call this again with make.")
}

// quotedPath is dir as the model is told it: with plain slashes on Windows
// too, whose own would come out doubled (CI 24/12).
func quotedPath(dir string) string { return strconv.Quote(filepath.ToSlash(dir)) }

// newFolder is where a folder said and not there would be made: from the
// home as its path says, or in the Documents when only named.
func (c *cli) newFolder(said string) string {
	base := c.home
	if c.documents != nil && !strings.Contains(said, "/") {
		base = c.documents
	}
	dir, _ := base()
	return filepath.Join(dir, said)
}

// makeFolder makes the folder said, the person having said to: in one of
// theirs that is there, never one hidden.
func (c *cli) makeFolder(said string) (string, error) {
	said = c.fromHome(plainPath(said))
	dir := said
	if !filepath.IsAbs(said) {
		dir = c.newFolder(said)
	}
	dir, err := c.checkPlace("the folder", dir, true)
	if err != nil {
		return "", err
	}
	if home, err := c.home(); err != nil || !dirs.Within(absReal(dir), absReal(home)) || strings.HasPrefix(filepath.Base(dir), ".") {
		return "", errors.New(project.ErrInput, "a folder is made in the user's home only: "+strconv.Quote(dir))
	}
	if err := os.Mkdir(dir, 0o755); err != nil && !isDir(dir) { // #nosec G301 -- the person's own folder, as their file manager makes one
		return "", errors.New(project.ErrInput, "the folder could not be made: "+strconv.Quote(dir))
	}
	return dir, nil
}

// How far lookFor goes: a name said in a chat is found at once or asked
// (23/12: the model's own search of a whole home took a minute).
const (
	lookDepth = 5
	lookTime  = 2 * time.Second
	lookMost  = 8
)

// lookFor finds in the home the folders whose path ends as said, whatever
// the case ("github/argus"). Hidden folders, and what is inside a
// repository or a folder found, are not looked in. whole: it was not cut
// short by the time or the number found.
func (c *cli) lookFor(said string) (found []string, whole bool) {
	home, err := c.home()
	if err != nil || home == "" || !filepath.IsLocal(said) || filepath.Clean(said) == "." {
		return nil, true
	}
	want := "/" + strings.ToLower(filepath.ToSlash(filepath.Clean(said)))
	inRepos := strings.Count(want, "/") > 1 // a path said may go into one
	until := time.Now().Add(lookTime)
	level := []string{home}
	for range lookDepth {
		var next []string
		for _, dir := range level {
			if time.Now().After(until) || len(found) >= lookMost {
				return found, false
			}
			is, in := sorted(dir, want, inRepos)
			found, next = append(found, is...), append(next, in...)
		}
		level = next
	}
	return found, true
}

// sorted are dir's folders whose path ends as want (is), and those to
// look in (in): not a repository but with inRepos.
func sorted(dir, want string, inRepos bool) (is, in []string) {
	for _, sub := range subfolders(dir) {
		switch {
		case strings.HasSuffix(strings.ToLower(filepath.ToSlash(sub)), want):
			is = append(is, sub)
		case inRepos || !isRepoRoot(sub):
			in = append(in, sub)
		}
	}
	return is, in
}

// subfolders are dir's folders but the hidden ones and those of packages.
func subfolders(dir string) []string {
	entries, _ := os.ReadDir(dir) // one not readable has none
	var out []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && e.Name() != "node_modules" {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return out
}

// fromHome is said with a ~ before it as the home.
func (c *cli) fromHome(said string) string {
	home, err := c.home()
	rest, ok := strings.CutPrefix(said, "~")
	if !ok || err != nil || home == "" || rest != "" && !os.IsPathSeparator(rest[0]) {
		return said
	}
	return filepath.Join(home, rest)
}

// folderIn is the folder said in the one of base, whatever the case, ""
// when there is none.
func folderIn(base func() (string, error), said string) string {
	dir, err := base()
	if err != nil || dir == "" || said == "" || !filepath.IsLocal(said) {
		return ""
	}
	if exact := filepath.Join(dir, said); isDir(exact) {
		return exact
	}
	for _, name := range strings.Split(filepath.ToSlash(filepath.Clean(said)), "/") {
		subs := subfolders(dir)
		i := slices.IndexFunc(subs, func(sub string) bool { return strings.EqualFold(filepath.Base(sub), name) })
		if i < 0 {
			return ""
		}
		dir = subs[i]
	}
	return dir
}

// placeOfFolder is what the folder dir is, once checked.
func (c *cli) placeOfFolder(s *project.Store, dir string) (placeAt, error) {
	dir, err := c.checkPlace("the place", dir, false)
	if err != nil {
		return placeAt{}, err
	}
	return c.placeAt(s, dir)
}

// called are the places the person may mean by said: the one with that
// ID, else those of that name, whole or their own, or of a folder so
// called.
func called(all []project.Project, said string) []project.Project {
	if said == "" {
		return nil
	}
	if i := slices.IndexFunc(all, func(p project.Project) bool { return p.ID == said }); i >= 0 {
		return all[i : i+1 : i+1]
	}
	return slices.DeleteFunc(slices.Clone(all), func(p project.Project) bool {
		names := []string{p.Name, ownName(p.Name)}
		if p.Folder != "" {
			names = append(names, filepath.Base(p.Folder))
		}
		return !slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(n, said) })
	})
}

// placeList names places for the model, on one line: data.
func placeList(places []project.Project) string {
	var out []string
	for _, p := range places {
		out = append(out, strconv.Quote(p.Name)+" (ID "+p.ID+", folder "+strconv.Quote(p.Folder)+")")
	}
	return strings.Join(out, "; ")
}
