// public.go: connections to the public internet alone
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package safehttp

import (
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"

	"github.com/agilira/go-errors"
)

// ErrNotPublic: the address is of this machine or its network.
const ErrNotPublic errors.ErrorCode = "HTTP_NOT_PUBLIC"

// nonPublic are ranges no public service uses: the host, the local
// network, carrier NAT, cloud metadata, benchmarks, documentation,
// reserved space, and IPv6 translations that can embed any of them.
var nonPublic = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2001::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("100::/64"),
}

// Public reports whether a is an address on the public internet.
func Public(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsGlobalUnicast() || a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() {
		return false
	}
	for _, p := range nonPublic {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

// publicTransport is shared by every PublicClient so callers reuse
// connections instead of leaking transports and idle goroutines.
var publicTransport = byProxy{direct: &http.Transport{
	DialContext:         (&net.Dialer{Timeout: 15 * time.Second, Control: publicOnly}).DialContext,
	TLSHandshakeTimeout: 15 * time.Second,
	ForceAttemptHTTP2:   true,
	IdleConnTimeout:     time.Minute,
}}

// PublicClient is a client for addresses someone else gives (a file at a
// service's storage): it connects to the public internet alone, whatever
// the name resolves to, a few redirects included, over HTTPS without
// credentials. Behind a proxy of the environment's the proxy connects, and
// decides.
func PublicClient() *http.Client {
	return &http.Client{
		Transport:     publicTransport,
		CheckRedirect: httpsOnly,
	}
}

// maxRedirects is how many times a PublicClient is sent on.
const maxRedirects = 5

// httpsOnly follows a redirect to HTTPS without credentials, up to
// maxRedirects; another is the answer itself.
func httpsOnly(next *http.Request, via []*http.Request) error {
	if next.URL.Scheme != "https" || next.URL.User != nil || len(via) >= maxRedirects {
		return http.ErrUseLastResponse
	}
	return nil
}

// publicOnly refuses a connection about to be made to address, resolved,
// when it is not public.
func publicOnly(_, address string, _ syscall.RawConn) error {
	at, err := netip.ParseAddrPort(address)
	if err != nil || !Public(at.Addr()) {
		return errors.New(ErrNotPublic, "not an address of the public internet")
	}
	return nil
}

// byProxy sends a request through the environment's proxy when it has one
// for it, else directly.
type byProxy struct{ direct http.RoundTripper }

func (b byProxy) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL == nil || req.URL.Scheme != "https" || req.URL.User != nil {
		return nil, errors.New(ErrURL, "public client requires an https URL without credentials")
	}
	via, err := http.ProxyFromEnvironment(req)
	if err != nil {
		return nil, err
	}
	if via != nil {
		return http.DefaultTransport.RoundTrip(req)
	}
	return b.direct.RoundTrip(req)
}
