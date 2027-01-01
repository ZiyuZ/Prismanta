[CmdletBinding()]
param([switch]$Release)
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$target = ./studio/target.ps1
$env:GOCACHE = Join-Path $target 'mygo/cache'
$version = (Get-Content -LiteralPath studio/release/VERSION -Raw).Trim()
if ($version -cnotmatch '^\d+\.\d+\.\d+$') { throw "Invalid release version" }
$tag = "v$version"
$mode = if ($Release) { 'release' } else { 'rehearsal' }
$out = Join-Path $target "packages/$mode/$tag"
New-Item -ItemType Directory -Force -Path $out | Out-Null
$build = Join-Path $target 'cmake/g100d-package'
cmake --preset g100d-arm-gcc -B $build
cmake --build $build
$firmware = Join-Path $build 'G100DLDR.BIN'
./studio/build.ps1 -Mode build -Package -Firmware $firmware
go run ./studio/cmd/package $tag (Join-Path $target 'mygo/release') $firmware $out
if ($env:GITHUB_OUTPUT) { "packages=$out" | Out-File -FilePath $env:GITHUB_OUTPUT -Append -Encoding utf8 }
