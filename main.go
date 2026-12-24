// Copyright 2026 Khan Waseem
// SPDX-License-Identifier: Apache-2.0

// EVTX Log Viewer – portable, single-EXE Windows Event Log analyser.
//
// Double-click the EXE: it starts a private web server on 127.0.0.1 using a
// random free port and opens the default browser on a session-keyed URL. It
// has no window of its own (GUI subsystem); it stops when "Shut down" is
// pressed in the UI or shortly after the last browser tab is closed. Nothing is installed and nothing is written outside
// %TEMP%\EVTX_Log_Viewer\<session>, which is removed on exit.
//
// The browser edition (GOOS=js GOARCH=wasm) uses main_wasm.go instead.

//go:build !js

package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
	"time"
)

func main() {
	port := flag.Int("port", 0, "TCP port to listen on (0 = random free port)")
	noBrowser := flag.Bool("no-browser", false, "do not open the browser automatically")
	console := flag.Bool("console", false, "show a console window with the address and log output (troubleshooting)")
	idle := flag.Duration("idle-exit", 90*time.Second, "stop after the last browser tab has been closed for this long (0 = never)")
	version := flag.Bool("version", false, "print the version and exit")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "%s %s\n\nUsage: EVTX_Log_Viewer.exe [options] [file.evtx | file.zip | folder ...]\n\n", appName, appVersion)
		flag.PrintDefaults()
	}
	flag.Parse()
	if *version {
		fmt.Println(appName, appVersion)
		return
	}
	debug.SetGCPercent(60)
	if *console {
		openConsole()
	}

	setConsoleTitle(appName + " " + appVersion)

	root := filepath.Join(os.TempDir(), "EVTX_Log_Viewer")
	cleanupStale(root)
	token, csrf, tag := randHex(16), randHex(16), randHex(3)
	dir := filepath.Join(root, fmt.Sprintf("session-%d-%s", os.Getpid(), tag))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		fatal("cannot create temp folder: " + err.Error())
	}

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		fatal("cannot start local server: " + err.Error())
	}
	actualPort := ln.Addr().(*net.TCPAddr).Port

	store := NewStore(dir)
	srv := &Server{store: store, cache: newCache(), token: token, csrf: csrf, port: actualPort,
		started: time.Now(), prefs: &prefStore{path: defaultPrefsPath()}}
	httpSrv := &http.Server{Handler: srv.routes(), ReadHeaderTimeout: 15 * time.Second}

	var once sync.Once
	done := make(chan struct{})
	stop := func() {
		once.Do(func() {
			fmt.Println("\n  Shutting down, removing temporary files…")
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			httpSrv.Shutdown(ctx)
			cancel()
			store.CloseAll()
			time.Sleep(150 * time.Millisecond)
			os.RemoveAll(dir)
			close(done)
		})
	}
	srv.shutdown = stop
	srv.idleExit = *idle
	go srv.watchClients()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() { <-sig; stop() }()

	go func() {
		if err := httpSrv.Serve(ln); err != nil && err != http.ErrServerClosed {
			fmt.Println("  server error:", err)
			stop()
		}
	}()

	// files and folders passed on the command line (or dropped onto the EXE icon)
	var problems []string
	for _, a := range flag.Args() {
		if abs, err := filepath.Abs(a); err == nil {
			a = abs
		}
		st, err := os.Stat(a)
		if err != nil {
			problems = append(problems, a+": not found")
			continue
		}
		paths := []string{a}
		if st.IsDir() {
			if paths = evtxInDir(a); len(paths) == 0 {
				problems = append(problems, a+": no .evtx files in this folder")
			}
		}
		for _, p := range paths {
			if _, err := store.AddFile(p, filepath.Base(p), false, OpenOptions{Parser: "auto", Messages: true}); err != nil {
				problems = append(problems, p+": "+err.Error())
			}
		}
	}
	if len(problems) > 0 {
		for _, m := range problems {
			fmt.Println("  not opened:", m)
		}
		if !*noBrowser {
			go showMessage(appName, "Some items could not be opened:\n\n"+strings.Join(problems, "\n"), false)
		}
	}

	url := fmt.Sprintf("http://127.0.0.1:%d/?k=%s", actualPort, token)
	banner(actualPort, url)
	if !*noBrowser {
		if err := openBrowser(url); err != nil {
			showMessage(appName, "Could not open your web browser automatically.\n\nOpen this address in Chrome or Edge:\n"+url, false)
		}
	}
	<-done
}

func banner(port int, url string) {
	line := strings.Repeat("─", 66)
	fmt.Println()
	fmt.Println("  " + line)
	fmt.Printf("   %s %s  ·  portable, nothing installed\n", appName, appVersion)
	fmt.Println("  " + line)
	fmt.Printf("   Listening on   127.0.0.1:%d  (loopback only, random port)\n", port)
	if apiAvailable() {
		fmt.Println("   Parser         Windows Event Log API + built-in BinXML fallback")
	} else {
		fmt.Println("   Parser         built-in BinXML parser (Windows API unavailable)")
	}
	if isAdmin() {
		fmt.Println("   Privileges     Administrator (live Security log readable)")
	} else {
		fmt.Println("   Privileges     standard user")
	}
	fmt.Println()
	fmt.Println("   Open this link if the browser did not start:")
	fmt.Println("   " + url)
	fmt.Println()
	fmt.Println("   Stop: the power button in the app, or close the browser tab")
	fmt.Println("   (the server exits on its own shortly afterwards).")
	fmt.Println("  " + line)
	fmt.Println()
}

func randHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		fatal("no secure random source: " + err.Error())
	}
	return hex.EncodeToString(b)
}

// cleanupStale removes session folders left behind by instances that were
// killed or crashed. A folder is named session-<pid>-<tag>; it is deleted at
// once when that process no longer runs, and after 12 hours regardless (PIDs
// are reused, so a live PID alone is not proof of ownership).
func cleanupStale(root string) {
	ents, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, e := range ents {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "session-") {
			continue
		}
		if staleSession(e, time.Now(), processAlive) {
			os.RemoveAll(filepath.Join(root, e.Name()))
		}
	}
}

func fatal(msg string) {
	fmt.Println("\n  ERROR:", msg)
	showMessage(appName, msg, true)
	os.Exit(1)
}
