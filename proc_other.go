// Copyright 2026 Khan Waseem
// SPDX-License-Identifier: Apache-2.0

//go:build !windows && !js

package main

import "syscall"

// processAlive reports whether a process with this PID is still running.
func processAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}
