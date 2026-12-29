[CmdletBinding()]
param([switch]$Arm, [switch]$Zig)
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true

function Install-PrismantaTool([string]$Url, [string]$Hash, [string]$Tool) {
    $root = Join-Path $env:RUNNER_TEMP "prismanta/$Tool"
    if (!(Test-Path -LiteralPath $root)) {
        $zip = Join-Path $env:RUNNER_TEMP "$Tool.zip"
        Invoke-WebRequest -Uri $Url -OutFile $zip -MaximumRetryCount 3
        if ((Get-FileHash -LiteralPath $zip).Hash -ne $Hash) { throw "Invalid checksum for $Tool" }
        New-Item -ItemType Directory -Path $root -Force | Out-Null
        & "$env:SystemRoot\System32\tar.exe" -xf $zip -C $root
    }
    $exe = Get-ChildItem -File -Depth 2 -LiteralPath $root -Filter "$Tool.exe" | Select-Object -First 1
    if (!$exe) { throw "Missing $Tool" }
    $exe.DirectoryName | Out-File -FilePath $env:GITHUB_PATH -Encoding utf8 -Append
}
if ($Arm) {
    Install-PrismantaTool 'https://developer.arm.com/-/media/Files/downloads/gnu/15.2.rel1/binrel/arm-gnu-toolchain-15.2.rel1-mingw-w64-i686-arm-none-eabi.zip' 'b40db54536d2fdf0ff21f4316b56c1fc4d3b782b792c5b298bcbeaf5eccedb96' 'arm-none-eabi-gcc'
}
if ($Zig) {
    Install-PrismantaTool 'https://ziglang.org/download/0.17.1/zig-x86_64-windows-0.17.1.zip' 'b03f477a1943673e02aca0f570e8030dffd536ce1f45cbc4d3326ec31159562e' 'zig'
}
