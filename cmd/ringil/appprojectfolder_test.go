// appprojectfolder_test.go: a project's folder, linked folders and files
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/gitrepo"
	"github.com/agilira/ringil-agent-sdk/project"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// A project made without a folder gets its own, Projects/<name> in the
// chats' folder, a git repository with Ringil's .gitignore; a second of
// the same name gets another.
func TestProjectOwnFolder(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", nil, func(h *harness, _ *serve.Server, call appCall) {
		work, _ := h.c.cwd()
		p := newProject(t, call, `{"name":"Menu: autumn/winter","icon":"utensils"}`)
		want := filepath.Join(work, projectsFolder, "Menu autumn winter")
		if p.Folder != want || p.Icon != "utensils" || !isDir(p.Folder) {
			t.Fatalf("folder %q icon %q, want %q", p.Folder, p.Icon, want)
		}
		checkOwnGit(t, p.Folder)
		if q := newProject(t, call, `{"name":"Menu: autumn/winter"}`); q.Folder != want+" 2" {
			t.Fatalf("second folder %q", q.Folder)
		}
		// a link holding the folder Ringil would make: refused, no folder left
		b, _ := json.Marshal(map[string]any{"name": "Inside", "links": []string{work}})
		refusedLeavesNoFolder(t, call, filepath.Join(work, projectsFolder, "Inside"), string(b))
		refusedLeavesNoFolder(t, call, filepath.Join(work, projectsFolder, "Bad"), `{"name":"Bad","icon":"Not An Icon"}`)
	})
}

// checkOwnGit: the folder Ringil made is a repository of the project's,
// with its .gitignore, git on the computer or not.
func checkOwnGit(t *testing.T, folder string) {
	t.Helper()
	if ours, err := gitrepo.Ours(folder, projectMark); !ours || err != nil {
		t.Fatalf("the folder made is not a repository of the project's: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(folder, ".gitignore")); err != nil || !strings.Contains(string(b), "node_modules/") || !strings.Contains(string(b), "*.mp4") {
		t.Fatalf(".gitignore: %v %q", err, b)
	}
}

// refusedLeavesNoFolder: the project body is refused, and its folder
// (would be) is not left.
func refusedLeavesNoFolder(t *testing.T, call appCall, folder, body string) {
	t.Helper()
	must(t, call, "POST", "/v1/projects", body, http.StatusBadRequest)
	if isDir(folder) {
		t.Fatal("a refused project left its folder")
	}
}

// A folder chosen is the person's: it must be there, it becomes a git
// repository only when asked; linked folders must be there too, and none
// is ringil's own.
func TestProjectChosenFolderAndLinks(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", nil, func(h *harness, _ *serve.Server, call appCall) {
		mine, photos := t.TempDir(), t.TempDir()
		body := func(v map[string]any) string { b, _ := json.Marshal(v); return string(b) }
		p := newProject(t, call, body(map[string]any{"name": "Shop", "folder": mine, "links": []string{photos}}))
		if p.Folder != mine || len(p.Links) != 1 || isDir(filepath.Join(mine, ".git")) {
			t.Fatalf("%+v (git made unasked?)", p)
		}
		other := t.TempDir()
		newProject(t, call, body(map[string]any{"name": "Repo", "folder": other, "git": true}))
		checkOwnGit(t, other)
	})
}

// A folder written by hand, not there, is made with the project, a
// repository only when asked; one whose parent is missing is refused.
func TestProjectTypedFolder(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", nil, func(_ *harness, _ *serve.Server, call appCall) {
		mine := t.TempDir()
		body := func(v map[string]any) string { b, _ := json.Marshal(v); return string(b) }
		typed := filepath.Join(mine, "Menu 2026")
		var seen struct {
			Exists, Git bool
		}
		if err := json.Unmarshal([]byte(must(t, call, "POST", "/v1/projects/folder", body(map[string]any{"dir": typed}), http.StatusOK)), &seen); err != nil || seen.Exists || seen.Git {
			t.Fatalf("%v %+v", err, seen)
		}
		if q := newProject(t, call, body(map[string]any{"name": "Typed", "folder": typed})); q.Folder != typed || !isDir(typed) || isDir(filepath.Join(typed, ".git")) {
			t.Fatalf("%+v", q)
		}
		must(t, call, "POST", "/v1/projects/folder", body(map[string]any{"dir": filepath.Join(mine, "no", "where")}), http.StatusBadRequest)
	})
}

