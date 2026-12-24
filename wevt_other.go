// Copyright 2026 Khan Waseem
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"sync/atomic"
)

func apiAvailable() bool     { return false }
func apiName() string        { return "Windows Event Log API (wevtapi)" }
func isAdmin() bool          { return false }
func setConsoleTitle(string) {}
func listChannels() []string { return nil }

func showMessage(title, text string, isError bool) { fmt.Fprintln(os.Stderr, title+": "+text) }
func openConsole()                                 {}

func openBrowser(url string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", url).Start()
	}
	return exec.Command("xdg-open", url).Start()
}

func readWithAPI(path string, channel bool, max int, withMsg bool, emit func(seq int, xml, msg string),
	progress func(done int, total uint64), cancel *atomic.Bool) error {
	return errors.New("the Windows Event Log API is only available on Windows")
}
