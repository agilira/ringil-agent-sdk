// roots_windows_test.go: a host's certificate is met before the tunnel
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build windows

package egress

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type publicName struct{}

func (publicName) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	return []netip.Addr{netip.MustParseAddr("93.184.215.14")}, nil
}

func TestCertificateMetOnceBeforeTheTunnel(t *testing.T) {
	var mu sync.Mutex
	var greeted []string
	offline := true
	srv := httptest.NewUnstartedServer(http.NotFoundHandler())
	srv.TLS = &tls.Config{GetConfigForClient: func(h *tls.ClientHelloInfo) (*tls.Config, error) {
		mu.Lock()
		defer mu.Unlock()
		greeted = append(greeted, h.ServerName)
		return nil, nil
	}}
	srv.StartTLS()
	defer srv.Close()
	p, err := New(Config{Allow: []string{"ok.test"}, Ports: []int{443, 444}, Resolver: publicName{}, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		if offline {
			return nil, net.ErrClosed
		}
		return new(net.Dialer).DialContext(ctx, network, srv.Listener.Addr().String())
	}})
	if err != nil {
		t.Fatal(err)
	}
	sock, stop, err := p.Listen(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if up, _, _ := p.open(context.Background(), "ok.test", 443); up != nil {
		t.Fatal("connected offline")
	}
	offline = false
	for _, to := range []string{"ok.test:444", "OK.test:443", "ok.test:443", "no.test:443"} {
		if got := connect(t, sock, to); (got == http.StatusOK) != (to != "no.test:443") {
			t.Fatalf("%s: %d", to, got)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if !slices.Equal(greeted, []string{"ok.test"}) {
		t.Fatalf("met %q", greeted)
	}
}

// connect is the proxy's answer to a CONNECT.
func connect(t *testing.T, sock, to string) int {
	t.Helper()
	c, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	_, _ = fmt.Fprintf(c, "CONNECT %s HTTP/1.1\r\nHost: %[1]s\r\n\r\n", to)
	res, err := http.ReadResponse(bufio.NewReader(c), nil)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode
}

// Audit 22/12: Go's own check had Windows visit the address the site's
// certificate gives for its issuer, one of the user's network included,
// for longer than the bound.
func TestTheCertificatesAddressesAreNotVisited(t *testing.T) {
	var visits atomic.Int64
	local := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { visits.Add(1) }))
	defer local.Close()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	issuer := &x509.Certificate{SerialNumber: big.NewInt(now.UnixNano()), Subject: pkix.Name{CommonName: "issuer " + now.String()}, NotAfter: now.Add(time.Hour), IsCA: true, BasicConstraintsValid: true}
	site := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{"ok.test"}, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour),
		IssuingCertificateURL: []string{local.URL + "/issuer" + now.Format("150405.000")}, CRLDistributionPoints: []string{local.URL + "/crl"}, OCSPServer: []string{local.URL + "/ocsp"}}
	der, err := x509.CreateCertificate(rand.Reader, site, issuer, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(http.NotFoundHandler())
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	srv.StartTLS()
	defer srv.Close()
	p, sock := toServer(t, srv.Listener.Addr().String())
	if got := connect(t, sock, "ok.test:443"); got != http.StatusOK {
		t.Fatal(got)
	}
	if _, met := p.roots.met.Load("ok.test"); !met || visits.Load() != 0 {
		t.Fatalf("met %v, %d visits", met, visits.Load())
	}
}

// A site that never answers the handshake holds neither the end of the run
// nor another run's connection.
func TestAMuteSiteDoesNotHoldTheEnd(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	p, _ := toServer(t, l.Addr().String())
	first, stopFirst := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); p.open(first, "ok.test", 443) }()
	for range 500 {
		if _, there := p.roots.met.Load("ok.test"); there {
			break
		}
		time.Sleep(time.Millisecond)
	}
	second, stopSecond := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer stopSecond()
	start := time.Now()
	p.open(second, "ok.test", 443)
	stopFirst()
	<-done
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("held %v", took)
	}
	if _, there := p.roots.met.Load("ok.test"); there {
		t.Fatal("a meeting stopped counts as made")
	}
}

// Audit 22/12: a handshake that failed counted as a meeting, and a run
// waiting for another's went on without one when that was stopped.
func TestAMeetingNotMadeIsMadeByTheNext(t *testing.T) {
	var greeted, dials atomic.Int64
	srv := httptest.NewUnstartedServer(http.NotFoundHandler())
	srv.TLS = &tls.Config{GetConfigForClient: func(*tls.ClientHelloInfo) (*tls.Config, error) {
		greeted.Add(1)
		return nil, nil
	}}
	srv.StartTLS()
	defer srv.Close()
	// proxy's first connection is answered by nobody: closed, or left open.
	proxy := func(closed bool) *Proxy {
		dials.Store(0)
		greeted.Store(0)
		p, err := New(Config{Allow: []string{"ok.test"}, Resolver: publicName{}, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			if dials.Add(1) > 1 {
				return new(net.Dialer).DialContext(ctx, network, srv.Listener.Addr().String())
			}
			near, far := net.Pipe()
			if closed {
				_ = far.Close()
			}
			return near, nil
		}})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	open := func(ctx context.Context, p *Proxy) {
		if up, _, _ := p.open(ctx, "ok.test", 443); up != nil {
			_ = up.Close()
		}
	}

	p := proxy(true)
	open(context.Background(), p)
	open(context.Background(), p)
	if n := greeted.Load(); n != 1 {
		t.Errorf("after a failed handshake: met %d times", n)
	}

	p = proxy(false)
	first, stopFirst := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	wg.Go(func() { open(first, p) })
	for dials.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	wg.Go(func() { open(context.Background(), p) })
	time.Sleep(100 * time.Millisecond) // the second waits by now
	stopFirst()
	wg.Wait()
	if n := greeted.Load(); n != 1 {
		t.Errorf("after a stopped meeting: met %d times", n)
	}
}

// toServer is a proxy whose ok.test is the server at addr.
func toServer(t *testing.T, addr string) (*Proxy, string) {
	t.Helper()
	p, err := New(Config{Allow: []string{"ok.test"}, Resolver: publicName{}, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, network, addr)
	}})
	if err != nil {
		t.Fatal(err)
	}
	sock, stop, err := p.Listen(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	return p, sock
}
