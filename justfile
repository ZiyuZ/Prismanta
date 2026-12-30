set shell := ["pwsh.exe", "-NoLogo", "-NoProfile", "-Command"]

# Show available recipes
default:
    just --list

# Build the development Studio executable with simulator support.
build:
    ./studio/build.ps1 -Mode build

# Build locally and upload a private GitHub release draft for the pushed main commit.
release-draft notes="":
    ./.github/scripts/draft.ps1 -NotesFile '{{replace(notes, "'", "''")}}'

# Check the native desktop and its photo and storage libraries.
check:
    ./studio/build.ps1 -Mode test

# Remove temporary UI build trees without following shared cache links.
clean-ui:
    @$ErrorActionPreference = 'Stop'; \
    $root = ./studio/target.ps1; \
    if (!(Test-Path -LiteralPath $root)) { exit 0 }; \
    for ($dir = Get-Item -LiteralPath $root; $dir.FullName -ne $PWD.Path; $dir = $dir.Parent) { \
        if (!$dir -or $dir.Attributes.HasFlag([IO.FileAttributes]::ReparsePoint)) { throw "Invalid build path: $root" } \
    }; \
    foreach ($stage in Get-ChildItem -LiteralPath $root -Directory -Filter 'ui-stage-*') { \
        if ($stage.Name -notmatch '^ui-stage-[0-9]{13}$' -or $stage.Attributes.HasFlag([IO.FileAttributes]::ReparsePoint)) { continue }; \
        foreach ($link in Get-ChildItem -LiteralPath $stage.FullName -Force -Recurse -Attributes ReparsePoint) { \
            if ($link.LinkType -ne 'Junction' -or $link.Target -ne (Join-Path $root 'mygo/cache')) { throw "Unexpected link: $link" }; \
            Remove-Item -LiteralPath $link.FullName -Force \
        }; \
        Remove-Item -LiteralPath $stage.FullName -Recurse -Force; \
        Write-Output "Removed $($stage.Name)" \
    }

# Launch Studio. --fresh is temporary, --reset clears settings after confirmation.
studio *args:
    @$studioArgs = '{{replace(args, "'", "''")}}'.Split(' ', [StringSplitOptions]::RemoveEmptyEntries); \
    if (!($studioArgs -cmatch '^(-h|--help|-V|--version|--dry-run)$')) { \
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
    cmake --preset {{preset}} -DPRISMANTA_DEVELOPMENT=ON
    cmake --build --preset {{preset}}
    $ErrorActionPreference = 'Stop'; \
    $dir = ./studio/target.ps1 -Preset '{{preset}}'; \
    $dest = Join-Path (./studio/target.ps1) 'debug'; \
    New-Item -ItemType Directory -Force -Path $dest | Out-Null; \
    $src = Get-Item -LiteralPath (Join-Path $dir '{{artifact}}'); $dst = Join-Path $dest $src.Name; \
    if (!(Test-Path -LiteralPath $dst) -or $src.LastWriteTimeUtc -ne (Get-Item -LiteralPath $dst).LastWriteTimeUtc) { Copy-Item -LiteralPath $src.FullName -Destination $dst }; \
    if ('{{preset}}' -eq 'g100d-arm-gcc') { \
        $studio = Join-Path (./studio/target.ps1) 'mygo'; \
        if (Test-Path -LiteralPath (Join-Path $studio 'prismanta-studio.exe')) { Copy-Item -LiteralPath $src.FullName -Destination (Join-Path $studio $src.Name) } \
    }

# Build Prismanta core host tests with ASan/UBSan
sim-test:
    $ErrorActionPreference='Stop'; \
    $out = [IO.Path]::GetRelativePath((Get-Location).Path, (./studio/target.ps1 -Preset test-asan)).Replace('\','/'); \
    if ($IsWindows -and !$env:CC -and !(Get-Command clang,gcc -ErrorAction SilentlyContinue) -and (Get-Command wsl.exe -ErrorAction SilentlyContinue)) { \
        New-Item -ItemType Directory -Force -Path $out | Out-Null; \
        $flags=@('-std=c11','-Wall','-Wextra','-Werror','-Wconversion','-Wshadow','-g','-no-pie','-fsanitize=address,undefined','-fno-omit-frame-pointer','-Ifirmware/core/include','-Ifirmware/hal','-Ifirmware/targets/g100d'); \
        $flags += '-DPRISMANTA_FIRMWARE_VERSION="' + (Get-Content -Raw studio/release/VERSION).Trim() + '"'; \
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
