//go:build !windows

package update

import (
	"os"
	"os/exec"
	"path/filepath"
)

// applyUpdate replaces the binary in place when it lives at a known install
// location (rename over a running binary is safe on Linux); otherwise the
// releases page is opened in the browser.
func applyUpdate(assetURL string) (Result, error) {
	if ok := tryInPlace(assetURL); ok {
		return ResultInPlace, nil
	}
	openURL(releasesURL)
	return ResultLink, nil
}

func tryInPlace(assetURL string) bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	if filepath.Base(exe) != "evyr" {
		return false
	}
	dir := filepath.Dir(exe)
	if dir != filepath.Join(homeDir(), ".local", "bin") && dir != "/usr/local/bin" {
		return false
	}
	tmp := filepath.Join(dir, ".evyr.update")
	if err := download(assetURL, tmp); err != nil {
		os.Remove(tmp)
		return false
	}
	if err := os.Rename(tmp, exe); err != nil {
		os.Remove(tmp)
		return false
	}
	return true
}

func homeDir() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return h
}

func openURL(url string) {
	exec.Command("xdg-open", url).Start()
}
