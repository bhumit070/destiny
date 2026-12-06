package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.0.4", "0.0.4", 0},
		{"0.0.4", "0.0.5", -1},
		{"0.0.10", "0.0.9", 1},
		{"1.0.0", "0.9.9", 1},
		{"v0.2.0", "0.10.0", -1},
	}
	for _, c := range cases {
		if got := compareVersions(c.a, c.b); got != c.want {
			t.Errorf("compareVersions(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
	for _, v := range []string{"dev", "0.0.3-1-g7bd06de", "0.0.3-dirty", "1.2", ""} {
		if isReleaseVersion(v) {
			t.Errorf("isReleaseVersion(%q) = true, want false", v)
		}
	}
}

func TestChecksumFor(t *testing.T) {
	sum := strings.Repeat("ab", 32)
	sums := []byte(sum + "  destiny-linux-amd64\n" + strings.Repeat("cd", 32) + " *destiny-darwin-arm64\nbad  destiny-bad\n")
	if got, err := checksumFor(sums, "destiny-linux-amd64"); err != nil || got != sum {
		t.Errorf("got %q, %v", got, err)
	}
	if got, err := checksumFor(sums, "destiny-darwin-arm64"); err != nil || got != strings.Repeat("cd", 32) {
		t.Errorf("binary-mode entry: got %q, %v", got, err)
	}
	for _, name := range []string{"destiny-bad", "destiny-missing", "destiny-linux"} {
		if _, err := checksumFor(sums, name); err == nil {
			t.Errorf("checksumFor(%q): expected an error", name)
		}
	}
}

// fakeRelease serves a GitHub-like latest-release API and its assets.
type fakeRelease struct {
	tag           string
	binary        []byte
	checksum      string // overrides the real checksum when set
	noChecksums   bool
	assetName     string
	server        *httptest.Server
	binaryFetches int
}

func (f *fakeRelease) start(t *testing.T) {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/latest", func(w http.ResponseWriter, r *http.Request) {
		assets := []githubAsset{{Name: f.assetName, URL: f.server.URL + "/bin"}}
		if !f.noChecksums {
			assets = append(assets, githubAsset{Name: checksumsAsset, URL: f.server.URL + "/sums"})
		}
		json.NewEncoder(w).Encode(githubRelease{TagName: f.tag, Assets: assets})
	})
	mux.HandleFunc("/bin", func(w http.ResponseWriter, r *http.Request) {
		f.binaryFetches++
		w.Write(f.binary)
	})
	mux.HandleFunc("/sums", func(w http.ResponseWriter, r *http.Request) {
		sum := f.checksum
		if sum == "" {
			s := sha256.Sum256(f.binary)
			sum = hex.EncodeToString(s[:])
		}
		fmt.Fprintf(w, "%s  %s\n", sum, f.assetName)
	})
	f.server = httptest.NewServer(mux)
	t.Cleanup(f.server.Close)
}

func fakeBinary(reportedVersion string) []byte {
	return []byte("#!/bin/sh\necho 'destiny " + reportedVersion + "'\n")
}

func newTestUpdater(t *testing.T, f *fakeRelease, current string) (*updater, string) {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "destiny")
	if err := os.WriteFile(exe, []byte("old binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	return &updater{
		client:         f.server.Client(),
		apiURL:         f.server.URL + "/latest",
		currentVersion: current,
		executable:     exe,
		goos:           "testos",
		goarch:         "testarch",
		out:            io.Discard,
	}, exe
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestUpdateInstallsNewerRelease(t *testing.T) {
	f := &fakeRelease{tag: "0.0.9", binary: fakeBinary("0.0.9"), assetName: "destiny-testos-testarch"}
	f.start(t)
	u, exe := newTestUpdater(t, f, "0.0.4")

	if err := u.run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, exe); got != string(f.binary) {
		t.Errorf("binary not replaced: %q", got)
	}
	info, _ := os.Stat(exe)
	if info.Mode().Perm()&0o111 == 0 {
		t.Errorf("new binary is not executable: %v", info.Mode())
	}
	leftovers, _ := filepath.Glob(filepath.Join(filepath.Dir(exe), ".destiny-update-*"))
	if len(leftovers) != 0 {
		t.Errorf("temporary files left behind: %v", leftovers)
	}
}

