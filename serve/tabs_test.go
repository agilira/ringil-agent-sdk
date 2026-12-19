// tabs_test.go: a work's tab made, renamed, deleted from the app (T2)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/revision"
)

// tabServer is a server keeping documents' steps, deleting to a trash
// (artifactServer.withLocalOps), with a book: Capitolo 1 and Capitolo
// 2, documents of the work Libro (a folder), of chat1.
type tabServer struct {
	*artifactServer
	shelf *revision.Shelf
	dir   string // the book's folder
	book  []artifact.Artifact
}

// tabAPI is a tabServer; set, if any, changes its Config (the store
// over the test's own, the projects' folders).
func tabAPI(t *testing.T, set func(cfg *Config)) *tabServer {
	t.Helper()
	shelf, err := revision.Open(filepath.Join(t.TempDir(), "revisions"))
	if err != nil {
		t.Fatal(err)
	}
	s := artifactAPIWith(t, true, func(cfg *Config) {
		cfg.Revisions = shelf
		if set != nil {
			set(cfg)
		}
	})
	ts := &tabServer{artifactServer: s, shelf: shelf, dir: filepath.Join(s.dir, "libro")}
	if err := os.MkdirAll(ts.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	ts.book = []artifact.Artifact{ts.doc("chat1", "Capitolo 1.md", "# Uno\n"), ts.doc("chat1", "Capitolo 2.md", "# Due\n")}
	if err := s.arts.StartWork(context.Background(), ts.dir, "Libro"); err != nil {
		t.Fatal(err)
	}
	return ts
}

// doc writes name in the book's folder and lists it in chat, titled as
// its name says.
func (s *tabServer) doc(chat, name, text string) artifact.Artifact {
	s.t.Helper()
	return s.docAt(chat, filepath.Join(s.dir, name), text)
}

// docAt writes the document path and lists it in chat.
func (s *tabServer) docAt(chat, path, text string) artifact.Artifact {
	s.t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		s.t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(text))
	a, err := s.arts.Add(context.Background(), artifact.Artifact{
		Path: path, Title: strings.TrimSuffix(filepath.Base(path), ".md"), Kind: artifact.Markdown, MediaType: "text/markdown",
		Scope: chat, Size: int64(len(text)), SHA256: hex.EncodeToString(sum[:]),
	})
	if err != nil {
		s.t.Fatal(err)
	}
	return a
}

// plus presses «+» on the tab id, the new one titled title.
func (s *tabServer) plus(id, title string) (int, Artifact) {
	s.t.Helper()
	in, _ := json.Marshal(map[string]string{"title": title})
	code, body := s.do("POST", "/v1/artifacts/"+id+"/documents", string(in))
	var got Artifact
	if code == http.StatusCreated {
		if err := json.Unmarshal([]byte(body), &got); err != nil {
			s.t.Fatal(err)
		}
	}
	return code, got
}

// renameTab renames the tab id alone, its file with it.
func (s *tabServer) renameTab(id, title string) (int, Artifact) {
	s.t.Helper()
	in, _ := json.Marshal(map[string]string{"title": title})
	code, body := s.do("PATCH", "/v1/artifacts/"+id+"?only=file", string(in))
	var got Artifact
	if code == http.StatusOK {
		if err := json.Unmarshal([]byte(body), &got); err != nil {
			s.t.Fatal(err)
		}
	}
	return code, got
}

// rows are the rows at path, every chat's.
func (s *tabServer) rows(path string) []artifact.Artifact {
	s.t.Helper()
	all, err := s.arts.List(context.Background(), "")
	if err != nil {
		s.t.Fatal(err)
	}
	return slices.DeleteFunc(all, func(a artifact.Artifact) bool { return a.Path != path })
}

