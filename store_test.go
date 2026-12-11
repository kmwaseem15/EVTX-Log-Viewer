// Copyright 2026 Khan Waseem
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeEVTX has a valid signature but no chunks: it is accepted by AddFile and
// parses to zero events.
func fakeEVTX() []byte {
	b := make([]byte, 4096)
	copy(b, "ElfFile\x00")
	return b
}

func writeZip(t *testing.T, dir string, files map[string][]byte) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write(data)
	}
	zw.Close()
	p := filepath.Join(dir, "in.zip")
	os.WriteFile(p, buf.Bytes(), 0o600)
	return p
}

func waitParsed(t *testing.T, logs []*Log) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for _, l := range logs {
		for {
			l.mu.RLock()
			st := l.Status
			l.mu.RUnlock()
			if st != "queued" && st != "parsing" {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s still %s", l.Name, st)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
}

func newTestStore(t *testing.T) (*Store, string) {
	root := t.TempDir()
	dir := filepath.Join(root, "session")
	os.MkdirAll(dir, 0o700)
	s := NewStore(dir)
	t.Cleanup(s.CloseAll)
	return s, root
}

func TestZipSlipIsContained(t *testing.T) {
	s, root := newTestStore(t)
	zp := writeZip(t, root, map[string][]byte{
		"../../evil.evtx":       fakeEVTX(),
		"..\\..\\win-evil.evtx": fakeEVTX(),
		"/abs/path/System.evtx": fakeEVTX(),
		"notes/readme.txt":      []byte("ignored"),
	})
	logs, err := s.AddFile(zp, "in.zip", false, OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	waitParsed(t, logs)
	names := map[string]bool{}
	for _, l := range logs {
		names[l.Name] = true
	}
	for _, n := range []string{"evil.evtx", "win-evil.evtx", "System.evtx"} {
		if !names[n] {
			t.Errorf("missing %s in %v", n, names)
		}
	}
	for _, p := range []string{filepath.Join(root, "evil.evtx"), filepath.Join(filepath.Dir(root), "evil.evtx"), "/abs/path/System.evtx"} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("zip member escaped to %s", p)
		}
	}
	// extracted copies live only inside the session folder
	ents, _ := os.ReadDir(root)
	for _, e := range ents {
		if e.Name() != "session" && e.Name() != "in.zip" {
			t.Errorf("unexpected file %s next to the session folder", e.Name())
		}
	}
}

func TestZipBombLimits(t *testing.T) {
	s, root := newTestStore(t)
	oldE, oldT, oldN := maxZipEntryBytes, maxZipTotalBytes, maxZipEntries
	defer func() { maxZipEntryBytes, maxZipTotalBytes, maxZipEntries = oldE, oldT, oldN }()

	maxZipEntryBytes, maxZipTotalBytes = 8192, 1<<20
	huge := append(fakeEVTX(), make([]byte, 1<<20)...) // 1 MiB of zeros compresses to ~1 KB
	_, err := s.AddFile(writeZip(t, root, map[string][]byte{"bomb.evtx": huge}), "bomb.zip", false, OpenOptions{})
	if err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("oversize member accepted: %v", err)
	}

	maxZipEntryBytes, maxZipTotalBytes = 8192, 10000 // two 4 KB members fit, the third does not
	files := map[string][]byte{"a.evtx": fakeEVTX(), "b.evtx": fakeEVTX(), "c.evtx": fakeEVTX()}
	logs, err := s.AddFile(writeZip(t, root, files), "t.zip", false, OpenOptions{})
	if err != nil || len(logs) != 2 {
		t.Fatalf("total cap: %d logs, %v", len(logs), err)
	}
	waitParsed(t, logs)

	maxZipEntryBytes, maxZipTotalBytes, maxZipEntries = 8192, 1<<20, 2
	logs, err = s.AddFile(writeZip(t, root, files), "n.zip", false, OpenOptions{})
	if err != nil || len(logs) != 2 {
		t.Fatalf("entry cap: %d logs, %v", len(logs), err)
	}
	waitParsed(t, logs)
}

func TestNestedZipRejected(t *testing.T) {
	s, root := newTestStore(t)
	var inner bytes.Buffer
	zw := zip.NewWriter(&inner)
	w, _ := zw.Create("x.evtx")
	w.Write(fakeEVTX())
	zw.Close()
	_, err := s.AddFile(writeZip(t, root, map[string][]byte{"inner.evtx": inner.Bytes()}), "outer.zip", false, OpenOptions{})
	if err == nil || !strings.Contains(err.Error(), "nested") {
		t.Fatalf("nested zip: %v", err)
	}
}

func TestTempUploadRemovedOnReject(t *testing.T) {
	s, root := newTestStore(t)
	p := filepath.Join(root, "session", "upload-1.evtx")
	os.WriteFile(p, []byte("garbage"), 0o600)
	if _, err := s.AddFile(p, "x.evtx", true, OpenOptions{}); err == nil {
		t.Fatal("garbage accepted")
	}
	if _, err := os.Stat(p); err == nil {
		t.Error("rejected temp upload left on disk")
	}
}

func TestStaleSessionRules(t *testing.T) {
	root := t.TempDir()
	mk := func(name string, age time.Duration) os.DirEntry {
		p := filepath.Join(root, name)
		os.Mkdir(p, 0o700)
		mt := time.Now().Add(-age)
		os.Chtimes(p, mt, mt)
		ents, _ := os.ReadDir(root)
		for _, e := range ents {
			if e.Name() == name {
				return e
			}
		}
		t.Fatal("dir not found")
		return nil
	}
	dead := func(int) bool { return false }
	alive := func(int) bool { return true }
	now := time.Now()
	cases := []struct {
		e     os.DirEntry
		alive func(int) bool
		want  bool
	}{
		{mk("session-4242-aaaaaa", time.Minute), dead, true},                          // crashed instance
		{mk("session-4243-bbbbbb", time.Minute), alive, false},                        // still running
		{mk("session-4244-cccccc", 13*time.Hour), alive, true},                        // PID reused, too old
		{mk("session-x-dddddd", time.Minute), dead, false},                            // unknown layout: age only
		{mk(fmt.Sprintf("session-%d-eeeeee", os.Getpid()), time.Minute), dead, false}, // never our own
	}
	for _, c := range cases {
		if got := staleSession(c.e, now, c.alive); got != c.want {
			t.Errorf("%s: stale=%v want %v", c.e.Name(), got, c.want)
		}
	}
	if !processAlive(os.Getpid()) {
		t.Error("processAlive(self) = false")
	}
}
