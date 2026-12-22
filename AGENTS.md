# AGENTS.md — Prismanta Engineering Rules

Read this file before modifying any code in Prismanta.

## 1. Repository Hygiene & Directory Contract

- **No `.local/` or `.cache/` pollution in tracked code**: Tracked source files, build scripts (`justfile`, `CMakeLists.txt`), and public docs (`README.md`, `README.zh-CN.md`, `ARCHITECTURE.md`) must never depend on untracked local paths or reference repos that won't exist on another contributor's machine.
- **Public vs. Internal separation**: Keep `README.md` and `README.zh-CN.md` strictly user-facing—only document supported hardware/features. Store internal notes, task checklists, and personal helper scripts inside `.local/` (gitignored).
- **NEVER** commit firmware dumps, private keys, compiled `.BIN`/`.elf`/`.dll`/`.exe` files, or anything under `.local/` or `.cache/`.
- Do **not** introduce Python scripts for GUI, end-user installers, or new permanent tools; implement host tools in `crates/` (Rust).

## 2. Camera Firmware Rules (`firmware/`)

- **Language**: Strict **C11** (`-std=c11`) + minimal ARM assembly (`targets/<model>/entry.S`).
- **Zero `malloc`/`free`**: All buffers and state in `firmware/core/` must be statically allocated or backed by caller-provided fixed-capacity buffers.
- **Strict HAL separation**: `firmware/core/` must **never** include target-specific headers (`g100d.h`, `gx80.h`), raw firmware addresses, or inline ARM assembly. All platform interactions go through `firmware/hal/hal.h`.
- **Compiler warnings as errors**: All new C code must compile cleanly under `-Wall -Wextra -Werror -Wshadow -Wconversion`.
- **Memory & stack discipline**:
  - G100D `.bss` headroom is extremely tight (`384 B` in baseline v0.908) and `nova_task` stack is `12 KiB`.
  - Avoid large stack arrays (`>= 512 B`) in functions; check `.su` output from `-fstack-usage` on ARM builds.
  - Never modify linker scripts or pinned trampoline addresses without explicitly verifying symbol layout (`nm`/`size`).
- **Hardware safety**: Never write Flash from camera runtime code; always verify original bytes before installing RAM hooks.

## 3. Host Rust Rules (`crates/`)

- **Thin UI shell**: Keep `crates/prismanta-studio` (GPUI + GPUI Kit) strictly focused on UI layout, theming, and event wiring. Put all reusable logic in `prismanta-lut`, `prismanta-flash`, and `prismanta-sim`.
- **GPUI version discipline**: Pin GPUI and GPUI Kit versions explicitly in `Cargo.toml`; verify API signatures against actual crate source before editing rather than guessing from outdated memory.
- **FFI safety**: Isolate all `unsafe` C DLL calls inside `crates/prismanta-sim` with safe Rust wrappers and bounds-checked RGBA buffers (`960 * 640 * 4`).
- **Build target location**: Cargo builds automatically go to `.local/target` via `.cargo/config.toml`. Do not override this to `target/`.

## 4. Verification Before Reporting Done

- For `firmware/core/` changes: compile simulator DLL (`sim-zig-cc` or host CC) and run host tests with ASan/UBSan enabled; when ARM GCC is available, also verify `g100d-arm-gcc` builds cleanly within memory limits.
- For `crates/` changes: run `cargo check` / `cargo test` for affected crates.
- Never claim hardware/camera execution succeeded unless actually tested on physical hardware by the user.

## 5. Others

- Avoid unnecessary secondary labels and descriptions. Let the layout do the explaining.
