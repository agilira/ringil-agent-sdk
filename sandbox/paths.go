// paths.go: resolving and comparing host paths
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package sandbox

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/agilira/go-errors"
)

// resolve returns p with every existing component's symlinks resolved and
// the missing tail appended.
func resolve(p string) (string, error) {
	if !filepath.IsAbs(p) {
		return "", errors.New(ErrConfig, "protected paths must be absolute: "+p)
	}
	p = filepath.Clean(p)
	var tail []string
	for {
		if real, err := filepath.EvalSymlinks(p); err == nil {
			return filepath.Join(append([]string{real}, tail...)...), nil
		}
		parent := filepath.Dir(p)
		if parent == p {
			return p, nil
		}
		tail = append([]string{filepath.Base(p)}, tail...)
		p = parent
	}
}

// masked: the protected path prot, inside the mount m whose source is
// really at mountReal, is one of its hidden paths or lies under one, so the
// program never sees it. In a writable mount (and on Windows, where a
// missing path cannot be cut and would inherit access if created later)
// it must also exist now.
func masked(m Mount, mountReal, prot string) bool {
	rel, err := filepath.Rel(pathKey(filepath.Clean(mountReal)), pathKey(filepath.Clean(prot)))
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return false
	}
	if _, err := os.Lstat(prot); (m.Writable || runtime.GOOS == "windows") && err != nil {
		return false
	}
	return hiddenBy(pathKey(filepath.ToSlash(rel)), m.Hide)
}

// hiddenBy says whether rel is one of hide or lies under one.
func hiddenBy(rel string, hide []string) bool {
	for _, h := range hide {
		if h = pathKey(h); rel == h || strings.HasPrefix(rel, h+"/") {
			return true
		}
	}
	return false
}

// within says whether child is parent or lies inside it.
func within(child, parent string) bool {
	rel, err := filepath.Rel(pathKey(filepath.Clean(parent)), pathKey(filepath.Clean(child)))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
