// fetchcache.go: a JSON document downloaded over HTTPS and kept on disk
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package fetchcache keeps a public JSON document (a price list, a model
// list, a table of rules) on disk and downloads it again when it is old.
// A failed download falls back to the saved copy, with the error: an old
// list is better than none, and the caller says so if it wants.
package fetchcache

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/internal/atomicfile"
	"github.com/agilira/ringil-agent-sdk/internal/safehttp"
)

// Cache is one document: where it comes from, where it is kept.
type Cache struct {
	// Path is the file; its directory is made when missing.
	Path string
	// URL is the document, HTTPS only.
	URL string
	// MaxAge is how long a download is used; default 24 hours.
	MaxAge time.Duration
	// Max bounds the document in bytes.
	Max int64
	// Code and What name the errors: the caller's code, and the document
	// as a person reads it ("the price list").
	Code errors.ErrorCode
	What string
	// Client makes the request; default http.DefaultClient. Every client
	// is limited to HTTPS and to Max.
	Client *http.Client
	// Now is the clock; default time.Now.
	Now func() time.Time
}

// saved is the file: the document and when, from where, it came.
type saved struct {
	Fetched time.Time       `json:"fetched"`
	Source  string          `json:"source"`
	Body    json.RawMessage `json:"body"`
}

// Load returns the document: the file while it is newer than MaxAge and
// from URL, else a new download, saved. check reads a document and says
// whether it is one: a saved copy it refuses is downloaded again, a
// download it refuses is an error. When the download fails and the file
// is there, the file's document comes back with the error.
func (c *Cache) Load(ctx context.Context, check func([]byte) error) ([]byte, error) {
	old, readErr := c.read(check)
	if readErr == nil && c.fresh(old) {
		return old.Body, nil
	}
	body, err := c.Fetch(ctx)
	if err == nil {
		if cerr := check(body); cerr != nil {
			err = errors.Wrap(cerr, c.Code, c.What+" is not in the expected format")
		}
	}
	if err != nil {
		if readErr == nil {
			return old.Body, err
		}
		return nil, err
	}
	return body, c.write(saved{Fetched: c.now(), Source: c.URL, Body: body})
}

// Saved is the saved copy whatever its age, never a download: for those
// who must not wait on the network (a configuration being read).
func (c *Cache) Saved(check func([]byte) error) ([]byte, error) {
	s, err := c.read(check)
	if err != nil {
		return nil, err
	}
	return s.Body, nil
}

// Fetch downloads the document, without the file.
func (c *Cache) Fetch(ctx context.Context) ([]byte, error) {
	if err := safehttp.CheckURL(c.URL, false); err != nil {
		return nil, errors.Wrap(err, c.Code, c.What+" must be an HTTPS address")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL, nil)
	if err != nil {
		return nil, errors.Wrap(err, c.Code, "bad address for "+c.What)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := safehttp.Client(c.Client, nil, c.Max, false).Do(req) // #nosec G704 -- an HTTPS address the host set, checked above
	if err != nil {
		return nil, errors.Wrap(err, c.Code, c.What+" could not be downloaded")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New(c.Code, c.What+" answered "+strconv.Itoa(resp.StatusCode))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, c.Max+1))
	if err != nil || int64(len(body)) > c.Max {
		return nil, errors.New(c.Code, c.What+" could not be read")
	}
	if !json.Valid(body) {
		return nil, errors.New(c.Code, c.What+" is not JSON")
	}
	return body, nil
}

// read is the saved copy, if it is there, whole and accepted by check. A
// link in place of the file is refused (os.Root).
func (c *Cache) read(check func([]byte) error) (saved, error) {
	root, err := os.OpenRoot(filepath.Dir(c.Path))
	if err != nil {
		return saved{}, err
	}
	defer func() { _ = root.Close() }() // #nosec G104 -- read only
	b, err := atomicfile.Read(root, filepath.Base(c.Path), c.Max+4096)
	if err != nil {
		return saved{}, err
	}
	var s saved
	if err := json.Unmarshal(b, &s); err != nil || len(s.Body) == 0 || check(s.Body) != nil {
		return saved{}, errors.New(c.Code, "the saved copy of "+c.What+" is damaged")
	}
	return s, nil
}

// write replaces the file atomically: a reader never sees half of it.
func (c *Cache) write(s saved) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // <, > and & as they are: the copy stays the size of the document
	if err := enc.Encode(s); err != nil {
		return errors.Wrap(err, c.Code, c.What+" could not be encoded")
	}
	dir := filepath.Dir(c.Path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return errors.Wrap(err, c.Code, c.What+" could not be saved")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return errors.Wrap(err, c.Code, c.What+" could not be saved")
	}
	defer func() { _ = root.Close() }() // #nosec G104 -- Write already synced file and dir
	if err := atomicfile.Write(root, filepath.Base(c.Path), buf.Bytes()); err != nil {
		return errors.Wrap(err, c.Code, c.What+" could not be saved")
	}
	return nil
}

// fresh: s is from URL and younger than MaxAge. A copy dated in the
// future (a clock put back, a file changed by hand) is not: it would
// never be refreshed.
func (c *Cache) fresh(s saved) bool {
	age := c.now().Sub(s.Fetched)
	return s.Source == c.URL && age >= 0 && age < c.maxAge()
}

func (c *Cache) maxAge() time.Duration {
	if c.MaxAge > 0 {
		return c.MaxAge
	}
	return 24 * time.Hour
}

func (c *Cache) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}
