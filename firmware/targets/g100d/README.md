# LUMIX G100D Target (`firmware/targets/g100d/`)

Platform adaptation layer for Panasonic DC-G100D (MC3231, fw V1.5) implementing `firmware/hal/hal.h` in strict freestanding C11 (zero heap, zero libc runtime assumptions, zero runtime Flash writes).

## Modules

- `g100d_hal.h` / `g100d_hal.c` — Target HAL adapter static library (`prismanta_g100d`):
  - `g100d_lut3d_pack()` — Pure-integer `9×9×9` YCbCr6 (`2,187 B`) to ISP hardware node (`1,458 × u16` / `2,916 B`) packer across the 8 parity sub-lattices and 8 core/face/edge/corner groups.
  - `g100d_translate_keys()` maps the known directional and button masks. Half-shutter identification remains provisional.
  - The distribution file `G100DLDR.BIN` is installed as `PRISM/FW.BIN`. Boot settings, status and backups use `BOOT.CFG`, `BOOT.RUN`, `BOOT.BAK` and `FW.BAK` in the same directory. Switching from the root layout requires a fresh activation.
  - `PRISM/INDEX.PMI` holds the catalog. The runtime reads individual `PRISM/<ID>.LUT` files on demand and caches up to five tables. `PRISM/USER0.DAT` and `USER1.DAT` alternate when saving the film slots, quick LUTs, tuning and camera preferences. The latest valid revision takes precedence over `PRISM/BOOT.CFG`. The PMS2 film count is the total row count minus the stored LUT count. The `PRISM:LIB3` marker identifies the directory layout and film variants. Film records with category zero are alternate scans of the family in index byte 7. Bits 3–7 in slot byte 9 select the scan in catalog order, with zero selecting the primary record.
  - Index byte 6 stores grain in bits 0–1, default warmth in bits 2–4 and default tint in bits 5–7. The offsets are signed. Existing slot settings take precedence. In each on-disk PMS2 row the little-endian word at byte 10 stores shadows and highlights as two signed three-bit fields, then diffusion and halation as two unsigned two-bit fields. Bits 10–15 are reserved. Zero gives a neutral adjustment.
  - `g100d_verify_original_words()` — Pre-patch live RAM instruction word verifier required before installing any hook.
  - `g100d_target_hal()` — Static `prismanta_hal_t` table ready to bind to `prismanta_app_init()` (zero `.bss`/`.data` footprint).

- `g100d_events.c` filters shortcuts before stock dispatch and queues menu input for the UI task. On the still shooting screen (APP 1, screen 0x1001), Fn2 shares the Delete mask and Fn3 uses 0x4000. A click claims the press immediately except for momentary AF/AE LOCK, which passes through and opens Prismanta on a short release. A hold reserves the key for 550 ms. Releasing early sends the press and release in the same stock packet with no repeat bit or later replay. Leaving this screen, recording, queue overflow and display loss cancel pending gestures.
- `g100d_input.c` handles short and long SET, touch scaling and both dials. The front dial changes the top tab without moving focus. Up/down moves focus between rows. Left/right and the rear dial operate the focused row. Both dials control a single available row. Hold SET while turning either dial for 0.1 Hz steps on the shutter frequency value. Fn1 opens tuning, PLAY resets to the film defaults and Back cancels the current edit.
- `g100d_lcd.c` converts premultiplied RGBA to 0xRRGGBBAA words on a 960 × 640 plane with a stride of 1024 words. Each 12-row pass reuses the library's SD scratch space on the same task. The worker checks surface ownership between passes and restores the stock layer on exit. On a fixed film page only the selection borders and the bottom status bar need repainting.
- `g100d_main.c` keeps the mount-hook entry RAM-only (live-task check, old-hook restore, memory clear, task create/reuse). Configuration, library mount, verified hook installation and `BOOT.RUN` updates run on the UI task after the stock LCD surfaces exist. It stages one film or quick LUT at a time. Strength, white balance, contrast, shadows and highlights are baked into 729 nodes. Custom NLUT group `0x8B` stores a V-Log L input table. The standard-style preview uses an approximate transfer curve without gamut conversion. The camera skips that curve when the native style already supplies log input.
- RAM activation can finish in one service mode session. Studio writes the 44-halfword Stage-1 loader with 16-bit `0x9C` stores and verifies it before writing and verifying the 2-halfword mount hook. After an interruption, Studio reads RAM again to determine which halfwords remain. The G100D V1.5 32-bit `0x4A` store and `0x48` read paths are unused because repeated probes hung the service channel mid-reply.
- Still JPEG grain uses the native MC3231 per-photo effect selector. Both caller sites must match before enabling grain. Existing effects, recording, an open menu, inactive grading and expired input heartbeat leave the stock request untouched. Grain is absent from the preview. Optional diffusion and halation require a separate verified still-filter submission site. They default to off and use a bounded highlight mask shared with Studio. The simulator shows live view, while Studio approximates the JPEG effects in RGB. Verify physical JPEG output, grain combinations, burst timing and native V-Log L detection on MC3231 before release.
- After the LCD manager becomes available, the UI task checks the V1.5 swap call before enabling menu input. While the menu is open the display callback keeps the current surface index. The worker renews the hold every iteration, paints only on changes and restores the stock surface before releasing the hold. Display loss, invalid indices and a stalled worker allow stock swaps. This path still needs a camera test.
- `just sim-test` checks clipping, pixel order, alpha, row padding, screen changes and input timing under ASan and UBSan. On Windows without a native GCC or Clang toolchain the recipe uses GCC in the default WSL distribution.

## G100D V1.5 Memory Invariants

| Region | Address Range | Limit | Baseline Headroom |
| :--- | :--- | ---: | ---: |
| `FARPOOL` (`.far` + large `.bss`) | `0x05340000..0x0537FFFF` | 256 KiB | 2,432 B (`0x980`) |
| `LDR` (`.text` + `.rodata` + `.data`) | `0x05380000..0x053E50BF` | 448 KiB window | ~44.5 KiB |
| `LDR` (`.bss` + `g_state`) | `0x053E50C0..0x053EFFFF` | Hard cap `0x053F0000` | **384 B (`0x180`)** |
| UI task stack | RTOS task stack | 12 KiB | Monitored via `-fstack-usage` |

## Safety Invariants

- Always call `g100d_verify_original_words()` before installing any runtime RAM hook; abort and roll back on mismatch.
- Never write Flash/EEPROM from camera runtime code.
- Perform D-cache clean/invalidate and all-core I-cache/branch-predictor invalidation (`ICIALLUIS`/`BPIALLIS`) around code patches.
- Maintain crash-loop boot guard (`a:\PRISM\BOOT.RUN`) and stock-recovery key bypass in the loader.
- `G100D_KEY_S1` is provisional (`0x00000100u`) and must be verified against the live key table (`0x05165AB8`) before enabling the hardware hook.
