// Copyright 2026 Khan Waseem
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"archive/zip"
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"evtxviewer/internal/binxml"
)

// Log is one loaded event log (a file or a live channel snapshot).
type Log struct {
	mu sync.RWMutex

	ID        uint16
	Name      string // display name (file name or channel)
	Source    string // original path / channel
	Kind      string // "file" | "channel"
	Size      int64
	Parser    string
	Messages  bool
	Status    string // queued | parsing | ready | error
	Progress  float64
	Error     string
	Note      string
	Bad       int
	ParseMs   int64
	Added     time.Time
	Events    []Event
	First     int64
	Last      int64
	Levels    [6]int
	AuditOK   int
	AuditFail int
	Channels  []string
	Computers []string
	Providers int

	cancel   atomic.Bool
	spill    *os.File
	spillW   *bufio.Writer
	spillOff int64
	spillMu  sync.Mutex
	tempFile string // uploaded copy to delete on close
}

// Store holds every log loaded in this session.
type Store struct {
	mu      sync.RWMutex
	logs    map[uint16]*Log
	order   []uint16
	nextID  uint16
	dir     string
	sem     chan struct{}
	version atomic.Int64 // bumps on any change (query cache invalidation)
}

func NewStore(dir string) *Store {
	return &Store{logs: map[uint16]*Log{}, nextID: 1, dir: dir, sem: make(chan struct{}, 2)}
}

func (s *Store) Get(id uint16) *Log {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.logs[id]
}

func (s *Store) List() []*Log {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Log, 0, len(s.order))
	for _, id := range s.order {
		out = append(out, s.logs[id])
	}
	return out
}

func (s *Store) add(name, source, kind string, size int64) *Log {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := &Log{ID: s.nextID, Name: name, Source: source, Kind: kind, Size: size, Status: "queued", Added: time.Now()}
	s.nextID++
	s.logs[l.ID] = l
	s.order = append(s.order, l.ID)
	s.version.Add(1)
	return l
}

