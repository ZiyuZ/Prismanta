# Prismanta engineering guidelines

Before editing, read the relevant recipes in `justfile`. If `.local/AGENTS.md` exists, read it for checkout-specific preferences.

## Repository

- Keep tracked code, build scripts and documentation usable from a clean checkout. Keep personal tools, notes and checklists in `.local/`.
- Never commit private keys, firmware dumps, build artifacts (`.BIN`, `.elf`, `.dll`, `.exe`), or files under `.local/` or `.cache/`.
- Keep both READMEs focused on supported hardware and features. Use Conventional Commits, e.g. `fix(studio): preserve card settings`.

## Camera firmware

- Use C11 and minimal ARM assembly in `targets/<model>/entry.S`. Compile cleanly with `-Wall -Wextra -Werror -Wshadow -Wconversion`.
- Keep target headers, raw firmware addresses and assembly out of `firmware/core/`. Route platform access through `firmware/hal/hal.h`.
- Use static or caller-provided fixed-capacity buffers in the core. No heap allocation.
- Check current ARM build output for memory headroom. On G100D, check `.bss` and `FARPOOL` against the linker limits. The UI task has a 12 KiB stack. Avoid local arrays of 512 bytes or more and inspect `.su` files for stack usage.
- Verify symbol layout with `nm` and `size` when changing linker scripts or pinned trampoline addresses.
- Never write Flash from camera runtime code. Verify original bytes before installing RAM hooks.

## Studio

- Write desktop tools and installers in Go under `studio/`. Use MyGo for controls and event wiring. Keep business logic in the camera, film, release and simulator packages.
- Keep UI copy concise and update Chinese and English together.
- Pin dependencies in `go.mod` and check APIs against the pinned source. Resolve build paths through `studio/target.ps1`.
- Use Zig for Cgo and the driver helper. Keep C interfaces narrow and WinUSB and DLL calls in platform packages. Validate buffer lengths and never retain Go pointers across calls.

## Data and verification

- Preserve source colors by default. Do not add subjective grading or effects without user choice. Base automatic color conversions on verified source data or explicit metadata.
- Regenerate disposable development data. Skip migrations for unpublished formats and support at most the previous published format. Protect photos, user work and production data.
- Focus regression coverage on real failures such as lost card settings. Preserve runtime safety checks and firmware memory limits.
- Distinguish build results and simulator observations from behavior verified on a physical camera.
