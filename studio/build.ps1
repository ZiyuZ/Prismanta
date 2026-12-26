[CmdletBinding()]
param([ValidateSet('run','test','build','snap')][string]$Mode='run',[string[]]$StudioArgs,[switch]$Package)
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$root = ./studio/target.ps1
$out = Join-Path $root 'mygo'
New-Item -ItemType Directory -Force -Path $out | Out-Null
$env:GOCACHE = Join-Path $out 'cache'
$env:CGO_ENABLED = '1'
$env:CC = 'zig cc -target x86_64-windows-gnu'
if ($Mode -eq 'snap') { $env:PRISMANTA_SNAP_DIR = Join-Path $out 'screenshots' }
$dll = Join-Path $root 'debug/prismanta_sim.dll'
if (Test-Path -LiteralPath $dll) { $env:PRISMANTA_TEST_DLL = $dll }
if ($Mode -in 'test','snap') { go test -count=1 ./studio/...; exit $LASTEXITCODE }
if ($Mode -eq 'run' -and ($StudioArgs -cmatch '^(-h|--help|-V|--version)$')) {
    go run ./studio @StudioArgs
    exit $LASTEXITCODE
}
$exe = Join-Path $out 'prismanta-studio.exe'
if (!$Package) {
    foreach ($name in 'G100DLDR.BIN','G100DLDR.BIN.version','prismanta_sim.dll') {
        $src = Join-Path $root "debug/$name"
        $dst = Join-Path $out $name
        if ((Test-Path -LiteralPath $src) -and (!(Test-Path -LiteralPath $dst) -or (Get-Item -LiteralPath $src).LastWriteTimeUtc -gt (Get-Item -LiteralPath $dst).LastWriteTimeUtc)) {
            Copy-Item -LiteralPath $src -Destination $dst
        }
    }
}
$device = & ./.github/scripts/winusb.ps1 -SignedCatalog $env:PRISMANTA_RELEASE_CAT
$resource = Join-Path $out 'studio.res'
$rc = Join-Path $out 'studio.rc'
$source = Get-Content studio/app.rc -Raw
$source += "`n10 RCDATA `"$($device.Replace('\','/'))`""
Set-Content -LiteralPath $rc -Value $source -Encoding utf8
zig rc /i studio /fo $resource $rc
go build -ldflags="-H windowsgui -extldflags '`"$resource`"'" -o $exe ./studio
if ($Package -or $Mode -eq 'build') {
    $simResource = Join-Path $out 'sim.res'
    $simRC = Join-Path $out 'sim.rc'
    Set-Content -LiteralPath $simRC -Value '1 ICON "simulator.ico"' -Encoding utf8
    zig rc /i studio /fo $simResource $simRC
    go build -ldflags="-H windowsgui -extldflags '`"$simResource`"'" -o (Join-Path $out 'prismanta-sim.exe') ./studio
}
if ($Mode -eq 'run') { & $exe @StudioArgs }