func (s *Store) Remove(id uint16) bool {
	s.mu.Lock()
	l := s.logs[id]
	if l != nil {
		delete(s.logs, id)
		for i, v := range s.order {
			if v == id {
				s.order = append(s.order[:i], s.order[i+1:]...)
				break
			}
		}
	}
	s.mu.Unlock()
	if l == nil {
		return false
	}
	s.version.Add(1)
	l.cancel.Store(true)
	go func() {
		// wait for parse to stop before releasing files
		for i := 0; i < 600; i++ {
			l.mu.RLock()
			st := l.Status
			l.mu.RUnlock()
			if st != "parsing" && st != "queued" {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		l.closeFiles()
	}()
	return true
}

func (l *Log) closeFiles() {
	l.spillMu.Lock()
	if l.spill != nil {
		name := l.spill.Name()
		l.spill.Close()
		os.Remove(name)
		l.spill = nil
	}
	l.spillMu.Unlock()
	if l.tempFile != "" {
		os.Remove(l.tempFile)
	}
}

func (s *Store) CloseAll() {
	for _, l := range s.List() {
		l.cancel.Store(true)
		l.closeFiles()
	}
}

// XML returns the raw event XML from the spill file.
func (l *Log) XML(e *Event) string {
	l.spillMu.Lock()
	defer l.spillMu.Unlock()
	if l.spill == nil || e.xmlLen <= 0 {
		return ""
	}
	if l.spillW != nil {
		l.spillW.Flush()
	}
	b := make([]byte, e.xmlLen)
	if _, err := l.spill.ReadAt(b, e.xmlOff); err != nil && err != io.EOF {
		return ""
	}
	return xmlClean(string(b))
}

func (l *Log) writeSpill(x string) (int64, int32) {
	l.spillMu.Lock()
	defer l.spillMu.Unlock()
	if l.spillW == nil {
		return 0, 0
	}
	off := l.spillOff
	n, _ := l.spillW.WriteString(x)
	l.spillOff += int64(n)
	return off, int32(n)
}

// ---------------------------------------------------------------------
// ingestion

type OpenOptions struct {
	Parser   string // auto | api | builtin
	Messages bool
	Max      int
}

// AddFile registers an .evtx (or .zip of .evtx files) and parses it in the
// background. Returns the created logs.
// Resource limits for untrusted input (variables so tests can lower them).
var (
	maxUploadBytes   int64 = 8 << 30 // one uploaded file (.evtx or .zip)
	maxZipEntries          = 256     // .evtx members taken from one zip
	maxZipEntryBytes int64 = 4 << 30 // one extracted member
	maxZipTotalBytes int64 = 8 << 30 // all members of one zip together
)

var errTooLarge = errors.New("too large")

func (s *Store) AddFile(path, display string, temp bool, opt OpenOptions) ([]*Log, error) {
	return s.addFile(path, display, temp, opt, true)
}

// addFile opens one .evtx (or, when allowZip, a .zip of them). Members of a
// zip are added with allowZip=false so a zip disguised as .evtx inside a zip
// cannot recurse.
func (s *Store) addFile(path, display string, temp bool, opt OpenOptions, allowZip bool) ([]*Log, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	head := make([]byte, 8)
	n, _ := io.ReadFull(f, head)
	st, _ := f.Stat()
	f.Close()
	if n >= 4 && string(head[:4]) == "PK\x03\x04" {
		if allowZip {
			return s.addZip(path, display, temp, opt)
		}
		if temp {
			os.Remove(path)
		}
		return nil, fmt.Errorf("%s: nested zip archives are not supported", display)
	}
	if n < 8 || string(head) != "ElfFile\x00" {
		if temp {
			os.Remove(path)
		}
		return nil, fmt.Errorf("%s is not an EVTX file (missing ElfFile signature)", display)
	}
	l := s.add(display, path, "file", st.Size())
	if temp {
		l.tempFile = path
	}
	go s.parse(l, opt)
	return []*Log{l}, nil
}

// addZip extracts the .evtx members of a zip into the session folder. Only
// the base name of a member is used for display and a random temp name for
// the file, so member paths ("../../x") can never escape the folder. Sizes
// are capped per member and in total, using both the declared size and a
// hard read limit, so a zip bomb cannot fill the disk.
func (s *Store) addZip(path, display string, temp bool, opt OpenOptions) ([]*Log, error) {
	if temp {
		defer os.Remove(path)
	}
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("%s: cannot open zip: %v", display, err)
	}
	defer zr.Close()
	var out []*Log
	var total int64
	var skipped []string
	taken := 0
	for _, zf := range zr.File {
		if zf.FileInfo().IsDir() || !strings.EqualFold(filepath.Ext(zf.Name), ".evtx") {
			continue
		}
		base := filepath.Base(strings.ReplaceAll(zf.Name, "\\", "/"))
		if taken >= maxZipEntries {
			skipped = append(skipped, fmt.Sprintf("more than %d .evtx files – the rest were skipped", maxZipEntries))
			break
		}
		if zf.UncompressedSize64 > uint64(maxZipEntryBytes) || total+int64(zf.UncompressedSize64) > maxZipTotalBytes {
			skipped = append(skipped, base+" (too large)")
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			skipped = append(skipped, base+" ("+err.Error()+")")
			continue
		}
		tmp, err := os.CreateTemp(s.dir, "zip-*.evtx")
		if err != nil {
			rc.Close()
			return out, err
		}
		limit := maxZipEntryBytes
		if rest := maxZipTotalBytes - total; rest < limit {
			limit = rest
		}
		n, err := io.Copy(tmp, io.LimitReader(rc, limit+1))
		rc.Close()
		tmp.Close()
		if err == nil && n > limit {
			err = errTooLarge
		}
		if err != nil {
			os.Remove(tmp.Name())
			skipped = append(skipped, base+" ("+err.Error()+")")
			if err == errTooLarge {
				total += n
			}
			continue
		}
		total += n
		taken++
		ls, err := s.addFile(tmp.Name(), base, true, opt, false)
		if err != nil {
			skipped = append(skipped, err.Error())
			continue
		}
		out = append(out, ls...)
	}
	if len(out) == 0 {
		if len(skipped) > 0 {
			return nil, fmt.Errorf("%s: no usable .evtx files (%s)", display, strings.Join(skipped, "; "))
		}
		return nil, fmt.Errorf("%s contains no .evtx files", display)
	}
	return out, nil
}

// AddChannel snapshots a live channel from this computer (Windows only).
func (s *Store) AddChannel(channel string, opt OpenOptions) (*Log, error) {
	if !apiAvailable() {
		return nil, errors.New("reading live channels requires Windows")
	}
	name := channel
	if opt.Max > 0 {
		name = fmt.Sprintf("%s (latest %d)", channel, opt.Max)
	}
	l := s.add(name, channel, "channel", 0)
	opt.Parser = "api"
	go s.parse(l, opt)
	return l, nil
}

func (s *Store) parse(l *Log, opt OpenOptions) {
	s.sem <- struct{}{}
	defer func() { <-s.sem }()
	defer s.version.Add(1)
	if l.cancel.Load() {
		l.setStatus("error", "cancelled")
		return
	}
	l.mu.Lock()
	l.Status = "parsing"
	l.Messages = opt.Messages
	l.mu.Unlock()

	sp, err := os.CreateTemp(s.dir, fmt.Sprintf("log%d-*.xml", l.ID))
	if err != nil {
		l.setStatus("error", "cannot create temp file: "+err.Error())
		return
	}
	l.spillMu.Lock()
	l.spill = sp
	l.spillW = bufio.NewWriterSize(sp, 1<<20)
	l.spillOff = 0
	l.spillMu.Unlock()

	t0 := time.Now()
	type rec struct {
		seq int
		e   Event
	}
	var mu sync.Mutex
	var recs []rec
	var decodeErr int64
	in := newInterner()
	add := func(seq int, x, msg string) {
		var e Event
		if err := decodeEventXML(x, &e, in); err != nil {
			atomic.AddInt64(&decodeErr, 1)
			return
		}
		if msg != "" {
			e.Message = msg
		}
		e.xmlOff, e.xmlLen = l.writeSpill(x)
		mu.Lock()
		recs = append(recs, rec{seq, e})
		mu.Unlock()
	}

	useAPI := apiAvailable() && opt.Parser != "builtin"
	var apiErr error
	parserName := ""
	if useAPI {
		parserName = apiName()
		apiErr = readWithAPI(l.Source, l.Kind == "channel", opt.Max, opt.Messages, add,
			func(done int, total uint64) {
				if total > 0 {
					l.setProgress(float64(done) / float64(total))
				}
			}, &l.cancel)
		if apiErr != nil && l.Kind == "channel" {
			l.setStatus("error", apiErr.Error())
			return
		}
	}
	if !useAPI || (apiErr != nil && opt.Parser != "api") {
		if apiErr != nil {
			l.mu.Lock()
			l.Note = "Windows API refused this file (" + apiErr.Error() + "); used the built-in parser instead."
			l.mu.Unlock()
		}
		mu.Lock()
		recs = recs[:0]
		mu.Unlock()
		parserName = "Built-in BinXML parser"
		if info, err := binxml.Stat(l.Source); err == nil && info.Dirty {
			l.mu.Lock()
			if l.Note == "" {
				l.Note = "File header is marked dirty (log was copied while in use); all chunks were scanned."
			}
			l.mu.Unlock()
		}
		var seqCounter int64
		bad, err := binxml.ParseFile(l.Source, runtime.NumCPU(), func(r binxml.Record) {
			add(int(atomic.AddInt64(&seqCounter, 1)), r.XML, "")
		}, func(done, total int) { l.setProgress(float64(done) / float64(total)) }, &l.cancel)
		if err != nil {
			l.setStatus("error", err.Error())
			return
		}
		l.mu.Lock()
		l.Bad = bad
		l.mu.Unlock()
	} else if apiErr != nil {
		l.setStatus("error", apiErr.Error())
		return
	}
	if l.cancel.Load() {
		l.setStatus("error", "cancelled")
		return
	}

	l.spillMu.Lock()
	if l.spillW != nil {
		l.spillW.Flush()
	}
	l.spillMu.Unlock()

	// stable file order: by record id (falls back to arrival sequence)
	sort.Slice(recs, func(i, j int) bool {
		a, b := &recs[i].e, &recs[j].e
		if a.RecordID != b.RecordID {
			return a.RecordID < b.RecordID
		}
		return recs[i].seq < recs[j].seq
	})
	evs := make([]Event, len(recs))
	// (recs is released right after the copy below)
	chans := map[string]int{}
	comps := map[string]int{}
	provs := map[string]struct{}{}
	var first, last int64
	var levels [6]int
	aok, afail := 0, 0
	for i := range recs {
		e := recs[i].e
		e.Log = l.ID
		e.Seq = uint32(i)
		evs[i] = e
		if e.TimeNs != 0 {
			if first == 0 || e.TimeNs < first {
				first = e.TimeNs
			}
			if e.TimeNs > last {
				last = e.TimeNs
			}
		}
		levels[levelBucket(e.Level)]++
		switch e.Audit {
		case 1:
			aok++
		case 2:
			afail++
		}
		chans[e.Channel]++
		comps[e.Computer]++
		provs[e.Provider] = struct{}{}
	}
	recs = nil
	l.mu.Lock()
	l.Events = evs
	l.First, l.Last = first, last
	l.Levels = levels
	l.AuditOK, l.AuditFail = aok, afail
	l.Channels = topKeys(chans, 5)
	l.Computers = topKeys(comps, 5)
	l.Providers = len(provs)
	l.Parser = parserName
	l.Bad += int(decodeErr)
	l.ParseMs = time.Since(t0).Milliseconds()
	l.Progress = 1
	l.Status = "ready"
	s.version.Add(1) // invalidate cached query results before anyone can see "ready"
	l.mu.Unlock()
	debug.FreeOSMemory()
}

func topKeys(m map[string]int, n int) []string {
	type kv struct {
		k string
		v int
	}
	var a []kv
	for k, v := range m {
		if k != "" {
			a = append(a, kv{k, v})
		}
	}
	sort.Slice(a, func(i, j int) bool { return a[i].v > a[j].v })
	var out []string
	for i := 0; i < len(a) && i < n; i++ {
		out = append(out, a[i].k)
	}
	return out
}

func (l *Log) setStatus(st, msg string) {
	l.mu.Lock()
	l.Status = st
	l.Error = msg
	l.mu.Unlock()
}

func (l *Log) setProgress(p float64) {
	l.mu.Lock()
	if p > 1 {
		p = 1
	}
	l.Progress = p
	l.mu.Unlock()
}
