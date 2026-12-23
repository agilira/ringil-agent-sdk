// public_test.go: tests of the client that reaches the public internet alone
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package safehttp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agilira/go-errors"
)

// Nothing on this machine is reached, by its address or by a name that
// resolves to it: checked as the connection is made. Non-HTTPS or
// credentialed URLs are refused before connecting.
func TestPublicClient(t *testing.T) {
	reached := false
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	defer srv.Close()
	c1, c2 := PublicClient(), PublicClient()
	if c1.Transport != c2.Transport {
		t.Fatal("PublicClient did not share its Transport")
	}
	for _, u := range []string{srv.URL, strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)} {
		resp, err := c1.Get(u)
		if err == nil {
			_ = resp.Body.Close()
		}
		if !errors.HasCode(err, ErrNotPublic) {
			t.Errorf("%s: %v", u, err)
		}
	}
	for _, u := range []string{"http://example.com/", "https://user:pass@example.com/"} {
		resp, err := c1.Get(u)
		if err == nil {
			_ = resp.Body.Close()
		}
		if !errors.HasCode(err, ErrURL) {
			t.Errorf("%s: %v", u, err)
		}
	}
	if reached {
		t.Error("the server was reached")
	}
}

func TestPublicOnly(t *testing.T) {
	for address, ok := range map[string]bool{
		"1.1.1.1:443": true, "[2606:4700::1111]:443": true,
		"10.0.0.1:443": false, "192.168.1.1:443": false, "169.254.169.254:80": false, "127.0.0.1:443": false,
		"[::1]:443": false, "[::ffff:10.0.0.1]:443": false, "100.64.0.1:443": false, "nonsense": false,
	} {
		if err := publicOnly("tcp", address, nil); (err == nil) != ok {
			t.Errorf("%s: %v", address, err)
		}
	}
}

// A redirect is followed to HTTPS alone, and not for ever.
func TestPublicRedirects(t *testing.T) {
	for _, c := range []struct {
		to  string
		via int
		ok  bool
	}{
		{"https://example.com/a", 1, true},
		{"https://example.com/a", maxRedirects, false},
		{"http://example.com/a", 1, false},
		{"https://user:pass@example.com/a", 1, false},
	} {
		next, err := http.NewRequest(http.MethodGet, c.to, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := httpsOnly(next, make([]*http.Request, c.via)); (err == nil) != c.ok {
			t.Errorf("%s after %d: %v", c.to, c.via, err)
		}
	}
}
