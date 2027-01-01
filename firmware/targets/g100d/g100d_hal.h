#ifndef PRISMANTA_G100D_HAL_H
#define PRISMANTA_G100D_HAL_H

#include "prismanta_core.h"

#ifdef __cplusplus
extern "C" {
#endif

/* =========================================================================
 * LUMIX DC-G100D (MC3231, fw V1.5) Memory Map & Safety Invariants
 * ========================================================================= */
#define G100D_PROG_BASE        0x04A80000u
#define G100D_FARPOOL_BASE     0x05340000u
#define G100D_FARPOOL_SIZE     0x00040000u /* 256 KiB */
#define G100D_LDR_BASE         0x05380000u
#define G100D_LDR_SIZE         0x00070000u /* 448 KiB window */
#define G100D_BSS_START_ABI    0x053E50C0u
#define G100D_BSS_HARD_CAP     0x053F0000u
#define G100D_TASK_STACK_BYTES 12288u      /* 12 KiB ThreadX task stack */

#define G100D_STYLE_VLOG_L 14u
static inline bool g100d_native_log(uint8_t style, uint8_t custom) {
    return style == G100D_STYLE_VLOG_L || (style >= 7u && style <= 10u && custom == G100D_STYLE_VLOG_L);
}

/* Photo Style bytes. The stock background sync copies the MASTER struct
 * (base 0x06D09840) over the live struct (base 0x0865EE70) and all other
 * copies every ~0.1-0.5 s; the stock color apply reads the master on
 * events (shutter half-press, menu actions). Verified on V1.5 hardware:
 * writing the master propagates to every copy within ~0.5 s, while writing
 * only the live copy is reverted by the sync. s is the selected slot, c its
 * base style; both equal the style byte for the fixed styles:
 * STD=0, VIVID=1, NAT=2, L.MONOD=16, V-Log L=14. */
#define G100D_STYLE_MASTER_S_RAM 0x06D09E04u
#define G100D_STYLE_MASTER_C_RAM 0x06D09E0Eu
#define G100D_STYLE_S_RAM        0x0865F434u /* live copy (sync target) */
#define G100D_STYLE_C_RAM        0x0865F43Eu /* live copy (sync target) */
/* CameraInformation dirty flag 0 (0x06CFA64C + 0x500) triggers 0x04D75A30 ->
 * 0x04E4A360 on the OEM UI thread, packing master (0x06D09850) into 0x06A58EB8.
 * Sensor VSync (rec_ccdvd_frt.c) then pulls it into the imaging engine snapshot
 * at 0x06F339D0 (s @ +0x27, c @ +0x30). */
#define G100D_CAMINFO_DIRTY0_RAM 0x06CFAB4Cu
#define G100D_ENGINE_STYLE_S_RAM 0x06F339F7u
#define G100D_ENGINE_STYLE_C_RAM 0x06F33A00u

/* Fixed stills styles from the MC3231 style table. The stock monochrome
 * check groups Mono (3), L.Monochrome (4) and L.Monochrome D (16).
 * V-Log L switching is experimental. ISO and mode handling stay with the
 * stock camera. Cinelike V/D are not V2/D2. */
static inline int g100d_photo_style_map(uint8_t tag) {
    switch (tag) {
    case PRISMANTA_STYLE_STD: return 0;
    case PRISMANTA_STYLE_VIVD: return 1;
    case PRISMANTA_STYLE_NAT: return 2;
    case PRISMANTA_STYLE_VLOG: return G100D_STYLE_VLOG_L;
    case PRISMANTA_STYLE_MONO: return 3;
    case PRISMANTA_STYLE_LMONO: return 4;
    case PRISMANTA_STYLE_LMONOD: return 16;
    case PRISMANTA_STYLE_LAND:
    case PRISMANTA_STYLE_SCNY: return 5;
    case PRISMANTA_STYLE_PORT: return 6;
    case PRISMANTA_STYLE_CNED: return 11;
    case PRISMANTA_STYLE_CNEV: return 12;
    default: return -1;
    }
}

/* Any MC3231 movie activity flag inhibits still effects and updates. */
static inline bool g100d_movie_busy(uint32_t status, uint8_t flag_a,
                                    uint8_t flag_b, uint8_t flag_c) {
    return status != 0u || flag_a != 0u || flag_b != 0u || flag_c != 0u;
}

#define G100D_CFG_PATH         "a:\\PRISM\\BOOT.CFG"
#define G100D_UPDATE_MARKER_PATH "a:\\PRISM\\UPD.REQ"
#define G100D_UPDATE_STAGE_PATH  "a:\\PRISM\\FW.BIN"
#define G100D_BACKUP_STAGE_PATH  "a:\\PRISM\\FW.BAK"
#define G100D_UPD_PACKAGE_PATH   "a:\\G100DV15.bin"
#define G100D_UPD_HEADER_LEN     32u
#define G100D_UPD_LOADER_VERSION 0x0151u
#define G100D_UPDATE_MARKER_MAGIC "prism-update-v1"
/* Text marker written by Studio after PRISM/FW.BIN is verified:
 *   prism-update-v1
 *   version=<x.y.z>
 *   size=<decimal bytes>
 *   crc32=<8 hex digits, standard IEEE CRC-32 over PRISM/FW.BIN>
 * A healthy boot overwrites a pending marker with "done\n". */

/* =========================================================================
 * 9x9x9 Hardware 3D LUT Format
 *
 * Raw input: 729 nodes x 3 bytes {Y, Cb, Cr}, 6-bit (0..63), indexed as
 *   ((iy * 9) + icb) * 9 + icr
 * Hardware output: 1458 x u16 (2916 bytes) ordered across 8 parity
 * sub-lattices and 8 core/face/edge/corner groups:
 *   packed[2 * n]     = Y (bits 5..0)
 *   packed[2 * n + 1] = Cr (bits 5..0) | (Cb << 6) (bits 11..6)
 * ========================================================================= */
#define G100D_LUT3D_NODES        729u
#define G100D_LUT3D_RAW_BYTES    (G100D_LUT3D_NODES * 3u)   /* 2187 bytes */
#define G100D_LUT3D_PACKED_U16   (G100D_LUT3D_NODES * 2u)   /* 1458 u16 */
#define G100D_LUT3D_PACKED_BYTES (G100D_LUT3D_PACKED_U16 * 2u) /* 2916 bytes */
#define G100D_LUT3D_SEC_OFFSET   0x14E4u

/* =========================================================================
 * Verified G100D V1.5 Key Bitmasks (key table @ 0x05165AB8)
 * ========================================================================= */
#define G100D_KEY_LEFT   0x00000001u
#define G100D_KEY_RIGHT  0x00000002u
#define G100D_KEY_UP     0x00000004u
#define G100D_KEY_DOWN   0x00000008u
#define G100D_KEY_CENTER 0x00000010u /* MENU/SET */
#define G100D_KEY_PLAY   0x00000020u
#define G100D_KEY_DISP   0x00000040u
#define G100D_KEY_DEL    0x00000080u /* Trash / Back */
#define G100D_KEY_FN1    0x00080000u
#define G100D_KEY_FN2    0x00100000u
#define G100D_KEY_FN3    0x00200000u
#define G100D_KEY_FN4    0x00400000u
/* The REC dispatcher uses the physical Fn table at 0x05166370.
 * In menus the Q.MENU button is Delete/Back. */
#define G100D_REC_FN2    G100D_KEY_DEL
#define G100D_REC_FN3    0x00004000u
#define G100D_FN3_MASK   (G100D_REC_FN3 | G100D_KEY_FN3)
#define G100D_FN_AF_AE_LOCK 0x1fu

static inline bool g100d_viewfinder(uint32_t app, uint16_t screen, bool recording) {
    return app == 1u && screen == 0x1001u && !recording;
}
#define G100D_KEY_DIAL_L 0x04000000u
#define G100D_KEY_DIAL_R 0x08000000u

/* Front dial pulse flags live in the key-state struct byte at offset 0x14
 * (bits 0/1 map to stock key events 0x1e/0x1f: front dial left/right). */
#define G100D_FRONT_DIAL_PREV 0x01u
#define G100D_FRONT_DIAL_NEXT 0x02u

/*
 * Provisional half-shutter (S1) bitmask.
 * Override at compile time if confirmed differently against key table 0x05165AB8.
 */
#ifndef G100D_KEY_S1
#define G100D_KEY_S1     0x00000100u
#endif

typedef struct {
    uint8_t enabled;           /* 1 = ON (default), 0 = temporarily disabled */
    uint8_t lang_id;           /* 0 = ZH (default), 1 = EN */
    uint8_t trigger_mode;      /* prismanta_trigger_mode_t */
    uint8_t auto_apply;        /* 0 = OFF, 1 = ON */
    uint8_t half_shutter_exit; /* 0 keep, 1 exit, 2 hide */
} g100d_boot_cfg_t;

typedef enum {
    G100D_BOOT_ACTION_RUN_PRIMARY = 0,
    G100D_BOOT_ACTION_RUN_FALLBACK = 1,
    G100D_BOOT_ACTION_FALLBACK_BAK = 2,
    G100D_BOOT_ACTION_SAFE_BYPASS = 3,
    G100D_BOOT_ACTION_DISABLED = 4,
    G100D_BOOT_ACTION_HALT_FAILED = 5
} g100d_boot_action_t;

/* Decide startup action from BOOT.RUN contents, BOOT.CFG enabled flag,
 * hardware safe-start key state, and whether this entry is a hot reload.
 * Pure, zero-heap, prevents crash-loop oscillation across reboots. */
g100d_boot_action_t g100d_boot_decide(
    const char *boot_run,
    size_t boot_run_len,
    bool cfg_enabled,
    bool safe_key,
    bool is_hot_reload
);

typedef struct {
    bool present;
    uint32_t size;
    uint32_t crc32;
    char version[16];
} g100d_update_marker_t;

bool g100d_update_marker_parse(const char *buf, size_t len, g100d_update_marker_t *out);
uint32_t g100d_crc32(const uint8_t *data, size_t len);
/* Verify G100 magic and required 16-byte PMFT CRC-32 integrity footer. */
bool g100d_verify_image(const uint8_t *data, size_t len);

/* Return true only if hdr starts a G100D (MC3231) 0x0151 persistent-loader UPD
 * package. Rejects restore (0x0152) and stock (0x0150/0x0160+) packages. */
bool g100d_is_loader_upd_header(const uint8_t *hdr, size_t len);

/*
 * Pack 729 x 3-byte 6-bit {Y, Cb, Cr} entries (2187 bytes) into the G100D
 * ISP 1458 x u16 hardware node order (2916 bytes). Pure integer, zero heap.
 */
void g100d_lut3d_pack(uint16_t *packed_out, const uint8_t *ycbcr6_2187);

/* Menu bindings only. Opening gestures are timed in g100d_input.c. */
prismanta_key_t g100d_translate_keys(uint32_t pressed_mask);

/* Populate safe default boot configuration values. */
void g100d_boot_cfg_defaults(g100d_boot_cfg_t *out);

/*
 * Parse key=value lines from a BOOT.CFG buffer into *out (always initialized
 * with safe defaults first). Zero heap allocation.
 * Supported keys: lang=, trigger=, auto_apply=, half_shutter_exit=
 * Returns the number of recognized entries applied (>= 0), or -1 if out is NULL.
 */
int g100d_parse_cfg(const char *buf, size_t len, g100d_boot_cfg_t *out);

/*
 * Verify that `count` 32-bit words at `addr` match `expected` before installing
 * any runtime RAM hook. Returns false on NULL pointers, count == 0, or any mismatch.
 */
bool g100d_verify_original_words(
    const uint32_t *addr,
    const uint32_t *expected,
    size_t count
);

/* Return the static G100D HAL table suitable for prismanta_app_init(). */
const prismanta_hal_t *g100d_target_hal(void);

/* CPU compositor entry for a caller-owned 960 x 640 premultiplied RGBA8 layer.
 * Call on a clean layer, serialized with menu state updates. No LCD I/O. */
bool g100d_draw_osd(uint8_t *rgba, size_t capacity);

#ifdef __cplusplus
}
#endif

#endif /* PRISMANTA_G100D_HAL_H */
