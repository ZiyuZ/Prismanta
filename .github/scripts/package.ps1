[CmdletBinding()]
param(
    [Parameter(Mandatory)][ValidateSet('studio','firmware')][string]$Product,
    [switch]$Release
)
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$metadata = cargo metadata --locked --format-version 1 --no-deps | ConvertFrom-Json
$target = $metadata.target_directory
$studio = ($metadata.packages | Where-Object name -eq 'prismanta-studio').version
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
    . ./.github/scripts/winusb.ps1 -SignedCatalog $env:PRISMANTA_RELEASE_CAT
    cargo test --locked -p prismanta-flash --bin prismanta-winusb
    cmake --preset sim-zig-cc
    cmake --build --preset sim-zig-cc
    cargo build --release --locked -p prismanta-studio --bin prismanta-studio -p prismanta-sim --bin prismanta-sim
    foreach ($file in 'prismanta-studio.exe','prismanta-sim.exe') {
        Copy-Item -LiteralPath (Join-Path $target "release/$file") -Destination $inputDir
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
cargo build --locked -p prismanta-update --bin prismanta-release
& (Join-Path $target 'debug/prismanta-release.exe') $mode $tag $inputDir $out
if ($env:GITHUB_OUTPUT) { "packages=$out" | Out-File -FilePath $env:GITHUB_OUTPUT -Append -Encoding utf8 }
