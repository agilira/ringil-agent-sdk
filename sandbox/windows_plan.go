// windows_plan.go: which permissions a Windows run changes
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build windows

package sandbox

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/windows"
)

// Windows ignores an entry denying an AppContainer, so a hidden or
// read-only path is kept from a grant instead: it stops inheriting (its
// permissions stay as they were, as its own), and a read-only one gets
// reading alone. So that the program cannot rename it, or a directory
// between it and the mount, away and put its own in its place, the
// directories between them stop inheriting too and are granted all but
// deletion themselves; a mount's own root cannot be deleted or moved
// either, and no grant lets a directory's entries be deleted through it.
// A mount inside another stops inheriting too, so that each mount gets
// exactly its own access. Every path is kept before any grant is made,
// so that no grant is frozen into a path kept afterwards. Where two
// mounts name one path the later decides, as a later mount covers an
// earlier one on Linux; within one mount the stronger restriction holds.

// grantPlan is what one run changes: the paths kept from inheriting, then
// the grants, in order.
type grantPlan struct {
	cuts   []string
	acls   []aclGrant
	cutSet map[string]bool
	aclAt  map[string]int // index in acls by pathKey
}

// aclGrant is what the container gets on one path: self on the path
// itself, inherited on what a directory holds. none is a path kept with
// no access at all (hidden).
type aclGrant struct {
	path            string
	self, inherited windows.ACCESS_MASK
	dir, none       bool
}

// planOf plans the grants; linked files (more than one name) are kept
// from the run altogether.
func planOf(grants []windowsGrant, linked []string) grantPlan {
	p := grantPlan{cutSet: map[string]bool{}, aclAt: map[string]int{}}
	for _, g := range grants {
		if nestedIn(g, grants) {
			p.cut(g.real)
		}
		p.set(rootGrant(g))
		for _, k := range keptPaths(g) {
			p.keep(g, k, grants)
		}
	}
	for _, f := range linked {
		p.cut(f)
		p.set(aclGrant{path: f, none: true})
	}
	return p
}

// keep plans k, inside g: kept from inheriting, readable alone if it is
// read-only, and the directories leading to it guarded. In a closed folder
// inside g nothing is given on g's account (audit 26/12: a secret in
// another's folder opened that folder): what it shows has its own grants.
func (p *grantPlan) keep(g windowsGrant, k keptPath, grants []windowsGrant) {
	full := filepath.Join(g.real, filepath.FromSlash(k.rel))
	info, err := os.Lstat(full)
	if err != nil {
		return // not there: nothing to keep
	}
	if k.readOnly && shutIn(full, g, grants) && nearest(full, grants).closed {
		return // no grant reaches it
	}
	p.cut(full)
	if k.readOnly {
		p.set(aclGrant{path: full, self: readAccess, inherited: readAccess, dir: info.IsDir()})
	} else {
		p.set(aclGrant{path: full, none: true})
	}
	for dir := path.Dir(k.rel); dir != "."; dir = path.Dir(dir) {
		d := filepath.Join(g.real, filepath.FromSlash(dir))
		if shutIn(d, g, grants) {
			continue
		}
		p.cut(d)
		if access, ok := guardAccess(g, dir); ok {
			p.set(aclGrant{path: d, self: access &^ windows.DELETE, inherited: access, dir: true})
		}
	}
}

// guardAccess is what a directory guarding a kept path of g gets: g's
// access, reading alone inside a read-only path, nothing at all (ok
// false: it is kept as it is) when it is itself kept or lies inside a
// hidden path. Within one mount the stronger restriction always holds.
func guardAccess(g windowsGrant, dir string) (windows.ACCESS_MASK, bool) {
	access := accessOf(g.Writable)
	d := pathKey(dir)
	for _, k := range keptPaths(g) {
		rel := pathKey(k.rel)
		if d == rel || !k.readOnly && strings.HasPrefix(d, rel+"/") {
			return 0, false
		}
		if strings.HasPrefix(d, rel+"/") {
			access = readAccess
		}
	}
	return access, true
}

func (p *grantPlan) cut(path string) {
	if k := pathKey(path); !p.cutSet[k] {
		p.cutSet[k] = true
		p.cuts = append(p.cuts, path)
	}
}

// set plans a, replacing what an earlier mount planned on that path.
func (p *grantPlan) set(a aclGrant) {
	k := pathKey(a.path)
	if i, ok := p.aclAt[k]; ok {
		p.acls[i] = a
		return
	}
	p.aclAt[k] = len(p.acls)
	p.acls = append(p.acls, a)
}

// rootGrant is a mount's own path: its access but deletion, and all of it
// on what a directory holds.
func rootGrant(g windowsGrant) aclGrant {
	if g.closed {
		return aclGrant{path: g.real, self: passAccess, dir: true}
	}
	access := accessOf(g.Writable)
	a := aclGrant{path: g.real, self: access &^ windows.DELETE, dir: g.dir}
	if g.dir {
		a.inherited = access
	}
	return a
}

// nestedIn says whether g lies inside another of the grants and would
// inherit from it: from the nearest, which when closed gives nothing and
// lets nothing from above through.
func nestedIn(g windowsGrant, grants []windowsGrant) bool { return !nearest(g.real, grants).closed }

// nearest is the innermost of the grants that holds path, not at path
// itself; a closed one when none does.
func nearest(path string, grants []windowsGrant) windowsGrant {
	near := windowsGrant{closed: true}
	for _, o := range grants {
		if !strings.EqualFold(o.real, path) && within(path, o.real) && len(o.real) > len(near.real) {
			near = o
		}
	}
	return near
}

// shutIn says whether path is, or lies in, a closed folder inside g.
func shutIn(path string, g windowsGrant, grants []windowsGrant) bool {
	return slices.ContainsFunc(grants, func(c windowsGrant) bool {
		return c.closed && !strings.EqualFold(c.real, g.real) && within(c.real, g.real) && within(path, c.real)
	})
}

type keptPath struct {
	rel      string
	readOnly bool
}

// keptPaths are g's hidden paths, then its read-only ones.
func keptPaths(g windowsGrant) []keptPath {
	out := make([]keptPath, 0, len(g.hide)+len(g.readOnly))
	for _, h := range g.hide {
		out = append(out, keptPath{rel: h})
	}
	for _, ro := range g.readOnly {
		out = append(out, keptPath{rel: ro, readOnly: true})
	}
	return out
}

// apply gives sid a on its path.
func (a aclGrant) apply(sid *windows.SID) error {
	switch {
	case a.none:
		return nil
	case a.dir && a.inherited != 0:
		return grantSplit(a.path, sid, a.self, a.inherited)
	default:
		return changeACLWith(a.path, windows.EXPLICIT_ACCESS{AccessPermissions: a.self, AccessMode: windows.GRANT_ACCESS, Inheritance: windows.NO_INHERITANCE}, sid)
	}
}
