// Copyright 2026 Khan Waseem
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	testKey  = "0123456789abcdef0123456789abcdef"
	testCSRF = "fedcba9876543210fedcba9876543210"
)

type testEnv struct {
	t    *testing.T
	srv  *Server
	ts   *httptest.Server
	base string
}

func newEnv(t *testing.T) *testEnv {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	s := &Server{store: NewStore(t.TempDir()), cache: newCache(), token: testKey, csrf: testCSRF, port: port,
		started: time.Now(), shutdown: func() {}, prefs: &prefStore{path: filepath.Join(t.TempDir(), "prefs.json")}}
	ts := httptest.NewUnstartedServer(s.routes())
	ts.Listener.Close()
	ts.Listener = ln
	ts.Start()
	t.Cleanup(func() { ts.Close(); s.store.CloseAll() })
	return &testEnv{t: t, srv: s, ts: ts, base: fmt.Sprintf("http://127.0.0.1:%d", port)}
}

type auth struct{ cookie, token bool }

func (e *testEnv) do(method, path string, a auth, body io.Reader) *http.Response {
	e.t.Helper()
	req, _ := http.NewRequest(method, e.base+path, body)
	if a.cookie {
		req.AddCookie(&http.Cookie{Name: e.srv.cookieName(), Value: testKey})
	}
	if a.token {
		req.Header.Set("X-Session-Key", testCSRF)
	}
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := c.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { r.Body.Close() })
	return r
}

func readAll(r *http.Response) string { b, _ := io.ReadAll(r.Body); return string(b) }

var both = auth{true, true}

func TestLaunchURLSetsCookieAndRedirects(t *testing.T) {
	e := newEnv(t)
	r := e.do("GET", "/?k="+testKey, auth{}, nil)
	if r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/" {
		t.Fatalf("status %d location %q", r.StatusCode, r.Header.Get("Location"))
	}
	var c *http.Cookie
	for _, x := range r.Cookies() {
		if x.Name == e.srv.cookieName() {
			c = x
		}
	}
	if c == nil || c.Value != testKey || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/" {
		t.Fatalf("cookie %+v", c)
	}
	if !strings.HasSuffix(c.Name, fmt.Sprint(e.srv.port)) {
		t.Error("cookie name must be port-specific")
	}
	r = e.do("GET", "/?k=wrong", auth{}, nil)
	if r.StatusCode != http.StatusSeeOther || len(r.Cookies()) != 0 {
		t.Fatalf("wrong key: status %d cookies %v", r.StatusCode, r.Cookies())
	}
}

func TestGuardRules(t *testing.T) {
	e := newEnv(t)
	cases := []struct {
		method, path string
		a            auth
		want         int
	}{
		{"GET", "/api/info", auth{}, 401},
		{"GET", "/api/info", auth{cookie: true}, 200},
		{"GET", "/api/info", auth{token: true}, 200},
		{"GET", "/api/info?k=" + testKey, auth{}, 401}, // the launch key is no longer accepted in API URLs
		{"POST", "/api/reset", auth{}, 401},
		{"POST", "/api/reset", auth{cookie: true}, 401}, // cross-site form post would carry only the cookie
		{"POST", "/api/reset", auth{token: true}, 401},
		{"POST", "/api/reset", both, 200},
		{"GET", "/api/session", auth{}, 401},
		{"GET", "/api/session", auth{token: true}, 401},
		{"GET", "/api/session", auth{cookie: true}, 200},
	}
	for _, c := range cases {
		if r := e.do(c.method, c.path, c.a, nil); r.StatusCode != c.want {
			t.Errorf("%s %s %+v: %d want %d", c.method, c.path, c.a, r.StatusCode, c.want)
		}
	}
	var s struct{ Token string }
	json.NewDecoder(e.do("GET", "/api/session", auth{cookie: true}, nil).Body).Decode(&s)
	if s.Token != testCSRF {
		t.Errorf("session token %q", s.Token)
	}
}

func TestHostCheck(t *testing.T) {
	e := newEnv(t)
	req, _ := http.NewRequest("GET", e.base+"/", nil)
	req.Host = "evil.example:" + fmt.Sprint(e.srv.port)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != http.StatusForbidden {
		t.Errorf("foreign Host served: %d", r.StatusCode)
	}
}

