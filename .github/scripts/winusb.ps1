# Build the embedded driver installer separately so only this program needs UAC.
[CmdletBinding()]
param([string]$SignedCatalog, [switch]$OfflineTest)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$usbTarget = ./studio/target.ps1
$wdk = Join-Path $usbTarget 'wdk-usb'
$driver = Join-Path $wdk 'prismanta-winusb.exe'
$usbDir = Join-Path $wdk 'package'
if (!$SignedCatalog -and !$OfflineTest -and (Test-Path -LiteralPath $driver)) {
    $modified = (Get-Item -LiteralPath $driver).LastWriteTimeUtc
    $inputs = Get-ChildItem -Path 'studio/driver/*','studio/camera/g100d.h',$PSCommandPath -File
    if (!($inputs | Where-Object LastWriteTimeUtc -gt $modified)) { return $driver }
}
New-Item -ItemType Directory -Force -Path $usbDir | Out-Null
Copy-Item -LiteralPath 'studio/driver/prismanta.inf' -Destination $usbDir
$catalog = Join-Path $usbDir 'prismanta.cat'
if ($SignedCatalog) {
    # Verify both publisher trust and membership of this exact INF before embedding.
    signtool.exe verify /pa /c $SignedCatalog (Join-Path $usbDir 'prismanta.inf') | Out-Host
    Copy-Item -LiteralPath $SignedCatalog -Destination $catalog
} else {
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
    & $tool "/driver:$usbDir" /os:10_X64,10_VB_X64,10_CO_X64,10_NI_X64,10_GE_X64 | Out-Host
}
if (!(Test-Path -LiteralPath $catalog -PathType Leaf)) { throw 'Missing WinUSB catalog' }
if ($SignedCatalog) { $driver = Join-Path $wdk 'prismanta-winusb-signed.exe' }
$rc = Join-Path $wdk 'driver.rc'
$res = Join-Path $wdk 'driver.res'
Set-Content -LiteralPath $rc -Value ('1 RCDATA "prismanta.inf"' + [Environment]::NewLine + '2 RCDATA "prismanta.cat"') -Encoding ascii
zig rc /i $usbDir /fo $res $rc
$flags = @('-target','x86_64-windows-gnu','-std=c11','-Os','-Wall','-Wextra','-Werror','-Wno-unused-function','studio/driver/main.c',$res,'-lsetupapi','-lcfgmgr32','-lnewdev','-lcrypt32','-lncrypt','-lole32','-luuid','-lshell32')
if ($SignedCatalog) { $flags += '-DSIGNED_CAT' }
if ($OfflineTest) {
    $test = Join-Path $wdk 'catalog-test.exe'
    zig cc @flags -DDRIVER_TEST -o $test
    & $test
    return
}
zig cc @flags -o $driver
$driver
