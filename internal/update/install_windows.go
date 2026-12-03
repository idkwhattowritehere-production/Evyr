//go:build windows

package update

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// markerDir holds the file written by scripts/install.ps1 with the directory
// the binary was installed into — the flag that the app is "registered".
func markerDir() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		return ""
	}
	return filepath.Join(base, "evyr")
}

// installDir reports where install.ps1 placed the binary, if it did.
func installDir() (string, bool) {
	m := markerDir()
	if m == "" {
		return "", false
	}
	data, err := os.ReadFile(filepath.Join(m, "install.txt"))
	if err != nil {
		return "", false
	}
	dir := strings.TrimSpace(string(data))
	if dir == "" {
		return "", false
	}
	return dir, true
}

// applyUpdate either spawns the updater console window (registered install) or
// opens the releases page (portable exe).
func applyUpdate(assetURL string) (Result, error) {
	dir, ok := installDir()
	if !ok {
		openURL(releasesURL)
		return ResultLink, nil
	}
	if err := spawnUpdater(dir, assetURL); err != nil {
		// Fall back to the releases page rather than failing silently.
		openURL(releasesURL)
		return ResultLink, err
	}
	return ResultRestart, nil
}

// spawnUpdater writes a small PowerShell script and opens it in a NEW console
// window: Windows cannot replace a running .exe, so this process must exit
// first; the script waits for it, downloads the new build and swaps it in.
func spawnUpdater(dir, assetURL string) error {
	const ps = `param([string]$InstallDir, [int]$ProcId, [string]$AssetUrl)
Write-Host "Updating Evyr..."
for ($i = 0; $i -lt 120; $i++) {
    if (-not (Get-Process -Id $ProcId -ErrorAction SilentlyContinue)) { break }
    Start-Sleep -Milliseconds 500
}
try {
    $tmp = Join-Path $env:TEMP "evyr-update.exe"
    Invoke-WebRequest -UseBasicParsing -Uri $AssetUrl -OutFile $tmp
    Move-Item -Force $tmp (Join-Path $InstallDir "evyr.exe")
    Write-Host "Evyr updated successfully. You can start it again now."
} catch {
    Write-Host "Update failed: $_"
}
Start-Sleep -Seconds 3
`
	m := markerDir()
	if err := os.MkdirAll(m, 0o755); err != nil {
		return err
	}
	script := filepath.Join(m, "update.ps1")
	if err := os.WriteFile(script, []byte(ps), 0o644); err != nil {
		return err
	}
	cmdline := fmt.Sprintf(`start "Evyr Update" powershell -NoProfile -ExecutionPolicy Bypass -File "%s" -InstallDir "%s" -ProcId %d -AssetUrl "%s"`,
		script, dir, os.Getpid(), assetURL)
	cmd := exec.Command("cmd", "/c", cmdline)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} // hide the brief cmd.exe flash
	return cmd.Start()
}

func openURL(url string) {
	exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}
