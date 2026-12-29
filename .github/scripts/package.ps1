[CmdletBinding()]
param(
    [Parameter(Mandatory)][ValidateSet('studio','firmware')][string]$Product,
    [switch]$Release
)
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$target = ./studio/target.ps1
$env:GOCACHE = Join-Path $target 'mygo/cache'
$studio = (Select-String -Path studio/release/version.go -Pattern '^const Studio = "([^"]+)"').Matches[0].Groups[1].Value
$header = Get-Content -Raw firmware/core/include/prismanta_core.h
if ($header -cnotmatch '#define PRISMANTA_FIRMWARE_VERSION "(\d+\.\d+\.\d+)"') { throw "Missing firmware version" }
$firmware = $Matches[1]
$tag = if ($Product -eq 'studio') { "studio-v$studio" } else { "firmware-g100d-v$firmware" }
$mode = if ($Release) { 'release' } else { 'rehearsal' }
if ($Release -and ($env:GITHUB_REF -cne "refs/tags/$tag" -or $env:GITHUB_REPOSITORY -cne 'ZiyuZ/Prismanta')) {
    throw "Expected $tag on ZiyuZ/Prismanta"
}
$inputDir = Join-Path $target "package-input/$mode/$tag"
$out = Join-Path $target "packages/$mode/$tag"
New-Item -ItemType Directory -Force -Path $inputDir,$out | Out-Null
if ($Product -eq 'firmware' -or !$Release) {
    # Rehearse the exact release build without changing the local preset's cache.
    $build = Join-Path $target 'cmake/g100d-package'
    cmake --preset g100d-arm-gcc -B $build -DPRISMANTA_DEVELOPMENT=OFF
    cmake --build $build
    $bin = Join-Path $inputDir 'G100DLDR.BIN'
    Copy-Item -LiteralPath (Join-Path $build 'G100DLDR.BIN') -Destination $bin
}
if ($Product -eq 'studio') {
    ./studio/build.ps1 -Mode build -Package
    Copy-Item -LiteralPath (Join-Path $target 'mygo/release/prismanta-studio.exe') -Destination $inputDir
}
Copy-Item -LiteralPath 'third_party/nova/LICENSE' -Destination (Join-Path $inputDir 'NOVA-LICENSE.txt')
if ($Product -eq 'studio') {
    # Older updaters require the exact archive file list.
    $license = Get-Content -LiteralPath 'third_party/t3mujinpack/LICENSE' -Raw
    Add-Content -LiteralPath (Join-Path $inputDir 'NOVA-LICENSE.txt') -Value "`nt3mujinpack`n`n$license" -Encoding utf8
}
Copy-Item -LiteralPath 'third_party/nova/OFL-Barlow.txt' -Destination (Join-Path $inputDir 'Barlow-OFL.txt')
Copy-Item -LiteralPath 'firmware/core/src/UI_FONT_LICENSE.txt' -Destination (Join-Path $inputDir 'NotoSansSC-OFL.txt')
foreach ($doc in 'README.md','README.zh-CN.md') {
    $text = (Get-Content -LiteralPath $doc -Raw) -replace '(src|srcset)="docs/assets/', '$1="https://raw.githubusercontent.com/ZiyuZ/Prismanta/main/docs/assets/'
    Set-Content -LiteralPath (Join-Path $inputDir $doc) -Value $text -Encoding utf8
}
go run ./studio/cmd/package $mode $tag $inputDir $out $firmware
if ($env:GITHUB_OUTPUT) { "packages=$out" | Out-File -FilePath $env:GITHUB_OUTPUT -Append -Encoding utf8 }
