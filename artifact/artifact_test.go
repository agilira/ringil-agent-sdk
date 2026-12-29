// artifact_test.go: anchors kept, found and forgotten
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package artifact

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
)

func newStore(t *testing.T) *Local {
	t.Helper()
	s, err := NewLocal(filepath.Join(t.TempDir(), "artifacts"))
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	s.now = func() time.Time { clock = clock.Add(time.Minute); return clock }
	return s
}

// made writes a file and returns its artifact in scope.
func made(t *testing.T, dir, name, content, scope string) Artifact {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(content))
	kind, lang := KindOf(name, "")
	return Artifact{Path: real, Kind: kind, Language: lang, Scope: scope, Size: int64(len(content)), SHA256: hex.EncodeToString(sum[:])}
}

// The same file added again keeps its ID and its first date.
func TestAddAgainKeepsTheAnchor(t *testing.T) {
	s, dir, ctx := newStore(t), t.TempDir(), context.Background()
	first, err := s.Add(ctx, made(t, dir, "report.md", "# Q3", "chat1"))
	expect(t, err == nil && first.Title == "report.md" && first.Kind == Markdown, "first: %+v %v", first, err)
	again, err := s.Add(ctx, Artifact{Path: first.Path, Title: "Report\nQ3", Scope: "chat1", Size: 9, SHA256: first.SHA256})
	expect(t, err == nil && again.ID == first.ID && again.Created.Equal(first.Created), "again: %+v %v", again, err)
	expect(t, again.Updated.After(first.Updated) && again.Title == "Report Q3", "again: %+v", again)
	untitled, _ := s.Add(ctx, Artifact{Path: first.Path, Scope: "chat1", Size: 9, SHA256: first.SHA256})
	expect(t, untitled.Title == "Report Q3", "untitled: %+v", untitled)
}

// A folder of its path swapped for a link: the file is missing, and
// reads nothing.
func TestLinkedFolderIsMissing(t *testing.T) {
	root := t.TempDir()
	expect(t, os.Mkdir(filepath.Join(root, "out"), 0o700) == nil, "mkdir")
	a := made(t, filepath.Join(root, "out"), "x.md", "x", "chat")
	other := t.TempDir()
	expect(t, os.WriteFile(filepath.Join(other, "x.md"), []byte("x"), 0o600) == nil, "other")
	expect(t, os.Rename(filepath.Join(root, "out"), filepath.Join(root, "was")) == nil, "move")
	if err := os.Symlink(other, filepath.Join(root, "out")); err != nil {
		t.Skip(err)
	}
	expect(t, StateOf(a) == Missing, "state %s", StateOf(a))
}

// List is the latest first, of one scope or of all; Remove and
// RemoveScope forget the anchors, never the files.
func TestListAndRemove(t *testing.T) {
	s, dir, ctx := newStore(t), t.TempDir(), context.Background()
	report, _ := s.Add(ctx, made(t, dir, "report.md", "# Q3", "chat1"))
	page, _ := s.Add(ctx, made(t, dir, "page.html", "<h1>Hi</h1>", "chat2"))
	all, _ := s.List(ctx, "")
	expect(t, len(all) == 2 && all[0].ID == page.ID, "all: %+v", all)
	one, _ := s.List(ctx, "chat1")
	expect(t, len(one) == 1 && one[0].ID == report.ID, "chat1: %+v", one)
	got, err := s.Get(ctx, page.ID)
	expect(t, err == nil && got.Path == page.Path, "get: %+v %v", got, err)
	expect(t, s.RemoveScope(ctx, "chat2") == nil, "RemoveScope")
	_, err = s.Get(ctx, page.ID)
	expect(t, errors.HasCode(err, ErrNotFound), "after RemoveScope: %v", err)
	expect(t, s.Remove(ctx, report.ID) == nil && s.Remove(ctx, report.ID) != nil, "remove twice")
	for _, name := range []string{"report.md", "page.html"} {
		_, err := os.Stat(filepath.Join(dir, name))
		expect(t, err == nil, "%s gone with its anchor", name)
	}
}

