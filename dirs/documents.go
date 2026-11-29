// documents.go: the user's Documents folder, where an app keeps the files
// people open and send
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package dirs

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/agilira/go-errors"
)

// Documents is the user's Documents folder, as the system names it: the
// known folder on Windows (moved to OneDrive too), ~/Documents on macOS,
// XDG_DOCUMENTS_DIR of user-dirs.dirs elsewhere (its own name in each
// language), ~/Documents when none is set. It is not created.
func Documents() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", errors.New(ErrDirs, "the user has no home directory")
	}
	if p := knownDocuments(); p != "" {
		return p, nil
	}
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		return filepath.Join(home, "Documents"), nil
	}
	config := absOr(os.Getenv("XDG_CONFIG_HOME"), filepath.Join(home, ".config"))
	return xdgDocuments(filepath.Join(config, "user-dirs.dirs"), home), nil
}

// maxUserDirs bounds the user-dirs.dirs read.
const maxUserDirs = 64 << 10

// xdgDocuments reads XDG_DOCUMENTS_DIR from the user-dirs.dirs file,
// as xdg-user-dirs writes it and a shell reads it: the last one set, the
// text between its quotes, from $HOME/ or ${HOME}/ or absolute. One that
// is the home itself means "none" for XDG; then, anything else, or
// without the file, ~/Documents.
func xdgDocuments(file, home string) string {
	def := filepath.Join(home, "Documents")
	f, err := os.Open(file) // #nosec G304 G703 -- the user's own XDG file, named by their own XDG_CONFIG_HOME
	if err != nil {
		return def
	}
	defer func() { _ = f.Close() }()
	found := def
	lines := bufio.NewScanner(io.LimitReader(f, maxUserDirs))
	for lines.Scan() {
		if v, ok := xdgValue(lines.Text(), home); ok {
			found = v
		}
	}
	if lines.Err() != nil {
		return def
	}
	return found
}

// xdgValue is the folder a line of user-dirs.dirs sets XDG_DOCUMENTS_DIR
// to, ~/Documents for one it names badly; ok false for any other line.
func xdgValue(line, home string) (string, bool) {
	value, ok := strings.CutPrefix(strings.TrimSpace(line), "XDG_DOCUMENTS_DIR=")
	if !ok {
		return "", false
	}
	def := filepath.Join(home, "Documents")
	if rest, quoted := strings.CutPrefix(value, `"`); quoted {
		end := strings.IndexByte(rest, '"')
		if end < 0 {
			return def, true
		}
		value = rest[:end]
	}
	value, ok = fromHome(value, home)
	value = filepath.Clean(value)
	if !ok || !filepath.IsAbs(value) || value == filepath.Clean(home) {
		return def, true
	}
	return value, true
}

// fromHome puts the home in place of $HOME/ or ${HOME}/ at value's start;
// ok false for $HOMEfoo, no folder of the home.
func fromHome(value, home string) (string, bool) {
	for _, h := range []string{"$HOME", "${HOME}"} {
		if rest, found := strings.CutPrefix(value, h); found {
			if rest != "" && rest[0] != '/' {
				return value, false
			}
			return home + rest, true
		}
	}
	return value, true
}
