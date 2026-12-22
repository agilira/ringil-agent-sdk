// component.go: the programs Ringil runs beside itself, fetched once
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package component installs the programs a host runs beside itself
// (ffmpeg): never one of the system, never WebAssembly (decision 4,
// 21/12). Each is one executable per platform, fetched once from the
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

// File is a component's executable for one platform.
type File struct {
	// URL is where it is fetched: https only.
	URL string `json:"url"`
	// SHA256 is its digest, hex.
	SHA256 string `json:"sha256"`
	// Size is its length in bytes: a longer answer is cut there, and
	// refused.
	Size int64 `json:"size"`
}

// Component is one program, at one version, for each platform it ships
// for.
type Component struct {
	// Name and Version name its folder: plain words (letters, digits,
	// '.', '-', '_').
	Name    string `json:"name"`
	Version string `json:"version"`
	// Files are keyed by GOOS/GOARCH ("linux/amd64").
	Files map[string]File `json:"files"`
}

// maxSize bounds any component: a manifest naming more is refused.
const maxSize = 512 << 20

// Store installs components under Dir.
type Store struct {
	// Dir is where components are installed, one folder each: made
	// private (0700) if it is not there.
	Dir string
	// Client fetches the files; nil is a client with a 10-minute bound.
	Client *http.Client

	mu      sync.Mutex
	checked map[string]checkedFile // a path verified by this process
}

// checkedFile is an installed file as it was when this process verified
// it: its size and time, so a change is seen without hashing again.
type checkedFile struct {
	size int64
	mod  time.Time
}

// Platform is this system's key in Files.
func Platform() string { return runtime.GOOS + "/" + runtime.GOARCH }

// Path is the component's executable, installed and verified, or false:
// never fetched here.
func (s *Store) Path(c Component) (string, bool) {
	f, err := c.file()
	if err != nil {
		return "", false
	}
	path := s.exe(c)
	return path, s.verified(path, f) == nil
}

// Ensure is the component's executable, fetched and installed first when
// it is not there, or not the one the manifest names.
func (s *Store) Ensure(ctx context.Context, c Component) (string, error) {
	f, err := c.file()
	if err != nil {
		return "", err
	}
	path := s.exe(c)
	if s.verified(path, f) == nil {
		return path, nil
	}
	return path, s.install(ctx, c, f, path)
}

// install fetches f to path, under the component's lock: another process
// that installed it meanwhile is seen, never fetched twice.
func (s *Store) install(ctx context.Context, c Component, f File, path string) error {
	dir := filepath.Dir(path)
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
	if err := s.fetch(ctx, f, path); err != nil {
		return err
	}
	s.removeOthers(c)
	return s.verified(path, f)
}

// file is the component's file for this platform, checked as one to
// trust.
func (c Component) file() (File, error) {
	if !plain(c.Name) || !plain(c.Version) {
		return File{}, errors.New(ErrManifest, "a component's name and version are plain words")
	}
	f, ok := c.Files[Platform()]
	if !ok {
		return File{}, errors.New(ErrPlatform, c.Name+" is not made for "+Platform())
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
	return nil
}

// plain says whether s is a plain word: a folder name and nothing else.
func plain(s string) bool {
	return plainWord.MatchString(s) && s != "." && s != ".."
}

// plainWord is a word of letters, digits, '.', '-' and '_', 64 at most.
var plainWord = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// exe is where the component's executable is installed.
func (s *Store) exe(c Component) string {
	name := c.Name
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(s.Dir, c.Name, c.Version, name)
}

// verified says whether the file at path is f: hashed once by this
// process, then known by its size and time until either changes.
func (s *Store) verified(path string, f File) error {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() != f.Size {
		return errors.New(ErrIntegrity, "the component is not installed")
	}
	s.mu.Lock()
	seen, ok := s.checked[path]
	s.mu.Unlock()
	if ok && seen.size == info.Size() && seen.mod.Equal(info.ModTime()) {
		return nil
	}
	if err := hashIs(path, f); err != nil {
		return err
	}
	s.mu.Lock()
	if s.checked == nil {
		s.checked = map[string]checkedFile{}
	}
	s.checked[path] = checkedFile{size: info.Size(), mod: info.ModTime()}
	s.mu.Unlock()
	return nil
}

// hashIs says whether the file at path has f's digest.
func hashIs(path string, f File) error {
	file, err := os.Open(path) // #nosec G304 -- our own install folder
	if err != nil {
		return errors.Wrap(err, ErrIntegrity, "the component cannot be read")
	}
	defer func() { _ = file.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, io.LimitReader(file, f.Size+1)); err != nil {
		return errors.Wrap(err, ErrIntegrity, "the component cannot be read")
	}
	if hex.EncodeToString(h.Sum(nil)) != strings.ToLower(f.SHA256) {
		return errors.New(ErrIntegrity, "the component on the disk is not the one named")
	}
	return nil
}
