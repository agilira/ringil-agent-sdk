// pathsec_test.go: the gate's behaviour
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pathsec

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/agilira/go-errors"
)

// jail is a folder to keep paths in, with its anchor inside it.
func jail(t *testing.T) (*Resolver, string) {
	t.Helper()
	root := Real(t.TempDir())
	anchor := filepath.Join(root, "conf")
	if err := os.MkdirAll(anchor, 0o700); err != nil {
		t.Fatal(err)
	}
	r, err := New(anchor, []string{root})
	if err != nil {
		t.Fatal(err)
	}
	return r, root
}

func TestResolveInside(t *testing.T) {
	r, root := jail(t)
	for raw, want := range map[string]string{
		"notes.md":                       filepath.Join(root, "conf", "notes.md"),
		"../data/a.db":                   filepath.Join(root, "data", "a.db"),
		filepath.Join(root, "x", "y.md"): filepath.Join(root, "x", "y.md"),
		"":                               "",
	} {
		got, err := r.Resolve(raw)
		if err != nil || got != want {
			t.Errorf("%q: %q %v, want %q", raw, got, err, want)
		}
	}
}

func TestResolveOutside(t *testing.T) {
	r, root := jail(t)
	for _, raw := range []string{"../../x", filepath.Dir(root), filepath.Join(filepath.Dir(root), "other")} {
		if _, err := r.Resolve(raw); !errors.HasCode(err, ErrOutside) {
			t.Errorf("%q: %v, want outside", raw, err)
		}
	}
}

// A link out of the jail is outside; a link that stays in it is fine.
func TestResolveLinks(t *testing.T) {
	r, root := jail(t)
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "out")); err != nil {
		t.Skip("no links here:", err)
	}
	if _, err := r.Resolve(filepath.Join(root, "out", "f")); !errors.HasCode(err, ErrOutside) {
		t.Errorf("a link out: %v", err)
	}
	inside := filepath.Join(root, "real")
	if err := os.MkdirAll(inside, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(inside, filepath.Join(root, "in")); err != nil {
		t.Fatal(err)
	}
	if got, err := r.Resolve(filepath.Join(root, "in", "f")); err != nil || got != filepath.Join(inside, "f") {
		t.Errorf("a link in: %q %v", got, err)
	}
}

func TestResolveHome(t *testing.T) {
	home := Real(t.TempDir())
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	r, err := New(home, []string{home})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := r.Resolve("~/Ringil"); err != nil || got != filepath.Join(home, "Ringil") {
		t.Errorf("~/Ringil: %q %v", got, err)
	}
	if _, err := r.Resolve("~bob/x"); !errors.HasCode(err, ErrResolve) {
		t.Errorf("~bob: %v", err)
	}
}

func TestValidate(t *testing.T) {
	for _, raw := range []string{"a\x00b", "a\nb", "a\x7fb", strings.Repeat("a", MaxLen+1)} {
		if err := Validate(raw); !errors.HasCode(err, ErrUnsafe) {
			t.Errorf("%q: %v", raw, err)
		}
	}
	if err := Validate(strings.Repeat("a", MaxLen)); err != nil {
		t.Errorf("%d bytes: %v", MaxLen, err)
	}
	if err := Validate(""); err != nil {
		t.Error(err)
	}
}

func TestDevices(t *testing.T) {
	for goos, cases := range map[string]map[string]bool{
		"linux":   {"/dev": true, "/dev/zero": true, "/proc/self/mem": true, "/sys/x": true, "/devices": false, "/home/u": false},
		"darwin":  {"/dev/random": true, "/proc/x": false},
		"windows": {"/dev/zero": false},
	} {
		for p, want := range cases {
			if got := errors.HasCode(device(goos, p), ErrDevice); got != want {
				t.Errorf("%s %q: %v, want %v", goos, p, got, want)
			}
		}
	}
}

