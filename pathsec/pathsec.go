// pathsec.go: the one gate for paths that come from outside
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package pathsec is the gate for a path that crosses a trust boundary:
// one written in a configuration file or sent by an app (a working
// folder, an artifacts folder, an instructions file). A Resolver makes
// it absolute against an anchor, expands ~, follows its links and keeps
// it inside the folders allowed; Validate checks a path with no folder
// to keep it in. The agent's file tools need neither: they open through
// os.Root.
//
// What it refuses, on every system: a NUL or control character, a path
// over 4096 bytes, ~otheruser, and anything that lands outside the jail
// by .., by an absolute path or by a link. On Linux /dev, /proc and /sys;
// on macOS /dev. On Windows, wherever the program runs or the path was
// written: a name Windows keeps for a device in any part of the path
// (CON, NUL, COM1, CONIN$, COM¹, also with an extension, trailing dots or
// spaces), a stream after a colon (file:stream), and any volume that is
// not a drive letter: \\server\share (a share would hand the user's
// credentials to the server), \\?\ and \\.\.
package pathsec

import (
	stderrors "errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/dirs"
)

// Error codes.
const (
	// ErrUnsafe: the path holds what no path should (NUL, a control
	// character, a device name, a stream, a share), or is too long.
	ErrUnsafe errors.ErrorCode = "PATH_UNSAFE"
	// ErrOutside: the path, its links followed, is outside the folders
	// allowed.
	ErrOutside errors.ErrorCode = "PATH_OUTSIDE"
	// ErrDevice: the path is a device or a kernel file (/dev, /proc,
	// /sys).
	ErrDevice errors.ErrorCode = "PATH_DEVICE"
	// ErrResolve: the path cannot be made absolute (no home for ~, no
	// anchor, no jail).
	ErrResolve errors.ErrorCode = "PATH_RESOLVE"
)

// MaxLen bounds a path, in bytes: Linux's PATH_MAX.
const MaxLen = 4096

// Resolver resolves paths against an anchor and keeps them inside the
// folders allowed. Safe for concurrent use.
type Resolver struct {
	anchor  string
	allowed []string
}

// New makes a Resolver: relative paths are from anchor; the results must
// be one of allowed or inside it. Both are made absolute, with their
// links followed as far as they exist.
func New(anchor string, allowed []string) (*Resolver, error) {
	if strings.TrimSpace(anchor) == "" {
		return nil, errors.New(ErrResolve, "a resolver needs an anchor folder")
	}
	if len(allowed) == 0 {
		return nil, errors.New(ErrResolve, "a resolver needs at least one folder to keep paths in")
	}
	a, err := filepath.Abs(anchor)
	if err != nil {
		return nil, errors.Wrap(err, ErrResolve, "cannot make the anchor absolute")
	}
	r := &Resolver{anchor: Real(a)}
	for _, p := range allowed {
		abs, err := filepath.Abs(p)
		if err != nil {
			return nil, errors.Wrap(err, ErrResolve, "cannot make an allowed folder absolute")
		}
		r.allowed = append(r.allowed, Real(abs))
	}
	return r, nil
}

// Resolve is raw as an absolute, clean path with its links followed,
// inside the folders allowed; "" stays "" (the caller says whether empty
// is good).
func (r *Resolver) Resolve(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	p, err := r.absolute(raw)
	if err != nil {
		return "", err
	}
	real, err := follow(p, 0)
	if err != nil {
		return "", err
	}
	if err := systemRules(real); err != nil {
		return "", err // a link to a device or a share is one
	}
	for _, a := range r.allowed {
		if dirs.Within(real, a) {
			return real, nil
		}
	}
	return "", errors.New(ErrOutside, "the path "+strconv.Quote(real)+" is outside the folders allowed")
}

// absolute is raw checked, ~ expanded, joined to the anchor and cleaned,
// then checked again as it now is.
func (r *Resolver) absolute(raw string) (string, error) {
	if err := Validate(raw); err != nil {
		return "", err
	}
	p, err := expandHome(raw)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(r.anchor, p)
	}
	p = filepath.Clean(p)
	return p, systemRules(p) // C:foo joined to the anchor is a stream
}

