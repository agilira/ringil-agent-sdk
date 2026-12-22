// python.go: the host's own Python, for the skills' scripts
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package skills

import (
	"context"
	_ "embed"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/sandbox"
)

// ownPython is what a script sees of the host's own Python.
type ownPython struct {
	path   []string
	mounts []sandbox.Mount
}

// python has argv, when it is Python's, run by the host's own (Options'),
// and says what the script sees of it: a shell script may call it too
// (need: it names it), and must not find the system's instead.
func (r *runner) python(ctx context.Context, argv []string, need bool) (ownPython, error) {
	if err := onlyPython(argv); err != nil {
		return ownPython{}, err
	}
	if r.opts.Python == nil {
		return ownPython{}, nil
	}
	exe, err := r.opts.Python(ctx, need)
	if need && err != nil {
		return ownPython{}, errors.Wrap(err, ErrScript, "no Python for the script").
			WithUserMessage("Python, which this script needs, is not there: " + err.Error())
	}
	if err != nil || exe == "" {
		return ownPython{}, nil
	}
	if argv[0] == "python3" {
		argv[0] = exe
	}
	bin := filepath.Dir(exe)
	if filepath.Base(bin) != "bin" {
		return ownPython{mounts: []sandbox.Mount{{Source: bin}}}, nil // Windows: no PATH there
	}
	return ownPython{path: []string{bin, "/usr/bin", "/bin"}, mounts: []sandbox.Mount{{Source: filepath.Dir(bin)}}}, nil
}

// onlyPython refuses, on Windows, a script whose interpreter is not there:
// its sandbox has neither bash nor node, and a model told only that would
// try again.
func onlyPython(argv []string) error {
	if runtime.GOOS != "windows" || argv[0] == "python3" || filepath.IsAbs(argv[0]) {
		return nil
	}
	return agent.ToolError(ErrScript, "On Windows only Python scripts can run, not this one ("+argv[0]+"). Do its work another way.")
}

// winPython is loaded by Python as it starts in the Windows sandbox.
//
//go:embed winpython/sitecustomize.py
var winPython []byte

// adaptPython writes winPython into its own temporary directory, on
// Windows, never inside the skill's copy (so a skill cannot collide with or
// shadow sitecustomize.py).
func adaptPython() (string, func(), error) {
	if runtime.GOOS != "windows" {
		return "", func() {}, nil
	}
	dir, err := os.MkdirTemp("", "ringil-py-")
	if err != nil {
		return "", nil, errors.Wrap(err, ErrIO, "cannot prepare the skill copy")
	}
	if err := os.WriteFile(filepath.Join(dir, "sitecustomize.py"), winPython, 0o600); err != nil {
		removeQuietly(dir)
		return "", nil, errors.Wrap(err, ErrIO, "cannot prepare the skill copy")
	}
	return dir, func() { removeQuietly(dir) }, nil
}

// adaptedEnv has Python find what adaptPython put there, merging any
// existing PYTHONPATH key case-insensitively.
func adaptedEnv(env map[string]string, pyDir string) {
	if runtime.GOOS != "windows" || pyDir == "" {
		return
	}
	prependEnvPath(env, "PYTHONPATH", pyDir)
}

// prependEnvPath prepends dir to name in env, collapsing any existing key
// that differs only in case so Windows validateEnv sees a single entry.
func prependEnvPath(env map[string]string, name, dir string) {
	var more string
	for k, v := range env {
		if strings.EqualFold(k, name) {
			if more == "" {
				more = v
			}
			delete(env, k)
		}
	}
	if more != "" {
		env[name] = dir + string(os.PathListSeparator) + more
		return
	}
	env[name] = dir
}

// notRealPath is what Python says at every start in the Windows sandbox,
// which does not tell a program the name of its own folder: nothing is
// wrong, and a model would take it for an error.
var notRealPath = regexp.MustCompile(`(?mi)^Failed to find real location of [^\r\n]*\\python\.exe\r?\n`)

// plainOutput is a script's output without notRealPath, on Windows.
func plainOutput(text string) string {
	if runtime.GOOS != "windows" {
		return text
	}
	return notRealPath.ReplaceAllString(text, "")
}
