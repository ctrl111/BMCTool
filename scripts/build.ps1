# Build web UI (if npm available) then BMCTool CLI.
$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    Write-Error "Go toolchain not found. Install Go 1.22+ then re-run."
}

if (Get-Command npm -ErrorAction SilentlyContinue) {
    Push-Location web
    if (-not (Test-Path node_modules)) { npm install }
    npm run build
    Pop-Location
} else {
    Write-Warning "npm not found; embedding existing internal/webui/dist"
}

New-Item -ItemType Directory -Force -Path "bin" | Out-Null
$version = if ($env:BMCTOOL_VERSION) { $env:BMCTOOL_VERSION } else { "0.0.0-dev" }

# Embed requireAdministrator manifest + icon ID 3 (Wails taskbar).
& "$PSScriptRoot\embed-winres.ps1"
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

# Include Wails production tags so desktop mode works.
go build -tags "production,desktop" -ldflags "-X github.com/bmctool/bmctool/internal/app.Version=$version" -o "bin/bmctool.exe" ./cmd/bmctool
Write-Host "Built bin/bmctool.exe ($version, admin UAC)"
