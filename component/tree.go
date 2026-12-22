// tree.go: a component of many files, an archive unpacked and checked whole
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package component

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	stderrors "errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/agilira/go-errors"
)

// Bounds of an archive, unpacked: its bytes and its files.
const (
	maxTree    = 2 << 30
	maxEntries = 100_000
)

// tree is what an archive holds: each file's digest and each link's
// target, by its slash-separated path. Folders are the files' own, and
// permissions are the installer's. Python's caches (__pycache__) are no part
// of it: written again as it runs, never installed.
type tree map[string]string

// digest names the tree: one digest for all of it, whatever its order.
func (t tree) digest() string {
	h := sha256.New()
	for _, name := range slices.Sorted(maps.Keys(t)) {
		_, _ = io.WriteString(h, name+"\x00"+t[name]+"\n")
	}
	return hex.EncodeToString(h.Sum(nil))
}

// TreeOf is the digest of a .tar.gz's tree, for File.Tree: what a
// manifest's maker writes, and an install is checked against.
func TreeOf(archive io.Reader) (string, error) {
	t, err := walkArchive(archive, func(*tar.Header, string, io.Reader) error { return nil })
	if err != nil {
		return "", err
	}
	return t.digest(), nil
}

// walkArchive reads a .tar.gz's entries, each given to put with its clean
// path (its content, when a file, hashed as put reads it, and to its
// end after). An entry that would leave the tree, one there twice or of
// another kind is refused.
func walkArchive(archive io.Reader, put func(h *tar.Header, name string, r io.Reader) error) (tree, error) {
	gz, err := gzip.NewReader(archive)
	if err != nil {
		return nil, errors.Wrap(err, ErrIntegrity, "the component's archive cannot be read")
	}
	defer func() { _ = gz.Close() }()
	t, left, r := tree{}, int64(maxTree), tar.NewReader(gz)
	for range maxEntries {
		h, err := r.Next()
		if stderrors.Is(err, io.EOF) {
			// Drain and close gzip so CRC32/ISIZE trailers are verified.
			if _, derr := io.Copy(io.Discard, io.LimitReader(gz, 64<<10)); derr != nil {
				return nil, errors.Wrap(derr, ErrIntegrity, "the component's archive cannot be read")
			}
			if cerr := gz.Close(); cerr != nil {
				return nil, errors.Wrap(cerr, ErrIntegrity, "the component's archive cannot be read")
			}
			return t, t.sound()
		}
		if err != nil {
			return nil, errors.Wrap(err, ErrIntegrity, "the component's archive cannot be read")
		}
		if left -= h.Size; left < 0 {
			return nil, errors.New(ErrIntegrity, "the component's archive is too large")
		}
		if err := t.add(h, r, put); err != nil {
			return nil, err
		}
	}
	return nil, errors.New(ErrIntegrity, "the component's archive holds too many files")
}

// hasParentInTree reports whether any parent directory prefix of name is
// already recorded as a file or symlink in t.
func hasParentInTree(t tree, name string) bool {
	at := ""
	parts := strings.Split(name, "/")
	for i, step := range parts {
		if i == len(parts)-1 {
			break
		}
		at = path.Join(at, step)
		if t[at] != "" {
			return true
		}
	}
	return false
}

// add has put take the entry h, and notes it in t.
func (t tree) add(h *tar.Header, r io.Reader, put func(*tar.Header, string, io.Reader) error) error {
	name := path.Clean(h.Name)
	if cached(name) {
		return nil
	}
	if t[name] != "" || !inside(name) || hasParentInTree(t, name) {
		return errors.New(ErrIntegrity, "the component's archive holds a path not to trust: "+h.Name)
	}
	switch h.Typeflag {
	case tar.TypeDir:
		return put(h, name, nil)
	case tar.TypeSymlink:
		if !linkInside(name, h.Linkname) {
			return errors.New(ErrIntegrity, "the component's archive holds a link not to trust: "+h.Name)
		}
		t[name] = "-> " + h.Linkname
		return put(h, name, nil)
	case tar.TypeReg:
		return t.addFile(h, name, r, put)
	}
	return errors.New(ErrIntegrity, "the component's archive holds what is no file: "+h.Name)
}

// addFile has put take the file at name, hashed as it is read.
func (t tree) addFile(h *tar.Header, name string, r io.Reader, put func(*tar.Header, string, io.Reader) error) error {
	sum := sha256.New()
	body := io.TeeReader(r, sum)
	if err := put(h, name, body); err != nil {
		return err
	}
	if _, err := io.Copy(io.Discard, body); err != nil {
		return errors.Wrap(err, ErrIntegrity, "the component's archive cannot be read")
	}
	t[name] = hex.EncodeToString(sum.Sum(nil))
	return nil
}

// cached says whether name is in one of Python's caches.
func cached(name string) bool { return strings.Contains("/"+name+"/", "/__pycache__/") }

