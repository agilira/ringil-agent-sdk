// appprojectfolder.go: a project's folder, its linked folders and its files
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"cmp"
	"encoding/json"
	stderrors "errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/dirs"
	"github.com/agilira/ringil-agent-sdk/gitrepo"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/project"
	"github.com/agilira/ringil-agent-sdk/redact"
	"github.com/agilira/ringil-agent-sdk/serve"
	"github.com/agilira/ringil-agent-sdk/tools/files"
	"github.com/agilira/ringil-agent-sdk/trash"
)

// projectsFolder holds the projects' folders made by Ringil, in the
// folder the chats work in.
const projectsFolder = "Projects"

// maxUpload bounds one file put in a project's folder (a video).
const maxUpload = 4 << 30

// gitIgnore is the .gitignore of a repository Ringil makes: what a tool
// installs, and the media, which git keeps badly (the project's texts are
// its history: brief, wiki, AGENTS.md).
const gitIgnore = `# made by Ringil: git keeps the project's texts, not what tools
# install nor the media (images, video, audio), which stay in the folder
node_modules/
venv/
.venv/
__pycache__/
.DS_Store
Thumbs.db
*.png
*.jpg
*.jpeg
*.gif
*.webp
*.heic
*.avif
*.tif
*.tiff
*.psd
*.mp4
*.mov
*.m4v
*.webm
*.mkv
*.avi
*.mp3
*.wav
*.m4a
*.aac
*.flac
*.ogg
*.zip
`

// projectFolderOut answers the folder dialog: the folder chosen ("" if
// closed), whether it is a git repository, and the files in it a wiki
// starts from (seedFiles).
type projectFolderOut struct {
	Dir   string   `json:"dir"`
	Git   bool     `json:"git"`
	Found []string `json:"found,omitempty"`
}

// seedFiles are the seed files at the top of dir (project.SeedNames), in
// that order, with their own spelling: regular files, or links to one
// inside dir (CLAUDE.md -> AGENTS.md, audit 10/12).
func seedFiles(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, want := range project.SeedNames {
		for _, e := range entries {
			if strings.EqualFold(e.Name(), want) && seedFile(dir, e) {
				out = append(out, e.Name())
				break
			}
		}
	}
	return out
}

// seedFile: e is a regular file, or a link to one inside dir.
func seedFile(dir string, e os.DirEntry) bool {
	if e.Type().IsRegular() {
		return true
	}
	if e.Type()&os.ModeSymlink == 0 {
		return false
	}
	p := filepath.Join(dir, e.Name())
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular() && within(dir, p)
}

// pickProjectFolder shows the system's folder dialog for a project's
// folder ("folder") or a folder it links ("link").
func (c *cli) pickProjectFolder(w http.ResponseWriter, r *http.Request) {
	var in struct {
		For string `json:"for"`
		// Start is where the dialog opens: the folder already chosen (or
		// its nearest one there); none, the chats' folder for a project's
		// own, the person's home for one of theirs (pickStart)
		Start string `json:"start"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 8<<10)).Decode(&in)
	title, ok := map[string]string{
		"folder":    "Ringil: the project's folder",
		"link":      "Ringil: a folder the project reads",
		"upload":    "Ringil: a folder to copy",
		"workspace": "Ringil: a folder to work in",
	}[in.For]
	if !ok {
		fail(w, http.StatusBadRequest, "PROJECT", `"for" is "folder", "link", "upload" or "workspace"`)
		return
	}
	if !c.canPick() {
		fail(w, http.StatusConflict, "SETTINGS_NO_DIALOG", "this system has no folder dialog")
		return
	}
	if !c.picking.TryLock() {
		fail(w, http.StatusConflict, "SETTINGS_BUSY", "a folder dialog is open already")
		return
	}
	defer c.picking.Unlock()
	start := c.pickStart(in.For)
	if filepath.IsAbs(in.Start) && gatePath("", in.Start) == nil {
		if d := existingDir(filepath.Clean(in.Start)); d != "" {
			start = d
		}
	}
	dir, err := c.pickFolder(r.Context(), existingDir(start), title)
	if err != nil {
		fail(w, http.StatusConflict, "SETTINGS_NO_DIALOG", describe(err))
		return
	}
	out := projectFolderOut{Dir: dir}
	if dir != "" {
		out.Git, out.Found = isGitRepo(dir), seedFiles(dir)
	}
	writeJSON(w, http.StatusOK, out)
}

// pickStart is where the folder dialog for kind opens with none chosen:
// a project's own folder from Ringil's (its Projects are there); a folder
// of the person's own (a workspace, one to attach, one a project reads)
// from their home, where theirs are (16/12, Antonio: from Ringil's
// folder, none of theirs was in reach). No home known, Ringil's.
func (c *cli) pickStart(kind string) string {
	work, _ := c.cwd()
	if kind == "folder" {
		return work
	}
	if home, err := c.home(); err == nil && home != "" {
		return home
	}
	return work
}

// exists: something (a folder, a file, a link) is at p.
func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

// checkProjectFolder says what a folder written by hand is: one the
// project can have (there, or to make in a folder there), and whether it
// is a git repository.
func (c *cli) checkProjectFolder(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Dir string `json:"dir"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	dir, err := c.checkPlace("the project's folder", in.Dir, true)
	if err != nil {
		projectFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		projectFolderOut
		Exists bool `json:"exists"`
	}{projectFolderOut{Dir: dir, Git: isDir(dir) && isGitRepo(dir), Found: seedFiles(dir)}, isDir(dir)})
}

