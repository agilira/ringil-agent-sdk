// tunnel_test.go: both ends are heard, and silence does not last
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package tunnel

import (
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// pair is a connection on a Unix socket of its own, from both sides.
func pair(t testing.TB, dir, name string) (here, there net.Conn) {
	t.Helper()
	l, err := Listen(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	if here, err = Dial(filepath.Join(dir, name)); err != nil {
		t.Fatal(err)
	}
	if there, err = l.Accept(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = here.Close(), there.Close() })
	return here, there
}

// short is a folder whose path a Unix socket's fits in.
func short(t testing.TB) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "rt-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

// heard: reading c, which is waiting when the other side says hello and
// ends with end, gives hello and its end.
func heard(c, other net.Conn, end func(net.Conn) error) error {
	said := make(chan error, 1)
	go func() {
		got, err := io.ReadAll(c)
		if err == nil && string(got) != "hello" {
			err = errors.New("read " + strconv.Quote(string(got)))
		}
		said <- err
	}()
	if _, err := io.WriteString(other, "hello"); err != nil {
		return err
	}
	if err := end(other); err != nil {
		return err
	}
	select {
	case err := <-said:
		return err
	case <-time.After(10 * time.Second):
		return errors.New("its end was not heard")
	}
}

func half(c net.Conn) error { return c.(interface{ CloseWrite() error }).CloseWrite() }

// 1/1: on Windows about one end in a thousand was not heard, and the
// connection stayed.
func TestEveryEndIsHeard(t *testing.T) {
	for name, end := range map[string]func(net.Conn) error{"half": half, "whole": net.Conn.Close} {
		t.Run(name, func(t *testing.T) {
			dir, next := short(t), make(chan int)
			var all sync.WaitGroup
			for range 16 {
				all.Go(func() {
					for i := range next {
						here, there := pair(t, dir, strconv.Itoa(i))
						if err := heard(there, here, end); err != nil {
							t.Errorf("%d: %v", i, err)
						}
						_, _ = here.Close(), there.Close()
					}
				})
			}
			for i := range 4000 {
				next <- i
			}
			close(next)
			all.Wait()
		})
	}
}

// A read's deadline is its own: kept past a beat, and taken away.
func TestReadDeadline(t *testing.T) {
	here, there := pair(t, short(t), "s")
	start := time.Now()
	if err := there.SetReadDeadline(start.Add(600 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	n, err := there.Read(make([]byte, 8))
	if took := time.Since(start); n != 0 || !errors.Is(err, os.ErrDeadlineExceeded) || took < 550*time.Millisecond {
		t.Errorf("%d, %v after %v", n, err, took)
	}
	if err := there.SetDeadline(time.Time{}); err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(600*time.Millisecond, func() { _, _ = io.WriteString(here, "late") })
	b := make([]byte, 8)
	if n, err := there.Read(b); err != nil || string(b[:n]) != "late" {
		t.Errorf("%q, %v", b[:n], err)
	}
}

// A deadline set while a read waits ends it, and so does closing.
func TestAWaitingReadEnds(t *testing.T) {
	for name, end := range map[string]func(net.Conn) error{
		"deadline": func(c net.Conn) error { return c.SetReadDeadline(time.Now()) },
		"close":    net.Conn.Close,
	} {
		_, there := pair(t, short(t), "s")
		said := make(chan error, 1)
		go func() {
			_, err := there.Read(make([]byte, 8))
			said <- err
		}()
		time.Sleep(50 * time.Millisecond)
		if err := end(there); err != nil {
			t.Fatal(err)
		}
		select {
		case err := <-said:
			if err == nil {
				t.Errorf("%s: no error", name)
			}
		case <-time.After(5 * time.Second):
			t.Errorf("%s: still waiting", name)
		}
	}
}

// carried is a tunnel between two ends, and a channel closed when it is over.
func carried(t *testing.T, silence time.Duration) (left, right net.Conn, over chan struct{}) {
	t.Helper()
	dir := short(t)
	left, a := pair(t, dir, "a")
	right, b := pair(t, dir, "b")
	over = make(chan struct{})
	go func() {
		defer close(over)
		carry(a, a, b, silence)
	}()
	return left, right, over
}

// ended waits for over.
func ended(t *testing.T, over chan struct{}) {
	t.Helper()
	select {
	case <-over:
	case <-time.After(10 * time.Second):
		t.Fatal("the tunnel stayed")
	}
}

// The end of one side reaches the other, which still answers; whole, both
// ways, however long.
func TestCarryAnswersAfterTheEnd(t *testing.T) {
	left, right, over := carried(t, time.Minute)
	long := strings.Repeat("ringil ", 200_000)
	go func() {
		_, _ = io.WriteString(left, long)
		_ = half(left)
	}()
	got, err := io.ReadAll(right)
	if err != nil || string(got) != long {
		t.Fatalf("%d of %d bytes, %v", len(got), len(long), err)
	}
	go func() {
		_, _ = io.WriteString(right, long)
		_ = right.Close()
	}()
	if got, err = io.ReadAll(left); err != nil || string(got) != long {
		t.Fatalf("back: %d of %d bytes, %v", len(got), len(long), err)
	}
	ended(t, over)
}

// One side ended and the other silent: closed, whichever it is.
func TestCarrySilentAfterTheEnd(t *testing.T) {
	for _, first := range []string{"left", "right"} {
		left, right, over := carried(t, 100*time.Millisecond)
		if first == "right" {
			left, right = right, left
		}
		if err := half(left); err != nil {
			t.Fatal(err)
		}
		ended(t, over)
		_ = right
	}
}

// Both open may be silent for as long as they like; and after an end, one
// that goes on speaking is heard to its own.
func TestCarrySlowIsNotSilent(t *testing.T) {
	const silence = 400 * time.Millisecond
	left, right, over := carried(t, silence)
	time.Sleep(2 * silence)
	if err := half(left); err != nil {
		t.Fatal(err)
	}
	go func() {
		for range 8 {
			_, _ = io.WriteString(right, "x")
			time.Sleep(silence / 4)
		}
		_ = right.Close()
	}()
	if got, err := io.ReadAll(left); err != nil || string(got) != "xxxxxxxx" {
		t.Errorf("%q, %v", got, err)
	}
	ended(t, over)
}
