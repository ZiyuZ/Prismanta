[CmdletBinding()]
param([ValidateSet('run','test','build','snap')][string]$Mode='run',[string[]]$StudioArgs,[switch]$Package,[string]$Firmware)
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$root = ./studio/target.ps1
$out = Join-Path $root 'mygo'
New-Item -ItemType Directory -Force -Path $out | Out-Null
$env:GOCACHE = Join-Path $out 'cache'
$env:CGO_ENABLED = '1'
$env:CC = 'zig cc -target x86_64-windows-gnu'
$dll = Join-Path $out 'prismanta_sim.dll'
if (Test-Path -LiteralPath $dll) { $env:PRISMANTA_TEST_DLL = $dll }
if ($Mode -eq 'snap') {
    $env:PRISMANTA_SNAP_DIR = Join-Path $out 'screenshots'
    go test -count=1 -run '^Test(Screenshots|Simulator|VLogCard)$' ./studio ./studio/simulator
    exit $LASTEXITCODE
}
if ($Mode -eq 'test') { go test ./studio/...; exit $LASTEXITCODE }
if ($Mode -eq 'run' -and ($StudioArgs -cmatch '^(-h|--help|-V|--version)$')) {
    go run ./studio @StudioArgs
    exit $LASTEXITCODE
}
$exe = Join-Path $out 'prismanta-studio.exe'
$device = & ./.github/scripts/winusb.ps1 -SignedCatalog $env:PRISMANTA_RELEASE_CAT
$resource = Join-Path $out 'studio.res'
$rc = Join-Path $out 'studio.rc'
$source = Get-Content studio/app.rc -Raw
$source += "`n10 RCDATA `"$($device.Replace('\','/'))`""
if ($Package) {
    if (!$Firmware) { throw 'Package builds require -Firmware' }
    $image = (Resolve-Path -LiteralPath $Firmware).Path.Replace('\','/')
    $source += "`n11 RCDATA `"$image`""
}
Set-Content -LiteralPath $rc -Value $source -Encoding utf8
zig rc /i studio /fo $resource $rc
$flags = @()
$ldflags = "-H windowsgui -extldflags '-Wl,--subsystem,windows `"$resource`"'"
if ($Package) {
    $exe = Join-Path $out 'release/prismanta-studio.exe'
    $flags = @('-tags=studio_release', '-trimpath', '-buildvcs=false')
    $ldflags = "-s -w $ldflags"
}
go build @flags "-ldflags=$ldflags" -o $exe ./studio
if ($Mode -eq 'run') { & $exe @StudioArgs }
