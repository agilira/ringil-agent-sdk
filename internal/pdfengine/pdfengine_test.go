// pdfengine_test.go: PDFium started
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdfengine

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/requests"
)

// A cache the engine cannot use (here a file where its folder goes) is
// removed and the engine starts without it: a PDF is still read (audit
// 10/12: the reader stayed dead until a restart, or for good).
func TestPDFEngineSurvivesABadCache(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles the engine: some seconds")
	}
	badCache(t)
	mu.Lock()
	before := shared
	shared = nil
	mu.Unlock()
	t.Cleanup(func() {
		mu.Lock()
		if shared != nil && shared != before {
			_ = shared.Close()
		}
		shared = before
		mu.Unlock()
	})
	made, err := With(strings.NewReader(""), 0, 10*time.Second, func(inst pdfium.Pdfium, _ *Reader, _ *atomic.Bool) (bool, error) {
		_, err := inst.FPDF_CreateNewDocument(&requests.FPDF_CreateNewDocument{})
		return err == nil, err
	})
	if err != nil || !made {
		t.Fatalf("%v %v", made, err)
	}
}

// badCache points the user's cache folder at a temporary one where a file
// stands in the place of the engine's cache folder.
func badCache(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	for _, k := range []string{"XDG_CACHE_HOME", "HOME", "LocalAppData"} {
		t.Setenv(k, home)
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		t.Skip(err)
	}
	cache := filepath.Join(dir, "ringil", "pdfium")
	if err := os.MkdirAll(filepath.Dir(cache), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cache, []byte("not a folder"), 0o600); err != nil {
		t.Fatal(err)
	}
}
