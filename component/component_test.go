package component

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agilira/go-errors"
)

// release stands for where components are published: it serves body at
// /ffmpeg, counting the fetches.
type release struct {
	srv     *httptest.Server
	body    atomic.Value // []byte
	fetches atomic.Int32
	slow    time.Duration
}

func newRelease(t *testing.T, body []byte) *release {
	t.Helper()
	r := &release{}
	r.body.Store(body)
	r.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/ffmpeg":
			r.fetches.Add(1)
			time.Sleep(r.slow)
			_, _ = w.Write(r.body.Load().([]byte))
		case "/moved":
			http.Redirect(w, req, r.srv.URL+"/ffmpeg", http.StatusFound)
		case "/to-http":
			http.Redirect(w, req, "http://"+req.Host+"/ffmpeg", http.StatusFound)
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(r.srv.Close)
	return r
}

// manifest names body, as served at path.
func (r *release) manifest(path string, body []byte) Component {
	sum := sha256.Sum256(body)
	return Component{Name: "ffmpeg", Version: "9.1", Files: map[string]File{
		Platform(): {URL: r.srv.URL + path, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(body))},
	}}
}

func (r *release) store(t *testing.T) *Store {
	t.Helper()
	return &Store{Dir: filepath.Join(t.TempDir(), "components"), Client: r.srv.Client()}
}

var program = []byte("#!/bin/sh\necho ffmpeg\n")

func TestEnsureInstallsOnceAndPrivately(t *testing.T) {
	r := newRelease(t, program)
	s := r.store(t)
	c := r.manifest("/ffmpeg", program)
	if _, ok := s.Path(c); ok {
		t.Fatal("installed before Ensure")
	}
	path, err := s.Ensure(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != string(program) {
		t.Fatalf("installed %q, %v", got, err)
	}
	if _, err := s.Ensure(context.Background(), c); err != nil || r.fetches.Load() != 1 {
		t.Fatalf("second Ensure fetched again: %d, %v", r.fetches.Load(), err)
	}
	if p, ok := (&Store{Dir: s.Dir}).Path(c); !ok || p != path {
		t.Fatalf("a new process does not find it: %q %v", p, ok)
	}
	assertPrivate(t, s.Dir, filepath.Dir(path), path)
}

// assertPrivate: each path is its owner's alone (0700).
func assertPrivate(t *testing.T, paths ...string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		return
	}
	for _, p := range paths {
		if info, err := os.Stat(p); err != nil || info.Mode().Perm() != 0o700 {
			t.Errorf("%s is not 0700: %v %v", p, info, err)
		}
	}
}

func TestEnsureRefusesWhatIsNotNamed(t *testing.T) {
	cases := map[string][]byte{
		"altered":   []byte("#!/bin/sh\nrm -rf ~\n "),
		"truncated": program[:len(program)-3],
		"longer":    append(append([]byte{}, program...), "tail"...),
	}
	for name, served := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRelease(t, served)
			s := r.store(t)
			_, err := s.Ensure(context.Background(), r.manifest("/ffmpeg", program))
			if !errors.HasCode(err, ErrIntegrity) {
				t.Fatalf("got %v, want ErrIntegrity", err)
			}
			assertNothingLeft(t, s)
		})
	}
}

// assertNothingLeft: a refused fetch leaves no executable and no partial
// file.
func assertNothingLeft(t *testing.T, s *Store) {
	t.Helper()
	entries, _ := os.ReadDir(filepath.Join(s.Dir, "ffmpeg", "9.1"))
	for _, e := range entries {
		if e.Name() != ".lock" {
			t.Errorf("left behind: %s", e.Name())
		}
	}
}

func TestEnsureFollowsHTTPSRedirectsOnly(t *testing.T) {
	r := newRelease(t, program)
	if _, err := r.store(t).Ensure(context.Background(), r.manifest("/moved", program)); err != nil {
		t.Fatalf("https redirect: %v", err)
	}
	_, err := r.store(t).Ensure(context.Background(), r.manifest("/to-http", program))
	if !errors.HasCode(err, ErrFetch) {
		t.Fatalf("redirect to http: got %v, want ErrFetch", err)
	}
}

