package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// releaseAPIURL is the GitHub API endpoint for the latest release. It is a
// variable so tests can point it at a local server.
var releaseAPIURL = "https://api.github.com/repos/bhumit070/destiny/releases/latest"

const (
	checksumsAsset  = "checksums.txt"
	maxBinarySize   = 200 << 20 // 200 MiB
	maxMetadataSize = 1 << 20   // 1 MiB
)

type githubRelease struct {
	TagName string        `json:"tag_name"`
	Assets  []githubAsset `json:"assets"`
}

type githubAsset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
}

// updater replaces the running binary with the latest GitHub release.
type updater struct {
	client         *http.Client
	apiURL         string
	currentVersion string
	executable     string // path of the binary to replace
	goos, goarch   string
	out            io.Writer
}

func newUpdater(out io.Writer) (*updater, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("finding the destiny binary: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return &updater{
		client:         &http.Client{Timeout: 2 * time.Minute},
		apiURL:         releaseAPIURL,
		currentVersion: version,
		executable:     exe,
		goos:           runtime.GOOS,
		goarch:         runtime.GOARCH,
		out:            out,
	}, nil
}

func runUpdate(out io.Writer) error {
	u, err := newUpdater(out)
	if err != nil {
		return err
	}
	return u.run(context.Background())
}

func (u *updater) run(ctx context.Context) error {
	fmt.Fprintln(u.out, "Checking for updates...")
	release, err := u.latestRelease(ctx)
	if err != nil {
		return err
	}
	latest := release.TagName

	if isReleaseVersion(u.currentVersion) {
		if compareVersions(u.currentVersion, latest) >= 0 {
			fmt.Fprintf(u.out, "destiny is up to date (%s).\n", u.currentVersion)
			return nil
		}
		fmt.Fprintf(u.out, "Updating destiny %s -> %s\n", u.currentVersion, latest)
	} else {
		fmt.Fprintf(u.out, "This is a development build (%s); installing release %s\n", u.currentVersion, latest)
	}

	assetName := fmt.Sprintf("destiny-%s-%s", u.goos, u.goarch)
	if u.goos == "windows" {
		assetName += ".exe"
	}
	binaryAsset, ok := findAsset(release, assetName)
	if !ok {
		return fmt.Errorf("release %s has no binary for %s/%s (%s)", latest, u.goos, u.goarch, assetName)
	}
	sumsAsset, ok := findAsset(release, checksumsAsset)
	if !ok {
		return fmt.Errorf("release %s has no %s, so the download can't be verified", latest, checksumsAsset)
	}

	sums, err := u.download(ctx, sumsAsset.URL, maxMetadataSize)
	if err != nil {
		return fmt.Errorf("downloading %s: %w", checksumsAsset, err)
	}
	wantSum, err := checksumFor(sums, assetName)
	if err != nil {
		return err
	}

	binary, err := u.download(ctx, binaryAsset.URL, maxBinarySize)
	if err != nil {
		return fmt.Errorf("downloading %s: %w", assetName, err)
	}
	gotSum := sha256.Sum256(binary)
	if hex.EncodeToString(gotSum[:]) != wantSum {
		return fmt.Errorf("checksum mismatch for %s: the download is corrupt or was tampered with", assetName)
	}

	if err := u.install(ctx, binary, latest); err != nil {
		return err
	}
	fmt.Fprintf(u.out, "Updated destiny to %s (%s)\n", latest, u.executable)
	return nil
}

func (u *updater) latestRelease(ctx context.Context) (githubRelease, error) {
	var release githubRelease
	body, err := u.get(ctx, u.apiURL, maxMetadataSize, "application/vnd.github+json")
	if err != nil {
		return release, fmt.Errorf("checking the latest release: %w", err)
	}
	if err := json.Unmarshal(body, &release); err != nil {
		return release, fmt.Errorf("reading the latest release: %w", err)
	}
	if !isReleaseVersion(release.TagName) {
		return release, fmt.Errorf("latest release has an unexpected version %q", release.TagName)
	}
	return release, nil
}

func (u *updater) download(ctx context.Context, url string, limit int64) ([]byte, error) {
	return u.get(ctx, url, limit, "application/octet-stream")
}

func (u *updater) get(ctx context.Context, url string, limit int64, accept string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "destiny-updater")

	resp, err := u.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, fmt.Errorf("%s: response larger than %d bytes", url, limit)
	}
	return body, nil
}

