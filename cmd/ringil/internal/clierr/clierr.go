// clierr.go: the error code of the command line
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package clierr holds the code of ringil's own errors that its other
// packages answer with too.
package clierr

import "github.com/agilira/go-errors"

// Usage marks a mistake in how the command was invoked.
const Usage errors.ErrorCode = "USAGE"
