// Copyright 2026 Khan Waseem
// SPDX-License-Identifier: Apache-2.0

//go:build windows

package main

// Native Windows Event Log API (wevtapi.dll) reader.
//
// This is the same engine used by Get-WinEvent / EventLogReader and by
// Event Viewer itself: EvtQuery opens the .evtx file (or a live channel),
// EvtRender produces the event XML and EvtFormatMessage resolves the
// provider's message template using the publisher metadata installed on
// this machine.

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

var (
	modwevtapi                = syscall.NewLazyDLL("wevtapi.dll")
	pEvtQuery                 = modwevtapi.NewProc("EvtQuery")
	pEvtNext                  = modwevtapi.NewProc("EvtNext")
	pEvtRender                = modwevtapi.NewProc("EvtRender")
	pEvtClose                 = modwevtapi.NewProc("EvtClose")
	pEvtOpenPublisherMetadata = modwevtapi.NewProc("EvtOpenPublisherMetadata")
	pEvtFormatMessage         = modwevtapi.NewProc("EvtFormatMessage")
	pEvtOpenChannelEnum       = modwevtapi.NewProc("EvtOpenChannelEnum")
	pEvtNextChannelPath       = modwevtapi.NewProc("EvtNextChannelPath")
	pEvtOpenLog               = modwevtapi.NewProc("EvtOpenLog")
	pEvtGetLogInfo            = modwevtapi.NewProc("EvtGetLogInfo")

	modshell32     = syscall.NewLazyDLL("shell32.dll")
	pIsUserAnAdmin = modshell32.NewProc("IsUserAnAdmin")

	modkernel32      = syscall.NewLazyDLL("kernel32.dll")
	pSetConsoleTitle = modkernel32.NewProc("SetConsoleTitleW")
	pAllocConsole    = modkernel32.NewProc("AllocConsole")

	moduser32    = syscall.NewLazyDLL("user32.dll")
	pMessageBoxW = moduser32.NewProc("MessageBoxW")
)

// showMessage displays a native message box (the EXE has no console window).
func showMessage(title, text string, isError bool) {
	t, _ := syscall.UTF16PtrFromString(title)
	m, _ := syscall.UTF16PtrFromString(text)
	flags := uintptr(0x40) // MB_ICONINFORMATION
	if isError {
		flags = 0x10 // MB_ICONERROR
	}
	pMessageBoxW.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), flags|0x40000) // MB_TOPMOST
}

// openConsole creates a console window for --console (diagnostics only).
func openConsole() {
	if r, _, _ := pAllocConsole.Call(); r == 0 {
		return
	}
	if f, err := os.OpenFile("CONOUT$", os.O_RDWR, 0); err == nil {
		os.Stdout, os.Stderr = f, f
	}
}

const (
	evtQueryChannelPath         = 0x1
	evtQueryFilePath            = 0x2
	evtQueryForwardDirection    = 0x100
	evtQueryReverseDirection    = 0x200
	evtQueryTolerateQueryErrors = 0x1000
	evtRenderEventXml           = 1
	evtFormatMessageEvent       = 1
	evtOpenChannelPath          = 1
	evtOpenFilePath             = 2
	evtLogNumberOfLogRecords    = 5

	errInsufficientBuffer = syscall.Errno(122)
	errNoMoreItems        = syscall.Errno(259)
	errAccessDenied       = syscall.Errno(5)
	errUnresolvedInsert   = syscall.Errno(15029)
)

func apiAvailable() bool {
	return modwevtapi.Load() == nil && pEvtQuery.Find() == nil && pEvtFormatMessage.Find() == nil
}

func apiName() string { return "Windows Event Log API (wevtapi)" }

func evtClose(h uintptr) {
	if h != 0 {
		pEvtClose.Call(h)
	}
}

func isAdmin() bool {
	if pIsUserAnAdmin.Find() != nil {
		return false
	}
	r, _, _ := pIsUserAnAdmin.Call()
	return r != 0
}

