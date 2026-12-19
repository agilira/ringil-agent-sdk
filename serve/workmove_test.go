// workmove_test.go: a work of the working folder moved into a project's
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

// foldersOf answers folders as Config.ProjectFolders, read at each call;
// a project whose id starts with "old" is archived.
func foldersOf(folders map[string]string) func(context.Context) (map[string]ProjectFolder, error) {
	return func(context.Context) (map[string]ProjectFolder, error) {
		out := map[string]ProjectFolder{}
		for id, dir := range folders {
			out[id] = ProjectFolder{Dir: dir, Archived: strings.HasPrefix(id, "old")}
		}
		return out, nil
	}
}

// projectsAPI is an artifact server with two projects: natale, a folder
// Ringil keeps (Projects/Natale), and repo, a folder of the person's (a
// workspace, never moved into).
func projectsAPI(t *testing.T) (*artifactServer, map[string]string) {
	t.Helper()
	folders := map[string]string{}
	s := artifactAPIWith(t, true, func(cfg *Config) {
		folders["natale"] = filepath.Join(cfg.Workdir, "Projects", "Natale")
		folders["repo"], _ = filepath.EvalSymlinks(t.TempDir())
		cfg.ProjectFolders = foldersOf(folders)
	})
	if err := os.MkdirAll(folders["natale"], 0o700); err != nil {
		t.Fatal(err)
	}
	return s, folders
}

// 13/12, Antonio: a work of the working folder itself (made for no
// project) moves into a project Ringil keeps the folder of, whole, its
// title with it; there it is that project's, and moves no more.
func TestWorkMovedIntoAProject(t *testing.T) {
	s, folders := projectsAPI(t)
	files := s.site("cafe")
	checkMovable(t, s, files[0])
	files = s.renamedWork(files, 1, "Café des Amis")
	for _, to := range []string{"repo", "nope", ""} {
		if code, _ := s.do("POST", "/v1/artifacts/"+files[0].ID+"/move", `{"project":"`+to+`"}`); code != http.StatusConflict {
			t.Errorf("into %q: %d", to, code)
		}
	}
	// a folder of the same name there already: beside it, never into it
	if err := os.MkdirAll(filepath.Join(folders["natale"], "Café des Amis"), 0o700); err != nil {
		t.Fatal(err)
	}
	var moved Artifact
	code, body := s.do("POST", "/v1/artifacts/"+files[1].ID+"/move", `{"project":"natale"}`)
	if code != http.StatusOK || json.Unmarshal([]byte(body), &moved) != nil {
		t.Fatalf("move: %d %s", code, body)
	}
	to := filepath.Join(folders["natale"], "Café des Amis-2")
	assertWorkMoved(t, s, files, to, moved)
}

