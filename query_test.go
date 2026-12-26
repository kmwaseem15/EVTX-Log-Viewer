// Copyright 2026 Khan Waseem
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC).UnixNano()

// mkLog builds a ready, in-memory log (no spill file) for engine tests.
func mkLog(id uint16, name string, evs []Event) *Log {
	l := &Log{ID: id, Name: name, Status: "ready", Events: evs}
	for i := range l.Events {
		l.Events[i].Log = id
		l.Events[i].Seq = uint32(i)
		if l.Events[i].RecordID == 0 {
			l.Events[i].RecordID = uint64(i + 1)
		}
	}
	return l
}

func ev(sec int, level uint8, id uint32, prov string) Event {
	return Event{TimeNs: t0 + int64(sec)*1e9, Level: level, EventID: id, Provider: prov, Computer: "PC1", Channel: "System"}
}

func mustRun(t *testing.T, q *Query, logs ...*Log) *Result {
	t.Helper()
	r, err := run(q, logs)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	return r
}

func TestParseIDs(t *testing.T) {
	f, err := parseIDs("4624, 4700-4702; !4701")
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[uint32]bool{4624: true, 4625: false, 4700: true, 4701: false, 4702: true, 4703: false} {
		if got := f.match(id); got != want {
			t.Errorf("match(%d)=%v want %v", id, got, want)
		}
	}
	if f, _ := parseIDs("  "); f != nil {
		t.Error("blank filter should be nil")
	}
	for _, bad := range []string{"abc", "10-x", "99999999999"} {
		if _, err := parseIDs(bad); err == nil {
			t.Errorf("parseIDs(%q) accepted invalid input", bad)
		}
	}
}

func TestLevelFacetIgnoresLevelFilter(t *testing.T) {
	l := mkLog(1, "System", []Event{
		ev(0, 2, 7000, "SCM"), ev(1, 2, 7001, "SCM"), ev(2, 3, 10, "Disk"),
		ev(3, 4, 6005, "EventLog"), ev(4, 0, 6006, "EventLog"), // 0 (LogAlways) counts as Information
	})
	r := mustRun(t, &Query{Logs: []uint16{1}, Levels: []int{2}}, l)
	if len(r.Refs) != 2 {
		t.Fatalf("matched %d, want 2 errors", len(r.Refs))
	}
	if r.Stats.Levels[2] != 2 || r.Stats.Levels[3] != 1 || r.Stats.Levels[4] != 2 {
		t.Errorf("facet levels %v: must ignore the level filter itself", r.Stats.Levels)
	}
	if r.Stats.MLevels[2] != 2 || r.Stats.MLevels[4] != 0 {
		t.Errorf("matched levels %v", r.Stats.MLevels)
	}
	if r.Total != 5 {
		t.Errorf("total %d", r.Total)
	}
}

func TestTextAndFieldFilters(t *testing.T) {
	evs := []Event{ev(0, 4, 4624, "Microsoft-Windows-Security-Auditing"), ev(1, 4, 4625, "Microsoft-Windows-Security-Auditing"), ev(2, 4, 1, "Kernel-General")}
	evs[0].Message = "An account was successfully logged on."
	evs[1].Message = "An account failed to log on."
	evs[1].Data = []KV{{K: "TargetUserName", V: "Administrator"}}
	l := mkLog(1, "Security", evs)
	cases := []struct {
		q    Query
		want int
	}{
		{Query{Text: "ACCOUNT"}, 2},                // case-insensitive
		{Query{Text: "account -failed"}, 1},        // negation
		{Query{Text: "data:administrator"}, 1},     // EventData field
		{Query{Text: `"failed to log"`}, 1},        // quoted phrase
		{Query{Text: "id:4624"}, 1},                // field term
		{Query{Provider: "kernel"}, 1},             // provider list filter
		{Query{EventIDs: "4624-4625"}, 2},          // range
		{Query{From: (t0 / 1e6) + 1000, To: 0}, 2}, // time range (ms)
	}
	for _, c := range cases {
		c.q.Logs = []uint16{1}
		if got := len(mustRun(t, &c.q, l).Refs); got != c.want {
			t.Errorf("%+v: matched %d want %d", c.q, got, c.want)
		}
	}
}

// Merged views: time order, ties broken by log and then record id, across
// several 20,000-event segments processed in parallel.
func TestMergeOrderAcrossSegments(t *testing.T) {
	const n = 45000
	a := make([]Event, n)
	b := make([]Event, n)
	for i := 0; i < n; i++ {
		a[i] = ev(i*2, 4, 1, "A")
		b[i] = ev(i*2, 4, 2, "B") // same timestamps as log A: exercises the tie-break
	}
	la, lb := mkLog(1, "A", a), mkLog(2, "B", b)
	r := mustRun(t, &Query{Logs: []uint16{1, 2}}, la, lb)
	if len(r.Refs) != 2*n {
		t.Fatalf("matched %d", len(r.Refs))
	}
	for i := 1; i < len(r.Refs); i++ {
		p, c := r.Refs[i-1].ev(), r.Refs[i].ev()
		if p.TimeNs > c.TimeNs || (p.TimeNs == c.TimeNs && (p.Log > c.Log || (p.Log == c.Log && p.RecordID > c.RecordID))) {
			t.Fatalf("order broken at %d: %d/%d/%d then %d/%d/%d", i, p.TimeNs, p.Log, p.RecordID, c.TimeNs, c.Log, c.RecordID)
		}
	}
	rd := mustRun(t, &Query{Logs: []uint16{1, 2}, Desc: true}, la, lb)
	if rd.Refs[0].ev().TimeNs < rd.Refs[len(rd.Refs)-1].ev().TimeNs {
		t.Error("descending sort not applied")
	}
	if len(r.Stats.PerLog) != 2 {
		t.Errorf("per-log counts %v", r.Stats.PerLog)
	}
}

