set shell := ["pwsh.exe", "-NoLogo", "-NoProfile", "-Command"]

# Show available recipes
default:
    just --list

# Check the Rust workspace (CLI & Prismanta Studio)
check:
    cargo check --workspace

# Launch Studio with the current loader when the ARM toolchain is available
studio: sim-build
    if (Get-Command arm-none-eabi-gcc -ErrorAction SilentlyContinue) { just fw-g100d; exit $LASTEXITCODE }
    . ./.github/scripts/winusb.ps1; cargo run -p prismanta-studio

# Capture Studio pages to screenshots/ beside the executable. Example: just snap firmware dark en 960x640
snap page="all" theme="light" lang="zh" size="1220x760":
    cargo run -p prismanta-studio --features snapshots --bin prismanta-snap -- "{{page}}" "{{theme}}" "{{lang}}" "{{size}}"

# Capture both Studio editors and the camera window following their selections
snap-linked theme="light" lang="zh" size="1220x760": sim-build
    cargo run -p prismanta-studio --features snapshots --bin prismanta-snap -- linked "{{theme}}" "{{lang}}" "{{size}}"

# Build (incrementally) and launch the standalone camera simulator
sim *args: sim-build
    cargo run -p prismanta-sim --bin prismanta-sim -- {{args}}

# Run prismanta-cli
cli *args:
    cargo run -p prismanta-cli -- {{args}}

# Build Prismanta's simulator DLL with zig cc
sim-build:
    cmake --preset sim-zig-cc
    cmake --build --preset sim-zig-cc
    $ErrorActionPreference = 'Stop'; \
    $preset = (Get-Content CMakePresets.json -Raw | ConvertFrom-Json).configurePresets | Where-Object { $_.name -eq 'sim-zig-cc' }; \
    $dir = $preset.binaryDir.Replace('${sourceDir}', (Get-Location).Path); \
    $dest = Join-Path (cargo metadata --format-version 1 --no-deps | ConvertFrom-Json).target_directory 'debug'; \
    New-Item -ItemType Directory -Force -Path $dest | Out-Null; \
    $dll = Join-Path $dir 'prismanta_sim.dll'; $copy = Join-Path $dest 'prismanta_sim.dll'; \
    if (!(Test-Path -LiteralPath $copy) -or (Get-FileHash -LiteralPath $dll).Hash -ne (Get-FileHash -LiteralPath $copy).Hash) { Copy-Item -LiteralPath $dll -Destination $copy }

# Exercise the actual DLL and render the normal debug UI in a hidden window
sim-check: sim-build
    $env:PRISMANTA_TEST_DLL = Join-Path (cargo metadata --format-version 1 --no-deps | ConvertFrom-Json).target_directory 'debug/prismanta_sim.dll'; \
    cargo test -p prismanta-sim --test simulator -- --ignored
    cargo run -p prismanta-sim --bin prismanta-sim -- --check-ui

# Capture the whole simulator window beside the executable
sim-snap: sim-build
    cargo run -p prismanta-sim --bin prismanta-sim --features snapshots -- --snap

# Build Prismanta core host tests with ASan/UBSan
sim-test:
    $ErrorActionPreference='Stop'; \
    $preset = (Get-Content CMakePresets.json -Raw | ConvertFrom-Json).configurePresets | Where-Object { $_.name -eq 'test-asan' }; \
    $out = $preset.binaryDir.Replace('${sourceDir}/',''); \
    if ($IsWindows -and !$env:CC -and !(Get-Command clang,gcc -ErrorAction SilentlyContinue) -and (Get-Command wsl.exe -ErrorAction SilentlyContinue)) { \
        New-Item -ItemType Directory -Force -Path $out | Out-Null; \
        $flags=@('-std=c11','-Wall','-Wextra','-Werror','-Wconversion','-Wshadow','-g','-no-pie','-fsanitize=address,undefined','-fno-omit-frame-pointer','-Ifirmware/core/include','-Ifirmware/hal','-Ifirmware/targets/g100d','-Ithird_party/nova'); \
        $core=@('firmware/core/src/prismanta_core.c','third_party/nova/canister.c'); \
        foreach ($suite in 'film_shelf','g100d_ui') { \
            $sources=$core; \
            if ($suite -eq 'g100d_ui') { $sources+=@('firmware/targets/g100d/g100d_hal.c','firmware/targets/g100d/g100d_events.c','firmware/targets/g100d/g100d_font.c','firmware/targets/g100d/g100d_input.c','firmware/targets/g100d/g100d_lcd.c') }; \
            wsl.exe --exec gcc @flags @sources "firmware/tests/$suite.c" -o "$out/$suite"; if ($LASTEXITCODE) {exit $LASTEXITCODE}; \
            wsl.exe --exec env UBSAN_OPTIONS=halt_on_error=1 "$out/$suite" crates/prismanta-lut/assets/builtin_films.nlut; if ($LASTEXITCODE) {exit $LASTEXITCODE}; \
        } \
    } else { \
        cmake --preset test-asan && cmake --build --preset test-asan && ctest --test-dir $out --output-on-failure \
    }

# Build Prismanta G100D firmware target with ARM GCC
fw-g100d:
    cmake --preset g100d-arm-gcc
    cmake --build --preset g100d-arm-gcc
    $ErrorActionPreference = 'Stop'; \
    $preset = (Get-Content CMakePresets.json -Raw | ConvertFrom-Json).configurePresets | Where-Object { $_.name -eq 'g100d-arm-gcc' }; \
    $dir = $preset.binaryDir.Replace('${sourceDir}', (Get-Location).Path); \
    $metadata = cargo metadata --format-version 1 --no-deps | ConvertFrom-Json; \
    $dest = Join-Path $metadata.target_directory 'debug'; \
    New-Item -ItemType Directory -Force -Path $dest | Out-Null; \
    $bin = Join-Path $dest 'G100DLDR.BIN'; \
    Copy-Item -LiteralPath (Join-Path $dir 'G100DLDR.BIN') -Destination $bin; \
    $image = [Text.Encoding]::ASCII.GetString([IO.File]::ReadAllBytes($bin)); \
    if ($image -cnotmatch 'Prismanta v([0-9]{1,5}\.[0-9]{1,5}\.[0-9]{1,5})\x00') { throw 'Missing firmware version' }; \
    $version = $Matches[1]; \
    $hash = (Get-FileHash -LiteralPath $bin -Algorithm SHA256).Hash; \
    Set-Content -LiteralPath "$bin.version" -Value "$version $hash" -Encoding ascii