// Rename gives a new title, cleaned, and keeps it when the file is added
// again; the file keeps its name; an empty title or an unknown id is
// refused.
func TestRename(t *testing.T) {
	s, dir, ctx := newStore(t), t.TempDir(), context.Background()
	a, _ := s.Add(ctx, made(t, dir, "page.html", "<h1>Hi</h1>", "chat1"))
	got, err := s.Rename(ctx, a.ID, "  Menu di Natale\n")
	expect(t, err == nil && got.Title == "Menu di Natale" && got.Path == a.Path, "rename: %+v %v", got, err)
	again, _ := s.Add(ctx, made(t, dir, "page.html", "<h1>Hi 2</h1>", "chat1"))
	expect(t, again.ID == a.ID && again.Title == "Menu di Natale", "added again: %+v", again)
	_, err = s.Rename(ctx, a.ID, " \t ")
	expect(t, errors.HasCode(err, ErrInput), "empty title: %v", err)
	_, err = s.Rename(ctx, "nope", "x")
	expect(t, errors.HasCode(err, ErrNotFound), "unknown: %v", err)
	_, err = os.Stat(filepath.Join(dir, "page.html"))
	expect(t, err == nil, "the file was renamed")
}

// Opened marks when it was looked at, nothing else; added again, it
// keeps it.
func TestOpened(t *testing.T) {
	s, dir, ctx := newStore(t), t.TempDir(), context.Background()
	a, _ := s.Add(ctx, made(t, dir, "page.html", "<h1>Hi</h1>", "chat1"))
	seen, err := s.Opened(ctx, a.ID)
	expect(t, err == nil && seen.Opened.After(a.Updated) && seen.Updated.Equal(a.Updated), "opened: %+v %v", seen, err)
	again, _ := s.Add(ctx, made(t, dir, "page.html", "<h1>Hi 2</h1>", "chat1"))
	expect(t, again.Opened.Equal(seen.Opened), "added again: %+v", again)
	_, err = s.Opened(ctx, "nope")
	expect(t, errors.HasCode(err, ErrNotFound), "unknown: %v", err)
}

func expect(t *testing.T, ok bool, format string, args ...any) {
	t.Helper()
	if !ok {
		t.Fatalf(format, args...)
	}
}

// Past MaxArtifacts the one updated longest ago is forgotten.
func TestBoundForgetsTheOldest(t *testing.T) {
	s, dir, ctx := newStore(t), t.TempDir(), context.Background()
	s.MaxArtifacts = 2
	for _, n := range []string{"a.txt", "b.txt", "c.txt"} {
		if _, err := s.Add(ctx, made(t, dir, n, n, "chat")); err != nil {
			t.Fatal(err)
		}
	}
	all, _ := s.List(ctx, "")
	if len(all) != 2 || filepath.Base(all[0].Path) != "c.txt" || filepath.Base(all[1].Path) != "b.txt" {
		t.Fatalf("%+v", all)
	}
}

func TestKindOf(t *testing.T) {
	for name, want := range map[string]string{
		"a.md": Markdown, "A.HTML": HTML, "logo.svg": SVG, "flow.mmd": Mermaid,
		"photo.png": Image, "brief.pdf": PDF, "scan.tiff": File, "main.go": Code, "notes.txt": Text,
		"sheet.xlsx": Office, "README": File, "reel.mp4": Video, "song.wav": Audio, "old.avi": File,
		"news.EML": Email, "mail": Email,
	} {
		media := map[string]string{"photo.png": "image/png", "scan.tiff": "image/tiff", "reel.mp4": "video/mp4",
			"song.wav": "audio/wav", "old.avi": "video/x-msvideo", "mail": "message/rfc822"}[name]
		if got, _ := KindOf(name, media); got != want {
			t.Errorf("%s: %s, want %s", name, got, want)
		}
	}
	if _, lang := KindOf("app.tsx", ""); lang != "tsx" {
		t.Errorf("language %q", lang)
	}
}

// Read gives the file as it is now and says when it changed.
func TestReadAndChanged(t *testing.T) {
	a := made(t, t.TempDir(), "notes.md", "one", "chat")
	data, changed, err := Read(a, 1<<20)
	expect(t, err == nil && string(data) == "one" && !changed && StateOf(a) == Present, "%q %v %v", data, changed, err)
	expect(t, os.WriteFile(a.Path, []byte("two"), 0o600) == nil, "same-size write")
	_, changed, err = Read(a, 1<<20)
	expect(t, err == nil && changed && StateOf(a) == Changed, "same-size changed: %v %v", changed, err)
	expect(t, os.WriteFile(a.Path, []byte("three"), 0o600) == nil, "write")
	_, changed, err = Read(a, 1<<20)
	expect(t, err == nil && changed && StateOf(a) == Changed, "changed: %v %v", changed, err)
	_, _, err = Read(a, 2)
	expect(t, errors.HasCode(err, ErrInput), "over the bound: %v", err)
}

