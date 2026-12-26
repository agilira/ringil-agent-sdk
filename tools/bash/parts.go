// parts.go: folders a command sees a part of
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package bash

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/sandbox"
)

// MaxShown bounds the paths a Part shows, those in another of them not
// counted: more is a command refused, never one shown less in silence.
const MaxShown = 600

// inParts are mounts, the work first, with Config.Parts' folders showing
// only what they say, and (where a path cannot be shown on its own) the
// relative paths each mount must keep visible during compaction.
func (t *tool) inParts(mounts []sandbox.Mount) ([]sandbox.Mount, map[string][]string, error) {
	if t.cfg.Parts == nil {
		return mounts, nil, nil
	}
	var keep map[string][]string
	if !placeable {
		keep = map[string][]string{}
	}
	work := pathsec.Real(t.cfg.Dir)
	for _, p := range t.cfg.Parts() {
		dir := pathsec.Real(p.Dir)
		show := shownIn(dir, p.Show)
		if len(show) > MaxShown {
			return nil, nil, agent.ToolError(ErrConfig, "This command cannot run: too many separate files are open to it. Use the file tools.")
		}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			continue
		}
		mounts = t.inPart(mounts, dir, work, show, keep)
	}
	return mounts, keep, nil
}

// inPart are mounts with dir showing only show. Where a path cannot be
// shown on its own (Windows), the rest is hidden in each mount that has it.
func (t *tool) inPart(mounts []sandbox.Mount, dir, work string, show []string, keep map[string][]string) []sandbox.Mount {
	if !placeable {
		hideRest(mounts, dir, work, show, keep)
		return mounts
	}
	placed := dir == work // by its own path; a link to it, granted too, is another way in
	if !placed {
		show = slices.DeleteFunc(show, func(rel string) bool { return within(filepath.Join(dir, filepath.FromSlash(rel)), work) })
	}
	for i := range mounts {
		if pathsec.Real(mounts[i].Source) == dir {
			filterForShow(&mounts[i], show)
			placed = placed || filepath.Clean(target(mounts[i])) == dir
		}
	}
	if placed || !slices.ContainsFunc(mounts, func(m sandbox.Mount) bool { return within(dir, pathsec.Real(m.Source)) }) {
		return mounts // no mount shows it
	}
	m := sandbox.Mount{Source: dir, Show: []string{}}
	if hide, err := t.readHidden(dir); err == nil {
		m.Hide = hide
		filterForShow(&m, show)
	}
	return append(mounts, m)
}

// filterForShow sets m.Show to show and keeps only Hide/ReadOnly entries
// that relate to a shown path (inside it, equal to it, or an ancestor that
// blocks showing it).
func filterForShow(m *sandbox.Mount, show []string) {
	m.Show = show
	keep := func(rel string) bool { return !relatesTo(rel, show) }
	m.Hide = slices.DeleteFunc(m.Hide, keep)
	m.ReadOnly = slices.DeleteFunc(m.ReadOnly, keep)
}

func relatesTo(rel string, show []string) bool {
	return slices.ContainsFunc(show, func(s string) bool {
		return rel == s || strings.HasPrefix(rel, s+"/") || strings.HasPrefix(s, rel+"/")
	})
}

// hideRest hides in mounts what dir holds but show and the work, and
// records the kept paths so compaction never folds a parent holding them.
func hideRest(mounts []sandbox.Mount, dir, work string, show []string, keep map[string][]string) {
	if rel, err := filepath.Rel(dir, work); err == nil && rel != "." && filepath.IsLocal(rel) {
		show = append(slices.Clone(show), filepath.ToSlash(rel))
	}
	rest := restOf(dir, "", show)
	for i, m := range mounts {
		at, err := filepath.Rel(pathsec.Real(m.Source), dir)
		if err != nil || !filepath.IsLocal(at) {
			continue
		}
		prefix := filepath.ToSlash(at)
		for _, r := range rest {
			mounts[i].Hide = append(mounts[i].Hide, path.Join(prefix, r))
		}
		tk := filepath.ToSlash(target(mounts[i]))
		for _, s := range show {
			keep[tk] = append(keep[tk], path.Join(prefix, s))
		}
	}
}

// shownIn are the paths of show in dir, relative to it, those in another
// left out, never nil.
func shownIn(dir string, show []string) []string {
	out := []string{}
	for _, p := range show {
		if rel, err := filepath.Rel(dir, pathsec.Real(p)); err == nil && rel != "." && filepath.IsLocal(rel) {
			out = append(out, filepath.ToSlash(rel))
		}
	}
	slices.Sort(out)
	out = slices.Compact(out)
	in := make(map[string]bool, len(out))
	for _, rel := range out {
		in[rel] = true
	}
	return slices.DeleteFunc(out, func(rel string) bool {
		for up := path.Dir(rel); up != "."; up = path.Dir(up) {
			if in[up] {
				return true
			}
		}
		return false
	})
}

// restOf is what there is in root's folder at but show, by its topmost
// paths.
func restOf(root, at string, show []string) []string {
	list, _ := os.ReadDir(filepath.Join(root, filepath.FromSlash(at)))
	var out []string
	for _, d := range list {
		rel := path.Join(at, d.Name())
		switch {
		case slices.Contains(show, rel):
		case slices.ContainsFunc(show, func(s string) bool { return strings.HasPrefix(s, rel+"/") }):
			out = append(out, restOf(root, rel, show)...)
		default:
			out = append(out, rel)
		}
	}
	return out
}
