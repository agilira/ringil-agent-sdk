// shortcut_unix.go: Ringil in the applications menu (freedesktop)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build !windows && !darwin

package main

import (
	_ "embed"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
)

// iconSVG is Ringil's icon, icon/ringil.svg.
//
//go:embed icon/ringil.svg
var iconSVG []byte

// appsHome is the person's data directory (XDG_DATA_HOME).
func appsHome() (string, error) {
	if d := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(d) {
		return d, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", errors.Wrap(err, clierr.Usage, "no home directory")
	}
	return filepath.Join(home, ".local", "share"), nil
}

// makeShortcut writes ringil.desktop in the applications and the icon in
// hicolor's scalable apps: the menu shows them at once.
func (c *cli) makeShortcut(exe string, flags []string) (string, error) {
	data, err := appsHome()
	if err != nil {
		return "", err
	}
	entry, err := desktopEntry(exe, flags)
	if err != nil {
		return "", err
	}
	icon := filepath.Join(data, "icons", "hicolor", "scalable", "apps", "ringil.svg")
	desktop := filepath.Join(data, "applications", "ringil.desktop")
	for path, body := range map[string][]byte{icon: iconSVG, desktop: []byte(entry)} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return "", errors.Wrap(err, clierr.Usage, "cannot make "+filepath.Dir(path))
		}
		if err := writeAtomic(path, body, 0o600); err != nil {
			return "", err
		}
	}
	// the theme's folder newer than its cache: GTK reads it again (as
	// xdg-icon-resource does), and the icon shows at once
	now := time.Now()
	_ = os.Chtimes(filepath.Join(data, "icons", "hicolor"), now, now)
	return desktop, nil
}

func removeShortcut() error {
	data, err := appsHome()
	if err != nil {
		return err
	}
	for _, p := range []string{
		filepath.Join(data, "applications", "ringil.desktop"),
		filepath.Join(data, "icons", "hicolor", "scalable", "apps", "ringil.svg"),
	} {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return errors.Wrap(err, clierr.Usage, "cannot remove "+p)
		}
	}
	return nil
}

// desktopEntry is ringil.desktop: ringil (exe) with flags, no terminal.
func desktopEntry(exe string, flags []string) (string, error) {
	args := append([]string{exe}, flags...)
	quoted := make([]string, len(args))
	for i, a := range args {
		q, err := execArg(a)
		if err != nil {
			return "", err
		}
		quoted[i] = q
	}
	return "[Desktop Entry]\nType=Application\nName=Ringil\nComment=Your agent\nExec=" + strings.Join(quoted, " ") +
		" app --from-icon\nIcon=ringil\nTerminal=false\nCategories=Utility;\nStartupNotify=false\n", nil
}

// execArg is a as one argument of Exec: in double quotes, ", `, $ and \
// escaped, then \ doubled again (the file's own escapes), % doubled.
func execArg(a string) (string, error) {
	for _, r := range a {
		if r < 0x20 || r == 0x7f {
			return "", errors.New(clierr.Usage, "a control character in "+a+": not in a menu entry")
		}
	}
	var b strings.Builder
	for _, r := range a {
		switch r {
		case '"', '`', '$':
			b.WriteString(`\\`)
			b.WriteRune(r)
		case '\\':
			b.WriteString(`\\\\`)
		case '%':
			b.WriteString("%%")
		default:
			b.WriteRune(r)
		}
	}
	return `"` + b.String() + `"`, nil
}
