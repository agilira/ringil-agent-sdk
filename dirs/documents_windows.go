// documents_windows.go: Windows' own Documents folder
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package dirs

import "golang.org/x/sys/windows"

// knownDocuments is the Documents known folder, wherever the user or
// OneDrive moved it; "" when Windows does not say.
func knownDocuments() string {
	p, err := windows.KnownFolderPath(windows.FOLDERID_Documents, 0)
	if err != nil {
		return ""
	}
	return p
}
