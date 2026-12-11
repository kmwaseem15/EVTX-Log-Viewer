// Copyright 2026 Khan Waseem
// SPDX-License-Identifier: Apache-2.0

package main

// Session authentication, Content-Security-Policy and persisted preferences.
//
// Session model
//   - The EXE opens the browser at /?k=<128-bit key>. The root handler checks
//     the key, stores it in an HttpOnly, SameSite=Strict cookie named per port
//     (cookies are not port-scoped, so two running instances must not share a
//     name) and redirects to "/" so the key never stays in the address bar.
//   - The page then calls GET /api/session (authenticated by the cookie) to get
//     a separate per-launch CSRF token, which it sends as X-Session-Key.
//   - Safe methods (GET/HEAD: rows, events, export, SSE) accept the cookie or
//     the token. State-changing methods require BOTH, so a page from another
//     origin can never trigger an action even though cookies are not port-
//     isolated on 127.0.0.1.
//   - The key never appears in API URLs, download links or browser history of
//     those requests.

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

func ctEqual(a, b string) bool {
	return a != "" && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func (s *Server) cookieName() string { return fmt.Sprintf("evtx_sid_%d", s.port) }

// authState reports which credentials a request carries.
func (s *Server) authState(r *http.Request) (cookieOK, tokenOK bool) {
	if c, err := r.Cookie(s.cookieName()); err == nil {
		cookieOK = ctEqual(c.Value, s.token)
	}
	tokenOK = ctEqual(r.Header.Get("X-Session-Key"), s.csrf)
	return
}

// guard protects every /api/ route (see the session model above).
func (s *Server) guard(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookieOK, tokenOK := s.authState(r)
		safe := r.Method == http.MethodGet || r.Method == http.MethodHead
		if (safe && !cookieOK && !tokenOK) || (!safe && !(cookieOK && tokenOK)) {
			httpErr(w, http.StatusUnauthorized, "missing or invalid session – double-click EVTX_Log_Viewer.exe to open a new session")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		h.ServeHTTP(w, r)
	})
}

// sessionExchange turns the one-time /?k=<key> launch URL into a cookie and
// redirects to a clean "/".
func (s *Server) sessionExchange(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" && r.URL.Query().Has("k") {
			if ctEqual(r.URL.Query().Get("k"), s.token) {
				http.SetCookie(w, &http.Cookie{
					Name: s.cookieName(), Value: s.token, Path: "/",
					HttpOnly: true, SameSite: http.SameSiteStrictMode,
				})
			}
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Referrer-Policy", "no-referrer")
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		h.ServeHTTP(w, r)
	})
}

// hSession hands the CSRF token to a page that holds the session cookie.
func (s *Server) hSession(w http.ResponseWriter, r *http.Request) {
	cookieOK, _ := s.authState(r)
	if !cookieOK {
		httpErr(w, http.StatusUnauthorized, "no session cookie")
		return
	}
	writeJSON(w, map[string]string{"token": s.csrf})
}

// ---------------------------------------------------------------------
// Content-Security-Policy

var inlineScriptRe = regexp.MustCompile(`(?s)<script>(.*?)</script>`)

// buildCSP allows scripts from 'self' only, plus the exact hashes of the few
// inline <script> blocks in the embedded pages (the white paper's theme
// bootstrap). 'unsafe-inline' is NOT allowed for scripts. style-src keeps
// 'unsafe-inline' because runtime values (per-log colour, bar widths, grid
// column template) are set through style attributes.
func buildCSP(files fs.FS) string {
	set := map[string]bool{}
	fs.WalkDir(files, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".html") {
			return nil
		}
		b, err := fs.ReadFile(files, p)
		if err != nil {
			return nil
		}
		for _, m := range inlineScriptRe.FindAllSubmatch(b, -1) {
			sum := sha256.Sum256(m[1])
			set["'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'"] = true
		}
		return nil
	})
	hashes := make([]string, 0, len(set))
	for h := range set {
		hashes = append(hashes, h)
	}
	sort.Strings(hashes)
	script := "script-src 'self'"
	if len(hashes) > 0 {
		script += " " + strings.Join(hashes, " ")
	}
	return "default-src 'self'; " + script + "; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; " +
		"font-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'self'"
}

// ---------------------------------------------------------------------
// Persisted preferences
//
// Browsers scope localStorage by origin, and the random port gives every
// launch a new origin. Preferences are therefore also kept in
// %APPDATA%\EVTX_Log_Viewer\prefs.json (os.UserConfigDir) and restored at
// start-up. The file holds only UI settings (theme, time zone, columns…).

const (
	maxPrefsBytes = 16 << 10
	maxPrefsKeys  = 64
)

type prefStore struct {
	mu   sync.Mutex
	path string // "" = persistence disabled
}

func defaultPrefsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "EVTX_Log_Viewer", "prefs.json")
}

func (p *prefStore) load() map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	if p == nil || p.path == "" {
		return out
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	b, err := os.ReadFile(p.path)
	if err != nil || len(b) > maxPrefsBytes {
		return out
	}
	if json.Unmarshal(b, &out) != nil {
		return map[string]json.RawMessage{}
	}
	return out
}

var errPrefs = errors.New("invalid preferences")

func validatePrefs(b []byte) (map[string]json.RawMessage, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil || m == nil {
		return nil, errPrefs
	}
	if len(m) > maxPrefsKeys {
		return nil, fmt.Errorf("too many preference keys (max %d)", maxPrefsKeys)
	}
	for k := range m {
		if k == "" || len(k) > 64 || strings.ContainsAny(k, "\x00/\\") {
			return nil, errPrefs
		}
	}
	return m, nil
}

// save writes atomically: temp file in the same folder, then rename.
func (p *prefStore) save(m map[string]json.RawMessage) error {
	if p == nil || p.path == "" {
		return nil
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(p.path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p.path), "prefs-*.tmp")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), p.path); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

func (s *Server) hPrefs(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, map[string]any{"prefs": s.prefs.load(), "persisted": s.prefs != nil && s.prefs.path != ""})
	case http.MethodPut, http.MethodPost:
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxPrefsBytes))
		if err != nil {
			httpErr(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("preferences larger than %d KB", maxPrefsBytes>>10))
			return
		}
		m, err := validatePrefs(b)
		if err != nil {
			httpErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := s.prefs.save(m); err != nil {
			httpErr(w, http.StatusInternalServerError, "could not save preferences: "+err.Error())
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	default:
		httpErr(w, http.StatusMethodNotAllowed, "GET or PUT required")
	}
}

// hPrefsJS serves the saved preferences as a tiny script that index.html
// loads before ui.js, so the theme, time zone and columns are restored before
// the first paint. Saved values win once per launch (the browser origin is new
// each launch); after that localStorage is authoritative and app.js PUTs
// changes back. json.Marshal escapes <, >, & and U+2028/9, so the payload is
// safe to embed in a script.
func (s *Server) hPrefsJS(w http.ResponseWriter, r *http.Request) {
	p, _ := json.Marshal(s.prefs.load())
	id, _ := json.Marshal(fmt.Sprint(s.started.UnixNano()))
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	fmt.Fprintf(w, `(function(p,id){try{if(localStorage.getItem("evtx._launch")!==id){for(var k in p){localStorage.setItem("evtx."+k,JSON.stringify(p[k]));}localStorage.setItem("evtx._launch",id);}}catch(e){}window.__EVTX_PREFS_LOADED=Object.keys(p).length>0;})(%s,%s);`, p, id)
}
