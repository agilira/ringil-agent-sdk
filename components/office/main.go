// Command office writes the manifest of the library that shows Word, Excel
// and PowerPoint files, from the release of our fork (decision 29):
//
//	go run ./components/office 0.92.0-1 > cmd/ringil/component-office.json
//
// One archive for every system: pages load it, nothing runs it. It is
// fetched here once, for its digest and its tree's.
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/agilira/ringil-agent-sdk/component"
)

const releases = "https://github.com/agilira/office-open-xml-viewer/releases/download/"

// library is the file the library is known by.
const library = "docx.mjs"

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: office VERSION")
		os.Exit(2)
	}
	version := os.Args[1]
	f, err := fileOf(releases + "ringil-" + version + "/office-" + version + ".tar.gz")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	out := json.NewEncoder(os.Stdout)
	out.SetIndent("", "  ")
	if err := out.Encode(component.Component{Name: "office", Version: version, Files: map[string]component.File{component.Any: f}}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// fileOf fetches the archive at url, for its digest, size and tree.
func fileOf(url string) (component.File, error) {
	client := &http.Client{Timeout: 10 * time.Minute}
	resp, err := client.Get(url) // #nosec G704 -- our own release, its version said by who runs this
	if err != nil {
		return component.File{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return component.File{}, fmt.Errorf("%s: %s", url, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return component.File{}, err
	}
	tree, err := component.TreeOf(bytes.NewReader(body))
	if err != nil {
		return component.File{}, err
	}
	if err := holds(body, library); err != nil {
		return component.File{}, err
	}
	sum := sha256.Sum256(body)
	return component.File{URL: url, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(body)), Main: library, Tree: tree}, nil
}

// holds says whether the archive has the file name.
func holds(archive []byte, name string) error {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return err
	}
	for r := tar.NewReader(gz); ; {
		h, err := r.Next()
		if err != nil {
			return fmt.Errorf("the archive has no file %s: %w", name, err)
		}
		if h.Name == name && h.Typeflag == tar.TypeReg {
			return nil
		}
	}
}
