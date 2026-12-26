# Dot-source before building Studio. The helper is a build input, never a separate ZIP entry.
[CmdletBinding()]
param([string]$SignedCatalog)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$usbTarget = (cargo metadata --locked --format-version 1 --no-deps | ConvertFrom-Json).target_directory
$wdk = Join-Path $usbTarget 'wdk-usb'
$usbDir = Join-Path $wdk 'package'
New-Item -ItemType Directory -Force -Path $usbDir | Out-Null
Copy-Item -LiteralPath 'crates/prismanta-flash/driver/prismanta.inf' -Destination $usbDir
$env:PRISMANTA_USB_CAT = Join-Path $usbDir 'prismanta.cat'
if ($SignedCatalog) {
    # Verify both publisher trust and membership of this exact INF before embedding.
    signtool.exe verify /pa /c $SignedCatalog (Join-Path $usbDir 'prismanta.inf')
    Copy-Item -LiteralPath $SignedCatalog -Destination $env:PRISMANTA_USB_CAT
    $env:PRISMANTA_SIGNED_CAT = '1'
} else {
    $env:PRISMANTA_SIGNED_CAT = $null
    $inf2cat = Get-Command Inf2Cat.exe -ErrorAction SilentlyContinue
    if ($inf2cat) {
        $tool = $inf2cat.Source
    } else {
        $version = '10.0.26100.6584'
        $toolsPath = 'c/bin/10.0.26100.0/x86'
        $tool = Join-Path $wdk "$toolsPath/Inf2Cat.exe"
        if (!(Test-Path -LiteralPath $tool)) {
            $zip = Join-Path $wdk "wdk-$version.zip"
            Invoke-WebRequest "https://api.nuget.org/v3-flatcontainer/microsoft.windows.wdk.x64/$version/microsoft.windows.wdk.x64.$version.nupkg" -OutFile $zip -MaximumRetryCount 3
            if ((Get-FileHash -LiteralPath $zip).Hash -ne 'C393D03DFB640B5C92F546B32F6770EF68CD3AAF691956E7D66D8E2C28A1B55E') {
                throw 'Invalid WDK package'
            }
            & "$env:SystemRoot\System32\tar.exe" -xf $zip -C $wdk $toolsPath
        }
    }
    & $tool "/driver:$usbDir" /os:10_X64,10_VB_X64,10_CO_X64,10_NI_X64,10_GE_X64
}
if (!(Test-Path -LiteralPath $env:PRISMANTA_USB_CAT -PathType Leaf)) { throw 'Missing WinUSB catalog' }
cargo build --locked --release -p prismanta-flash --bin prismanta-winusb
$env:PRISMANTA_USB_HELPER = Join-Path $usbTarget 'release/prismanta-winusb.exe'
