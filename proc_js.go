// Copyright 2026 Khan Waseem
// SPDX-License-Identifier: Apache-2.0

//go:build js

package main

// processAlive: the browser edition has no other processes or temp folders to clean up.
func processAlive(pid int) bool { return true }
