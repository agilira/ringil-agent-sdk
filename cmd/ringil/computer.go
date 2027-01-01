// computer.go: the computer as it is now, told when the terminal opens on it
//
// The sandbox shows a command its own processes and a part of the disk: asked
// why the computer was slow, the agent went around in it for ten commands
// (31/12). What to look at first is always the same, so the code looks.
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"cmp"
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/procs"
)

const (
	// maxLooking is how long the computer may take to say how it is: a slow one
	// is who it is asked of, and Windows' took over 6 seconds (1/1).
	maxLooking = 20 * time.Second
	// maxMeasuring is how long its caches are measured: what is not seen by then
	// is told.
	maxMeasuring = 6 * time.Second
	// topLines is what is kept of the programs running, heaviest first.
	topLines = 20
	// leastCache is the size from which a cache is told, maxCaches how many are.
	leastCache = 100 << 20
	maxCaches  = 10
)

// look is a command that only reads; from is where what it says begins, the
// last time it says it.
type look struct {
	line []string
	from string
	max  int
}

// looks are what is run on each system. The programs are told by their names
// alone: what they were started with may hold a password.
var looks = map[string][]look{
	"linux": {
		{line: []string{"uname", "-srm"}},
		{line: []string{"cat", "/etc/os-release"}, max: 4},
		{line: []string{"top", "-b", "-n", "2", "-d", "1", "-w", "120"}, from: "top - ", max: topLines},
		{line: []string{"df", "-h", "-x", "tmpfs", "-x", "devtmpfs", "-x", "squashfs", "-x", "efivarfs"}},
	},
	"darwin": {
		{line: []string{"sw_vers"}},
		{line: []string{"top", "-l", "2", "-s", "1", "-n", "12", "-o", "cpu", "-stats", "command,cpu,mem"}, from: "Processes:", max: topLines + 5},
		{line: []string{"df", "-h", "/System/Volumes/Data"}},
	},
	"windows": {
		{line: []string{"powershell", "-NoProfile", "-NonInteractive", "-Command", windowsLook}, max: 2 * topLines},
	},
}

// installs is how programs are put in, taken off and updated on each system.
var installs = map[string]string{
	"linux":   "Programs: the distribution's own installer with pkexec, or flatpak or snap if they are there.",
	"darwin":  "This is a Mac. Programs: brew if it is there, else the maker's own installer; what needs an administrator goes through osascript with administrator privileges, never sudo.",
	"windows": "This is Windows. Programs: winget with --accept-package-agreements --accept-source-agreements; what needs an administrator goes through Start-Process -Verb RunAs, and Windows asks the user.",
}

const windowsLook = `$o = Get-CimInstance Win32_OperatingSystem
"$($o.Caption) $($o.Version), memory free $([int]($o.FreePhysicalMemory/1KB)) of $([int]($o.TotalVisibleMemorySize/1KB)) MB, processor $((Get-CimInstance Win32_Processor | Measure-Object LoadPercentage -Average).Average)%"
Get-CimInstance Win32_LogicalDisk -Filter 'DriveType=3' | ForEach-Object { "$($_.DeviceID) free $([int]($_.FreeSpace/1GB)) of $([int]($_.Size/1GB)) GB" }
Get-CimInstance Win32_PerfFormattedData_PerfProc_Process | Where-Object { $_.Name -notin '_Total','Idle' } | Sort-Object PercentProcessorTime,WorkingSet -Descending | Select-Object -First 15 | ForEach-Object { "$($_.Name) processor $($_.PercentProcessorTime)% memory $([int]($_.WorkingSet/1MB)) MB" }`

// computerNow is the state of the computer, for a model; what cannot be seen
// is left out.
func computerNow(ctx context.Context) string {
	measuring, enough := context.WithTimeout(ctx, maxMeasuring)
	defer enough()
	ctx, done := context.WithTimeout(ctx, maxLooking)
	defer done()
	all := looks[runtime.GOOS]
	said := make([]chan string, len(all)+1) // all together: one that is slow takes no time from the rest
	for i := range said {
		said[i] = make(chan string, 1)
		go func() {
			if i == len(all) {
				said[i] <- cachesNow(measuring)
				return
			}
			said[i] <- all[i].run(ctx)
		}()
	}
	var parts, late []string
	for i, from := range said {
		what, until := "the caches", measuring
		if i < len(all) {
			what, until = all[i].line[0], ctx
		}
		if got, ok := inTime(until, from); got != "" {
			parts = append(parts, got)
		} else if !ok || i < len(all) {
			late = append(late, what)
		}
	}
	if len(late) > 0 {
		parts = append(parts, "Not known, for want of time: "+strings.Join(late, ", ")+".")
	}
	return strings.Join(parts, "\n\n")
}

// inTime is what from says, waited for a little after ctx ends: a folder on a
// network that is gone holds who looks at it.
func inTime(ctx context.Context, from <-chan string) (string, bool) {
	select {
	case said := <-from:
		return said, true
	case <-ctx.Done():
	}
	select {
	case said := <-from:
		return said, true
	case <-time.After(2 * time.Second):
		return "", false
	}
}

func (l look) run(ctx context.Context) string {
	cmd := exec.CommandContext(ctx, l.line[0], l.line[1:]...) // #nosec G204 -- one of looks
	cmd.WaitDelay = time.Second
	cmd.Dir = os.TempDir()
	procs.HideConsole(cmd)
	if runtime.GOOS != "windows" { // the user's own settings of top would show other things
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "LC_ALL=C", "HOME=/nonexistent", "TERM=dumb"}
	}
	out, _ := cmd.Output() // one that failed may have said a part
	said := string(out)
	if at := strings.LastIndex(said, l.from); l.from != "" && at >= 0 {
		said = said[at:]
	}
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(said, "\r", "")), "\n")
	if l.max > 0 {
		lines = lines[:min(len(lines), l.max)]
	}
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.Join(lines, "\n")
}

type cache struct {
	path string
	size int64
}

// cachesNow are the largest folders of temporary things.
func cachesNow(ctx context.Context) string {
	var all []cache
	for _, dir := range cacheFolders() {
		if size := sizeOf(ctx, dir); size >= leastCache {
			all = append(all, cache{dir, size})
		}
	}
	if len(all) == 0 {
		return ""
	}
	slices.SortFunc(all, func(a, b cache) int { return cmp.Compare(b.size, a.size) })
	var b strings.Builder
	b.WriteString("The largest caches:")
	for _, k := range all[:min(len(all), maxCaches)] {
		fmt.Fprintf(&b, "\n%s %d MB", k.path, k.size>>20)
	}
	if ctx.Err() != nil {
		b.WriteString("\n(there was no time to measure them all: some are larger, or not here)")
	}
	return b.String()
}

// cacheFolders are the folders of temporary things. On Windows the folder of
// the caches is that of the programs' data too: only the temporary one is.
func cacheFolders() []string {
	out := []string{os.TempDir()}
	dir, err := os.UserCacheDir()
	if err != nil || runtime.GOOS == "windows" {
		return out
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return out
}

// sizeOf is how much there is in dir, as far as it is seen in time.
func sizeOf(ctx context.Context, dir string) (size int64) {
	_ = filepath.WalkDir(dir, func(_ string, e fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil || !e.Type().IsRegular() {
			return nil //nolint:nilerr // what cannot be seen is not counted
		}
		if info, err := e.Info(); err == nil {
			size += info.Size()
		}
		return nil
	})
	return size
}
