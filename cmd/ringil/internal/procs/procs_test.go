// procs_test.go: a program started again as itself
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package procs

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

const life = "RINGIL_PROCS_LIFE" // which life of the program a test starts this is

// Restart is the same program anew, with its arguments, its environment
// and where it writes.
func TestRestart(t *testing.T) {
	switch os.Getenv(life) {
	case "first":
		_ = os.Setenv(life, "second")
		Restart()
		fmt.Println("not started again")
		os.Exit(3)
	case "second":
		fmt.Println("again:", os.Args[len(os.Args)-1])
		os.Exit(0)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestRestart$", "an argument") // #nosec G204 G702 -- this test itself
	cmd.Env = append(os.Environ(), life+"=first")
	out, err := cmd.CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "again: an argument" {
		t.Errorf("%q %v", out, err)
	}
}
