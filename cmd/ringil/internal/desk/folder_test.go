// folder_test.go: the system's folder dialog
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package desk

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
)

// The dialog of each system, with the start folder and the title as its
// arguments, never in its script.
func TestPickerCommand(t *testing.T) {
	none := func(string) (string, error) { return "", os.ErrNotExist }
	odd := `C:\x'; rm -rf $env:HOME`
	win := pickerCommand(context.Background(), "windows", odd, "t", none)
	if win == nil || strings.Contains(strings.Join(win.Args, " "), odd) || !slices.Contains(win.Env, "RINGIL_PICK_START="+odd) {
		t.Errorf("windows: the folder must go by the environment: %v", win)
	}
	mac := pickerCommand(context.Background(), "darwin", odd, "t", none)
	if mac == nil || mac.Args[len(mac.Args)-2] != odd || strings.Contains(mac.Args[2], odd) {
		t.Errorf("darwin: the folder must be an argument of the script: %v", mac)
	}
}

// On Linux the dialog there is: zenity, else kdialog, else none.
func TestPickerCommandLinux(t *testing.T) {
	none := func(string) (string, error) { return "", os.ErrNotExist }
	zenity := func(n string) (string, error) {
		if n == "zenity" {
			return "/usr/bin/zenity", nil
		}
		return "", os.ErrNotExist
	}
	if cmd := pickerCommand(context.Background(), "linux", "/home/u", "t", zenity); cmd == nil || cmd.Args[0] != "/usr/bin/zenity" {
		t.Errorf("linux with zenity: %v", cmd)
	}
	if slices.Contains(pickerCommand(context.Background(), "linux", "", "t", zenity).Args, "--filename=/") {
		t.Error("zenity without a start folder started at /")
	}
	if cmd := pickerCommand(context.Background(), "linux", "/home/u", "t", none); cmd != nil {
		t.Errorf("linux with no dialog: %v", cmd)
	}
}

// A dialog closed is told from one that could not open, on each system.
func TestPickerCancelled(t *testing.T) {
	for _, c := range []struct {
		goos   string
		code   int
		stderr string
		want   bool
	}{
		{"darwin", 1, "execution error: User canceled. (-128)", true},
		{"darwin", 1, "No user interaction allowed. (-1713)", false},
		{"linux", 1, "Gtk-Message: mapped without a transient parent", true},
		{"linux", 255, "cannot open display", false},
		{"windows", 1, "", false},
	} {
		if got := cancelled(c.goos, c.code, c.stderr); got != c.want {
			t.Errorf("%s %d %q: %v", c.goos, c.code, c.stderr, got)
		}
	}
}
