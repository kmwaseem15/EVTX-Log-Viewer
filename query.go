// Copyright 2026 Khan Waseem
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Query is a filter + sort request against one or more logs. Sending several
// log ids produces the merged, timestamp-ordered view.
type Query struct {
	Logs     []uint16 `json:"logs"`
	Text     string   `json:"text"`
	EventIDs string   `json:"eventIds"`
	Levels   []int    `json:"levels"` // buckets 1..5
	Audit    string   `json:"audit"`  // "", success, failure
	Provider string   `json:"provider"`
	Computer string   `json:"computer"`
	Channel  string   `json:"channel"`
	User     string   `json:"user"`
	From     int64    `json:"from"` // unix ms, 0 = open
	To       int64    `json:"to"`
	Sort     string   `json:"sort"` // time|level|eventId|provider|record|source|computer
	Desc     bool     `json:"desc"`
	// Pins restricts the result to bookmarked events, as "log:seq" keys.
	// nil = no restriction; an empty list matches nothing.
	Pins []string `json:"pins,omitempty"`
	// PinsOnly marks that Pins is active even when the list is empty.
	PinsOnly bool `json:"pinsOnly,omitempty"`
}

const maxPins = 10000

type Result struct {
	ID      string
	Refs    []ref
	Total   int
	Stats   Stats
	Elapsed time.Duration
	Logs    []*Log
	At      time.Time
}

type ref struct {
	log *Log
	i   uint32
}

func (r ref) ev() *Event { return &r.log.Events[r.i] }

type Count struct {
	K string `json:"k"`
	N int    `json:"n"`
}

type Histogram struct {
	Start  int64      `json:"start"` // unix ms
	End    int64      `json:"end"`
	Bucket float64    `json:"bucket"`          // ms per bucket
	Series [4][]int32 `json:"series"`          // critical+error, warning, information, verbose
	Lanes  []Lane     `json:"lanes,omitempty"` // events per log, when several are merged
}

// Lane is one log's share of the histogram, bucket by bucket.
type Lane struct {
	Log uint16  `json:"log"`
	N   []int32 `json:"n"`
}

type Stats struct {
	Levels    [6]int    `json:"levels"`  // facet counts (level/audit filter not applied)
	MLevels   [6]int    `json:"mlevels"` // levels of matched events
	AuditOK   int       `json:"auditOk"`
	AuditFail int       `json:"auditFail"`
	TopIDs    []Count   `json:"topIds"`
	TopProv   []Count   `json:"topProviders"`
	TopComp   []Count   `json:"topComputers"`
	PerLog    []Count   `json:"perLog"`
	Hist      Histogram `json:"hist"`
}

// ---------------------------------------------------------------------
// compiled filters

type idRange struct{ lo, hi uint32 }

type idFilter struct {
	inc, exc []idRange
}

func parseIDs(s string) (*idFilter, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	f := &idFilter{}
	for _, tok := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == ' ' }) {
		neg := false
		if strings.HasPrefix(tok, "!") || strings.HasPrefix(tok, "-") {
			neg = true
			tok = tok[1:]
		}
		var r idRange
		if i := strings.Index(tok, "-"); i > 0 {
			lo, e1 := strconv.ParseUint(tok[:i], 10, 32)
			hi, e2 := strconv.ParseUint(tok[i+1:], 10, 32)
			if e1 != nil || e2 != nil || lo > hi {
				return nil, fmt.Errorf("invalid Event ID range %q", tok)
			}
			r = idRange{uint32(lo), uint32(hi)}
		} else {
			v, err := strconv.ParseUint(tok, 10, 32)
			if err != nil {
				return nil, fmt.Errorf("invalid Event ID %q (use numbers, ranges like 4600-4700, or !4688 to exclude)", tok)
			}
			r = idRange{uint32(v), uint32(v)}
		}
		if neg {
			f.exc = append(f.exc, r)
		} else {
			f.inc = append(f.inc, r)
		}
	}
	return f, nil
}

func (f *idFilter) match(id uint32) bool {
	for _, r := range f.exc {
		if id >= r.lo && id <= r.hi {
			return false
		}
	}
	if len(f.inc) == 0 {
		return true
	}
	for _, r := range f.inc {
		if id >= r.lo && id <= r.hi {
			return true
		}
	}
	return false
}

// listFilter: comma separated "contains" terms (OR); prefix ! or - excludes.
type listFilter struct {
	inc, exc []string
}

