// benchtools.go: the programs commands have on the bench, Ringil's own first
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"github.com/agilira/ringil-agent-sdk/tools/bash"
	"github.com/agilira/ringil-agent-sdk/trigger"
)

// pyLibs is the folder on the bench of what pip installs: hidden, so it is no
// result, and there for the next commands of the request.
const pyLibs = ".python"

// ownPrograms gives commands Ringil's own Python and FFmpeg, before those of
// the computer: most people have none, and a system's Python refuses to install
// a library. A user who asked for the program expects their own, with its
// libraries: there Ringil's stand in for what is missing (31/12, Antonio).
// Windows' sandbox needs more for Python (skills/python.go): there it is as it
// was. One on its way is waited for; one that cannot be had is left out.
func (c *cli) ownPrograms(ctx context.Context, cfg *bash.Config, asked bool) {
	if c.components == nil || runtime.GOOS == "windows" {
		return
	}
	var first []string
	own := func(name, command string) string {
		if asked && hasProgram(command) {
			return ""
		}
		exe, err := c.components.exe(ctx, name, true)
		if err != nil {
			return ""
		}
		first = append(first, filepath.Dir(exe))
		return filepath.Dir(exe)
	}
	if bin := own("python", "python3"); bin != "" {
		cfg.Read = append(cfg.Read, filepath.Dir(bin))
		cfg.Env = map[string]string{"PYTHONUSERBASE": filepath.Join(cfg.Dir, pyLibs), "PIP_DISABLE_PIP_VERSION_CHECK": "1", "PIP_NO_WARN_SCRIPT_LOCATION": "1"}
	}
	if bin := own("ffmpeg", "ffmpeg"); bin != "" {
		cfg.Read = append(cfg.Read, bin)
	}
	if len(first) > 0 {
		cfg.Path = slices.Concat(first, slices.DeleteFunc(filepath.SplitList(os.Getenv("PATH")), func(d string) bool { return !filepath.IsAbs(d) }))
	}
}

// hasProgram: the computer has it. macOS has a python3 that only offers to
// install the developer tools, where they are not.
func hasProgram(command string) bool {
	at, err := exec.LookPath(command)
	if err != nil {
		return false
	}
	return runtime.GOOS != "darwin" || at != "/usr/bin/python3" || exists("/Library/Developer/CommandLineTools") || exists("/Applications/Xcode.app")
}

// keepHouse takes away, every hour until run ends, the benches of runs that
// did not end well: before, only the next use of the terminal did.
func keepHouse(run context.Context) (stop func()) {
	hourly, err := trigger.Parse("@hourly", nil)
	if err != nil {
		panic("keepHouse: " + err.Error()) // a constant
	}
	ctx, cancel := context.WithCancel(run)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			sweepBenches()
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Until(hourly.Next(time.Now()))):
			}
		}
	}()
	return func() { cancel(); <-done }
}
