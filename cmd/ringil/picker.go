// picker.go: the system's own dialog to choose a folder
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	stderrors "errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/procs"
)

// A browser never hands a page the path of a folder it chose; serve runs
// on the person's own computer, so it opens the system's dialog itself
// and the app gets the path. None in a container: its folders are the
// mounts.

// pickerCommand is the command that shows goos's folder dialog starting
// at start, and prints the folder chosen; nil when the system has none
// (Linux without zenity nor kdialog).
func pickerCommand(ctx context.Context, goos, start, title string, look func(string) (string, error)) *exec.Cmd {
	switch goos {
	case "windows":
		// Windows' own folder dialog; the path printed in UTF-8. The start
		// folder and the title go in by the environment: arguments after
		// -Command would be read as more of the script.
		script := `[Console]::OutputEncoding=[Text.Encoding]::UTF8; Add-Type -AssemblyName System.Windows.Forms; ` +
			`$d=New-Object System.Windows.Forms.FolderBrowserDialog; $d.Description=$env:RINGIL_PICK_TITLE; $d.SelectedPath=$env:RINGIL_PICK_START; ` +
			`$d.ShowNewFolderButton=$true; $o=New-Object System.Windows.Forms.Form -Property @{TopMost=$true}; ` +
			`if ($d.ShowDialog($o) -eq 'OK') { $d.SelectedPath }`
		cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-STA", "-Command", script) // #nosec G204 -- a fixed script; its data in the environment
		cmd.Env = append(os.Environ(), "RINGIL_PICK_START="+start, "RINGIL_PICK_TITLE="+title)
		procs.HideConsole(cmd) // over the browser, and no console window flashing
		return cmd
	case "darwin":
		// choose folder; the start folder and the title as arguments.
		script := `on run argv
	activate
	if (item 1 of argv) is "" then
		return POSIX path of (choose folder with prompt (item 2 of argv))
	end if
	return POSIX path of (choose folder with prompt (item 2 of argv) default location (POSIX file (item 1 of argv)))
end run`
		return exec.CommandContext(ctx, "osascript", "-e", script, start, title) // #nosec G204 -- a fixed script, its arguments as data
	}
	if p, err := look("zenity"); err == nil {
		args := []string{"--file-selection", "--directory", "--title=" + title}
		if start != "" {
			args = append(args, "--filename="+start+string(filepath.Separator))
		}
		return exec.CommandContext(ctx, p, args...) // #nosec G204 -- the dialog, its folder and title
	}
	if p, err := look("kdialog"); err == nil {
		args := []string{"--title", title, "--getexistingdirectory"}
		if start != "" {
			args = append(args, start)
		}
		return exec.CommandContext(ctx, p, args...) // #nosec G204 -- the dialog, its folder and title
	}
	return nil
}

// canPick: this system has a folder dialog serve can show: on Linux a
// screen too (no dialog over SSH or from a service with no display).
func canPick() bool {
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" && os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return false
	}
	return pickerCommand(context.Background(), runtime.GOOS, "", "", exec.LookPath) != nil
}

// cancelled: the dialog of goos ended with code because the person closed
// it, not because it could not open. Windows' script prints nothing and
// ends well when closed; osascript says -128; zenity and kdialog end with
// 1 (GTK may still write its warnings: the screen they need is checked
// by canPick).
func cancelled(goos string, code int, stderr string) bool {
	switch goos {
	case "windows":
		return false
	case "darwin":
		return strings.Contains(stderr, "(-128)")
	}
	return code == 1
}

// pickFolder shows the system's folder dialog at start and returns the
// folder chosen, "" when the person closed it.
func pickFolder(ctx context.Context, start, title string) (string, error) {
	cmd := pickerCommand(ctx, runtime.GOOS, start, title, exec.LookPath)
	if cmd == nil {
		return "", errors.New(clierr.Usage, "this system has no folder dialog: write the folder's path")
	}
	var stderr strings.Builder
	cmd.Stderr = &limitedWriter{w: &stderr, left: 4096}
	out, err := cmd.Output()
	var exit *exec.ExitError
	if stderrors.As(err, &exit) && cancelled(runtime.GOOS, exit.ExitCode(), stderr.String()) {
		return "", nil
	}
	if err != nil {
		return "", errors.Wrap(err, clierr.Usage, "the folder dialog did not open: "+strings.TrimSpace(stderr.String()))
	}
	dir := strings.TrimSpace(strings.TrimPrefix(string(out), "\ufeff")) // PowerShell's UTF-8 may start with a BOM
	if dir == "" {
		return "", nil
	}
	return filepath.Clean(dir), nil // macOS ends a folder with a /
}

// limitedWriter keeps at most left bytes of what it is given.
type limitedWriter struct {
	w    *strings.Builder
	left int
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	if l.left > 0 {
		n := min(len(p), l.left)
		l.w.Write(p[:n])
		l.left -= n
	}
	return len(p), nil
}
