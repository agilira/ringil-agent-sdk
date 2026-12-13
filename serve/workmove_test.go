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
	"testing"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

// projectsAPI is an artifact server with two projects: natale, a folder
// Ringil keeps (Projects/Natale), and repo, a folder of the person's (a
// workspace, never moved into).
func projectsAPI(t *testing.T) (*artifactServer, map[string]string) {
	t.Helper()
	folders := map[string]string{}
	s := artifactAPIWith(t, true, func(cfg *Config) {
		folders["natale"] = filepath.Join(cfg.Workdir, "Projects", "Natale")
		folders["repo"], _ = filepath.EvalSymlinks(t.TempDir())
		cfg.ProjectFolders = func(context.Context) (map[string]string, error) { return folders, nil }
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
	var one Artifact
	s.json("GET", "/v1/artifacts/"+files[0].ID, http.StatusOK, &one)
	if !slices.Equal(one.Moves, []string{"natale"}) || one.Project != "" {
		t.Fatalf("moves: %+v %q", one.Moves, one.Project)
	}
	if code, _ := s.do("PATCH", "/v1/artifacts/"+files[1].ID, `{"title":"Café des Amis"}`); code != http.StatusOK {
		t.Fatalf("rename: %d", code)
	}
	for _, to := range []string{"repo", "nope", ""} {
		if code, _ := s.do("POST", "/v1/artifacts/"+files[0].ID+"/move", `{"project":"`+to+`"}`); code != http.StatusConflict {
			t.Errorf("into %q: %d", to, code)
		}
	}
	// a folder of the same name there already: beside it, never into it
	if err := os.MkdirAll(filepath.Join(folders["natale"], "cafe"), 0o700); err != nil {
		t.Fatal(err)
	}
	var moved Artifact
	code, body := s.do("POST", "/v1/artifacts/"+files[1].ID+"/move", `{"project":"natale"}`)
	if code != http.StatusOK || json.Unmarshal([]byte(body), &moved) != nil {
		t.Fatalf("move: %d %s", code, body)
	}
	to := filepath.Join(folders["natale"], "cafe-2")
	assertWorkMoved(t, s, files, to, moved)
}

func assertWorkMoved(t *testing.T, s *artifactServer, files []artifact.Artifact, to string, moved Artifact) {
	t.Helper()
	if !slices.Equal([]string{moved.Path, moved.Project, moved.Named()}, []string{filepath.Join(to, "style.css"), "natale", "Café des Amis"}) ||
		len(moved.Moves) != 0 || moved.ID == files[1].ID {
		t.Fatalf("moved: %+v", moved)
	}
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

// Audit 13/12: a work's folder that is a project's, holds one, or is a
// repository (its own .git) is a workspace: it moves nowhere.
func TestNoMoveOfAWorkspace(t *testing.T) {
	for name, set := range map[string]func(work string, folders map[string]string){
		"a project's":    func(work string, f map[string]string) { f["shared"] = work },
		"holding one":    func(work string, f map[string]string) { f["inner"] = filepath.Join(work, "sub") },
		"a repository":   func(work string, _ map[string]string) { _ = os.Mkdir(filepath.Join(work, ".git"), 0o700) },
		"a project's, 2": func(work string, f map[string]string) { f["a"], f["b"] = work, work },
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
	folders := map[string]string{"zeta": "/w/x", "alfa": "/w/x", "beta": "/w"}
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
		cfg.ProjectFolders = func(context.Context) (map[string]string, error) { return folders, nil }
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
