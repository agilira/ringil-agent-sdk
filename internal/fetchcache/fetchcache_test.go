// fetchcache_test.go
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package fetchcache

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agilira/go-errors"
)

const code errors.ErrorCode = "TEST_CACHE"

// server answers body, or the status in status when it is not zero.
func server(t *testing.T, body string, status *atomic.Int32) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	hits := &atomic.Int32{}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		if s := status.Load(); s != 0 {
			w.WriteHeader(int(s))
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, hits
}

func cache(t *testing.T, srv *httptest.Server) *Cache {
	t.Helper()
	return &Cache{Path: filepath.Join(t.TempDir(), "d", "doc.json"), URL: srv.URL, Max: 1 << 20, Code: code, What: "the list", Client: srv.Client()}
}

// accept takes any object with a non-empty "data".
func accept(b []byte) error {
	var v struct{ Data []int }
	if err := json.Unmarshal(b, &v); err != nil || len(v.Data) == 0 {
		return errors.New(code, "no data")
	}
	return nil
}

// Downloaded once, used from the file while fresh, downloaded again when
// old; the old copy serves, with the error, when the download fails.
func TestLoadCaches(t *testing.T) {
	status := &atomic.Int32{}
	srv, hits := server(t, `{"data":[1]}`, status)
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	c := cache(t, srv)
	c.Now = func() time.Time { return now }
	load := func(wantHits int32, wantErr bool) {
		t.Helper()
		b, err := c.Load(context.Background(), accept)
		if (err != nil) != wantErr || string(b) != `{"data":[1]}` || hits.Load() != wantHits {
			t.Fatalf("%q, %v, %d downloads (want %d)", b, err, hits.Load(), wantHits)
		}
	}
	load(1, false)
	load(1, false)
	if fi, err := os.Stat(c.Path); err != nil || runtime.GOOS != "windows" && fi.Mode().Perm()&0o077 != 0 {
		t.Fatalf("file %v %v", fi, err)
	}
	now = now.Add(25 * time.Hour)
	status.Store(http.StatusBadGateway)
	load(2, true)
	status.Store(0)
	load(3, false)
}

func TestNeedsHTTPS(t *testing.T) {
	c := &Cache{Path: filepath.Join(t.TempDir(), "doc.json"), URL: "http://example.com/x", Max: 10, Code: code, What: "the list"}
	if _, err := c.Load(context.Background(), accept); !errors.HasCode(err, code) {
		t.Fatalf("plain HTTP: %v", err)
	}
}

// A copy saved from another address is not used for this one.
func TestSourceChecked(t *testing.T) {
	srv, hits := server(t, `{"data":[1]}`, &atomic.Int32{})
	c := cache(t, srv)
	other := *c
	other.URL = "https://elsewhere.example/x"
	if err := other.write(saved{Fetched: time.Now(), Source: other.URL, Body: []byte(`{"data":[2]}`)}); err != nil {
		t.Fatal(err)
	}
	if b, err := c.Load(context.Background(), accept); err != nil || hits.Load() != 1 || string(b) != `{"data":[1]}` {
		t.Fatalf("%q %v, %d downloads", b, err, hits.Load())
	}
}

// A saved copy check refuses is downloaded again.
func TestTamperedCopyRefused(t *testing.T) {
	srv, hits := server(t, `{"data":[1]}`, &atomic.Int32{})
	c := cache(t, srv)
	if err := os.MkdirAll(filepath.Dir(c.Path), 0o700); err != nil {
		t.Fatal(err)
	}
	bad := `{"fetched":"2099-01-01T00:00:00Z","source":"` + srv.URL + `","body":{"data":[]}}`
	if err := os.WriteFile(c.Path, []byte(bad), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Load(context.Background(), accept); err != nil || hits.Load() != 1 {
		t.Fatalf("%v, %d downloads", err, hits.Load())
	}
}

// A download check refuses is an error and is not saved.
func TestRefusedDownload(t *testing.T) {
	srv, _ := server(t, `{"data":[]}`, &atomic.Int32{})
	c := cache(t, srv)
	if _, err := c.Load(context.Background(), accept); !errors.HasCode(err, code) {
		t.Fatalf("refused document: %v", err)
	}
	if _, err := os.Stat(c.Path); !os.IsNotExist(err) {
		t.Fatalf("refused document saved: %v", err)
	}
}

func TestTooLargeOrNotJSON(t *testing.T) {
	for _, body := range []string{`{"data":[` + strings.Repeat("1,", 1<<20) + `1]}`, `not json`} {
		srv, _ := server(t, body, &atomic.Int32{})
		c := cache(t, srv)
		if _, err := c.Fetch(context.Background()); !errors.HasCode(err, code) {
			t.Errorf("%.20q: %v", body, err)
		}
	}
}

func TestSymlinkRefused(t *testing.T) {
	dir := t.TempDir()
	real := &Cache{Path: filepath.Join(dir, "real.json"), URL: "https://example.com", Max: 1 << 10, Code: code, What: "the list"}
	if err := real.write(saved{Fetched: time.Now(), Source: real.URL, Body: []byte(`{"data":[1]}`)}); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "doc.json")
	if err := os.Symlink(real.Path, link); err != nil {
		t.Skipf("symlink: %v", err)
	}
	c := *real
	c.Path = link
	if _, err := c.read(accept); err == nil {
		t.Fatal("symlink accepted")
	}
}

// Saved reads the copy whatever its age, and never downloads.
func TestSaved(t *testing.T) {
	srv, hits := server(t, `{"data":[1]}`, &atomic.Int32{})
	c := cache(t, srv)
	if _, err := c.Saved(accept); err == nil {
		t.Fatal("no copy, no error")
	}
	if _, err := c.Load(context.Background(), accept); err != nil {
		t.Fatal(err)
	}
	c.Now = func() time.Time { return time.Now().Add(1000 * time.Hour) }
	if b, err := c.Saved(accept); err != nil || string(b) != `{"data":[1]}` || hits.Load() != 1 {
		t.Fatalf("%q %v %d", b, err, hits.Load())
	}
}
