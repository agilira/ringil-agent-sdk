// other.go: a system without a trash
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build !unix && !(windows && (amd64 || arm64))

package trash

import stderrors "errors"

func move(string) error { return noTrash(stderrors.New("this system has no trash")) }
