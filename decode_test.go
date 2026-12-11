// Copyright 2026 Khan Waseem
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"evtxviewer/internal/binxml"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// Validates the fast XML decoder against encoding/xml on real samples.
// EVTX_SAMPLES=/path/to/EVTX-ATTACK-SAMPLES go test -run TestFastDecoder
func TestFastDecoder(t *testing.T) {
	root := os.Getenv("EVTX_SAMPLES")
	if root == "" {
		t.Skip("EVTX_SAMPLES not set")
	}
	var files []string
	filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err == nil && strings.HasSuffix(strings.ToLower(p), ".evtx") {
			files = append(files, p)
		}
		return nil
	})
	total, bad := 0, 0
	for _, f := range files {
		var mu sync.Mutex
		binxml.ParseFile(f, 2, func(r binxml.Record) {
			var a, b Event
			ea := decodeEventXML(r.XML, &a, newInterner())
			eb := decodeEventXMLStd(r.XML, &b)
			mu.Lock()
			defer mu.Unlock()
			total++
			if (ea == nil) != (eb == nil) {
				bad++
				t.Logf("%s rec %d: err mismatch %v vs %v", f, r.RecordID, ea, eb)
				return
			}
			same := a.EventID == b.EventID && a.Level == b.Level && a.TimeNs == b.TimeNs && a.RecordID == b.RecordID &&
				a.Provider == b.Provider && a.Computer == b.Computer && a.Channel == b.Channel && a.UserID == b.UserID &&
				a.Keywords == b.Keywords && a.Task == b.Task && a.Opcode == b.Opcode && a.ProcessID == b.ProcessID &&
				a.Audit == b.Audit && len(a.Data) >= len(b.Data)
			if same {
				// the fast reader also keeps non-<Data> EventData children (e.g. ComplexData)
				for i := range b.Data {
					if strings.TrimSpace(strings.ReplaceAll(a.Data[i].V, "\r\n", "\n")) != strings.TrimSpace(b.Data[i].V) {
						same = false
						t.Logf("data %q: %q vs %q", a.Data[i].K, a.Data[i].V, b.Data[i].V)
					}
				}
			}
			if !same {
				bad++
				if bad < 6 {
					t.Logf("%s rec %d mismatch\nfast=%+v\nstd=%+v", f, r.RecordID, a, b)
				}
			}
		}, nil, nil)
	}
	t.Logf("records=%d mismatches=%d", total, bad)
	if bad > 0 {
		t.Fail()
	}
}
