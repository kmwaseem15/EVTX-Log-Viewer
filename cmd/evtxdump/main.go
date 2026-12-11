// Copyright 2026 Khan Waseem
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/base64"
	"evtxviewer/internal/binxml"
	"fmt"
	"os"
	"sort"
	"sync"
	"time"
)

func main() {
	t0 := time.Now()
	info, err := binxml.Stat(os.Args[1])
	if err != nil {
		fmt.Println("stat:", err)
		return
	}
	var mu sync.Mutex
	var recs []binxml.Record
	bad, err := binxml.ParseFile(os.Args[1], 0, func(r binxml.Record) { mu.Lock(); recs = append(recs, r); mu.Unlock() }, nil, nil)
	sort.Slice(recs, func(i, j int) bool { return recs[i].RecordID < recs[j].RecordID })
	fmt.Fprintf(os.Stderr, "info=%+v records=%d bad=%d err=%v in %v\n", *info, len(recs), bad, err, time.Since(t0))
	n := 2
	if len(os.Args) > 2 {
		fmt.Sscan(os.Args[2], &n)
	}
	for i := 0; i < n && i < len(recs); i++ {
		fmt.Println(recs[i].RecordID, base64.StdEncoding.EncodeToString([]byte(recs[i].XML)))
	}
}
