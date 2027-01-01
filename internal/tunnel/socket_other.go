// socket_other.go: the Unix socket, where a read hears its end
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build !windows

package tunnel

import "net"

// Listen listens on a new Unix socket at path.
func Listen(path string) (net.Listener, error) { return net.Listen("unix", path) }

// Dial connects to the Unix socket at path.
func Dial(path string) (net.Conn, error) { return net.Dial("unix", path) }