// A folder or linked folders not there, or ringil's own, or one holding
// the other, are refused.
func TestProjectPlacesRefused(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", nil, func(h *harness, _ *serve.Server, call appCall) {
		mine, photos := t.TempDir(), t.TempDir()
		body := func(v map[string]any) string { b, _ := json.Marshal(v); return string(b) }
		p := newProject(t, call, body(map[string]any{"name": "Shop", "folder": mine, "links": []string{photos}}))
		for _, bad := range []map[string]any{
			{"name": "x", "folder": "relative"},
			{"name": "x", "folder": filepath.Join(mine, "missing", "deeper")},
			{"name": "x", "links": []string{filepath.Join(photos, "missing")}},
			{"name": "x", "links": []string{h.dir}},
			{"name": "x", "folder": mine, "links": []string{filepath.Dir(mine)}},
		} {
			must(t, call, "POST", "/v1/projects", body(bad), http.StatusBadRequest)
		}
		must(t, call, "PATCH", "/v1/projects/"+p.ID, body(map[string]any{"links": []string{"relative"}}), http.StatusBadRequest)
		must(t, call, "PATCH", "/v1/projects/"+p.ID, body(map[string]any{"links": []string{}, "icon": "camera"}), http.StatusOK)
	})
}

// Files given to a project land in its folder at their path, never over
// another nor outside it.
func TestProjectFiles(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", nil, func(_ *harness, _ *serve.Server, call appCall) {
		p := newProject(t, call, `{"name":"Video"}`)
		put := func(rel, data string, code int) string {
			return must(t, call, "PUT", "/v1/projects/"+p.ID+"/files/"+rel, data, code)
		}
		put("shots/a.png", "one", http.StatusCreated)
		if out := put("shots/a.png", "two", http.StatusCreated); !strings.Contains(out, `"shots/a 2.png"`) {
			t.Fatalf("a name taken: %s", out)
		}
		if b, _ := os.ReadFile(filepath.Join(p.Folder, "shots", "a.png")); string(b) != "one" {
			t.Fatalf("overwritten: %q", b)
		}
		for _, bad := range []string{"%2e%2e/out.txt", "a%5cb.txt", "CON.txt", "a:b.txt", "trail."} {
			put(bad, "x", http.StatusBadRequest)
		}
		if _, err := os.Stat(filepath.Join(filepath.Dir(p.Folder), "out.txt")); !os.IsNotExist(err) {
			t.Fatal("a file written outside the project's folder")
		}
	})
}

// A project's files are found by name, for the chat's @ (15/12): slash
// paths in its folder, limited; a project with no folder, or none, says
// so.
func TestProjectFindFiles(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", nil, func(_ *harness, _ *serve.Server, call appCall) {
		p := newProject(t, call, `{"name":"Shop"}`)
		for _, rel := range []string{"menu.pdf", "docs/menu natale.pdf", ".env", "node_modules/menu.js"} {
			must(t, call, "PUT", "/v1/projects/"+p.ID+"/files/"+rel, "x", http.StatusCreated)
		}
		var got []string
		decode := func(out string) []string {
			got = nil
			if err := json.Unmarshal([]byte(out), &got); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			return got
		}
		if f := decode(must(t, call, "GET", "/v1/projects/"+p.ID+"/files?q=Menu", "", http.StatusOK)); strings.Join(f, ",") != "menu.pdf,docs/menu natale.pdf" {
			t.Fatalf("got %v", f)
		}
		if f := decode(must(t, call, "GET", "/v1/projects/"+p.ID+"/files?q=menu&limit=1", "", http.StatusOK)); len(f) != 1 {
			t.Fatalf("got %v", f)
		}
		if f := decode(must(t, call, "GET", "/v1/projects/"+p.ID+"/files?q=nothing", "", http.StatusOK)); f == nil || len(f) != 0 {
			t.Fatalf("not an empty list: %v", f)
		}
		must(t, call, "GET", "/v1/projects/"+p.ID+"/files?limit=-1", "", http.StatusBadRequest)
		must(t, call, "GET", "/v1/projects/none/files", "", http.StatusNotFound)
	})
}

// A run on a project works in its folder and reads its linked folders;
// one not there is left out.
func TestRunEntersProjectFolder(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", nil, func(h *harness, _ *serve.Server, call appCall) {
		photos := t.TempDir()
		gone := mkdirIn(t, "gone")
		kube := mkdirIn(t, ".kube")
		b, _ := json.Marshal(map[string]any{"name": "Kube", "links": []string{kube}})
		must(t, call, "POST", "/v1/projects", string(b), http.StatusBadRequest)
		b, _ = json.Marshal(map[string]any{"name": "Run", "links": []string{photos, gone}})
		p := newProject(t, call, string(b))
		if err := os.Remove(gone); err != nil {
			t.Fatal(err)
		}
		// one kept before the app refused such folders: left out of the run
		linkInStore(t, h.c, p.ID, kube)
		r := h.c.forRun()
		r.project = p.ID
		if err := r.checkRunProject(); err != nil {
			t.Fatal(err)
		}
		if dir, _ := r.cwd(); dir != p.Folder {
			t.Fatalf("run works in %q, want %q", dir, p.Folder)
		}
		if len(r.links) != 1 || r.links[0] != photos {
			t.Fatalf("links %v", r.links)
		}
	})
}

