// live_windows_test.go: the sandboxed network of Windows against the real
// internet
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build live

package bash

import (
	"context"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/egress"
)

// TestLiveNetworkWindows: PowerShell and curl reach an allowed domain over
// HTTPS, one whose certificates have no OCSP (letsencrypt.org) included,
// and no other.
func TestLiveNetworkWindows(t *testing.T) {
	tl := newBash(t, Config{Dir: work(t, map[string]string{"a.txt": "a"}), Sandbox: windowsBox(t), Read: []string{}, Proxy: proxyOf(t, egress.Config{
		Allow: []string{"example.com", "letsencrypt.org"},
		Ask:   func(_ context.Context, host string) (bool, error) { return host == "localhost", nil },
	})})
	for command, want := range map[string]string{
		"(iwr https://example.com/).StatusCode":                                            "200\n",
		"(iwr https://letsencrypt.org/).StatusCode":                                        "200\n",
		"(New-Object Net.WebClient).DownloadString('https://example.com/').Length -gt 100": "True\n",
		"curl.exe -sS -o a.html -w '%{http_code}' https://example.com/":                    "200",
		"curl.exe -sS -o b.html -w '%{http_code}' https://letsencrypt.org/":                "200",
		"curl.exe -sS https://www.iana.org/":                                               "[Sandbox: the network refused: the user did not allow the domain www.iana.org",
		"iwr https://www.iana.org/":                                                        "[Sandbox: the network refused: the user did not allow the domain www.iana.org",
		"curl.exe -sS http://localhost:5985/":                                              "port 5985 is not allowed",
		"iwr http://localhost/":                                                            "Exit status 1.", // .NET never sends localhost to a proxy, and nothing else answers
	} {
		out, err := call(t, tl, map[string]any{"command": command})
		if err != nil || !strings.Contains(out, want) {
			t.Errorf("%s: %v\n%s", command, err, out)
		}
		t.Logf("%s => %.300s", command, out)
	}
}
