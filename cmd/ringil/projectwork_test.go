// projectwork_test.go: a project's commits, their messages
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"strings"
	"testing"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"

	"github.com/agilira/ringil-agent-sdk/gitrepo"
)

func TestCommitMessage(t *testing.T) {
	a, m, d := gitrepo.Added, gitrepo.Modified, gitrepo.Deleted
	for want, in := range map[string][]gitrepo.Change{
		"Add index.html, site.css; update app.js": {{Op: a, Path: "index.html"}, {Op: a, Path: "css/site.css"}, {Op: m, Path: "app.js"}},
		"Remove old.md":  {{Op: d, Path: "old.md"}},
		"Update 1 file":  {{Op: m, Path: strings.Repeat("x", 80)}},
		"Update 2 files": {{Op: m, Path: strings.Repeat("x", 40)}, {Op: a, Path: strings.Repeat("y", 40)}},
	} {
		if got := commitMessage(in); got != want {
			t.Errorf("commitMessage(%v) = %q, want %q", in, got, want)
		}
	}
}

// gitLog is dir's history, newest first: author|subject a line; "" with
// no commit.
func gitLog(t *testing.T, dir string) string {
	t.Helper()
	repo, err := git.PlainOpen(dir)
	if err != nil {
		t.Fatalf("git open %s: %v", dir, err)
	}
	iter, err := repo.Log(&git.LogOptions{})
	if err != nil {
		return ""
	}
	var lines []string
	_ = iter.ForEach(func(c *object.Commit) error {
		lines = append(lines, c.Author.Name+"|"+strings.TrimSpace(c.Message))
		return nil
	})
	return strings.Join(lines, "\n")
}
