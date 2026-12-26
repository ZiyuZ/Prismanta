set shell := ["pwsh.exe", "-NoLogo", "-NoProfile", "-Command"]

# Show available recipes
default:
    just --list

# Build Studio and the standalone simulator.
build:
    ./studio/build.ps1 -Mode build

# Check the native desktop and its photo and storage libraries.
check:
    ./studio/build.ps1 -Mode test

# Launch Studio. Use --fresh for a temporary first run or --help for options.
studio *args:
    @$studioArgs = '{{replace(args, "'", "''")}}'.Split(' ', [StringSplitOptions]::RemoveEmptyEntries); \
    if (!($studioArgs -cmatch '^(-h|--help|-V|--version)$')) { \
        $root = (./studio/target.ps1); \
        if (!(Test-Path (Join-Path $root 'debug/prismanta_sim.dll'))) { just sim-build; if ($LASTEXITCODE) { exit $LASTEXITCODE } }; \
        if (!(Test-Path (Join-Path $root 'debug/G100DLDR.BIN')) -and (Get-Command arm-none-eabi-gcc -ErrorAction SilentlyContinue)) { just fw-g100d; if ($LASTEXITCODE) { exit $LASTEXITCODE } } \
    }; \
    ./studio/build.ps1 -Mode run -StudioArgs $studioArgs

# Capture the native desktop and linked camera views.
snap: sim-build
    ./studio/build.ps1 -Mode snap

# Launch the standalone simulator with the current C firmware.
sim *args: sim-build
    @$studioArgs = '--sim {{replace(args, "'", "''")}}'.Split(' ', [StringSplitOptions]::RemoveEmptyEntries); \
    ./studio/build.ps1 -Mode run -StudioArgs $studioArgs

# Device diagnostics and offline simulator smoke captures.
cli command="help" *args:
    @$cmd = '{{replace(command, "'", "''")}}'; \
    $options = '{{replace(args, "'", "''")}}'.Split(' ', [StringSplitOptions]::RemoveEmptyEntries); \
    $env:GOCACHE = Join-Path (./studio/target.ps1) 'mygo/cache'; $env:CC='zig cc -target x86_64-windows-gnu'; $env:CGO_ENABLED='1'; \
    if ($cmd -eq 'sim-smoke') { \
        go run ./studio/cmd/smoke @options; exit $LASTEXITCODE \
    }; \
    if ($cmd -cnotin 'ram-watch','usb-watch','ram-status','ram-activate','usb-read-test') { Write-Output 'sim-smoke --dll PATH [--lut PATH] [--out DIR] | usb-watch [--once] | ram-watch [--once] | ram-status | ram-activate | usb-read-test (read only)'; exit }; \
    go run ./studio/cmd/device $cmd @options

# Build Prismanta's simulator DLL with zig cc
sim-build: (_build-camera "sim-zig-cc" "prismanta_sim.dll")

# Build Prismanta G100D firmware with ARM GCC.
fw-g100d: (_build-camera "g100d-arm-gcc" "G100DLDR.BIN")

_build-camera preset artifact:
    cmake --preset {{preset}}
    cmake --build --preset {{preset}}
    $ErrorActionPreference = 'Stop'; \
    $preset = (Get-Content CMakePresets.json -Raw | ConvertFrom-Json).configurePresets | Where-Object name -eq '{{preset}}'; \
    $dir = $preset.binaryDir.Replace('${sourceDir}', (Get-Location).Path); \
    $dest = Join-Path (./studio/target.ps1) 'debug'; \
    New-Item -ItemType Directory -Force -Path $dest | Out-Null; \
    $src = Get-Item -LiteralPath (Join-Path $dir '{{artifact}}'); $dst = Join-Path $dest $src.Name; \
    if (!(Test-Path -LiteralPath $dst) -or $src.LastWriteTimeUtc -ne (Get-Item -LiteralPath $dst).LastWriteTimeUtc) { Copy-Item -LiteralPath $src.FullName -Destination $dst }

# Build Prismanta core host tests with ASan/UBSan
sim-test:
    $ErrorActionPreference='Stop'; \
    $preset = (Get-Content CMakePresets.json -Raw | ConvertFrom-Json).configurePresets | Where-Object { $_.name -eq 'test-asan' }; \
    $out = $preset.binaryDir.Replace('${sourceDir}/',''); \
    if ($IsWindows -and !$env:CC -and !(Get-Command clang,gcc -ErrorAction SilentlyContinue) -and (Get-Command wsl.exe -ErrorAction SilentlyContinue)) { \
        New-Item -ItemType Directory -Force -Path $out | Out-Null; \
        $flags=@('-std=c11','-Wall','-Wextra','-Werror','-Wconversion','-Wshadow','-g','-no-pie','-fsanitize=address,undefined','-fno-omit-frame-pointer','-Ifirmware/core/include','-Ifirmware/hal','-Ifirmware/targets/g100d'); \
        $core=@('firmware/core/src/prismanta_core.c'); \
        foreach ($suite in 'film_shelf','g100d_ui') { \
            $sources=$core; \
            if ($suite -eq 'g100d_ui') { $sources+=@('firmware/targets/g100d/g100d_hal.c','firmware/targets/g100d/g100d_events.c','firmware/targets/g100d/g100d_font.c','firmware/targets/g100d/g100d_input.c','firmware/targets/g100d/g100d_lcd.c') }; \
            wsl.exe --exec gcc @flags @sources "firmware/tests/$suite.c" -o "$out/$suite"; if ($LASTEXITCODE) {exit $LASTEXITCODE}; \
            wsl.exe --exec env UBSAN_OPTIONS=halt_on_error=1 "$out/$suite" studio/assets/builtin_films.nlut; if ($LASTEXITCODE) {exit $LASTEXITCODE}; \
        } \
    } else { \
        cmake --preset test-asan && cmake --build --preset test-asan && ctest --test-dir $out --output-on-failure \
    }
