// local_test.go: media saved, found, written about and deleted
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package gallery

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/artifact"
)

func newGallery(t *testing.T) *Local {
	t.Helper()
	g, err := NewLocal(filepath.Join(t.TempDir(), "gallery"))
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	g.now = func() time.Time { clock = clock.Add(time.Minute); return clock }
	return g
}

// sound is an audio file's bytes: any, the gallery keeps them as they are
// (its shape is the artifact package's, tested there).
func sound(n int) []byte { return make([]byte, n) }

// pngOf is a w x h PNG.
func pngOf(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// made writes data as a file an agent made, and its artifact.
func made(t *testing.T, name string, data []byte, kind, mediaType string) artifact.Artifact {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	return artifact.Artifact{ID: "art-" + name, Path: real, Title: "A " + name, Kind: kind,
		MediaType: mediaType, Scope: "c-1", Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])}
}

// Saved, a media is a copy of its own, with its shape: the chat's file
// deleted, the gallery's stays (11/12: what the gallery is for).
func TestSaveKeepsACopy(t *testing.T) {
	g := newGallery(t)
	a := made(t, "post.png", pngOf(t, 1080, 1350), artifact.Image, "image/png")
	it, added, err := g.Save(context.Background(), a, Meta{Tags: &[]string{"natale", " Panettone ", "NATALE", ""}})
	if err != nil || !added {
		t.Fatal(added, err)
	}
	want := Item{ID: a.SHA256[:idLen], Title: "A post.png", Tags: []string{"natale", "Panettone"}, Kind: artifact.Image,
		MediaType: "image/png", Name: "post.png", Size: a.Size, SHA256: a.SHA256, Shape: artifact.Shape{Width: 1080, Height: 1350},
		From: a.ID, Scope: "c-1", Created: it.Created, Updated: it.Created}
	if !reflect.DeepEqual(it, want) {
		t.Fatalf("%+v", it)
	}
	if err := os.Remove(a.Path); err != nil {
		t.Fatal(err)
	}
	checkCopy(t, g, it, a.Size, ".png")
}

// checkCopy: the item's copy is there, of size, named with ext.
func checkCopy(t *testing.T, g *Local, it Item, size int64, ext string) {
	t.Helper()
	f, err := g.Open(it)
	if err != nil {
		t.Fatal(err)
	}
	defer closeFile(f)
	info, err := f.Stat()
	if err != nil || info.Size() != size || filepath.Ext(g.Path(it)) != ext {
		t.Fatalf("copy %v %s", err, g.Path(it))
	}
}

// The same content saved twice, from two chats, is one item: the first
// as it was, its words untouched.
func TestSameContentIsOneItem(t *testing.T) {
	g := newGallery(t)
	ctx := context.Background()
	data := pngOf(t, 4, 4)
	first, _, err := g.Save(ctx, made(t, "a.png", data, artifact.Image, "image/png"), Meta{Title: new("Logo")})
	if err != nil {
		t.Fatal(err)
	}
	again, added, err := g.Save(ctx, made(t, "b.png", data, artifact.Image, "image/png"), Meta{Title: new("Other")})
	if err != nil || added || again.Title != "Logo" || again.ID != first.ID {
		t.Fatalf("%+v %v %v", again, added, err)
	}
	list, _ := g.List(ctx)
	entries, _ := os.ReadDir(filepath.Join(g.dir, filesDir))
	if len(list) != 1 || len(entries) != 1 {
		t.Fatalf("%d items, %d files", len(list), len(entries))
	}
}

