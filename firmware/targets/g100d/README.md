# LUMIX G100D Target (`firmware/targets/g100d/`)

This directory will host the G100D V1.5 platform adaptation layer implementing `firmware/hal/hal.h`:

- `entry.S` — `G100` magic header, Thumb entry, and pinned runtime trampolines
- `g100d.ld` — Linker script enforcing `FARPOOL` (`0x05340000`, 256 KiB) and `LDR` (`0x05380000`, 448 KiB, `.bss` cap `0x053F0000`)
- `plat_g100d.c` — ThreadX RTOS task (`12 KiB` stack), OSD/framebuffer, keys/touch, SD I/O, and original-byte-verified RAM hooks
