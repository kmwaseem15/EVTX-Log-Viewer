// Copyright 2026 Khan Waseem
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bufio"
	"embed"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

//go:embed web
var webFS embed.FS

type Server struct {
	store    *Store
	cache    *resultCache
	token    string // launch key (cookie value)
	csrf     string // per-launch token sent as X-Session-Key
	csp      string
	prefs    *prefStore
	port     int
	started  time.Time
	shutdown func()

	chOnce sync.Once
	chList []string

	// browser presence (Server-Sent Events) for idle shutdown
	clientsMu sync.Mutex
	clients   int
	lastSeen  time.Time
	everSeen  bool
	idleExit  time.Duration
}

// hEvents keeps one long-lived Server-Sent Events stream per open tab. Unlike
// timers, these streams are not throttled in background tabs, and they close
// immediately when the tab is closed, so the EXE knows when nobody is using it.
func (s *Server) hEvents(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		httpErr(w, 500, "streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	s.clientsMu.Lock()
	s.clients++
	s.everSeen = true
	s.clientsMu.Unlock()
	defer func() {
		s.clientsMu.Lock()
		s.clients--
		s.lastSeen = time.Now()
		s.clientsMu.Unlock()
	}()
	fmt.Fprint(w, "retry: 3000\n: hello\n\n")
	fl.Flush()
	t := time.NewTicker(20 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-t.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			fl.Flush()
		}
	}
}

// watchClients stops the server once no tab has been connected for idleExit
// (and, if no tab ever connected, 5 minutes after start).
func (s *Server) watchClients() {
	if s.idleExit <= 0 {
		return
	}
	for range time.Tick(5 * time.Second) {
		s.clientsMu.Lock()
		n, ever, last := s.clients, s.everSeen, s.lastSeen
		s.clientsMu.Unlock()
		if n > 0 {
			continue
		}
		if !ever && time.Since(s.started) > 5*time.Minute {
			s.shutdown()
			return
		}
		if ever && time.Since(last) > s.idleExit {
			s.shutdown()
			return
		}
	}
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	sub, _ := fs.Sub(webFS, "web")
	static := http.FileServer(http.FS(sub))
	if s.csp == "" {
		s.csp = buildCSP(sub)
	}
	mux.Handle("/", s.sessionExchange(s.noCache(static)))

	api := http.NewServeMux()
	api.HandleFunc("/api/session", s.hSession)
	api.HandleFunc("/api/prefs", s.hPrefs)
	api.HandleFunc("/api/prefs.js", s.hPrefsJS)
	api.HandleFunc("/api/info", s.hInfo)
	api.HandleFunc("/api/logs", s.hLogs)
	api.HandleFunc("/api/upload", s.hUpload)
	api.HandleFunc("/api/open", s.hOpenPath)
	api.HandleFunc("/api/channel", s.hChannel)
	api.HandleFunc("/api/channels", s.hChannels)
	api.HandleFunc("/api/remove", s.hRemove)
	api.HandleFunc("/api/rename", s.hRename)
	api.HandleFunc("/api/reset", s.hReset)
	api.HandleFunc("/api/query", s.hQuery)
	api.HandleFunc("/api/rows", s.hRows)
	api.HandleFunc("/api/event", s.hEvent)
	api.HandleFunc("/api/export", s.hExport)
	api.HandleFunc("/api/shutdown", s.hShutdown)
	api.HandleFunc("/api/events", s.hEvents)
	mux.Handle("/api/session", s.apiHeaders(api)) // cookie-only, checked in hSession
	mux.Handle("/api/", s.apiHeaders(s.guard(api)))
	return s.hostCheck(mux)
}

func (s *Server) noCache(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", s.csp)
		h.ServeHTTP(w, r)
	})
}

func (s *Server) apiHeaders(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		h.ServeHTTP(w, r)
	})
}

