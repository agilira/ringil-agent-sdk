// tree_test.go: components that are archives
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package component

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/agilira/go-errors"
)

func archiveOf(t *testing.T, entries ...tar.Header) []byte {
	t.Helper()
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	w := tar.NewWriter(gz)
	for _, h := range entries {
		body := []byte("body of " + h.Name)
		if h.Typeflag == 0 {
			h.Typeflag = tar.TypeReg
		}
		if h.Typeflag == tar.TypeReg {
			h.Size = int64(len(body))
		}
		if err := w.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			_, _ = w.Write(body)
		}
	}
	_ = w.Close()
	_ = gz.Close()
	return b.Bytes()
}

// pythonLike is an archive as Python's: its executable, a library, and
// (never on Windows, where theirs has none) a link.
func pythonLike(t *testing.T) []byte {
	entries := []tar.Header{{Name: "py/", Typeflag: tar.TypeDir, Mode: 0o777}, {Name: "py/bin/py3", Mode: 0o775}, {Name: "py/lib/os.py", Mode: 0o666},
		{Name: "py/lib/__pycache__/os.pyc", Mode: 0o666}}
	if runtime.GOOS != "windows" {
		entries = append(entries, tar.Header{Name: "py/bin/py", Typeflag: tar.TypeSymlink, Linkname: "py3"})
	}
	return archiveOf(t, entries...)
}