// isGitRepo: dir is in a git repository (its own .git, or a parent's).
func isGitRepo(dir string) bool { return gitrepo.Inside(dir) }

// checkPlace is a folder from the app a project works in or reads: an
// absolute path through the gate, a folder there, not ringil's own.
// missing: a folder not there yet is taken when the folder holding it is
// (a project's folder written by hand: made with the project).
func (c *cli) checkPlace(what, raw string, missing bool) (string, error) {
	if !filepath.IsAbs(raw) {
		return "", errors.New(project.ErrInput, what+" is an absolute path")
	}
	if err := gatePath(what, raw); err != nil {
		return "", errors.New(project.ErrInput, describe(err))
	}
	dir := filepath.Clean(raw)
	if err := c.notOwn(dir, what); err != nil {
		return "", errors.New(project.ErrInput, describe(err))
	}
	if !isDir(dir) && (!missing || exists(dir) || !isDir(filepath.Dir(dir))) {
		return "", errors.New(project.ErrInput, what+" is not a folder there: "+dir)
	}
	if files.Excluded(absReal(dir), files.DefaultExclude) {
		return "", errors.New(project.ErrInput, what+" holds credentials or keys, which no agent reads: "+dir)
	}
	return dir, nil
}

// checkPlaces checks the folder and the linked folders an edit sets;
// missing: the folder may be one to make (at creation).
func (c *cli) checkPlaces(in *projectIn, missing bool) error {
	if in.Brief != nil && redact.HasMark(*in.Brief) { // it would take the key's place
		return errors.New(project.ErrInput, "a [hidden-key:...] only stands for a key: write the key, or leave it out")
	}
	if in.Folder != nil && *in.Folder != "" {
		dir, err := c.checkPlace("the project's folder", *in.Folder, missing)
		if err != nil {
			return err
		}
		*in.Folder = dir
	}
	if in.Links != nil {
		for i, l := range *in.Links {
			dir, err := c.checkPlace("a linked folder", l, false)
			if err != nil {
				return err
			}
			(*in.Links)[i] = dir
		}
	}
	return nil
}

