// Copyright 2026 Khan Waseem
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func mustRead(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func find(t *testing.T, p, re string) string {
	t.Helper()
	m := regexp.MustCompile(re).FindStringSubmatch(mustRead(t, p))
	if m == nil {
		t.Fatalf("%s: no match for %s", p, re)
	}
	return m[1]
}

// The version is written by build/set_version.py; nothing may drift.
func TestVersionIsConsistent(t *testing.T) {
	for p, re := range map[string]string{
		"build/versioninfo.json": `"ProductVersion": "([^"]+)"`,
		"docs/ARCHITECTURE.md":   `\*\*Version:\*\* ([\d.]+)`,
		"web/help.html":          `class="ver">v([\d.]+)<`,
	} {
		if v := find(t, p, re); v != appVersion {
			t.Errorf("%s says %s, version.go says %s: run build/set_version.py", p, v, appVersion)
		}
	}
	utf16 := func(s string) string { return strings.Join(strings.Split(s, ""), "\x00") }
	if !strings.Contains(mustRead(t, "resource_windows_amd64.syso"), utf16(appVersion)) {
		t.Error("resource_windows_amd64.syso has another version: run build/make_syso.py")
	}
}

// One Go version builds every official EXE, or the hashes stop matching.
func TestGoVersionIsConsistent(t *testing.T) {
	want := find(t, "go.mod", `toolchain go([\d.]+)`)
	if v := find(t, "Build.bat", `set "GOVER=([\d.]+)"`); v != want {
		t.Errorf("Build.bat uses Go %s, go.mod says %s", v, want)
	}
	flows, _ := filepath.Glob(".github/workflows/*.yml")
	for _, p := range flows {
		for _, m := range regexp.MustCompile(`go-version: "([^"]+)"`).FindAllStringSubmatch(mustRead(t, p), -1) {
			if m[1] != want {
				t.Errorf("%s uses Go %s, go.mod says %s", p, m[1], want)
			}
		}
	}
}

// The Support page shows payment options only when support.json matches the
// hash pinned in support.js (docs/build_support.py). A changed UPI ID or link
// without that step must never reach a release.
func TestPaymentDetailsArePinned(t *testing.T) {
	var c struct {
		UPI              struct{ User, Handle, Payee string }
		Razorpay, Paypal string
	}
	if err := json.Unmarshal([]byte(mustRead(t, "web/support.json")), &c); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(strings.Join([]string{c.UPI.User, c.UPI.Handle, c.UPI.Payee, c.Razorpay, c.Paypal}, "\n")))
	if got := find(t, "web/support.js", `var PIN = "([0-9a-f]*)"`); got != hex.EncodeToString(sum[:]) {
		t.Error("web/support.json changed but its pin did not: the maintainer must run docs/build_support.py")
	}
}

// Contact and payment addresses are never stored as harvestable plain text.
func TestNoPlainAddresses(t *testing.T) {
	upi := regexp.MustCompile(`(?i)[\w.-]+@(superyes|ok(axis|icici|sbi|hdfcbank)|ybl|ibl|axl|paytm|upi)\b`)
	mail := regexp.MustCompile(`(?i)[\w.+-]+@(gmail|outlook|hotmail|yahoo|proton)\.\w+`)
	filepath.WalkDir(".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if n := d.Name(); n == ".git" || n == ".toolchain" || n == "dist" || n == "vendor" {
				return filepath.SkipDir
			}
			return nil
		}
		switch filepath.Ext(p) {
		case ".md", ".html", ".js", ".json", ".yml", ".css", ".py":
			s := mustRead(t, p)
			for _, re := range []*regexp.Regexp{upi, mail} {
				if m := re.FindString(s); m != "" {
					t.Errorf("%s contains the plain address %q", p, m)
				}
			}
		}
		return nil
	})
}

func TestEvtxInDir(t *testing.T) {
	d := t.TempDir()
	for _, n := range []string{"a.evtx", "B.EVTX", "c.txt"} {
		os.WriteFile(filepath.Join(d, n), nil, 0o600)
	}
	os.Mkdir(filepath.Join(d, "x.evtx"), 0o700)
	if got := evtxInDir(d); len(got) != 2 {
		t.Errorf("got %v, want the two .evtx files", got)
	}
}

// Relative images load from raw.githubusercontent.com, which some networks
// block, so the README links to copies pinned to a commit.
func TestReadmeImagesAreReachable(t *testing.T) {
	img := regexp.MustCompile(`<img[^>]*src="([^"]+)"`)
	ok := regexp.MustCompile(`^https://(cdn\.jsdelivr\.net/gh/kmwaseem15/EVTX-Log-Viewer@[0-9a-f]{40}/|img\.shields\.io/|github\.com/kmwaseem15/EVTX-Log-Viewer/actions/)`)
	for _, m := range img.FindAllStringSubmatch(mustRead(t, "README.md"), -1) {
		if !ok.MatchString(m[1]) {
			t.Errorf("README image %s: use a jsDelivr link pinned to a commit (docs/PUBLISHING.md)", m[1])
		}
	}
}
