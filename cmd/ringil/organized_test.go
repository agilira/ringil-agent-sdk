// organized_test.go: what organize_files moves stays shown, where it is now
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/tools/files"
)

// organizingCli is movingCli with the app's organize_files; call runs it on
// triples: what, path, to.
func organizingCli(t *testing.T) (c *cli, work string, call func(said ...string) (string, error)) {
	t.Helper()
	c, work = movingCli(t)
	bin := t.TempDir()
	c.trash = func(p string) error { return os.Rename(p, filepath.Join(bin, filepath.Base(p))) }
	ws, err := files.New(files.Config{Dirs: []string{work}, Trash: c.toTrash(), Organized: c.organized})
	if err != nil {
		t.Fatal(err)
	}
	c.ws = ws
	tools := c.showMade(c.projectWrites(c.shopWrites(ws.WriteTools())), work)
	at := slices.IndexFunc(tools, func(x agent.Tool) bool { return x.Spec().Name == organizeTool })
	return c, work, func(said ...string) (string, error) {
		var all []map[string]string
		for one := range slices.Chunk(said, 3) {
			m := map[string]string{"do": one[0], "path": one[1]}
			if one[2] != "" {
				m["to"] = one[2]
			}
			all = append(all, m)
		}
		in, _ := json.Marshal(map[string]any{"changes": all})
		out, err := tools[at].Call(artifact.WithScope(context.Background(), "conv-1"), in)
		return out.Content, err
	}
}

func TestOrganizedFilesStayShown(t *testing.T) {
	c, work, call := organizingCli(t)
	keepMugs(t, c, work, 12)
	var said []string
	for i := range 12 {
		said = append(said, "move", fmt.Sprintf("tazze/t%02d.png", i), "catalogo/")
	}
	out, err := call(said...)
	if err != nil || !strings.HasSuffix(out, movedLine(12)) {
		t.Fatalf("%q %v", out, err)
	}
	checkMugsMoved(t, keptRows(t, c, work))
	// and with their folder, twice, by one call
	if out, err = call("move", "catalogo", "a", "move", "a", "b/c"); err != nil || !strings.HasSuffix(out, movedLine(12)) {
		t.Fatalf("%q %v", out, err)
	}
	if rows := keptRows(t, c, work); len(rows) != 12 || rows["b/c/t03.png"].Title != "Mug" {
		t.Fatalf("rows %s", titles(rows))
	}
}

// Two that swap keep each its title, and one that cannot go moves none.
func TestOrganizedSwap(t *testing.T) {
	c, work, call := organizingCli(t)
	writeTexts(t, work, map[string]string{"a.png": "A", "b.png": "B"})
	ctx := artifact.WithScope(context.Background(), "conv-1")
	for _, n := range []string{"a", "b"} {
		if _, ok := c.keepOne(ctx, filepath.Join(work, n+".png"), "was "+n); !ok {
			t.Fatal("not kept")
		}
	}
	before := titles(keptRows(t, c, work))
	if out, err := call("move", "a.png", "x.png", "move", "none", "y"); err == nil {
		t.Fatal(out)
	}
	if now := titles(keptRows(t, c, work)); now != before {
		t.Fatalf("rows %s", now)
	}
	if _, err := call("move", "a.png", "x.png", "move", "b.png", "a.png", "move", "x.png", "b.png"); err != nil {
		t.Fatal(err)
	}
	if rows := keptRows(t, c, work); len(rows) != 2 || rows["a.png"].Title != "was b" || rows["b.png"].Title != "was a" {
		t.Fatalf("rows %s", titles(rows))
	}
}

// The project's history has each file where it was and where it is.
func TestOrganizedIsMarked(t *testing.T) {
	c, work, _ := organizingCli(t)
	c.projectWork = newProjectWork(work)
	writeTexts(t, work, map[string]string{"new/in/a.txt": "a"})
	real := pathsec.Real(work)
	c.markOrganized(files.Organized{Do: files.DoMove, From: filepath.Join(real, "old"), To: filepath.Join(real, "new")})
	if got := c.projectWork.paths(); !slices.Equal(got, []string{"new/in/a.txt", "old", "old/in/a.txt"}) {
		t.Fatalf("marked %q", got)
	}
}
