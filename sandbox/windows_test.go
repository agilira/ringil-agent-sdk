// windows_test.go: the AppContainer backend, exercised for real
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build windows

package sandbox

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// The sandboxed program is this package's tests, put where the sandbox may
// read it and run in helper mode: RINGIL_SANDBOX_HELPER says what to do.
func TestMain(m *testing.M) {
	if what := os.Getenv("RINGIL_SANDBOX_HELPER"); what != "" {
		os.Exit(helper(what, os.Args[len(os.Args)-1]))
	}
	if host := os.Getenv("RINGIL_SANDBOX_HOST"); host != "" {
		os.Exit(hostAndHang(host))
	}
	os.Exit(m.Run())
}

// helper does one thing and says what happened on stdout: "ok …" or
// "denied …". It returns the exit code.
func helper(what, arg string) int {
	if do, ok := helpers[what]; ok {
		return do(arg)
	}
	return 2
}

var helpers = map[string]func(arg string) int{
	"read": func(arg string) int {
		b, err := os.ReadFile(arg)
		return say(err, "read "+string(b))
	},
	"write":  func(arg string) int { return say(os.WriteFile(arg, []byte("from the sandbox"), 0o600), "wrote") },
	"rename": func(arg string) int { return say(os.Rename(arg, arg+".moved"), "renamed") },
	"remove": func(arg string) int { return say(os.Remove(arg), "removed") },
	"list": func(arg string) int {
		_, err := os.ReadDir(arg)
		return say(err, "listed")
	},
	"dial": func(arg string) int {
		c, err := net.DialTimeout("tcp", arg, 3*time.Second)
		if err == nil {
			_ = c.Close()
		}
		return say(err, "connected")
	},
	"env": func(string) int {
		fmt.Println(strings.Join(os.Environ(), "\n"))
		return 0
	},
	"echo": func(string) int {
		_, _ = io.Copy(os.Stdout, os.Stdin)
		return 0
	},
	"exit":  func(string) int { return 7 },
	"spawn": spawnAndWait, // a child that outlives the parent, writing its pid
	"sleep": func(string) int {
		time.Sleep(time.Hour)
		return 0
	},
	"alloc": func(string) int {
		b := make([]byte, 512<<20)
		for i := range b {
			b[i] = 1
		}
		return say(nil, "allocated")
	},
}

func say(err error, ok string) int {
	if err != nil {
		fmt.Println("denied", err)
		return 1
	}
	fmt.Println("ok", ok)
	return 0
}

func spawnAndWait(pidFile string) int {
	self, _ := os.Executable()
	attr := &os.ProcAttr{Env: append(os.Environ(), "RINGIL_SANDBOX_HELPER=sleep"), Files: []*os.File{nil, nil, nil}}
	p, err := os.StartProcess(self, []string{self, "x"}, attr)
	if err != nil {
		return say(err, "")
	}
	_ = os.WriteFile(pidFile, fmt.Append(nil, p.Pid), 0o600)
	time.Sleep(time.Hour)
	return 0
}

// bench is a run's folders: the program's (read-only), a writable one,
// and the user's other files, never granted.
type bench struct {
	bin, work, private string
	exe                string
}