// newProjectFolder makes the folder of a project none was chosen for:
// Projects/<name> in the chats' folder, a free name, made at once.
func (c *cli) newProjectFolder(name string) (string, error) {
	work, err := c.cwd()
	if err != nil {
		return "", errors.Wrap(err, project.ErrInput, "no folder to make the project's in")
	}
	parent := filepath.Join(work, projectsFolder)
	if err := os.MkdirAll(parent, 0o755); err != nil { // #nosec G301 -- the person's own Projects folder, in their Documents
		return "", errors.Wrap(err, project.ErrInput, "cannot make "+parent)
	}
	base := folderName(name)
	for n := 1; n < 1000; n++ {
		dir := filepath.Join(parent, base)
		if n > 1 {
			dir += " " + strconv.Itoa(n)
		}
		err := os.Mkdir(dir, 0o755) // #nosec G301 -- the person's own project folder, as their file manager makes one
		if err == nil {
			return dir, nil
		}
		if !stderrors.Is(err, fs.ErrExist) {
			return "", errors.Wrap(err, project.ErrInput, "cannot make "+dir)
		}
	}
	return "", errors.New(project.ErrInput, "no free name for the project's folder in "+parent)
}

// folderName is a project's name as a folder's on every system: no
// separator nor character Windows refuses, no dot or space at its ends,
// at most 64 characters.
func folderName(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case strings.ContainsRune(`<>:"/\|?*`, r), unicode.IsControl(r):
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.Join(strings.Fields(b.String()), " ")
	if r := []rune(out); len(r) > 64 {
		out = string(r[:64])
	}
	out = strings.Trim(out, ". ")
	if out == "" || isReservedName(out) {
		out = "Project"
	}
	return out
}