// mkdirIn makes the folder name in a new temporary folder.
func mkdirIn(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

// linkInStore links dir to the project id in its store, as the API
// would not.
func linkInStore(t *testing.T, c *cli, id, dir string) {
	t.Helper()
	s, err := c.projectStore()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	if _, err := s.Update(id, func(x *project.Project) error { x.Links = append(x.Links, dir); return nil }); err != nil {
		t.Fatal(err)
	}
}

// The folder dialog opens where the folder already chosen is (or its
// nearest folder there), else in the chats' folder.
func TestProjectPickStartsAtChosen(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", nil, func(h *harness, _ *serve.Server, call appCall) {
		work, _ := h.c.cwd()
		mine := t.TempDir()
		var start string
		h.c.canPick = func() bool { return true }
		h.c.pickFolder = func(_ context.Context, s, _ string) (string, error) { start = s; return "", nil }
		for _, c := range []struct{ sent, want string }{
			{mine, mine},
			{filepath.Join(mine, "not", "yet"), mine},
			{"", work},
			{"relative", work},
		} {
			b, _ := json.Marshal(map[string]any{"for": "folder", "start": c.sent})
			must(t, call, "POST", "/v1/projects/pick", string(b), http.StatusOK)
			if start != c.want {
				t.Errorf("start %q: dialog at %q, want %q", c.sent, start, c.want)
			}
		}
	})
}

// A folder of the person's own (a workspace, one to attach, one a
// project reads) is looked for from their home, never from Ringil's
// folder, where none of theirs is (16/12, Antonio); a project's own
// folder, from Ringil's.
func TestPersonsFolderPickStartsAtHome(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", nil, func(h *harness, _ *serve.Server, call appCall) {
		work, _ := h.c.cwd()
		home := t.TempDir()
		h.c.home = func() (string, error) { return home, nil }
		var start string
		h.c.canPick = func() bool { return true }
		h.c.pickFolder = func(_ context.Context, s, _ string) (string, error) { start = s; return "", nil }
		for kind, want := range map[string]string{"workspace": home, "upload": home, "link": home, "folder": work} {
			must(t, call, "POST", "/v1/projects/pick", `{"for":"`+kind+`"}`, http.StatusOK)
			if start != want {
				t.Errorf("%s: dialog at %q, want %q", kind, start, want)
			}
		}
	})
}

// A project made in the terminal, or by an agent, has its own folder as
// one made in the app: Projects/<name>, a repository of the project's.
func TestProjectNewHasItsFolder(t *testing.T) {
	h := newHarness(t, "")
	work := t.TempDir()
	h.c.cwd = func() (string, error) { return work, nil }
	writeConfig(t, h.dir, "models: [openai:m]\n")
	if code := h.run("project", "new", "Winter menu", "--brief", "the menu"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.out.String())
	}
	dir := filepath.Join(work, projectsFolder, "Winter menu")
	checkOwnGit(t, dir)
	s, err := h.c.projectStore()
	if err != nil {
		t.Fatal(err)
	}
	defer closeQuietly(s)
	list, err := s.List()
	if err != nil || len(list) != 1 || list[0].Folder != dir {
		t.Fatalf("%+v %v", list, err)
	}
	dir2, undo, err := h.c.ownProjectFolder("Winter menu")
	if err != nil || dir2 != dir+" 2" {
		t.Fatalf("second folder %q %v", dir2, err)
	}
	undo()
	if isDir(dir2) {
		t.Fatal("the folder of a project not made is left")
	}
}

