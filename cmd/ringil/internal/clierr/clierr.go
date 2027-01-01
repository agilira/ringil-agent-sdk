// clierr.go: the error code of the command line, and errors said again
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package clierr holds the code of ringil's own errors that its other
// packages answer with too.
package clierr

import "github.com/agilira/go-errors"

// Usage marks a mistake in how the command was invoked.
const Usage errors.ErrorCode = "USAGE"

// Said is what err says without its code, to be said in an error that has
// one: the person read "[USAGE]: order: [USAGE]: ..." (1/1).
func Said(err error) string {
	if e, ok := err.(*errors.Error); ok { //nolint:errorlint // err itself: one around it has words of its own
		return e.Message
	}
	return err.Error()
}
