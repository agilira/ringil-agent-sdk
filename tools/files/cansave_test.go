// cansave_test.go: a good place is not refused
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"path/filepath"
	"strconv"
	"sync"
	"testing"
)

// Asked while another save makes the same new folder, a good place is not
// refused.
func TestCanSaveBesideASave(t *testing.T) {
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	ws, err := New(Config{Dirs: []string{dir}})
	if err != nil {
		t.Fatal(err)
	}
	bad := 0
	for i := range 300 {
		p := "img" + strconv.Itoa(i) + "/a.png"
		var wg sync.WaitGroup
		wg.Go(func() { _, _ = ws.SaveNew(t.Context(), p, []byte("x")) })
		var refused error
		wg.Go(func() { refused = ws.CanSave(t.Context(), p) })
		wg.Wait()
		if refused != nil {
			bad++
			err = refused
		}
	}
	if bad > 0 {
		t.Errorf("%d of 300 refused: %v", bad, err)
	}
}