// Only media go in; a file gone, or one too large, leaves nothing.
func TestSaveRefuses(t *testing.T) {
	g := newGallery(t)
	g.MaxSize = 10
	ctx := context.Background()
	page := made(t, "index.html", []byte("<p>hi</p>"), artifact.HTML, "text/html")
	if _, _, err := g.Save(ctx, page, Meta{}); !errors.HasCode(err, ErrInput) {
		t.Fatalf("a page: %v", err)
	}
	big := made(t, "big.png", pngOf(t, 8, 8), artifact.Image, "image/png")
	if _, _, err := g.Save(ctx, big, Meta{}); !errors.HasCode(err, ErrInput) {
		t.Fatalf("too large: %v", err)
	}
	gone := made(t, "gone.wav", sound(8), artifact.Audio, "audio/wav")
	_ = os.Remove(gone.Path)
	if _, _, err := g.Save(ctx, gone, Meta{}); !errors.HasCode(err, ErrNotFound) {
		t.Fatalf("gone: %v", err)
	}
	if _, _, err := g.Save(ctx, made(t, "x.wav", sound(8), artifact.Audio, "audio/wav"), Meta{Title: new("  ")}); !errors.HasCode(err, ErrInput) {
		t.Fatalf("empty title: %v", err)
	}
	if entries, _ := os.ReadDir(filepath.Join(g.dir, filesDir)); len(entries) != 0 {
		t.Fatalf("leftovers %v", entries)
	}
}