// Read reads nothing once the file is gone or a link stands in its place.
func TestReadMissingOrLinked(t *testing.T) {
	a := made(t, t.TempDir(), "notes.md", "one", "chat")
	secret := filepath.Join(t.TempDir(), "secret")
	expect(t, os.WriteFile(secret, []byte("key"), 0o600) == nil && os.Remove(a.Path) == nil, "setup")
	_, _, err := Read(a, 1<<20)
	expect(t, errors.HasCode(err, ErrMissing) && StateOf(a) == Missing, "missing: %v", err)
	if err := os.Symlink(secret, a.Path); err != nil {
		t.Skip(err)
	}
	data, _, err := Read(a, 1<<20)
	expect(t, errors.HasCode(err, ErrMissing) && len(data) == 0, "through a link: %q %v", data, err)
}

// planTools are the tools over an empty store whose host reads plan.md
// only, and that file.
func planTools(t *testing.T) (map[string]agent.Tool, Artifact) {
	t.Helper()
	file := made(t, t.TempDir(), "plan.md", "# Plan", "x")
	reads := func(_ context.Context, p string) (Made, error) {
		if p != "plan.md" {
			return Made{}, agent.ToolError(ErrInput, "not readable")
		}
		return Made{Data: []byte("# Plan"), MediaType: "text/markdown", Path: file.Path}, nil
	}
	return byName(Tools(newStore(t), Access{Files: reads})), file
}

// add_artifact anchors the file the host's rules read, in the run's
// scope, without asking, and the host hears of it; never without a
// conversation, nor a file the host does not read.
func TestAddArtifact(t *testing.T) {
	reg, file := planTools(t)
	var heard []Artifact
	ctx := WithPublished(WithScope(context.Background(), "chat1"), func(a Artifact) { heard = append(heard, a) })
	expect(t, reg["add_artifact"].Spec().Annotations.Internal, "add_artifact asks")
	out := call(t, ctx, reg, "add_artifact", `{"path":"plan.md","title":"The plan"}`)
	expect(t, strings.Contains(out, file.Path) && len(heard) == 1, "%s %+v", out, heard)
	expect(t, heard[0].Scope == "chat1" && heard[0].SHA256 == file.SHA256 && heard[0].Kind == Markdown, "%+v", heard[0])
	_, err := reg["add_artifact"].Call(ctx, []byte(`{"path":"../etc/passwd"}`))
	expect(t, err != nil, "added a file the host does not read")
	_, err = reg["add_artifact"].Call(WithScope(context.Background(), ""), []byte(`{"path":"plan.md"}`))
	expect(t, err != nil, "added without a conversation")
}

// list_artifacts finds them from any conversation, or this one's, and
// says when a file is gone.
func TestListArtifacts(t *testing.T) {
	reg, file := planTools(t)
	ctx := WithScope(context.Background(), "chat1")
	call(t, ctx, reg, "add_artifact", `{"path":"plan.md","title":"The plan"}`)
	other := WithScope(context.Background(), "chat2")
	out := call(t, other, reg, "list_artifacts", `{}`)
	expect(t, strings.Contains(out, `"The plan"`) && !strings.Contains(out, "this conversation"), "from another chat: %s", out)
	expect(t, call(t, other, reg, "list_artifacts", `{"here":true}`) == "No artifacts yet.", "here")
	expect(t, os.Remove(file.Path) == nil, "remove")
	out = call(t, ctx, reg, "list_artifacts", `{}`)
	expect(t, strings.Contains(out, "no longer there") && strings.Contains(out, "this conversation"), "gone: %s", out)
}

// Of thousands of artifacts the model is given an index: the latest few, how
// many more, and those it looks for (28/12, Antonio).
func TestListArtifactsIsAnIndex(t *testing.T) {
	var all []Artifact
	for i := range 3000 {
		all = append(all, Artifact{Title: "Photo " + strconv.Itoa(i), Path: "/w/photos/p" + strconv.Itoa(i) + ".png", Kind: Image})
	}
	all = append(all, Artifact{Title: "Caffè Fiorista", Path: "/w/il-tuo-fiorista/index.html", Kind: HTML})
	for name, x := range map[string]struct {
		in    listIn
		n     int
		first string
	}{
		"all":        {listIn{}, 3001, "Photo 0"},
		"accents":    {listIn{Query: "FIORISTA caffe"}, 1, "Caffè Fiorista"},
		"the folder": {listIn{Query: "tuo-fiorista"}, 1, "Caffè Fiorista"},
		"any word":   {listIn{Query: "fiorista roma"}, 1, "Caffè Fiorista"},
		"the kind":   {listIn{Kind: "HTML"}, 1, "Caffè Fiorista"},
		"both":       {listIn{Kind: "html", Query: "photo"}, 0, ""},
		"none":       {listIn{Query: "zebra"}, 0, ""},
	} {
		got := matching(all, x.in)
		if len(got) != x.n || x.n > 0 && got[0].Title != x.first {
			t.Errorf("%s: %d", name, len(got))
		}
	}
	reg := byName(Tools(listed{all: all}, Access{Scope: "s"}))
	out := call(t, context.Background(), reg, "list_artifacts", `{}`)
	expect(t, strings.Count(out, "\n") == maxListed+1 && len(out) < 3000, "%d bytes", len(out))
	expect(t, strings.Contains(out, "2986 older ones (2985 image, 1 html)") && strings.Contains(out, "skip 15"), "%s", out)
	out = call(t, context.Background(), reg, "list_artifacts", `{"skip":3000}`)
	expect(t, strings.Contains(out, "Fiorista") && !strings.Contains(out, "older"), "the last: %s", out)
	out = call(t, context.Background(), reg, "list_artifacts", `{"skip":9999}`)
	expect(t, strings.Contains(out, "No more"), "past the end: %s", out)
	out = call(t, context.Background(), reg, "list_artifacts", `{"query":"zebra"}`)
	expect(t, strings.Contains(out, "None of the 3001"), "none: %s", out)
}

