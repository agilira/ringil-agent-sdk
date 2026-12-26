// show_test.go: the parts of a mount
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package sandbox

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/agilira/go-errors"
)

func TestParts(t *testing.T) {
	src := t.TempDir()
	for _, d := range []string{"a/b", "a/.git", "keep", "off", "ab"} {
		if err := os.MkdirAll(filepath.Join(src, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	m := Mount{Source: src, Writable: true, Hide: []string{"a/b", "off", "ab/x"}, ReadOnly: []string{"a/.git", "keep"},
		Show: []string{"a", "a", "a/b", "keep", "off", "gone"}}
	want := []Mount{
		{Source: filepath.Join(src, "a"), Writable: true, Hide: []string{"b"}, ReadOnly: []string{".git"}},
		{Source: filepath.Join(src, "keep")},
	}
	if got := parts(m); !reflect.DeepEqual(got, want) {
		t.Errorf("%+v", got)
	}
	m.Show = []string{}
	if got := allParts([]Mount{m, {Source: "/x"}}); len(got) != 1 || got[0].Source != "/x" {
		t.Errorf("nothing shown: %+v", got)
	}
	if err := validate(Spec{Argv: []string{"true"}, Mounts: []Mount{{Source: src, Target: tgt("/w"), Show: []string{"../x"}}}}); !errors.HasCode(err, ErrConfig) {
		t.Errorf("a way out shown: %v", err)
	}
}

func TestPartsRejectsIntermediateSymlinkAndFileRules(t *testing.T) {
	src := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("nope"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(src, "link")); err != nil {
		t.Skip(err)
	}
	if err := os.WriteFile(filepath.Join(src, "f"), []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := Mount{
		Source:   src,
		Writable: true,
		Hide:     []string{"f/x"},
		ReadOnly: []string{"f/y"},
		Show:     []string{"link/secret.txt", "f"},
	}
	got := parts(m)
	want := []Mount{{Source: filepath.Join(src, "f"), Writable: true}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
