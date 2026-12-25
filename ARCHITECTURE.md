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
| `nova_task` RTOS Stack | ThreadX task stack | 12 KiB | — | Monitor via `-fstack-usage` |

### Non-Negotiable Camera Safety Invariants
- **Original-byte verification**: Every runtime RAM hook must verify expected original instructions before patching; refuse and roll back on mismatch.
- **No runtime Flash writes**: Camera-side application code never writes to Flash/EEPROM.
- **Crash-loop breaker & safe start**: Maintain `NOVA.RUN`-style boot guard and hardware key bypass to guarantee stock recovery.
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

- The user enters the engineering service interface (`04DA:2370`) once with **Fn4 (AF/AE LOCK) + WB + DISP** at power-on and keeps the battery installed.
- Read-only preflight verifies the two V1.5 version anchors, the stock mount call, and the all-`FF` Stage-1 cave (4 service commands).
- Aligned Stage-1 halfword pairs are written with the verified 32-bit store opcode `0x4A` (16-bit `0x9C` only for an unpaired halfword). A fresh 44-halfword install uses 22 word writes; the 2-halfword mount hook is written only after the full cave read-back passes.
- A complete fresh install uses 30 commands (4 preflight + 22 word writes + 1 cave read-back + 2 hook writes + 1 hook read-back), finishing in one service session with no intermediate reboot; a resumed install writes only the remaining verified prefix.
- After activation, the user unplugs USB and performs a normal OFF→ON power cycle without a key combination. The startup hook lives in volatile RAM. It can survive a short power cycle, but keeping the battery installed does not guarantee retention. Full power removal clears the hook. Activation does not write to Flash.

