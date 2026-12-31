// shortcut.go: ringil shortcut, Ringil in the system's menu, its icon,
// opening the app (ringil) like any program
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus/pkg/orpheus"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/globals"
	"github.com/agilira/ringil-agent-sdk/internal/atomicfile"
)

// cmdShortcut puts Ringil in the system's menu (Linux: the applications;
// macOS: ~/Applications; Windows: the Start menu), its icon opening the
// app as ringil does, with the global flags given here (their paths made
// absolute: the icon starts elsewhere); --remove takes it away. Done
// again, it is made anew (after ringil moved, say).
func (c *cli) cmdShortcut(ctx *orpheus.Context) error {
	if ctx.GetFlagBool("remove") {
		if err := removeShortcut(); err != nil {
			return err
		}
		return c.line("Ringil is no longer in the system's menu.")
	}
	if c.conf().Serve.App == "" { // the icon would start the terminal's chat, with no terminal
		return errors.New(clierr.Usage, "the app is not installed here (serve.app in ringil.yaml): an icon would have nothing to open")
	}
	exe, err := shortcutExe(os.Args[0])
	if err != nil {
		return err
	}
	flags, err := absGlobals(globals.Given(ctx))
	if err != nil {
		return err
	}
	where, err := c.makeShortcut(exe, flags)
	if err != nil {
		return err
	}
	if c.keysInShell() && !ctx.GlobalFlagChanged("env-file") {
		c.note("from the icon ringil does not see your shell's variables: keep the keys in the app's settings, or give an --env-file here")
	}
	return c.line("Ringil is in the system's menu: " + where)
}

// shortcutExe is ringil as the icon should run it: by the path it was
// called by when that is this very program (a link a package manager
// keeps, /opt/homebrew/bin/ringil, outlives an update; the file it
// points to, in a version's folder, does not), else the program's own.
func shortcutExe(arg0 string) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", errors.Wrap(err, clierr.Usage, "cannot find ringil's own program")
	}
	called := arg0
	if !strings.ContainsRune(arg0, filepath.Separator) && !strings.ContainsRune(arg0, '/') {
		if called, err = exec.LookPath(arg0); err != nil {
			return exe, nil
		}
	}
	if called, err = filepath.Abs(called); err != nil {
		return exe, nil
	}
	a, err1 := os.Stat(called) // #nosec G703 -- the path ringil itself was called by, only compared with its own program
	b, err2 := os.Stat(exe)
	if err1 == nil && err2 == nil && os.SameFile(a, b) {
		return called, nil
	}
	return exe, nil
}

// pathFlags are the global flags that name a file or a folder.
var pathFlags = map[string]bool{"config": true, "env-file": true, "instructions": true, "sessions-dir": true}

// absGlobals is flags (--name=value) with the paths made absolute.
func absGlobals(flags []string) ([]string, error) {
	out := make([]string, len(flags))
	for i, f := range flags {
		name, value, _ := strings.Cut(strings.TrimPrefix(f, "--"), "=")
		out[i] = f
		if pathFlags[name] && value != "" {
			abs, err := filepath.Abs(value)
			if err != nil {
				return nil, errors.Wrap(err, clierr.Usage, "cannot make "+value+" absolute")
			}
			out[i] = "--" + name + "=" + abs
		}
	}
	return out, nil
}

// keysInShell: a provider's key is in the environment (the shell's, which
// an icon does not get).
func (c *cli) keysInShell() bool {
	for _, kv := range os.Environ() {
		name, value, _ := strings.Cut(kv, "=")
		if value != "" && (strings.HasSuffix(name, "_API_KEY") || name == "RINGIL_MODEL") {
			return true
		}
	}
	return false
}

// PE's subsystem values: a console program, a windowed one.
const (
	peConsole = 3
	peWindows = 2
)

// windowed is a copy of a Windows console program (PE) marked as a
// windowed one: started from an icon it opens no console window. A
// signature (Authenticode) would no longer match the changed header: the
// copy carries none rather than a broken one.
func windowed(exe []byte) ([]byte, error) {
	sub, err := subsystemAt(exe)
	if err != nil {
		return nil, err
	}
	if s := binary.LittleEndian.Uint16(exe[sub:]); s != peConsole && s != peWindows {
		return nil, errors.New(clierr.Usage, "not a console program")
	}
	out := append([]byte(nil), exe...)
	binary.LittleEndian.PutUint16(out[sub:], peWindows)
	return unsigned(out, sub-68), nil
}

// unsigned is exe (PE, its optional header at opt) with no certificate
// table: the directory entry zeroed, the table cut when it ends the file.
func unsigned(exe []byte, opt int) []byte {
	dirs, count := opt+96, opt+92 // PE32
	if binary.LittleEndian.Uint16(exe[opt:]) == 0x20b {
		dirs, count = opt+112, opt+108 // PE32+
	}
	entry := dirs + 4*8 // IMAGE_DIRECTORY_ENTRY_SECURITY
	if count+4 > len(exe) || binary.LittleEndian.Uint32(exe[count:]) <= 4 || entry+8 > len(exe) {
		return exe
	}
	off := int(binary.LittleEndian.Uint32(exe[entry:]))
	size := int(binary.LittleEndian.Uint32(exe[entry+4:]))
	if size <= 0 {
		return exe
	}
	binary.LittleEndian.PutUint64(exe[entry:], 0)
	binary.LittleEndian.PutUint32(exe[opt+64:], 0)
	if off > 0 && off <= len(exe) && len(exe)-off == size {
		return exe[:off]
	}
	return exe
}

// subsystemAt is where a PE program's Subsystem field is.
func subsystemAt(exe []byte) (int, error) {
	bad := errors.New(clierr.Usage, "not a Windows program")
	if len(exe) < 0x40 || exe[0] != 'M' || exe[1] != 'Z' {
		return 0, bad
	}
	pe := int(binary.LittleEndian.Uint32(exe[0x3c:]))
	opt := pe + 4 + 20 // the signature, then the file header
	if pe < 0x40 || opt+70 > len(exe) || string(exe[pe:pe+4]) != "PE\x00\x00" {
		return 0, bad
	}
	if magic := binary.LittleEndian.Uint16(exe[opt:]); magic != 0x10b && magic != 0x20b {
		return 0, bad
	}
	return opt + 68, nil // Subsystem, in PE32 and PE32+ alike
}

// writeAtomic replaces path with data (whole or not at all), then gives
// it mode (0700 for a program).
func writeAtomic(path string, data []byte, mode os.FileMode) error {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return errors.Wrap(err, clierr.Usage, "cannot open "+filepath.Dir(path))
	}
	defer closeQuietly(root)
	name := filepath.Base(path)
	if err := atomicfile.Write(root, name, data); err != nil {
		return errors.Wrap(err, clierr.Usage, "cannot write "+path)
	}
	if mode != 0o600 {
		if err := root.Chmod(name, mode); err != nil {
			return errors.Wrap(err, clierr.Usage, "cannot make "+path+" runnable")
		}
	}
	return nil
}