func setConsoleTitle(t string) {
	if pSetConsoleTitle.Find() != nil {
		return
	}
	p, _ := syscall.UTF16PtrFromString(t)
	pSetConsoleTitle.Call(uintptr(unsafe.Pointer(p)))
}

func openBrowser(url string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

func friendlyAPIError(err error, channel bool) error {
	if errno, ok := err.(syscall.Errno); ok {
		switch errno {
		case errAccessDenied:
			if channel {
				return errors.New("access denied – reading this channel (e.g. Security) requires running the EXE as Administrator")
			}
			return errors.New("access denied by Windows while opening the file")
		case 2, 3:
			return errors.New("file or channel not found")
		case 15007:
			return errors.New("the specified channel could not be found")
		}
		return fmt.Errorf("%v (Windows error %d)", errno.Error(), uint32(errno))
	}
	return err
}

// logRecordCount returns the number of records reported by EvtGetLogInfo.
func logRecordCount(path string, channel bool) uint64 {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0
	}
	flag := uintptr(evtOpenFilePath)
	if channel {
		flag = evtOpenChannelPath
	}
	h, _, _ := pEvtOpenLog.Call(0, uintptr(unsafe.Pointer(p)), flag)
	if h == 0 {
		return 0
	}
	defer evtClose(h)
	var v [16]byte // EVT_VARIANT: 8-byte union, uint32 count, uint32 type
	var used uint32
	r, _, _ := pEvtGetLogInfo.Call(h, evtLogNumberOfLogRecords, uintptr(len(v)), uintptr(unsafe.Pointer(&v[0])), uintptr(unsafe.Pointer(&used)))
	if r == 0 {
		return 0
	}
	return *(*uint64)(unsafe.Pointer(&v[0]))
}

func renderXML(h uintptr, buf *[]uint16) (string, error) {
	for attempt := 0; attempt < 3; attempt++ {
		b := *buf
		var used, props uint32
		r, _, err := pEvtRender.Call(0, h, evtRenderEventXml, uintptr(len(b)*2),
			uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&used)), uintptr(unsafe.Pointer(&props)))
		if r != 0 {
			n := int(used / 2)
			if n > len(b) {
				n = len(b)
			}
			return syscall.UTF16ToString(b[:n]), nil
		}
		if err == errInsufficientBuffer {
			*buf = make([]uint16, used/2+64)
			continue
		}
		return "", err
	}
	return "", errors.New("EvtRender: buffer negotiation failed")
}

func formatMessage(pub, h uintptr, buf *[]uint16) string {
	if pub == 0 {
		return ""
	}
	for attempt := 0; attempt < 3; attempt++ {
		b := *buf
		var used uint32
		r, _, err := pEvtFormatMessage.Call(pub, h, 0, 0, 0, evtFormatMessageEvent,
			uintptr(len(b)), uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&used)))
		if r != 0 {
			n := int(used)
			if n > len(b) {
				n = len(b)
			}
			return strings.TrimRight(syscall.UTF16ToString(b[:n]), "\r\n ")
		}
		if err == errInsufficientBuffer && int(used) > len(b) {
			*buf = make([]uint16, used+64)
			continue
		}
		if err == errUnresolvedInsert && used > 0 && int(used) <= len(b) {
			return strings.TrimRight(syscall.UTF16ToString(b[:used]), "\r\n ")
		}
		return ""
	}
	return ""
}

func providerFromXML(x string) string {
	i := strings.Index(x, "<Provider Name='")
	if i < 0 {
		return ""
	}
	x = x[i+16:]
	j := strings.IndexByte(x, '\'')
	if j < 0 {
		return ""
	}
	return strings.ReplaceAll(x[:j], "&amp;", "&")
}

