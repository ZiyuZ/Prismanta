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
$inputDir = Join-Path $target "package-input/$mode/$tag"
$out = Join-Path $target "packages/$mode/$tag"
New-Item -ItemType Directory -Force -Path $inputDir,$out | Out-Null
$build = Join-Path $target 'cmake/g100d-package'
cmake --preset g100d-arm-gcc -B $build -DPRISMANTA_DEVELOPMENT=OFF
cmake --build $build
Copy-Item -LiteralPath (Join-Path $build 'G100DLDR.BIN') -Destination $inputDir
./studio/build.ps1 -Mode build -Package -Firmware (Join-Path $inputDir 'G100DLDR.BIN')
Copy-Item -LiteralPath (Join-Path $target 'mygo/release/prismanta-studio.exe') -Destination $inputDir

Copy-Item -LiteralPath 'third_party/nova/LICENSE' -Destination (Join-Path $inputDir 'NOVA-LICENSE.txt')
$license = Get-Content -LiteralPath 'third_party/t3mujinpack/LICENSE' -Raw
Add-Content -LiteralPath (Join-Path $inputDir 'NOVA-LICENSE.txt') -Value "`nt3mujinpack`n`n$license" -Encoding utf8
Copy-Item -LiteralPath 'third_party/nova/OFL-Barlow.txt' -Destination (Join-Path $inputDir 'Barlow-OFL.txt')
Copy-Item -LiteralPath 'firmware/core/src/UI_FONT_LICENSE.txt' -Destination (Join-Path $inputDir 'NotoSansSC-OFL.txt')
foreach ($doc in 'README.md','README.zh-CN.md') {
    $text = (Get-Content -LiteralPath $doc -Raw) -replace '(src|srcset)="docs/assets/', '$1="https://raw.githubusercontent.com/ZiyuZ/Prismanta/main/docs/assets/'
    Set-Content -LiteralPath (Join-Path $inputDir $doc) -Value $text -Encoding utf8
}
# The first release after v0.6.2 must still satisfy its nine-entry updater.
$tags = if ($Release) {
    git ls-remote --tags --refs https://github.com/ZiyuZ/Prismanta.git 'refs/tags/v*' | ForEach-Object { ($_ -split '/')[-1] }
} else {
    git tag --list 'v*'
}
$previous = $tags | Where-Object {
    $_ -cmatch '^v[0-9]+\.[0-9]+\.[0-9]+$' -and
    [version]$_.Substring(1) -gt [version]'0.6.2' -and [version]$_.Substring(1) -lt [version]$version
}
$format = if ($previous) { 'standalone' } else { 'legacy' }
go run ./studio/cmd/package $tag $inputDir $out $format
if ($env:GITHUB_OUTPUT) { "packages=$out" | Out-File -FilePath $env:GITHUB_OUTPUT -Append -Encoding utf8 }