// A full gallery refuses the next save: never one kept forgotten.
func TestFullGalleryRefuses(t *testing.T) {
	g := newGallery(t)
	g.MaxItems = 1
	ctx := context.Background()
	if _, _, err := g.Save(ctx, made(t, "a.png", pngOf(t, 1, 1), artifact.Image, "image/png"), Meta{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := g.Save(ctx, made(t, "b.png", pngOf(t, 2, 2), artifact.Image, "image/png"), Meta{}); !errors.HasCode(err, ErrInput) {
		t.Fatalf("%v", err)
	}
	if entries, _ := os.ReadDir(filepath.Join(g.dir, filesDir)); len(entries) != 1 {
		t.Fatalf("files %v", entries)
	}
}

// Opened marks when it was looked at, not when it was changed.
func TestOpened(t *testing.T) {
	l, ctx := newGallery(t), context.Background()
	it, _, _ := l.Save(ctx, made(t, "a.png", pngOf(t, 1, 1), artifact.Image, "image/png"), Meta{})
	seen, err := l.Opened(ctx, it.ID)
	if err != nil || seen.Opened.IsZero() || !seen.Updated.Equal(it.Updated) {
		t.Fatalf("opened: %+v %v", seen, err)
	}
	if _, err := l.Opened(ctx, "nope"); !errors.HasCode(err, ErrNotFound) {
		t.Errorf("none: %v", err)
	}
}

// RemoveMany deletes those there are at once, their copies with them;
// one not there is not said deleted.
func TestRemoveMany(t *testing.T) {
	l, ctx := newGallery(t), context.Background()
	a, _, _ := l.Save(ctx, made(t, "a.png", pngOf(t, 1, 1), artifact.Image, "image/png"), Meta{})
	b, _, _ := l.Save(ctx, made(t, "b.png", pngOf(t, 2, 2), artifact.Image, "image/png"), Meta{})
	c, _, _ := l.Save(ctx, made(t, "c.png", pngOf(t, 3, 3), artifact.Image, "image/png"), Meta{})
	gone, err := l.RemoveMany(ctx, []string{a.ID, "nope", c.ID})
	if err != nil || len(gone) != 2 {
		t.Fatalf("gone %v %v", gone, err)
	}
	if left, _ := l.List(ctx); len(left) != 1 || left[0].ID != b.ID {
		t.Errorf("left %v", left)
	}
	if _, err := os.Stat(l.Path(a)); !os.IsNotExist(err) {
		t.Errorf("a's copy stays: %v", err)
	}
}

// Its artifact's work moved, an item follows it to the artifact's new ID
// (16/12: the gallery's link to the file on the computer); the others,
// and when it changed, stay as they were.
func TestRepoint(t *testing.T) {
	l, ctx := newGallery(t), context.Background()
	a, _, _ := l.Save(ctx, made(t, "a.png", pngOf(t, 1, 1), artifact.Image, "image/png"), Meta{})
	b, _, _ := l.Save(ctx, made(t, "b.png", pngOf(t, 2, 2), artifact.Image, "image/png"), Meta{})
	if err := l.Repoint(ctx, map[string]string{a.From: "new-a", "art-gone": "x"}); err != nil {
		t.Fatal(err)
	}
	gotA, _ := l.Get(ctx, a.ID)
	gotB, _ := l.Get(ctx, b.ID)
	if gotA.From != "new-a" || !gotA.Updated.Equal(a.Updated) || gotB.From != b.From {
		t.Fatalf("a %+v\nb %+v", gotA, gotB)
	}
	if err := l.Repoint(ctx, nil); err != nil {
		t.Fatal(err)
	}
}

// Written about: the title, the tags, the description, each kept as it
// was when not given; the latest saved first.
func TestUpdateAndList(t *testing.T) {
	g := newGallery(t)
	ctx := context.Background()
	a, _, _ := g.Save(ctx, made(t, "a.png", pngOf(t, 1, 1), artifact.Image, "image/png"), Meta{})
	b, _, _ := g.Save(ctx, made(t, "b.wav", sound(16), artifact.Audio, "audio/wav"), Meta{})
	if b.Kind != artifact.Audio {
		t.Fatalf("%+v", b)
	}
	up, err := g.Update(ctx, a.ID, Meta{Description: new("Per il post\r\ndi Natale\x07"), Tags: &[]string{"x"}})
	want := a
	want.Description, want.Tags, want.Updated = "Per il post\ndi Natale", []string{"x"}, up.Updated
	if err != nil || !reflect.DeepEqual(up, want) {
		t.Fatalf("%+v %v", up, err)
	}
	for m, code := range map[string]errors.ErrorCode{a.ID: ErrInput, "nope": ErrNotFound} {
		if _, err := g.Update(ctx, m, Meta{Title: new("")}); !errors.HasCode(err, code) {
			t.Fatalf("%s: %v", m, err)
		}
	}
	list, err := g.List(ctx)
	if err != nil || len(list) != 2 || list[0].ID != b.ID {
		t.Fatalf("%v %v", list, err)
	}
}

// Removed, the item and its copy are gone; the artifact's file stays.
func TestRemove(t *testing.T) {
	g := newGallery(t)
	ctx := context.Background()
	a := made(t, "a.png", pngOf(t, 1, 1), artifact.Image, "image/png")
	it, _, _ := g.Save(ctx, a, Meta{})
	if err := g.Remove(ctx, it.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(g.Path(it)); !os.IsNotExist(err) {
		t.Fatalf("copy still there: %v", err)
	}
	if _, err := os.Stat(a.Path); err != nil {
		t.Fatalf("the artifact's file went: %v", err)
	}
	if err := g.Remove(ctx, it.ID); !errors.HasCode(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
	if _, err := g.Get(ctx, it.ID); !errors.HasCode(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
}

// An index written by hand never names a file out of files/; one that
// cannot be read is said damaged.
func TestIndexChecked(t *testing.T) {
	g := newGallery(t)
	ctx := context.Background()
	bad := `{"version":1,"items":[{"id":"../../etc/passwd","kind":"image","sha256":"x"},` +
		`{"id":"0123456789abcdef01234567","kind":"html","sha256":"0123456789abcdef01234567"}]}`
	if err := os.WriteFile(filepath.Join(g.dir, indexFile), []byte(bad), 0o600); err != nil {
		t.Fatal(err)
	}
	if list, err := g.List(ctx); err != nil || len(list) != 0 {
		t.Fatalf("%v %v", list, err)
	}
	if err := os.WriteFile(filepath.Join(g.dir, indexFile), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := g.List(ctx); !errors.HasCode(err, ErrDamaged) {
		t.Fatalf("%v", err)
	}
}

// A save cut short leaves nothing at the next start, while one under way
// (another process's, younger) is left alone.
func TestLeftoversRemoved(t *testing.T) {
	g := newGallery(t)
	left, under := filepath.Join(g.dir, filesDir, ".saving-abc"), filepath.Join(g.dir, filesDir, ".saving-now")
	for _, p := range []string{left, under} {
		if err := os.WriteFile(p, []byte("half"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-2 * leftoverAge)
	if err := os.Chtimes(left, old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := NewLocal(g.dir); err != nil {
		t.Fatal(err)
	}
	_, errLeft := os.Stat(left)
	_, errUnder := os.Stat(under)
	if !os.IsNotExist(errLeft) || errUnder != nil {
		t.Fatalf("cut: %v, under way: %v", errLeft, errUnder)
	}
}

// Found by every word, in its title, tags, description or name.
func TestMatches(t *testing.T) {
	it := Item{Title: "Panettone classico", Tags: []string{"Natale"}, Description: "post 4:5", Name: "pane.png"}
	for q, want := range map[string]bool{
		"": true, "panettone": true, "natale post": true, "PANE.PNG": true, "natale video": false,
	} {
		if Matches(it, q) != want {
			t.Errorf("%q: %v", q, !want)
		}
	}
	long := strings.Repeat("è", 300)
	if got := oneLine(long, maxTitle); len(got) > maxTitle || !strings.HasPrefix(long, got) {
		t.Fatalf("cut in a character: %d", len(got))
	}
}

// An index that cannot be written keeps no item and no copy (audit
// 11/12: the copy stayed, named as an item, and nothing named it).
func TestUnwrittenIndexKeepsNoCopy(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a directory's mode does not keep Windows from writing in it")
	}
	g := newGallery(t)
	ctx := context.Background()
	if _, err := g.List(ctx); err != nil { // the lock made, as in use
		t.Fatal(err)
	}
	if err := os.Chmod(g.dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(g.dir, 0o700); err != nil {
			t.Log(err)
		}
	})
	if _, _, err := g.Save(ctx, made(t, "a.png", pngOf(t, 1, 1), artifact.Image, "image/png"), Meta{}); !errors.HasCode(err, ErrIO) {
		t.Fatalf("%v", err)
	}
	if entries, _ := os.ReadDir(filepath.Join(g.dir, filesDir)); len(entries) != 0 {
		t.Fatalf("copies left %v", entries)
	}
}

// Bookmarked, an item says when (Saved), and nothing else of it changes,
// not its Updated; unbookmarked, it says none (15/12: every media made
// is in the gallery, the bookmark brings the chosen ones up).
func TestSavedBookmark(t *testing.T) {
	l, ctx := newGallery(t), context.Background()
	it, _, _ := l.Save(ctx, made(t, "a.png", pngOf(t, 1, 1), artifact.Image, "image/png"), Meta{})
	yes, no := true, false
	on, err := l.Update(ctx, it.ID, Meta{Saved: &yes})
	if err != nil || on.Saved.IsZero() || !on.Updated.Equal(it.Updated) || on.Title != it.Title {
		t.Fatalf("saved: %+v %v", on, err)
	}
	off, err := l.Update(ctx, it.ID, Meta{Saved: &no})
	if err != nil || !off.Saved.IsZero() || !off.Updated.Equal(it.Updated) {
		t.Fatalf("unsaved: %+v %v", off, err)
	}
}

// Bookmarked with words written, it is a change: its Updated moves.
func TestSavedWithWords(t *testing.T) {
	l, ctx := newGallery(t), context.Background()
	it, _, _ := l.Save(ctx, made(t, "a.png", pngOf(t, 1, 1), artifact.Image, "image/png"), Meta{})
	yes, title := true, "B"
	if both, _ := l.Update(ctx, it.ID, Meta{Title: &title, Saved: &yes}); both.Saved.IsZero() || both.Updated.Equal(it.Updated) {
		t.Errorf("with words: %+v", both)
	}
}