// names are the files in the book's folder.
func (s *tabServer) names() []string {
	s.t.Helper()
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		s.t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

// save writes text as the person's step of a.
func (s *tabServer) save(a artifact.Artifact, text string) {
	s.t.Helper()
	resp := s.raw("GET", "/v1/artifacts/"+a.ID+"/content", "Authorization", "Bearer "+token)
	_ = body(resp)
	if code, out := s.do("PUT", "/v1/artifacts/"+a.ID+"/content", text, "Content-Type", "text/markdown; charset=utf-8", "If-Match", resp.Header.Get("ETag")); code != http.StatusOK {
		s.t.Fatalf("save: %d %s", code, out)
	}
}

// steps are how many steps the document at path keeps.
func (s *tabServer) steps(path string) int {
	s.t.Helper()
	steps, _, err := s.shelf.Steps(revision.KeyOf(path))
	if err != nil {
		s.t.Fatal(err)
	}
	return len(steps)
}

// listedWork is the work of the row id as GET says it.
func (s *tabServer) listedWork(id string) *Work {
	s.t.Helper()
	var a Artifact
	s.json("GET", "/v1/artifacts/"+id, http.StatusOK, &a)
	return a.Work
}

// T2 #1: «+» on a folder's work's tab makes an empty document in its
// folder, named as its title, of the tab's chat and work.
func TestPlusMakesADocumentInTheWork(t *testing.T) {
	s := tabAPI(t, nil)
	code, got := s.plus(s.book[0].ID, "Senza titolo")
	want := filepath.Join(s.dir, "Senza titolo.md")
	if code != http.StatusCreated || !slices.Equal([]string{got.Path, got.Title, got.Scope, got.Kind}, []string{want, "Senza titolo", "chat1", artifact.Markdown}) {
		t.Fatalf("%d %+v", code, got.Artifact)
	}
	if got.Work == nil || !reflect.DeepEqual(*got.Work, Work{ID: artifact.FolderID(s.dir), Dir: s.dir, Title: "Libro", Files: 3}) {
		t.Fatalf("%+v", got.Work)
	}
	if data, err := os.ReadFile(want); err != nil || len(data) != 0 {
		t.Fatalf("%q %v", data, err)
	}
}

// T2 #4, #5: a name taken, by a file listed or not, is never written
// over: the next free; two «+» at once make two.
func TestPlusTakesNoName(t *testing.T) {
	s := tabAPI(t, nil)
	if err := os.WriteFile(filepath.Join(s.dir, "Senza titolo.md"), []byte("mio"), 0o600); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	got := make([]Artifact, 2)
	for i := range got {
		wg.Go(func() {
			code, a := s.plus(s.book[0].ID, "Senza titolo")
			if code != http.StatusCreated {
				t.Errorf("%d", code)
			}
			got[i] = a
		})
	}
	wg.Wait()
	paths := []string{filepath.Base(got[0].Path), filepath.Base(got[1].Path)}
	slices.Sort(paths)
	if !slices.Equal(paths, []string{"Senza titolo 2.md", "Senza titolo 3.md"}) {
		t.Fatalf("%v", paths)
	}
	if data, _ := os.ReadFile(filepath.Join(s.dir, "Senza titolo.md")); string(data) != "mio" {
		t.Fatalf("written over: %q", data)
	}
	if w := s.listedWork(s.book[0].ID); w.Files != 4 {
		t.Fatalf("%+v", w)
	}
}

// T2 #2: «+» on a set's tab: beside it, in the set.
func TestPlusInASet(t *testing.T) {
	s := tabAPI(t, nil)
	dir := filepath.Join(s.dir, "..", "candidatura")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	cv, letter := s.docAt("chat1", filepath.Join(dir, "cv.md"), "cv"), s.docAt("chat1", filepath.Join(dir, "lettera.md"), "l")
	w, err := s.arts.Gather(context.Background(), "Candidatura", cv.Path, letter.Path)
	if err != nil {
		t.Fatal(err)
	}
	code, got := s.plus(letter.ID, "Senza titolo")
	if code != http.StatusCreated || filepath.Dir(got.Path) != filepath.Clean(dir) {
		t.Fatalf("%d %+v", code, got.Artifact)
	}
	if got.Work == nil || got.Work.ID != w.ID || got.Work.Files != 3 {
		t.Fatalf("%+v", got.Work)
	}
}

// T2 #3: «+» on a document of no work: the two are a set, its title the
// document's.
func TestPlusMakesASet(t *testing.T) {
	s := tabAPI(t, nil)
	alone := s.docAt("chat1", filepath.Join(s.artifactServer.dir, "Preventivo.md"), "# Preventivo\n")
	code, got := s.plus(alone.ID, "Senza titolo")
	if code != http.StatusCreated || got.Work == nil || got.Work.Title != "Preventivo" || got.Work.Dir != "" {
		t.Fatalf("%d %+v", code, got.Work)
	}
	if w := s.listedWork(alone.ID); w == nil || w.ID != got.Work.ID || w.Files != 2 {
		t.Fatalf("%+v", w)
	}
}

// T2 #6, #7: refused, nothing written: no title, one of nothing a name
// keeps, beside a picture, beside a document gone, beside nothing; a
// title is a name in the folder, never a way out of it.
func TestPlusRefuses(t *testing.T) {
	s := tabAPI(t, nil)
	pic := s.files("foto", "a.html", "a.css", "a.js")[3]
	gone := s.doc("chat1", "Via.md", "via")
	if err := os.Remove(gone.Path); err != nil {
		t.Fatal(err)
	}
	before := s.names()
	for _, c := range []struct {
		id, title string
		code      int
	}{
		{s.book[0].ID, "", http.StatusBadRequest},
		{s.book[0].ID, ":*?", http.StatusBadRequest},
		{pic.ID, "Senza titolo", http.StatusBadRequest},
		{gone.ID, "Senza titolo", http.StatusNotFound},
		{"nessuno", "Senza titolo", http.StatusNotFound},
	} {
		if code, _ := s.plus(c.id, c.title); code != c.code {
			t.Errorf("%q beside %s: %d, want %d", c.title, c.id, code, c.code)
		}
	}
	if !slices.Equal(s.names(), before) {
		t.Fatalf("written: %v", s.names())
	}
	code, got := s.plus(s.book[0].ID, "../../fuori")
	if code != http.StatusCreated || got.Path != filepath.Join(s.dir, "fuori.md") {
		t.Fatalf("%d %s", code, got.Path)
	}
}

// racing is a store whose AddBeside and MoveFile run before first (a
// request of another meanwhile), or fail.
type racing struct {
	*artifact.Local
	before func()
	fails  bool
	called bool // AddBeside or MoveFile was asked
}

func (r *racing) AddBeside(ctx context.Context, a artifact.Artifact, anchor string) (artifact.Artifact, error) {
	r.called = true
	if r.before != nil {
		r.before()
	}
	return r.Local.AddBeside(ctx, a, anchor)
}

func (r *racing) MoveFile(ctx context.Context, from, to, title string) (map[string]string, error) {
	r.called = true
	if r.fails {
		return nil, os.ErrPermission
	}
	return r.Local.MoveFile(ctx, from, to, title)
}

// over puts r over cfg's store.
func (r *racing) over(cfg *Config) {
	r.Local = cfg.Artifacts.(*artifact.Local)
	cfg.Artifacts = r
}

// T2 #9, #11: the tab's work deleted between the file made and listed:
// 404, the file made gone, nothing listed.
func TestPlusOnAWorkDeletedMeanwhile(t *testing.T) {
	race := &racing{}
	s := tabAPI(t, race.over)
	race.before = func() {
		for _, a := range s.book {
			if err := race.Local.Remove(context.Background(), a.ID); err != nil {
				t.Error(err)
			}
		}
	}
	before := s.names()
	if code, _ := s.plus(s.book[0].ID, "Senza titolo"); code != http.StatusNotFound || !race.called {
		t.Fatalf("%d, the store asked: %v", code, race.called)
	}
	if !slices.Equal(s.names(), before) {
		t.Fatalf("the file made stays: %v", s.names())
	}
	if rows := s.rows(filepath.Join(s.dir, "Senza titolo.md")); len(rows) != 0 {
		t.Fatalf("listed: %+v", rows)
	}
}

// T2 #10: «+» after the work moved into a project makes the document in
// its new folder (a move and a «+» are one after the other).
func TestPlusAfterAMove(t *testing.T) {
	var natale string
	s := tabAPI(t, func(cfg *Config) {
		natale = filepath.Join(cfg.Workdir, "Projects", "Natale")
		cfg.ProjectFolders = foldersOf(map[string]string{"natale": natale})
	})
	if err := os.MkdirAll(natale, 0o700); err != nil {
		t.Fatal(err)
	}
	code, body := s.do("POST", "/v1/artifacts/"+s.book[0].ID+"/move", `{"project":"natale"}`)
	var moved Artifact
	if code != http.StatusOK || json.Unmarshal([]byte(body), &moved) != nil {
		t.Fatalf("move: %d %s", code, body)
	}
	code, got := s.plus(moved.ID, "Senza titolo")
	if code != http.StatusCreated || got.Path != filepath.Join(natale, "libro", "Senza titolo.md") {
		t.Fatalf("%d %s", code, got.Path)
	}
}

// renamedTab is a book whose Capitolo 1, of chat1 and chat2, its style
// beside it, a step of the person's, was renamed Inizio from chat1's.
type renamedTab struct {
	*tabServer
	one    artifact.Artifact // chat1's, before
	got    Artifact          // as the rename answered
	before int               // its steps, before
	to     string
}

func renameTabOfTwoChats(t *testing.T) renamedTab {
	t.Helper()
	s := tabAPI(t, nil)
	r := renamedTab{tabServer: s, one: s.book[0], to: filepath.Join(s.dir, "Inizio.md")}
	s.doc("chat2", "Capitolo 1.md", "# Uno\n")
	if err := os.WriteFile(filepath.Join(s.dir, "Capitolo 1.style.json"), []byte(`{"page":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s.save(r.one, "# Uno, scritto\n")
	r.before = s.steps(r.one.Path)
	var code int
	if code, r.got = s.renameTab(r.one.ID, "Inizio"); code != http.StatusOK {
		t.Fatalf("%d", code)
	}
	return r
}

// T2 #12 (Antonio 18/12: a title changed renames the file): a tab
// renamed is its file renamed, as it was, its title its name, of its
// chat, a new ID (the old one is none).
func TestRenameATabRenamesItsFile(t *testing.T) {
	r := renameTabOfTwoChats(t)
	if !slices.Equal([]string{r.got.Path, r.got.Title, r.got.Scope}, []string{r.to, "Inizio", "chat1"}) || r.got.ID == r.one.ID {
		t.Fatalf("%+v", r.got.Artifact)
	}
	if data, err := os.ReadFile(r.to); err != nil || string(data) != "# Uno, scritto\n" {
		t.Fatalf("%q %v", data, err)
	}
	if code, _ := r.do("GET", "/v1/artifacts/"+r.one.ID, ""); code != http.StatusNotFound {
		t.Fatalf("the old ID: %d", code)
	}
	if len(r.got.Moved) != 2 || r.got.Moved[r.one.ID] != r.got.ID { // chat1's and chat2's rows
		t.Fatalf("moved: %v", r.got.Moved)
	}
}

// T2 #13c: its style goes with it: none left under the old name.
func TestRenameATabTakesItsStyle(t *testing.T) {
	r := renameTabOfTwoChats(t)
	if !slices.Equal(r.names(), []string{"Capitolo 2.md", "Inizio.md", "Inizio.style.json"}) {
		t.Fatalf("%v", r.names())
	}
}

// T2 #12: every chat's row of it follows, titled; its steps too; its
// work keeps its title and its count.
func TestRenameATabMovesItsRowsAndSteps(t *testing.T) {
	r := renameTabOfTwoChats(t)
	rows := r.rows(r.to)
	titles := []string{}
	for _, x := range rows {
		titles = append(titles, x.Title)
	}
	if !slices.Equal(titles, []string{"Inizio", "Inizio"}) || len(r.rows(r.one.Path)) != 0 {
		t.Fatalf("%+v", rows)
	}
	if r.steps(r.to) != r.before || r.steps(r.one.Path) != 0 {
		t.Fatalf("steps: %d %d, want %d", r.steps(r.to), r.steps(r.one.Path), r.before)
	}
	if w := r.listedWork(r.got.ID); w == nil || w.Title != "Libro" || w.Files != 2 {
		t.Fatalf("%+v", w)
	}
}

// T2 #13b, 19/12 (Antonio): renamed as another file of its folder is
// named, it is refused (ErrTaken, said by the name's field), both files
// as they were: never a « 2» unasked.
func TestRenameATabTakesNoName(t *testing.T) {
	s := tabAPI(t, nil)
	code, body := s.do("PATCH", "/v1/artifacts/"+s.book[0].ID+"?only=file", `{"title":"Capitolo 2"}`)
	if code != http.StatusConflict || !strings.Contains(body, string(ErrTaken)) {
		t.Fatalf("%d %s", code, body)
	}
	if !slices.Equal(s.names(), []string{"Capitolo 1.md", "Capitolo 2.md"}) {
		t.Fatalf("%v", s.names())
	}
	if data, _ := os.ReadFile(s.book[1].Path); string(data) != "# Due\n" {
		t.Fatalf("written over: %q", data)
	}
}

// T2 #13: a tab renamed to no name changes nothing; the same name is
// nothing to move.
func TestRenameATabNeedsAName(t *testing.T) {
	s := tabAPI(t, nil)
	before := s.names()
	for _, title := range []string{"", "  ", ":*?"} {
		if code, _ := s.renameTab(s.book[0].ID, title); code != http.StatusBadRequest {
			t.Errorf("%q: %d", title, code)
		}
	}
	if code, got := s.renameTab(s.book[0].ID, "Capitolo 1"); code != http.StatusOK || got.Path != s.book[0].Path || got.ID != s.book[0].ID {
		t.Fatalf("the same name: %d %+v", code, got.Artifact)
	}
	if !slices.Equal(s.names(), before) {
		t.Fatalf("%v", s.names())
	}
}

// T2 #13g: the rows not moved, the file is put back.
func TestRenameATabPutBack(t *testing.T) {
	race := &racing{fails: true}
	s := tabAPI(t, race.over)
	before := s.names()
	if code, _ := s.renameTab(s.book[0].ID, "Inizio"); code < 400 || !race.called {
		t.Fatalf("%d, the store asked: %v", code, race.called)
	}
	if !slices.Equal(s.names(), before) || len(s.rows(s.book[0].Path)) != 1 {
		t.Fatalf("not put back: %v", s.names())
	}
}

// T2 #13f (Antonio 18/12): a folder's work renamed renames its folder,
// its files' rows follow; a set's has none, its title alone changes
// (TestASetRenamed).
func TestRenameAWorkRenamesItsFolder(t *testing.T) {
	s := tabAPI(t, nil)
	code, body := s.do("PATCH", "/v1/artifacts/"+s.book[1].ID, `{"title":"Romanzo"}`)
	var got Artifact
	if code != http.StatusOK || json.Unmarshal([]byte(body), &got) != nil || got.Work == nil {
		t.Fatalf("%d %s", code, body)
	}
	to := filepath.Join(filepath.Dir(s.dir), "Romanzo")
	if got.Path != filepath.Join(to, "Capitolo 2.md") || !reflect.DeepEqual(*got.Work, Work{ID: artifact.FolderID(to), Dir: to, Title: "Romanzo", Files: 2}) {
		t.Fatalf("%+v %+v", got.Artifact, got.Work)
	}
	if _, err := os.Stat(s.dir); !os.IsNotExist(err) {
		t.Fatalf("the old folder: %v", err)
	}
	one := s.rowAt("chat1", filepath.Join(to, "Capitolo 1.md"))
	if !maps.Equal(got.Moved, map[string]string{s.book[0].ID: one.ID, s.book[1].ID: got.ID}) {
		t.Fatalf("moved %v", got.Moved)
	}
}

// T2 #14: a tab deleted deletes its file alone: its rows in every chat,
// its steps, its style; the work keeps the others.
func TestDeleteATab(t *testing.T) {
	s := tabAPI(t, nil)
	s.doc("chat1", "Capitolo 3.md", "# Tre\n")
	one := s.book[0]
	s.doc("chat2", "Capitolo 1.md", "# Uno\n")
	style := filepath.Join(s.dir, "Capitolo 1.style.json")
	if err := os.WriteFile(style, []byte(`{"page":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s.save(one, "# Uno, scritto\n")
	s.json("DELETE", "/v1/artifacts/"+one.ID+"?only=file", http.StatusNoContent, nil)
	if !slices.Equal(s.names(), []string{"Capitolo 2.md", "Capitolo 3.md"}) {
		t.Fatalf("%v", s.names())
	}
	if !slices.Contains(s.deleted, style) || len(s.rows(one.Path)) != 0 || s.steps(one.Path) != 0 {
		t.Fatalf("deleted %v, rows %d, steps %d", s.deleted, len(s.rows(one.Path)), s.steps(one.Path))
	}
	if w := s.listedWork(s.book[1].ID); w == nil || w.Title != "Libro" || w.Files != 2 {
		t.Fatalf("%+v", w)
	}
}

// T2 #15, #16: the last tab deleted, its work is gone: a folder's
// (its title too, the folder still there), a set.
func TestDeleteTheLastTab(t *testing.T) {
	s := tabAPI(t, nil)
	for _, a := range s.book {
		s.json("DELETE", "/v1/artifacts/"+a.ID+"?only=file", http.StatusNoContent, nil)
	}
	works, _ := s.arts.Works(context.Background())
	if len(works.Folders()) != 0 {
		t.Fatalf("the work kept: %v", works.Folders())
	}
	alone := s.docAt("chat1", filepath.Join(s.artifactServer.dir, "Preventivo.md"), "p")
	if code, _ := s.plus(alone.ID, "Senza titolo"); code != http.StatusCreated {
		t.Fatal(code)
	}
	all, _ := s.arts.List(context.Background(), "")
	for _, a := range all {
		s.json("DELETE", "/v1/artifacts/"+a.ID+"?only=file", http.StatusNoContent, nil)
	}
	if works, _ := s.arts.Works(context.Background()); len(works.Sets()) != 0 {
		t.Fatalf("the set kept: %+v", works.Sets())
	}
}

// T2 #17: the trash refusing, nothing changes: the file, its rows, its
// steps, its style.
func TestDeleteATabTheTrashRefuses(t *testing.T) {
	s := tabAPI(t, nil)
	one := s.book[0]
	style := filepath.Join(s.dir, "Capitolo 1.style.json")
	if err := os.WriteFile(style, []byte(`{"page":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s.save(one, "# Uno, scritto\n")
	steps := s.steps(one.Path)
	s.deleteFails = true
	if code, _ := s.do("DELETE", "/v1/artifacts/"+one.ID+"?only=file", ""); code != http.StatusConflict {
		t.Fatalf("%d", code)
	}
	if !slices.Contains(s.names(), "Capitolo 1.md") || !slices.Contains(s.names(), "Capitolo 1.style.json") {
		t.Fatalf("%v", s.names())
	}
	if len(s.rows(one.Path)) != 1 || s.steps(one.Path) != steps {
		t.Fatal("rows or steps gone")
	}
}

// T2 #20: a site's main page deleted, the work opens on another.
func TestDeleteTheMainPage(t *testing.T) {
	s := tabAPI(t, nil)
	files := s.site("sito")
	if w := s.listedWork(files[1].ID); w.Main != files[0].Path {
		t.Fatalf("%+v", w)
	}
	s.json("DELETE", "/v1/artifacts/"+files[0].ID+"?only=file", http.StatusNoContent, nil)
	w := s.listedWork(files[1].ID)
	if w == nil || w.Files != 2 || w.Main == files[0].Path {
		t.Fatalf("%+v", w)
	}
}

// T2 #22: a document's style listed is the document's, no file of the
// work: counted none, never the work's row.
func TestAStyleIsNoTab(t *testing.T) {
	s := tabAPI(t, nil)
	style := filepath.Join(s.dir, "Capitolo 1.style.json")
	if err := os.WriteFile(style, []byte(`{"page":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.arts.Add(context.Background(), artifact.Artifact{Path: style, Kind: artifact.Code, Scope: "chat1", SHA256: strings.Repeat("a", 64)}); err != nil {
		t.Fatal(err)
	}
	if w := s.listedWork(s.book[0].ID); w == nil || w.Files != 2 {
		t.Fatalf("%+v", w)
	}
	for _, a := range s.list("/v1/artifacts").Artifacts {
		if a.Path == style {
			t.Fatalf("the style is the work's row: %+v", a.Artifact)
		}
	}
}

// T2 #23: with no only=file, the work is deleted whole, as before; its
// documents' styles with them (they were left behind: found writing
// T2's tests).
func TestDeleteAWorkStillWhole(t *testing.T) {
	s := tabAPI(t, nil)
	if err := os.WriteFile(filepath.Join(s.dir, "Capitolo 1.style.json"), []byte(`{"page":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s.json("DELETE", "/v1/artifacts/"+s.book[0].ID, http.StatusNoContent, nil)
	if len(s.names()) != 0 {
		t.Fatalf("%v", s.names())
	}
}

// T2 #4: a document's style left in the folder (its document deleted by
// another program) is never the new one's: the next free name.
func TestPlusNeverBesideAStyleLeft(t *testing.T) {
	s := tabAPI(t, nil)
	if err := os.WriteFile(filepath.Join(s.dir, "Senza titolo.style.json"), []byte(`{"page":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, got := s.plus(s.book[0].ID, "Senza titolo"); code != http.StatusCreated || filepath.Base(got.Path) != "Senza titolo 2.md" {
		t.Fatalf("%d %s", code, got.Path)
	}
}

// T2 #13: a name by another case is the same file renamed (a disk that
// tells none, Mac's, Windows': never "capitolo 1 2.md"), as on one that
// tells them.
func TestRenameATabByCase(t *testing.T) {
	s := tabAPI(t, nil)
	code, got := s.renameTab(s.book[0].ID, "capitolo 1")
	if code != http.StatusOK || got.Path != filepath.Join(s.dir, "capitolo 1.md") || got.Title != "capitolo 1" {
		t.Fatalf("%d %+v", code, got.Artifact)
	}
	if !slices.Equal(s.names(), []string{"Capitolo 2.md", "capitolo 1.md"}) {
		t.Fatalf("%v", s.names())
	}
}

// T2 #13e, #13f: while a chat with the file works, neither the tab nor
// its work's folder is renamed (its agent may write there still); done,
// they are.
func TestNoRenameWhileItsChatRuns(t *testing.T) {
	var srv *Server
	ran := false
	s := tabAPI(t, func(cfg *Config) {
		cfg.Profiles = []Profile{approvalProfile(t, &srv, &ran, fake.Call("delete_file", `{}`), fake.Reply("ok"))}
	})
	srv = s.srv
	run := s.start(`{"profile":"default","conversation":"chat1","input":"x"}`)
	snap := s.until(run.ID, func(x Snapshot) bool { return x.State == Waiting })
	before := s.names()
	if code, _ := s.renameTab(s.book[0].ID, "Inizio"); code != http.StatusConflict {
		t.Errorf("the tab renamed while running: %d", code)
	}
	if code, _ := s.do("PATCH", "/v1/artifacts/"+s.book[0].ID, `{"title":"Romanzo"}`); code != http.StatusConflict {
		t.Errorf("the folder renamed while running: %d", code)
	}
	if !slices.Equal(s.names(), before) {
		t.Fatalf("%v", s.names())
	}
	s.do("POST", "/v1/runs/"+run.ID+"/approvals/"+snap.Pending[0].ID, `{"allow":true}`)
	s.until(run.ID, func(x Snapshot) bool { return x.State == Completed })
	if code, _ := s.renameTab(s.book[0].ID, "Inizio"); code != http.StatusOK {
		t.Errorf("done, not renamed: %d", code)
	}
}

// T2 #22: a work's style listed before its document (the agent wrote it
// first) is never the row the work is shown by: the document is.
func TestAStyleIsNeverTheWorksRow(t *testing.T) {
	s := tabAPI(t, nil)
	dir := filepath.Join(s.artifactServer.dir, "nota")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	style := filepath.Join(dir, "Nota.style.json")
	if err := os.WriteFile(style, []byte(`{"page":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.arts.Add(context.Background(), artifact.Artifact{Path: style, Kind: artifact.Code, Scope: "chat1", SHA256: strings.Repeat("a", 64)}); err != nil {
		t.Fatal(err)
	}
	doc := s.docAt("chat1", filepath.Join(dir, "Nota.md"), "# Nota\n")
	if err := s.arts.StartWork(context.Background(), dir, "Nota"); err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, a := range s.list("/v1/artifacts").Artifacts {
		if a.Work != nil && a.Work.Dir == dir {
			rows = append(rows, a.Path)
		}
	}
	if !slices.Equal(rows, []string{doc.Path}) {
		t.Fatalf("%v", rows)
	}
}

// Audit 19/12: a file renamed is never given a document's style's name
// (a JSON renamed "Capitolo 1.style" became Capitolo 1's style, its tab
// gone): refused, nothing changed.
// (A file of no work: one of a work's is never renamed alone, 19/12.)
func TestRenameToAStylesNameRefused(t *testing.T) {
	s := tabAPI(t, nil)
	if err := os.WriteFile(filepath.Join(s.artifactServer.dir, "Capitolo 1.md"), []byte("# Uno\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(s.artifactServer.dir, "dati.json")
	if err := os.WriteFile(path, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := s.arts.Add(context.Background(), artifact.Artifact{Path: path, Kind: artifact.Code, Scope: "chat1", SHA256: strings.Repeat("a", 64)})
	if err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadDir(s.artifactServer.dir)
	for _, title := range []string{"Capitolo 1.style", "Capitolo 1.STYLE", "Capitolo 1.Style.JSON"} {
		if code, _ := s.renameTab(data.ID, title); code != http.StatusBadRequest {
			t.Fatalf("%q: %d", title, code)
		}
	}
	if after, _ := os.ReadDir(s.artifactServer.dir); len(after) != len(before) {
		t.Fatalf("%v", after)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}

// Audit 19/12: a document of a long title is written, its text and its
// style: its name leaves room for its style beside it, made or renamed.
func TestALongTitleIsWritten(t *testing.T) {
	s := tabAPI(t, nil)
	title := strings.Repeat("c", 300)
	code, made := s.plus(s.book[0].ID, title)
	if code != http.StatusCreated {
		t.Fatalf("plus: %d", code)
	}
	s.writesIt(made)
	if err := os.WriteFile(filepath.Join(s.dir, "Capitolo 1.style.json"), []byte(`{"page":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	code, got := s.renameTab(s.book[0].ID, strings.Repeat("d", 300)) // cut as long, never the made one's name
	if code != http.StatusOK || !exists(revision.StyleOf(got.Path)) {
		t.Fatalf("rename: %d %s", code, got.Path)
	}
	s.writesIt(got)
}

// writesIt: a's text and style are saved, each over the version read.
func (s *tabServer) writesIt(a Artifact) {
	s.t.Helper()
	resp := s.raw("GET", "/v1/artifacts/"+a.ID+"/content", "Authorization", "Bearer "+token)
	_ = body(resp)
	if code, out := s.do("PUT", "/v1/artifacts/"+a.ID+"/content", "# testo\n", "Content-Type", "text/markdown; charset=utf-8", "If-Match", resp.Header.Get("ETag")); code != http.StatusOK {
		s.t.Fatalf("its text: %d %s", code, out)
	}
	code, out := s.do("GET", "/v1/artifacts/"+a.ID+"/style", "")
	var style struct{ Version string }
	if code != http.StatusOK || json.Unmarshal([]byte(out), &style) != nil {
		s.t.Fatalf("its style: %d %s", code, out)
	}
	if code, out := s.do("PUT", "/v1/artifacts/"+a.ID+"/style", `{"page":{}}`, "Content-Type", "application/merge-patch+json", "If-Match", style.Version); code != http.StatusOK {
		s.t.Fatalf("its style written: %d %s", code, out)
	}
}

// Audit 19/12: a save waiting while its document is renamed finds it
// gone (404: the app follows it), never a failure of the disk's (500).
func TestASaveAfterARenameIsGone(t *testing.T) {
	s := tabAPI(t, nil)
	one := s.book[0]
	resp := s.raw("GET", "/v1/artifacts/"+one.ID+"/content", "Authorization", "Bearer "+token)
	_ = body(resp)
	release := s.shelf.Hold(revision.KeyOf(one.Path)) // the rename's, as it holds it
	got := make(chan int, 1)
	go func() {
		code, _ := s.do("PUT", "/v1/artifacts/"+one.ID+"/content", "# tardi\n", "Content-Type", "text/markdown; charset=utf-8", "If-Match", resp.Header.Get("ETag"))
		got <- code
	}()
	time.Sleep(100 * time.Millisecond) // the save waits on the document
	to := filepath.Join(s.dir, "Inizio.md")
	if err := os.Rename(one.Path, to); err != nil {
		t.Fatal(err)
	}
	if _, err := s.arts.MoveFile(context.Background(), one.Path, to, "Inizio"); err != nil {
		t.Fatal(err)
	}
	release()
	if code := <-got; code != http.StatusNotFound {
		t.Fatalf("%d", code)
	}
	if exists(one.Path) {
		t.Fatal("written at its old name")
	}
}

// Audit 19/12: the «+» of a tab whose file was moved meanwhile says so
// (404, the file is not there), never "The run failed.".
func TestPlusOnAFileMovedSaysSo(t *testing.T) {
	s := tabAPI(t, nil)
	if code, _ := s.renameTab(s.book[0].ID, "Inizio"); code != http.StatusOK {
		t.Fatal(code)
	}
	code, out := s.do("POST", "/v1/artifacts/"+s.book[0].ID+"/documents", `{"title":"Nuovo"}`)
	if code != http.StatusNotFound || strings.Contains(out, "The run failed") || !strings.Contains(out, "moved or deleted") {
		t.Fatalf("%d %s", code, out)
	}
}

// T2: an uppercase extension preserved by FileName ("NOTE.MD") is
// stripped from the document's Title as well.
func TestPlusStripsUppercaseExtensionFromTitle(t *testing.T) {
	s := tabAPI(t, nil)
	code, got := s.plus(s.book[0].ID, "NOTE.MD")
	if code != http.StatusCreated || filepath.Base(got.Path) != "NOTE.MD" || got.Title != "NOTE" {
		t.Fatalf("%d path=%q title=%q", code, got.Path, got.Title)
	}
}

// workRenamed renames the work of id title: the answer's code and the
// work's title it says.
func (s *tabServer) workRenamed(id, title string) (int, string) {
	code, out := s.do("PATCH", "/v1/artifacts/"+id, `{"title":"`+title+`"}`)
	var got Artifact
	if code != http.StatusOK || json.Unmarshal([]byte(out), &got) != nil || got.Work == nil {
		return code, ""
	}
	return code, got.Work.Title
}

// T2, 19/12: two folder renames to the same name at once serialize
// under s.places: the first takes it, the second is refused (ErrTaken),
// never one folder over the other.
func TestConcurrentFolderRenamesDoNotCollide(t *testing.T) {
	s := tabAPI(t, nil)
	dir2 := filepath.Join(s.dir, "..", "rivista")
	if err := os.MkdirAll(dir2, 0o700); err != nil {
		t.Fatal(err)
	}
	doc2 := s.docAt("chat1", filepath.Join(dir2, "Numero 1.md"), "# Uno\n")
	if err := s.arts.StartWork(context.Background(), dir2, "Rivista"); err != nil {
		t.Fatal(err)
	}
	ids := []string{s.book[0].ID, doc2.ID}
	codes := make([]int, 2)
	titles := make([]string, 2)
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Go(func() { codes[i], titles[i] = s.workRenamed(id, "Raccolta") })
	}
	wg.Wait()
	slices.Sort(codes)
	slices.Sort(titles)
	if !slices.Equal(codes, []int{http.StatusOK, http.StatusConflict}) || !slices.Equal(titles, []string{"", "Raccolta"}) {
		t.Fatalf("codes %v, titles %v", codes, titles)
	}
}

// 19/12 (Antonio): a work's file other than a document is never renamed
// alone: a page's links name it (index.html, style.css); its work is
// renamed instead, and the file stays as it was.
func TestRenameAPageFileAloneRefused(t *testing.T) {
	s := tabAPI(t, nil)
	for _, f := range []struct{ name, kind string }{{"index.html", artifact.HTML}, {"style.css", artifact.Code}} {
		path := filepath.Join(s.dir, f.name)
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256([]byte("x"))
		a, err := s.arts.Add(context.Background(), artifact.Artifact{
			Path: path, Title: f.name, Kind: f.kind, Scope: "chat1", Size: 1, SHA256: hex.EncodeToString(sum[:]),
		})
		if err != nil {
			t.Fatal(err)
		}
		if code, _ := s.renameTab(a.ID, "altro"); code != http.StatusConflict {
			t.Fatalf("%s: %d", f.name, code)
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("%s moved: %v", f.name, err)
		}
	}
	if code, _ := s.renameTab(s.book[0].ID, "Inizio"); code != http.StatusOK {
		t.Fatalf("a document of the same work: %d", code)
	}
}
