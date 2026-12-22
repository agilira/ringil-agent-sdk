// sandbox_test.go: checks of a Spec that need no sandbox
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package sandbox

import (
	"runtime"
	"strconv"
	"testing"

	"github.com/agilira/go-errors"
)

// Audit 18/11: hidden paths over several mounts exceeded bubblewrap's
// argument limit and made every start fail obscurely.
func TestHiddenBudgetAcrossMounts(t *testing.T) {
	hide := make([]string, MaxHidden/2+1)
	for i := range hide {
		hide[i] = "d" + strconv.Itoa(i)
	}
	mounts := []Mount{{Source: tgt("/a"), Target: tgt("/a"), Hide: hide}, {Source: tgt("/b"), Target: tgt("/b"), Hide: hide}}
	if err := validateMounts(mounts); !errors.HasCode(err, ErrConfig) {
		t.Fatalf("budget not enforced: %v", err)
	}
	if err := validateMounts(mounts[:1]); err != nil {
		t.Fatalf("one mount within budget refused: %v", err)
	}
}

// tgt is the absolute path p inside the sandbox: as it is on Unix, on
// drive C: on Windows, where a granted path appears at its own path.
func tgt(p string) string {
	if runtime.GOOS == "windows" {
		return "C:" + p
	}
	return p
}
