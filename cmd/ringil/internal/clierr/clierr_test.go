// clierr_test.go: an error said again, its code once
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package clierr

import (
	"fmt"
	"io"
	"testing"

	"github.com/agilira/go-errors"
)

func TestSaid(t *testing.T) {
	ours := errors.New(Usage, "no such name")
	for want, err := range map[string]error{
		"no such name":                ours,
		"in the file":                 errors.Wrap(ours, Usage, "in the file"),
		"EOF":                         io.EOF,
		"here: [USAGE]: no such name": fmt.Errorf("here: %w", ours),
	} {
		if got := Said(err); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}
