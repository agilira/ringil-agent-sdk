// tunnel.go: a connection carried to another, both ways
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package tunnel carries connections between a sandboxed program and the
// egress proxy: the Unix socket between them, and the bytes both ways.
package tunnel

import (
	"io"
	"net"
	"sync/atomic"
	"time"
)

// silence is how long a connection one side of which has ended waits for
// a word of the other. Before that, both open, it may be silent forever.
const silence = 5 * time.Minute

// Carry carries a and b to each other until both have ended, what a says
// read from fromA (a itself, or what buffers it). The end of one is told
// to the other, which may still answer; one silent after it is closed, as
// its place would be taken for good. The caller closes both.
func Carry(a net.Conn, fromA io.Reader, b net.Conn) { carry(a, fromA, b, silence) }

func carry(a net.Conn, fromA io.Reader, b net.Conn, silence time.Duration) {
	var moved atomic.Int64
	done := make(chan struct{}, 2)
	way := func(to net.Conn, from io.Reader) {
		_, _ = io.Copy(counted{to, &moved}, from) // #nosec G104 -- either side may end
		closeWrite(to)
		done <- struct{}{}
	}
	go way(b, fromA)
	go way(a, b)
	<-done
	for seen := moved.Load(); ; seen = moved.Load() {
		select {
		case <-done:
			return
		case <-time.After(silence):
		}
		if moved.Load() == seen {
			_, _ = a.Close(), b.Close() // #nosec G104 -- ending them
			<-done
			return
		}
	}
}

// counted adds to n what is written to w.
type counted struct {
	w io.Writer
	n *atomic.Int64
}

func (c counted) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n.Add(int64(n))
	return n, err
}

func closeWrite(c net.Conn) {
	if hc, ok := c.(interface{ CloseWrite() error }); ok {
		_ = hc.CloseWrite() // #nosec G104 -- the other side may be gone
	}
}
