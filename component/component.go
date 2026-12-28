// component.go: the programs Ringil runs beside itself, fetched once
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package component installs the programs a host runs beside itself
// (ffmpeg): never one of the system, never a program made WebAssembly
// (decision 4, 21/12). Each is one file per platform, the executable
// itself or an archive that holds it among its files (Python), or one
// archive for every platform: a library the host's pages load, which is
// never run by itself (decision 29, 28/12). It is fetched once from the
// address its manifest names, over HTTPS alone, and taken only when its
// bytes are the SHA-256 the binary carries; installed whole or not at
// all, in a folder private to the user, under a lock so that two
// processes never fetch it twice. What is installed is checked again
// before it is first run by a process: a file changed on the disk is
// never run, it is fetched again.
//
// The address is the manifest's: a release of the repository while in
// development, the host's storage (Azure, Cloudflare R2) after; moving it
// changes the manifest, never this code.
package component

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/internal/lockfile"
)

// Error codes.
const (
	// ErrPlatform: the component has no file for this system.
	ErrPlatform errors.ErrorCode = "COMPONENT_PLATFORM"
	// ErrManifest: the manifest is not one to trust (no HTTPS, no
	// SHA-256, no size, a name or version that is not plain).
	ErrManifest errors.ErrorCode = "COMPONENT_MANIFEST"
	// ErrFetch: the file could not be fetched.
	ErrFetch errors.ErrorCode = "COMPONENT_FETCH"
	// ErrIntegrity: the file fetched, or the one on the disk, is not the
	// one the manifest names.
	ErrIntegrity errors.ErrorCode = "COMPONENT_INTEGRITY"
	// ErrDisk: the install folder could not be written.
	ErrDisk errors.ErrorCode = "COMPONENT_DISK"
)

// File is a component's file for one platform: its executable, or a
// .tar.gz that holds it (Exe, Tree).
type File struct {
	// URL is where it is fetched: https only.
	URL string `json:"url"`
	// SHA256 is its digest, hex.
	SHA256 string `json:"sha256"`
	// Size is its length in bytes: a longer answer is cut there, and
	// refused.
	Size int64 `json:"size"`
	// Exe is the executable's path in the archive, slash-separated; ""
	// when the file is the executable.
	Exe string `json:"exe,omitempty"`
	// Main is, in Exe's place, the path of the file a library is known
	// by: a page loads it, nothing runs it.
	Main string `json:"main,omitempty"`
	// Tree is the digest of all the archive holds (TreeOf), with Exe or
	// Main.
	Tree string `json:"tree,omitempty"`
}

// Component is one program, at one version, for each platform it ships
// for.
type Component struct {
	// Name and Version name its folder: plain words (letters, digits,
	// '.', '-', '_').
	Name    string `json:"name"`
	Version string `json:"version"`
	// Files are keyed by GOOS/GOARCH ("linux/amd64"), or Any.
	Files map[string]File `json:"files"`
}

// Any is the key of the file for every platform without one of its own: a
// library's.
const Any = "any"

// Here is the component's file for this platform.
func (c Component) Here() (File, bool) {
	f, ok := c.Files[Platform()]
	if !ok {
		f, ok = c.Files[Any]
	}
	return f, ok
}

// maxSize bounds any component: a manifest naming more is refused.
const maxSize = 512 << 20

// Store installs components under Dir.
type Store struct {
	// Dir is where components are installed, one folder each: made
	// private (0700) if it is not there.
	Dir string
	// Client fetches the files; nil is one of its own.
	Client *http.Client
	// Progress, when set, hears how much of a component has been fetched,
	// as it comes: called by the goroutine that fetches it.
	Progress func(name string, done, total int64)

	stall time.Duration // stallTimeout, or a test's

	mu      sync.Mutex
	checked map[string]checkedFile // a path verified by this process
}

// checkedFile is an installed file as it was when this process verified
// it: its size, time, and manifest digests, so a change (or a different
// manifest at the same path) is seen without hashing again.
type checkedFile struct {
	size   int64
	mod    time.Time
	sha256 string
	tree   string
}

