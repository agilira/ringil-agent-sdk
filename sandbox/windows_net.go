// windows_net.go: the proxy's port, opened as if by the sandboxed program
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build windows

package sandbox

import (
	"net"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

// An AppContainer without network capabilities reaches no address, but for
// the loopback ports of its own container: Windows tells whose a port is by
// the token of the thread that opened it. So the proxy's port is opened
// here by a thread wearing the container's token, and served as any other:
// no program of ours in the sandbox. The host's other programs, and other
// sandboxes, do not reach it.

var procCreateAppContainerToken = windows.NewLazySystemDLL("kernelbase.dll").NewProc("CreateAppContainerToken")

// listenInside listens on a loopback port of the run's container.
func (r *windowsRun) listenInside() (net.Listener, error) {
	token, err := containerToken(r.container.sid)
	if err != nil {
		return nil, err
	}
	defer func() { _ = token.Close() }()
	type opened struct {
		l   net.Listener
		err error
	}
	done := make(chan opened)
	go func() {
		// Never unlocked before the thread has its own token back: were that
		// to fail, the thread ends with the goroutine.
		runtime.LockOSThread()
		var o opened
		if o.err = windows.SetThreadToken(nil, token); o.err == nil {
			o.l, o.err = listenLoopback()
			if windows.RevertToSelf() == nil {
				runtime.UnlockOSThread()
			}
		}
		done <- o
	}()
	o := <-done
	return o.l, o.err
}

// containerToken is this process's token placed in the container sid, with
// no capability, for a thread to wear.
func containerToken(sid *windows.SID) (windows.Token, error) {
	if err := procCreateAppContainerToken.Find(); err != nil {
		return 0, err
	}
	caps := securityCapabilities{AppContainerSid: sid}
	var primary, worn windows.Token
	// #nosec G103 -- the Windows call's own convention: a structure kept alive by the call, an out handle
	ok, _, err := procCreateAppContainerToken.Call(0, uintptr(unsafe.Pointer(&caps)), uintptr(unsafe.Pointer(&primary)))
	if ok == 0 {
		return 0, err
	}
	defer func() { _ = primary.Close() }()
	err = windows.DuplicateTokenEx(primary, windows.TOKEN_QUERY|windows.TOKEN_IMPERSONATE, nil, windows.SecurityImpersonation, windows.TokenImpersonation, &worn)
	return worn, err
}

// proxyAddr is where the program finds the proxy; empty with no network.
func (r *windowsRun) proxyAddr() string {
	if r.bridge == nil {
		return ""
	}
	return r.bridge.addr()
}
