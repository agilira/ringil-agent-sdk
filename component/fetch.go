// fetch.go: a component's file fetched, checked and installed whole
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package component

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/internal/lockfile"
)

// fetchTimeout bounds one fetch, a component of tens of MiB on a very slow
// line; stallTimeout how long nothing may come.
const (
	fetchTimeout = 2 * time.Hour
	stallTimeout = time.Minute
)

// partial begins the name of a file being fetched.
const partial = ".fetch-"

// maxRedirects bounds the redirects followed (a release asset is one,
// to its storage).
const maxRedirects = 5

// fetch fetches f, c's file, and installs it at path: to a file of its
// own in c's folder first, taken only when its length and digest are f's,
// then renamed over path, or unpacked beside and renamed whole.
func (s *Store) fetch(ctx context.Context, c Component, f File, path string) error {
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	stall := time.AfterFunc(s.stallAfter(), cancel)
	defer stall.Stop()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.URL, nil)
	if err != nil {
		return errors.Wrap(err, ErrManifest, "the component's address is not one to fetch")
	}
	resp, err := s.client().Do(req)
	if err != nil {
		return errors.Wrap(err, ErrFetch, "the component could not be fetched")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return errors.New(ErrFetch, "the component could not be fetched ("+strconv.Itoa(resp.StatusCode)+")")
	}
	tmp, err := s.written(&counted{r: resp.Body, tell: func(done int64) {
		stall.Reset(s.stallAfter())
		if s.Progress != nil {
			s.Progress(c.Name, min(done, f.Size), f.Size)
		}
	}}, f, s.home(c))
	if err != nil {
		return err
	}
	if f.main() != "" {
		defer func() { _ = os.Remove(tmp) }()
		return replaceTree(tmp, filepath.Join(s.home(c), unpacked), f.Tree)
	}
	if err := replace(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// replaceTree unpacks archive beside dir, and renames it over dir: never
// there by halves.
func replaceTree(archive, dir, digest string) error {
	beside := archive + ".d"
	err := unpack(archive, beside, digest)
	if err == nil {
		if err = os.RemoveAll(dir); err == nil {
			err = os.Rename(beside, dir)
		}
		if err != nil {
			err = errors.Wrap(err, ErrDisk, "cannot install the component")
		}
	}
	if err != nil {
		_ = os.RemoveAll(beside)
	}
	return err
}

// stallAfter is stallTimeout, or a test's.
func (s *Store) stallAfter() time.Duration { return cmp.Or(s.stall, stallTimeout) }

// counted tells how much of r has been read, after each read.
type counted struct {
	r    io.Reader
	done int64
	tell func(done int64)
}

func (c *counted) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if n > 0 {
		c.done += int64(n)
		c.tell(c.done)
	}
	return n, err
}

// written is body written to a new file in dir, checked against f: its
// name, or the reason it is refused (nothing left behind).
func (s *Store) written(body io.Reader, f File, dir string) (string, error) {
	var b [8]byte
	_, _ = rand.Read(b[:])
	tmp := filepath.Join(dir, partial+hex.EncodeToString(b[:]))
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) // #nosec G304 -- a new name in our folder
	if err != nil {
		return "", errors.Wrap(err, ErrDisk, "cannot write the component")
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, h), io.LimitReader(body, f.Size+1))
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	switch {
	case err != nil:
		err = errors.Wrap(err, ErrFetch, "the component could not be fetched whole")
	case n != f.Size || hex.EncodeToString(h.Sum(nil)) != strings.ToLower(f.SHA256):
		err = errors.New(ErrIntegrity, "the component fetched is not the one named: refused")
	}
	if err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return tmp, nil
}

// replace makes tmp the executable at path: runnable by its owner alone,
// renamed over what was there (on Windows, which renames over no file,
// that is removed first).
func replace(tmp, path string) error {
	if err := os.Chmod(tmp, 0o700); err != nil { // #nosec G302 -- an executable, its owner's alone
		return errors.Wrap(err, ErrDisk, "cannot install the component")
	}
	if err := os.Rename(tmp, path); err != nil {
		if rmErr := os.Remove(path); rmErr != nil && !os.IsNotExist(rmErr) {
			return errors.Wrap(err, ErrDisk, "cannot install the component")
		}
		if err := os.Rename(tmp, path); err != nil {
			return errors.Wrap(err, ErrDisk, "cannot install the component")
		}
	}
	return nil
}

// client is the store's client, following redirects over https alone.
func (s *Store) client() *http.Client {
	base := s.Client
	if base == nil {
		base = &http.Client{Timeout: fetchTimeout}
	}
	c := *base
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects {
			return errors.New(ErrFetch, "too many redirects")
		}
		if req.URL.Scheme != "https" {
			return errors.New(ErrFetch, "a component is fetched over https alone")
		}
		return nil
	}
	return &c
}

// privateDir makes dir under root, each folder from root down private
// to the user (0700), and refuses one another user owns or can write.
func privateDir(root, dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return errors.Wrap(err, ErrDisk, "cannot make the components' folder")
	}
	for d := dir; ; d = filepath.Dir(d) {
		info, err := os.Lstat(d)
		if err != nil || !info.IsDir() {
			return errors.New(ErrDisk, "the components' folder is not a folder")
		}
		if err := lockfile.CheckPrivate(info); err != nil {
			return errors.Wrap(err, ErrDisk, "the components' folder is not private: "+d)
		}
		if d == filepath.Clean(root) || d == filepath.Dir(d) {
			return nil
		}
	}
}

// removePartial removes from dir what a fetch cut short left (the
// process killed, the power gone): called under the component's lock, so
// never one under way.
func removePartial(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), partial) {
			_ = os.RemoveAll(filepath.Join(dir, e.Name()))
		}
	}
}

// removeOthers removes the component's other versions: what a new one
// replaced. Best effort: one left is never run, its version is not the
// manifest's.
func (s *Store) removeOthers(c Component) {
	dir := filepath.Join(s.Dir, c.Name)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() && e.Name() != c.Version && plain(e.Name()) {
			_ = os.RemoveAll(filepath.Join(dir, e.Name()))
		}
	}
}
