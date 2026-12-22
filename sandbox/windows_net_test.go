// windows_net_test.go: the proxied network of the Windows sandbox, for real
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build windows

package sandbox

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/agilira/ringil-agent-sdk/egress"
)

func init() {
	helpers["get"] = func(urls string) int {
		client := http.Client{Timeout: 10 * time.Second}
		for _, u := range strings.Split(urls, " ") {
			res, err := client.Get(u)
			if err != nil {
				fmt.Println("failed", err)
				continue
			}
			body, _ := io.ReadAll(res.Body)
			_ = res.Body.Close()
			fmt.Println(res.StatusCode, string(body))
		}
		return 0
	}
	helpers["hold"] = func(string) int { // says where its proxy is, and stays until its input ends
		fmt.Println(os.Getenv("HTTP_PROXY"))
		_, _ = io.Copy(io.Discard, os.Stdin)
		return 0
	}
	helpers["lookup"] = func(name string) int {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := net.DefaultResolver.LookupHost(ctx, name)
		return say(err, "resolved")
	}
}

type oneName struct{}

func (oneName) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
}

// webAndProxy is a server on the host, and a proxy that allows ok.test,
// which is that server.
func webAndProxy(t *testing.T) (server netip.AddrPort, sock string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "through") }))
	t.Cleanup(srv.Close)
	server = netip.MustParseAddrPort(srv.Listener.Addr().String())
	p, err := egress.New(egress.Config{Allow: []string{"ok.test"}, Ports: []int{int(server.Port())}, Private: true, Resolver: oneName{}})
	if err != nil {
		t.Fatal(err)
	}
	sock, stop, err := p.Listen(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	return server, sock
}

func TestWindowsProxiedNetworkReachesOnlyTheProxy(t *testing.T) {
	b := newBench(t)
	server, sock := webAndProxy(t)
	proxied := func(what, arg string) string {
		out, _ := b.run(t, context.Background(), Spec{Network: ProxiedNetwork, Proxy: sock}, what, arg)
		return out
	}
	if out := proxied("get", fmt.Sprintf("http://ok.test:%d/ http://no.test:%[1]d/", server.Port())); !strings.HasPrefix(out, "200 through") || !strings.Contains(out, "\n403 ") {
		t.Errorf("through the proxy: %q", out)
	}
	for _, addr := range []string{server.String(), "1.1.1.1:443", "127.0.0.1:445"} {
		if out := proxied("dial", addr); !strings.HasPrefix(out, "denied") {
			t.Errorf("dial %s: %q", addr, out)
		}
	}
	if out := proxied("lookup", "example.com"); !strings.HasPrefix(out, "denied") {
		t.Errorf("a name resolved: %q", out)
	}
}

// The port is the run's own: neither another sandbox, proxied or not, nor
// the host's programs reach it, and it goes with the run.
func TestWindowsProxyPortIsTheRunsOwn(t *testing.T) {
	b := newBench(t)
	_, sock := webAndProxy(t)
	sb, _ := New()
	in, hold := io.Pipe()
	told, out := io.Pipe()
	p, err := sb.Start(context.Background(), Spec{Argv: []string{b.exe, "x"}, Mounts: b.mounts(), Env: map[string]string{"RINGIL_SANDBOX_HELPER": "hold"},
		Stdin: in, Stdout: out, Network: ProxiedNetwork, Proxy: sock})
	if err != nil {
		t.Fatal(err)
	}
	line, _ := bufio.NewReader(told).ReadString('\n')
	at, err := url.Parse(strings.TrimSpace(line))
	if err != nil || at.Port() == "" {
		t.Fatalf("no proxy told: %q", line)
	}
	for name, spec := range map[string]Spec{"with no network": {}, "with its own proxy": {Network: ProxiedNetwork, Proxy: sock}} {
		if out, _ := b.run(t, context.Background(), spec, "dial", at.Host); !strings.HasPrefix(out, "denied") {
			t.Errorf("a sandbox %s reaches another's proxy: %q", name, out)
		}
	}
	if c, err := net.DialTimeout("tcp", at.Host, 2*time.Second); err == nil {
		_ = c.Close()
		t.Error("the host reaches the run's proxy")
	}
	_ = hold.Close()
	if err := p.Wait(); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", at.Host)
	if err != nil {
		t.Fatalf("the port outlives the run: %v", err)
	}
	_ = l.Close()
}
