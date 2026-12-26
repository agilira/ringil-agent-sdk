// show.go: a mount of which the program sees some paths alone
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package sandbox

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// parts are the mounts that show what m shows: m itself, or one for each
// path of Show that is there (a link is none: what it leads to is shown or
// not by its own path), with what m hides and keeps read-only in it.
func parts(m Mount) []Mount {
	if m.Show == nil {
		return []Mount{m}
	}
	root, err := os.OpenRoot(m.Source)
	if err != nil {
		return nil
	}
	defer func() { _ = root.Close() }()
	var out []Mount
	for i, rel := range m.Show {
		if inside(rel, m.Hide) || slices.Contains(m.Show[:i], rel) || inside(path.Dir(rel), m.Show) {
			continue
		}
		if p, ok := part(root, m, rel); ok {
			out = append(out, p)
		}
	}
	return out
}

// part is the mount of rel alone, in m; false when it is not there, is
// a symbolic link or is reached by one that leads out of m.
func part(root *os.Root, m Mount, rel string) (Mount, bool) {
	info, err := root.Lstat(rel)
	if err != nil || !info.IsDir() && !info.Mode().IsRegular() {
		return Mount{}, false
	}
	at := filepath.Join(m.Source, filepath.FromSlash(rel))
	p := Mount{Source: at, Writable: m.Writable && !inside(rel, m.ReadOnly)}
	if m.Target != "" {
		p.Target = path.Join(m.Target, rel)
	}
	if info.IsDir() {
		p.Hide = rebased(m.Hide, rel)
		if p.Writable {
			p.ReadOnly = rebased(m.ReadOnly, rel)
		}
	}
	return p, true
}

// allParts are the parts of every mount, in order.
func allParts(mounts []Mount) []Mount {
	out := make([]Mount, 0, len(mounts))
	for _, m := range mounts {
		out = append(out, parts(m)...)
	}
	return out
}

// inside: rel is one of dirs or lies under one.
func inside(rel string, dirs []string) bool { return hiddenBy(pathKey(rel), dirs) }

// rebased are the paths of rels under dir, relative to it.
func rebased(rels []string, dir string) []string {
	var out []string
	for _, r := range rels {
		if len(r) > len(dir)+1 && inside(r, []string{dir}) {
			out = append(out, strings.TrimPrefix(r[len(dir):], "/"))
		}
	}
	return out
}
