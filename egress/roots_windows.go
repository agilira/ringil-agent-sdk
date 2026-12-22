// roots_windows.go: the certificate authorities Windows does not have yet
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build windows

package egress

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// rootTimeout bounds the wait for an authority: the tunnel opens anyway.
const rootTimeout = 5 * time.Second

// maxMetHosts bounds the host entries kept in memory (e.g. under a wildcard rule).
const maxMetHosts = 1024

// maxFetchRoots bounds concurrent background Windows root-certificate downloads.
const maxFetchRoots = 8

var rootFetchSlots = make(chan struct{}, maxFetchRoots)

// roots are the hosts met, each with its *meeting.
type roots struct {
	met   sync.Map
	count atomic.Int64
}

// meeting is one look at a host's certificate; stopped, read once it is
// over, says its run ended first.
type meeting struct {
	over    chan struct{}
	stopped bool
}

// full reports whether there is no room for key, a host not met yet.
func (r *roots) full(key string) bool {
	_, met := r.met.Load(key)
	return !met && r.count.Load() >= maxMetHosts
}

// learn makes Windows know the authority behind host's certificate.
// Windows comes with few of them, and downloads another when a program
// first meets it: a sandboxed one cannot, and would find the site not
// trusted. So ringil meets it first, once for each host. Whether to trust
// the certificate stays Windows' decision, and the program's.
func (r *roots) learn(ctx context.Context, p *Proxy, host string, addrs []netip.Addr, port int) {
	if port != 443 {
		return
	}
	key := normal(host)
	for {
		if r.full(key) {
			return
		}
		mine := &meeting{over: make(chan struct{})}
		first, waiting := r.met.LoadOrStore(key, mine)
		if !waiting {
			r.count.Add(1)
			defer close(mine.over)
			if !p.meet(ctx, host, addrs, port) {
				mine.stopped = ctx.Err() != nil
				r.met.Delete(key) // the next connection tries again
				r.count.Add(-1)
			}
			return
		}
		other := first.(*meeting)
		select {
		case <-other.over:
		case <-ctx.Done():
			return
		}
		if !other.stopped {
			return
		} // that run was stopped, this one was not: it looks itself
	}
}

// meet has Windows look at host's certificate; false when it could not:
// offline, no handshake, or stopped meanwhile. A download longer than the
// bound goes on by itself, and counts.
func (p *Proxy) meet(ctx context.Context, host string, addrs []netip.Addr, port int) bool {
	bounded, cancel := context.WithTimeout(ctx, rootTimeout)
	defer cancel()
	conn, _, _ := p.dial(bounded, host, addrs, port)
	if conn == nil {
		return false
	}
	defer func() { _ = conn.Close() }() // #nosec G104 -- nothing was sent on it
	// #nosec G402 -- nothing is sent nor believed: the certificate alone is wanted, and Go's own check would fetch what it names (fetchRoot)
	client := tls.Client(conn, &tls.Config{ServerName: normal(host), InsecureSkipVerify: true, MinVersion: tls.VersionTLS12})
	if client.HandshakeContext(bounded) != nil {
		return false
	}
	select {
	case rootFetchSlots <- struct{}{}:
	default:
		return false // no room now: the next connection looks
	}
	looked := make(chan struct{})
	go func() {
		defer func() { <-rootFetchSlots }()
		defer close(looked)
		fetchRoot(client.ConnectionState().PeerCertificates)
	}()
	select { // Windows' download cannot be stopped, only left
	case <-looked:
	case <-bounded.Done():
	}
	return ctx.Err() == nil
}

// chainDisableAIA is CERT_CHAIN_DISABLE_AIA: the addresses a certificate
// gives for its issuer are not visited. The site chooses them, and could
// send ringil, outside the sandbox, to the user's own network (audit
// 22/12). An authority is Windows' own download, from Microsoft.
const chainDisableAIA = 0x00002000

// fetchRoot has Windows build the chain of certs, the first the site's
// own: it downloads the authority at its end when it is one it trusts and
// does not have. Nothing is asked about revocation.
func fetchRoot(certs []*x509.Certificate) {
	store, err := windows.CertOpenStore(windows.CERT_STORE_PROV_MEMORY, 0, 0, windows.CERT_STORE_DEFER_CLOSE_UNTIL_LAST_FREE_FLAG, 0)
	if err != nil {
		return
	}
	defer func() { _ = windows.CertCloseStore(store, 0) }()
	var leaf *windows.CertContext
	for _, c := range certs {
		if len(c.Raw) == 0 {
			continue
		}
		cert, err := windows.CertCreateCertificateContext(windows.X509_ASN_ENCODING|windows.PKCS_7_ASN_ENCODING, &c.Raw[0], uint32(len(c.Raw))) // #nosec G115 -- a handshake's certificate
		if err != nil {
			return
		}
		defer func() { _ = windows.CertFreeCertificateContext(cert) }()
		if leaf == nil {
			leaf = cert
		}
		if windows.CertAddCertificateContextToStore(store, cert, windows.CERT_STORE_ADD_ALWAYS, nil) != nil {
			return
		}
	}
	if leaf == nil {
		return
	}
	para := windows.CertChainPara{}
	para.Size = uint32(unsafe.Sizeof(para))
	var chain *windows.CertChainContext
	if windows.CertGetCertificateChain(0, leaf, nil, store, &para, chainDisableAIA, 0, &chain) == nil {
		windows.CertFreeCertificateChain(chain)
	}
}
