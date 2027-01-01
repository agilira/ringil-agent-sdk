// notes_test.go: a PDF's notes, and the picture of its card
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agilira/ringil-agent-sdk/artifact"
)

// A note put on a PDF has the picture of its card made again, by itself.
func TestNotesRemakeThePicture(t *testing.T) {
	d := &drawer{}
	s := artifactAPIWith(t, false, func(cfg *Config) {
		cfg.Draw, cfg.Previews = d.draw, filepath.Join(t.TempDir(), "previews")
		cfg.Notes = &Notes{
			Read: func(_ context.Context, data []byte) (any, string, error) { return []string{string(data)}, "", nil },
			Write: func(_ context.Context, data []byte, _ json.RawMessage) ([]byte, string, error) {
				return append(data, " nota"...), "", nil
			},
		}
	})
	a := keepDoc(t, s.arts, filepath.Join(s.dir, "a.pdf"), "pdf")
	a.Kind, a.MediaType = artifact.PDF, "application/pdf"
	a, err := s.arts.Add(t.Context(), a)
	if err != nil {
		t.Fatal(err)
	}
	picture := func() string {
		code, out := s.do("POST", "/v1/artifacts/"+a.ID+"/preview", "")
		if code >= http.StatusMultipleChoices {
			t.Fatal(code, out)
		}
		return out
	}
	first := picture()
	_, said := s.do("GET", "/v1/artifacts/"+a.ID+"/notes", "")
	var was notesAnswer
	if err := json.Unmarshal([]byte(said), &was); err != nil {
		t.Fatal(said)
	}
	drawn := d.times()
	if code, out := s.do("POST", "/v1/artifacts/"+a.ID+"/notes", "{}", "If-Match", was.Version, "Content-Type", "application/json"); code != http.StatusOK || !strings.Contains(out, "pdf nota") {
		t.Fatal(code, out)
	}
	for end := time.Now().Add(20 * time.Second); d.times() == drawn; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("not drawn again by itself")
		}
	}
	if picture() == first {
		t.Error("the same picture")
	}
}

func TestWriteOverRefusesSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.pdf")
	if err := os.WriteFile(target, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.pdf")
	if err := os.Symlink(target, link); err != nil {
		t.Skip(err)
	}
	if err := writeOver(link, []byte("old"), []byte("new")); err == nil {
		t.Fatal("writeOver followed symlink")
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != "old" {
		t.Errorf("the target holds %q, %v", got, err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link is no longer one: %v", err)
	}
}
