// held_windows.go: a file another program holds for a moment
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package atomicfile

import (
	"errors"
	"syscall"
	"time"
)

// heldWait is how long a file held by another program is waited for: an
// antivirus or an indexer looks at a new file for some milliseconds.
const heldWait = 2 * time.Second

// What Windows answers for a file another has open: ERROR_ACCESS_DENIED
// (a rename over it) and ERROR_SHARING_VIOLATION.
const (
	accessDenied     = syscall.Errno(5)
	sharingViolation = syscall.Errno(32)
)

// Retry does what do does, again for a while when another program has
// the file open (CI 24/12: a rename refused, with no fault of ours).
func Retry(do func() error) error {
	pause := time.Millisecond
	for until := time.Now().Add(heldWait); ; pause = min(2*pause, 100*time.Millisecond) {
		err := do()
		if !errors.Is(err, accessDenied) && !errors.Is(err, sharingViolation) || time.Now().After(until) {
			return err
		}
		time.Sleep(pause)
	}
}
