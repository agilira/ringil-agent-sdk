// bridge.go: the proxy's loopback bridge, on macOS and Windows
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build darwin || windows

package sandbox

import (
	stderrors "errors"
	"io"
	"net"
	"sync"

	"github.com/agilira/go-errors"
)

// maxBridgeConns bounds simultaneous connections carried by one bridge.
const maxBridgeConns = 128

// loopBridge listens on a loopback port and carries each connection to
// the proxy's Unix socket: clients speak to proxies over TCP.
type loopBridge struct {
	l      net.Listener
	sock   string
	slots  chan struct{}
	wg     sync.WaitGroup
	mu     sync.Mutex
	closed bool
	open   map[net.Conn]bool
}

// newLoopBridge serves the port listen opens.
func newLoopBridge(listen func() (net.Listener, error), sock string) (*loopBridge, error) {
	l, err := listen()
	if err != nil {
		return nil, errors.Wrap(err, ErrStart, "cannot listen for the proxy: "+err.Error())
	}
	b := &loopBridge{l: l, sock: sock, slots: make(chan struct{}, maxBridgeConns), open: map[net.Conn]bool{}}
	b.wg.Go(b.serve)
	return b, nil
}

func listenLoopback() (net.Listener, error) { return net.Listen("tcp", "127.0.0.1:0") }

func (b *loopBridge) addr() string { return b.l.Addr().String() }

func (b *loopBridge) serve() {
	for {
		c, err := b.l.Accept()
		if err != nil {
			return
		}
		select {
		case b.slots <- struct{}{}:
		default:
			_ = c.Close() // #nosec G104 -- over the bound: refused
			continue
		}
		b.wg.Go(func() {
			defer func() { <-b.slots }()
			b.carry(c)
		})
	}
}

func (b *loopBridge) add(conns ...net.Conn) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return false
	}
	for _, c := range conns {
		b.open[c] = true
	}
	return true
}

func (b *loopBridge) remove(conns ...net.Conn) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, c := range conns {
		delete(b.open, c)
	}
}

func (b *loopBridge) carry(c net.Conn) {
	defer func() { _ = c.Close() }() // #nosec G104 -- done
	up, err := net.Dial("unix", b.sock)
	if err != nil {
		return
	}
	defer func() { _ = up.Close() }() // #nosec G104 -- done
	if !b.add(c, up) {
		return
	}
	defer b.remove(c, up)
	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(up, c) // #nosec G104 -- either side may end
		closeWrite(up)
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(c, up) // #nosec G104 -- as above
		closeWrite(c)
		done <- struct{}{}
	}()
	<-done
	<-done
}

func closeWrite(c net.Conn) {
	if hc, ok := c.(interface{ CloseWrite() error }); ok {
		_ = hc.CloseWrite() // #nosec G104 -- the other side may be gone
	}
}

// close stops listening and ends every carried connection.
func (b *loopBridge) close() error {
	err := b.l.Close()
	b.mu.Lock()
	b.closed = true
	for c := range b.open {
		_ = c.Close() // #nosec G104 -- ending it
	}
	b.mu.Unlock()
	b.wg.Wait()
	if err != nil && !stderrors.Is(err, net.ErrClosed) {
		return errors.Wrap(err, ErrStart, "cannot close the proxy bridge")
	}
	return nil
}
