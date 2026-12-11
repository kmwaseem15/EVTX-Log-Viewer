// Copyright 2026 Khan Waseem
// SPDX-License-Identifier: Apache-2.0

//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

var (
	procOpenProcess        = modkernel32.NewProc("OpenProcess")
	procGetExitCodeProcess = modkernel32.NewProc("GetExitCodeProcess")
)

// processAlive reports whether a process with this PID is still running.
// Access denied (a process of another user) counts as alive, so another
// user's session folder is never removed early.
func processAlive(pid int) bool {
	const processQueryLimitedInformation = 0x1000
	const stillActive = 259
	h, _, err := procOpenProcess.Call(processQueryLimitedInformation, 0, uintptr(pid))
	if h == 0 {
		return err == syscall.ERROR_ACCESS_DENIED
	}
	defer syscall.CloseHandle(syscall.Handle(h))
	var code uint32
	r, _, _ := procGetExitCodeProcess.Call(h, uintptr(unsafe.Pointer(&code)))
	return r == 0 || code == stillActive
}