// same says whether nothing changed from c to o.
func (c checkedFile) same(o checkedFile) bool {
	return c.size == o.size && c.mod.Equal(o.mod) && c.sha256 == o.sha256 && c.tree == o.tree
}

// Platform is this system's key in Files.
func Platform() string { return runtime.GOOS + "/" + runtime.GOARCH }

// Path is the component's executable, or a library's Main, installed and verified, or false:
// never fetched here.
func (s *Store) Path(c Component) (string, bool) {
	if s.Dir == "" || !filepath.IsAbs(s.Dir) {
		return "", false
	}
	f, err := c.file()
	if err != nil {
		return "", false
	}
	path := s.exe(c, f)
	return path, s.verified(path, f) == nil
}

// Ensure is the component's executable, or a library's Main, fetched and installed first when
// it is not there, or not the one the manifest names.
func (s *Store) Ensure(ctx context.Context, c Component) (string, error) {
	if s.Dir == "" || !filepath.IsAbs(s.Dir) {
		return "", errors.New(ErrDisk, "the components' folder must be an absolute path")
	}
	f, err := c.file()
	if err != nil {
		return "", err
	}
	path := s.exe(c, f)
	if s.verified(path, f) == nil {
		return path, nil
	}
	return path, s.install(ctx, c, f, path)
}

// install fetches f to path, under the component's lock: another process
// that installed it meanwhile is seen, never fetched twice.
func (s *Store) install(ctx context.Context, c Component, f File, path string) error {
	dir := s.home(c)
	if err := privateDir(s.Dir, dir); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(dir, ".lock"), os.O_CREATE|os.O_RDWR, 0o600) // #nosec G304 -- our own folder
	if err != nil {
		return errors.Wrap(err, ErrDisk, "cannot open the component's lock")
	}
	defer func() { _ = lock.Close() }()
	if err := lockfile.Lock(ctx, lock); err != nil {
		return errors.Wrap(err, ErrDisk, "cannot take the component's lock")
	}
	defer func() { _ = lockfile.Unlock(lock) }()
	if s.verified(path, f) == nil {
		return nil
	}
	if f.main() != "" && dropCaches(filepath.Join(dir, unpacked)) && s.verified(path, f) == nil {
		return nil
	}
	removePartial(dir)
	return s.replaceBy(ctx, c, f, path)
}

// replaceBy fetches c and, once it is as named, removes the versions
// before; until then they stay.
func (s *Store) replaceBy(ctx context.Context, c Component, f File, path string) error {
	if err := s.fetch(ctx, c, f, path); err != nil {
		return err
	}
	if err := s.verified(path, f); err != nil {
		return err
	}
	s.removeOthers(c)
	return nil
}

// file is the component's file for this platform, checked as one to
// trust.
func (c Component) file() (File, error) {
	if !plain(c.Name) || !plain(c.Version) {
		return File{}, errors.New(ErrManifest, "a component's name and version are plain words")
	}
	f, ok := c.Here()
	if !ok {
		return File{}, errors.New(ErrPlatform, c.Name+" is not made for "+Platform())
	}
	if _, own := c.Files[Platform()]; !own && f.Main == "" {
		return File{}, errors.New(ErrManifest, "one file for every platform is a library, never a program")
	}
	if err := f.check(); err != nil {
		return File{}, err
	}
	return f, nil
}

// check says whether f is a file to trust: an https address, a SHA-256,
// a size within maxSize.
func (f File) check() error {
	u, err := url.Parse(f.URL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return errors.New(ErrManifest, "a component is fetched over https alone")
	}
	if b, err := hex.DecodeString(f.SHA256); err != nil || len(b) != sha256.Size {
		return errors.New(ErrManifest, "a component names its SHA-256")
	}
	if f.Size <= 0 || f.Size > maxSize {
		return errors.New(ErrManifest, "a component names its size, at most 512 MiB")
	}
	return f.checkArchive()
}

