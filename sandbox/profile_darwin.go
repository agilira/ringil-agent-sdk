// profile_darwin.go: the Seatbelt profile
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build darwin

package sandbox

import (
	"net"
	"path"
	"strings"
)

// systemRead are what every program needs to read: the system, its
// libraries and frameworks, configuration, the developer tools. Real
// paths: /etc and /var are links into /private.
var systemRead = []string{
	"/usr", "/bin", "/sbin", "/System", "/Library", "/opt", "/dev",
	"/private/etc", "/private/var/db", "/private/var/select",
}

// developerTools matches every Xcode, however named (Xcode_26.6.app,
// Xcode-beta.app): /usr/bin's python3, git and cc are shims that run the
// active one.
const developerTools = `(regex #"^/Applications/Xcode[^/]*\.app(/|$)")`

// machServices are the system services a sandboxed program may talk to:
// logging, user and group lookup, preferences, temporary directories and
// certificate checks (HTTPS through the proxy; TrustEvaluationAgent is
// where Apple's curl asks about an authority /etc/ssl/cert.pem lacks).
var machServices = []string{
	"com.apple.system.logger", "com.apple.system.notification_center", "com.apple.logd", "com.apple.diagnosticd",
	"com.apple.system.opendirectoryd.libinfo", "com.apple.system.opendirectoryd.membership",
	"com.apple.cfprefsd.daemon", "com.apple.cfprefsd.agent", "com.apple.bsd.dirhelper",
	"com.apple.trustd", "com.apple.trustd.agent", "com.apple.TrustEvaluationAgent", "com.apple.SecurityServer", "com.apple.ocspd",
	"com.apple.FSEvents", // xcrun watches the developer directory
}

// quote writes s as a profile string.
func quote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// buildProfile denies everything, then allows what the spec grants. Later
// rules win, so the denials of hidden and read-only paths come last.
func buildProfile(spec Spec, grants []grant, tmp, proxy string) string {
	var b strings.Builder
	b.WriteString("(version 1)\n(deny default)\n")
	b.WriteString("(allow process-exec process-fork)\n(allow signal (target same-sandbox))\n(allow sysctl-read)\n")
	b.WriteString("(allow ipc-posix-shm-read-data ipc-posix-shm-write-data ipc-posix-shm-write-create ipc-posix-shm-read-metadata)\n")
	for _, s := range machServices {
		b.WriteString("(allow mach-lookup (global-name ")
		b.WriteString(quote(s))
		b.WriteString("))\n")
	}
	// Seeing that a path exists (stat) is allowed anywhere: resolving
	// paths needs it. Reading what is in a file or a directory is not.
	b.WriteString("(allow file-read-metadata)\n(allow file-read* (literal \"/\"))\n")
	for _, p := range systemRead {
		b.WriteString("(allow file-read* (subpath ")
		b.WriteString(quote(p))
		b.WriteString("))\n")
	}
	b.WriteString("(allow file-read* " + developerTools + ")\n")
	// xcrun, behind /usr/bin's python3 and git, caches where the active
	// Xcode is in the user's system temporary directory: that file only.
	b.WriteString("(allow file-read* file-write* (regex #\"^/private/var/folders/[^/]+/[^/]+/T/xcrun_db\"))\n")
	b.WriteString("(allow file-read* file-write* (subpath ")
	b.WriteString(quote(tmp))
	b.WriteString("))\n")
	b.WriteString("(allow file-write* (literal \"/dev/null\") (literal \"/dev/zero\") (literal \"/dev/tty\") (regex #\"^/dev/fd/\"))\n")
	b.WriteString("(allow file-ioctl (literal \"/dev/tty\") (regex #\"^/dev/fd/\"))\n")
	for _, g := range grants {
		b.WriteString(grantRules(g))
	}
	b.WriteString(networkRules(spec.Network, proxy))
	for _, g := range grants {
		b.WriteString(denyRules(g))
	}
	return b.String()
}

func grantRules(g grant) string {
	if g.closed {
		// The same operations its parts are allowed after it: a rule on
		// file-read-data alone wins over a later one on file-read* (CI
		// 26/12: a chat's own work was closed to it).
		return "(deny file-read* file-write* (subpath " + quote(g.real) + "))\n(allow file-read-metadata (subpath " + quote(g.real) + "))\n"
	}
	filter := "(literal " + quote(g.real) + ")"
	if g.dir {
		filter = "(subpath " + quote(g.real) + ")"
	}
	rule := "(allow file-read* " + filter + ")\n"
	if g.Writable {
		rule += "(allow file-write* " + filter + ")\n"
	}
	return rule
}

// denyRules keeps a grant's read-only paths unwritable and its hidden
// paths unreadable, and pins the directories above both: a rule follows
// a path, so renaming a parent would carry a path out of it. Hard links
// out of either are refused too: a link elsewhere is the same file.
func denyRules(g grant) string {
	if g.closed {
		return ""
	}
	var b strings.Builder
	pins := map[string]bool{}
	pin := func(rel string) {
		for d := path.Dir(rel); d != "." && !pins[d]; d = path.Dir(d) {
			pins[d] = true
			b.WriteString("(deny file-write-unlink file-write-mode file-write-owner (literal ")
			b.WriteString(quote(path.Join(g.real, d)))
			b.WriteString("))\n")
		}
	}
	for _, rel := range g.ReadOnly {
		p := quote(path.Join(g.real, rel))
		b.WriteString("(deny file-write* file-link (subpath ")
		b.WriteString(p)
		b.WriteString("))\n")
		pin(rel)
	}
	for _, rel := range g.Hide {
		p := quote(path.Join(g.real, rel))
		b.WriteString("(deny file-read-data file-write* file-link (subpath ")
		b.WriteString(p)
		b.WriteString("))\n")
		pin(rel)
	}
	return b.String()
}

// networkRules: none, or only the proxy's loopback port.
func networkRules(n Network, proxy string) string {
	switch n {
	case ProxiedNetwork:
		_, port, _ := net.SplitHostPort(proxy)
		return "(allow network-outbound (remote ip " + quote("localhost:"+port) + "))\n"
	}
	return ""
}