// readWithAPI streams events from an .evtx file or live channel.
// emit is called concurrently from worker goroutines with a monotonically
// assigned sequence number (file / query order).
func readWithAPI(path string, channel bool, max int, withMsg bool, emit func(seq int, xml, msg string),
	progress func(done int, total uint64), cancel *atomic.Bool) error {

	if !apiAvailable() {
		return errors.New("wevtapi.dll is not available")
	}
	total := logRecordCount(path, channel)
	if max > 0 && (total == 0 || uint64(max) < total) {
		total = uint64(max)
	}
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	q, _ := syscall.UTF16PtrFromString("*")
	flags := uintptr(evtQueryFilePath | evtQueryForwardDirection | evtQueryTolerateQueryErrors)
	if channel {
		flags = evtQueryChannelPath | evtQueryTolerateQueryErrors
		if max > 0 {
			flags |= evtQueryReverseDirection // newest N records
		} else {
			flags |= evtQueryForwardDirection
		}
	}
	rs, _, qerr := pEvtQuery.Call(0, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(q)), flags)
	if rs == 0 {
		return friendlyAPIError(qerr, channel)
	}
	defer evtClose(rs)

	type item struct {
		seq int
		h   uintptr
	}
	workers := runtime.NumCPU()
	if workers > 8 {
		workers = 8
	}
	if workers < 2 {
		workers = 2
	}
	jobs := make(chan []item, workers*2)
	var done int64
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			xbuf := make([]uint16, 8192)
			mbuf := make([]uint16, 8192)
			pubs := map[string]uintptr{}
			defer func() {
				for _, h := range pubs {
					evtClose(h)
				}
			}()
			for batch := range jobs {
				for _, it := range batch {
					if cancel != nil && cancel.Load() {
						evtClose(it.h)
						continue
					}
					x, err := renderXML(it.h, &xbuf)
					if err == nil {
						msg := ""
						if withMsg {
							prov := providerFromXML(x)
							pub, ok := pubs[prov]
							if !ok {
								pub = 0
								if pp, e := syscall.UTF16PtrFromString(prov); e == nil && prov != "" {
									pub, _, _ = pEvtOpenPublisherMetadata.Call(0, uintptr(unsafe.Pointer(pp)), 0, 0, 0)
								}
								pubs[prov] = pub
							}
							msg = formatMessage(pub, it.h, &mbuf)
						}
						emit(it.seq, x, msg)
					}
					evtClose(it.h)
					d := atomic.AddInt64(&done, 1)
					if progress != nil && d%500 == 0 {
						progress(int(d), total)
					}
				}
			}
		}()
	}

	var readErr error
	seq := 0
	handles := make([]uintptr, 256)
	for {
		if cancel != nil && cancel.Load() {
			break
		}
		if max > 0 && seq >= max {
			break
		}
		want := len(handles)
		if max > 0 && max-seq < want {
			want = max - seq
		}
		var returned uint32
		r, _, err := pEvtNext.Call(rs, uintptr(want), uintptr(unsafe.Pointer(&handles[0])), 0xFFFFFFFF, 0,
			uintptr(unsafe.Pointer(&returned)))
		if r == 0 {
			if err != errNoMoreItems {
				readErr = friendlyAPIError(err, channel)
			}
			break
		}
		batch := make([]item, returned)
		for i := 0; i < int(returned); i++ {
			batch[i] = item{seq: seq, h: handles[i]}
			seq++
		}
		jobs <- batch
	}
	close(jobs)
	wg.Wait()
	if progress != nil {
		progress(int(done), total)
	}
	if readErr != nil && seq == 0 {
		return readErr
	}
	return nil
}

// listChannels enumerates all event log channels registered on this machine.
func listChannels() []string {
	if !apiAvailable() {
		return nil
	}
	h, _, _ := pEvtOpenChannelEnum.Call(0, 0)
	if h == 0 {
		return nil
	}
	defer evtClose(h)
	buf := make([]uint16, 512)
	var out []string
	for {
		var used uint32
		r, _, err := pEvtNextChannelPath.Call(h, uintptr(len(buf)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&used)))
		if r == 0 {
			if err == errInsufficientBuffer {
				buf = make([]uint16, used+16)
				continue
			}
			break
		}
		out = append(out, syscall.UTF16ToString(buf[:used]))
	}
	return out
}
