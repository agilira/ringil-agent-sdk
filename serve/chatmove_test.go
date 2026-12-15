// chatmove_test.go: a chat moved into a project or a workspace, with its works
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
	"testing"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/gallery"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

// chatMoveAPI is projectsAPI with a gallery, and chat1 stored (a run of
// it done: its page.html, alone in the working folder) with a work of
// its own there, cafe (four files, a picture among them).
func chatMoveAPI(t *testing.T) (*artifactServer, map[string]string, *gallery.Local, []artifact.Artifact) {
	t.Helper()
	gal, err := gallery.NewLocal(filepath.Join(t.TempDir(), "gallery"))
	if err != nil {
		t.Fatal(err)
	}
	folders := map[string]string{}
	s := artifactAPIWith(t, true, func(cfg *Config) {
		folders["natale"] = filepath.Join(cfg.Workdir, "Projects", "Natale")
		folders["repo"], _ = filepath.EvalSymlinks(t.TempDir())
		folders["oldnatale"] = filepath.Join(cfg.Workdir, "Projects", "Vecchio")
		cfg.ProjectFolders = foldersOf(folders)
		cfg.Gallery = gal
	})
	for _, d := range []string{folders["natale"], folders["oldnatale"]} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	run := s.start(`{"profile":"default","conversation":"chat1","input":"x"}`)
	s.until(run.ID, func(x Snapshot) bool { return x.State == Completed })
	return s, folders, gal, s.site("cafe")
}

// move is POST /v1/conversations/{id}/move into project: its code and
// what it did.
func (s *artifactServer) move(id, project string) (int, ConversationMoved) {
	s.t.Helper()
	code, body := s.do("POST", "/v1/conversations/"+id+"/move", `{"project":"`+project+`"}`)
	var out ConversationMoved
	if code == http.StatusOK {
		if err := json.Unmarshal([]byte(body), &out); err != nil {
			s.t.Fatalf("%s: %v", body, err)
		}
	}
	return code, out
}

// projectOf is the project chat id is on, as the API lists it.
func (s *artifactServer) projectOf(id string) string {
	s.t.Helper()
	var c ConversationInfo
	s.json("GET", "/v1/conversations/"+id, http.StatusOK, &c)
	return c.Project
}

// 16/12, Antonio: a chat moved into a project takes what it made with
// it: its work, whole (the picture in it too: the page finds it), its
// title, the gallery's item saved from a file of it pointing at the file
// where it is now; a file alone in the working folder stays.
func TestChatMovedWithItsWorks(t *testing.T) {
	s, folders, gal, files := chatMoveAPI(t)
	pic := files[3]
	it := kept(t, gal, pic)
	code, out := s.move("chat1", "natale")
	to := filepath.Join(folders["natale"], "cafe")
	assertMovedOne(t, code, out, MovedWork{"Café", to}, len(files))
	assertFilesIn(t, files, to)
	if got, _ := gal.Get(context.Background(), it.ID); got.From != out.IDs[pic.ID] || got.From == "" {
		t.Errorf("gallery's item from %q, the picture now %q", got.From, out.IDs[pic.ID])
	}
	if _, err := os.Stat(filepath.Join(s.dir, "page.html")); err != nil || s.projectOf("chat1") != "natale" {
		t.Errorf("the file alone moved (%v), or the chat on %q", err, s.projectOf("chat1"))
	}
}

// kept saves pic, made a real picture, in the gallery: its item.
func kept(t *testing.T, gal *gallery.Local, pic artifact.Artifact) gallery.Item {
	t.Helper()
	if err := os.WriteFile(pic.Path, pngBytes(t, 2, 2), 0o600); err != nil {
		t.Fatal(err)
	}
	it, _, err := gal.Save(context.Background(), pic, gallery.Meta{})
	if err != nil {
		t.Fatal(err)
	}
	return it
}

// assertMovedOne: the move answered 200, one work moved, as want, none
// kept, files new IDs.
func assertMovedOne(t *testing.T, code int, out ConversationMoved, want MovedWork, files int) {
	t.Helper()
	if code != http.StatusOK || len(out.Moved) != 1 || out.Moved[0] != want || len(out.Kept) != 0 || len(out.IDs) != files {
		t.Fatalf("%d %+v", code, out)
	}
}

