// Package update implements the auto-update feature: it checks GitHub for a
// newer release, and — when the binary was installed by one of the install
// scripts — updates it in place (Linux) or spawns an updater console window
// (Windows, which cannot replace a running .exe). A binary that was just
// downloaded and run directly is not "registered", so the user is simply sent
// to the releases page instead.
package update

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	repo        = "idkwhattowritehere-production/Evyr"
	latestAPI   = "https://api.github.com/repos/" + repo + "/releases/latest"
	releasesURL = "https://github.com/" + repo + "/releases/latest"
)

// Result describes what Install() did.
type Result int

const (
	ResultNone Result = iota
	// ResultRestart means an updater was spawned and the app must exit so it
	// can replace the binary.
	ResultRestart
	// ResultLink means the binary is not installed system-wide; the browser
	// was opened on the releases page instead.
	ResultLink
	// ResultInPlace means the binary was replaced on disk; a restart applies it.
	ResultInPlace
)

// Release is the subset of the GitHub release payload we need.
type Release struct {
	TagName string `json:"tag_name"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

var httpClient = &http.Client{Timeout: 60 * time.Second}

// Latest fetches the most recent published release.
func Latest() (*Release, error) {
	req, err := http.NewRequest("GET", latestAPI, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Evyr (+https://github.com/"+repo+")")
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("github api: %s", resp.Status)
	}
	var rel Release
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rel); err != nil {
		return nil, err
	}
	if rel.TagName == "" {
		return nil, fmt.Errorf("no release found")
	}
	return &rel, nil
}

// AssetURL returns the download URL of the release asset for the current
// platform (evyr on linux, evyr.exe on windows).
func (r *Release) AssetURL() string {
	want := "evyr"
	if runtime.GOOS == "windows" {
		want = "evyr.exe"
	}
	for _, a := range r.Assets {
		if a.Name == want && a.BrowserDownloadURL != "" {
			return a.BrowserDownloadURL
		}
	}
	return ""
}

// IsNewer reports whether the tag (e.g. "v0.1.15") is newer than the current
// version (e.g. "0.1.14").
func IsNewer(tag, current string) bool {
	t := parseVer(tag)
	c := parseVer(current)
	for i := 0; i < 3; i++ {
		if t[i] != c[i] {
			return t[i] > c[i]
		}
	}
	return false
}

func parseVer(s string) [3]int {
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	var out [3]int
	for i, part := range strings.SplitN(s, ".", 3) {
		if i > 2 {
			break
		}
		n, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil {
			break
		}
		out[i] = n
	}
	return out
}

// Install checks for the newest release and applies it:
//   - Windows, installed via install.ps1: spawn an updater console window and
//     tell the caller to restart (the running exe cannot be replaced).
//   - Linux, binary at a known install location: replace it in place.
//   - Otherwise: open the releases page in the browser.
func Install() (Result, string, error) {
	rel, err := Latest()
	if err != nil {
		return ResultNone, "", err
	}
	asset := rel.AssetURL()
	if asset == "" {
		return ResultNone, "", fmt.Errorf("no asset for %s in %s", runtime.GOOS, rel.TagName)
	}
	res, err := applyUpdate(asset)
	return res, rel.TagName, err
}

// OpenReleases opens the releases page in the system browser.
func OpenReleases() {
	openURL(releasesURL)
}

// Check fetches the latest release and reports whether it is newer than cur.
func Check(cur string) (bool, string, error) {
	rel, err := Latest()
	if err != nil {
		return false, "", err
	}
	return IsNewer(rel.TagName, cur), rel.TagName, nil
}

func download(url, dest string) error {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Evyr (+https://github.com/"+repo+")")
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download: %s", resp.Status)
	}
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		os.Remove(dest)
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Chmod(dest, 0o755)
}