// listed is a store of all.
type listed struct {
	Store
	all []Artifact
}

func (l listed) List(context.Context, string) ([]Artifact, error) { return l.all, nil }

// Without Files there is only list_artifacts.
func TestToolsWithoutFiles(t *testing.T) {
	if tools := Tools(newStore(t), Access{}); len(tools) != 1 || tools[0].Spec().Name != "list_artifacts" {
		t.Fatalf("%d tools", len(tools))
	}
}

func byName(tools []agent.Tool) map[string]agent.Tool {
	out := map[string]agent.Tool{}
	for _, t := range tools {
		out[t.Spec().Name] = t
	}
	return out
}

func call(t *testing.T, ctx context.Context, reg map[string]agent.Tool, name, input string) string {
	t.Helper()
	out, err := reg[name].Call(ctx, []byte(input))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return out.Content
}

// A video kept as a file before videos had a kind is one when read back.
func TestOldVideoIsAVideo(t *testing.T) {
	dir := t.TempDir()
	l, err := NewLocal(dir)
	if err != nil {
		t.Fatal(err)
	}
	a, err := l.Add(context.Background(), Artifact{Path: filepath.Join(dir, "reel.mp4"), Kind: File, MediaType: "video/mp4", Scope: "c", SHA256: strings.Repeat("0", 64)})
	if err != nil {
		t.Fatal(err)
	}
	got, err := l.Get(context.Background(), a.ID)
	if err != nil || got.Kind != Video {
		t.Fatalf("%v %+v", err, got)
	}
	// an email kept as a file before 11/12 is one now
	eml, err := l.Add(context.Background(), Artifact{Path: filepath.Join(dir, "news.eml"), Kind: File, MediaType: "message/rfc822", Scope: "c", SHA256: strings.Repeat("0", 64)})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := l.Get(context.Background(), eml.ID); got.Kind != Email {
		t.Fatalf("%+v", got)
	}
	// a file kept as a file by choice stays one
	md, err := l.Add(context.Background(), Artifact{Path: filepath.Join(dir, "notes.md"), Kind: File, MediaType: "text/markdown", Scope: "c", SHA256: strings.Repeat("0", 64)})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := l.Get(context.Background(), md.ID); got.Kind != File {
		t.Fatalf("%+v", got)
	}
}

// Open reads only the file added, through no link; StateOf says when it
// changed.
func TestOpen(t *testing.T) {
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	path := filepath.Join(dir, "reel.mp4")
	if err := os.WriteFile(path, []byte("video"), 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("video"))
	a := Artifact{Path: path, Size: 5, SHA256: hex.EncodeToString(sum[:])}
	f, err := Open(a)
	if err != nil || StateOf(a) != Present {
		t.Fatalf("%v %v", err, StateOf(a))
	}
	_ = f.Close()
	if err := os.WriteFile(path, []byte("other"), 0o600); err != nil {
		t.Fatal(err)
	}
	if f, err := Open(a); err != nil || StateOf(a) != Changed {
		t.Fatalf("%v %v", err, StateOf(a))
	} else {
		_ = f.Close()
	}
	link := filepath.Join(dir, "link.mp4")
	if err := os.Symlink(path, link); err != nil {
		t.Skip(err)
	}
	if _, err := Open(Artifact{Path: link, Size: 5, SHA256: a.SHA256}); !errors.HasCode(err, ErrMissing) {
		t.Fatalf("through a link: %v", err)
	}
}
