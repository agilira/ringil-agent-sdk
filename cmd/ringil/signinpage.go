// signinpage.go: the sign-in link handed to the browser through a page
// only its owner reads
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"os"
	"runtime"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/signin"
)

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
	page, err := signin.Write(link, dir)
	if err != nil {
		own, oerr := c.stateDir() // ringil's own, private
		if oerr != nil || own == dir {
			return err
		}
		if page, err = signin.Write(link, own); err != nil {
			return err
		}
	}
	if err := c.openURL(page); err != nil {
		_ = os.Remove(page)
		return err
	}
	return nil
}

// forgetSignInPage removes the page of code where ringil may have put it
// (serve's working directory, ringil's own): its code is spent. A link of
// that name is removed, never followed; another code's page stays.
func (c *cli) forgetSignInPage(code string) {
	var dirs []string
	if d, err := c.cwd(); err == nil {
		dirs = append(dirs, d)
	}
	if d, err := c.stateDir(); err == nil {
		dirs = append(dirs, d)
	}
	for _, d := range dirs {
		signin.Forget(d, code)
	}
}