func TestEnsureRefusesManifestsNotToTrust(t *testing.T) {
	r := newRelease(t, program)
	good := r.manifest("/ffmpeg", program)
	f := good.Files[Platform()]
	bad := map[string]Component{
		"http":         withFile(good, File{URL: strings.Replace(f.URL, "https:", "http:", 1), SHA256: f.SHA256, Size: f.Size}),
		"no digest":    withFile(good, File{URL: f.URL, SHA256: "abc", Size: f.Size}),
		"no size":      withFile(good, File{URL: f.URL, SHA256: f.SHA256}),
		"huge":         withFile(good, File{URL: f.URL, SHA256: f.SHA256, Size: maxSize + 1}),
		"path version": {Name: "ffmpeg", Version: "../../bin", Files: good.Files},
		"path name":    {Name: "a/b", Version: "1", Files: good.Files},
	}
	for name, c := range bad {
		t.Run(name, func(t *testing.T) {
			_, err := r.store(t).Ensure(context.Background(), c)
			if !errors.HasCode(err, ErrManifest) {
				t.Fatalf("got %v, want ErrManifest", err)
			}
		})
	}
	other := Component{Name: "ffmpeg", Version: "9.1", Files: map[string]File{"plan9/mips": f}}
	if _, err := r.store(t).Ensure(context.Background(), other); !errors.HasCode(err, ErrPlatform) {
		t.Fatalf("other platform: got %v, want ErrPlatform", err)
	}
}

func withFile(c Component, f File) Component {
	return Component{Name: c.Name, Version: c.Version, Files: map[string]File{Platform(): f}}
}

func TestAChangedFileIsNeverRunButFetchedAgain(t *testing.T) {
	r := newRelease(t, program)
	s := r.store(t)
	c := r.manifest("/ffmpeg", program)
	path, err := s.Ensure(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	tampered := append([]byte{}, program...)
	tampered[0] = 'X' // same size, other bytes
	if err := os.WriteFile(path, tampered, 0o700); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(time.Minute)
	_ = os.Chtimes(path, future, future)
	if _, ok := s.Path(c); ok {
		t.Fatal("a changed file is taken")
	}
	if _, err := s.Ensure(context.Background(), c); err != nil || r.fetches.Load() != 2 {
		t.Fatalf("not fetched again: %d %v", r.fetches.Load(), err)
	}
	if got, _ := os.ReadFile(path); string(got) != string(program) {
		t.Fatalf("still %q", got)
	}
}

func TestConcurrentEnsuresFetchOnce(t *testing.T) {
	r := newRelease(t, program)
	r.slow = 100 * time.Millisecond
	s := r.store(t)
	c := r.manifest("/ffmpeg", program)
	var wg sync.WaitGroup
	errs := make(chan error, 6)
	for range 6 {
		wg.Go(func() {
			// a store each: another process
			_, err := (&Store{Dir: s.Dir, Client: s.Client}).Ensure(context.Background(), c)
			errs <- err
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if n := r.fetches.Load(); n != 1 {
		t.Fatalf("fetched %d times, want 1", n)
	}
}

func TestANewVersionReplacesTheOld(t *testing.T) {
	r := newRelease(t, program)
	s := r.store(t)
	old := r.manifest("/ffmpeg", program)
	oldPath, err := s.Ensure(context.Background(), old)
	if err != nil {
		t.Fatal(err)
	}
	next := r.manifest("/ffmpeg", program)
	next.Version = "9.2"
	if _, err := s.Ensure(context.Background(), next); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Dir(oldPath)); !os.IsNotExist(err) {
		t.Fatalf("old version still there: %v", err)
	}
}

func TestAFailedFetchSaysSoAndLeavesNothing(t *testing.T) {
	r := newRelease(t, program)
	s := r.store(t)
	_, err := s.Ensure(context.Background(), r.manifest("/missing", program))
	if !errors.HasCode(err, ErrFetch) {
		t.Fatalf("got %v, want ErrFetch", err)
	}
	assertNothingLeft(t, s)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Ensure(ctx, r.manifest("/ffmpeg", program)); err == nil {
		t.Fatal("a cancelled Ensure installed")
	}
}

func TestAFolderNotPrivateIsRefused(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("folder modes are Unix")
	}
	r := newRelease(t, program)
	s := r.store(t)
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(s.Dir, 0o777); err != nil { // #nosec G302 -- the case under test
		t.Fatal(err)
	}
	if _, err := s.Ensure(context.Background(), r.manifest("/ffmpeg", program)); !errors.HasCode(err, ErrDisk) {
		t.Fatalf("got %v, want ErrDisk", err)
	}
	if r.fetches.Load() != 0 {
		t.Fatal("fetched into a folder others can write")
	}
}
