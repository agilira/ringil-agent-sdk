// freedesktop.go: the freedesktop.org trash, on Linux and the BSDs
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build unix && !darwin

package trash

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// move follows the trash specification
// (specifications.freedesktop.org/trash-spec): the file into files/,
// what it was into info/name.trashinfo, so that the system's file
// manager can put it back. A file on another disk than home's goes to
// that disk's own $topdir/.Trash-$uid.
func move(path string) error {
	home, err := homeTrash()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(home), 0o700); err != nil {
		return err
	}
	err = into(home, path, path)
	if !errors.Is(err, syscall.EXDEV) {
		return err
	}
	top, err := topDir(path)
	if err != nil {
		return noTrash(err)
	}
	rel, err := filepath.Rel(top, path) // a disk's trash says where from its top
	if err != nil {
		return noTrash(err)
	}
	// a disk whose trash cannot be made, or is not the user's own: none
	disk := filepath.Join(top, ".Trash-"+strconv.Itoa(os.Getuid()))
	for _, d := range []string{disk, filepath.Join(disk, "files"), filepath.Join(disk, "info")} {
		if err := ownDir(d); err != nil {
			return noTrash(err)
		}
	}
	return into(disk, path, rel)
}

// homeTrash is $XDG_DATA_HOME/Trash, ~/.local/share/Trash by default.
func homeTrash() (string, error) {
	data := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		data = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(data, "Trash"), nil
}

// into moves path into the trash at dir, its info saying it was at
// from: the info first, taken with O_EXCL so that two deletes never
// share a name, then the file; the info goes again when the file cannot.
func into(dir, path, from string) error {
	files, info := filepath.Join(dir, "files"), filepath.Join(dir, "info")
	for _, d := range []string{dir, files, info} {
		if err := ownDir(d); err != nil {
			return err
		}
	}
	name, record, err := claim(files, info, filepath.Base(path))
	if err != nil {
		return err
	}
	_, werr := record.WriteString(trashInfo(from, time.Now()))
	cerr := record.Close()
	if werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Rename(path, filepath.Join(files, name))
	}
	if werr != nil {
		_ = os.Remove(filepath.Join(info, name+".trashinfo"))
	}
	return werr
}

// ownDir makes dir, or takes the one there only when it is the user's
// own: a folder, no link, theirs, written by no one else (a disk's
// .Trash-$uid in a shared top, as /tmp, may be another's).
func ownDir(dir string) error {
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	switch {
	case !info.IsDir() || !ok:
		return fmt.Errorf("%q is not a folder", dir)
	case int(st.Uid) != os.Getuid() || info.Mode().Perm()&0o022 != 0:
		return fmt.Errorf("%q is not the user's own", dir)
	}
	return nil
}

// claim takes a name free in the trash: the file's own, else
// "name.2.ext", "name.3.ext" and on.
func claim(files, info, base string) (string, *os.File, error) {
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if stem == "" { // a dotfile: ".bashrc" is all name
		stem, ext = base, ""
	}
	for n := 1; n <= maxTries; n++ {
		name := base
		if n > 1 {
			name = stem + "." + strconv.Itoa(n) + ext
		}
		if _, err := os.Lstat(filepath.Join(files, name)); err == nil {
			continue
		}
		f, err := os.OpenFile(filepath.Join(info, name+".trashinfo"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) // #nosec G304 -- the user's own trash; name is a base name, never a path
		if errors.Is(err, os.ErrExist) {
			continue
		}
		return name, f, err
	}
	return "", nil, fmt.Errorf("no free name for %q in the trash", base)
}

// maxTries bounds the names tried for one file.
const maxTries = 10000

// trashInfo is the info file: the path escaped as a URL's (a newline
// in a name cannot add a line), the date in local time.
func trashInfo(path string, at time.Time) string {
	return "[Trash Info]\nPath=" + (&url.URL{Path: path}).EscapedPath() +
		"\nDeletionDate=" + at.Format("2006-01-02T15:04:05") + "\n"
}

// topDir is the top of the disk path is on: its highest folder on the
// same device.
func topDir(path string) (string, error) {
	dir := filepath.Dir(path)
	dev, err := device(dir)
	if err != nil {
		return "", err
	}
	for {
		up := filepath.Dir(dir)
		if up == dir {
			return dir, nil
		}
		if d, err := device(up); err != nil || d != dev {
			return dir, nil
		}
		dir = up
	}
}

func device(path string) (uint64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, fmt.Errorf("no device for %q", path)
	}
	return uint64(st.Dev), nil //nolint:unconvert // its type differs by system
}