// isReservedName: a name Windows keeps for a device (CON, NUL, COM1…).
func isReservedName(s string) bool {
	u := strings.ToUpper(s)
	switch u {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	return len(u) == 4 && (strings.HasPrefix(u, "COM") || strings.HasPrefix(u, "LPT")) && u[3] >= '1' && u[3] <= '9'
}

// ownProjectFolder makes a project's own folder, Projects/<name> in the
// chats' folder, a repository of its own: for the projects an agent or
// the terminal makes, as the app makes them. undo takes it back, just
// made, when the project is not.
func (c *cli) ownProjectFolder(name string) (string, func(), error) {
	dir, err := c.newProjectFolder(name)
	if err != nil {
		return "", nil, err
	}
	gitInit(dir)
	return dir, func() { _ = os.RemoveAll(dir) }, nil // a folder made a moment ago: only its .git and .gitignore
}

// projectMark marks a repository Ringil made for a project (ringil.project
// in its config): Ringil commits only in those.
const projectMark = "project"

// gitInit makes dir a repository of the project's, Ringil's .gitignore in
// it (one there is kept), with no git program on the computer; one there
// already is left as it is. False when it is not a repository.
func gitInit(dir string) bool {
	if _, err := gitrepo.Init(dir, projectMark, gitIgnore); err != nil {
		return false
	}
	return true
}

// putProjectFile puts a file the person gave (dropped, uploaded) in the
// project's folder at its path there (a/b.png: a folder dropped keeps its
// tree); a name taken gets " 2", " 3"… before its extension. It answers
// the path the file has.
func (c *cli) putProjectFile(w http.ResponseWriter, r *http.Request) {
	rel := r.PathValue("path")
	if !validUploadPath(rel) {
		fail(w, http.StatusBadRequest, "PROJECT", "a file's path in the project is relative, of folders and a name")
		return
	}
	folder := c.projectFolderFor(w, r.PathValue("id"))
	if folder == "" {
		return
	}
	name, err := saveUpload(folder, rel, http.MaxBytesReader(w, r.Body, maxUpload))
	if err != nil {
		fail(w, http.StatusBadRequest, "PROJECT", describe(err))
		return
	}
	c.recordedIn(filepath.Join(folder, filepath.FromSlash(name)))
	writeJSON(w, http.StatusCreated, struct {
		Path string `json:"path"`
	}{name})
}

// foundFiles is how many files a search of a project's folder answers
// when no limit is asked.
const foundFiles = 20

// findProjectFiles answers GET /v1/projects/{id}/files?q=&limit=: the
// files of the project's folder whose path has the words of q, as the
// chat's @ looks for them (15/12), by their slash path there.
func (c *cli) findProjectFiles(w http.ResponseWriter, r *http.Request) {
	_, limit, err := serve.ListPage(r.URL.Query())
	if err != nil {
		fail(w, http.StatusBadRequest, "PROJECT", describe(err))
		return
	}
	folder := c.projectFolderFor(w, r.PathValue("id"))
	if folder == "" {
		return
	}
	found, err := project.FindFiles(folder, r.URL.Query().Get("q"), cmp.Or(limit, foundFiles))
	if err != nil {
		fail(w, http.StatusConflict, "PROJECT", describe(err))
		return
	}
	writeJSON(w, http.StatusOK, found)
}

// projectFolderFor is the folder of the project id, to write files in;
// "" when there is none, or it is archived, said on w.
func (c *cli) projectFolderFor(w http.ResponseWriter, id string) string {
	var folder string
	c.withProjects(w, func(s *project.Store) {
		p, err := s.Get(id)
		switch {
		case err != nil:
			projectFail(w, err)
		case p.Folder == "":
			fail(w, http.StatusConflict, "PROJECT", "the project has no folder")
		case p.Archived:
			fail(w, http.StatusConflict, "PROJECT", "the project is archived")
		default:
			folder = p.Folder
		}
	})
	return folder
}

// validUploadPath: rel is a local slash path, every part a name.
func validUploadPath(rel string) bool {
	if rel == "" || len(rel) > 1024 || strings.ContainsAny(rel, "\\\x00") || !filepath.IsLocal(filepath.FromSlash(rel)) {
		return false
	}
	for _, part := range strings.Split(rel, "/") {
		if !validFileName(part) {
			return false
		}
	}
	return true
}

// validFileName: part is a file's name on every system: no separator nor
// character Windows refuses, no dot or space at its end, no device name.
func validFileName(part string) bool {
	if part == "" || len(part) > 255 || part != strings.TrimRight(part, ". ") {
		return false
	}
	for _, r := range part {
		if strings.ContainsRune(`<>:"/\|?*`, r) || unicode.IsControl(r) {
			return false
		}
	}
	stem, _, _ := strings.Cut(part, ".")
	return !isReservedName(stem)
}

// saveUpload writes body to rel inside folder, through a Root (a link
// never leads it out), never over a file: a name taken gets a number.
func saveUpload(folder, rel string, body io.Reader) (string, error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return "", errors.Wrap(err, project.ErrInput, "the project's folder cannot be opened")
	}
	defer func() { _ = root.Close() }()
	dir, base := path.Split(rel)
	if dir != "" {
		if err := root.MkdirAll(strings.TrimSuffix(dir, "/"), 0o755); err != nil { // #nosec G301 -- a folder of the person's own, made as their file manager makes one
			return "", errors.Wrap(err, project.ErrInput, "cannot make "+dir)
		}
	}
	ext := path.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for n := 1; n < 1000; n++ {
		name := dir + base
		if n > 1 {
			name = dir + stem + " " + strconv.Itoa(n) + ext
		}
		if made, err := writeNew(root, name, body); made || err != nil {
			return name, err
		}
	}
	return "", errors.New(project.ErrInput, "no free name for "+rel)
}

// writeNew writes body to name in root, if no file has that name: false,
// with no error, when one has.
func writeNew(root *os.Root, name string, body io.Reader) (bool, error) {
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644) // #nosec G302 -- a file of the person's own folder, made as their editor makes one
	if stderrors.Is(err, fs.ErrExist) {
		return false, nil
	}
	if err != nil {
		return false, errors.Wrap(err, project.ErrInput, "cannot write "+name)
	}
	_, err = io.Copy(f, body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = root.Remove(name) // half a file is none
		return false, errors.Wrap(err, project.ErrInput, "the file did not arrive whole")
	}
	return true, nil
}

// removeProjectFolder takes the folder of project p, being deleted, to
// the computer's trash (in a container, which has none, for good). A
// folder already gone is no error. One that holds more than the project
// stays where it is: the person's home or a disk, Ringil's working folder
// or its own, or a folder another project works in or links, around or
// inside it. forever: for good, the trash having refused it.
func (c *cli) removeProjectFolder(s *project.Store, p project.Project, forever bool) error {
	fate, err := c.folderFate(s, p)
	if err != nil || fate != folderGoes {
		return err
	}
	dir, err := filepath.Abs(p.Folder) // as folderFate found it
	if err != nil {
		return nil
	}
	return c.deleteFolder(dir, forever)
}

