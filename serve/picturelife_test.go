// picturelife_test.go: a site keeps its photo, a drawing is a work
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

// A site's picture renamed from the chat: its page still shows it.
func TestASitePhotoRenamed(t *testing.T) {
	s := artifactAPI(t, true)
	files := s.site("cafe")
	if err := os.WriteFile(files[0].Path, []byte(`<img src="foto.png">`), 0o600); err != nil {
		t.Fatal(err)
	}
	view := func() bool {
		_, page := s.do("GET", "/v1/artifacts/"+files[0].ID+"/content?view", "")
		return strings.Contains(page, "data:image/png")
	}
	if !view() {
		t.Fatal("not shown before")
	}
	code, out := s.do("PATCH", "/v1/artifacts/"+files[3].ID, `{"title":"Facciata"}`)
	if !view() {
		t.Errorf("rename answered %d %s: the page has lost its picture", code, out)
	}
}

// A drawing in SVG alone in its work is in the library or in the gallery.
func TestADrawingAloneIsInTheLibrary(t *testing.T) {
	s := artifactAPI(t, true)
	dir := filepath.Join(s.dir, "logo")
	_ = os.Mkdir(dir, 0o700)
	p := filepath.Join(dir, "logo.svg")
	data := `<svg xmlns="http://www.w3.org/2000/svg"/>`
	_ = os.WriteFile(p, []byte(data), 0o600)
	if err := s.arts.StartWork(t.Context(), dir, "Logo"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.arts.Add(t.Context(), artifact.Artifact{Path: p, Kind: artifact.SVG, Title: "Logo", MediaType: "image/svg+xml", Scope: "chat1", Size: int64(len(data)), SHA256: strings.Repeat("a", 64)}); err != nil {
		t.Fatal(err)
	}
	if got := s.listedArtifacts(""); !strings.Contains(got, "Logo") {
		t.Errorf("library: %q", got)
	}
}

func (s *artifactServer) mediaRow(name, chat string) artifact.Artifact {
	s.t.Helper()
	p := filepath.Join(s.dir, MediaFolder, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		s.t.Fatal(err)
	}
	a, err := s.arts.Add(s.t.Context(), artifact.Artifact{Path: p, Kind: artifact.Image, Title: "Gatto", MediaType: "image/png", Scope: chat, Size: 1, SHA256: strings.Repeat("b", 64)})
	if err != nil {
		s.t.Fatal(err)
	}
	return a
}

// The agent that goes on in a project is told where its images are.
func TestGoingOnTellsOfTheImages(t *testing.T) {
	g := newGoOn(t, fake.New(fake.Call("go", `{"project":"natale","then":"put the cat in the flyer"}`)), fake.New(fake.Reply("ok")))
	g.mediaRow("gatto-123456.png", "chat1")
	run := g.start(`{"profile":"default","conversation":"chat1","input":"go to Natale and put the cat in the flyer"}`)
	g.until(run.ID, over)
	if !exists(filepath.Join(g.folders["natale"], MediaFolder, "gatto-123456.png")) {
		t.Fatal("not moved")
	}
	if said := g.lastSaid(1).Text(); !strings.Contains(said, "Gatto") && !strings.Contains(said, "gatto-123456.png") {
		t.Errorf("told %q", said)
	}
}

// A chat with images alone moved: the answer says they went.
func TestAMoveSaysTheImages(t *testing.T) {
	s, _, _, _ := chatMoveAPI(t)
	s.mediaRow("gatto-123456.png", "chat1")
	_, out := s.move("chat1", "natale")
	for _, m := range out.Moved {
		if m.Title == "Gatto" {
			return
		}
	}
	t.Errorf("%+v", out)
}

// The site in a person's folder (no work is started there).
func TestAPhotoOfASiteInAFolder(t *testing.T) {
	s := artifactAPI(t, true)
	files := s.loose("cafe")
	if err := os.WriteFile(files[0].Path, []byte(`<img src="foto.png">`), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out := s.do("PATCH", "/v1/artifacts/"+files[3].ID, `{"title":"Facciata"}`)
	if !exists(files[3].Path) {
		t.Errorf("rename answered %d %s: the page's foto.png is gone", code, out)
	}
}

// Two chats have one image: one moved, it stays where the other has it.
func TestAnImageOfTwoChatsStays(t *testing.T) {
	s, _, _, _ := chatMoveAPI(t)
	a := s.mediaRow("gatto-123456.png", "chat1")
	s.mediaRow("gatto-123456.png", "chat2")
	_, out := s.move("chat1", "repo")
	if !exists(a.Path) {
		t.Errorf("chat2, of no project, has lost its image: %+v", out)
	}
}

// moveImage rejects a symlink Media folder in place and never moves files
// outside the destination place.
func TestMoveImageRejectsSymlinkMedia(t *testing.T) {
	s, folders, _, _ := chatMoveAPI(t)
	repo := folders["repo"]
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(repo, MediaFolder)); err != nil {
		t.Skip("no symlinks:", err)
	}
	a := s.mediaRow("gatto-123456.png", "chat1")
	_, out := s.move("chat1", "repo")
	if !exists(a.Path) {
		t.Fatalf("image moved through symlink Media folder: %+v", out)
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatalf("file escaped to outside dir: %v", entries)
	}
	if len(out.Kept) != 1 || out.Kept[0].Reason != keptFailed {
		t.Fatalf("expected keptFailed, got %+v", out.Kept)
	}
}

// moveImages reports keptExists when the destination file already exists.
func TestMoveImagesReportsKeptExists(t *testing.T) {
	s, folders, _, _ := chatMoveAPI(t)
	repo := folders["repo"]
	a := s.mediaRow("gatto-123456.png", "chat1")
	mediaDir := filepath.Join(repo, MediaFolder)
	if err := os.MkdirAll(mediaDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mediaDir, "gatto-123456.png"), []byte("existing"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, out := s.move("chat1", "repo")
	if !exists(a.Path) {
		t.Fatalf("source image should stay when target exists: %+v", out)
	}
	if len(out.Kept) != 1 || out.Kept[0].Reason != keptExists {
		t.Fatalf("expected keptExists, got %+v", out.Kept)
	}
}

// othersToo returns true when another running chat has the image open in Tabs.
func TestOthersTooChecksOpenTabs(t *testing.T) {
	s, _, _, _ := chatMoveAPI(t)
	a := s.mediaRow("gatto-123456.png", "chat1")
	s.srv.mu.Lock()
	s.srv.runs["r-other"] = &job{conversation: "chat2", open: Open{Tabs: []string{a.ID}}}
	s.srv.mu.Unlock()
	if !s.srv.othersToo(t.Context(), "chat1", a) {
		t.Fatal("expected othersToo true when another running chat has image in Tabs")
	}
}

// folderTo refuses renaming a work inside Projects/<proj> to Media.
func TestFolderToReservesMediaInProject(t *testing.T) {
	s, _, _, _ := chatMoveAPI(t)
	projWork := filepath.Join(s.srv.cfg.Workdir, projectsDir, "natale", "sito")
	if err := os.MkdirAll(projWork, 0o750); err != nil {
		t.Fatal(err)
	}
	if _, err := s.srv.folderTo(projWork, MediaFolder); err == nil {
		t.Fatal("expected folderTo to refuse Media inside project folder")
	}
}
