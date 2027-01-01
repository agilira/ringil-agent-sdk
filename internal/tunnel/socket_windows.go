// socket_windows.go: the Unix socket, on Windows
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build windows

package tunnel

import (
	"errors"
	"net"
	"os"
	"sync"
	"time"
)

// On Windows a read already waiting on a Unix socket is at times not woken
// when the other side ends just after writing: 3 to 19 times in 12000,
// never on TCP (1/1). The end did come: a new read has it at once. So no
// read waits longer than beat: it is made again.
const beat = 250 * time.Millisecond

// Listen listens on a new Unix socket at path.
func Listen(path string) (net.Listener, error) {
	l, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	return listener{l}, nil
}

// Dial connects to the Unix socket at path.
func Dial(path string) (net.Conn, error) {
	c, err := net.Dial("unix", path)
	if err != nil {
		return nil, err
	}
	return &conn{UnixConn: c.(*net.UnixConn)}, nil
}

type listener struct{ net.Listener }

func (l listener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &conn{UnixConn: c.(*net.UnixConn)}, nil
}

// conn is a Unix connection whose reads are made again every beat.
type conn struct {
	*net.UnixConn
	mu    sync.Mutex
	until time.Time // the reads' deadline as asked; zero for none
}

func (c *conn) SetDeadline(t time.Time) error {
	return errors.Join(c.SetReadDeadline(t), c.SetWriteDeadline(t))
}

// SetReadDeadline holds for a read already waiting too.
func (c *conn) SetReadDeadline(t time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.until = t
	return c.nextBeat()
}

func (c *conn) Read(b []byte) (int, error) {
	for {
		if err := c.wait(); err != nil {
			return 0, err
		}
		n, err := c.UnixConn.Read(b)
		if n > 0 || !errors.Is(err, os.ErrDeadlineExceeded) || c.over() {
			return n, err
		}
	}
}

// wait gives the next read a beat, or less when its deadline is nearer.
func (c *conn) wait() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.nextBeat()
}

// nextBeat does it, mu held.
func (c *conn) nextBeat() error {
	next := time.Now().Add(beat)
	if !c.until.IsZero() && c.until.Before(next) {
		next = c.until
	}
	return c.UnixConn.SetReadDeadline(next)
}

// over: the deadline asked has passed.
func (c *conn) over() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return !c.until.IsZero() && !time.Now().Before(c.until)
}