// checkArchive refuses an archive that does not name both its executable,
// inside it, and its tree.
func (f File) checkArchive() error {
	if f.main() == "" && f.Tree == "" {
		return nil
	}
	if f.Exe != "" && f.Main != "" {
		return errors.New(ErrManifest, "a component is a program or a library")
	}
	if b, err := hex.DecodeString(f.Tree); err != nil || len(b) != sha256.Size || !filepath.IsLocal(filepath.FromSlash(f.main())) {
		return errors.New(ErrManifest, "a component's archive names its main file and its tree")
	}
	return nil
}

// plain says whether s is a plain word: a folder name and nothing else.
func plain(s string) bool {
	return plainWord.MatchString(s) && s != "." && s != ".."
}

// plainWord is a word of letters, digits, '.', '-' and '_', 64 at most.
var plainWord = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// home is the folder of the component's version.
func (s *Store) home(c Component) string { return filepath.Join(s.Dir, c.Name, c.Version) }

// unpacked is the folder in home an archive's files are in.
const unpacked = "files"

// exe is where the component's executable, or a library's Main, is
// installed.
func (s *Store) exe(c Component, f File) string {
	if f.main() != "" {
		return filepath.Join(s.home(c), unpacked, filepath.FromSlash(f.main()))
	}
	name := c.Name
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(s.home(c), name)
}

// verified says whether what is installed at path is f: hashed once by
// this process (an archive's files, every one), then known by the
// executable's size and time until either changes.
func (s *Store) verified(path string, f File) error {
	info, err := os.Lstat(path)
	if err != nil || !f.usable(info) || !f.sizeOf(info.Size()) {
		return errors.New(ErrIntegrity, "the component is not installed")
	}
	now := checkedFile{size: info.Size(), mod: info.ModTime(), sha256: f.SHA256, tree: f.Tree}
	s.mu.Lock()
	seen, ok := s.checked[path]
	s.mu.Unlock()
	if ok && seen.same(now) {
		return nil
	}
	if err := installedIs(path, f); err != nil {
		return err
	}
	s.mu.Lock()
	if s.checked == nil {
		s.checked = map[string]checkedFile{}
	}
	s.checked[path] = now
	s.mu.Unlock()
	return nil
}

// runnable says whether info is of a file its owner can run.
func runnable(info os.FileInfo) bool {
	return info.Mode().IsRegular() && (runtime.GOOS == "windows" || info.Mode()&0o100 != 0)
}

// sizeOf says whether an executable of n bytes may be f's: an archive says
// nothing of its executable's size.
func (f File) sizeOf(n int64) bool { return f.main() != "" || n == f.Size }

// main is the path in the archive of the file the component is known by,
// "" when it is no archive.
func (f File) main() string {
	if f.Main != "" {
		return f.Main
	}
	return f.Exe
}

// usable says whether info is of a program that can be run, or of a
// library's file.
func (f File) usable(info os.FileInfo) bool {
	if f.Main != "" {
		return info.Mode().IsRegular()
	}
	return runnable(info)
}

// installedIs says whether what is at path, the executable alone or with
// the files around it, is f, by its digest.
func installedIs(path string, f File) error {
	if f.main() == "" {
		return hashIs(path, f)
	}
	root := path
	for range strings.Split(filepath.ToSlash(filepath.Clean(filepath.FromSlash(f.main()))), "/") {
		root = filepath.Dir(root)
	}
	return treeIs(root, f.Tree)
}

// hashIs says whether the regular file at path has f's exact size and digest.
func hashIs(path string, f File) error {
	file, err := os.Open(path) // #nosec G304 -- our own install folder
	if err != nil {
		return errors.Wrap(err, ErrIntegrity, "the component cannot be read")
	}
	defer func() { _ = file.Close() }()
	if info, serr := file.Stat(); serr != nil || !info.Mode().IsRegular() {
		return errors.New(ErrIntegrity, "the component is not a regular file")
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(file, f.Size+1))
	if err != nil {
		return errors.Wrap(err, ErrIntegrity, "the component cannot be read")
	}
	if n != f.Size || hex.EncodeToString(h.Sum(nil)) != strings.ToLower(f.SHA256) {
		return errors.New(ErrIntegrity, "the component on the disk is not the one named")
	}
	return nil
}
