// Command python writes the manifest of the Python ringil fetches:
//
//	go run ./components/python 3.14.11 20261215 > cmd/ringil/component-python.json
//
// The builds are python-build-standalone's (Astral, the ones uv installs):
// whole, movable, one archive per system. Each is fetched here once, for
// its digest and its tree's; ringil takes nothing else afterwards.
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
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/agilira/ringil-agent-sdk/component"
)

const releases = "https://github.com/astral-sh/python-build-standalone/releases/download/"

// systems are the builds' names of ringil's.
var systems = map[string]string{
	"linux/amd64":   "x86_64-unknown-linux-gnu",
	"linux/arm64":   "aarch64-unknown-linux-gnu",
	"windows/amd64": "x86_64-pc-windows-msvc",
	"darwin/amd64":  "x86_64-apple-darwin",
	"darwin/arm64":  "aarch64-apple-darwin",
}

func main() {
	if len(os.Args) != 3 || strings.Count(os.Args[1], ".") != 2 {
		fmt.Fprintln(os.Stderr, "usage: python VERSION RELEASE")
		os.Exit(2)
	}
	c := component.Component{Name: "python", Version: os.Args[1], Files: map[string]component.File{}}
	for system, build := range systems {
		f, err := fileOf(releases + os.Args[2] + "/cpython-" + c.Version + "%2B" + os.Args[2] + "-" + build + "-install_only_stripped.tar.gz")
		if err != nil {
			fmt.Fprintln(os.Stderr, system+":", err)
			os.Exit(1)
		}
		// the program itself: python3 is a link to it
		f.Exe = "python/bin/python" + c.Version[:strings.LastIndex(c.Version, ".")]
		if system == "windows/amd64" {
			f.Exe = "python/python.exe"
		}
		c.Files[system] = f
	}
	out := json.NewEncoder(os.Stdout)
	out.SetIndent("", "  ")
	if err := out.Encode(c); err != nil {
		os.Exit(1)
	}
}

// fileOf fetches url and says what it is.
func fileOf(url string) (component.File, error) {
	client := http.Client{Timeout: 10 * time.Minute}
	resp, err := client.Get(url) // #nosec G704 -- the maker's own argument, on its own machine
	if err != nil {
		return component.File{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return component.File{}, fmt.Errorf("%s: %s", url, resp.Status)
	}
	const maxBody = 512 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return component.File{}, err
	}
	if len(body) > maxBody {
		return component.File{}, fmt.Errorf("%s: larger than %d bytes", url, maxBody)
	}
	tree, err := component.TreeOf(bytes.NewReader(body))
	sum := sha256.Sum256(body)
	return component.File{URL: url, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(body)), Tree: tree}, err
}
