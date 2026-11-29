// documents_other.go: no known folder outside Windows
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build !windows

package dirs

// knownDocuments: only Windows keeps a known folder; elsewhere "".
func knownDocuments() string { return "" }