func parseList(s string) *listFilter {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	f := &listFilter{}
	for _, t := range strings.Split(s, ",") {
		t = strings.ToLower(strings.TrimSpace(t))
		if t == "" {
			continue
		}
		if t[0] == '!' || t[0] == '-' {
			if len(t) > 1 {
				f.exc = append(f.exc, t[1:])
			}
		} else {
			f.inc = append(f.inc, t)
		}
	}
	if len(f.inc) == 0 && len(f.exc) == 0 {
		return nil
	}
	return f
}

func (f *listFilter) match(v string) bool {
	for _, t := range f.exc {
		if containsFold(v, t) {
			return false
		}
	}
	if len(f.inc) == 0 {
		return true
	}
	for _, t := range f.inc {
		if containsFold(v, t) {
			return true
		}
	}
	return false
}

// text search: space separated terms are ANDed, "quoted phrases" are kept
// together, -term excludes.
type term struct {
	s     string
	neg   bool
	num   bool
	numV  uint64
	field string // optional field prefix (id:, provider:, user:, ...)
}

func parseText(s string) []term {
	var out []term
	var cur strings.Builder
	inQ := false
	flush := func() {
		t := cur.String()
		cur.Reset()
		if t == "" {
			return
		}
		tm := term{}
		if strings.HasPrefix(t, "-") && len(t) > 1 {
			tm.neg = true
			t = t[1:]
		}
		if i := strings.Index(t, ":"); i > 0 && i < len(t)-1 {
			f := strings.ToLower(t[:i])
			switch f {
			case "id", "provider", "computer", "channel", "user", "data", "msg", "message", "level", "task", "record":
				tm.field = f
				t = t[i+1:]
			}
		}
		tm.s = strings.ToLower(strings.Trim(t, "\""))
		if v, err := strconv.ParseUint(tm.s, 10, 64); err == nil {
			tm.num, tm.numV = true, v
		}
		if tm.s != "" {
			out = append(out, tm)
		}
	}
	for _, r := range s {
		switch {
		case r == '"':
			inQ = !inQ
		case unicode.IsSpace(r) && !inQ:
			flush()
		default:
			cur.WriteRune(r)
		}
	}
	flush()
	return out
}

func (t *term) matchEvent(e *Event) bool {
	s := t.s
	switch t.field {
	case "id":
		return t.num && uint64(e.EventID) == t.numV
	case "record":
		return t.num && e.RecordID == t.numV
	case "provider":
		return containsFold(e.Provider, s)
	case "computer":
		return containsFold(e.Computer, s)
	case "channel":
		return containsFold(e.Channel, s)
	case "user":
		return containsFold(e.UserID, s)
	case "task":
		return containsFold(e.Task, s)
	case "level":
		return containsFold(e.LevelName(), s) || containsFold(e.AuditName(), s)
	case "msg", "message":
		return containsFold(e.Message, s)
	case "data":
		for i := range e.Data {
			if containsFold(e.Data[i].V, s) || containsFold(e.Data[i].K, s) {
				return true
			}
		}
		return false
	}
	if t.num && (uint64(e.EventID) == t.numV || e.RecordID == t.numV) {
		return true
	}
	if containsFold(e.Message, s) || containsFold(e.Provider, s) || containsFold(e.Computer, s) ||
		containsFold(e.Channel, s) || containsFold(e.UserID, s) || containsFold(e.Task, s) ||
		containsFold(e.Opcode, s) || containsFold(e.Keywords, s) || containsFold(e.LevelName(), s) || containsFold(e.AuditName(), s) {
		return true
	}
	for i := range e.Data {
		if containsFold(e.Data[i].V, s) || containsFold(e.Data[i].K, s) {
			return true
		}
	}
	return false
}

