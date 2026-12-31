// pathgate.go: paths that come from outside, through one gate
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"path/filepath"

	"github.com/agilira/argus"
	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/pathsec"
)

// absReal is path made absolute with the links of the part that exists
// followed, the rest as written: a path not made yet below a link
// (macOS's /var, a Windows short name) is compared where it would be.
func absReal(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	return pathsec.Real(abs)
}

// gatePath checks a path that came from outside (ringil.yaml, a flag,
// the app, the model) as written and where its links lead: no NUL nor
// control character, no device or kernel file, and on Windows no device
// name, stream or share (pathsec); then where it leads is no system or
// credentials folder (argus). what names it in the error; "" is left to
// the caller.
func gatePath(what, raw string) error {
	if raw == "" {
		return nil
	}
	real := absReal(raw)
	if pathsec.Validate(raw) != nil || pathsec.Validate(real) != nil {
		return errors.New(clierr.Usage, what+" is not a path ringil uses: "+raw)
	}
	// then argus on where it leads, clean and absolute (no .. left to
	// mislead it): the places no agent's path should reach, ~/.ssh,
	// /etc/shadow, System32, Program Files
	if argus.ValidateSecurePath(real) != nil {
		return errors.New(clierr.Usage, what+" reaches a system or credentials folder: "+raw)
	}
	return nil
}
