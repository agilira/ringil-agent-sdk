// python_test.go: a session keeps what it worked out, and gives it back whole
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package python

import (
	"bytes"
	"context"
	stderrors "errors"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/sandbox"
)

// session is one in the sandbox, with the Python that RINGIL_PYTHON names, one
// with the libraries, or else the system's own: on Linux alone, where the
// sandbox sees it.
func session(t *testing.T) *Session {
	t.Helper()
	cfg := Config{Dir: t.TempDir(), MaxOutput: 2000, Python: os.Getenv("RINGIL_PYTHON")}
	switch exe, err := exec.LookPath("python3"); {
	case cfg.Python != "":
		home := filepath.Dir(cfg.Python)
		if filepath.Base(home) == "bin" {
			home = filepath.Dir(home)
		}
		cfg.Mounts = []sandbox.Mount{{Source: home}}
	case runtime.GOOS != "linux" || err != nil:
		t.Skip("no Python for the sandbox: RINGIL_PYTHON is not said")
	default:
		cfg.Python = exe
	}
	box, err := sandbox.New()
	if err != nil {
		if os.Getenv("RINGIL_REQUIRE_SANDBOX") != "" {
			t.Fatal(err)
		}
		t.Skip(err)
	}
	cfg.Sandbox = box
	s := New(cfg)
	t.Cleanup(s.Close)
	return s
}

type try struct{ code, want string }

// unixTries are of what Windows has not.
func unixTries() []try {
	if runtime.GOOS == "windows" {
		return nil
	}
	return []try{
		{"import subprocess\nsubprocess.run(['echo', 'dal programma']);", "dal programma\n"},
		{"import os\nif os.fork() == 0: print('figlio')\nelse: os.wait()", "figlio\n"},
		{"x", "41\n"}, // and the answers keep their order
	}
}

func TestSession(t *testing.T) {
	s := session(t)
	for i, c := range append([]try{
		{"x = 41\nopen('a.txt', 'w').write('è')", "1\n"}, // the value of the last line
		{"x + 1", "42\n"},
		{"print('prima'); x", "prima\n41\n"},
		{"x;", ""},
		{"import sys; sys.stdout.close()", ""},
		{"sys.stdout = None; x", ""},
		{"import os; os.listdir()", "['a.txt']\n"},
		{"os.close(1); os.close(0)", ""},
		{"open('random.py', 'w').write('1/0'); import tempfile, secrets", ""},
	}, unixTries()...) {
		if r, err := s.Run(t.Context(), c.code); err != nil || r.Failed || r.Text != c.want || r.Fresh != (i == 0) {
			t.Errorf("%q: %+v %v", c.code, r, err)
		}
	}
	if data, _ := os.ReadFile(filepath.Join(s.cfg.Dir, "a.txt")); string(data) != "è" {
		t.Errorf("%q", data)
	}
}

var ownLines = regexp.MustCompile(`exec\(compile|<string>`)

// An error is told with the code's own lines, not the session's, and what it
// left goes in no other answer.
func TestSessionTellsErrors(t *testing.T) {
	s := session(t)
	full := "OSError"
	if runtime.GOOS == "windows" {
		full = "KeyboardInterrupt"
	}
	tries := []try{
		{"def g():\n    return 1/0\ng()", "return 1/0"},
		{"x ++", "SyntaxError"},
		{"import sys; sys.exit(3)", "ended itself: 3"},
		{"input()", "EOFError"},
		{"def f(): return f()\nf()", "RecursionError"},
		{"print('a' * 5000); 1/0", "bytes left out"},
		{"raise ValueError('b' * 50000)", "bytes left out"},
		{"while True: print('c' * 9999)", full},
	}
	if runtime.GOOS != "darwin" { // it has no limit of memory
		tries = append(tries, try{"len(b'x' * (5 << 30))", "MemoryError"})
	}
	for _, c := range tries {
		failsWith(t, s, c)
		if r, err := s.Run(t.Context(), "1"); err != nil || r.Text != "1\n" {
			t.Errorf("after %q: %+v %v", c.code, r, err)
		}
	}
}