// containsFold reports whether lower-cased needle occurs in hay, ignoring
// ASCII case, without allocating.
func containsFold(hay, needle string) bool {
	n := len(needle)
	if n == 0 {
		return true
	}
	if n > len(hay) {
		return false
	}
	for i := 0; i < n; i++ {
		if needle[i] >= 0x80 {
			return strings.Contains(strings.ToLower(hay), needle)
		}
	}
	c0 := needle[0]
	c0u := c0
	if c0 >= 'a' && c0 <= 'z' {
		c0u = c0 - 32
	}
	last := len(hay) - n
	for i := 0; i <= last; i++ {
		h := hay[i]
		if h != c0 && h != c0u {
			continue
		}
		j := 1
		for ; j < n; j++ {
			c := hay[i+j]
			if c >= 'A' && c <= 'Z' {
				c += 32
			}
			if c != needle[j] {
				break
			}
		}
		if j == n {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------
// execution

type compiled struct {
	ids      *idFilter
	levels   [6]bool
	anyLevel bool
	audit    uint8
	prov     *listFilter
	comp     *listFilter
	chann    *listFilter
	user     *listFilter
	terms    []term
	from, to int64               // ns
	pins     map[uint64]struct{} // nil = no bookmark filter
}

func pinKey(log uint16, seq uint32) uint64 { return uint64(log)<<32 | uint64(seq) }

func compile(q *Query) (*compiled, error) {
	c := &compiled{}
	var err error
	if c.ids, err = parseIDs(q.EventIDs); err != nil {
		return nil, err
	}
	for _, l := range q.Levels {
		if l >= 1 && l <= 5 {
			c.levels[l] = true
			c.anyLevel = true
		}
	}
	switch q.Audit {
	case "success":
		c.audit = 1
	case "failure":
		c.audit = 2
	}
	c.prov = parseList(q.Provider)
	c.comp = parseList(q.Computer)
	c.chann = parseList(q.Channel)
	c.user = parseList(q.User)
	c.terms = parseText(q.Text)
	if q.PinsOnly || len(q.Pins) > 0 {
		if len(q.Pins) > maxPins {
			return nil, fmt.Errorf("too many bookmarks (max %d)", maxPins)
		}
		c.pins = make(map[uint64]struct{}, len(q.Pins))
		for _, p := range q.Pins {
			a, b, ok := strings.Cut(p, ":")
			l, e1 := strconv.ParseUint(a, 10, 16)
			sq, e2 := strconv.ParseUint(b, 10, 32)
			if !ok || e1 != nil || e2 != nil {
				return nil, fmt.Errorf("invalid bookmark %q", p)
			}
			c.pins[pinKey(uint16(l), uint32(sq))] = struct{}{}
		}
	}
	if q.From > 0 {
		c.from = q.From * 1e6
	}
	if q.To > 0 {
		c.to = q.To*1e6 + 999999
	}
	return c, nil
}

// matchLA applies the level / audit filters.
func (c *compiled) matchLA(e *Event) bool {
	if c.anyLevel && !c.levels[levelBucket(e.Level)] {
		return false
	}
	if c.audit != 0 && e.Audit != c.audit {
		return false
	}
	return true
}

// matchBase applies every filter except time range and level / audit.
func (c *compiled) matchBase(e *Event) bool {
	if c.pins != nil {
		if _, ok := c.pins[pinKey(e.Log, e.Seq)]; !ok {
			return false
		}
	}
	if c.ids != nil && !c.ids.match(e.EventID) {
		return false
	}
	if c.prov != nil && !c.prov.match(e.Provider) {
		return false
	}
	if c.comp != nil && !c.comp.match(e.Computer) {
		return false
	}
	if c.chann != nil && !c.chann.match(e.Channel) {
		return false
	}
	if c.user != nil && !c.user.match(e.UserID) {
		return false
	}
	for i := range c.terms {
		t := &c.terms[i]
		if t.matchEvent(e) == t.neg {
			return false
		}
	}
	return true
}

func (c *compiled) matchTime(e *Event) bool {
	if c.from != 0 && e.TimeNs < c.from {
		return false
	}
	if c.to != 0 && e.TimeNs > c.to {
		return false
	}
	return true
}

func (q *Query) key() string {
	b, _ := json.Marshal(q)
	return string(b)
}

const histBuckets = 180

type part struct {
	refs  []ref
	base  []int64 // times of events matching base filters (for histogram)
	baseL []uint8
	st    Stats
	ids   map[uint32]int
	prov  map[string]int
	comp  map[string]int
	min   int64
	max   int64
}

func run(q *Query, logs []*Log) (*Result, error) {
	t0 := time.Now()
	c, err := compile(q)
	if err != nil {
		return nil, err
	}
	type seg struct {
		l      *Log
		lo, hi int
	}
	var segs []seg
	total := 0
	for _, l := range logs {
		n := len(l.Events)
		total += n
		step := 20000
		for lo := 0; lo < n; lo += step {
			hi := lo + step
			if hi > n {
				hi = n
			}
			segs = append(segs, seg{l, lo, hi})
		}
	}
	workers := runtime.NumCPU()
	parts := make([]part, len(segs))
	var wg sync.WaitGroup
	ch := make(chan int, len(segs))
	for i := range segs {
		ch <- i
	}
	close(ch)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for si := range ch {
				s := segs[si]
				p := &parts[si]
				p.ids = map[uint32]int{}
				p.prov = map[string]int{}
				p.comp = map[string]int{}
				evs := s.l.Events
				for i := s.lo; i < s.hi; i++ {
					e := &evs[i]
					if !c.matchBase(e) {
						continue
					}
					b := levelBucket(e.Level)
					la := c.matchLA(e)
					if la && e.TimeNs != 0 {
						p.base = append(p.base, e.TimeNs)
						p.baseL = append(p.baseL, uint8(b))
						if p.min == 0 || e.TimeNs < p.min {
							p.min = e.TimeNs
						}
						if e.TimeNs > p.max {
							p.max = e.TimeNs
						}
					}
					if !c.matchTime(e) {
						continue
					}
					// facet counts ignore the level / audit filter itself
					p.st.Levels[b]++
					if e.Audit == 1 {
						p.st.AuditOK++
					} else if e.Audit == 2 {
						p.st.AuditFail++
					}
					if !la {
						continue
					}
					p.refs = append(p.refs, ref{s.l, uint32(i)})
					p.st.MLevels[b]++
					p.ids[e.EventID]++
					p.prov[e.Provider]++
					p.comp[e.Computer]++
				}
			}
		}()
	}
	wg.Wait()

	res := &Result{Total: total, Logs: logs, At: time.Now()}
	n := 0
	var mn, mx int64
	for i := range parts {
		n += len(parts[i].refs)
		if parts[i].min != 0 && (mn == 0 || parts[i].min < mn) {
			mn = parts[i].min
		}
		if parts[i].max > mx {
			mx = parts[i].max
		}
	}
	res.Refs = make([]ref, 0, n)
	ids := map[uint32]int{}
	prov := map[string]int{}
	comp := map[string]int{}
	perLog := map[uint16]int{}
	for i := range parts {
		p := &parts[i]
		res.Refs = append(res.Refs, p.refs...)
		for k := 0; k < 6; k++ {
			res.Stats.Levels[k] += p.st.Levels[k]
			res.Stats.MLevels[k] += p.st.MLevels[k]
		}
		res.Stats.AuditOK += p.st.AuditOK
		res.Stats.AuditFail += p.st.AuditFail
		for k, v := range p.ids {
			ids[k] += v
		}
		for k, v := range p.prov {
			prov[k] += v
		}
		for k, v := range p.comp {
			comp[k] += v
		}
		if len(p.refs) > 0 {
			perLog[segs[i].l.ID] += len(p.refs)
		}
	}
	// histogram over base-filtered set (time range excluded so the brush has context)
	h := Histogram{}
	if mx > mn {
		span := mx - mn
		bucket := float64(span) / histBuckets
		for s := 0; s < 4; s++ {
			h.Series[s] = make([]int32, histBuckets)
		}
		lane := map[uint16][]int32{}
		if len(logs) > 1 {
			for _, l := range logs {
				n := make([]int32, histBuckets)
				lane[l.ID] = n
				h.Lanes = append(h.Lanes, Lane{Log: l.ID, N: n})
			}
		}
		for i := range parts {
			p := &parts[i]
			ln := lane[segs[i].l.ID]
			for j, t := range p.base {
				bi := int(float64(t-mn) / bucket)
				if bi >= histBuckets {
					bi = histBuckets - 1
				}
				var si int
				switch p.baseL[j] {
				case 1, 2:
					si = 0
				case 3:
					si = 1
				case 4:
					si = 2
				default:
					si = 3
				}
				h.Series[si][bi]++
				if ln != nil {
					ln[bi]++
				}
			}
		}
		h.Start = mn / 1e6
		h.End = mx/1e6 + 1
		h.Bucket = bucket / 1e6
	} else if mx != 0 {
		h.Start, h.End = mn/1e6, mn/1e6+1000
		h.Bucket = 1000.0 / histBuckets
		for s := 0; s < 4; s++ {
			h.Series[s] = make([]int32, histBuckets)
		}
		for i := range parts {
			for j := range parts[i].base {
				switch parts[i].baseL[j] {
				case 1, 2:
					h.Series[0][0]++
				case 3:
					h.Series[1][0]++
				case 4:
					h.Series[2][0]++
				default:
					h.Series[3][0]++
				}
			}
		}
	}
	res.Stats.Hist = h
	res.Stats.TopIDs = topCounts(ids, 15, func(k uint32) string { return strconv.FormatUint(uint64(k), 10) })
	res.Stats.TopProv = topCounts(prov, 12, func(k string) string { return k })
	res.Stats.TopComp = topCounts(comp, 8, func(k string) string { return k })
	for _, l := range logs {
		res.Stats.PerLog = append(res.Stats.PerLog, Count{K: strconv.Itoa(int(l.ID)), N: perLog[l.ID]})
	}

	sortRefs(res.Refs, q.Sort, q.Desc)
	res.Elapsed = time.Since(t0)
	return res, nil
}

func topCounts[K comparable](m map[K]int, n int, f func(K) string) []Count {
	out := make([]Count, 0, len(m))
	for k, v := range m {
		out = append(out, Count{K: f(k), N: v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].N != out[j].N {
			return out[i].N > out[j].N
		}
		return out[i].K < out[j].K
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

func cmpTime(a, b ref) int {
	ea, eb := a.ev(), b.ev()
	if ea.TimeNs != eb.TimeNs {
		if ea.TimeNs < eb.TimeNs {
			return -1
		}
		return 1
	}
	if ea.Log != eb.Log {
		return int(ea.Log) - int(eb.Log)
	}
	if ea.RecordID != eb.RecordID {
		if ea.RecordID < eb.RecordID {
			return -1
		}
		return 1
	}
	return int(a.i) - int(b.i)
}

func sortRefs(refs []ref, by string, desc bool) {
	var cmp func(a, b ref) int
	switch by {
	case "level":
		cmp = func(a, b ref) int {
			la, lb := levelBucket(a.ev().Level), levelBucket(b.ev().Level)
			if la != lb {
				return la - lb
			}
			return cmpTime(a, b)
		}
	case "eventId":
		cmp = func(a, b ref) int {
			x, y := a.ev().EventID, b.ev().EventID
			if x != y {
				if x < y {
					return -1
				}
				return 1
			}
			return cmpTime(a, b)
		}
	case "provider", "computer", "source", "task", "user":
		get := map[string]func(*Event) string{
			"provider": func(e *Event) string { return e.Provider },
			"computer": func(e *Event) string { return e.Computer },
			"task":     func(e *Event) string { return e.Task },
			"user":     func(e *Event) string { return e.UserID },
			"source":   func(e *Event) string { return fmt.Sprintf("%05d", e.Log) },
		}[by]
		cmp = func(a, b ref) int {
			if c := strings.Compare(strings.ToLower(get(a.ev())), strings.ToLower(get(b.ev()))); c != 0 {
				return c
			}
			return cmpTime(a, b)
		}
	case "record":
		cmp = func(a, b ref) int {
			x, y := a.ev().RecordID, b.ev().RecordID
			if x != y {
				if x < y {
					return -1
				}
				return 1
			}
			return cmpTime(a, b)
		}
	default:
		cmp = cmpTime
	}
	if desc {
		inner := cmp
		cmp = func(a, b ref) int { return -inner(a, b) }
	}
	slices.SortStableFunc(refs, cmp)
}

// ---------------------------------------------------------------------
// small LRU cache of query results

type resultCache struct {
	mu    sync.Mutex
	byKey map[string]*Result
	byID  map[string]*Result
	order []string
	seq   int
}

func newCache() *resultCache {
	return &resultCache{byKey: map[string]*Result{}, byID: map[string]*Result{}}
}

func (c *resultCache) get(id string) *Result {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.byID[id]
}

func (c *resultCache) lookup(key string) *Result {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.byKey[key]
}

func (c *resultCache) put(key string, r *Result) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.seq++
	r.ID = "q" + strconv.Itoa(c.seq)
	c.byKey[key] = r
	c.byID[r.ID] = r
	c.order = append(c.order, key)
	for len(c.order) > 24 {
		old := c.order[0]
		c.order = c.order[1:]
		if rr := c.byKey[old]; rr != nil {
			delete(c.byID, rr.ID)
		}
		delete(c.byKey, old)
	}
}

func (c *resultCache) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.byKey = map[string]*Result{}
	c.byID = map[string]*Result{}
	c.order = nil
}

var errNoLogs = errors.New("no ready logs selected")
