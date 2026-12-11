// Copyright 2026 Khan Waseem
// SPDX-License-Identifier: Apache-2.0

package binxml

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// FuzzChunk feeds arbitrary bytes to the chunk decoder. Hostile or corrupt
// logs must never crash the viewer or hang it.
//
//	go test ./internal/binxml -run '^$' -fuzz FuzzChunk -fuzztime 60s
//	EVTX_SAMPLES=/path/to/samples adds real chunks to the seed corpus.
func FuzzChunk(f *testing.F) {
	seed := make([]byte, 1024)
	copy(seed, chunkMagic)
	f.Add(seed)
	if root := os.Getenv("EVTX_SAMPLES"); root != "" {
		n := 0
		filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
			if err != nil || n >= 8 || !strings.HasSuffix(strings.ToLower(p), ".evtx") {
				return nil
			}
			b, err := os.ReadFile(p)
			if err == nil && len(b) >= fileHeaderSize+8192 {
				f.Add(b[fileHeaderSize : fileHeaderSize+8192]) // the start of a real chunk: header, string/template tables, first records
				n++
			}
			return nil
		})
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		buf := make([]byte, chunkSize)
		copy(buf, data)
		copy(buf, chunkMagic) // always reach the record decoder
		done := make(chan struct{})
		go func() {
			defer close(done)
			newChunk(buf, 0).parseRecords(func(r Record) { _ = r.XML })
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("decoder did not finish within 5s (hang)")
		}
	})
}
