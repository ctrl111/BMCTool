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

Write-Host "==> Embedding admin (UAC) manifest"
$rsrc = Join-Path $env:USERPROFILE "go\bin\rsrc.exe"
if (-not (Test-Path $rsrc)) {
  $prevProxy = $env:GOPROXY
  if (-not $env:GOPROXY -or $env:GOPROXY -eq "https://proxy.golang.org,direct") {
    $env:GOPROXY = "https://goproxy.cn,direct"
  }
  go install github.com/akavel/rsrc@latest
  if ($null -ne $prevProxy) { $env:GOPROXY = $prevProxy } else { Remove-Item Env:GOPROXY -ErrorAction SilentlyContinue }
  if ($LASTEXITCODE -ne 0) {
    Write-Warning "rsrc install failed; continuing with runtime UAC elevation only"
  }
}
if (Test-Path $rsrc) {
  & $rsrc -manifest "cmd/bmctool/bmctool.manifest" -o "cmd/bmctool/rsrc_windows_amd64.syso"
  if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
} else {
  Write-Warning "rsrc.exe not found; exe will elevate via ShellExecute runas at startup"
}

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