// What a delete does to a project's folder: the app's question says it
// (10/12: a folder another project uses stays, and the person is told).
const (
	folderNone   = "none"   // no folder, or gone already
	folderGoes   = "goes"   // to the trash, or for good
	folderShared = "shared" // another project works in or links it
	folderKept   = "kept"   // it holds more: home, a disk, Ringil's own
)

// folderFate says what deleting p does to its folder. (Not the folder
// too: returned, gosec's taint analysis then flags sinks all over cmd.)
func (c *cli) folderFate(s *project.Store, p project.Project) (string, error) {
	if p.Folder == "" || !isDir(p.Folder) {
		return folderNone, nil
	}
	if p.Workspace {
		return folderKept, nil // the person's own: it stays (14/12)
	}
	dir, err := filepath.Abs(p.Folder)
	if err != nil {
		return folderKept, nil // nothing sure to remove: the folder stays
	}
	shared, err := sharedFolder(s, p.ID, dir)
	switch {
	case err != nil:
		return "", err
	case shared:
		return folderShared, nil
	case c.holdsMore(dir):
		return folderKept, nil
	}
	return folderGoes, nil
}

// projectRemoval answers what deleting the project does to its folder,
// and the folder's name: {"folder": "none" | "goes" | "shared" | "kept",
// "name": "Menu"}. The app's question names it from here, not from a
// project it may not have read yet (audit 10/12).
func (c *cli) projectRemoval(w http.ResponseWriter, r *http.Request) {
	c.withProjects(w, func(s *project.Store) {
		p, err := s.Get(r.PathValue("id"))
		fate := ""
		if err == nil {
			fate, err = c.folderFate(s, p)
		}
		if err != nil {
			projectFail(w, err)
			return
		}
		out := map[string]string{"folder": fate}
		if p.Folder != "" {
			out["name"] = filepath.Base(p.Folder)
		}
		writeJSON(w, http.StatusOK, out)
	})
}

// deleteFolder takes dir to the trash, or deletes it for good (forever,
// or in a container).
func (c *cli) deleteFolder(dir string, forever bool) error {
	remove := c.trash
	if forever || c.inContainer() {
		remove = os.RemoveAll
	}
	if err := remove(dir); err != nil {
		if errors.HasCode(err, trash.ErrNoTrash) || errors.HasCode(err, trash.ErrCancelled) {
			return err // asked again, for good; or the person said no
		}
		return errors.Wrap(err, project.ErrInput, "cannot delete the project's folder "+dir)
	}
	return nil
}

// sharedFolder says whether another project than id works in or links a
// folder around dir or inside it.
func sharedFolder(s *project.Store, id, dir string) (bool, error) {
	all, err := s.List()
	if err != nil {
		return false, err
	}
	for _, o := range all {
		if o.ID == id {
			continue
		}
		for _, f := range append([]string{o.Folder}, o.Links...) {
			if f != "" && (within(f, dir) || within(dir, f)) {
				return true, nil
			}
		}
	}
	return false, nil
}

// holdsMore says whether dir is a disk's root, ringil's own, or holds
// the person's home or Documents, the working folder, or ringil's
// configuration or data.
func (c *cli) holdsMore(dir string) bool {
	if filepath.Dir(dir) == dir || c.notOwn(dir, "") != nil {
		return true
	}
	for _, f := range []func() (string, error){c.home, c.documents, c.cwd, c.configDir, c.dataDir} {
		if f == nil {
			continue
		}
		if k, err := f(); err == nil && k != "" && within(dir, k) {
			return true
		}
	}
	return false
}

// within says whether path is dir or inside it, by their real paths (a
// link is no way round) and as the system compares names (macOS and
// Windows ignore their case).
func within(dir, path string) bool {
	return dirs.Within(pathsec.Real(path), pathsec.Real(dir))
}
