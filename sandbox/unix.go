// unix.go: what the Linux and macOS backends share
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build linux || darwin

package sandbox

import (
	"os"
	"strings"
)

// fixedEnv is the environment the sandbox sets itself.
func fixedEnv(spec Spec, tmp, proxy string) map[string]string {
	env := map[string]string{"PATH": "/usr/bin:/bin", "HOME": tmp, "TMPDIR": tmp, "LANG": "C.UTF-8"}
	if len(spec.Path) > 0 {
		env["PATH"] = strings.Join(spec.Path, ":")
	}
	switch {
	case spec.Home != "":
		env["HOME"] = spec.Home
	case spec.HomeShown != "":
		// The home, granted as it is: ~ finds its files; what tools cache
		// goes to the temporary directory, as the home may be read-only.
		env["HOME"], env["XDG_CACHE_HOME"] = spec.HomeShown, tmp+"/.cache"
	}
	if spec.Network == ProxiedNetwork {
		for _, k := range proxyEnv {
			env[k] = "http://" + proxy
		}
		env["NO_PROXY"], env["no_proxy"] = "", ""
		env["NODE_USE_ENV_PROXY"] = "1" // Node reads the proxy variables only when told to
	}
	return env
}

func executable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}
