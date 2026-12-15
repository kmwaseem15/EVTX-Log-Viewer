// Copyright 2026 Khan Waseem
// SPDX-License-Identifier: Apache-2.0

//go:build js && wasm

// Browser edition entry point (GOOS=js GOARCH=wasm).
//
// The same Server and handlers as the desktop EXE run inside the page. There
// is no network listener: web/web-shim.js hands each /api request to
// __evtxServe and gets the response back, all in memory. Files the user adds
// are written by the shim into an in-memory file system (see the "fs" object
// in web-shim.js) and opened from there, so nothing leaves the browser.
package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall/js"
	"time"
)

const webDir = "/tmp/evtx"

func main() {
	if err := os.MkdirAll(webDir, 0o700); err != nil {
		js.Global().Call("__evtxFailed", "cannot create in-memory folder: "+err.Error())
		return
	}
	srv := &Server{store: NewStore(webDir), cache: newCache(), token: webRand(), csrf: webRand(),
		started: time.Now(), prefs: &prefStore{}, shutdown: func() {}}
	h := srv.routes()
	host := fmt.Sprintf("127.0.0.1:%d", srv.port)
	cookie := (&http.Cookie{Name: srv.cookieName(), Value: srv.token}).String()

	// __evtxServe(method, url, headers{}, body Uint8Array|null) → Promise<{status, headers{}, body Uint8Array}>
	js.Global().Set("__evtxServe", js.FuncOf(func(_ js.Value, a []js.Value) any {
		method, target := a[0].String(), a[1].String()
		hdr := http.Header{}
		if len(a) > 2 && a[2].Type() == js.TypeObject {
			keys := js.Global().Get("Object").Call("keys", a[2])
			for i := 0; i < keys.Length(); i++ {
				k := keys.Index(i).String()
				hdr.Set(k, a[2].Get(k).String())
			}
		}
		var body []byte
		if len(a) > 3 && a[3].Type() == js.TypeObject {
			body = make([]byte, a[3].Get("length").Int())
			js.CopyBytesToGo(body, a[3])
		}
		return promise(func() (any, error) {
			req, err := http.NewRequest(method, target, bytes.NewReader(body))
			if err != nil {
				return nil, err
			}
			req.Host = host
			req.Header = hdr
			req.Header.Set("Cookie", cookie)
			rw := &memWriter{h: http.Header{}, code: 200}
			h.ServeHTTP(rw, req)
			out := js.Global().Get("Object").New()
			out.Set("status", rw.code)
			hs := js.Global().Get("Object").New()
			for k := range rw.h {
				hs.Set(strings.ToLower(k), rw.h.Get(k))
			}
			out.Set("headers", hs)
			b := js.Global().Get("Uint8Array").New(rw.buf.Len())
			js.CopyBytesToJS(b, rw.buf.Bytes())
			out.Set("body", b)
			return out, nil
		})
	}))

	// __evtxAddFile(path, name, query) → Promise<{ids:[…]}>. The shim has already
	// put the file's bytes at path in the in-memory file system, so the file is
	// opened in place instead of being copied through an HTTP body.
	js.Global().Set("__evtxAddFile", js.FuncOf(func(_ js.Value, a []js.Value) any {
		path, name, query := a[0].String(), a[1].String(), a[2].String()
		return promise(func() (any, error) {
			if filepath.Dir(path) != webDir {
				return nil, fmt.Errorf("invalid path")
			}
			name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
			if name == "" || name == "." || name == "/" {
				name = "upload.evtx"
			}
			q, _ := url.ParseQuery(query)
			r := &http.Request{URL: &url.URL{RawQuery: q.Encode()}}
			logs, err := srv.store.AddFile(path, name, true, optsFrom(r))
			if err != nil {
				return nil, err
			}
			srv.cache.clear()
			ids := []uint16{}
			for _, l := range logs {
				ids = append(ids, l.ID)
			}
			j, _ := json.Marshal(map[string]any{"ids": ids})
			return string(j), nil
		})
	}))

	js.Global().Call("__evtxReady", appVersion)
	select {}
}

// promise runs fn on its own goroutine (it may block) and settles a JS Promise.
func promise(fn func() (any, error)) js.Value {
	return js.Global().Get("Promise").New(js.FuncOf(func(_ js.Value, pa []js.Value) any {
		resolve, reject := pa[0], pa[1]
		go func() {
			defer func() {
				if p := recover(); p != nil {
					reject.Invoke(js.Global().Get("Error").New(fmt.Sprint("internal error: ", p)))
				}
			}()
			v, err := fn()
			if err != nil {
				reject.Invoke(js.Global().Get("Error").New(err.Error()))
				return
			}
			resolve.Invoke(v)
		}()
		return nil
	}))
}

// memWriter is a minimal in-memory http.ResponseWriter (and Flusher).
type memWriter struct {
	h     http.Header
	code  int
	wrote bool
	buf   bytes.Buffer
}

func (m *memWriter) Header() http.Header { return m.h }
func (m *memWriter) WriteHeader(c int) {
	if !m.wrote {
		m.code, m.wrote = c, true
	}
}
func (m *memWriter) Write(b []byte) (int, error) { m.wrote = true; return m.buf.Write(b) }
func (m *memWriter) Flush()                      {}

func webRand() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}