func TestCSPHasNoUnsafeInlineScript(t *testing.T) {
	e := newEnv(t)
	r := e.do("GET", "/", auth{}, nil)
	csp := r.Header.Get("Content-Security-Policy")
	var script string
	for _, d := range strings.Split(csp, ";") {
		if d = strings.TrimSpace(d); strings.HasPrefix(d, "script-src") {
			script = d
		}
	}
	if script == "" || strings.Contains(script, "unsafe-inline") || strings.Contains(script, "unsafe-eval") {
		t.Fatalf("script-src %q", script)
	}
	for _, d := range []string{"object-src 'none'", "base-uri 'none'", "form-action 'none'", "frame-ancestors"} {
		if !strings.Contains(csp, d) {
			t.Errorf("CSP lacks %s", d)
		}
	}
	// every inline <script> in the embedded pages must be allowed by hash
	sub, _ := fs.Sub(webFS, "web")
	fs.WalkDir(sub, ".", func(p string, d fs.DirEntry, err error) error {
		if !strings.HasSuffix(p, ".html") {
			return nil
		}
		b, _ := fs.ReadFile(sub, p)
		for _, m := range inlineScriptRe.FindAllSubmatch(b, -1) {
			sum := sha256.Sum256(m[1])
			if h := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"; !strings.Contains(script, h) {
				t.Errorf("%s: inline script not covered by CSP", p)
			}
		}
		if bytes.Contains(b, []byte(" onclick=")) || bytes.Contains(b, []byte(" onload=")) {
			t.Errorf("%s: inline event handler would be blocked by CSP", p)
		}
		return nil
	})
}

func TestPrefsRoundTrip(t *testing.T) {
	e := newEnv(t)
	body := `{"theme":"dark","tz":"local","ui.v1":{"cols":["time","level"]}}`
	if r := e.do("PUT", "/api/prefs", both, strings.NewReader(body)); r.StatusCode != 200 {
		t.Fatalf("PUT %d %s", r.StatusCode, readAll(r))
	}
	if r := e.do("PUT", "/api/prefs", auth{cookie: true}, strings.NewReader(body)); r.StatusCode != 401 {
		t.Errorf("PUT without token: %d", r.StatusCode)
	}
	var got struct {
		Prefs     map[string]json.RawMessage
		Persisted bool
	}
	json.NewDecoder(e.do("GET", "/api/prefs", auth{cookie: true}, nil).Body).Decode(&got)
	if string(got.Prefs["theme"]) != `"dark"` || !got.Persisted {
		t.Fatalf("GET %+v", got)
	}
	js := readAll(e.do("GET", "/api/prefs.js", auth{cookie: true}, nil))
	if !strings.Contains(js, `"theme":"dark"`) || !strings.Contains(js, "localStorage") {
		t.Errorf("prefs.js %q", js)
	}
	// rejected inputs
	big := `{"a":"` + strings.Repeat("x", maxPrefsBytes) + `"}`
	if r := e.do("PUT", "/api/prefs", both, strings.NewReader(big)); r.StatusCode != 413 {
		t.Errorf("oversize: %d", r.StatusCode)
	}
	if r := e.do("PUT", "/api/prefs", both, strings.NewReader(`[1,2]`)); r.StatusCode != 400 {
		t.Errorf("non-object: %d", r.StatusCode)
	}
	var many strings.Builder
	many.WriteString("{")
	for i := 0; i <= maxPrefsKeys; i++ {
		if i > 0 {
			many.WriteString(",")
		}
		fmt.Fprintf(&many, `"k%d":1`, i)
	}
	many.WriteString("}")
	if r := e.do("PUT", "/api/prefs", both, strings.NewReader(many.String())); r.StatusCode != 400 {
		t.Errorf("too many keys: %d", r.StatusCode)
	}
	// the earlier valid file is untouched by rejected writes
	json.NewDecoder(e.do("GET", "/api/prefs", auth{cookie: true}, nil).Body).Decode(&got)
	if string(got.Prefs["theme"]) != `"dark"` {
		t.Error("rejected write clobbered prefs.json")
	}
}