func TestUpdateDevBuildInstallsRelease(t *testing.T) {
	f := &fakeRelease{tag: "0.0.9", binary: fakeBinary("0.0.9"), assetName: "destiny-testos-testarch"}
	f.start(t)
	u, exe := newTestUpdater(t, f, "0.0.3-1-g7bd06de-dirty")
	if err := u.run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, exe); got != string(f.binary) {
		t.Errorf("binary not replaced: %q", got)
	}
}

func TestUpdateAlreadyUpToDate(t *testing.T) {
	for _, current := range []string{"0.0.9", "0.1.0"} {
		f := &fakeRelease{tag: "0.0.9", binary: fakeBinary("0.0.9"), assetName: "destiny-testos-testarch"}
		f.start(t)
		u, exe := newTestUpdater(t, f, current)
		if err := u.run(context.Background()); err != nil {
			t.Fatal(err)
		}
		if f.binaryFetches != 0 {
			t.Errorf("current %s: downloaded the binary although up to date", current)
		}
		if got := readFile(t, exe); got != "old binary" {
			t.Errorf("current %s: binary changed", current)
		}
	}
}

func TestUpdateRefusesBadDownloads(t *testing.T) {
	cases := map[string]*fakeRelease{
		"checksum mismatch": {tag: "0.0.9", binary: fakeBinary("0.0.9"), assetName: "destiny-testos-testarch", checksum: strings.Repeat("0", 64)},
		"no checksums":      {tag: "0.0.9", binary: fakeBinary("0.0.9"), assetName: "destiny-testos-testarch", noChecksums: true},
		"no asset for os":   {tag: "0.0.9", binary: fakeBinary("0.0.9"), assetName: "destiny-otheros-testarch"},
		"wrong version":     {tag: "0.0.9", binary: fakeBinary("0.0.1"), assetName: "destiny-testos-testarch"},
		"does not run":      {tag: "0.0.9", binary: []byte("not a program"), assetName: "destiny-testos-testarch"},
		"bad tag":           {tag: "latest", binary: fakeBinary("latest"), assetName: "destiny-testos-testarch"},
	}
	for name, f := range cases {
		t.Run(name, func(t *testing.T) {
			f.start(t)
			u, exe := newTestUpdater(t, f, "0.0.4")
			if err := u.run(context.Background()); err == nil {
				t.Fatal("expected an error")
			}
			if got := readFile(t, exe); got != "old binary" {
				t.Errorf("binary was replaced despite the error: %q", got)
			}
			leftovers, _ := filepath.Glob(filepath.Join(filepath.Dir(exe), ".destiny-update-*"))
			if len(leftovers) != 0 {
				t.Errorf("temporary files left behind: %v", leftovers)
			}
		})
	}
}

func TestUpdateServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "rate limited", http.StatusForbidden)
	}))
	defer server.Close()
	u := &updater{client: server.Client(), apiURL: server.URL, currentVersion: "0.0.4", out: io.Discard}
	if err := u.run(context.Background()); err == nil || !strings.Contains(err.Error(), "403") {
		t.Errorf("expected a 403 error, got %v", err)
	}
}

func TestUpdateWindowsUsesExeAssetAndMovesOldBinaryAside(t *testing.T) {
	f := &fakeRelease{tag: "0.0.9", binary: fakeBinary("0.0.9"), assetName: "destiny-windows-testarch.exe"}
	f.start(t)
	u, exe := newTestUpdater(t, f, "0.0.4")
	u.goos = "windows"

	if err := u.run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, exe); got != string(f.binary) {
		t.Errorf("binary not replaced: %q", got)
	}
	// On a real Windows machine the old binary is still running and stays
	// as destiny.old until the next start; here it can be removed at once.
	if _, err := os.Stat(exe + ".old"); !os.IsNotExist(err) {
		t.Errorf("old binary left behind: %v", err)
	}
	leftovers, _ := filepath.Glob(filepath.Join(filepath.Dir(exe), ".destiny-update-*"))
	if len(leftovers) != 0 {
		t.Errorf("temporary files left behind: %v", leftovers)
	}
}

func TestReplaceRunningWindowsBinaryRestoresOnFailure(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "destiny.exe")
	if err := os.WriteFile(exe, []byte("old binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "does-not-exist.exe")

	if err := replaceRunningWindowsBinary(missing, exe); err == nil {
		t.Fatal("expected an error for a missing new binary")
	}
	if got := readFile(t, exe); got != "old binary" {
		t.Errorf("previous binary not restored: %q", got)
	}
}