// Windows' rules hold on every system: the CI runs them on all three.
func TestWindowsRules(t *testing.T) {
	refused := []string{
		`\\server\share\x`, `//server/share`, `\\?\C:\x`, `\\.\PhysicalDrive0`, `\??\C:\x`,
		`C:\x\file.txt:stream`, `file:stream`, `C:x:y`,
		`C:\CON`, `C:\x\nul.txt`, `aux`, `C:\COM1\a`, `LPT9.log`, `C:\CONIN$`, `conout$`,
		`C:\COM¹`, `lpt³.txt`, `NUL .txt`, `CON.`, `C:\x\prn . `, `com0`, `C:`, `C:foo`, `c:x\y`,
	}
	for _, raw := range refused {
		if err := Windows(raw); !errors.HasCode(err, ErrUnsafe) {
			t.Errorf("%q: %v, want refused", raw, err)
		}
	}
	for _, raw := range []string{`C:\Users\a\Documents\Ringil`, `c:/users/a`, `relative\path`, `CONSOLE.txt`, `COM10`, `LPTX`, `nullable`, `C:\`} {
		if err := Windows(raw); err != nil {
			t.Errorf("%q: %v", raw, err)
		}
	}
}

// On Windows the jail is a drive's folder in any case: C:\Users and
// c:\users are the same.
func TestWindowsJailIgnoresCase(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows' file system")
	}
	root := Real(t.TempDir())
	r, err := New(root, []string{strings.ToLower(root)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Resolve(filepath.Join(strings.ToUpper(root), "x")); err != nil {
		t.Errorf("another case of the same folder: %v", err)
	}
	if _, err := r.Resolve(`\\localhost\c$\x`); !errors.HasCode(err, ErrUnsafe) {
		t.Errorf("a share: %v", err)
	}
}

func TestNewNeedsAnchorAndJail(t *testing.T) {
	if _, err := New(" ", []string{"/"}); !errors.HasCode(err, ErrResolve) {
		t.Error(err)
	}
	if _, err := New(t.TempDir(), nil); !errors.HasCode(err, ErrResolve) {
		t.Error(err)
	}
}

// A link whose target is not there yet leads where the target will be:
// out of the jail, it is outside.
func TestResolveDanglingAndLoopingLinks(t *testing.T) {
	r, root := jail(t)
	out := t.TempDir()
	if err := os.Symlink(filepath.Join(out, "evil"), filepath.Join(root, "dangle")); err != nil {
		t.Skip("no links here:", err)
	}
	if got, err := r.Resolve(filepath.Join(root, "dangle")); !errors.HasCode(err, ErrOutside) {
		t.Errorf("a dangling link out: %q %v", got, err)
	}
	if err := os.Symlink("../conf/later", filepath.Join(root, "conf", "soon")); err != nil {
		t.Fatal(err)
	}
	if got, err := r.Resolve("soon"); err != nil || got != filepath.Join(root, "conf", "later") {
		t.Errorf("a dangling link in: %q %v", got, err)
	}
}

// A relative dangling link inside a folder reached through a link out of
// the jail resolves from that real folder, never from the link's name.
func TestResolveDanglingBehindLinkOut(t *testing.T) {
	r, root := jail(t)
	out := Real(t.TempDir())
	deep := filepath.Join(out, "deep")
	if err := os.MkdirAll(deep, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../pwned", filepath.Join(deep, "dangle")); err != nil {
		t.Skip("no links here:", err)
	}
	if err := os.Symlink(deep, filepath.Join(root, "conf", "esc")); err != nil {
		t.Fatal(err)
	}
	if got, err := r.Resolve("esc/dangle"); !errors.HasCode(err, ErrOutside) {
		t.Errorf("a relative dangling link behind a link out passed: %q %v", got, err)
	}
	if got := Real(filepath.Join(root, "conf", "esc", "dangle")); got != filepath.Join(out, "pwned") {
		t.Errorf("Real: %q, want %q", got, filepath.Join(out, "pwned"))
	}
}

// A loop of links is refused; Real leaves it as written.
func TestResolveLoopingLinks(t *testing.T) {
	r, root := jail(t)
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	if err := os.Symlink(b, a); err != nil {
		t.Skip("no links here:", err)
	}
	if err := os.Symlink(a, b); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Resolve(a); err == nil {
		t.Error("a loop of links was taken")
	}
	if got := Real(a); got != a {
		t.Errorf("Real of a loop: %q", got)
	}
}