// helperProgram is these tests built without the race detector, whatever
// they run with themselves: each of the many programs started here would ask
// Windows for its memory at a fixed address, and now and then one finds it
// taken and ends before it begins (1/1, error 487).
var helperProgram = sync.OnceValues(func() ([]byte, error) {
	dir, err := os.MkdirTemp("", "ringil-helper-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	exe := filepath.Join(dir, "helper.exe")
	if out, err := exec.Command("go", "test", "-c", "-o", exe, ".").CombinedOutput(); err != nil {
		return nil, fmt.Errorf("the helper is not built: %w: %s", err, out)
	}
	return os.ReadFile(exe)
})

func newBench(t *testing.T) bench {
	t.Helper()
	root := t.TempDir()
	b := bench{bin: filepath.Join(root, "bin"), work: filepath.Join(root, "work"), private: filepath.Join(root, "private")}
	for _, d := range []string{b.bin, b.work, b.private} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	b.exe = filepath.Join(b.bin, "helper.exe")
	data, err := helperProgram()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b.exe, data, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(b.private, "secret.txt"), []byte("the user's secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	return b
}

func (b bench) mounts() []Mount {
	return []Mount{{Source: b.bin}, {Source: b.work, Writable: true}}
}

// run runs the helper doing what with arg, and returns its output.
func (b bench) run(t *testing.T, ctx context.Context, spec Spec, what, arg string) (string, error) {
	t.Helper()
	sb, err := New()
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	spec.Argv = []string{b.exe, arg}
	if spec.Mounts == nil {
		spec.Mounts = b.mounts()
	}
	if spec.Env == nil {
		spec.Env = map[string]string{}
	}
	spec.Env["RINGIL_SANDBOX_HELPER"] = what
	spec.Stdout, spec.Stderr = &out, &out
	p, err := sb.Start(ctx, spec)
	if err != nil {
		t.Logf("%s %s did not start: %v", what, arg, err) // most tests look at the output alone
		return "", err
	}
	if err = p.Wait(); err != nil {
		t.Logf("%s %s ended: %v", what, arg, err)
	}
	return strings.TrimSpace(out.String()), err
}

func TestWindowsGrantsAndDenies(t *testing.T) {
	b := newBench(t)
	ctx := context.Background()
	if err := os.WriteFile(filepath.Join(b.work, "in.txt"), []byte("granted"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		what, arg, want string
	}{
		{"read", filepath.Join(b.work, "in.txt"), "ok read granted"},
		{"write", filepath.Join(b.work, "out.txt"), "ok wrote"},
		{"read", filepath.Join(b.private, "secret.txt"), "denied"},
		{"list", b.private, "denied"},
		{"write", filepath.Join(b.private, "planted.txt"), "denied"},
		{"write", filepath.Join(b.bin, "planted.txt"), "denied"},
		{"write", b.exe, "denied"},
		{"list", os.Getenv("USERPROFILE"), "denied"},
		{"read", filepath.Join(os.Getenv("SystemRoot"), "win.ini"), "ok"},
		{"write", filepath.Join(os.Getenv("SystemRoot"), "Temp", "ringil-planted.txt"), "denied"},
	}
	for _, c := range cases {
		out, err := b.run(t, ctx, Spec{}, c.what, c.arg)
		if !strings.HasPrefix(out, c.want) {
			t.Errorf("%s %s: got %q (%v), want %q…", c.what, c.arg, out, err, c.want)
		}
	}
	if _, err := os.Stat(filepath.Join(b.private, "planted.txt")); err == nil {
		t.Error("the sandbox wrote into the user's files")
	}
}

func TestWindowsHiddenAndReadOnlyPaths(t *testing.T) {
	b := newBench(t)
	for _, d := range []string{"keys", "hooks", ".git", ".git/hooks"} {
		if err := os.Mkdir(filepath.Join(b.work, d), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(b.work, d, "f.txt"), []byte(filepath.Base(d)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	paths := []string{b.work, filepath.Join(b.work, "keys"), filepath.Join(b.work, "hooks"), filepath.Join(b.work, ".git"),
		filepath.Join(b.work, ".git", "hooks"), filepath.Join(b.work, ".git", "f.txt")}
	before := permissions(t, paths)
	spec := Spec{Mounts: []Mount{{Source: b.bin}, {Source: b.work, Writable: true, Hide: []string{"keys"}, ReadOnly: []string{"hooks", ".git/hooks"}}}}
	ctx := context.Background()
	w := func(rel ...string) string { return filepath.Join(append([]string{b.work}, rel...)...) }
	for _, c := range []struct{ what, arg, want string }{
		{"read", w("keys", "f.txt"), "denied"},
		{"list", w("keys"), "denied"},
		{"rename", w("keys"), "denied"},
		{"read", w("hooks", "f.txt"), "ok read hooks"},
		{"write", w("hooks", "f.txt"), "denied"},
		{"write", w("hooks", "new.txt"), "denied"},
		{"remove", w("hooks", "f.txt"), "denied"},
		{"rename", w("hooks"), "denied"},
		{"read", w(".git", "hooks", "f.txt"), "ok read hooks"},
		{"write", w(".git", "hooks", "f.txt"), "denied"},
		{"rename", w(".git", "hooks"), "denied"},
		{"rename", w(".git"), "denied"},
		{"write", w(".git", "f.txt"), "ok"},
		{"write", w(".git", "new.txt"), "ok"},
		{"remove", w(".git", "new.txt"), "ok"},
		{"write", w("other.txt"), "ok"},
		{"rename", w("other.txt"), "ok"},
	} {
		out, err := b.run(t, ctx, spec, c.what, c.arg)
		if !strings.HasPrefix(out, c.want) {
			t.Errorf("%s %s: got %q (%v), want %q…", c.what, c.arg, out, err, c.want)
		}
	}
	putBack(t, paths, before)
}

// permissions are the paths' DACLs, as SDDL.
func permissions(t *testing.T, paths []string) []string {
	t.Helper()
	out := make([]string, len(paths))
	for i, p := range paths {
		sd, err := windows.GetNamedSecurityInfo(p, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
		if err != nil {
			t.Fatal(err)
		}
		// The entries and the protection; not the auto-inherited mark,
		// which Windows sets on any change of an ACL.
		d := sd.String()
		d = d[strings.Index(d, "D:"):]
		out[i] = strings.Replace(strings.Replace(d, "D:PAI", "D:P", 1), "D:AI", "D:", 1)
	}
	return out
}

// A mount inside another gets its own access, never its parent's: a
// read-only one inside a writable one stays read-only, and what an inner
// mount hides stays hidden whatever the order of the mounts.
func TestWindowsNestedMounts(t *testing.T) {
	b := newBench(t)
	inner := filepath.Join(b.work, "inner")
	for _, d := range []string{inner, filepath.Join(inner, "keys")} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "f.txt"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	before := permissions(t, []string{b.work, inner, filepath.Join(inner, "keys")})
	outer := Mount{Source: b.work, Writable: true}
	ro := Mount{Source: inner, Hide: []string{"keys"}}
	for _, mounts := range [][]Mount{{{Source: b.bin}, outer, ro}, {{Source: b.bin}, ro, outer}} {
		spec := Spec{Mounts: mounts}
		for _, c := range []struct{ what, arg, want string }{
			{"write", filepath.Join(b.work, "top.txt"), "ok"},
			{"read", filepath.Join(inner, "f.txt"), "ok"},
			{"write", filepath.Join(inner, "f.txt"), "denied"},
			{"write", filepath.Join(inner, "new.txt"), "denied"},
			{"read", filepath.Join(inner, "keys", "f.txt"), "denied"},
		} {
			out, err := b.run(t, context.Background(), spec, c.what, c.arg)
			if !strings.HasPrefix(out, c.want) {
				t.Errorf("%s %s: got %q (%v), want %q…", c.what, c.arg, out, err, c.want)
			}
		}
	}
	putBack(t, []string{b.work, inner, filepath.Join(inner, "keys")}, before)
}

func TestWindowsNoNetwork(t *testing.T) {
	b := newBench(t)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	for _, addr := range []string{l.Addr().String(), "1.1.1.1:443", "[::1]:445", "127.0.0.1:445"} {
		out, _ := b.run(t, context.Background(), Spec{}, "dial", addr)
		if !strings.HasPrefix(out, "denied") {
			t.Errorf("dial %s from the sandbox: %q", addr, out)
		}
	}
}

func TestWindowsEnvironment(t *testing.T) {
	b := newBench(t)
	t.Setenv("RINGIL_HOST_SECRET", "host")
	out, err := b.run(t, context.Background(), Spec{Env: map[string]string{"GIVEN": "yes"}}, "env", "x")
	if err != nil {
		t.Fatal(err, out)
	}
	if strings.Contains(out, "RINGIL_HOST_SECRET") || !strings.Contains(out, "GIVEN=yes") || !strings.Contains(out, "SystemRoot=") || !strings.Contains(out, "APPDATA=") {
		t.Errorf("environment: %q", out)
	}
}

func TestWindowsExitCodeAndStdin(t *testing.T) {
	b := newBench(t)
	_, err := b.run(t, context.Background(), Spec{}, "exit", "x")
	var coded interface{ ExitCode() int }
	if !errors.As(err, &coded) || coded.ExitCode() != 7 {
		t.Errorf("exit code: %v", err)
	}
	sb, _ := New()
	var got bytes.Buffer
	p, err := sb.Start(context.Background(), Spec{Argv: []string{b.exe, "x"}, Mounts: b.mounts(), Env: map[string]string{"RINGIL_SANDBOX_HELPER": "echo"},
		Stdin: strings.NewReader("through stdin"), Stdout: &got})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Wait(); err != nil || got.String() != "through stdin" {
		t.Errorf("stdin: %q %v", got.String(), err)
	}
}

func TestWindowsCancelKillsEverything(t *testing.T) {
	b := newBench(t)
	pidFile := filepath.Join(b.work, "child.pid")
	ctx, cancel := context.WithCancel(context.Background())
	sb, _ := New()
	p, err := sb.Start(ctx, Spec{Argv: []string{b.exe, pidFile}, Mounts: b.mounts(), Env: map[string]string{"RINGIL_SANDBOX_HELPER": "spawn"}})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- p.Wait() }()
	pid := waitForPid(pidFile)
	if pid == 0 {
		cancel()
		t.Fatal("the child never started")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("wait after cancel: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("cancel did not end the run")
	}
	if alive(pid) {
		t.Error("the program's child outlived the run")
	}
}

// waitForPid reads the pid the helper writes, waiting up to 10 seconds;
// zero if none came.
func waitForPid(file string) uint32 {
	var pid uint32
	for i := 0; i < 100 && pid == 0; i++ {
		time.Sleep(100 * time.Millisecond)
		if data, err := os.ReadFile(file); err == nil {
			_, _ = fmt.Sscan(string(data), &pid)
		}
	}
	return pid
}

func alive(pid uint32) bool {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return false
	}
	defer func() { _ = windows.CloseHandle(h) }()
	ev, _ := windows.WaitForSingleObject(h, 0)
	return ev == uint32(windows.WAIT_TIMEOUT)
}

func TestWindowsLimits(t *testing.T) {
	b := newBench(t)
	out, err := b.run(t, context.Background(), Spec{Limits: Limits{Memory: 128 << 20}}, "alloc", "x")
	if err == nil || strings.Contains(out, "ok allocated") {
		t.Errorf("a 512 MiB allocation under a 128 MiB cap: %q %v", out, err)
	}
	out, err = b.run(t, context.Background(), Spec{Limits: Limits{Processes: 1}}, "spawn", filepath.Join(b.work, "p"))
	if err == nil || !strings.HasPrefix(out, "denied") {
		t.Errorf("a second process under a cap of one: %q %v", out, err)
	}
}

// After a run nothing names its AppContainer: the grants are revoked.
func TestWindowsNothingLeftGranted(t *testing.T) {
	b := newBench(t)
	if _, err := b.run(t, context.Background(), Spec{}, "exit", "x"); err == nil {
		t.Fatal("want the exit error")
	}
	for _, p := range []string{b.bin, b.work, b.exe} {
		if n := containerEntries(t, p); n != 0 {
			t.Errorf("%s keeps %d AppContainer entries", p, n)
		}
	}
}

// containerEntries counts the ACL entries of path naming an AppContainer
// SID (S-1-15-2-…) other than ALL APPLICATION PACKAGES.
func containerEntries(t *testing.T, path string) int {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil || dacl == nil {
		t.Fatal(err)
	}
	n := 0
	for _, s := range aceSIDs(t, dacl) {
		if strings.HasPrefix(s, "S-1-15-2-") && s != "S-1-15-2-1" {
			n++
		}
	}
	return n
}

func TestWindowsRefusesWhatItCannotGive(t *testing.T) {
	b := newBench(t)
	sb, _ := New()
	for name, spec := range map[string]Spec{
		"private home":     {Home: "C:/home"},
		"placed elsewhere": {Mounts: []Mount{{Source: b.work, Target: "C:/elsewhere"}}},
		"relative program": {Argv: []string{`..\helper.exe`}},
	} {
		if spec.Argv == nil {
			spec.Argv = []string{b.exe}
		}
		if p, err := sb.Start(context.Background(), spec); err == nil {
			_ = p.Wait()
			t.Errorf("%s: started", name)
		}
	}
}

// Regression: within compares Windows paths case-insensitively.
func TestWindowsWithinCaseInsensitive(t *testing.T) {
	if !within(`C:\Users\alice\secret`, `C:\Users\Alice`) {
		t.Errorf("within missed case-variant child path on Windows")
	}
	if within(`C:\Users\alice2\secret`, `C:\Users\Alice`) {
		t.Errorf("within matched sibling prefix collision")
	}
}

// Regression: validateEnv rejects case-variant reserved Windows variables
// and duplicate case-insensitive keys.
func TestWindowsEnvCaseInsensitive(t *testing.T) {
	for _, k := range []string{"Path", "SystemRoot", "ComSpec", "TEMP", "LOCALAPPDATA", "http_proxy", "HTTPS_PROXY"} {
		if err := validateEnv(map[string]string{k: "x"}); err == nil {
			t.Errorf("validateEnv accepted reserved var %q", k)
		}
	}
	if err := validateEnv(map[string]string{"Foo": "1", "foo": "2"}); err == nil {
		t.Errorf("validateEnv accepted case-duplicate env keys")
	}
}

// Regression: validACLBytes rejects empty/truncated ACLs and cutOff does
// not panic on malformed ledger entries.
func TestWindowsValidACLBytes(t *testing.T) {
	for _, bad := range [][]byte{nil, {}, {2, 0, 0, 0}, {2, 0, 4, 0, 0, 0, 0, 0}, {2, 0, 20, 0, 0, 0, 0, 0}} {
		if validACLBytes(bad) {
			t.Errorf("validACLBytes accepted %v", bad)
		}
	}
	c := cutOff{path: filepath.Join(t.TempDir(), "x")}
	if err := c.cut(); err == nil {
		t.Errorf("empty cutOff.cut succeeded")
	}
	if err := c.restore(); err == nil {
		t.Errorf("empty cutOff.restore succeeded")
	}
}

// Regression: program() prefers .exe over an extensionless file in PATH.
func TestWindowsProgramPrefersExe(t *testing.T) {
	dir := t.TempDir()
	bare := filepath.Join(dir, "tool")
	exe := filepath.Join(dir, "tool.exe")
	if err := os.WriteFile(bare, []byte("#!/bin/sh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, []byte("MZ"), 0o700); err != nil {
		t.Fatal(err)
	}
	got, err := program(Spec{Argv: []string{"tool"}, Path: []string{filepath.ToSlash(dir)}})
	if err != nil {
		t.Fatalf("program: %v", err)
	}
	if !strings.EqualFold(got, exe) {
		t.Fatalf("program picked %q, want %q", got, exe)
	}
}

// Of a folder that shows some paths alone the rest is out of reach, inside
// a wider mount too: neither listed nor written; and nothing of what the
// others hold there has its permissions changed.
func TestWindowsShow(t *testing.T) {
	b := newBench(t)
	at := func(rel string) string { return filepath.Join(b.work, filepath.FromSlash(rel)) }
	for _, f := range []string{"notes.txt", "shared/mine/f.txt", "shared/mine/keys/f.txt", "shared/theirs/f.txt", "shared/theirs/sub/.env", "shared/theirs/ro/f.txt", "shared/media/x.png", "shared/media/y.png"} {
		if err := os.MkdirAll(filepath.Dir(at(f)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at(f), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Link(at("shared/theirs/f.txt"), at("shared/mine/linked.txt")); err != nil {
		t.Fatal(err)
	}
	paths := []string{b.work, at("shared"), at("shared/mine"), at("shared/mine/f.txt"), at("shared/theirs"), at("shared/theirs/f.txt"), at("shared/media"), at("shared/media/x.png")}
	before := permissions(t, paths)
	shown := Mount{Source: at("shared"), Writable: true, Hide: []string{"mine/keys"}, Show: []string{"mine", "media/x.png", "gone"}}
	wide := Mount{Source: b.work, Writable: true}
	keeps := Mount{Source: b.work, Writable: true, Hide: []string{"shared/theirs/sub/.env", "shared/mine/keys/f.txt"}, ReadOnly: []string{"shared/theirs/ro", "shared/theirs/f.txt"}}
	bin := Mount{Source: b.bin}
	for _, mounts := range [][]Mount{{bin, shown}, {bin, wide, shown}, {bin, keeps, shown}, {bin, shown, keeps}} {
		for _, c := range []struct{ what, arg, want string }{
			{"read", "shared/mine/f.txt", "ok"},
			{"write", "shared/mine/new.txt", "ok"},
			{"read", "shared/media/x.png", "ok"},
			{"list", "shared/mine", "ok"},
			{"read", "shared/mine/keys/f.txt", "denied"},
			{"read", "shared/mine/linked.txt", "denied"},
			{"list", "shared", "denied"},
			{"write", "shared/new.txt", "denied"},
			{"rename", "shared", "denied"},
			{"list", "shared/theirs", "denied"},
			{"read", "shared/theirs/f.txt", "denied"},
			{"write", "shared/theirs/f.txt", "denied"},
			{"remove", "shared/theirs/f.txt", "denied"},
			{"list", "shared/theirs/sub", "denied"},
			{"read", "shared/theirs/ro/f.txt", "denied"},
			{"write", "shared/theirs/new.txt", "denied"},
			{"list", "shared/media", "denied"},
			{"read", "shared/media/y.png", "denied"},
		} {
			if out, err := b.run(t, context.Background(), Spec{Mounts: mounts}, c.what, at(c.arg)); !strings.HasPrefix(out, c.want) {
				t.Errorf("%d mounts, %s %s: got %q (%v), want %q…", len(mounts), c.what, c.arg, out, err, c.want)
			}
		}
	}
	putBack(t, paths, before)
}
