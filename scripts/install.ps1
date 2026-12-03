# Evyr installer for Windows: downloads the latest release and registers it as
# a console command, so typing `evyr` launches the TUI from anywhere.
#
#   .\install.ps1            install per-user (no admin needed):
#                            %LOCALAPPDATA%\Programs\evyr
#   .\install.ps1 -System    install for all users (run as Administrator):
#                            %ProgramFiles%\Evyr
#
# One-liner (per-user install, no execution-policy changes needed):
#   irm https://raw.githubusercontent.com/idkwhattowritehere-production/Evyr/main/scripts/install.ps1 | iex
#
# No param() block on purpose: the script is designed to also run through
# `| iex`, where a leading param() statement is not allowed.

$ErrorActionPreference = "Stop"
$System = $args -contains "-System"
$repo = "idkwhattowritehere-production/Evyr"

if ($System) {
    $dest = Join-Path $env:ProgramFiles "Evyr"
} else {
    $dest = Join-Path $env:LOCALAPPDATA "Programs\evyr"
}

Write-Host "Fetching the latest Evyr release..."
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
$rel = Invoke-RestMethod -Uri "https://api.github.com/repos/$repo/releases/latest"
$asset = $rel.assets | Where-Object { $_.name -eq "evyr.exe" } | Select-Object -First 1
if (-not $asset) {
    Write-Host "error: could not find evyr.exe in the latest release" -ForegroundColor Red
    exit 1
}

New-Item -ItemType Directory -Force $dest | Out-Null
$tmp = Join-Path $env:TEMP "evyr-download.exe"
Invoke-WebRequest -UseBasicParsing -Uri $asset.browser_download_url -OutFile $tmp
Copy-Item -Force $tmp (Join-Path $dest "evyr.exe")
Remove-Item $tmp

# Record the install location for the in-app updater.
$marker = Join-Path $env:LOCALAPPDATA "evyr"
New-Item -ItemType Directory -Force $marker | Out-Null
Set-Content -Path (Join-Path $marker "install.txt") -Value $dest

# Add the install directory to PATH.
if ($System) {
    $scope = "Machine"
} else {
    $scope = "User"
}
$p = [Environment]::GetEnvironmentVariable("Path", $scope)
if (($p -split ";") -notcontains $dest) {
    [Environment]::SetEnvironmentVariable("Path", "$p;$dest", $scope)
    Write-Host "Added $dest to your $scope PATH."
}

Write-Host "Installed to $dest\evyr.exe"
Write-Host "Restart the terminal, then run:  evyr"
