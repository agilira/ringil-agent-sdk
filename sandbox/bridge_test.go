// bridge_test.go: loopBridge half-close and shutdown safety
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build darwin || windows

package sandbox

import (
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/agilira/ringil-agent-sdk/internal/tunnel"
)

// tempUnixSocket is a socket as the proxy opens its own.
func tempUnixSocket(t *testing.T) (string, net.Listener) {
	t.Helper()
	dir, err := os.MkdirTemp("", "rb-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sock := filepath.Join(dir, "s.sock")
	l, err := tunnel.Listen(sock) // as the egress proxy does
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	return sock, l
}

// answerHello says world to a hello, once its sender is done sending.
func answerHello(l net.Listener) {
	conn, err := l.Accept()
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()
	req, err := io.ReadAll(conn)
	if err != nil || string(req) != "hello" {
		return
	}
	time.Sleep(20 * time.Millisecond)
	_, _ = io.WriteString(conn, "world")
}

func TestLoopBridgePreservesHalfCloseResponse(t *testing.T) {
	sock, ul := tempUnixSocket(t)
	go answerHello(ul)
	b, err := newLoopBridge(listenLoopback, sock)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.close() }()

	c, err := net.DialTimeout("tcp", b.addr(), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	if _, err := io.WriteString(c, "hello"); err != nil {
		t.Fatal(err)
	}
	if err := c.(*net.TCPConn).CloseWrite(); err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(c)
	if err != nil || string(got) != "world" {
		t.Fatalf("got %q (%v), want %q", got, err, "world")
	}
}

func TestLoopBridgeCloseDuringActiveConnections(t *testing.T) {
	sock, ul := tempUnixSocket(t)
	go func() {
		for {
			conn, err := ul.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer func() { _ = c.Close() }()
				_, _ = io.Copy(io.Discard, c)
			}(conn)
		}
	}()
	b, err := newLoopBridge(listenLoopback, sock)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			c, err := net.DialTimeout("tcp", b.addr(), time.Second)
			if err != nil {
				return
			}
			defer func() { _ = c.Close() }()
			_, _ = io.WriteString(c, "x")
			_, _ = io.Copy(io.Discard, c)
		})
	}
	time.Sleep(15 * time.Millisecond)
	done := make(chan error, 1)
	go func() { done <- b.close() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("loopBridge.close hung with active connections")
	}
	wg.Wait()
}
