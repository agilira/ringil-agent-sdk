// family_windows.go: a program and what it starts, ended together, on Windows
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package procs

import (
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Family is a program and whatever it starts: a job.
type Family struct {
	cmd *exec.Cmd
	job windows.Handle // 0: none could be made, and the program ends alone
}

// NewFamily is cmd, not started yet, made with exec.CommandContext: when
// its context ends, all of its family does.
func NewFamily(cmd *exec.Cmd) *Family {
	f := &Family{cmd: cmd}
	if job, err := windows.CreateJobObject(nil, nil); err == nil {
		f.job = job
	}
	cmd.Cancel = func() error {
		_ = windows.TerminateJobObject(f.job, 1)
		return cmd.Process.Kill()
	}
	return f
}

// Start starts the program in its job: held still until it is in it, so
// that nothing it starts is left out.
func (f *Family) Start() error {
	if f.job == 0 {
		return f.cmd.Start()
	}
	if f.cmd.SysProcAttr == nil {
		f.cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	f.cmd.SysProcAttr.CreationFlags |= windows.CREATE_SUSPENDED
	if err := f.cmd.Start(); err != nil {
		return err
	}
	_ = f.cmd.Process.WithHandle(func(h uintptr) { _ = windows.AssignProcessToJobObject(f.job, windows.Handle(h)) })
	if err := resume(uint32(f.cmd.Process.Pid)); err != nil { // #nosec G115 -- a pid is 32 bits
		_ = f.cmd.Process.Kill()
		_ = f.cmd.Wait()
		return err
	}
	return nil
}

// End ends what is left of the family, the program too if it still runs.
// Once: later its number may be another's.
func (f *Family) End() {
	if f.job != 0 {
		_ = windows.TerminateJobObject(f.job, 1)
		_ = windows.CloseHandle(f.job)
		f.job = 0
	}
}

// resume lets a process started suspended go: its one thread.
func resume(pid uint32) error {
	all, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(all) }()
	t := windows.ThreadEntry32{}
	t.Size = uint32(unsafe.Sizeof(t))
	for err = windows.Thread32First(all, &t); err == nil; err = windows.Thread32Next(all, &t) {
		if t.OwnerProcessID == pid {
			return resumeThread(t.ThreadID)
		}
	}
	return err
}

func resumeThread(id uint32) error {
	h, err := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, id)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(h) }()
	_, err = windows.ResumeThread(h)
	return err
}
