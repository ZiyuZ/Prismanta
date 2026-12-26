# Prismanta Architecture

## 1. Core Design Decisions

1. **Two-Language Boundary (`C11` + `Rust`)**:
   - **Camera side (`firmware/`)**: Strict static-allocation **C11** + minimal ARM Thumb-2 assembly (`entry.S`). No Zig or Rust `no_std` on camera due to extreme RAM/BSS headroom limits and the need for GCC `-fstack-usage` and exact linker-script control.
   - **Host side (`crates/`)**: Standard **Rust** workspace providing CLI build/asset tools, USB flasher, LUT manager, and **Prismanta Studio** (native GPU-accelerated GUI using **GPUI Kit 1.0** on official GPUI 0.3). No Python GUI or Python end-user runtime dependency.
2. **Compiler & Build System Separation**:
   - **Camera firmware**: `arm-none-eabi-gcc` (`-mcpu=cortex-a7 -mthumb -Os -ffreestanding -nostdlib`).
   - **PC simulator DLL & host tests**: `zig cc` (pinned version, `-target x86_64-windows-gnu` for zero-setup Windows DLLs) or Clang with `-fsanitize=address,undefined`.
   - **Build orchestration**: `CMake + Ninja` (for C/ASM targets, exporting `compile_commands.json`) and `Cargo` (for Rust crates).
3. **Thin UI Shell Principle**:
   - `prismanta-studio` (GPUI) contains **only** UI rendering and user-event dispatch.
   - All domain logic lives in headless Rust crates (`prismanta-lut`, `prismanta-flash`, `prismanta-sim`), isolating the project from GPUI `0.x` API churn.

## 2. Target Hardware Constraints: LUMIX G100D (V1.5)

Measured from the LUMIX G100D V1.5 RAM layout baseline:

| Region | Address Range | Limit | Baseline Usage (v0.908) | Remaining Headroom |
| :--- | :--- | ---: | ---: | ---: |
| `FARPOOL` (`.far` + large `.bss`) | `0x05340000..0x0537FFFF` | 256 KiB | 259,712 B | **2,432 B (`0x980`)** |
| `LDR` (`.text` + `.rodata` + `.data`) | `0x05380000..0x053E50BF` | 448 KiB window | 413,216 B | ~44.5 KiB (below `0x053F0000`) |
| `LDR` (`.bss` + `g_state`) | `0x053E50C0..0x053EFFFF` | Hard cap `0x053F0000` | 44,480 B | **384 B (`0x180`)** |
| `ui_task` RTOS Stack | ThreadX task stack | 12 KiB | — | Monitor via `-fstack-usage` |

### Non-Negotiable Camera Safety Invariants
- **Original-byte verification**: Every runtime RAM hook must verify expected original instructions before patching; refuse and roll back on mismatch.
- **No runtime Flash writes**: Camera-side application code never writes to Flash/EEPROM.
- **Crash-loop breaker & safe start**: Maintain the `PRISM/BOOT.RUN` boot guard and hardware key bypass to guarantee stock recovery.
- **All-core cache maintenance**: Perform D-cache clean/invalidate and all-core I-cache/branch-predictor invalidation (`ICIALLUIS`/`BPIALLIS`) on code patches.
- **Zero dynamic allocation in `firmware/core/`**: No `malloc`/`free`; use fixed-capacity static pools and explicit `(ptr, len, cap)` slices.

## 3. Simulator C ABI Contract

The camera UI and colour core compile into `prismanta_sim.dll`. The host loads the full `prismanta_sim_*` interface at startup. The framebuffer is 960 × 640 pixels.

- `init_pack`, `card`, `idle` and `select` manage the preview and SD card data.
- `open`, `is_open`, `set_lang`, `key` and `touch` drive the shared tabbed menu.
- `lut_active`, `set_hud_demo` and `set_bg_rgb` control the viewfinder.
- `render`, `ready` and `lcd` render the preview, startup notice and timed LCD frames.

`crates/prismanta-sim` wraps this C ABI via `libloading`, and `crates/prismanta-studio` blits the RGBA buffer directly onto a GPUI Canvas/texture.

## 4. RAM Installation Flow (G100D V1.5)

- The user enters the engineering service interface (`04DA:2370`) with **Fn4 (AF/AE LOCK) + WB + DISP** at power-on and keeps the battery installed.
- Read-only preflight verifies the two V1.5 version anchors, the stock mount call, and the all-`FF` Stage-1 cave (4 service commands).
- Stage-1 is written with the reliable 16-bit `0x9C` halfword store (44 writes). The 2-halfword mount hook is written only after the full cave read-back passes. The G100D V1.5 service firmware's 32-bit store paths (`0x4A` and `0x48`) were probed and hang the command channel after its reply header, so they are not used.
- A fresh install spans two service sessions: the first writes 27 halfwords (4 preflight + 27 writes + 1 cave read-back = 32 commands), and the second writes the remaining 17 halfwords plus the hook (4 preflight + 17 writes + 1 cave read-back + 2 hook writes + 1 hook read-back = 25 commands). A resumed install writes only the remaining verified prefix; each halfword is stored once.
- The service mode has no required visual confirmation on the camera display; Studio detects the engineering USB interface (`04DA:2370`) and verifies the version anchors by command.
- The mount-hook entry is RAM-only: it checks the live UI task, restores any runtime hooks from the previous session, clears `.bss`/`.far` and creates or reuses the UI task. The UI task waits for the stock LCD surfaces before reading configuration or the library, installing hooks under original-byte checks, and updating `BOOT.RUN`. Stage-1 keeps the stack 8-byte aligned for its stock calls.
- After activation, the user unplugs USB and performs a normal OFF→ON power cycle without a key combination. The startup hook lives in volatile RAM and is cleared by full power removal or a program-image reload; activation does not write to Flash.

