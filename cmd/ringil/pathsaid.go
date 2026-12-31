// pathsaid.go: the folders the user named, that are open with no question
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/agilira/ringil-agent-sdk/dirs"
	"github.com/agilira/ringil-agent-sdk/pathsec"
)

// inSafeHome reports whether real lies strictly inside home and contains no
// hidden path segment beneath home.
func inSafeHome(home, real string) bool {
	if home == "" || real == home || !dirs.Within(real, home) {
		return false
	}
	rel := strings.TrimPrefix(real, home)
	return !strings.Contains(rel, string(filepath.Separator)+".")
}

// saidDirect returns non-symlink absolute paths explicitly written in the
// user's current message that resolve strictly inside home (and not hidden).
func (c *cli) saidDirect(ctx context.Context, home string) []string {
	said := c.userSaid(ctx)
	if len(said) == 0 || home == "" {
		return nil
	}
	var out []string
	for _, p := range pathsSaid(said[0], home) {
		info, err := os.Lstat(p)
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if at := pathsec.Real(p); inSafeHome(home, at) {
			out = append(out, p)
		}
	}
	return out
}

// wroteOf reports whether the user wrote the path of dir itself in their
// current message: not a file inside it (which is granted alone, by
// wroteFile), not the home or anything outside it, and not a hidden path or
// symbolic link.
func (c *cli) wroteOf(ctx context.Context, dir string) bool {
	home, real := pathsec.Real(c.homeOr()), pathsec.Real(dir)
	if !inSafeHome(home, real) {
		return false
	}
	return slices.ContainsFunc(c.saidDirect(ctx, home), func(p string) bool {
		info, err := os.Lstat(p)
		return err == nil && info.IsDir() && pathsec.Real(p) == real
	})
}

// wroteFile reports whether the user wrote the path of the regular file itself
// in their current message, inside home and not hidden or a symbolic link: a yes
// to read it, and to change it as they ask (31/12, Antonio).
func (c *cli) wroteFile(ctx context.Context, file string) bool {
	home, real := pathsec.Real(c.homeOr()), pathsec.Real(file)
	if !inSafeHome(home, real) {
		return false
	}
	return slices.ContainsFunc(c.saidDirect(ctx, home), func(p string) bool {
		info, err := os.Lstat(p)
		return err == nil && info.Mode().IsRegular() && pathsec.Real(p) == real
	})
}

// pathsSaid are the whole paths in text.
func pathsSaid(text, home string) []string {
	var out []string
	for _, n := range mayBeNames(text) {
		n = strings.TrimRight(n, ".!?")
		if rest, ok := strings.CutPrefix(n, "~/"); ok {
			n = filepath.Join(home, rest)
		}
		if filepath.IsAbs(n) {
			out = append(out, n)
		}
	}
	return out
}