// writeFiles makes each file, and its folders, in dir.
func writeFiles(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, f := range names {
		p := filepath.Join(dir, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// The seed files at the top of a folder, any case, in their order; not a
// folder of that name nor one further down (10/12).
func TestSeedFiles(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, "readme.MD", "Claude.md", "notes.md", "sub/AGENTS.md")
	if err := os.Mkdir(filepath.Join(dir, "DESIGN.md"), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := seedFiles(dir); strings.Join(got, ",") != "Claude.md,readme.MD" {
		t.Fatalf("%q", got)
	}
	// a link to a file of the folder counts; one leading out does not
	out := filepath.Join(t.TempDir(), "secret.md")
	if err := os.WriteFile(out, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if os.Symlink(filepath.Join(dir, "notes.md"), filepath.Join(dir, "agents.md")) != nil || os.Symlink(out, filepath.Join(dir, "motion.md")) != nil {
		t.Skip("no symbolic links here")
	}
	if got := seedFiles(dir); strings.Join(got, ",") != "Claude.md,agents.md,readme.MD" {
		t.Fatalf("with links %q", got)
	}
}

// The serve's project folders are every project's, real, by project, an
// archived one said (13/12: still its project's place, never moved into).
func TestProjectFoldersForTheServe(t *testing.T) {
	h := newHarness(t, "")
	work, _ := filepath.EvalSymlinks(t.TempDir())
	h.c.cwd = func() (string, error) { return work, nil }
	writeConfig(t, h.dir, "models: [openai:m]\n")
	for _, name := range []string{"Winter menu", "Old"} {
		if code := h.run("project", "new", name); code != 0 {
			t.Fatalf("exit %d: %s", code, h.out.String())
		}
	}
	archiveNamed(t, h.c, "Old")
	got, err := h.c.projectFolders(context.Background())
	if err != nil || len(got) != 2 {
		t.Fatalf("%v %v", got, err)
	}
	for _, f := range got {
		name := filepath.Base(f.Dir)
		if f.Dir != filepath.Join(work, projectsFolder, name) || f.Archived != (name == "Old") {
			t.Errorf("folder %+v", f)
		}
	}
}

// archiveNamed archives the project of that name.
func archiveNamed(t *testing.T, c *cli, name string) {
	t.Helper()
	s, err := c.projectStore()
	if err != nil {
		t.Fatal(err)
	}
	defer closeQuietly(s)
	list, _ := s.List()
	for _, p := range list {
		if p.Name != name {
			continue
		}
		if _, err := s.Update(p.ID, func(p *project.Project) error { p.Archived = true; return nil }); err != nil {
			t.Fatal(err)
		}
	}
}

// 23/12, Antonio: a project's context takes from the library and from
// the gallery, as a document's: linked, said by their names, told to its
// runs and read by them; followed when moved; a workspace has none.
func TestProjectContextLinks(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", nil, func(h *harness, _ *serve.Server, call appCall) {
		body := func(v map[string]any) string { b, _ := json.Marshal(v); return string(b) }
		dir, _ := filepath.EvalSymlinks(t.TempDir())
		price := listed(t, h.c, filepath.Join(dir, "Listino.md"))
		p := newProject(t, call, `{"name":"Forno"}`)
		at := "/v1/projects/" + p.ID + "/context"
		must(t, call, "PUT", at, body(map[string]any{"link": []serve.Link{{Artifact: "none"}}}), http.StatusNotFound)
		must(t, call, "PUT", at, body(map[string]any{"link": []serve.Link{{Artifact: price.ID}}}), http.StatusOK)
		var got ProjectContext
		if err := json.Unmarshal([]byte(must(t, call, "GET", at, "", http.StatusOK)), &got); err != nil || len(got.Context) != 1 || got.Context[0].Name != "Listino" || got.Context[0].Missing {
			t.Fatalf("%+v %v", got, err)
		}
		must(t, call, "PATCH", "/v1/artifacts/"+price.ID+"?only=file", `{"title":"Prezzi"}`, http.StatusOK)
		moved := filepath.Join(dir, "Prezzi.md")
		h.c.project = p.ID
		h.c.enterProject()
		if _, linked := h.c.contextFiles(); len(linked) != 1 || linked[0] != moved {
			t.Fatalf("read %q, want %s", linked, moved)
		}
		if text := h.c.projectLinks(t.Context(), false); !strings.Contains(text, moved) {
			t.Fatalf("not told: %q", text)
		}
		tooMany := make([]serve.Link, artifact.MaxContext+1)
		for i := range tooMany {
			tooMany[i] = serve.Link{Artifact: price.ID}
		}
		must(t, call, "PUT", at, body(map[string]any{"link": tooMany}), http.StatusBadRequest)
		must(t, call, "PUT", at, body(map[string]any{"keep": []string{got.Context[0].ID}}), http.StatusOK)
		must(t, call, "PUT", at, `{}`, http.StatusOK)
		w := newProject(t, call, body(map[string]any{"workspace": true, "folder": t.TempDir()}))
		must(t, call, "PUT", "/v1/projects/"+w.ID+"/context", body(map[string]any{"link": []serve.Link{{Artifact: got.Context[0].ID}}}), http.StatusNotFound)
		must(t, call, "PUT", "/v1/projects/"+w.ID+"/context", `{}`, http.StatusBadRequest)
	})
}

// listed is the document at path, written and listed in the app's store.
func listed(t *testing.T, c *cli, path string) artifact.Artifact {
	t.Helper()
	if err := os.WriteFile(path, []byte("# x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := c.appArtifacts()
	if err != nil {
		t.Fatal(err)
	}
	a, err := store.Add(context.Background(), artifact.Artifact{Path: path, Title: strings.TrimSuffix(filepath.Base(path), ".md"), Kind: artifact.Markdown, MediaType: "text/markdown", Scope: "c", Size: 4, SHA256: strings.Repeat("a", 64)})
	if err != nil {
		t.Fatal(err)
	}
	return a
}