func TestHistogramCoversRange(t *testing.T) {
	evs := make([]Event, 1000)
	for i := range evs {
		evs[i] = ev(i*60, uint8(1+i%5), 1, "P")
	}
	r := mustRun(t, &Query{Logs: []uint16{1}}, mkLog(1, "X", evs))
	h := r.Stats.Hist
	sum := 0
	for _, s := range h.Series {
		for _, v := range s {
			sum += int(v)
		}
	}
	if sum != 1000 {
		t.Errorf("histogram holds %d events, want 1000", sum)
	}
	if h.Start > t0/1e6 || h.End < (t0/1e6)+999*60*1000 {
		t.Errorf("histogram range %d..%d does not cover the data", h.Start, h.End)
	}
}

func TestQueryKeyDistinguishesFilters(t *testing.T) {
	a := (&Query{Logs: []uint16{1}, Text: "x"}).key()
	b := (&Query{Logs: []uint16{1}, Text: "y"}).key()
	c := (&Query{Logs: []uint16{1, 2}, Text: "x"}).key()
	if a == b || a == c {
		t.Error("cache keys collide")
	}
}

func BenchmarkRun200k(b *testing.B) {
	evs := make([]Event, 200000)
	for i := range evs {
		evs[i] = ev(i, uint8(1+i%5), uint32(i%50), fmt.Sprint("P", i%20))
	}
	l := mkLog(1, "X", evs)
	q := &Query{Logs: []uint16{1}, Text: "p1"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		run(q, []*Log{l})
	}
}

func TestBookmarkFilter(t *testing.T) {
	a := mkLog(1, "A", []Event{ev(0, 4, 1, "P"), ev(1, 4, 2, "P"), ev(2, 4, 3, "P")})
	b := mkLog(2, "B", []Event{ev(0, 4, 9, "Q"), ev(5, 4, 8, "Q")})
	r := mustRun(t, &Query{Logs: []uint16{1, 2}, Pins: []string{"1:2", "2:0"}, PinsOnly: true}, a, b)
	if len(r.Refs) != 2 || r.Refs[0].ev().EventID != 9 || r.Refs[1].ev().EventID != 3 {
		t.Fatalf("pins across logs: %d refs", len(r.Refs))
	}
	if r := mustRun(t, &Query{Logs: []uint16{1}, PinsOnly: true}, a); len(r.Refs) != 0 {
		t.Errorf("empty bookmark list must match nothing, got %d", len(r.Refs))
	}
	if r := mustRun(t, &Query{Logs: []uint16{1}, Pins: []string{"1:0", "1:1"}, PinsOnly: true, EventIDs: "2"}, a); len(r.Refs) != 1 {
		t.Errorf("bookmarks must combine with other filters, got %d", len(r.Refs))
	}
	if _, err := run(&Query{Logs: []uint16{1}, Pins: []string{"x"}}, []*Log{a}); err == nil {
		t.Error("invalid bookmark key accepted")
	}
}

func TestMergedHistogramHasOneLanePerLog(t *testing.T) {
	var a, b []Event
	for i := 0; i < 300; i++ {
		a = append(a, ev(i, uint8(1+i%5), 1, "A"))
	}
	for i := 0; i < 200; i++ {
		b = append(b, ev(400+i, 4, 2, "B"))
	}
	la, lb := mkLog(1, "a", a), mkLog(2, "b", b)
	r := mustRun(t, &Query{}, la, lb)
	if len(r.Stats.Hist.Lanes) != 2 {
		t.Fatalf("lanes: %d, want 2", len(r.Stats.Hist.Lanes))
	}
	for i := 0; i < histBuckets; i++ {
		var all, lanes int32
		for s := 0; s < 4; s++ {
			all += r.Stats.Hist.Series[s][i]
		}
		for _, l := range r.Stats.Hist.Lanes {
			lanes += l.N[i]
		}
		if all != lanes {
			t.Fatalf("bucket %d: %d events by level, %d by log", i, all, lanes)
		}
	}
	if one := mustRun(t, &Query{}, la); len(one.Stats.Hist.Lanes) != 0 {
		t.Error("a single log needs no lanes")
	}
}

func TestPreviewSkipsEmptyFields(t *testing.T) {
	e := &Event{Data: []KV{{K: "RuleName", V: "-"}, {K: "UtcTime", V: "2020-10-20 11:50:55.223"}, {K: "ProcessGuid", V: "{23F38D93-CF1E-5F8E-C908-000000000C00}"}, {K: "Image", V: "C:\\a.exe"}}}
	if got := e.preview(360); got != "Image=C:\\a.exe" {
		t.Errorf("preview %q", got)
	}
	if got := e.dataSummary(); !strings.Contains(got, "RuleName=-") || !strings.Contains(got, "ProcessGuid=") {
		t.Errorf("exports must keep every field: %q", got)
	}
	if got := (&Event{Data: []KV{{K: "A", V: "-"}}}).preview(360); got != "A=-" {
		t.Errorf("nothing else to show: %q", got)
	}
}
