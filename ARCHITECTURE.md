# Prismanta Architecture

## 1. Core Design Decisions

The camera firmware uses statically allocated C11 and a small ARM assembly entry point. CMake and Ninja drive ARM GCC on camera, Zig CC for the Windows simulator DLL and Clang or GCC for host sanitizer tests.

Studio and the firmware share the numeric version in `studio/release/VERSION`. After pushing the versioned commit to main, run `just release-draft` from a clean Windows checkout with GitHub CLI authenticated. Pass a Markdown file as the optional argument for custom release notes. The command builds Studio and `G100DLDR.BIN` locally, uploads one ZIP and its SHA-256 sidecar to a draft pinned to that commit, and checks both uploaded digests. Review the draft before publishing. GitHub creates the version tag at publication.

The **Prismanta release** workflow is a manual fallback. Run it on main and select **Create a release draft** to upload a draft, or leave the option unchecked to build artifacts only. Pushing a tag does not start a build. Studio checks the latest stable release and downloads the complete package. Writing to an SD card requires a separate confirmation.

Local firmware and simulator builds append `+dev.<8 hex digits>` to the firmware version. CMake hashes the firmware sources and build inputs, including uncommitted edits. Studio reads the ID from the image and compares the full version with `BOOT.RUN` before backing up a confirmed boot. Upgrade and downgrade checks compare only the numeric version. The packaging script configures a separate build with `PRISMANTA_DEVELOPMENT=OFF` for both rehearsals and releases.

The first stable release after v0.6.2 retains the nine-entry ZIP for its updater. Later releases ship only prismanta-studio.exe in the ZIP. Packaging checks published version tags for releases and local tags for rehearsals. Users skipping the transition from v0.6.2 need to download Studio manually.

Windows builds embed the driver helper (RCDATA 10) and third-party licenses (20–23). The release build also embeds the matching G100D firmware (11). Development builds read the adjacent BIN to pick up local rebuilds. Manual firmware selection overrides the default in either build.

Studio uses Go and MyGo. The window and event handlers live in `studio/`. The film, camera, simulator and release packages own the library, device protocol, preview and updates. The same assets under `studio/assets/` feed the desktop, simulator and firmware tests.

`builtin_films.nlut` stores film stocks followed by their alternate scans. Preserve family IDs by inserting new main records after the last main record and before the first alternate scan. Family 74 is retired. The pack holds 100 stocks and 205 alternate scans with distinct grids. The v0.6.1 reader remaps old scan positions and retains separate edits on shared grids.