func TestPrefsJSEscapesScriptBreakout(t *testing.T) {
	e := newEnv(t)
	e.do("PUT", "/api/prefs", both, strings.NewReader(`{"x":"</script><script>alert(1)</script> "}`))
	js := readAll(e.do("GET", "/api/prefs.js", auth{cookie: true}, nil))
	if strings.Contains(js, "</script>") || strings.Contains(js, " ") {
		t.Errorf("unescaped payload in prefs.js: %q", js)
	}
}

func TestUploadLimits(t *testing.T) {
	e := newEnv(t)
	old := maxUploadBytes
	maxUploadBytes = 1024
	defer func() { maxUploadBytes = old }()
	r := e.do("POST", "/api/upload?name=big.evtx", both, bytes.NewReader(make([]byte, 4096)))
	if r.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("oversize upload: %d", r.StatusCode)
	}
	r = e.do("POST", "/api/upload?name=x.evtx", both, strings.NewReader("not an evtx file"))
	if r.StatusCode != 400 || !strings.Contains(readAll(r), "ElfFile") {
		t.Errorf("bad upload: %d", r.StatusCode)
	}
	if r := e.do("POST", "/api/upload?name=x.evtx", auth{cookie: true}, strings.NewReader("x")); r.StatusCode != 401 {
		t.Errorf("upload without token: %d", r.StatusCode)
	}
}

// addReady inserts an already-parsed log, as the parser would when it finishes.
func (e *testEnv) addReady(name string, evs []Event) *Log {
	l := e.srv.store.add(name, name, "file", 0)
	for i := range evs {
		evs[i].Log, evs[i].Seq, evs[i].RecordID = l.ID, uint32(i), uint64(i+1)
	}
	l.mu.Lock()
	l.Events, l.Status = evs, "ready"
	l.mu.Unlock()
	e.srv.store.version.Add(1)
	return l
}

func TestQueryLimitZeroAndExport(t *testing.T) {
	e := newEnv(t)
	evs := []Event{ev(0, 2, 7000, "SCM"), ev(1, 4, 6005, "EventLog")}
	evs[0].Message = "bad \x01 control & <chars> ￿ here"
	l := e.addReady("System.evtx", evs)
	q := fmt.Sprintf(`{"logs":[%d]}`, l.ID)
	var res struct {
		Qid     string
		Matched int
		Rows    []json.RawMessage
	}
	json.NewDecoder(e.do("POST", "/api/query?limit=0", both, strings.NewReader(q)).Body).Decode(&res)
	if res.Qid == "" || res.Matched != 2 || len(res.Rows) != 0 {
		t.Fatalf("limit=0: %+v", res)
	}
	json.NewDecoder(e.do("POST", "/api/query", both, strings.NewReader(q)).Body).Decode(&res)
	if len(res.Rows) != 2 {
		t.Errorf("default limit returned %d rows", len(res.Rows))
	}
	for _, f := range []string{"csv", "json", "xml"} {
		r := e.do("GET", "/api/export?format="+f+"&qid="+res.Qid, auth{cookie: true}, nil)
		if r.StatusCode != 200 {
			t.Errorf("export %s: %d", f, r.StatusCode)
		}
	}
	if r := e.do("GET", "/api/rows?qid=nope", auth{cookie: true}, nil); r.StatusCode != 410 {
		t.Errorf("unknown qid: %d", r.StatusCode)
	}
}

func TestRenderedXMLIsWellFormed(t *testing.T) {
	e := &Event{Message: "a\x00b\x07c & <d> ￾￿ ok", Level: 2}
	x := withRendering("<Event xmlns='http://schemas.microsoft.com/win/2004/08/events/event'><System/></Event>", e)
	if err := xml.Unmarshal([]byte(x), new(struct{ XMLName xml.Name })); err != nil {
		t.Fatalf("not well-formed: %v\n%s", err, x)
	}
	if !strings.Contains(x, "abc &amp; &lt;d&gt;") {
		t.Errorf("text lost: %s", x)
	}
	if got := xmlClean("ok\tline\nend\r"); got != "ok\tline\nend\r" {
		t.Errorf("valid whitespace stripped: %q", got)
	}
	if got := xmlClean("bad\xffbyte"); got != "badbyte" {
		t.Errorf("invalid UTF-8 kept: %q", got)
	}
}

