// links.go: hiding what a hidden symbolic link points to
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package bash

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/agilira/ringil-agent-sdk/sandbox"
)

// hideLinkTargets hides, in the mount that grants it, what each hidden
// symbolic link points to: a link stays visible in the sandbox and
// resolves there, so ~/.ssh -> dotfiles/ssh (stow and the like) would
// show the keys through it (audit 21/11). A target no mount grants is not
// in the sandbox at all.
func hideLinkTargets(mounts []sandbox.Mount) {
	sources := make([]string, len(mounts))
	for i, m := range mounts {
		sources[i] = m.Source
		if real, err := filepath.EvalSymlinks(m.Source); err == nil {
			sources[i] = real
		}
	}
	for i := range mounts {
		for _, h := range mounts[i].Hide {
			target, ok := linkTarget(filepath.Join(mounts[i].Source, filepath.FromSlash(h)))
			if !ok {
				continue
			}
			if j, rel, ok := grantedAt(sources, target); ok && !covers(mounts[j].Hide, rel) {
				mounts[j].Hide = append(mounts[j].Hide, rel)
			}
		}
	}
}

// linkTarget is where p, a symbolic link, really points; not ok for what
// is not a link, or points to nothing.
func linkTarget(p string) (string, bool) {
	if info, err := os.Lstat(p); err != nil || info.Mode()&os.ModeSymlink == 0 {
		return "", false
	}
	target, err := filepath.EvalSymlinks(p)
	return target, err == nil
}

// grantedAt is the mount (the deepest) whose source holds p, and p in it.
func grantedAt(sources []string, p string) (int, string, bool) {
	best, rel := -1, ""
	for i, s := range sources {
		r, err := filepath.Rel(s, p)
		if err != nil || r == "." || !filepath.IsLocal(r) {
			continue
		}
		if best < 0 || len(s) > len(sources[best]) {
			best, rel = i, filepath.ToSlash(r)
		}
	}
	return best, rel, best >= 0
}

// covers: rel is hidden, or under a hidden path.
func covers(hide []string, rel string) bool {
	return slices.ContainsFunc(hide, func(h string) bool { return rel == h || strings.HasPrefix(rel, h+"/") })
}

// linksInside: a link granted inside another grant (a toolchain's
// ~/sdk/current in the granted home) is there already, as a link, and
// bwrap cannot mount over it. What it points to is granted at its own
// path instead, so the link resolves to it; or not at all, when another
// grant shows it already (02/12: every command failed). Then what it
// hides is hidden in the grant that shows it: a home's own list holds
// only its top level, and ~/proj -> ~/code/proj would show its .env
// (audit 02/12). What a grant shows is told by real paths: a home behind
// a link (macOS's /var -> /private/var) matched none, and two links to
// one place made two mounts at one path (CI 02/12).
func linksInside(mounts []sandbox.Mount) []sandbox.Mount {
	real := realSources(mounts)
	out := make([]sandbox.Mount, 0, len(mounts))
	keep := make([]string, 0, len(mounts))
	var dropped []sandbox.Mount
	for i, m := range mounts {
		if m.Target != "" && holder(mounts, i, filepath.FromSlash(m.Target)) >= 0 {
			if shownBy(real, i, real[i]) >= 0 {
				dropped = append(dropped, m)
				continue
			}
			m.Target = ""
		}
		out, keep = append(out, m), append(keep, real[i])
	}
	for _, d := range dropped {
		rehide(out, keep, d)
	}
	return out
}

// realSources are the mounts' sources with every link resolved.
func realSources(mounts []sandbox.Mount) []string {
	out := make([]string, len(mounts))
	for i, m := range mounts {
		out[i] = m.Source
		if r, err := filepath.EvalSymlinks(m.Source); err == nil {
			out[i] = r
		}
	}
	return out
}

// shownBy is the deepest mount other than the i-th whose files hold p: one
// above it, or one before it at the same place (of two links to one
// place, the first is granted); -1 for none.
func shownBy(real []string, i int, p string) int {
	best := -1
	for j, s := range real {
		if j == i || !within(p, s) || p == s && j > i {
			continue
		}
		if best < 0 || len(s) > len(real[best]) {
			best = j
		}
	}
	return best
}

// rehide hides what the dropped mount d hid in the mount that shows it.
func rehide(out []sandbox.Mount, real []string, d sandbox.Mount) {
	src := d.Source
	if r, err := filepath.EvalSymlinks(src); err == nil {
		src = r
	}
	j := shownBy(real, len(real), src)
	if j < 0 {
		return
	}
	base, err := filepath.Rel(real[j], src)
	if err != nil {
		return
	}
	for _, h := range d.Hide {
		rel := filepath.ToSlash(filepath.Join(base, filepath.FromSlash(h)))
		if !covers(out[j].Hide, rel) {
			out[j].Hide = append(out[j].Hide, rel)
		}
	}
}

// holder is the deepest mount other than the i-th that p lies in, as
// granted; -1 for none.
func holder(mounts []sandbox.Mount, i int, p string) int {
	best := -1
	for j, m := range mounts {
		if j != i && within(p, filepath.FromSlash(target(m))) &&
			(best < 0 || depth(target(m)) > depth(target(mounts[best]))) {
			best = j
		}
	}
	return best
}