// sound refuses a tree no folder can hold as it is named: a path through a
// file or a link, a link through another (it could lead outside).
func (t tree) sound() error {
	for name, what := range t {
		at, steps := "", strings.Split(name, "/")
		if target, ok := strings.CutPrefix(what, "-> "); ok {
			steps = append(steps[:len(steps)-1], strings.Split(target, "/")...)
		}
		for i, step := range steps {
			if at = path.Join(at, step); i < len(steps)-1 && t[at] != "" {
				return errors.New(ErrIntegrity, "the component's archive holds a path not to trust: "+name)
			}
		}
	}
	return nil
}

// inside says whether a clean path stays in the tree, on every system.
func inside(name string) bool {
	return filepath.IsLocal(filepath.FromSlash(name)) && !strings.ContainsAny(name, `\:`)
}

// linkInside says whether a link at name to target stays in the tree.
func linkInside(name, target string) bool {
	return target != "" && !path.IsAbs(target) && inside(path.Join(path.Dir(name), target))
}

// unpack unpacks the .tar.gz at archive into dir, a new folder, its tree
// the one named by digest. Written through os.Root: nothing the archive
// says reaches outside dir.
func unpack(archive, dir, digest string) error {
	in, err := os.Open(archive) // #nosec G304 -- the file just fetched, in our folder
	if err != nil {
		return errors.Wrap(err, ErrDisk, "cannot read the component's archive")
	}
	defer func() { _ = in.Close() }()
	if err := os.Mkdir(dir, 0o700); err != nil {
		return errors.Wrap(err, ErrDisk, "cannot make the component's folder")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return errors.Wrap(err, ErrDisk, "cannot make the component's folder")
	}
	defer func() { _ = root.Close() }()
	got, err := walkArchive(in, func(h *tar.Header, name string, r io.Reader) error {
		if err := place(root, h, name, r); err != nil {
			return errors.Wrap(err, ErrDisk, "cannot unpack the component")
		}
		return nil
	})
	if err != nil {
		return err
	}
	if got.digest() != digest {
		return errors.New(ErrIntegrity, "the component unpacked is not the one named: refused")
	}
	return nil
}

// place writes the entry h at name in root, its owner's alone.
func place(root *os.Root, h *tar.Header, name string, r io.Reader) error {
	local := filepath.FromSlash(name)
	if h.Typeflag == tar.TypeDir {
		return root.MkdirAll(local, 0o700)
	}
	if err := root.MkdirAll(filepath.Dir(local), 0o700); err != nil {
		return err
	}
	if h.Typeflag == tar.TypeSymlink {
		return root.Symlink(filepath.FromSlash(h.Linkname), local)
	}
	mode := fs.FileMode(0o600)
	if h.Mode&0o111 != 0 {
		mode = 0o700
	}
	out, err := root.OpenFile(local, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, r)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}

// treeIs says whether dir holds the tree named by digest, no file more
// nor less, each as it was, within maxTree and maxEntries.
func treeIs(dir, digest string) error {
	return treeIsLimit(dir, digest, maxTree, maxEntries)
}

func treeIsLimit(dir, digest string, maxBytes int64, maxFiles int) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return errors.New(ErrIntegrity, "the component is not installed")
	}
	defer func() { _ = root.Close() }()
	t := tree{}
	left := maxBytes
	files := 0
	err = fs.WalkDir(root.FS(), ".", func(name string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		if files++; files > maxFiles {
			return errors.New(ErrIntegrity, "the component holds too many files")
		}
		val, n, eerr := entryOf(root, name, e, left)
		if eerr != nil {
			return eerr
		}
		left -= n
		t[name] = val
		return nil
	})
	if err != nil {
		return errors.Wrap(err, ErrIntegrity, "the component cannot be read")
	}
	if t.digest() != digest {
		return errors.New(ErrIntegrity, "the component on the disk is not the one named")
	}
	return nil
}

// dropCaches removes the __pycache__ folders Python writes beside its own
// files when run without -B, and says whether there were any: never kept
// (they are run as they are), nor a reason to fetch it all again.
func dropCaches(dir string) bool {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return false
	}
	defer func() { _ = root.Close() }()
	found := false
	_ = fs.WalkDir(root.FS(), ".", func(name string, e fs.DirEntry, err error) error {
		if err != nil || !e.IsDir() || e.Name() != "__pycache__" {
			return err
		}
		found = true
		if err := root.RemoveAll(filepath.FromSlash(name)); err != nil {
			return err
		}
		return fs.SkipDir
	})
	return found
}

// entryOf is what a tree says of the file or link at name in root, and
// how many bytes were read (bounded by left).
func entryOf(root *os.Root, name string, e fs.DirEntry, left int64) (string, int64, error) {
	local := filepath.FromSlash(name)
	if e.Type()&fs.ModeSymlink != 0 {
		target, err := root.Readlink(local)
		return "-> " + filepath.ToSlash(target), 0, err
	}
	if !e.Type().IsRegular() {
		return "", 0, errors.New(ErrIntegrity, "what is no file: "+name)
	}
	f, err := root.Open(local)
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = f.Close() }()
	if info, serr := f.Stat(); serr != nil || !info.Mode().IsRegular() {
		return "", 0, errors.New(ErrIntegrity, "what is no file: "+name)
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, left+1))
	if err != nil {
		return "", 0, err
	}
	if n > left {
		return "", 0, errors.New(ErrIntegrity, "the component is too large")
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}