// checkMovable: a's work, of no project, moves into natale, a .git the
// agent made in it notwithstanding (13/12).
func checkMovable(t *testing.T, s *artifactServer, a artifact.Artifact) {
	t.Helper()
	if err := os.Mkdir(filepath.Join(filepath.Dir(a.Path), ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	var one Artifact
	s.json("GET", "/v1/artifacts/"+a.ID, http.StatusOK, &one)
	if !slices.Equal(one.Moves, []string{"natale"}) || one.Project != "" {
		t.Fatalf("moves: %+v %q", one.Moves, one.Project)
	}
}

func assertWorkMoved(t *testing.T, s *artifactServer, files []artifact.Artifact, to string, moved Artifact) {
	t.Helper()
	if !slices.Equal([]string{moved.Path, moved.Project, moved.Named()}, []string{filepath.Join(to, "style.css"), "natale", "Café des Amis"}) ||
		len(moved.Moves) != 0 || moved.ID == files[1].ID {
		t.Fatalf("moved: %+v", moved)
	}
	assertMovedIDs(t, files, moved)
	for _, f := range files {
		if _, err := os.Stat(filepath.Join(to, filepath.Base(f.Path))); err != nil {
			t.Errorf("%s not moved: %v", f.Path, err)
		}
	}
	if _, err := os.Stat(filepath.Dir(files[0].Path)); !os.IsNotExist(err) {
		t.Errorf("its old folder: %v", err)
	}
	for _, want := range [][2]string{{"project=natale", "1 Café des Amis:web"}, {"project=repo", "0 "}} {
		if got := s.listedArtifacts(want[0]); got != want[1] {
			t.Errorf("%s: %s", want[0], got)
		}
	}
}

// assertMovedIDs: the move said each of files' rows' new ID (the app
// follows its open tabs by it).
func assertMovedIDs(t *testing.T, files []artifact.Artifact, moved Artifact) {
	t.Helper()
	if moved.Moved[files[1].ID] != moved.ID || len(moved.Moved) != len(files) {
		t.Fatalf("each moved row's new ID: %v", moved.Moved)
	}
}

// One of a project's work, or alone in the working folder, moves nowhere.
func TestOnlyAGenericWorkMoves(t *testing.T) {
	for _, under := range []string{"Projects/Natale/landing", ""} {
		s, _ := projectsAPI(t)
		files := s.site(under)
		var one Artifact
		s.json("GET", "/v1/artifacts/"+files[0].ID, http.StatusOK, &one)
		if len(one.Moves) != 0 {
			t.Errorf("%q: moves %v", under, one.Moves)
		}
		if code, _ := s.do("POST", "/v1/artifacts/"+files[0].ID+"/move", `{"project":"natale"}`); code != http.StatusConflict {
			t.Errorf("%q: moved: %d", under, code)
		}
	}
}

// Audit 13/12: a work's folder that is a project's, or holds one, is a
// workspace: it moves nowhere.
func TestNoMoveOfAWorkspace(t *testing.T) {
	for name, set := range map[string]func(work string, folders map[string]string){
		"a project's":    func(work string, f map[string]string) { f["shared"] = work },
		"holding one":    func(work string, f map[string]string) { f["inner"] = filepath.Join(work, "sub") },
		"a project's, 2": func(work string, f map[string]string) { f["a"], f["b"] = work, work },
		// audit 13/12: archived, it is still its project's place
		"an archived project's": func(work string, f map[string]string) { f["old"] = work },
		"holding an archived":   func(work string, f map[string]string) { f["oldinner"] = filepath.Join(work, "sub") },
	} {
		s, folders := projectsAPI(t)
		files := s.site("cafe")
		set(filepath.Dir(files[0].Path), folders)
		var one Artifact
		s.json("GET", "/v1/artifacts/"+files[0].ID, http.StatusOK, &one)
		if len(one.Moves) != 0 {
			t.Errorf("%s: moves %v", name, one.Moves)
		}
		if code, _ := s.do("POST", "/v1/artifacts/"+files[0].ID+"/move", `{"project":"natale"}`); code != http.StatusConflict {
			t.Errorf("%s: moved: %d", name, code)
		}
	}
}

// Two projects of one folder: its artifacts are always the same one's
// (audit 13/12: the map's order changed it from one request to the next).
func TestProjectAtIsSteady(t *testing.T) {
	folders := map[string]ProjectFolder{"zeta": {Dir: "/w/x"}, "alfa": {Dir: "/w/x"}, "beta": {Dir: "/w"}}
	for range 50 {
		if got := projectAt("/w/x/a.html", folders); got != "alfa" {
			t.Fatalf("got %q", got)
		}
	}
}

// A work whose chat is running moves when it is done: its agent may
// write there still (audit 13/12: the work split in two).
func TestNoMoveWhileItsChatRuns(t *testing.T) {
	var srv *Server
	ran := false
	folders := map[string]string{}
	s := artifactAPIWith(t, true, func(cfg *Config) {
		folders["natale"] = filepath.Join(cfg.Workdir, "Projects", "Natale")
		cfg.ProjectFolders = foldersOf(folders)
		cfg.Profiles = []Profile{approvalProfile(t, &srv, &ran, fake.Call("delete_file", `{}`), fake.Reply("ok"))}
	})
	srv = s.srv
	if err := os.MkdirAll(folders["natale"], 0o700); err != nil {
		t.Fatal(err)
	}
	files := s.site("cafe")
	run := s.start(`{"profile":"default","conversation":"chat1","input":"x"}`)
	snap := s.until(run.ID, func(x Snapshot) bool { return x.State == Waiting })
	if code, _ := s.do("POST", "/v1/artifacts/"+files[0].ID+"/move", `{"project":"natale"}`); code != http.StatusConflict {
		t.Errorf("moved while running: %d", code)
	}
	s.do("POST", "/v1/runs/"+run.ID+"/approvals/"+snap.Pending[0].ID, `{"allow":true}`)
	s.until(run.ID, func(x Snapshot) bool { return x.State == Completed })
	if code, body := s.do("POST", "/v1/artifacts/"+files[0].ID+"/move", `{"project":"natale"}`); code != http.StatusOK {
		t.Errorf("done, not moved: %d %s", code, body)
	}
}

// An archived project is no place to move into (13/12).
func TestNoMoveIntoAnArchivedProject(t *testing.T) {
	s, folders := projectsAPI(t)
	folders["oldnatale"] = folders["natale"] + " old"
	if err := os.MkdirAll(folders["oldnatale"], 0o700); err != nil {
		t.Fatal(err)
	}
	files := s.site("cafe")
	var one Artifact
	s.json("GET", "/v1/artifacts/"+files[0].ID, http.StatusOK, &one)
	if !slices.Equal(one.Moves, []string{"natale"}) {
		t.Fatalf("moves %v", one.Moves)
	}
	if code, _ := s.do("POST", "/v1/artifacts/"+files[0].ID+"/move", `{"project":"oldnatale"}`); code != http.StatusConflict {
		t.Errorf("into an archived one: %d", code)
	}
}

// Audit 13/12: a work's own .git, moved into a project kept in git, goes
// to the trash (the project's repository keeps its files from then on:
// git keeps no repository in another); into a folder of no repository,
// it stays.
func TestOwnHistoryToTheTrash(t *testing.T) {
	for _, repo := range []bool{true, false} {
		s, folders := projectsAPI(t)
		if repo {
			if err := os.Mkdir(filepath.Join(folders["natale"], ".git"), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		files := s.site("cafe")
		own := filepath.Join(filepath.Dir(files[0].Path), ".git")
		if err := os.Mkdir(own, 0o700); err != nil {
			t.Fatal(err)
		}
		if code, body := s.do("POST", "/v1/artifacts/"+files[0].ID+"/move", `{"project":"natale"}`); code != http.StatusOK {
			t.Fatalf("move: %d %s", code, body)
		}
		moved := filepath.Join(folders["natale"], "cafe", ".git")
		trashed := slices.Contains(s.deleted, moved)
		_, err := os.Lstat(moved)
		if trashed != repo || os.IsNotExist(err) != repo {
			t.Errorf("project in git %v: trashed %v, there %v", repo, trashed, err == nil)
		}
	}
}

// 16/12: a work with its style and script in folders of their own moves
// whole from any file of it, each file at its place in the work.
func TestAWorkOfFoldersMoves(t *testing.T) {
	s, folders := projectsAPI(t)
	files := s.boilerplate("cafe")
	var moved Artifact
	code, body := s.do("POST", "/v1/artifacts/"+files[1].ID+"/move", `{"project":"natale"}`)
	if code != http.StatusOK || json.Unmarshal([]byte(body), &moved) != nil {
		t.Fatalf("move: %d %s", code, body)
	}
	to := filepath.Join(folders["natale"], "cafe")
	if moved.Path != filepath.Join(to, "css", "style.css") || moved.Named() != "Café" {
		t.Fatalf("moved: %+v", moved)
	}
	for _, f := range []string{"index.html", "css/style.css", "js/main.js", "foto.png"} {
		if _, err := os.Stat(filepath.Join(to, filepath.FromSlash(f))); err != nil {
			t.Errorf("%s not moved: %v", f, err)
		}
	}
	if got := s.listedArtifacts("project=natale"); got != "1 Café:web" {
		t.Errorf("one work there: %s", got)
	}
}