// Validate checks raw with no folder to keep it in: what no path should
// hold, the devices of the system it runs on, and Windows' own rules on
// Windows. It neither expands ~ nor follows links.
func Validate(raw string) error {
	if raw == "" {
		return nil
	}
	if err := malformed(raw); err != nil {
		return err
	}
	return systemRules(raw)
}

func systemRules(p string) error {
	if runtime.GOOS == "windows" {
		if err := Windows(p); err != nil {
			return err
		}
	}
	return device(runtime.GOOS, filepath.Clean(p))
}

// malformed: a NUL, a control character, or too long.
func malformed(raw string) error {
	if len(raw) > MaxLen {
		return errors.New(ErrUnsafe, "the path is longer than "+strconv.Itoa(MaxLen)+" bytes")
	}
	for _, c := range raw {
		if c < 0x20 || c == 0x7f {
			return errors.New(ErrUnsafe, "the path holds a NUL or control character")
		}
	}
	return nil
}

// expandHome puts the user's home for a leading ~ or ~/; ~otheruser is
// refused (another user's home is no folder of this one).
func expandHome(raw string) (string, error) {
	if raw != "~" && !strings.HasPrefix(raw, "~/") && !strings.HasPrefix(raw, `~\`) {
		if strings.HasPrefix(raw, "~") {
			return "", errors.New(ErrResolve, "~otheruser is not supported")
		}
		return raw, nil
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", errors.New(ErrResolve, "the user has no home directory for ~")
	}
	return filepath.Join(home, raw[1:]), nil
}

// device: a device or a kernel file of goos, by a clean absolute path.
func device(goos, p string) error {
	var roots []string
	switch goos {
	case "windows":
		return nil // its devices are names, checked by Windows
	case "darwin", "ios":
		roots = []string{"/dev"}
	default:
		roots = []string{"/dev", "/proc", "/sys"}
	}
	for _, root := range roots {
		if p == root || strings.HasPrefix(p, root+"/") {
			return errors.New(ErrDevice, "the path "+strconv.Quote(p)+" is a device or a kernel file")
		}
	}
	return nil
}

// Real is p with its links followed as far as it exists, the rest put
// back as written: a file still to be made is compared as it will be
// (macOS reaches /tmp by /private/tmp, Windows has short names). A link
// whose target is not there yet is followed to where that target will
// be. What cannot be read leaves p as it is; Resolve refuses it.
func Real(p string) string {
	r, err := follow(p, 0)
	if err != nil {
		return p
	}
	return r
}

// followLink is where the link p leads, its target not there yet: where
// that target will be.
func followLink(p string, links int) (string, error) {
	if links >= maxLinks {
		return p, errors.New(ErrResolve, "too many links in "+strconv.Quote(p))
	}
	target, err := os.Readlink(p)
	if err != nil {
		return p, errors.Wrap(err, ErrResolve, "cannot read the link "+strconv.Quote(p))
	}
	if !filepath.IsAbs(target) {
		dir, err := follow(filepath.Dir(p), links)
		if err != nil {
			return p, err
		}
		target = filepath.Join(dir, target)
	}
	return follow(filepath.Clean(target), links+1)
}

// maxLinks bounds the links followed for one path, as the kernels do.
const maxLinks = 255

// follow is Real with what it could not read: a loop of links, a part it
// may not see, a file where a folder should be.
func follow(p string, links int) (string, error) {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r, nil
	}
	info, err := os.Lstat(p)
	switch {
	case err == nil && info.Mode()&os.ModeSymlink != 0:
		return followLink(p, links) // a link to what is not there yet
	case err != nil && !stderrors.Is(err, fs.ErrNotExist):
		return p, errors.Wrap(err, ErrResolve, "cannot see "+strconv.Quote(p))
	}
	parent := filepath.Dir(p)
	if parent == p {
		return p, nil
	}
	r, err := follow(parent, links)
	return filepath.Join(r, filepath.Base(p)), err
}
