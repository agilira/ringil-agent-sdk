// signinpage.go: the sign-in link handed to the browser through a page
// only its owner reads
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"html"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/agilira/go-errors"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/internal/lockfile"
)

// The page's name, one per code: .ringil-signin-<sha256 of the code, 16
// hex>.html. Hidden; a snap browser reads it in a folder of home that is
// not itself hidden (Documents/Ringil), not in ~/.config.
const (
	signInPrefix  = ".ringil-signin-"
	signInSuffix  = ".html"
	signInPageTTL = 15 * time.Minute
)

// signInPage is the page's name for code.
func signInPage(code string) string {
	h := sha256.Sum256([]byte(code))
	return signInPrefix + hex.EncodeToString(h[:8]) + signInSuffix
}

// isSignInPage: name is a sign-in page's.
func isSignInPage(name string) bool {
	mid, ok := strings.CutPrefix(name, signInPrefix)
	mid, ok2 := strings.CutSuffix(mid, signInSuffix)
	_, err := hex.DecodeString(mid)
	return ok && ok2 && len(mid) == 16 && err == nil
}

// codeOf is a sign-in link's code.
func codeOf(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	return u.Query().Get("code")
}

// openSignIn opens link (a sign-in link, once, 10 minutes) in the browser
// through a page in dir that only its owner reads (0600, in a folder only
// its owner writes): on a command line its code would be read by every
// person on the machine (ps), who could sign in first. The page sends the
// browser on to link, and serve removes it once the code is spent
// (forget). On Windows the command line is the safer way: a person reads
// another's only as an administrator, while a file's access is its
// folder's.
func (c *cli) openSignIn(link, dir string) error {
	if runtime.GOOS == "windows" {
		return c.openURL(link)
	}
	page, err := writeSignInPage(link, dir)
	if err != nil {
		own, oerr := c.stateDir() // ringil's own, private
		if oerr != nil || own == dir {
			return err
		}
		if page, err = writeSignInPage(link, own); err != nil {
			return err
		}
	}
	if err := c.openURL(page); err != nil {
		_ = os.Remove(page)
		return err
	}
	return nil
}

// privateDir: dir is a folder that only its owner writes (lockfile's rule).
func privateDir(dir string) bool {
	info, err := os.Lstat(dir)
	return err == nil && info.IsDir() && lockfile.CheckPrivate(info) == nil
}

// writeSignInPage writes the page in dir, a folder only its owner writes,
// a new file (one of the name, a link too, is removed, never followed),
// readable by its owner alone as it came out (on a drive whose mount sets
// the modes, 0600 may not hold: then no page), and says where.
func writeSignInPage(link, dir string) (string, error) {
	code := codeOf(link)
	if code == "" {
		return "", errors.New(clierr.Usage, "no code in the sign-in link")
	}
	if !privateDir(dir) {
		return "", errors.New(clierr.Usage, dir+" is not private: no sign-in page there")
	}
	name := signInPage(code)
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", errors.Wrap(err, clierr.Usage, "cannot open "+dir)
	}
	defer closeQuietly(root)
	sweepSignInPages(root, dir)
	f, err := createPrivate(root, name)
	if err != nil {
		return "", errors.Wrap(err, clierr.Usage, "no sign-in page in "+dir)
	}
	l := html.EscapeString(link)
	_, err = f.WriteString(`<!doctype html><meta charset="utf-8"><meta name="referrer" content="no-referrer"><meta http-equiv="refresh" content="0;url=` + l + `"><title>Ringil</title><a href="` + l + `">Ringil</a>`)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", errors.Wrap(err, clierr.Usage, "cannot write the sign-in page in "+dir)
	}
	return filepath.Join(dir, name), nil
}

// createPrivate makes name in root anew (one there, a link too, removed),
// its owner's alone as it came out, or nothing.
func createPrivate(root *os.Root, name string) (*os.File, error) {
	_ = root.Remove(name)
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, err
	}
	if info, serr := f.Stat(); serr != nil || runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		closeQuietly(f)
		_ = root.Remove(name)
		return nil, errors.New(clierr.Usage, "the folder does not keep a file private")
	}
	return f, nil
}

// sweepSignInPages removes expired sign-in pages in dir.
func sweepSignInPages(root *os.Root, dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-signInPageTTL)
	for _, e := range entries {
		if !isSignInPage(e.Name()) {
			continue
		}
		if info, err := e.Info(); err == nil && info.ModTime().Before(cutoff) {
			_ = root.Remove(e.Name())
		}
	}
}

// forgetSignInPage removes the page of code where ringil may have put it
// (serve's working directory, ringil's own): its code is spent. A link of
// that name is removed, never followed; another code's page stays.
func (c *cli) forgetSignInPage(code string) {
	name := signInPage(code)
	var dirs []string
	if d, err := c.cwd(); err == nil {
		dirs = append(dirs, d)
	}
	if d, err := c.stateDir(); err == nil {
		dirs = append(dirs, d)
	}
	for _, d := range dirs {
		if root, err := os.OpenRoot(d); err == nil {
			_ = root.Remove(name)
			closeQuietly(root)
		}
	}
}
