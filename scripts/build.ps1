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

# Embed requireAdministrator manifest when rsrc is available.
$rsrc = Join-Path $env:USERPROFILE "go\bin\rsrc.exe"
if (-not (Test-Path $rsrc)) {
    $prevProxy = $env:GOPROXY
    if (-not $env:GOPROXY -or $env:GOPROXY -eq "https://proxy.golang.org,direct") {
        $env:GOPROXY = "https://goproxy.cn,direct"
    }
    go install github.com/akavel/rsrc@latest
    if ($null -ne $prevProxy) { $env:GOPROXY = $prevProxy } else { Remove-Item Env:GOPROXY -ErrorAction SilentlyContinue }
}
if (Test-Path $rsrc) {
    & $rsrc -manifest "cmd/bmctool/bmctool.manifest" -o "cmd/bmctool/rsrc_windows_amd64.syso"
}

# Include Wails production tags so desktop mode works.
go build -tags "production,desktop" -ldflags "-X github.com/bmctool/bmctool/internal/app.Version=$version" -o "bin/bmctool.exe" ./cmd/bmctool
Write-Host "Built bin/bmctool.exe ($version, admin UAC)"
