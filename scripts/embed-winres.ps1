# Embed Windows UAC manifest + app icon as resource ID 3 (required by Wails taskbar).
# Generates cmd/bmctool/rsrc_windows_amd64.syso
$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

$env:Path = "C:\Program Files\Go\bin;$env:USERPROFILE\go\bin;" + $env:Path

$winres = Join-Path $env:USERPROFILE "go\bin\go-winres.exe"
if (-not (Test-Path $winres)) {
    $prevProxy = $env:GOPROXY
    if (-not $env:GOPROXY -or $env:GOPROXY -eq "https://proxy.golang.org,direct") {
        $env:GOPROXY = "https://goproxy.cn,direct"
    }
    go install github.com/tc-hib/go-winres@latest
    if ($null -ne $prevProxy) { $env:GOPROXY = $prevProxy } else { Remove-Item Env:GOPROXY -ErrorAction SilentlyContinue }
}
if (-not (Test-Path $winres)) {
    Write-Warning "go-winres not found; building without embedded icon/manifest"
    return
}

$iconSrc = "assets/icon.png"
if (-not (Test-Path $iconSrc)) {
    Write-Warning "assets/icon.png missing; skipping winres embed"
    return
}

$winresDir = "cmd/bmctool/winres"
New-Item -ItemType Directory -Force -Path $winresDir | Out-Null
Copy-Item -Force "cmd/bmctool/bmctool.manifest" "$winresDir/bmctool.manifest"

Add-Type -AssemblyName System.Drawing
$src = [System.Drawing.Image]::FromFile((Resolve-Path $iconSrc))
try {
    foreach ($n in @(16, 32, 48, 64, 128, 256)) {
        $b = New-Object System.Drawing.Bitmap $n, $n, ([System.Drawing.Imaging.PixelFormat]::Format32bppArgb)
        $g = [System.Drawing.Graphics]::FromImage($b)
        $g.Clear([System.Drawing.Color]::Transparent)
        $g.InterpolationMode = [System.Drawing.Drawing2D.InterpolationMode]::HighQualityBicubic
        $g.SmoothingMode = [System.Drawing.Drawing2D.SmoothingMode]::HighQuality
        $g.DrawImage($src, 0, 0, $n, $n)
        $g.Dispose()
        $b.Save((Join-Path (Get-Location) "$winresDir/icon$n.png"), [System.Drawing.Imaging.ImageFormat]::Png)
        $b.Dispose()
    }
} finally {
    $src.Dispose()
}

$json = @'
{
  "RT_GROUP_ICON": {
    "#3": {
      "0000": [
        "icon256.png",
        "icon128.png",
        "icon64.png",
        "icon48.png",
        "icon32.png",
        "icon16.png"
      ]
    }
  },
  "RT_MANIFEST": {
    "#1": {
      "0000": {
        "manifest": "bmctool.manifest"
      }
    }
  }
}
'@
[IO.File]::WriteAllText((Join-Path (Get-Location) "$winresDir/winres.json"), $json, (New-Object System.Text.UTF8Encoding $false))

Remove-Item "cmd/bmctool/*.syso" -Force -ErrorAction SilentlyContinue
Push-Location "cmd/bmctool"
& $winres make --in winres/winres.json --arch amd64 --out rsrc
if ($LASTEXITCODE -ne 0) { Pop-Location; exit $LASTEXITCODE }
Pop-Location
Write-Host "Embedded winres (icon ID 3 + UAC manifest)"
