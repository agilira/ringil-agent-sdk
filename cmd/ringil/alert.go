// alert.go: what went wrong, shown where a person who clicked an icon
// sees it
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"os"
	"os/exec"
	"runtime"
)

// desktopAlert shows text in the desktop's own way: a notification on
// Linux (notify-send, else zenity), an alert on macOS, a message box on
// Windows. Nothing, when none is there. The text holds no secret: it is
// on the tools' command line, which every person on the machine reads.
func desktopAlert(text string) {
	var cmd *exec.Cmd
	if platformAlert(text) { // Windows: a message box
		return
	}
	switch runtime.GOOS {
	case "darwin":
		// the text in the environment, never in the script
		cmd = exec.Command("osascript", "-e", `display alert "Ringil" message (system attribute "RINGIL_ALERT") as warning`)
		cmd.Env = append(os.Environ(), "RINGIL_ALERT="+text)
	default:
		if p, err := exec.LookPath("notify-send"); err == nil {
			cmd = exec.Command(p, "--app-name=Ringil", "--icon=ringil", "Ringil", text) // #nosec G204 -- the notifier, the text one argument
		} else if p, err := exec.LookPath("zenity"); err == nil {
			cmd = exec.Command(p, "--warning", "--title=Ringil", "--no-markup", "--text="+text) // #nosec G204 -- as above
		} else {
			return
		}
	}
	// started, not waited for: the alert stays until the person closes
	// it, after ringil has ended
	if cmd.Start() == nil {
		go func() { _ = cmd.Wait() }()
	}
}
