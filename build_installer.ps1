param(
    [string]$OutputDir = ""
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $MyInvocation.MyCommand.Path

# Auto-detect Go and MinGW windres from PATH or standard Windows install locations
$extraPaths = @()
if (Test-Path 'C:\Program Files\Go\bin') {
    $extraPaths += 'C:\Program Files\Go\bin'
}
$wingetPkgs = Join-Path $env:LOCALAPPDATA 'Microsoft\WinGet\Packages'
if (Test-Path $wingetPkgs) {
    $mingwHit = Get-ChildItem -Path $wingetPkgs -Directory -Filter 'BrechtSanders.WinLibs*' -ErrorAction SilentlyContinue |
        ForEach-Object { Join-Path $_.FullName 'mingw64\bin' } |
        Where-Object { Test-Path $_ } |
        Select-Object -First 1
    if ($mingwHit) { $extraPaths += $mingwHit }
}
if ($extraPaths.Count -gt 0) {
    $env:PATH = ($extraPaths -join ';') + ';' + $env:PATH
}

if ([string]::IsNullOrWhiteSpace($OutputDir)) {
    $OutputDir = Join-Path $root 'dist_release'
}

Write-Host '[1/4] 构建前端静态产物...'
Push-Location "$root\frontend"
pnpm run build
Pop-Location

Write-Host '[2/4] 编译主程序 AniCatcher.exe (含高分屏 Manifest 与图标)...'
Push-Location $root
New-Item -ItemType Directory -Force -Path "$root\build" | Out-Null
Set-Content -Path "app.rc" -Value "IDI_ICON1 ICON `"assets_res/app.ico`"`r`n1 24 `"assets_res/app.manifest`"" -Encoding Ascii
windres -i app.rc -o rsrc_windows_amd64.syso -O coff
Remove-Item app.rc -Force
go build -ldflags="-H windowsgui -s -w" -o "$root\build\AniCatcher.exe" .
Pop-Location

Write-Host '[3/4] 打包安装包载荷 payload.zip...'
$stage = "$root\build\stage"
if (Test-Path $stage) { Remove-Item $stage -Recurse -Force }
New-Item -ItemType Directory -Force -Path "$stage\bin" | Out-Null
Copy-Item "$root\build\AniCatcher.exe" "$stage\AniCatcher.exe" -Force
if (Test-Path "$root\bin\aria2-next.exe") {
    Copy-Item "$root\bin\aria2-next.exe" "$stage\bin\aria2-next.exe" -Force
} elseif (Test-Path "$root\bin\aria2c.exe") {
    Copy-Item "$root\bin\aria2c.exe" "$stage\bin\aria2c.exe" -Force
} else {
    throw 'Missing bin/aria2-next.exe (or bin/aria2c.exe). Please place aria2 binary into bin/ before packaging.'
}
if (Test-Path "$root\bin\bt-peer-blocklist.txt") {
    Copy-Item "$root\bin\bt-peer-blocklist.txt" "$stage\bin\bt-peer-blocklist.txt" -Force
}
Copy-Item "$root\assets_res\app.ico" "$stage\app.ico" -Force

$payloadZip = "$root\installer\payload.zip"
if (Test-Path $payloadZip) { Remove-Item $payloadZip -Force }
Compress-Archive -Path "$stage\*" -DestinationPath $payloadZip -CompressionLevel Optimal
Copy-Item "$root\assets_res\logo.png" "$root\installer\logo.png" -Force
Copy-Item "$root\frontend\public\hero-banner.jpg" "$root\installer\hero-banner.jpg" -Force
Copy-Item "$root\assets_res\app.ico" "$root\installer\app.ico" -Force

Write-Host '[4/4] 编译图形安装程序 AniCatcher-Setup-v1.1.0.exe (含高分屏 Manifest 与图标)...'
Push-Location "$root\installer"
Copy-Item "$root\assets_res\app.manifest" "$root\installer\app.manifest" -Force
Set-Content -Path "setup.rc" -Value "IDI_ICON1 ICON `"app.ico`"`r`n1 24 `"app.manifest`"" -Encoding Ascii
windres -i setup.rc -o rsrc_windows_amd64.syso -O coff
Remove-Item setup.rc -Force

New-Item -ItemType Directory -Force -Path $OutputDir | Out-Null
$portableDir = Join-Path $OutputDir 'AniCatcher-Portable'
if (Test-Path $portableDir) {
    Copy-Item "$stage\*" $portableDir -Recurse -Force
}
$outExe = Join-Path $OutputDir 'AniCatcher-Setup-v1.1.0.exe'
go build -ldflags="-H windowsgui -s -w" -o $outExe .
Pop-Location

Get-Item $outExe | Select-Object FullName, @{N='SizeMB';E={[math]::Round($_.Length/1MB,2)}}
