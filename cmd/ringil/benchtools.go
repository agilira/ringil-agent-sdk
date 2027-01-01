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
	"strings"
	"time"

	"github.com/agilira/ringil-agent-sdk/tools/bash"
	"github.com/agilira/ringil-agent-sdk/trigger"
)

// pyLibs is the folder on the bench of what pip installs, and of what Python
// and its charts keep to start sooner (a table's library in half a second, not
// three): hidden, so it is no result, and there for the next commands of the
// request.
const pyLibs = ".python"

// ownPrograms gives commands Ringil's own Python and FFmpeg, before those of
// the computer: most people have none, and a system's Python refuses to install
// a library. A user who asked for the program expects their own, with its
// libraries: there Ringil's stand in for what is missing (31/12, Antonio).
// One on its way is waited for; one that cannot be had is left out.
func (c *cli) ownPrograms(ctx context.Context, cfg *bash.Config, asked bool) {
	if c.components == nil {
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
	if bin := own("python", pythonCommand()); bin != "" {
		cfg.Read = append(cfg.Read, wholePython(bin))
		libs := filepath.Join(cfg.Dir, pyLibs)
		cfg.Env = map[string]string{"PYTHONUSERBASE": libs, "PYTHONPYCACHEPREFIX": filepath.Join(libs, "cache"), "MPLCONFIGDIR": filepath.Join(libs, "charts"), "PYTHONUTF8": "1", "PIP_DISABLE_PIP_VERSION_CHECK": "1", "PIP_NO_WARN_SCRIPT_LOCATION": "1"}
	}
	if bin := own("ffmpeg", "ffmpeg"); bin != "" {
		cfg.Read = append(cfg.Read, bin)
	}
	if len(first) > 0 {
		cfg.Path = slices.Concat(first, slices.DeleteFunc(filepath.SplitList(os.Getenv("PATH")), func(d string) bool { return !filepath.IsAbs(d) }))
	}
}

// pythonCommand is how Python is called where it was installed by its maker.
func pythonCommand() string {
	if runtime.GOOS == "windows" {
		return "python"
	}
	return "python3"
}

// wholePython is the folder of all of the Python whose program is in bin: on
// Windows the same one.
func wholePython(bin string) string {
	if filepath.Base(bin) == "bin" {
		return filepath.Dir(bin)
	}
	return bin
}

// hasProgram: the computer has it. macOS has a python3 that only offers to
// install the developer tools, where they are not; Windows a python that only
// opens the Store.
func hasProgram(command string) bool {
	at, err := exec.LookPath(command)
	if err != nil || strings.Contains(strings.ToLower(at), `\microsoft\windowsapps\`) {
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
