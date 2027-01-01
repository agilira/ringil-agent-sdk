// Command python writes the manifest of the Python ringil fetches, from the
// archives build.sh made, as the release of this repository serves them:
//
//	go run ./components/python 3.14.11-1 DIST > cmd/ringil/component-python.json
//
// The version is Python's, and after it which making of its libraries.
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/agilira/ringil-agent-sdk/component"
)

const releases = "https://github.com/agilira/ringil-agent-sdk/releases/download/"

func main() {
	if len(os.Args) != 3 || strings.Count(os.Args[1], ".") != 2 || !strings.Contains(os.Args[1], "-") {
		fmt.Fprintln(os.Stderr, "usage: python VERSION-MAKING DIST")
		os.Exit(2)
	}
	c, err := manifestOf(os.Args[1], os.Args[2])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	out := json.NewEncoder(os.Stdout)
	out.SetIndent("", "  ")
	if err := out.Encode(c); err != nil {
		os.Exit(1)
	}
}

func manifestOf(version, dist string) (component.Component, error) {
	c := component.Component{Name: "python", Version: version, Files: map[string]component.File{}}
	for _, system := range []string{"linux/amd64", "linux/arm64", "windows/amd64", "darwin/amd64", "darwin/arm64"} {
		name := "python-" + version + "-" + strings.ReplaceAll(system, "/", "-") + ".tar.gz"
		body, err := os.ReadFile(filepath.Join(dist, name)) // #nosec G304 G703 -- the maker's own argument, on its own machine
		if err != nil {
			return c, err
		}
		tree, err := component.TreeOf(bytes.NewReader(body))
		if err != nil {
			return c, fmt.Errorf("%s: %w", name, err)
		}
		sum := sha256.Sum256(body)
		// the program itself: python3 is a link to it
		exe := "python/bin/python" + version[:strings.LastIndex(version, ".")]
		if system == "windows/amd64" {
			exe = "python/python.exe"
		}
		c.Files[system] = component.File{URL: releases + "python-" + version + "/" + name, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(body)), Exe: exe, Tree: tree}
	}
	return c, nil
}