// Run with -race: the event endpoint must not read Events while a parser
// swaps the slice in.
func TestEventEndpointRace(t *testing.T) {
	e := newEnv(t)
	l := e.srv.store.add("live", "live", "file", 0)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			evs := make([]Event, 10)
			l.mu.Lock()
			l.Events = evs
			l.mu.Unlock()
		}
	}()
	for i := 0; i < 50; i++ {
		e.do("GET", fmt.Sprintf("/api/event?log=%d&seq=3", l.ID), auth{cookie: true}, nil)
	}
	wg.Wait()
	if r := e.do("GET", fmt.Sprintf("/api/event?log=%d&seq=99", l.ID), auth{cookie: true}, nil); r.StatusCode != 404 {
		t.Errorf("out of range: %d", r.StatusCode)
	}
}

// An export whose result was evicted is recomputed from the query sent along,
// so a browser download never contains an error page.
func TestExportRecomputesEvictedResult(t *testing.T) {
	e := newEnv(t)
	l := e.addReady("System.evtx", []Event{ev(0, 2, 7000, "SCM"), ev(1, 4, 6005, "EventLog")})
	q := fmt.Sprintf(`{"logs":[%d],"eventIds":"7000"}`, l.ID)
	r := e.do("GET", "/api/export?format=csv&qid=gone&q="+url.QueryEscape(q), auth{cookie: true}, nil)
	body := readAll(r)
	if r.StatusCode != 200 || !strings.Contains(body, "7000") || strings.Contains(body, "6005") {
		t.Fatalf("status %d body %q", r.StatusCode, body)
	}
	if r := e.do("GET", "/api/export?format=csv&qid=gone", auth{cookie: true}, nil); r.StatusCode != 410 {
		t.Errorf("without q: %d", r.StatusCode)
	}
}

// A log number too big for the ID type must match nothing. It used to wrap
// round, so 65537 closed or renamed log 1.
func TestOutOfRangeLogIDMatchesNothing(t *testing.T) {
	e := newEnv(t)
	l := e.addReady("first", []Event{{EventID: 1, Level: 4}})
	wrapped := fmt.Sprint(int(l.ID) + 1<<16)
	for _, id := range []string{wrapped, "-1", "x", ""} {
		e.do("POST", "/api/remove?id="+id, both, nil)
		e.do("POST", "/api/rename?id="+id+"&name=changed", both, nil)
		if r := e.do("GET", "/api/event?log="+id+"&seq=0", both, nil); r.StatusCode != 404 {
			t.Errorf("event of log %q: status %d, want 404", id, r.StatusCode)
		}
	}
	got := e.srv.store.Get(l.ID)
	if got == nil || got.Name != "first" {
		t.Fatalf("log 1 was changed by a request for another number: %+v", got)
	}
	if r := e.do("GET", fmt.Sprintf("/api/event?log=%d&seq=0", l.ID), both, nil); r.StatusCode != 200 {
		t.Errorf("valid event: status %d", r.StatusCode)
	}
	if r := e.do("GET", fmt.Sprintf("/api/event?log=%d&seq=x", l.ID), both, nil); r.StatusCode != 404 {
		t.Errorf("invalid sequence number: status %d, want 404", r.StatusCode)
	}
}

// A level that does not fit must not turn into another one (258 became Error).
func TestOutOfRangeLevelIsNotAnotherLevel(t *testing.T) {
	const x = `<Event xmlns="http://schemas.microsoft.com/win/2004/08/events/event"><System><Provider Name="P"/><EventID>7</EventID><Level>%s</Level></System></Event>`
	for in, want := range map[string]uint8{"2": 2, "258": 0, "-254": 0} {
		var a, b Event
		if err := decodeEventXML(fmt.Sprintf(x, in), &a, newInterner()); err != nil {
			t.Fatal(err)
		}
		if err := decodeEventXMLStd(fmt.Sprintf(x, in), &b); err != nil {
			t.Fatal(err)
		}
		if a.Level != want || b.Level != want {
			t.Errorf("level %s read as %d and %d, want %d", in, a.Level, b.Level, want)
		}
	}
}
