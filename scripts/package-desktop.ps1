# One-click portable desktop build for Windows.
# Output: dist/BMCTool.exe  (single file, copy anywhere)
$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

$env:Path = "C:\Program Files\Go\bin;$env:USERPROFILE\go\bin;" + $env:Path

if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    Write-Error "Go not found. Install Go 1.22+."
}
if (-not (Get-Command npm -ErrorAction SilentlyContinue)) {
    Write-Error "npm not found. Install Node.js 20+."
}

Write-Host "==> Building frontend"
Push-Location web
if (-not (Test-Path node_modules)) { npm install }
npm run build
Pop-Location

$version = if ($env:BMCTOOL_VERSION) { $env:BMCTOOL_VERSION } else { "0.1.0" }
New-Item -ItemType Directory -Force -Path "dist" | Out-Null

Write-Host "==> Embedding UAC manifest + app icon (Wails taskbar ID 3)"
& "$PSScriptRoot\embed-winres.ps1"
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "==> Building portable desktop exe (Wails production tags, requireAdministrator)"
# Wails REQUIRES -tags production (or use: wails build)
$ldflags = "-H windowsgui -s -w -X github.com/bmctool/bmctool/internal/app.Version=$version"
go build -trimpath -tags "production,desktop" -ldflags $ldflags -o "dist/BMCTool.exe" ./cmd/bmctool
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

$size = (Get-Item "dist/BMCTool.exe").Length / 1MB
Write-Host ""
Write-Host "Done: dist/BMCTool.exe  ($([math]::Round($size, 1)) MB)"
Write-Host "Double-click to run (UAC admin prompt). Requires Microsoft WebView2 Runtime."
Write-Host "Optional browser mode: dist/BMCTool.exe serve --open"