// treeRelease publishes body as a component whose executable is py/bin/py3.
func treeRelease(t *testing.T, body []byte) (*release, *Store, Component) {
	t.Helper()
	r := newRelease(t, body)
	c := r.manifest("/ffmpeg", body)
	f := c.Files[Platform()]
	tree, err := TreeOf(bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	f.Exe, f.Tree = "py/bin/py3", tree
	return r, r.store(t), withFile(c, f)
}

func TestAnArchiveIsInstalledWholeAndOnce(t *testing.T) {
	r, s, c := treeRelease(t, pythonLike(t))
	exe, err := s.Ensure(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	lib := filepath.Join(filepath.Dir(exe), "..", "lib", "os.py")
	if got, err := os.ReadFile(lib); err != nil || string(got) != "body of py/lib/os.py" { // #nosec G304 -- the test's
		t.Fatalf("%q %v", got, err)
	}
	assertModes(t, map[string]os.FileMode{exe: 0o700, lib: 0o600, filepath.Dir(exe): 0o700})
	left, _ := filepath.Glob(filepath.Join(s.home(c), partial+"*"))
	if len(left) != 0 {
		t.Fatalf("left: %v", left)
	}
	again := &Store{Dir: s.Dir, Client: s.Client}
	if _, err := again.Ensure(context.Background(), c); err != nil || r.fetches.Load() != 1 {
		t.Fatalf("%v, %d fetches, want 1", err, r.fetches.Load())
	}
}

func assertModes(t *testing.T, want map[string]os.FileMode) {
	t.Helper()
	if runtime.GOOS == "windows" {
		return // none there
	}
	for path, mode := range want {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != mode {
			t.Errorf("%s: %v %v, want %v", path, info, err, mode)
		}
	}
}

// Any file changed, added or gone, not the executable alone: another
// process fetches it all again.
func TestAnArchiveChangedOnTheDiskIsFetchedAgain(t *testing.T) {
	r, s, c := treeRelease(t, pythonLike(t))
	exe, err := s.Ensure(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	lib := filepath.Join(filepath.Dir(filepath.Dir(exe)), "lib", "os.py")
	for i, harm := range []func() error{
		func() error { return os.WriteFile(lib, []byte("Body of py/lib/os.py"), 0o600) },
		func() error { return os.WriteFile(lib+"c", []byte("more"), 0o600) },
		func() error { return os.Remove(lib) },
	} {
		if err := harm(); err != nil {
			t.Fatal(err)
		}
		fresh := &Store{Dir: s.Dir, Client: s.Client}
		if _, ok := fresh.Path(c); ok {
			t.Fatalf("harm %d not seen", i)
		}
		if _, err := fresh.Ensure(context.Background(), c); err != nil || r.fetches.Load() != int32(i+2) { // #nosec G115 -- three
			t.Fatalf("harm %d: %v, %d fetches", i, err, r.fetches.Load())
		}
	}
}

func TestAnArchiveNotTheOneNamedIsRefused(t *testing.T) {
	_, s, c := treeRelease(t, pythonLike(t))
	f := c.Files[Platform()]
	f.Tree = f.SHA256
	if _, err := s.Ensure(context.Background(), withFile(c, f)); !errors.HasCode(err, ErrIntegrity) {
		t.Fatalf("got %v, want ErrIntegrity", err)
	}
	left, _ := os.ReadDir(s.home(c))
	for _, e := range left {
		if e.IsDir() {
			t.Fatalf("left: %s", e.Name())
		}
	}
}

func TestAnArchiveNeverReachesOutside(t *testing.T) {
	link := func(name, to string) tar.Header {
		return tar.Header{Name: name, Typeflag: tar.TypeSymlink, Linkname: to}
	}
	for what, entries := range map[string][]tar.Header{
		"parent":        {{Name: "../out"}},
		"absolute":      {{Name: "/out"}},
		"backslash":     {{Name: `a\..\..\out`}},
		"twice":         {{Name: "a"}, {Name: "./a"}},
		"link out":      {link("a/b", "../../out")},
		"link absolute": {link("a", "/etc/passwd")},
		"link by link":  {link("x/l", ".."), link("l2", "x/l/..")},
		"through link":  {link("l", "d"), {Name: "l/g"}},
		"through file":  {{Name: "a"}, {Name: "a/b"}},
		"hard link":     {{Name: "a", Typeflag: tar.TypeLink, Linkname: "b"}},
		"device":        {{Name: "a", Typeflag: tar.TypeChar}},
	} {
		if _, err := TreeOf(bytes.NewReader(archiveOf(t, entries...))); !errors.HasCode(err, ErrIntegrity) {
			t.Errorf("%s: %v, want ErrIntegrity", what, err)
		}
	}
	if _, err := TreeOf(bytes.NewReader([]byte("no archive"))); !errors.HasCode(err, ErrIntegrity) {
		t.Errorf("no archive: %v", err)
	}
}

func TestAnArchiveNamesItsExecutableAndTree(t *testing.T) {
	_, s, c := treeRelease(t, pythonLike(t))
	good := c.Files[Platform()]
	for what, f := range map[string]File{
		"no tree":     {URL: good.URL, SHA256: good.SHA256, Size: good.Size, Exe: good.Exe},
		"no exe":      {URL: good.URL, SHA256: good.SHA256, Size: good.Size, Tree: good.Tree},
		"exe outside": {URL: good.URL, SHA256: good.SHA256, Size: good.Size, Tree: good.Tree, Exe: "../sh"},
	} {
		if _, err := s.Ensure(context.Background(), withFile(c, f)); !errors.HasCode(err, ErrManifest) {
			t.Errorf("%s: %v, want ErrManifest", what, err)
		}
	}
}

// What Python writes beside its files when run is removed, with nothing
// fetched: it works without a network too.
func TestPythonsCachesAreNoReasonToFetchAgain(t *testing.T) {
	r, s, c := treeRelease(t, pythonLike(t))
	exe, err := s.Ensure(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	cache := filepath.Join(filepath.Dir(filepath.Dir(exe)), "lib", "__pycache__")
	if err := os.Mkdir(cache, 0o700); err != nil { // the archive's own never installed
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cache, "os.pyc"), []byte("compiled"), 0o600); err != nil {
		t.Fatal(err)
	}
	fresh := &Store{Dir: s.Dir, Client: s.Client}
	if _, err := fresh.Ensure(context.Background(), c); err != nil || r.fetches.Load() != 1 {
		t.Fatalf("%v, %d fetches, want 1", err, r.fetches.Load())
	}
	if _, err := os.Stat(cache); err == nil {
		t.Fatal("the caches are still there")
	}
}

func TestAnExecutableThatCannotRunIsNotInstalled(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no such permission there")
	}
	_, s, c := treeRelease(t, pythonLike(t))
	exe, err := s.Ensure(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(exe, 0o600); err != nil {
		t.Fatal(err)
	}
	fresh := &Store{Dir: s.Dir, Client: s.Client}
	if _, ok := fresh.Path(c); ok {
		t.Fatal("said installed")
	}
	if _, err := fresh.Ensure(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	assertModes(t, map[string]os.FileMode{exe: 0o700})
}

// Regression: treeIsLimit enforces maxBytes and maxFiles on disk.
func TestTreeIsEnforcesBounds(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a"), []byte("12345"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b"), []byte("67890"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := treeIsLimit(dir, "", 8, 10); !errors.HasCode(err, ErrIntegrity) {
		t.Fatalf("expected ErrIntegrity for byte cap, got %v", err)
	}
	if err := treeIsLimit(dir, "", 100, 1); !errors.HasCode(err, ErrIntegrity) {
		t.Fatalf("expected ErrIntegrity for file cap, got %v", err)
	}
}

// Regression: TreeOf drains and closes gzip so a corrupted CRC32/ISIZE
// trailer is rejected.
func TestTreeOfRejectsCorruptedGzipTrailer(t *testing.T) {
	data := pythonLike(t)
	bad := append([]byte(nil), data...)
	bad[len(bad)-1] ^= 0xff
	if _, err := TreeOf(bytes.NewReader(bad)); !errors.HasCode(err, ErrIntegrity) {
		t.Fatalf("expected ErrIntegrity for corrupted gzip trailer, got %v", err)
	}
}