Families 99–101 use [t3mujinpack HaldCLUTs](https://github.com/t3mujinpack/t3mujinpack/tree/0b421f3e25209ed78253d1724a29cc6255c5e7fe/haldcluts) for Fuji Fortia SP 50, Kodak ColorPlus 200 and Kodak Ektachrome 100 G, respectively. Each source PNG encodes a 144³ RGB cube in raster order with red varying fastest. Normalize each channel to [0, 1], then use `grid(c.grade)` in `studio/film` to sample the unit-domain cube on the camera's 9³ YCbCr grid. The NLUT record names are `Fuji Fortia SP 50`, `Kodak ColorPlus 200` and `Kodak E100G` with group bytes 5, 2 and 5. These are third-party interpretations. Fortia SP is the 2005 stock.

The creator library in `lumix.zip` contains camera-ready 9³ color tables, catalog metadata and bilingual creator notes. To rebuild it from a local export containing `catalog.json` and `luts/<style>/<code> - <title>/`, run `go run ./studio/cmd/lumix <export-directory> <zh-CN-directory>` from the repository root. Each LUT folder supplies a 33³ CUBE file. The English notes come from the catalog overview field. Supply the corresponding zh-CN overview text as UTF-8 files named by code (e.g. `lut_0168.txt`) in the second directory. The home and gallery thumbnails use cached creator images in automatic mode and otherwise render local photos. Selecting Creator sample fetches the original and graded JPEGs on demand and caches them under the user's cache directory. The shelf stores creator codes and edits, and only checked entries enter the camera index.

Rebuild `studio/film/cinema.nlut` with `go run ./studio/cmd/lumix cinema <cube-directory>` using the source names in `studio/cmd/lumix/bake.go`. Studio matches known display transforms by SHA-256 of the source CUBE file. A filename alone cannot trigger log conversion. Both catalog commands run offline. They compare the base and refined grids against the source transform on synthetic colors and the embedded Studio photos, rejecting regressions in RGB or OKLab error and increases over 2% in gradient step error. The resulting 9³ grids are embedded in Studio. Browsing and syncing do not refit them. A custom CUBE is fitted once on import and its table is saved with the shelf.

For strength alone, the firmware blends the identity and source grids directly in 6-bit codes, rounding ties to even. This preserves out-of-gamut corners. Non-native log conversion and other color adjustments still use the RGB pipeline. Studio previews approximate V-Log from the original SDR pixels.

On Windows x64, `studio/build.ps1` sets `CGO_ENABLED=1` and `CC=zig cc -target x86_64-windows-gnu`. The native bridge handles photo processing, device enumeration, WinUSB transfers and safe ejection. Only the separate embedded C driver installer requests elevation. Ordinary Studio operations run with user privileges.

## 2. Target Hardware Constraints: LUMIX G100D (V1.5)

Measured with ARM GCC on the G100D V1.5 development build with film favorites and a 1,024-entry catalog. Each film scan and LUT occupies one index entry. Recheck the ELF symbols after firmware or toolchain changes.

| Region | Address Range | Limit | Usage | Remaining Headroom |
| :--- | :--- | ---: | ---: | ---: |
| `FARPOOL` data below the UI stack | `0x05340000..0x0537AFFF` | 241,664 B | 73,472 B | **168,192 B** |
| `LDR` image, alignment and OSD workspace | `0x05380000..0x053E50BF` | 413,888 B | 366,464 B | **47,424 B** |
| `LDR` (`.bss` + `g_state`) | `0x053E50C0..0x053EFFFF` | 44,864 B | 11,968 B | **32,896 B** |
| `ui_task` RTOS Stack | ThreadX task stack | 12 KiB | — | Monitor via `-fstack-usage` |

The 178,176-byte OSD workspace includes a 47,104-byte buffer shared by the LCD and card operations. Normal and fallback reloads borrow the space from `__osd_start` up to `__bss_start` (225,600 bytes in this build). The linker requires at least 192 KiB of staging capacity and checks that the image including its 16-byte PMFT footer fits with room to detect truncation. Both reload paths verify the PMFT length and CRC before loading. Studio checks the `PRISM:FAV1` firmware marker before syncing film favorites. The resident color strips live in `.bss` and the glyph rasterizer in `.far`. The stack and reload stub remain at fixed addresses.

PMS2 row byte 9 stores film favorites in bit 0 and unpinned LUTs in bit 2. The camera normalizes both to bit 2 in RAM and uses bit 0 for pending toggles until confirmation. Photo and video share favorites.

Date imprint settings use byte 25 and the top two bits of byte 20 in the extended PMS2 header. Both PMS2 layouts store the aspect in bits 2–5 of byte 20. Studio preserves the ratio on sync and clears the retired fill bit.

The JPEG selector snapshots the effects, date settings and frame settings in one 32-bit job. Still submission reads the camera date once. Direct and DMA-backed planes share the same renderer. Crop uses a centered, 16-pixel-aligned window derived from the submitted planes. Both paths stamp the date inside the retained area after optical effects.

On G100D V1.5 the resize, JPEG and EXIF hooks install as a group. Crop matches the source address and dimensions, adjusts the first hardware encode and preview resize, disables the fixed-aspect MPF preview and updates EXIF dimensions. Crop alone needs no extra full-frame DMA buffer or second encode. If hook installation fails, the JPEG keeps its original dimensions. RAW data bypasses this path.

The G100D preview starts at 4:3 and tracks the aspect of the last validated still job in RAM. The menu, live view and simulator show a thin outline with amber corner marks. The live image stays visible outside the frame. The live overlay only fills transparent stock pixels and checks each region for stock redraws without holding display swaps. The camera applies the crop and date stamp to JPEGs only.

### Non-Negotiable Camera Safety Invariants
- **Original-byte verification**: Every runtime RAM hook must verify expected original instructions before patching; refuse and roll back on mismatch.
- **No runtime Flash writes**: Camera-side application code never writes to Flash/EEPROM.
- **Crash-loop breaker & safe start**: Maintain the `PRISM/BOOT.RUN` boot guard and hardware key bypass to guarantee stock recovery.
- **All-core cache maintenance**: Perform D-cache clean/invalidate and all-core I-cache/branch-predictor invalidation (`ICIALLUIS`/`BPIALLIS`) on code patches.
- **Zero dynamic allocation in `firmware/core/`**: No `malloc`/`free`; use fixed-capacity static pools and explicit `(ptr, len, cap)` slices.

## 3. Simulator C ABI Contract

The camera UI and colour core compile into `prismanta_sim.dll`. Development builds run the simulator through `just sim` or Studio's `--sim` option in the same executable. The `studio_release` build excludes simulator support and the release ZIP omits the DLL. The framebuffer is 960 × 640 pixels.

- `init_pack` opens an NLUT pack. `card` mounts a virtual card and `idle` prefetches nearby entries. Studio sets the initial selection in the in-memory layout.
- `open`, `is_open`, `set_lang`, `key` and `touch` drive the shared tabbed menu.
- `lut_active` reports whether grading is enabled. `set_bg_rgb` supplies the viewfinder image.
- `render`, `ready` and `lcd` render the preview, startup notice and timed LCD frames.

The `studio/simulator` package wraps this C ABI. MyGo displays the resulting RGBA frames.

## 4. RAM Installation Flow (G100D V1.5)

- The user enters the engineering service interface (`04DA:2370`) with **Fn4 (AF/AE LOCK) + WB + DISP** at power-on and keeps the battery installed.
- Read-only preflight verifies the two V1.5 version anchors, the stock mount call, and the all-`FF` Stage-1 cave (4 service commands).
- Stage-1 is written with the reliable 16-bit `0x9C` halfword store (44 writes). The 2-halfword mount hook is written only after the full cave read-back passes. The G100D V1.5 service firmware's 32-bit addressed paths (`0x4A` store and `0x48` read) were probed and hang the command channel after its reply header, so they are not used.
- Studio schedules a fresh activation in one service session (4 preflight reads, 44 stage writes, 1 stage read-back, 2 hook writes and 1 hook read-back). This 52-command budget describes the installation sequence. The hardware limit remains unknown. After an interruption, Studio rechecks the actual RAM contents and skips matching words.
- The service mode has no required visual confirmation on the camera display; Studio detects the engineering USB interface (`04DA:2370`) and verifies the version anchors by command.
- The mount-hook entry is RAM-only: it checks the live UI task, restores any runtime hooks from the previous session, clears `.bss`/`.far` and creates or reuses the UI task. The UI task waits for the stock LCD surfaces before reading configuration or the library, installing hooks under original-byte checks, and updating `BOOT.RUN`. Stage-1 keeps the stack 8-byte aligned for its stock calls.
- After activation, the user unplugs USB and performs a normal OFF→ON power cycle without a key combination. The startup hook lives in volatile RAM and is cleared by full power removal or a program-image reload; activation does not write to Flash.

