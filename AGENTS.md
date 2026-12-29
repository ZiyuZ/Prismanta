# AGENTS.md — Prismanta Engineering Rules

Read this file before modifying any code in Prismanta.

## 1. Repository Hygiene & Directory Contract

- **No `.local/` or `.cache/` pollution in tracked code**: Tracked source files, build scripts (`justfile`, `CMakeLists.txt`), and public docs (`README.md`, `README.zh-CN.md`, `ARCHITECTURE.md`) must never depend on untracked local paths or reference repos that won't exist on another contributor's machine.
- **Public vs. Internal separation**: Keep `README.md` and `README.zh-CN.md` strictly user-facing—only document supported hardware/features. Store internal notes, task checklists, and personal helper scripts inside `.local/` (gitignored).
- **NEVER** commit firmware dumps, private keys, compiled `.BIN`/`.elf`/`.dll`/`.exe` files, or anything under `.local/` or `.cache/`.
- Do **not** introduce Python scripts for GUI, end-user installers, or new permanent tools; implement host tools in Go under `studio/` with narrow C interfaces where required.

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

## 3. Host Rules (`studio/`)

- **Thin UI shell**: Use MyGo for native controls and event wiring. Keep business logic in the camera, film, release and simulator packages.
- **Dependencies**: Pin versions in `go.mod`. Check APIs against the selected module source.
- **Native boundaries**: Use Zig as the C compiler for Cgo and the driver helper. Keep WinUSB and DLL calls in their platform packages. Check buffer lengths and never retain Go pointers across calls.
- **Build target location**: Use `studio/target.ps1` to resolve the shared output tree from CMake presets.

## 4. Verification Before Reporting Done

- For `firmware/core/` changes: compile simulator DLL (`sim-zig-cc` or host CC) and run host tests with ASan/UBSan enabled; when ARM GCC is available, also verify `g100d-arm-gcc` builds cleanly within memory limits.
- For Studio changes run `just check` and `just build`. Use `just snap` for UI changes.
- Never claim hardware/camera execution succeeded unless actually tested on physical hardware by the user.

## 5. Others

- Use Conventional Commits (`feat`, `fix`, `refactor`, `docs`, `chore`, `test`, `release`, with optional scope such as `feat(g100d): ...` or `fix(studio): ...`) for all commit messages.
- Avoid unnecessary secondary labels and descriptions. Let the layout do the explaining.
