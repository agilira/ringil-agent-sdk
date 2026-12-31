// shortcut_windows.go: Ringil in the Start menu, and ringilw.exe, the
// icon's launcher with no console
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	_ "embed"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/procs"
)

// iconICO is Ringil's icon for Windows, made from icon/ringil.svg.
//
//go:embed icon/ringil.ico
var iconICO []byte

// launcherName is the launcher's file name: ringil.exe marked windowed
// (windowed), beside its target, launcher.json.
const (
	launcherName   = "ringilw.exe"
	launcherTarget = "launcher.json"
)

type launcher struct {
	Exe  string   `json:"exe"`
	Args []string `json:"args,omitempty"`
}

// launcherDir is where the launcher lives: ringil's folder in the local
// profile (LOCALAPPDATA), never the roaming one, synced at every logon.
func launcherDir() (string, error) {
	local := os.Getenv("LOCALAPPDATA")
	if !filepath.IsAbs(local) {
		return "", errors.New(clierr.Usage, "no LOCALAPPDATA: no launcher here")
	}
	return filepath.Join(local, "ringil"), nil
}

// lnkScript makes or removes Ringil.lnk in the person's Start menu
// programs, wherever Windows keeps them (redirected too): its data in the
// environment, its path printed.
const lnkScript = `[Console]::OutputEncoding=[Text.Encoding]::UTF8; $p=Join-Path ([Environment]::GetFolderPath('Programs')) 'Ringil.lnk'; ` +
	`if ($env:RINGIL_LNK_REMOVE) { if (Test-Path -LiteralPath $p) { Remove-Item -LiteralPath $p } } else { ` +
	`$s=(New-Object -ComObject WScript.Shell).CreateShortcut($p); $s.TargetPath=$env:RINGIL_LNK_TARGET; ` +
	`$s.IconLocation=$env:RINGIL_LNK_ICON+',0'; $s.WorkingDirectory=$env:RINGIL_LNK_DIR; $s.Description='Ringil'; $s.Save() }; ` +
	`Write-Output $p`

// runLnk runs lnkScript with env and says the link's path.
func runLnk(env ...string) (string, error) {
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", lnkScript) // #nosec G204 -- a fixed script; its data in the environment
	cmd.Env = append(os.Environ(), env...)
	procs.HideConsole(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", errors.Wrap(err, clierr.Usage, "the Start menu's Ringil (PowerShell, which a locked-down system may refuse): "+strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

// makeShortcut writes, in ringil's own folder, the launcher (ringil.exe
// marked windowed: started from the icon it opens no console), what it
// starts (exe with flags) and the icon; then Ringil.lnk in the Start menu.
// The launcher only starts exe: an older one starts the ringil of now.
func (c *cli) makeShortcut(exe string, flags []string) (string, error) {
	dir, err := launcherDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", errors.Wrap(err, clierr.Usage, "cannot make "+dir)
	}
	self, err := os.ReadFile(exe) // #nosec G304 G703 -- ringil's own program
	if err != nil {
		return "", errors.Wrap(err, clierr.Usage, "cannot read "+exe)
	}
	w, err := windowed(self)
	if err != nil {
		return "", err
	}
	target, _ := json.Marshal(launcher{Exe: exe, Args: flags})
	for name, body := range map[string][]byte{launcherName: w, launcherTarget: target, "ringil.ico": iconICO} {
		if err := writeAtomic(filepath.Join(dir, name), body, 0o600); err != nil {
			return "", err
		}
	}
	return runLnk("RINGIL_LNK_TARGET="+filepath.Join(dir, launcherName), "RINGIL_LNK_ICON="+filepath.Join(dir, "ringil.ico"), "RINGIL_LNK_DIR="+dir)
}

// removeShortcut takes Ringil.lnk away; the launcher stays in ringil's
// own folder: harmless, and replaced next time.
func removeShortcut() error {
	_, err := runLnk("RINGIL_LNK_REMOVE=1")
	return err
}

// launchFromIcon: this is the launcher (ringilw.exe): it starts its
// target, ringil, with no console, waits for it (it opens the app and
// ends) and shows what went wrong, if anything, in a message box. True
// when it ran, and the process ends.
func launchFromIcon() bool {
	self, err := os.Executable()
	if err != nil || !strings.EqualFold(filepath.Base(self), launcherName) {
		return false
	}
	target := filepath.Join(filepath.Dir(self), launcherTarget)
	if _, err := os.Stat(target); err != nil {
		return false // a ringil.exe renamed, not the launcher: it is ringil
	}
	if msg := runTarget(target); msg != "" {
		messageBox("Ringil", msg)
	}
	return true
}

// runTarget starts the launcher's target and says what went wrong.
func runTarget(path string) string {
	b, err := os.ReadFile(path) // #nosec G304 -- beside the launcher, ringil's own
	var t launcher
	if err != nil || json.Unmarshal(b, &t) != nil || !filepath.IsAbs(t.Exe) {
		return "Ringil's shortcut is broken: run ringil shortcut again."
	}
	if _, err := os.Stat(t.Exe); err != nil {
		return "Ringil is not at " + t.Exe + " any more: run ringil shortcut again where it is now."
	}
	// no bound here: ringil bounds its own waits, and a message box it
	// shows stays until the person closes it; its output is nobody's
	cmd := exec.Command(t.Exe, append(t.Args, "app", "--from-icon")...) // #nosec G204 -- ringil, as its shortcut was made
	procs.HideConsole(cmd)
	err = cmd.Run()
	if _, exited := err.(*exec.ExitError); err != nil && !exited {
		return "Ringil could not start: " + describe(err)
	}
	return "" // ringil, from the icon, shows what went wrong itself
}

// platformAlert shows text in a message box: Windows' way for desktopAlert.
func platformAlert(text string) bool {
	messageBox("Ringil", text)
	return true
}

// messageBox shows text in a message box (MessageBoxW).
func messageBox(title, text string) {
	t, err1 := syscall.UTF16PtrFromString(title)
	m, err2 := syscall.UTF16PtrFromString(text)
	if err1 != nil || err2 != nil {
		return
	}
	const mbIconWarning = 0x30
	// #nosec G103 -- the Windows call's own convention: two UTF-16 strings kept alive by the call
	_, _, _ = syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), mbIconWarning)
}