func failsWith(t *testing.T, s *Session, c try) {
	t.Helper()
	r, err := s.Run(t.Context(), c.code)
	okWant := strings.Contains(r.Text, c.want) || (c.want == "OSError" && strings.Contains(r.Text, "KeyboardInterrupt"))
	if err != nil || !r.Failed || len(r.Text) > 2100 || !okWant || ownLines.MatchString(r.Text) {
		t.Errorf("%q: %+v %v", c.code, r, err)
	}
}

// Stopped, by its time or by itself, it starts again with nothing of before.
func TestSessionStopped(t *testing.T) {
	s := session(t)
	if _, err := s.Run(t.Context(), "x = 1"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	if _, err := s.Run(ctx, "while True: pass"); !stderrors.Is(err, context.DeadlineExceeded) {
		t.Errorf("%v", err)
	}
	if r, err := s.Run(t.Context(), "x"); err != nil || !r.Fresh || !strings.Contains(r.Text, "NameError") {
		t.Errorf("%+v %v", r, err)
	}
	if _, err := s.Run(t.Context(), "import os; os._exit(0)"); !errors.HasCode(err, ErrStopped) {
		t.Errorf("%v", err)
	}
	if r, err := s.Run(t.Context(), "2"); err != nil || r.Text != "2\n" {
		t.Errorf("%+v %v", r, err)
	}
}

// Code that waits its turn no longer than it can loses nobody's work, an answer
// too long to be read holds nobody, and Close does not wait for the code.
func TestSessionEnds(t *testing.T) {
	s := session(t)
	if _, err := s.Run(t.Context(), "x = 1"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.Run(ctx, "x = 2"); !stderrors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
	if r, err := s.Run(t.Context(), "x"); err != nil || r.Fresh || r.Text != "1\n" {
		t.Errorf("%+v %v", r, err)
	}
	if _, err := s.Run(t.Context(), "import os\nfor n in range(3, 20):\n    try: os.write(n, b'a' * (70 << 20))\n    except OSError: pass"); !errors.HasCode(err, ErrStopped) {
		t.Errorf("%v", err)
	}
	ended := make(chan error, 1)
	go func() {
		_, err := s.Run(t.Context(), "while True: pass")
		ended <- err
	}()
	time.Sleep(300 * time.Millisecond)
	s.Close()
	if err := <-ended; !errors.HasCode(err, ErrStopped) {
		t.Errorf("%v", err)
	}
	if _, err := s.Run(t.Context(), "1"); !errors.HasCode(err, ErrStopped) {
		t.Errorf("%v", err)
	}
}

// A chart left open comes back as a picture, once, and a table whole: with a
// Python that has the libraries.
func TestSessionCharts(t *testing.T) {
	if os.Getenv("RINGIL_PYTHON") == "" {
		t.Skip("RINGIL_PYTHON is not said")
	}
	s := session(t)
	for i, c := range []struct {
		code, want string
		pictures   int
	}{
		{"import pandas as pd, matplotlib.pyplot as plt\nd = pd.DataFrame({'mese': ['gen', 'feb'], 'euro': [10, 20]})\nd.plot.bar(x='mese')\nplt.show()\nd", "  mese  euro\n0  gen    10\n1  feb    20\n", 1},
		{"int(d.euro.sum())", "30\n", 0},
		{"plt.figure(figsize=(400, 300)); plt.plot([1, 2]);", "", 1}, // drawn smaller
		{"for _ in range(6): plt.figure()", "[2 more charts are not shown: at most 4 at a time]\n", 4},
	} {
		r, err := s.Run(t.Context(), c.code)
		if err != nil || r.Failed || r.Text != c.want || len(r.Pictures) != c.pictures {
			t.Errorf("%d: %d pictures, %q %v", i, len(r.Pictures), r.Text, err)
		}
		for _, p := range r.Pictures {
			if !bytes.HasPrefix(p, []byte("\x89PNG")) {
				t.Errorf("no picture: %.20q", p)
			}
		}
	}
}

// Why it does not start is told.
func TestSessionTellsWhyItEnds(t *testing.T) {
	s := session(t)
	s.cfg.Env = map[string]string{"PYTHONHOME": "/nowhere"}
	if _, err := s.Run(t.Context(), "1"); !errors.HasCode(err, ErrStart) || !strings.Contains(err.Error(), "encodings") {
		t.Errorf("%v", err)
	}
}

// With no sandbox there is no session.
func TestSessionNeedsSandbox(t *testing.T) {
	if _, err := New(Config{Python: "python3"}).Run(t.Context(), "1"); !errors.HasCode(err, ErrStart) {
		t.Errorf("%v", err)
	}
}

// Each piece of code starts in the session's folder. A text left open is all
// there after the code; of what a library ends at its closing, the paths are
// told until then.
func TestSessionFilesLeftOpen(t *testing.T) {
	s := session(t)
	for _, c := range []struct {
		code, want string
		open       int
	}{
		{"import os; os.mkdir('giu'); os.chdir('giu')", "", 0},
		{"f = open('a.txt', 'w'); f.write('ciao'); g = open('a.txt'); None", "", 0},
		{"g.read()", "'ciao'\n", 0},
		{"import zipfile; z = zipfile.ZipFile('b.zip', 'w')", "", 1},
		{"1", "1\n", 1},
		{"z.close(); z = open('b.zip', 'ab'); os.chdir('giu')", "", 1},
		{"z.close()", "", 0},
		{"import tempfile; x = tempfile.TemporaryFile()", "", 0},
		{"def h():\n    y = open('c.bin', 'wb'); k = [y]; k.append(k)\nh()", "", 0}, // in a ring nobody has
	} {
		r, err := s.Run(t.Context(), c.code)
		if err != nil || r.Text != c.want || len(r.Open) != c.open {
			t.Errorf("%q: %+v %v", c.code, r, err)
		}
		if c.open == 1 && len(r.Open) == 1 && !sameFile(t, r.Open[0], filepath.Join(s.cfg.Dir, "b.zip")) {
			t.Errorf("%q", r.Open)
		}
	}
}

func sameFile(t *testing.T, a, b string) bool {
	t.Helper()
	x, err := os.Stat(a)
	y, err2 := os.Stat(b)
	return err == nil && err2 == nil && os.SameFile(x, y)
}

// A chart is a PNG that can be read, and nothing else.
func TestValidPNG(t *testing.T) {
	if validPNG(nil) || validPNG([]byte("not a png")) || validPNG([]byte("\x89PNG\r\n\x1a\nbroken")) {
		t.Error("validPNG accepted invalid payload")
	}
	var good bytes.Buffer
	if err := png.Encode(&good, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	if !validPNG(good.Bytes()) {
		t.Error("validPNG rejected valid PNG")
	}
}

func TestSessionHardening(t *testing.T) {
	s := session(t)
	// bytes path in open() is reported via os.fsdecode.
	r, err := s.Run(t.Context(), "fb = open(b'bytes_open.zip', 'wb')")
	if err != nil || len(r.Open) != 1 || !sameFile(t, r.Open[0], filepath.Join(s.cfg.Dir, "bytes_open.zip")) {
		t.Errorf("bytes path open: %+v %v", r, err)
	}
	_, _ = s.Run(t.Context(), "fb.close()")

	// A background thread left alive restarts the session before returning.
	if _, err := s.Run(t.Context(), "import threading, time\nthreading.Thread(target=time.sleep, args=(30,), daemon=True).start()"); err != nil {
		t.Fatal(err)
	}
	r2, err := s.Run(t.Context(), "1")
	if err != nil || !r2.Fresh || r2.Text != "1\n" {
		t.Errorf("expected fresh session after leaked thread: %+v %v", r2, err)
	}

	// Forged JSON line on FD 4 without matching id fails with ErrStopped.
	if _, err := s.Run(t.Context(), `import os; os.write(4, b'{"id":"forged","text":"spoof","failed":false,"pictures":[],"open":[]}\n')`); !errors.HasCode(err, ErrStopped) {
		t.Errorf("forged FD 4 response was accepted: %v", err)
	}
}
