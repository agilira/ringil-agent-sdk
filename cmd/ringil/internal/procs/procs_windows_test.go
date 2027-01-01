// procs_windows_test.go: no console window flashes
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package procs

import (
	"os/exec"
	"strings"
	"testing"
)

// What a shell does here: start a program and wait for it, or leave it.
var (
	shell  = []string{"cmd", "/c"}
	waits  = "echo started& ping -n 30 127.0.0.1"
	leaves = "start /b ping -n 30 127.0.0.1& echo started"
)

func TestHideConsole(t *testing.T) {
	cmd := exec.Command("cmd", "/c", "echo here")
	HideConsole(cmd)
	if a := cmd.SysProcAttr; a == nil || !a.HideWindow || a.CreationFlags&createNoWindow == 0 {
		t.Fatalf("%+v", a)
	}
	if out, err := cmd.Output(); err != nil || strings.TrimSpace(string(out)) != "here" {
		t.Errorf("%q %v", out, err)
	}
}

// Detached it still runs as it was told, where it was told.
func TestStartDetached(t *testing.T) {
	var out strings.Builder
	cmd := exec.Command("cmd", "/c", "cd & echo %RINGIL_A%")
	cmd.Dir, cmd.Env, cmd.Stdout = t.TempDir(), append(cmd.Environ(), "RINGIL_A=b"), &out
	started, err := StartDetached(cmd)
	if err != nil {
		t.Fatal(err)
	}
	if err := started.Wait(); err != nil {
		t.Fatal(err)
	}
	if got := strings.Fields(out.String()); len(got) != 2 || got[1] != "b" {
		t.Errorf("%q", out.String())
	}
	if _, err := StartDetached(exec.Command(`C:\none\of\this.exe`)); err == nil {
		t.Error("a program that is not there started")
	}
}
