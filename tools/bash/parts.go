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
// only what they say.
func (t *tool) inParts(mounts []sandbox.Mount) ([]sandbox.Mount, error) {
	if t.cfg.Parts == nil {
		return mounts, nil
	}
	work := pathsec.Real(t.cfg.Dir)
	for _, p := range t.cfg.Parts() {
		dir := pathsec.Real(p.Dir)
		show := shownIn(dir, p.Show)
		if len(show) > MaxShown {
			return nil, agent.ToolError(ErrConfig, "This command cannot run: too many separate files are open to it. Use the file tools.")
		}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			continue
		}
		mounts = t.inPart(mounts, dir, work, show)
	}
	return mounts, nil
}

// inPart are mounts with dir showing only show.
func (t *tool) inPart(mounts []sandbox.Mount, dir, work string, show []string) []sandbox.Mount {
	placed := dir == work // by its own path; a link to it, granted too, is another way in
	if !placed && within(work, dir) {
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
	return append(mounts, t.partMount(mounts[0], dir, work, show))
}

// partMount is dir showing only show; in the work, written as the work is.
func (t *tool) partMount(whole sandbox.Mount, dir, work string, show []string) sandbox.Mount {
	m := sandbox.Mount{Source: dir, Show: []string{}}
	hide, err := t.readHidden(dir)
	if err != nil {
		return m // nothing of it
	}
	m.Hide = hide
	if rel, err := filepath.Rel(work, dir); err == nil && filepath.IsLocal(rel) {
		rel = filepath.ToSlash(rel)
		m.Writable = true
		m.Hide = append(m.Hide, under(whole.Hide, rel)...)
		m.ReadOnly = under(whole.ReadOnly, rel)
	}
	filterForShow(&m, show)
	return m
}

// under are the paths of rels in dir, relative to it.
func under(rels []string, dir string) []string {
	var out []string
	for _, r := range rels {
		if in, ok := strings.CutPrefix(r, dir+"/"); ok {
			out = append(out, in)
		}
	}
	return out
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