// assertFilesIn: every file of files is in the folder to, by its name.
func assertFilesIn(t *testing.T, files []artifact.Artifact, to string) {
	t.Helper()
	for _, f := range files {
		if _, err := os.Stat(filepath.Join(to, filepath.Base(f.Path))); err != nil {
			t.Errorf("%s not moved: %v", f.Path, err)
		}
	}
}

// Into a folder of the person's (a workspace), a work goes as it is
// named, its chat with it.
func TestChatMovedIntoAWorkspace(t *testing.T) {
	s, folders, _, files := chatMoveAPI(t)
	to := filepath.Join(folders["repo"], "cafe")
	if code, out := s.move("chat1", "repo"); code != http.StatusOK || len(out.Moved) != 1 || out.Moved[0].Folder != to {
		t.Fatalf("%d %+v", code, out)
	}
	assertFilesIn(t, files, to)
	if p := s.projectOf("chat1"); p != "repo" {
		t.Errorf("chat on %q", p)
	}
}

// The folder of the person's has one of that name: that work stays where
// it was, said by its title and why; the chat moves all the same.
func TestChatMovedNeverOverTheirs(t *testing.T) {
	s, folders, _, files := chatMoveAPI(t)
	if err := os.Mkdir(filepath.Join(folders["repo"], "cafe"), 0o700); err != nil {
		t.Fatal(err)
	}
	code, out := s.move("chat1", "repo")
	if code != http.StatusOK || len(out.Moved) != 0 || len(out.Kept) != 1 || out.Kept[0] != (KeptWork{"Café", filepath.Dir(files[0].Path), keptExists}) {
		t.Fatalf("%d %+v", code, out)
	}
	if _, err := os.Stat(files[0].Path); err != nil || s.projectOf("chat1") != "repo" {
		t.Errorf("not where it was: %v, chat on %q", err, s.projectOf("chat1"))
	}
}

// Into a project Ringil keeps, a name taken goes beside it, as a work's
// own move.
func TestChatMovedBesideATakenName(t *testing.T) {
	s, folders, _, _ := chatMoveAPI(t)
	if err := os.Mkdir(filepath.Join(folders["natale"], "cafe"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, out := s.move("chat1", "natale"); len(out.Moved) != 1 || out.Moved[0].Folder != filepath.Join(folders["natale"], "cafe-2") {
		t.Errorf("%+v", out)
	}
}

// Nothing moves with no project named, into an archived one, or for a
// chat that is not there; the chat stays where it was.
func TestChatMoveRefused(t *testing.T) {
	s, _, _, files := chatMoveAPI(t)
	for _, c := range []struct {
		id, project string
		code        int
	}{{"chat1", "", http.StatusBadRequest}, {"chat1", "oldnatale", http.StatusBadRequest}, {"nochat", "natale", http.StatusNotFound}} {
		if code, _ := s.move(c.id, c.project); code != c.code {
			t.Errorf("%s into %q: %d", c.id, c.project, code)
		}
	}
	if _, err := os.Stat(files[0].Path); err != nil || s.projectOf("chat1") != "" {
		t.Errorf("moved: %v %q", err, s.projectOf("chat1"))
	}
}

// A chat working moves when it is done: its agent may write in its
// works still.
func TestNoChatMoveWhileItRuns(t *testing.T) {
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
	if code, _ := s.move("chat1", "natale"); code != http.StatusConflict {
		t.Errorf("moved while running: %d", code)
	}
	s.do("POST", "/v1/runs/"+run.ID+"/approvals/"+snap.Pending[0].ID, `{"allow":true}`)
	s.until(run.ID, func(x Snapshot) bool { return x.State == Completed })
	if code, out := s.move("chat1", "natale"); code != http.StatusOK || len(out.Moved) != 1 {
		t.Errorf("done, not moved: %d %+v", code, out)
	}
	if _, err := os.Stat(files[0].Path); !os.IsNotExist(err) {
		t.Errorf("still there: %v", err)
	}
}
