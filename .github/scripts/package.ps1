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
function Get-PrismantaBuildDirectory([string]$Name) {
    $preset = (Get-Content CMakePresets.json -Raw | ConvertFrom-Json).configurePresets | Where-Object name -eq $Name
    return $preset.binaryDir.Replace('${sourceDir}', (Get-Location).Path)
}
if ($Product -eq 'firmware' -or !$Release) {
    cmake --preset g100d-arm-gcc
    cmake --build --preset g100d-arm-gcc
    $bin = Join-Path $inputDir 'G100DLDR.BIN'
    Copy-Item -LiteralPath (Join-Path (Get-PrismantaBuildDirectory g100d-arm-gcc) 'G100DLDR.BIN') -Destination $bin
    Set-Content -LiteralPath "$bin.version" -Value "$firmware $((Get-FileHash -LiteralPath $bin).Hash)" -Encoding ascii
}
if ($Product -eq 'studio') {
    cmake --preset sim-zig-cc
    cmake --build --preset sim-zig-cc
    ./studio/build.ps1 -Mode build -Package
    foreach ($file in 'prismanta-studio.exe','prismanta-sim.exe') {
        Copy-Item -LiteralPath (Join-Path $target "mygo/$file") -Destination (Join-Path $inputDir $file)
    }
    Copy-Item -LiteralPath (Join-Path (Get-PrismantaBuildDirectory sim-zig-cc) 'prismanta_sim.dll') -Destination $inputDir
}
Copy-Item -LiteralPath 'third_party/nova/LICENSE' -Destination (Join-Path $inputDir 'NOVA-LICENSE.txt')
Copy-Item -LiteralPath 'third_party/nova/OFL-Barlow.txt' -Destination (Join-Path $inputDir 'Barlow-OFL.txt')
Copy-Item -LiteralPath 'firmware/core/src/UI_FONT_LICENSE.txt' -Destination (Join-Path $inputDir 'NotoSansSC-OFL.txt')
foreach ($doc in 'README.md','README.zh-CN.md') {
    $text = (Get-Content -LiteralPath $doc -Raw) -replace '(src|srcset)="docs/assets/', '$1="https://raw.githubusercontent.com/ZiyuZ/Prismanta/main/docs/assets/'
    Set-Content -LiteralPath (Join-Path $inputDir $doc) -Value $text -Encoding utf8
}
go run ./studio/cmd/package $mode $tag $inputDir $out
if ($env:GITHUB_OUTPUT) { "packages=$out" | Out-File -FilePath $env:GITHUB_OUTPUT -Append -Encoding utf8 }