// hostCheck defeats DNS-rebinding: only loopback host names are served.
func (s *Server) hostCheck(h http.Handler) http.Handler {
	ok := map[string]bool{
		fmt.Sprintf("127.0.0.1:%d", s.port): true,
		fmt.Sprintf("localhost:%d", s.port): true,
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !ok[strings.ToLower(r.Host)] {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		h.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.Encode(v)
}

func httpErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

// ---------------------------------------------------------------------

func (s *Server) hInfo(w http.ResponseWriter, r *http.Request) {
	host, _ := os.Hostname()
	writeJSON(w, map[string]any{
		"version":      appVersion,
		"os":           runtime.GOOS + "/" + runtime.GOARCH,
		"host":         host,
		"apiAvailable": apiAvailable(),
		"apiName":      apiName(),
		"admin":        isAdmin(),
		"port":         s.port,
		"pid":          os.Getpid(),
		"started":      s.started.UnixMilli(),
		"cpus":         runtime.NumCPU(),
	})
}

type logJSON struct {
	ID        uint16   `json:"id"`
	Name      string   `json:"name"`
	Source    string   `json:"source"`
	Kind      string   `json:"kind"`
	Size      int64    `json:"size"`
	Parser    string   `json:"parser"`
	Messages  bool     `json:"messages"`
	Status    string   `json:"status"`
	Progress  float64  `json:"progress"`
	Error     string   `json:"error,omitempty"`
	Note      string   `json:"note,omitempty"`
	Bad       int      `json:"bad"`
	ParseMs   int64    `json:"parseMs"`
	Count     int      `json:"count"`
	First     int64    `json:"first"`
	Last      int64    `json:"last"`
	Levels    [6]int   `json:"levels"`
	AuditOK   int      `json:"auditOk"`
	AuditFail int      `json:"auditFail"`
	Channels  []string `json:"channels"`
	Computers []string `json:"computers"`
	Providers int      `json:"providers"`
}

func toJSON(l *Log) logJSON {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return logJSON{ID: l.ID, Name: l.Name, Source: l.Source, Kind: l.Kind, Size: l.Size, Parser: l.Parser,
		Messages: l.Messages, Status: l.Status, Progress: l.Progress, Error: l.Error, Note: l.Note, Bad: l.Bad,
		ParseMs: l.ParseMs, Count: len(l.Events), First: l.First / 1e6, Last: l.Last / 1e6, Levels: l.Levels,
		AuditOK: l.AuditOK, AuditFail: l.AuditFail, Channels: l.Channels, Computers: l.Computers, Providers: l.Providers}
}

func (s *Server) hLogs(w http.ResponseWriter, r *http.Request) {
	out := []logJSON{}
	for _, l := range s.store.List() {
		out = append(out, toJSON(l))
	}
	writeJSON(w, out)
}

func optsFrom(r *http.Request) OpenOptions {
	q := r.URL.Query()
	o := OpenOptions{Parser: q.Get("parser"), Messages: q.Get("messages") != "0"}
	if o.Parser == "" {
		o.Parser = "auto"
	}
	o.Max, _ = strconv.Atoi(q.Get("max"))
	return o
}

func (s *Server) hUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpErr(w, 405, "POST required")
		return
	}
	name := filepath.Base(strings.ReplaceAll(r.URL.Query().Get("name"), "\\", "/"))
	if name == "" || name == "." || name == "/" {
		name = "upload.evtx"
	}
	if r.ContentLength > maxUploadBytes {
		httpErr(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("%s is larger than the %d GB upload limit – use Open path instead", name, maxUploadBytes>>30))
		return
	}
	tmp, err := os.CreateTemp(s.store.dir, "upload-*"+filepath.Ext(name))
	if err != nil {
		httpErr(w, 500, err.Error())
		return
	}
	_, err = io.Copy(tmp, http.MaxBytesReader(w, r.Body, maxUploadBytes))
	tmp.Close()
	if err != nil {
		os.Remove(tmp.Name())
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			httpErr(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("%s is larger than the %d GB upload limit – use Open path instead", name, maxUploadBytes>>30))
			return
		}
		httpErr(w, 500, "upload interrupted: "+err.Error())
		return
	}
	logs, err := s.store.AddFile(tmp.Name(), name, true, optsFrom(r))
	if err != nil {
		httpErr(w, 400, err.Error())
		return
	}
	s.cache.clear()
	var ids []uint16
	for _, l := range logs {
		ids = append(ids, l.ID)
	}
	writeJSON(w, map[string]any{"ids": ids})
}