// install writes the new binary next to the current one, checks that it
// runs and reports the expected version, then atomically renames it over
// the current binary. On any failure the current binary is left untouched.
func (u *updater) install(ctx context.Context, binary []byte, wantVersion string) error {
	dir := filepath.Dir(u.executable)
	// Windows only runs files with an executable extension.
	pattern := ".destiny-update-*"
	if u.goos == "windows" {
		pattern += ".exe"
	}
	tmp, err := os.CreateTemp(dir, pattern)
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return fmt.Errorf("no permission to write to %s; re-run with the permissions needed to replace %s", dir, u.executable)
		}
		return fmt.Errorf("preparing update: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath) // no-op once renamed

	if _, err := tmp.Write(binary); err != nil {
		tmp.Close()
		return fmt.Errorf("writing update: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("writing update: %w", err)
	}
	if err := os.Chmod(tmpPath, 0o755); err != nil {
		return fmt.Errorf("writing update: %w", err)
	}

	runCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(runCtx, tmpPath, "-v").Output()
	if err != nil {
		return fmt.Errorf("the downloaded binary doesn't run on this machine: %w", err)
	}
	if got := strings.TrimSpace(string(output)); got != "destiny "+wantVersion {
		return fmt.Errorf("the downloaded binary reports %q, expected %q", got, "destiny "+wantVersion)
	}

	if u.goos == "windows" {
		return replaceRunningWindowsBinary(tmpPath, u.executable)
	}
	if err := os.Rename(tmpPath, u.executable); err != nil {
		return fmt.Errorf("replacing %s: %w", u.executable, err)
	}
	return nil
}

// replaceRunningWindowsBinary installs newPath as executable. Windows won't
// let a running .exe be overwritten or deleted, but it can be renamed, so
// the current binary is moved aside first and removed on the next run (see
// removeOldBinary). If the new binary can't be put in place, the old one is
// moved back.
func replaceRunningWindowsBinary(newPath, executable string) error {
	old := executable + ".old"
	_ = os.Remove(old) // left over from an earlier update
	if err := os.Rename(executable, old); err != nil {
		return fmt.Errorf("replacing %s: %w", executable, err)
	}
	if err := os.Rename(newPath, executable); err != nil {
		if restoreErr := os.Rename(old, executable); restoreErr != nil {
			return fmt.Errorf("replacing %s: %w (and restoring the previous binary from %s failed: %v)", executable, err, old, restoreErr)
		}
		return fmt.Errorf("replacing %s: %w", executable, err)
	}
	_ = os.Remove(old) // fails while the old binary is still running; cleaned up next run
	return nil
}

// removeOldBinary deletes the binary a previous update on Windows moved
// aside. It is best effort: failures are ignored.
func removeOldBinary() {
	if runtime.GOOS != "windows" {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	_ = os.Remove(exe + ".old")
}

func findAsset(release githubRelease, name string) (githubAsset, bool) {
	for _, a := range release.Assets {
		if a.Name == name {
			return a, true
		}
	}
	return githubAsset{}, false
}

// checksumFor finds name in sha256sum-style output ("<hex>  <name>").
func checksumFor(sums []byte, name string) (string, error) {
	scanner := bufio.NewScanner(bytes.NewReader(sums))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == name {
			sum := strings.ToLower(fields[0])
			if len(sum) != sha256.Size*2 {
				break
			}
			if _, err := hex.DecodeString(sum); err != nil {
				break
			}
			return sum, nil
		}
	}
	return "", fmt.Errorf("no valid checksum for %s in %s", name, checksumsAsset)
}

var releaseVersionPattern = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)$`)

func isReleaseVersion(v string) bool {
	return releaseVersionPattern.MatchString(v)
}

// compareVersions compares two release versions (x.y.z) and returns -1, 0
// or 1. Both must satisfy isReleaseVersion.
func compareVersions(a, b string) int {
	pa := releaseVersionPattern.FindStringSubmatch(a)
	pb := releaseVersionPattern.FindStringSubmatch(b)
	for i := 1; i <= 3; i++ {
		na, _ := strconv.Atoi(pa[i])
		nb, _ := strconv.Atoi(pb[i])
		if na != nb {
			if na < nb {
				return -1
			}
			return 1
		}
	}
	return 0
}
