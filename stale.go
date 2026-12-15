// Copyright 2026 Khan Waseem
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// staleSession reports whether a session-<pid>-<tag> temp folder can be removed.
func staleSession(e os.DirEntry, now time.Time, alive func(int) bool) bool {
	if info, err := e.Info(); err == nil && now.Sub(info.ModTime()) > 12*time.Hour {
		return true
	}
	parts := strings.SplitN(strings.TrimPrefix(e.Name(), "session-"), "-", 2)
	pid, err := strconv.Atoi(parts[0])
	if err != nil || pid <= 0 {
		return false // unknown layout: age rule only
	}
	return pid != os.Getpid() && !alive(pid)
}