// evtxInDir lists the .evtx files directly inside a folder.
func evtxInDir(dir string) []string {
	var paths []string
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".evtx") {
			paths = append(paths, filepath.Join(dir, e.Name()))
		}
	}
	return paths
}

func (s *Server) hOpenPath(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Path) == "" {
		httpErr(w, 400, "path required")
		return
	}
	p := strings.Trim(strings.TrimSpace(body.Path), "\"")
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	st, err := os.Stat(p)
	if err != nil {
		httpErr(w, 400, "cannot open: "+err.Error())
		return
	}
	var paths []string
	if st.IsDir() {
		paths = evtxInDir(p)
		if len(paths) == 0 {
			httpErr(w, 400, "no .evtx files in that folder")
			return
		}
	} else {
		paths = []string{p}
	}
	var ids []uint16
	var errs []string
	for _, fp := range paths {
		logs, err := s.store.AddFile(fp, filepath.Base(fp), false, optsFrom(r))
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		for _, l := range logs {
			ids = append(ids, l.ID)
		}
	}
	s.cache.clear()
	if len(ids) == 0 {
		httpErr(w, 400, strings.Join(errs, "; "))
		return
	}
	writeJSON(w, map[string]any{"ids": ids, "errors": errs})
}

func (s *Server) hChannel(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Channel  string `json:"channel"`
		Max      int    `json:"max"`
		Messages bool   `json:"messages"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Channel) == "" {
		httpErr(w, 400, "channel required")
		return
	}
	l, err := s.store.AddChannel(strings.TrimSpace(body.Channel), OpenOptions{Messages: body.Messages, Max: body.Max})
	if err != nil {
		httpErr(w, 400, err.Error())
		return
	}
	s.cache.clear()
	writeJSON(w, map[string]any{"ids": []uint16{l.ID}})
}

func (s *Server) hChannels(w http.ResponseWriter, r *http.Request) {
	s.chOnce.Do(func() { s.chList = listChannels() })
	writeJSON(w, map[string]any{"channels": s.chList, "available": apiAvailable(), "admin": isAdmin()})
}

// logID reads a log number from a request. Anything that is not a valid number
// gives 0, which no log has, so an out-of-range value can never wrap round to
// another log.
func logID(v string) uint16 {
	n, err := strconv.ParseUint(v, 10, 16)
	if err != nil {
		return 0
	}
	return uint16(n)
}

func (s *Server) hRemove(w http.ResponseWriter, r *http.Request) {
	s.store.Remove(logID(r.URL.Query().Get("id")))
	s.cache.clear()
	writeJSON(w, map[string]bool{"ok": true})
}

// hReset closes every log (memory, spill files, uploaded copies) but keeps the server running.
func (s *Server) hReset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpErr(w, 405, "POST required")
		return
	}
	n := 0
	for _, l := range s.store.List() {
		if s.store.Remove(l.ID) {
			n++
		}
	}
	s.cache.clear()
	go func() { time.Sleep(time.Second); debug.FreeOSMemory() }()
	writeJSON(w, map[string]any{"ok": true, "removed": n})
}

func (s *Server) hRename(w http.ResponseWriter, r *http.Request) {
	id := logID(r.URL.Query().Get("id"))
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if l := s.store.Get(id); l != nil && name != "" {
		l.mu.Lock()
		l.Name = name
		l.mu.Unlock()
	}
	writeJSON(w, map[string]bool{"ok": true})
}

// ---------------------------------------------------------------------
// query & rows

type rowJSON struct {
	L  uint16  `json:"l"`
	S  uint32  `json:"s"`
	T  string  `json:"t"`
	Ms float64 `json:"ms"`
	Lv uint8   `json:"lv"`
	A  uint8   `json:"a,omitempty"`
	ID uint32  `json:"id"`
	P  string  `json:"p"`
	C  string  `json:"c"`
	Ch string  `json:"ch"`
	U  string  `json:"u,omitempty"`
	R  uint64  `json:"r"`
	Tk string  `json:"tk,omitempty"`
	Op string  `json:"op,omitempty"`
	M  string  `json:"m"`
}

func toRow(e *Event) rowJSON {
	return rowJSON{L: e.Log, S: e.Seq, T: e.TimeString(), Ms: float64(e.TimeNs) / 1e6, Lv: e.Level, A: e.Audit,
		ID: e.EventID, P: e.Provider, C: e.Computer, Ch: e.Channel, U: e.UserID, R: e.RecordID,
		Tk: e.Task, Op: e.Opcode, M: e.preview(360)}
}

func (s *Server) readyLogs(ids []uint16) ([]*Log, []uint16) {
	var logs []*Log
	var pending []uint16
	for _, id := range ids {
		l := s.store.Get(id)
		if l == nil {
			continue
		}
		l.mu.RLock()
		st := l.Status
		l.mu.RUnlock()
		if st == "ready" {
			logs = append(logs, l)
		} else if st == "parsing" || st == "queued" {
			pending = append(pending, id)
		}
	}
	return logs, pending
}

// result runs a query over the logs that are ready, or returns the cached
// result. The cache key includes the exact set of ready logs, so a merged view
// is recomputed as soon as another source finishes. res is nil when none of
// the requested logs is ready yet.
func (s *Server) result(q *Query) (res *Result, pending []uint16, err error) {
	logs, pending := s.readyLogs(q.Logs)
	if len(logs) == 0 {
		return nil, pending, nil
	}
	readyIDs := make([]uint16, 0, len(logs))
	for _, l := range logs {
		readyIDs = append(readyIDs, l.ID)
	}
	key := q.key() + fmt.Sprint(s.store.version.Load(), readyIDs)
	if res = s.cache.lookup(key); res != nil {
		return res, pending, nil
	}
	if res, err = run(q, logs); err != nil {
		return nil, pending, err
	}
	s.cache.put(key, res)
	return res, pending, nil
}

func (s *Server) hQuery(w http.ResponseWriter, r *http.Request) {
	var q Query
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
		httpErr(w, 400, "bad query: "+err.Error())
		return
	}
	// limit=0 runs (or reuses) the query without returning rows – the client
	// uses it to get a fresh result id before an export or copy.
	limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil || limit < 0 || limit > 2000 {
		limit = 300
	}
	res, pending, err := s.result(&q)
	if err != nil {
		httpErr(w, 400, err.Error())
		return
	}
	if res == nil {
		writeJSON(w, map[string]any{"qid": "", "matched": 0, "total": 0, "rows": []rowJSON{}, "pending": pending})
		return
	}
	focus := -1
	if fl := r.URL.Query().Get("focusLog"); fl != "" {
		lid, _ := strconv.Atoi(fl)
		seq, _ := strconv.Atoi(r.URL.Query().Get("focusSeq"))
		for i, rf := range res.Refs {
			if int(rf.log.ID) == lid && int(rf.i) == seq {
				focus = i
				break
			}
		}
	}
	start := 0
	if focus > limit/2 {
		start = (focus - limit/2) / 200 * 200 // page aligned (client page size 200)
	}
	rows := make([]rowJSON, 0, limit)
	for i := start; i < start+limit && i < len(res.Refs); i++ {
		rows = append(rows, toRow(res.Refs[i].ev()))
	}
	writeJSON(w, map[string]any{
		"focus": focus, "offset": start,
		"qid": res.ID, "matched": len(res.Refs), "total": res.Total, "stats": res.Stats,
		"rows": rows, "ms": float64(res.Elapsed.Microseconds()) / 1000, "pending": pending,
	})
}

func (s *Server) hRows(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	res := s.cache.get(q.Get("qid"))
	if res == nil {
		httpErr(w, 410, "result expired")
		return
	}
	off, _ := strconv.Atoi(q.Get("offset"))
	off = max(off, 0)
	lim, _ := strconv.Atoi(q.Get("limit"))
	if lim <= 0 || lim > 5000 {
		lim = 500
	}
	rows := make([]rowJSON, 0, lim)
	for i := off; i < off+lim && i < len(res.Refs); i++ {
		rows = append(rows, toRow(res.Refs[i].ev()))
	}
	writeJSON(w, map[string]any{"offset": off, "rows": rows})
}

func (s *Server) hEvent(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	seq, err := strconv.Atoi(q.Get("seq"))
	if err != nil {
		seq = -1
	}
	l := s.store.Get(logID(q.Get("log")))
	if l == nil {
		httpErr(w, 404, "event not found")
		return
	}
	// Events is replaced wholesale when parsing finishes, so read the slice
	// header under the lock; the elements themselves are immutable afterwards.
	l.mu.RLock()
	evs, name := l.Events, l.Name
	l.mu.RUnlock()
	if seq < 0 || seq >= len(evs) {
		httpErr(w, 404, "event not found")
		return
	}
	e := &evs[seq]
	data := e.Data
	if data == nil {
		data = []KV{}
	}
	writeJSON(w, map[string]any{
		"log": e.Log, "seq": e.Seq, "logName": name, "time": e.TimeString(), "ms": float64(e.TimeNs) / 1e6,
		"level": e.Level, "levelName": e.LevelName(), "audit": e.AuditName(), "eventId": e.EventID,
		"recordId": e.RecordID, "provider": e.Provider, "computer": e.Computer, "channel": e.Channel,
		"userId": e.UserID, "keywords": e.Keywords, "task": e.Task, "opcode": e.Opcode, "version": e.Version,
		"processId": e.ProcessID, "threadId": e.ThreadID, "activityId": e.Activity,
		"data": data, "eventData": e.dataSummary(), "message": e.Message, "xml": l.XML(e),
	})
}

// ---------------------------------------------------------------------
// export

var xmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// xmlEsc escapes text content and drops characters that XML 1.0 forbids
// (C0 controls other than tab/CR/LF, U+FFFE/U+FFFF, lone surrogates), which
// some providers leave in insertion strings and which make the export
// unparseable.
func xmlEsc(s string) string { return xmlEscaper.Replace(xmlClean(s)) }

func xmlValid(r rune) bool {
	return r == 0x9 || r == 0xA || r == 0xD ||
		(r >= 0x20 && r <= 0xD7FF) || (r >= 0xE000 && r <= 0xFFFD) || (r >= 0x10000 && r <= 0x10FFFF)
}

func xmlClean(s string) string {
	ok := true
	for _, r := range s {
		if !xmlValid(r) || r == utf8.RuneError {
			ok = false
			break
		}
	}
	if ok {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i, r := range s {
		if r == utf8.RuneError {
			if _, sz := utf8.DecodeRuneInString(s[i:]); sz == 1 {
				continue // invalid byte
			}
		}
		if xmlValid(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// withRendering appends a RenderingInfo block carrying the rendered message,
// mirroring Event Viewer's "Save as XML" output.
func withRendering(x string, e *Event) string {
	if e.Message == "" {
		return x
	}
	ri := "<RenderingInfo Culture='en-US'><Message>" + xmlEsc(e.Message) + "</Message><Level>" + e.LevelName() + "</Level>"
	if a := e.AuditName(); a != "" {
		ri += "<Keywords><Keyword>" + a + "</Keyword></Keywords>"
	}
	ri += "</RenderingInfo>"
	if i := strings.LastIndex(x, "</Event>"); i >= 0 {
		return x[:i] + ri + x[i:]
	}
	return x
}

func (s *Server) hExport(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	res := s.cache.get(q.Get("qid"))
	if res == nil && q.Get("q") != "" {
		// The result was evicted from the cache: recompute it from the query
		// the client sent along, so a download never contains an error page.
		var qq Query
		if err := json.Unmarshal([]byte(q.Get("q")), &qq); err != nil {
			httpErr(w, 400, "bad query: "+err.Error())
			return
		}
		var err error
		if res, _, err = s.result(&qq); err != nil {
			httpErr(w, 400, err.Error())
			return
		}
	}
	if res == nil {
		httpErr(w, 410, "result expired – re-run the query")
		return
	}
	format := q.Get("format")
	base := q.Get("name")
	if base == "" {
		base = "evtx-export"
	}
	base = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 32 {
			return '_'
		}
		return r
	}, base)
	inline := q.Get("inline") == "1"
	names := map[uint16]string{}
	for _, l := range res.Logs {
		l.mu.RLock()
		names[l.ID] = l.Name
		l.mu.RUnlock()
	}
	set := func(ct, ext string) {
		w.Header().Set("Content-Type", ct)
		if !inline {
			w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.%s"`, base, ext))
		}
	}
	bw := bufio.NewWriterSize(w, 1<<16)
	defer bw.Flush()
	switch format {
	case "csv":
		set("text/csv; charset=utf-8", "csv")
		bw.WriteString("\xef\xbb\xbf")
		cw := csv.NewWriter(bw)
		cw.UseCRLF = true
		cw.Write([]string{"Source", "Record ID", "Time (UTC)", "Level", "Audit", "Event ID", "Provider", "Task", "Opcode",
			"Computer", "Channel", "User ID", "Keywords", "Process ID", "Thread ID", "EventData", "Message"})
		for _, rf := range res.Refs {
			e := rf.ev()
			cw.Write([]string{names[e.Log], strconv.FormatUint(e.RecordID, 10), e.TimeString(), e.LevelName(), e.AuditName(),
				strconv.FormatUint(uint64(e.EventID), 10), e.Provider, e.Task, e.Opcode, e.Computer, e.Channel, e.UserID,
				e.Keywords, e.ProcessID, e.ThreadID, e.dataSummary(), e.Message})
		}
		cw.Flush()
	case "json":
		set("application/json; charset=utf-8", "json")
		bw.WriteString("[\n")
		enc := json.NewEncoder(bw)
		enc.SetEscapeHTML(false)
		for i, rf := range res.Refs {
			e := rf.ev()
			data := map[string]string{}
			for _, kv := range e.Data {
				data[kv.K] = kv.V
			}
			if i > 0 {
				bw.WriteString(",")
			}
			enc.Encode(map[string]any{
				"source": names[e.Log], "recordId": e.RecordID, "timeCreated": e.TimeString(), "level": e.LevelName(),
				"audit": e.AuditName(), "eventId": e.EventID, "provider": e.Provider, "task": e.Task, "opcode": e.Opcode,
				"computer": e.Computer, "channel": e.Channel, "userId": e.UserID, "keywords": e.Keywords,
				"processId": e.ProcessID, "threadId": e.ThreadID, "eventData": data, "message": e.Message,
				"xml": rf.log.XML(e),
			})
		}
		bw.WriteString("]\n")
	default: // xml
		set("application/xml; charset=utf-8", "xml")
		bw.WriteString("<?xml version=\"1.0\" encoding=\"utf-8\"?>\r\n<Events>\r\n")
		for _, rf := range res.Refs {
			e := rf.ev()
			bw.WriteString(withRendering(rf.log.XML(e), e))
			bw.WriteString("\r\n")
		}
		bw.WriteString("</Events>\r\n")
	}
}

func (s *Server) hShutdown(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]bool{"ok": true})
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	go func() {
		time.Sleep(300 * time.Millisecond)
		s.shutdown()
	}()
}
