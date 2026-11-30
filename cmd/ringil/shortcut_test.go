// shortcut_test.go: the shortcut's parts every system can check
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"context"
	"debug/pe"
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// fakePE is the smallest PE header windowed reads: MZ, the PE signature at
// 0x40, a file header, an optional header of magic with subsystem sub.
func fakePE(magic, sub uint16) []byte {
	b := make([]byte, 0x40+4+20+96)
	copy(b, "MZ")
	binary.LittleEndian.PutUint32(b[0x3c:], 0x40)
	copy(b[0x40:], "PE\x00\x00")
	opt := 0x40 + 4 + 20
	binary.LittleEndian.PutUint16(b[opt:], magic)
	binary.LittleEndian.PutUint16(b[opt+68:], sub)
	return b
}

func TestWindowed(t *testing.T) {
	for _, magic := range []uint16{0x10b, 0x20b} {
		in := fakePE(magic, peConsole)
		out, err := windowed(in)
		if err != nil || binary.LittleEndian.Uint16(out[0x40+24+68:]) != peWindows {
			t.Fatalf("%#x: %v", magic, err)
		}
		if binary.LittleEndian.Uint16(in[0x40+24+68:]) != peConsole {
			t.Fatal("the original was changed")
		}
		if d := diffCount(in, out); d != 1 {
			t.Fatalf("%d bytes changed, want 1", d)
		}
	}
	for name, b := range map[string][]byte{
		"empty":     nil,
		"not MZ":    append([]byte("ZM"), fakePE(0x20b, peConsole)[2:]...),
		"bad magic": fakePE(0x30b, peConsole),
		"a driver":  fakePE(0x20b, 1),
		"short":     fakePE(0x20b, peConsole)[:0x60],
	} {
		if _, err := windowed(b); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// A real Windows program, built here, comes out windowed as debug/pe
// reads it.
func TestWindowedRealProgram(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a program")
	}
	exe := buildWindowsProgram(t)
	out, err := windowed(exe)
	if err != nil {
		t.Fatal(err)
	}
	f, err := pe.NewFile(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if h, ok := f.OptionalHeader.(*pe.OptionalHeader64); !ok || h.Subsystem != pe.IMAGE_SUBSYSTEM_WINDOWS_GUI {
		t.Fatalf("%T %+v", f.OptionalHeader, f.OptionalHeader)
	}
}

func diffCount(a, b []byte) int {
	n := 0
	for i := range a {
		if a[i] != b[i] {
			n++
		}
	}
	return n
}

// A signed program's copy carries no signature: the entry zeroed, the
// table at the end cut.
func TestWindowedDropsTheSignature(t *testing.T) {
	b := fakePE(0x20b, peConsole)
	opt := 0x40 + 24
	b = append(b, make([]byte, 64)...) // room for the directories
	binary.LittleEndian.PutUint32(b[opt+108:], 16)
	cert := len(b)
	b = append(b, []byte("SIGNATURE-BLOB!!")...)
	binary.LittleEndian.PutUint32(b[opt+112+32:], uint32(cert))
	binary.LittleEndian.PutUint32(b[opt+112+36:], 16)
	out, err := windowed(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != cert || binary.LittleEndian.Uint64(out[opt+112+32:]) != 0 {
		t.Fatalf("len %d (want %d), entry %x", len(out), cert, out[opt+112+32:opt+112+40])
	}
}

// Paths among the flags are made absolute: the icon starts elsewhere.
func TestAbsGlobals(t *testing.T) {
	wd, _ := os.Getwd()
	got, err := absGlobals([]string{"--config=ringil.yaml", "--env-file=/abs/.env", "--max-turns=3", "--no-tools=true", "--instructions="})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"--config=" + filepath.Join(wd, "ringil.yaml"), "--env-file=/abs/.env", "--max-turns=3", "--no-tools=true", "--instructions="}
	if runtime.GOOS == "windows" {
		want[1] = "--env-file=" + filepath.Join(filepath.VolumeName(wd), `\abs\.env`)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("%q, want %q", got, want)
	}
}

// Called through a link to this very program, the icon keeps the link (a
// package manager's, which outlives an update); else the program itself.
func TestShortcutExe(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "ringil")
	if err := os.Symlink(exe, link); err != nil {
		t.Skip("no links here:", err)
	}
	if got, err := shortcutExe(link); err != nil || got != link {
		t.Fatalf("through a link: %q %v", got, err)
	}
	other := filepath.Join(t.TempDir(), "other")
	if err := os.WriteFile(other, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, _ := shortcutExe(other); got != exe {
		t.Fatalf("another program named: %q, want %q", got, exe)
	}
	if got, _ := shortcutExe("no-such-ringil-here"); got != exe {
		t.Fatalf("a bare name not on PATH: %q", got)
	}
}

// With no app installed, no icon: it would open a chat with no terminal.
func TestShortcutNeedsTheApp(t *testing.T) {
	h := newHarness(t, "")
	writeConfig(t, h.dir, "models: [openai:m]\n")
	if code := h.run("shortcut"); code == exitOK || !strings.Contains(h.err.String(), "app is not installed") {
		t.Fatalf("exit %d: %s", code, h.err)
	}
}

// Started by the icon (--from-icon), what went wrong is shown on the
// desktop, and no sign-in link is printed; otherwise nothing is shown.
func TestAppAlertsFromTheIcon(t *testing.T) {
	for _, icon := range []bool{true, false} {
		h := newHarness(t, "")
		writeConfig(t, h.dir, "models: [openai:m]\nserve: {listen: \""+freeAddr(t)+"\", app: "+strconv.Quote(t.TempDir())+"}\n")
		h.c.serveStarter = func(context.Context, string, string, []string) error { return os.ErrPermission }
		var shown string
		h.c.alert = func(s string) { shown = s }
		args := []string{"app"}
		if icon {
			args = append(args, "--from-icon")
		}
		if code := h.run(args...); code == exitOK || strings.Contains(shown, "Ringil did not open") != icon {
			t.Fatalf("icon %v: exit %d, shown %q", icon, code, shown)
		}
	}
}

// From the icon, an error before the app's own work (a broken
// configuration) and an app no longer installed are shown too; never the
// terminal's chat, which would have no terminal.
func TestIconShowsEveryError(t *testing.T) {
	for name, cfg := range map[string]string{
		"no app":      "models: [openai:m]\n",
		"broken yaml": "models: [openai:m\n",
		"unknown key": "models: [openai:m]\nnot_a_setting: 1\n",
	} {
		h := newHarness(t, "hello\n")
		writeConfig(t, h.dir, cfg)
		var shown string
		h.c.alert = func(s string) { shown = s }
		if code := h.run("app", "--from-icon"); code == exitOK || !strings.HasPrefix(shown, "Ringil did not open") || len(h.script.Requests()) != 0 {
			t.Errorf("%s: exit %d, shown %q, %d model calls", name, code, shown, len(h.script.Requests()))
		}
	}
}
