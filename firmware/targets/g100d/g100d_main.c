/* g100d_main.c - Prismanta minimal standalone G100D (MC3231, fw V1.5) runtime entry.
 *
 * Strict freestanding C11, zero heap, zero libc, zero runtime Flash writes.
 * All RAM code patches verify stock instruction words via g100d_verify_original_words()
 * before installation and roll back atomically on any mismatch.
 */

#include "g100d_hal.h"
#include "g100d_events.h"
#include "g100d_font.h"
#include "g100d_jpeg.h"
#include "g100d_lut_swap.h"
#include "prismanta_photo.h"
#include "prismanta_stamp.h"
#include "g100d_reload.h"
#include "prismanta_core.h"
#include "prismanta_library.h"

/* =========================================================================
 * Verified G100D V1.5 Firmware Addresses (program base = 0x04A80000)
 * ========================================================================= */
#define FW_THUMB_FN(ret, name, off, ...) \
    static ret (* const name)(__VA_ARGS__) = \
        (ret (*)(__VA_ARGS__))((G100D_PROG_BASE + (off)) | 1u)

#define FW_ARM_FN(ret, name, off, ...) \
    static ret (* const name)(__VA_ARGS__) = \
        (ret (*)(__VA_ARGS__))(G100D_PROG_BASE + (off))

typedef struct {
    uint8_t raw[0x20];
} g100d_fs_file_t;

/* File I/O (SD card a:\) */
FW_THUMB_FN(int, fw_fs_open,   0x3E4968u, g100d_fs_file_t *f, const char *path, int mode, int access);
FW_THUMB_FN(int, fw_fs_read,   0x3E4B26u, g100d_fs_file_t *f, void *buf, uint32_t len);
FW_THUMB_FN(int, fw_fs_write,  0x3E4B64u, g100d_fs_file_t *f, const void *buf, uint32_t len);
FW_THUMB_FN(int, fw_fs_close,  0x3E4B18u, g100d_fs_file_t *f);
FW_THUMB_FN(int, fw_fs_remove, 0x3A571Eu, const char *path);

/* ARM D-cache helpers (used around SD DMA reads/writes) */
FW_ARM_FN(void, fw_dcache_clean_inv, 0x4A4050u, void *addr, uint32_t len);
FW_ARM_FN(void, fw_dcache_clean,     0x4A4164u, void *addr, uint32_t len);

/* Interrupt masking for atomic 2-halfword RAM patches */
FW_THUMB_FN(uint32_t, fw_irq_lock,    0x2FA680u, void);
FW_THUMB_FN(void,     fw_irq_restore, 0x2FA68Cu, uint32_t state);

/* AVIO display plane visibility (0x04C0280A): client slot 14 is unused by
 * stock firmware. Active live-view mask is 0x99 (master 0x80 | video 0x10 |
 * UI GFX 0x08 | OSD0 overlay 0x01). Clearing bit 0 (0xFE) hides the upper
 * OSD0 overlay (level gauge, AF frames, grid) while keeping our menu visible. */
FW_THUMB_FN(int, fw_avio_set_visibility, 0x18280Au,
            uint32_t output, uint32_t client, uint32_t mask, uint32_t sync_cb);
#define G100D_AVIO_VIS_SYNC_CB   0x04C04F4Fu
#define G100D_AVIO_VIS_CLIENT    14u
#define G100D_AVIO_VIS_HIDE_OSD0 0xFEu
#define G100D_AVIO_VIS_ALL       0xFFu

/* Verified live key state (read at boot for safe-start bypass) */
#define G100D_KEY_LIVE_STATE   0x06D1EC54u
#define G100D_TCB_BASE         0x06DD3888u
#define G100D_TCB_STRIDE       0x144u

/* Verified RAM hook sites and stock Thumb-2 BL halfwords */
#define G100D_LUT_HOOK_RAM     (G100D_PROG_BASE + 0x1F239Au) /* 0x04C7239A: bl 0x04C7194C */
#define G100D_LUT_ORIG_HW0     0xF7FFu
#define G100D_LUT_ORIG_HW1     0xFAD7u

#define G100D_KEY_HOOK_RAM     (G100D_PROG_BASE + 0x2A2D1Au) /* 0x04D22D1A: bl 0x04D20AE8 */
#define G100D_KEY_ORIG_HW0     0xF7FDu
#define G100D_KEY_ORIG_HW1     0xFEE5u

#define G100D_TOUCH1_HOOK_RAM  (G100D_PROG_BASE + 0x40C636u) /* 0x04E8C636: bl 0x04E8C104 */
#define G100D_TOUCH1_ORIG_HW0  0xF7FFu
#define G100D_TOUCH1_ORIG_HW1  0xFD65u

#define G100D_TOUCH2_HOOK_RAM  (G100D_PROG_BASE + 0x40CCD0u) /* 0x04E8CCD0: bl 0x04E8C104 */
#define G100D_TOUCH2_ORIG_HW0  0xF7FFu
#define G100D_TOUCH2_ORIG_HW1  0xFA18u

/* ISP 3D LUT section field offsets (relative to sec = image + G100D_LUT3D_SEC_OFFSET) */
#define G100D_LUT_SEC_FLAGS    0x004u
#define G100D_LUT_SEC_REG04    0x006u
#define G100D_LUT_SEC_MODE     0x008u
#define G100D_LUT_SEC_NODES    0x00Cu
#define G100D_LUT_SEC_SIG      0xB70u
#define G100D_LUT_MODE_CUSTOM  7u
/* NLUT nodes carry absolute Y, Cb and Cr. 0x05 only applies chroma,
 * dropping the tone curve from both film simulations and imported LUTs. */
#define G100D_LUT_FLAGS_CUSTOM 0x07u

#define PRISM_RUN_PATH         "a:\\PRISM\\BOOT.RUN"
#define PRISM_STATE_MAGIC      0x4D535250u /* 'PRSM' */

#define PRISM_BOOT_ACTIVE        1u
#define PRISM_BOOT_SAFE_BYPASS   2u
#define PRISM_BOOT_CRASH_SKIPPED 3u
#define PRISM_BOOT_VERIFY_FAILED 4u
#define PRISM_BOOT_UI_FAILED     5u
#define PRISM_BOOT_DISABLED      6u
#define PRISM_BOOT_FAILED_HALT   7u

#define PRISM_FLAG_HOT_RELOAD    0x01u
#define PRISM_FLAG_FALLBACK_BAK  0x02u
#define PRISM_FLAG_LOADER_ARMED  0x04u

#define PRISM_HOOK_LUT           0x01u
#define PRISM_HOOK_KEY           0x02u
#define PRISM_HOOK_TOUCH1        0x04u
#define PRISM_HOOK_TOUCH2        0x08u
#define PRISM_HOOK_DISPLAY       0x10u
#define PRISM_HOOK_FONT          0x20u
#define PRISM_HOOK_JPEG_A        0x40u
#define PRISM_HOOK_JPEG_B        0x80u
#define PRISM_HOOK_STILL         0x100u
#define PRISM_HOOK_CROP          0x200u
#define PRISM_HOOK_EFC           0x400u

/* Linker-provided NOLOAD region bounds */
extern uint32_t __bss_start[];
extern uint32_t __bss_end[];
extern uint32_t __far_start[];
extern uint32_t __far_data_end[];
extern uint8_t __osd_start[];

/* Assembly helpers and trampolines (entry.S) */
extern void g100d_icache_inv_all(void);
extern void g100d_dcache_clean_range(const void *addr, uint32_t len);
extern void g100d_reload_switch(uint32_t stack_top, uint32_t entry) __attribute__((noreturn));
extern const uint8_t g100d_reload_stub_start[], g100d_reload_stub_end[];
extern void prismanta_lut_tramp(void);
extern void prismanta_key_tramp(void);
extern void prismanta_touch_tramp(void);
extern void prismanta_display_tramp(void);
extern void prismanta_jpeg_tramp(void);
uint32_t prismanta_display_hold(uint32_t *index);

/* Public entry & hook callbacks (called from entry.S) */
int prismanta_g100d_entry(uint32_t stage1_calls);
void prismanta_lut_hook_pre(uint8_t *sec);
void prismanta_key_hook_pre(uint32_t *kbuf);
uint32_t prismanta_touch_hook_pre(const uint16_t *pkt);

/* =========================================================================
 * Runtime State (lean .bss + bulk buffers in .far)
 * ========================================================================= */
typedef struct {
    uint32_t magic;
    uint32_t boot_calls;
    uint32_t boot_status;
    uint32_t hooks_mask;
    uint32_t lut_calls;
    uint32_t key_calls;
    uint32_t touch_calls;
    uint32_t lut_ready;
    uint32_t lut_enabled;
    uint32_t serial;
    uint32_t staged_lut_index;
    uint32_t staged_tuning;
    uint32_t staged_tone;
    int32_t  cfg_applied;
    int32_t  last_file_rc;
    uint32_t task_id;
    uint32_t boot_flags;
} prismanta_g100d_state_t;

static prismanta_g100d_state_t g_state;
static prismanta_app_t g_app;
static g100d_boot_cfg_t g_boot_cfg;
static g100d_events_t g_events;
static uint32_t g_packed_front;
static uint8_t g_ui_stack[G100D_TASK_STACK_BYTES]
    __attribute__((section(".far.stack"), aligned(64)));
_Static_assert(sizeof(g_ui_stack) == 0x3000u, "UI stack must match fixed reload layout");
_Static_assert(G100D_RELOAD_CONTROL + sizeof(g100d_reload_control_t) <= G100D_RELOAD_STUB_ADDR,
               "reload control overlaps stub");
_Static_assert(G100D_RELOAD_STUB_ADDR + G100D_RELOAD_STUB_MAX <= G100D_RELOAD_REGION_END,
               "reload stub exceeds reserved region");
_Static_assert(G100D_UI_STACK_TOP <= G100D_RELOAD_CONTROL,
               "reload control overlaps UI stack");

bool g100d_draw_osd(uint8_t *rgba, size_t capacity) {
    prismanta_fb_t fb = { PRISMANTA_SIM_WIDTH, PRISMANTA_SIM_HEIGHT, rgba };
    return prismanta_app_draw_osd(&g_app, &fb, capacity);
}

/* Large buffers live in FARPOOL (256 KiB) to preserve tight .bss headroom. */
static uint16_t g_packed_lut[2][G100D_LUT3D_PACKED_U16]
    __attribute__((section(".far"), aligned(64)));
static uint8_t g_cfg_buf[512]
    __attribute__((section(".far"), aligned(64)));
/* The menu borrows this data for its lifetime. Keep it off the task stack. */
static prismanta_library_t g_library
    __attribute__((section(".far"), aligned(64)));
/* Keep the resident color strips out of the reload staging area. */
static pm_swatch_table_t g_swatches;
static pm_workspace_t workspace __attribute__((section(".osd"), aligned(64)));
_Static_assert(G100D_BAND_BYTES <= sizeof(workspace.pixels), "OSD band must fit the shared workspace");
_Static_assert(PRISMANTA_INFO_WIDTH * PRISMANTA_INFO_HEIGHT * 4u <= sizeof(workspace.pixels),
               "Live readout must fit the shared workspace");

/* =========================================================================
 * Minimal freestanding memory & SD helpers
 * ========================================================================= */
static void zero_u32_range(uint32_t *start, uint32_t *end) {
    for (uint32_t *p = start; p < end; ++p) {
        *p = 0u;
    }
}

static void zero_bytes(void *dst, size_t len) {
    uint8_t *p = (uint8_t *)dst;
    for (size_t i = 0u; i < len; ++i) {
        p[i] = 0u;
    }
}

static size_t ascii_len(const char *s) {
    size_t n = 0u;
    while (s[n] != '\0') {
        ++n;
    }
    return n;
}

static bool ascii_starts_with(const char *buf, size_t len, const char *prefix) {
    size_t i = 0u;
    while (prefix[i] != '\0') {
        if (i >= len || buf[i] != prefix[i]) {
            return false;
        }
        ++i;
    }
    return true;
}

static int sd_read_file(const char *path, void *dst, uint32_t max_len) {
    g100d_fs_file_t f;
    zero_bytes(&f, sizeof(f));
    int rc = fw_fs_open(&f, path, 2, 0);
    g_state.last_file_rc = rc;
    if (rc < 0) {
        return -1;
    }
    fw_dcache_clean_inv(dst, max_len);
    int n = fw_fs_read(&f, dst, max_len);
    fw_dcache_clean_inv(dst, max_len);
    (void)fw_fs_close(&f);
    return n;
}

static int sd_write_bytes(const char *path, const void *text, uint32_t len) {
    g100d_fs_file_t f;
    zero_bytes(&f, sizeof(f));
    int rc = fw_fs_open(&f, path, 1, 1);
    g_state.last_file_rc = rc;
    if (rc < 0) {
        return -1;
    }
    fw_dcache_clean((void *)(uintptr_t)text, len);
    int n = fw_fs_write(&f, text, len);
    if (fw_fs_close(&f) < 0) return -1;
    return n;
}

static bool record_boot(const char *text) {
    const uint32_t size = (uint32_t)ascii_len(text);
    if (sd_write_bytes(PRISM_RUN_PATH, text, size) == (int)size) return true;
    g_state.last_file_rc = -1;
    return false;
}

static int sd_write_file(const char *path, const char *text) {
    return sd_write_bytes(path, text, (uint32_t)ascii_len(text));
}

static int profile_read(const char *leaf, void *dst, size_t cap) {
    char path[22];
    for (size_t i = 0; i < 9u; ++i) path[i] = "a:\\PRISM\\"[i];
    const size_t n = ascii_len(leaf);
    if (n > 12u) return -1;
    for (size_t i = 0; i <= n; ++i) path[9u+i] = leaf[i];
    return sd_read_file(path, dst, (uint32_t)cap);
}

static int layout_write(const char *leaf, const void *src, size_t len) {
    if (len > PM_LAYOUT_BYTES) return -1;
    return sd_write_bytes(leaf[4] == '1' ? "a:\\PRISM\\USER1.DAT" : "a:\\PRISM\\USER0.DAT",
                          src, (uint32_t)len);
}

/* =========================================================================
 * Safe-Start Key Bypass (BOOT.RUN state machine lives in g100d_hal.c)
 * ========================================================================= */
static bool safe_start_requested(void) {
    const volatile uint32_t live = *(const volatile uint32_t *)G100D_KEY_LIVE_STATE;
    return (live & (G100D_KEY_DISP | G100D_KEY_DEL)) != 0u;
}

/* =========================================================================
 * Verified RAM Thumb-2 BL Hook Patching (with atomic rollback)
 * ========================================================================= */
typedef struct {
    uint32_t site_ram;
    uint16_t orig_hw0;
    uint16_t orig_hw1;
    uint32_t tramp_addr;
    uint32_t mask_bit;
} g100d_hook_desc_t;

static bool encode_t2_bl(uint32_t src_addr, uint32_t dst_addr, uint16_t out[2]) {
    const int32_t delta = (int32_t)((dst_addr & ~1u) - (src_addr + 4u));
    if (delta < -16777216 || delta > 16777214) {
        return false;
    }
    const uint32_t d = (uint32_t)delta;
    const uint32_t s = (d >> 24u) & 1u;
    const uint32_t i1 = (d >> 23u) & 1u;
    const uint32_t i2 = (d >> 22u) & 1u;
    const uint32_t imm10 = (d >> 12u) & 0x3FFu;
    const uint32_t imm11 = (d >> 1u) & 0x7FFu;
    const uint32_t j1 = (~(i1 ^ s)) & 1u;
    const uint32_t j2 = (~(i2 ^ s)) & 1u;
    out[0] = (uint16_t)(0xF000u | (s << 10u) | imm10);
    out[1] = (uint16_t)(0xD000u | (j1 << 13u) | (j2 << 11u) | imm11);
    return true;
}

static uint32_t read_site_word_aligned(uint32_t site_ram) {
    /* Read halfword-by-halfword to avoid unaligned 32-bit faults on 2-byte sites. */
    const volatile uint16_t *p = (const volatile uint16_t *)site_ram;
    return (uint32_t)p[0] | ((uint32_t)p[1] << 16u);
}

static void write_site_halfwords(uint32_t site_ram, const uint16_t hw[2]) {
    const uint32_t irq_state = fw_irq_lock();
    if ((site_ram & 3u) == 0u) {
        *(volatile uint32_t *)(uintptr_t)site_ram =
            (uint32_t)hw[0] | ((uint32_t)hw[1] << 16u);
    } else {
        volatile uint16_t *p = (volatile uint16_t *)(uintptr_t)site_ram;
        p[0] = hw[0];
        p[1] = hw[1];
    }
    g100d_dcache_clean_range((const void *)(uintptr_t)site_ram, 4u);
    g100d_icache_inv_all();
    fw_irq_restore(irq_state);
}

static bool verify_hook_site(const g100d_hook_desc_t *h) {
    const uint32_t live_word = read_site_word_aligned(h->site_ram);
    const uint32_t expected_word =
        (uint32_t)h->orig_hw0 | ((uint32_t)h->orig_hw1 << 16u);
    return g100d_verify_original_words(&live_word, &expected_word, 1u);
}

static bool hook_patch_word(const g100d_hook_desc_t *h, uint16_t patch_hw[2]) {
    return encode_t2_bl(h->site_ram, h->tramp_addr, patch_hw);
}

static bool hook_site_is_current_patch(const g100d_hook_desc_t *h) {
    uint16_t patch_hw[2];
    if (!hook_patch_word(h, patch_hw)) return false;
    const uint32_t ours =
        (uint32_t)patch_hw[0] | ((uint32_t)patch_hw[1] << 16u);
    return read_site_word_aligned(h->site_ram) == ours;
}

static bool decode_t2_bl_target(uint16_t hw0, uint16_t hw1,
                                uint32_t src, uint32_t *target) {
    if ((hw0 & 0xF800u) != 0xF000u || (hw1 & 0xD000u) != 0xD000u) {
        return false;
    }
    const uint32_t s = ((uint32_t)hw0 >> 10u) & 1u;
    const uint32_t imm10 = (uint32_t)hw0 & 0x3FFu;
    const uint32_t j1 = ((uint32_t)hw1 >> 13u) & 1u;
    const uint32_t j2 = ((uint32_t)hw1 >> 11u) & 1u;
    const uint32_t i1 = (~(j1 ^ s)) & 1u;
    const uint32_t i2 = (~(j2 ^ s)) & 1u;
    const uint32_t imm11 = (uint32_t)hw1 & 0x7FFu;
    uint32_t d = (s << 24u) | (i1 << 23u) | (i2 << 22u) |
                 (imm10 << 12u) | (imm11 << 1u);
    if ((d & 0x01000000u) != 0u) d |= 0xFE000000u;
    *target = src + 4u + d;
    return true;
}

/* A warm restart after an application update can leave the previous build's
 * BL patch at a pinned hook site. Accept it only if it targets the RAM
 * application window; the stock call targets stock program code outside it. */
static bool hook_site_is_legacy_app_patch(const g100d_hook_desc_t *h) {
    const uint32_t live = read_site_word_aligned(h->site_ram);
    uint32_t target = 0u;
    if (!decode_t2_bl_target((uint16_t)(live & 0xFFFFu),
                             (uint16_t)(live >> 16u),
                             h->site_ram, &target)) {
        return false;
    }
    return target >= G100D_LDR_BASE && target < G100D_BSS_START_ABI;
}

static bool hook_site_is_ours(const g100d_hook_desc_t *h) {
    return hook_site_is_current_patch(h) ||
           hook_site_is_legacy_app_patch(h);
}

static const g100d_hook_desc_t g_runtime_hooks[4] = {
    { G100D_LUT_HOOK_RAM,    G100D_LUT_ORIG_HW0,    G100D_LUT_ORIG_HW1,
      (uint32_t)(uintptr_t)&prismanta_lut_tramp,   PRISM_HOOK_LUT },
    { G100D_KEY_HOOK_RAM,    G100D_KEY_ORIG_HW0,    G100D_KEY_ORIG_HW1,
      (uint32_t)(uintptr_t)&prismanta_key_tramp,   PRISM_HOOK_KEY },
    { G100D_TOUCH1_HOOK_RAM, G100D_TOUCH1_ORIG_HW0, G100D_TOUCH1_ORIG_HW1,
      (uint32_t)(uintptr_t)&prismanta_touch_tramp, PRISM_HOOK_TOUCH1 },
    { G100D_TOUCH2_HOOK_RAM, G100D_TOUCH2_ORIG_HW0, G100D_TOUCH2_ORIG_HW1,
      (uint32_t)(uintptr_t)&prismanta_touch_tramp, PRISM_HOOK_TOUCH2 },
};

static const g100d_hook_desc_t g_display_hook = {
    0x054BEB94u, 0xF034u, 0xFB5Du,
    (uint32_t)(uintptr_t)&prismanta_display_tramp, PRISM_HOOK_DISPLAY
};

/* MC3231 V1.5 stock UI thread message bridge. The firmware's UI thread owns
 * both the font engine and the CameraInformation flush (0x04C37C62 -> 0x04D75A30).
 * Private messages request a font batch or mark Dirty Flag 0 without touching
 * stock menus, shutter/AF/AE, or EEPROM shadow. */
static g100d_font_t g_font __attribute__((section(".far"), aligned(64)));
static atomic_uint font_pending;
static atomic_uint style_pending;
static const uint32_t font_tag = 0x50524D46u, font_id = 0x000E70FDu;
static const uint32_t font_tail = 0x474C5950u, style_tail = 0x5354594Cu;
FW_THUMB_FN(int, ui_send, 0x39DCC0u, uint32_t, uint32_t, uint32_t, uint32_t,
            uint32_t, uint32_t, uint32_t, uint32_t);
FW_THUMB_FN(void, ui_dispatch, 0x1B7A8Au, const uint32_t *);
FW_THUMB_FN(int, ui_raster, 0x997E36u, const uint8_t *, const uint16_t *, uint8_t *, int, int);

static bool font_available(void) {
    return read_site_word_aligned((uint32_t)(uintptr_t)ui_raster & ~1u) == 0x4FFFE92Du &&
           read_site_word_aligned((uint32_t)(uintptr_t)ui_send & ~1u) == 0x4FFFE92Du &&
           read_site_word_aligned((uint32_t)(uintptr_t)ui_dispatch & ~1u) == 0x2500B5F0u &&
           *(volatile uint32_t *)0x084752D4u && *(volatile uint32_t *)0x0519FCB0u;
}

static bool style_flush_available(void) {
    return read_site_word_aligned((uint32_t)(uintptr_t)ui_send & ~1u) == 0x4FFFE92Du &&
           read_site_word_aligned((uint32_t)(uintptr_t)ui_dispatch & ~1u) == 0x2500B5F0u &&
           read_site_word_aligned(0x04C37C62u) == 0xFEE5F13Du &&
           read_site_word_aligned(0x04D75ABCu) == 0x20014926u &&
           read_site_word_aligned(0x04D75AC0u) == 0x0500F8C1u;
}

static void font_dispatch(const uint32_t *msg) {
    if (msg && msg[0] == font_tag && !msg[1] && msg[2] == font_id) {
        if (msg[4] == font_tail) {
            if (atomic_load(&font_pending) && font_available()) g100d_font_service(&g_font, ui_raster);
            atomic_store(&font_pending, 0u);
            return;
        }
        if (msg[4] == style_tail) {
            /* Set Dirty Flag 0 on the OEM UI thread; 0x04C37C62 immediately calls
             * 0x04D75A30 -> 0x04E4A360 to publish master into 0x06A58EB8. */
            *(volatile uint32_t *)G100D_CAMINFO_DIRTY0_RAM = 1u;
            atomic_store(&style_pending, 0u);
            return;
        }
    }
    ui_dispatch(msg);
}

static bool post_font(void) {
    atomic_store(&font_pending, 1u);
    if (!ui_send(0xC2u, font_tag, 0u, font_tail, font_id, 0u, 0u, 0u)) return true;
    atomic_store(&font_pending, 0u);
    return false;
}

static const g100d_hook_desc_t g_font_hook = {
    0x04C37C28u, 0xF7FFu, 0xFF2Fu,
    (uint32_t)(uintptr_t)&font_dispatch, PRISM_HOOK_FONT
};

static bool ensure_aligned_hook(const g100d_hook_desc_t *hook);
static bool g_style_dirty;

static void style_set(uint8_t s, uint8_t c) {
    /* RAM-only: write master (sync source) and live copy (instant OSD).
     * Defer the OEM UI thread flush until prismanta_app_update_photo_style()
     * finishes so a restore-then-switch never flashes the intermediate style. */
    *(volatile uint8_t *)G100D_STYLE_MASTER_S_RAM = s;
    *(volatile uint8_t *)G100D_STYLE_MASTER_C_RAM = c;
    *(volatile uint8_t *)G100D_STYLE_S_RAM = s;
    *(volatile uint8_t *)G100D_STYLE_C_RAM = c;
    g_style_dirty = true;
}

static void flush_style_if_dirty(void) {
    if (!g_style_dirty) return;
    g_style_dirty = false;
    __asm__ volatile("dmb sy" ::: "memory");
    if (!style_flush_available() || !ensure_aligned_hook(&g_font_hook)) return;
    if (atomic_exchange(&style_pending, 1u) == 0u) {
        if (ui_send(0xC2u, font_tag, 0u, style_tail, font_id, 0u, 0u, 0u) != 0) {
            atomic_store(&style_pending, 0u);
        }
    }
}

typedef struct {
    uint32_t next_front;
    uint32_t next_serial;
    uint32_t next_enabled;
    uint8_t  target_s;
    uint8_t  target_c;
} g100d_lut_swap_t;

static g100d_lut_swap_t g_swap;
static atomic_uint g_swap_state;
static uint8_t g_swap_wait;

static void cancel_pending_swap(void) {
    g100d_cancel_lut_swap(&g_swap_state, &g_state.staged_lut_index);
    g_swap_wait = 0u;
}

/* V1.5 still development has two callers of the same stock effect selector.
 * Both must be present. The original owns output format, priority and encoding. */
static const g100d_hook_desc_t g_jpeg_hooks[2] = {
    { G100D_PROG_BASE + 0x300224u, 0xF7FFu, 0xFED7u,
      (uint32_t)(uintptr_t)&prismanta_jpeg_tramp, PRISM_HOOK_JPEG_A },
    { G100D_PROG_BASE + 0x30091Cu, 0xF7FFu, 0xFB5Bu,
      (uint32_t)(uintptr_t)&prismanta_jpeg_tramp, PRISM_HOOK_JPEG_B }
};
FW_THUMB_FN(int, fw_jpeg_select, 0x2FFFD6u, uint32_t *, uint32_t *);
static atomic_uint g_jpeg_level;

static bool movie_recording(void) {
    /* Read-only MC3231 status locations from nova-on-g100d V0.913
     * (developer/s9_bridge/task_port.py, p_recording). */
    return g100d_movie_busy(*(const volatile uint32_t *)0x06AF63F0u,
                            *(const volatile uint8_t *)0x06D09E6Du,
                            *(const volatile uint8_t *)0x06D0A3E1u,
                            *(const volatile uint8_t *)0x06D0A3E2u);
}

/* MC3231 still filter queue ABI from nova-on-g100d's task_port.py.
 * Keep the stock worker thread and completion protocol. Only consume
 * requests armed by our own selector, never apply to an OEM filter. */
FW_THUMB_FN(int, fw_still_submit, 0x3D03E0u, uint32_t *, void (*)(void));
FW_THUMB_FN(int, fw_still_copy, 0x3D0666u, uint32_t *);
FW_THUMB_FN(int, fw_still_wait, 0x3B6620u, void);
FW_THUMB_FN(void, fw_still_flush, 0x3C78EAu, void *, uint32_t);
FW_THUMB_FN(void *, fw_still_pool, 0x3778A8u, uint32_t);
FW_THUMB_FN(int, fw_still_resize, 0x1F5F4Au, void *, uint8_t *, void *);
FW_THUMB_FN(int, fw_jpeg_encode, 0x1F5AFCu, void *, uint8_t *, uint32_t *);
FW_THUMB_FN(int, fw_exif_write, 0x2BA056u, void *, void *, uint32_t);
static atomic_uint photo_pending;
static atomic_bool photo_busy;
static atomic_uint photo_aspect;

/* Hardware JPEG crop state shared strictly along the sequential still
 * encode pipeline: still_submit -> still_resize -> jpeg_encode -> exif_write. */
typedef struct {
    uint32_t y_addr;
    uint16_t orig_w, orig_h;
    uint16_t cx, cy, cw, ch;
    uint8_t  active;
    uint8_t  encoded;
} g100d_crop_job_t;

static g100d_crop_job_t g_crop;
static bool g_crop_hooks_ready;

static pm_window_t crop_window_align16(unsigned w, unsigned h, unsigned aspect) {
    if (!aspect || aspect >= PM_RATIO_COUNT) return (pm_window_t){0u, 0u, w, h};
    const unsigned a = pm_ratios[aspect][0], b = pm_ratios[aspect][1];
    unsigned cw = w, ch = h;
    if (w * b > h * a) {
        cw = ((h * a) / b) & ~15u;
    } else {
        ch = ((w * b) / a) & ~15u;
    }
    if (cw < 64u || ch < 64u || (cw == w && ch == h))
        return (pm_window_t){0u, 0u, w, h};
    const unsigned cx = ((w - cw) / 2u) & ~15u;
    const unsigned cy = ((h - ch) / 2u) & ~15u;
    return (pm_window_t){cx, cy, cw, ch};
}

static int crop_still_resize(void *handle, uint8_t *param, void *out) {
    if (g_crop.active && param && !movie_recording()) {
        const uint32_t y_addr = *(const uint32_t *)(param + 8u);
        const uint16_t w = *(const uint16_t *)(param + 40u);
        const uint16_t h = *(const uint16_t *)(param + 42u);
        if (y_addr == g_crop.y_addr && w == g_crop.orig_w && h == g_crop.orig_h) {
            *(int16_t *)(param + 36u) = (int16_t)g_crop.cx;
            *(int16_t *)(param + 38u) = (int16_t)g_crop.cy;
            *(uint16_t *)(param + 40u) = g_crop.cw;
            *(uint16_t *)(param + 42u) = g_crop.ch;
            /* Keep thumbnail/preview aspect proportional inside the stock output box. */
            const uint16_t ow = *(const uint16_t *)(param + 48u);
            const uint16_t oh = *(const uint16_t *)(param + 50u);
            if (ow == 640u && oh == 480u) {
                uint32_t nw = ow, nh = oh;
                if ((uint32_t)g_crop.cw * oh > (uint32_t)g_crop.ch * ow) {
                    nh = (((uint32_t)ow * g_crop.ch) / g_crop.cw) & ~15u;
                } else {
                    nw = (((uint32_t)oh * g_crop.cw) / g_crop.ch) & ~15u;
                }
                if (nw >= 64u && nh >= 64u) {
                    *(uint16_t *)(param + 48u) = (uint16_t)nw;
                    *(uint16_t *)(param + 50u) = (uint16_t)nh;
                }
            }
        }
    }
    return fw_still_resize(handle, param, out);
}

static int crop_jpeg_encode(void *handle, uint8_t *param, uint32_t *out) {
    if (g_crop.active && param && !movie_recording()) {
        const uint32_t y_addr = *(const uint32_t *)(param + 8u);
        const uint16_t w = *(const uint16_t *)(param + 40u);
        const uint16_t h = *(const uint16_t *)(param + 42u);
        if (y_addr == g_crop.y_addr && w == g_crop.orig_w && h == g_crop.orig_h) {
            *(int16_t *)(param + 36u) = (int16_t)g_crop.cx;
            *(int16_t *)(param + 38u) = (int16_t)g_crop.cy;
            *(uint16_t *)(param + 40u) = g_crop.cw;
            *(uint16_t *)(param + 42u) = g_crop.ch;
            *(uint16_t *)(param + 176u) = g_crop.cw;
            *(uint16_t *)(param + 178u) = g_crop.ch;
            /* Disable fixed-aspect MPF preview so playback decodes the cropped main JPEG. */
            param[168u] = 0u;
            g_crop.encoded = 1u;
        }
    }
    return fw_jpeg_encode(handle, param, out);
}

static int crop_exif_write(void *ctx, void *desc, uint32_t mode) {
    if (g_crop.encoded && ctx) {
        uint8_t *exif = (uint8_t *)ctx + 0x1Cu;
        if (*(uint16_t *)(exif + 500u) == g_crop.orig_w &&
            *(uint16_t *)(exif + 502u) == g_crop.orig_h) {
            *(uint16_t *)(exif + 500u) = g_crop.cw;
            *(uint16_t *)(exif + 502u) = g_crop.ch;
        }
        g_crop.active = 0u;
        g_crop.encoded = 0u;
    }
    return fw_exif_write(ctx, desc, mode);
}

/* Transient DRAM scratch borrowed from MC3231 pool 0x10 during still
 * processing (released immediately; 0 static BSS). Reusable by future
 * still-image post-processing steps. */
static void *still_scratch_alloc(uint32_t bytes, uint8_t **out_cpu,
                                 uint32_t *out_len, uint32_t *out_raw) {
    typedef void *(*pool_alloc_fn)(void *, uint32_t);
    typedef void  (*obj_rel_fn)(void *);
    typedef void  (*obj_info_fn)(void *, uint32_t *);
    if (!bytes || !out_cpu || !out_len) return NULL;
    void *pool = fw_still_pool(0x10u);
    if (!pool) return NULL;
    uint32_t *pvt = *(uint32_t **)pool;
    void *obj = ((pool_alloc_fn)(uintptr_t)pvt[3])(pool, bytes);
    ((obj_rel_fn)(uintptr_t)pvt[1])(pool);
    if (!obj) return NULL;
    uint32_t info[3] = {0u, 0u, 0u};
    uint32_t *ovt = *(uint32_t **)obj;
    ((obj_info_fn)(uintptr_t)ovt[3])(obj, info);
    const uint32_t cpu = (info[1] && info[2] >= bytes) ? g100d_pool_plane(info[1], info[2]) : 0u;
    if (!cpu) {
        ((obj_rel_fn)(uintptr_t)ovt[1])(obj);
        return NULL;
    }
    *out_cpu = (uint8_t *)(uintptr_t)cpu;
    *out_len = info[2];
    if (out_raw) *out_raw = info[1];
    return obj;
}

static void still_scratch_free(void *obj, uint8_t *cpu, uint32_t len) {
    typedef void (*obj_rel_fn)(void *);
    if (cpu && len) fw_still_flush(cpu, len);
    if (obj) {
        uint32_t *ovt = *(uint32_t **)obj;
        ((obj_rel_fn)(uintptr_t)ovt[1])(obj);
    }
}
#include "g100d_video.inc"

/* Freeze the stock RTC calendar with this exposure. The low six bits
 * already carry grain, diffusion and halation. */
static bool camera_date(uint8_t date[3]) {
    const volatile uint8_t *rtc = (const volatile uint8_t *)0x06A537E7u;
    for (unsigned i = 0; i < 3u; ++i) date[i] = rtc[i];
    for (unsigned i = 0; i < 3u; ++i) if (rtc[i] != date[i]) return false;
    return true;
}

int prismanta_jpeg_select(uint32_t *effects, uint32_t *out) {
    const unsigned level = atomic_load(&g_jpeg_level);
    const unsigned grain = level & 3u;
    if (!level) {
        atomic_store(&photo_pending, 0u);
    } else if (out && effects != out) {
        if (g100d_request_grain(effects, grain ? grain : 1u, &g_events, movie_recording())) {
            atomic_store(&photo_pending, (level >> 2) ? level : 0u);
        } else if (effects && effects[22] && (level >> 2)) {
            atomic_store(&photo_pending, level | 1u);
        }
    }
    return fw_jpeg_select(effects, out);
}

static void still_process(uint8_t *y, int8_t *uv, const uint32_t *q, unsigned level, unsigned date,
                          uint8_t *scratch, uint32_t len, pm_window_t crop) {
    if (scratch)
        (void)pm_photo_process(y, uv, q[8], q[9], q[10], q[11], q[0],
                               (level >> 2) & 3u, (level >> 4) & 3u, scratch, len);
    if (date)
        (void)pm_stamp_apply(y + crop.y * q[10] + crop.x,
                             uv + (crop.y >> q[0]) * q[11] + crop.x,
                             crop.w, crop.h, q[10], q[11], q[0], date);
}

static int still_submit(uint32_t *q, void (*complete)(void)) {
    const unsigned level = atomic_exchange(&photo_pending, 0u);
    if (!level || !q || !complete || atomic_exchange(&photo_busy, true)) {
        g_crop.active = 0u;
        g_crop.encoded = 0u;
        return fw_still_submit(q, complete);
    }
    g_crop.active = 0u;
    g_crop.encoded = 0u;
    g100d_planes_t p;
    zero_bytes(&p, sizeof(p));
    const bool direct = g100d_photo_planes(q, &p);
    const bool geom_ok = direct || g100d_photo_geom(q, &p.y_len, &p.uv_len);
    const bool valid = geom_ok && !movie_recording();
    if (valid) {
        /* Calibrate the next preview from the actual JPEG, allowing for
         * rounding to whole sensor blocks. Never infer it from LCD shape. */
        const unsigned ratio = q[8]*100u/q[9];
        atomic_store(&photo_aspect, ratio < 117u ? PM_BODY_11 : ratio < 142u ? PM_BODY_43 :
                                   ratio < 164u ? PM_BODY_32 : PM_BODY_169);
    }
    const unsigned aspect = level >> 16;
    const pm_window_t crop = valid && g_crop_hooks_ready && aspect
        ? crop_window_align16(q[8], q[9], aspect)
        : (pm_window_t){0u, 0u, valid ? q[8] : 0u, valid ? q[9] : 0u};
    const bool hw_crop = valid && g_crop_hooks_ready &&
                         (crop.w < q[8] || crop.h < q[9]);
    uint8_t ymd[3];
    const unsigned date = valid && (level & (3u << 6)) && camera_date(ymd)
        ? pm_stamp_request(pm_stamp_unpack(level >> 6), ymd) : 0u;
    int rc = 0;
    if (level & 3u) {
        rc = fw_still_submit(q, complete);
        if (rc || !valid) goto finish;
        /* Consume the wakeup from stock grain before editing its output.
         * On a failed wait the stock completion still belongs to the caller. */
        if (fw_still_wait() != 0) goto finish;
    }
    const bool separate = q[5] != q[12] || q[6] != q[13];
    if (valid) {
        const unsigned diff = (level >> 2) & 3u;
        const unsigned hal = (level >> 4) & 3u;
        const size_t need = pm_photo_scratch_bytes(q[8], q[9], diff, hal);
        uint8_t *sc_cpu = NULL;
        uint32_t sc_len = 0u;
        void *sc_obj = need ? still_scratch_alloc((uint32_t)need, &sc_cpu, &sc_len, NULL) : NULL;
        const bool need_pixels = (sc_obj && sc_cpu) || date;
        if (direct) {
            if (!(level & 3u) && separate) rc = fw_still_copy(q);
            if (!rc && need_pixels) {
                uint8_t *y = (uint8_t *)(uintptr_t)p.y;
                int8_t *uv = (int8_t *)(uintptr_t)p.uv;
                fw_still_flush(y, p.y_len);
                fw_still_flush(uv, p.uv_len);
                still_process(y, uv, q, level, date, sc_cpu, sc_len, crop);
                fw_still_flush(y, p.y_len);
                fw_still_flush(uv, p.uv_len);
            }
        } else {
            /* Non-CPU-mapped bank (e.g. 0xB8/0xBA): bounce through a linear
             * pool 0x10 YUV buffer using stock DMA copy (fw_still_copy). */
            uint8_t *b_cpu = NULL;
            uint32_t b_len = 0u, b_raw = 0u;
            const uint32_t b_need = p.y_len + p.uv_len;
            void *b_obj = need_pixels
                          ? still_scratch_alloc(b_need, &b_cpu, &b_len, &b_raw)
                          : NULL;
            /* A failed allocation or read leaves an in-place or post-grain
             * destination intact. A failed write-back may overwrite it. */
            bool ready = !separate || (level & 3u);
            if (b_obj && b_cpu && b_raw) {
                uint32_t bq[21];
                for (unsigned i = 0u; i < 21u; ++i) bq[i] = q[i];
                if (level & 3u) {
                    /* Read post-grain output from q[7..13]. */
                    for (unsigned i = 0u; i < 7u; ++i) bq[i] = q[7u + i];
                }
                bq[12] = b_raw;
                bq[13] = b_raw + p.y_len;
                if (fw_still_copy(bq) == 0) {
                    uint8_t *y = b_cpu;
                    int8_t *uv = (int8_t *)(b_cpu + p.y_len);
                    fw_still_flush(b_cpu, b_need);
                    still_process(y, uv, q, level, date, sc_cpu, sc_len, crop);
                    fw_still_flush(b_cpu, b_need);
                    /* DMA edited YUV back to the camera destination buffer. */
                    for (unsigned i = 0u; i < 7u; ++i) bq[i] = q[7u + i];
                    bq[5] = b_raw;
                    bq[6] = b_raw + p.y_len;
                    bq[12] = q[12];
                    bq[13] = q[13];
                    rc = fw_still_copy(bq);
                    ready = rc == 0;
                }
            }
            still_scratch_free(b_obj, b_cpu, b_len);
            if (!ready && separate) rc = fw_still_copy(q);
        }
        still_scratch_free(sc_obj, sc_cpu, sc_len);
        if (!rc && hw_crop) {
            g_crop.y_addr = q[12];
            g_crop.orig_w = (uint16_t)q[8];
            g_crop.orig_h = (uint16_t)q[9];
            g_crop.cx = (uint16_t)crop.x;
            g_crop.cy = (uint16_t)crop.y;
            g_crop.cw = (uint16_t)crop.w;
            g_crop.ch = (uint16_t)crop.h;
            g_crop.encoded = 0u;
            g_crop.active = 1u;
        }
    } else if (!(level & 3u) && separate) {
        rc = fw_still_copy(q);
    }
    /* Do not signal success for an incomplete destination or submit an
     * already consumed grain job a second time. */
    if (!rc) complete();
    else if (separate && !(level & 3u)) rc = fw_still_submit(q, complete);
finish:
    atomic_store(&photo_busy, false);
    return rc;
}

static const g100d_hook_desc_t g_still_hook = {
    G100D_PROG_BASE + 0x33D87Eu, 0xF092u, 0xFDAFu,
    (uint32_t)(uintptr_t)&still_submit, PRISM_HOOK_STILL
};

/* Verified V1.5 sfw_seq_jpegrec.c call sites for native HW JPEG crop. */
static const g100d_hook_desc_t g_crop_hooks[8] = {
    /* Path 1 & 2 HW JPEG encode (bl 0x04C75AFC) */
    { G100D_PROG_BASE + 0x21C2D2u, 0xF7D9u, 0xFC13u,
      (uint32_t)(uintptr_t)&crop_jpeg_encode, PRISM_HOOK_CROP },
    { G100D_PROG_BASE + 0x21CDF4u, 0xF7D8u, 0xFE82u,
      (uint32_t)(uintptr_t)&crop_jpeg_encode, PRISM_HOOK_CROP },
    /* Path 1 & 2 EXIF header assembly (bl 0x04D3A056) */
    { G100D_PROG_BASE + 0x21C434u, 0xF09Du, 0xFE0Fu,
      (uint32_t)(uintptr_t)&crop_exif_write,  PRISM_HOOK_CROP },
    { G100D_PROG_BASE + 0x21CEF4u, 0xF09Du, 0xF8AFu,
      (uint32_t)(uintptr_t)&crop_exif_write,  PRISM_HOOK_CROP },
    /* Preview & thumbnail resizers (bl 0x04C75F4A) */
    { G100D_PROG_BASE + 0x21B8F0u, 0xF7DAu, 0xFB2Bu,
      (uint32_t)(uintptr_t)&crop_still_resize, PRISM_HOOK_CROP },
    { G100D_PROG_BASE + 0x21C182u, 0xF7D9u, 0xFEE2u,
      (uint32_t)(uintptr_t)&crop_still_resize, PRISM_HOOK_CROP },
    { G100D_PROG_BASE + 0x21C210u, 0xF7D9u, 0xFE9Bu,
      (uint32_t)(uintptr_t)&crop_still_resize, PRISM_HOOK_CROP },
    { G100D_PROG_BASE + 0x21CD56u, 0xF7D9u, 0xF8F8u,
      (uint32_t)(uintptr_t)&crop_still_resize, PRISM_HOOK_CROP },
};

/* Verified V1.5 3rd-party electronic lens EFC shutter unlock hooks. */
FW_THUMB_FN(uint32_t, fw_lens_efc_cap,         0x2E0F7Eu, void);
FW_THUMB_FN(void,     fw_decide_efc_or_eshtr,  0x1D79E4u, void);
FW_THUMB_FN(void,     fw_menu_refresh_shutter, 0x293E06u, void);

extern void prismanta_efc_decide_tramp(void);

volatile uint32_t g_efc_unlock;
static bool g_efc_hooks_ready;
static int g_efc_prev = -1;

static uint32_t efc_cap_hook(void) {
    if (g_efc_unlock) return 1u;
    return fw_lens_efc_cap();
}

static bool efc_table_valid(uint32_t addr) {
    const volatile uint16_t *p = (const volatile uint16_t *)(uintptr_t)addr;
    if (p[0] == 0xFFFFu) return false;
    for (unsigned i = 1u; i < 64u; ++i) {
        if (p[i * 4u] == 0xFFFFu) return true;
    }
    return false;
}

static void efc_refresh_menu(void) {
    if (*(const volatile uint16_t *)(uintptr_t)(G100D_PROG_BASE + 0x293E06u) != 0xB510u) return;
    if (!efc_table_valid(0x06A30980u) ||
        !efc_table_valid(0x06A357C8u) ||
        !efc_table_valid(0x06A31DD8u)) return;
    fw_menu_refresh_shutter();
}

static const g100d_hook_desc_t g_efc_hooks[4] = {
    { G100D_PROG_BASE + 0x190B76u, 0xF150u, 0xFA02u,
      (uint32_t)(uintptr_t)&efc_cap_hook, PRISM_HOOK_EFC },
    { G100D_PROG_BASE + 0x1D8776u, 0xF7FFu, 0xF935u,
      (uint32_t)(uintptr_t)&prismanta_efc_decide_tramp, PRISM_HOOK_EFC },
    { G100D_PROG_BASE + 0x1D9702u, 0xF7FEu, 0xF96Fu,
      (uint32_t)(uintptr_t)&prismanta_efc_decide_tramp, PRISM_HOOK_EFC },
    { G100D_PROG_BASE + 0x1D9A8Cu, 0xF7FDu, 0xFFAAu,
      (uint32_t)(uintptr_t)&prismanta_efc_decide_tramp, PRISM_HOOK_EFC },
};

static void restore_jpeg_hooks(void) {
    atomic_store(&g_jpeg_level, 0u);
    atomic_store(&photo_pending, 0u);
    for (unsigned i = 0; i < 2u; ++i) {
        const g100d_hook_desc_t *h = &g_jpeg_hooks[i];
        if (hook_site_is_ours(h)) {
            const uint16_t stock[] = {h->orig_hw0, h->orig_hw1};
            write_site_halfwords(h->site_ram, stock);
        }
        g_state.hooks_mask &= ~h->mask_bit;
    }
}

static void rollback_hooks(const g100d_hook_desc_t *hooks, size_t count) {
    for (size_t i = 0u; i < count; ++i) {
        if ((g_state.hooks_mask & hooks[i].mask_bit) != 0u) {
            const uint16_t orig_hw[2] = { hooks[i].orig_hw0, hooks[i].orig_hw1 };
            write_site_halfwords(hooks[i].site_ram, orig_hw);
            g_state.hooks_mask &= ~hooks[i].mask_bit;
        }
    }
}

static void restore_hook_if_ours(const g100d_hook_desc_t *h) {
    if (hook_site_is_ours(h)) {
        const uint16_t orig_hw[2] = { h->orig_hw0, h->orig_hw1 };
        write_site_halfwords(h->site_ram, orig_hw);
    }
    g_state.hooks_mask &= ~h->mask_bit;
}

/* Warm restarts keep the patched hook sites in RAM; restore them to stock
 * when the app deliberately falls back (safe-start key bypass or failure). */
static void restore_runtime_hooks(void) {
    if (g_state.magic == PRISM_STATE_MAGIC) (void)video_change(0u,true);
    restore_jpeg_hooks();
    restore_hook_if_ours(&g_still_hook);
    g_crop_hooks_ready = false;
    g_crop.active = 0u;
    g_crop.encoded = 0u;
    for (size_t i = 0u; i < sizeof(g_crop_hooks) / sizeof(g_crop_hooks[0]); ++i) {
        restore_hook_if_ours(&g_crop_hooks[i]);
    }
    g_efc_unlock = 0u;
    g_efc_hooks_ready = false;
    g_efc_prev = -1;
    for (size_t i = 0u; i < sizeof(g_efc_hooks) / sizeof(g_efc_hooks[0]); ++i) {
        restore_hook_if_ours(&g_efc_hooks[i]);
    }
    for (size_t i = 0u; i < 4u; ++i) {
        restore_hook_if_ours(&g_runtime_hooks[i]);
    }
    restore_hook_if_ours(&g_display_hook);
    restore_hook_if_ours(&g_font_hook);
}

static bool install_verified_hooks(void) {
    /* Phase 1: accept stock words or our own patch (including a previous
     * build's BL into the application window) from an earlier warm-restart
     * instance; refuse any foreign bytes before writing. */
    for (size_t i = 0u; i < 4u; ++i) {
        if (!verify_hook_site(&g_runtime_hooks[i]) &&
            !hook_site_is_ours(&g_runtime_hooks[i])) {
            return false;
        }
    }

    /* Phase 2: patch only verified stock sites and confirm readback. */
    for (size_t i = 0u; i < 4u; ++i) {
        const g100d_hook_desc_t *h = &g_runtime_hooks[i];
        if (hook_site_is_current_patch(h)) {
            g_state.hooks_mask |= h->mask_bit;
            continue;
        }
        uint16_t patch_hw[2];
        if (!hook_patch_word(h, patch_hw)) {
            rollback_hooks(g_runtime_hooks, 4u);
            return false;
        }
        write_site_halfwords(h->site_ram, patch_hw);
        const uint32_t readback = read_site_word_aligned(h->site_ram);
        const uint32_t expected =
            (uint32_t)patch_hw[0] | ((uint32_t)patch_hw[1] << 16u);
        if (!g100d_verify_original_words(&readback, &expected, 1u)) {
            const uint16_t orig_hw[2] = { h->orig_hw0, h->orig_hw1 };
            write_site_halfwords(h->site_ram, orig_hw);
            rollback_hooks(g_runtime_hooks, 4u);
            return false;
        }
        g_state.hooks_mask |= h->mask_bit;
    }

    return true;
}

/* =========================================================================
 * 9x9x9 LUT Staging (packs into inactive double-buffer slot via HAL packer)
 * ========================================================================= */
static void stage_active_lut_if_changed(void) {
    /* Resolve the style before building the table, including on first boot.
     * Defer both switches and restores during a take. */
    if (!movie_recording()) prismanta_app_update_photo_style(&g_app);
    flush_style_if_dirty();

    const bool use_engine = style_flush_available();
    const uint8_t master_s = *(const volatile uint8_t *)G100D_STYLE_MASTER_S_RAM;
    const uint8_t master_c = *(const volatile uint8_t *)G100D_STYLE_MASTER_C_RAM;
    const uint8_t engine_s = *(const volatile uint8_t *)(use_engine ? G100D_ENGINE_STYLE_S_RAM : G100D_STYLE_S_RAM);
    const uint8_t engine_c = *(const volatile uint8_t *)(use_engine ? G100D_ENGINE_STYLE_C_RAM : G100D_STYLE_C_RAM);
    bool style_in_flight = use_engine && (master_s != engine_s || master_c != engine_c);

    if (atomic_load(&g_swap_state) == G100D_SWAP_ARMED) {
        if (!style_in_flight || ++g_swap_wait >= 6u) {
            /* Engine already caught up (or timed out): commit directly. */
            style_in_flight = false;
            cancel_pending_swap();
        }
    }

    g_app.native_log = g100d_native_log(style_in_flight ? master_s : engine_s,
                                        style_in_flight ? master_c : engine_c);
    if (!prismanta_app_is_lut_active(&g_app)) {
        if (style_in_flight && g_state.lut_enabled) {
            if (atomic_load(&g_swap_state) != G100D_SWAP_ARMED || g_swap.next_enabled != 0u ||
                g_swap.target_s != master_s || g_swap.target_c != master_c) {
                cancel_pending_swap();
                g_swap.next_front = g_packed_front;
                g_swap.next_serial = g_state.serial;
                g_swap.next_enabled = 0u;
                g_swap.target_s = master_s;
                g_swap.target_c = master_c;
                g_swap_wait = 0u;
                g_state.staged_lut_index = 0u;
                __asm__ volatile("dmb sy" ::: "memory");
                atomic_store(&g_swap_state, G100D_SWAP_ARMED);
            }
            return;
        }
        cancel_pending_swap();
        g_state.lut_enabled = 0u;
        g_state.staged_lut_index = 0u;
        return;
    }
    const uint32_t resource = g_library.cached[g_library.current];
    const uint32_t tuning = g_app.lut_strength | ((uint32_t)(uint8_t)g_app.wb_warm << 8) |
                            ((uint32_t)(uint8_t)g_app.wb_tint << 16) | ((uint32_t)(uint8_t)g_app.contrast << 24);
    const uint32_t tone = (uint8_t)g_app.shadows | ((uint32_t)(uint8_t)g_app.highlights << 8) |
                          ((uint32_t)g_app.native_log << 16);
    const bool swap_armed = atomic_load(&g_swap_state) == G100D_SWAP_ARMED;
    if (resource == g_state.staged_lut_index && tuning == g_state.staged_tuning &&
        tone == g_state.staged_tone && g_state.lut_ready &&
        ((!swap_armed && g_state.lut_enabled) ||
         (swap_armed && g_swap.next_enabled && g_swap.target_s == master_s && g_swap.target_c == master_c))) {
        return;
    }
    const uint8_t *table = prismanta_output_table(&g_app, workspace.scratch, sizeof(workspace.scratch));
    if (!table) {
        cancel_pending_swap();
        g_state.lut_enabled = 0u;
        return;
    }
    cancel_pending_swap();
    const uint32_t back = g_packed_front ^ 1u;
    g100d_lut3d_pack(g_packed_lut[back], table);
    __asm__ volatile("dmb sy" ::: "memory");
    g_state.staged_lut_index = resource;
    g_state.staged_tuning = tuning;
    g_state.staged_tone = tone;
    g_state.lut_ready = 1u;
    if (style_in_flight) {
        g_swap.next_front = back;
        g_swap.next_serial = g_state.serial + 1u;
        g_swap.next_enabled = 1u;
        g_swap.target_s = master_s;
        g_swap.target_c = master_c;
        g_swap_wait = 0u;
        __asm__ volatile("dmb sy" ::: "memory");
        atomic_store(&g_swap_state, G100D_SWAP_ARMED);
        return;
    }
    g_packed_front = back;
    g_state.serial++;
    g_state.lut_enabled = 1u;
}

/* =========================================================================
 * Hook Callbacks (invoked from entry.S trampolines)
 * ========================================================================= */

/* ISP 3D LUT apply hook: writes the double-buffered packed 9x9x9 table into sec. */
void prismanta_lut_hook_pre(uint8_t *sec) {
    g_state.lut_calls++;
    if (atomic_load(&g_swap_state) == G100D_SWAP_ARMED &&
        *(const volatile uint8_t *)G100D_ENGINE_STYLE_S_RAM == g_swap.target_s &&
        *(const volatile uint8_t *)G100D_ENGINE_STYLE_C_RAM == g_swap.target_c) {
        unsigned expected = G100D_SWAP_ARMED;
        if (atomic_compare_exchange_strong(&g_swap_state, &expected, G100D_SWAP_COMMITTING)) {
            g_packed_front = g_swap.next_front;
            g_state.serial = g_swap.next_serial;
            g_state.lut_enabled = g_swap.next_enabled;
            if (g_swap.next_enabled) g_state.lut_ready = 1u;
            __asm__ volatile("dmb sy" ::: "memory");
            atomic_store(&g_swap_state, G100D_SWAP_IDLE);
        }
    }
    if (sec == NULL || g_state.lut_enabled == 0u || g_state.lut_ready == 0u) {
        return;
    }

    /* Leave the stock color table intact without changing the staged look,
     * its Photo Style or any JPEG controls. */
    if (atomic_load(&g_events.compare) && atomic_load(&g_events.capture) && !movie_recording()) return;
    const uint16_t *src = g_packed_lut[g_packed_front];
    volatile uint32_t *dst = (volatile uint32_t *)(sec + G100D_LUT_SEC_NODES);
    for (uint32_t i = 0u; i < G100D_LUT3D_NODES; ++i) {
        dst[i] = (uint32_t)src[2u * i] | ((uint32_t)src[2u * i + 1u] << 16u);
    }

    sec[G100D_LUT_SEC_FLAGS] = G100D_LUT_FLAGS_CUSTOM;
    *(volatile uint16_t *)(sec + G100D_LUT_SEC_REG04) = 0u;
    *(volatile uint32_t *)(sec + G100D_LUT_SEC_MODE) = G100D_LUT_MODE_CUSTOM;

    /* Unique signature so the ISP writer pushes updated nodes instead of reusing cache. */
    const uint32_t serial = g_state.serial;
    sec[G100D_LUT_SEC_SIG + 0u] = (uint8_t)serial;
    sec[G100D_LUT_SEC_SIG + 1u] = (uint8_t)(serial >> 8u);
    sec[G100D_LUT_SEC_SIG + 2u] = (uint8_t)(serial >> 16u);
    sec[G100D_LUT_SEC_SIG + 3u] = (uint8_t)'L';
    *(volatile uint16_t *)(sec + G100D_LUT_SEC_SIG + 4u) =
        (uint16_t)(0x5800u | (serial >> 24u));
    *(volatile uint16_t *)(sec + G100D_LUT_SEC_SIG + 6u) = 0x4C33u;
}

/* V1.5 stock APP and screen IDs. Q.MENU uses 110/0x10db and the custom
 * settings page uses 171/0x4056. Only claim keys on the shooting screen. */
static bool live_view(void) {
    return g100d_viewfinder(*(const volatile uint32_t *)0x06A41D8Cu,
                            *(const volatile uint16_t *)0x06A41D5Cu, movie_recording());
}

/* Filter before stock dispatch. The UI task still owns the app, SD and LCD. */
void prismanta_key_hook_pre(uint32_t *kbuf) {
    g_state.key_calls++;
    if (!kbuf) return;
    /* REC assignments at 04D1F852. Stock menu item 283 reads bit 24 of
     * the word at 08662A38 (05460C08 -> 05461806). */
    const volatile uint8_t *fn = (const volatile uint8_t *)0x06D0D465u;
    const bool lock_hold = (*(const volatile uint8_t *)0x08662A3Bu & 1u) != 0u;
    g100d_scan_keys(&g_events, kbuf, live_view(), fn, lock_hold);
}

uint32_t prismanta_touch_hook_pre(const uint16_t *pkt) {
    g_state.touch_calls++;
    return g100d_post_touch(&g_events, pkt) ? 1u : 0u;
}

/* G100D V1.5 user-interface task and LCD plane. The manager exposes a pair
 * of 1024-word-stride surfaces. Never retain a writable mapping across swaps. */
typedef struct {
    uint32_t attributes, argument;
    void (*entry)(uint32_t);
    int priority;
    uint32_t stack_bytes;
    void *stack;
} g100d_task_t;

FW_THUMB_FN(int, ui_delay, 0x2FA7E4u, uint32_t milliseconds);
FW_THUMB_FN(int, ui_create, 0x124DC8u, const g100d_task_t *task);

#define UI_LCD_MANAGER 0x08623328u
#define LCD_BYTES (G100D_LCD_WORDS * 4u)

static bool valid_plane(uintptr_t addr) {
    if ((addr & 255u) || addr < 0x04000000u || addr > 0x0F000000u - LCD_BYTES) return false;
    return addr + LCD_BYTES <= G100D_FARPOOL_BASE || addr >= G100D_BSS_HARD_CAP;
}

static bool lcd_pair(uint32_t **front, const uint32_t **back, uint16_t *current) {
    const uintptr_t manager = *(volatile uint32_t *)(UI_LCD_MANAGER + 0x2cu);
    if ((manager & 3u) || manager < 0x04000000u || manager > 0x10000000u - 24u) return false;
    const uint16_t index = *(volatile uint16_t *)(manager + 14u);
    if (index > 1u) return false;
    const uintptr_t a = *(volatile uint32_t *)(manager + 16u) & ~0x10000000u;
    const uintptr_t b = *(volatile uint32_t *)(manager + 20u) & ~0x10000000u;
    if (!valid_plane(a) || !valid_plane(b) || (a > b ? a - b : b - a) < LCD_BYTES) return false;
    if (*(volatile uint16_t *)(manager + 14u) != index ||
        *(volatile uint32_t *)(UI_LCD_MANAGER + 0x2cu) != manager) return false;
    *front = (uint32_t *)(index == 1u ? a : b);
    *back = (const uint32_t *)(index == 1u ? b : a);
    if (current) *current = index;
    return true;
}

/* Called on the display thread. No rendering, waits or file I/O here. */
uint32_t prismanta_display_hold(uint32_t *index) {
    if (!atomic_load(&g_events.display_budget) || !index || ((uintptr_t)index & 3u)) return 0u;
    uint32_t *front;
    const uint32_t *back;
    uint16_t current;
    if (!lcd_pair(&front, &back, &current)) return 0u;
    return g100d_keep_front(&g_events, current, index) ? 1u : 0u;
}

/* Late UI modules use aligned call sites. Recheck the live word inside
 * the critical section in case the module changed during verification. */
static bool ensure_aligned_hook(const g100d_hook_desc_t *hook) {
    uint16_t patch[2];
    if (!hook_patch_word(hook, patch)) return false;
    const uint32_t word = (uint32_t)patch[0] | ((uint32_t)patch[1] << 16u);
    volatile uint32_t *site = (volatile uint32_t *)hook->site_ram;
    const uint32_t observed = *site;
    if (observed == word) {
        g_state.hooks_mask |= hook->mask_bit;
        return true;
    }
    if (g_state.hooks_mask & hook->mask_bit) return false;
    if (!verify_hook_site(hook) && !hook_site_is_ours(hook)) return false;
    const uint32_t irq = fw_irq_lock();
    const uint32_t previous = *site;
    if (previous != observed) {
        fw_irq_restore(irq);
        return false;
    }
    *site = word;
    if (*site != word) {
        *site = previous;
    } else {
        g_state.hooks_mask |= hook->mask_bit;
    }
    g100d_dcache_clean_range((const void *)site, 4u);
    g100d_icache_inv_all();
    fw_irq_restore(irq);
    return (g_state.hooks_mask & hook->mask_bit) != 0u;
}

static bool install_bl_hook(const g100d_hook_desc_t *h, uint32_t expected_target) {
    uint16_t patch[2];
    uint32_t target;
    if (!decode_t2_bl_target(h->orig_hw0, h->orig_hw1, h->site_ram, &target) ||
        target != (expected_target & ~1u) || !hook_patch_word(h, patch))
        return false;
    /* Some BL sites are only halfword aligned. Verify and patch under IRQ lock. */
    const uint32_t irq = fw_irq_lock();
    if (verify_hook_site(h) || hook_site_is_legacy_app_patch(h)) {
        volatile uint16_t *site = (volatile uint16_t *)(uintptr_t)h->site_ram;
        site[0] = patch[0];
        site[1] = patch[1];
        if (!hook_site_is_current_patch(h)) {
            site[0] = h->orig_hw0;
            site[1] = h->orig_hw1;
        }
        g100d_dcache_clean_range((const void *)site, 4u);
        g100d_icache_inv_all();
    }
    const bool installed = hook_site_is_current_patch(h);
    if (installed) g_state.hooks_mask |= h->mask_bit;
    fw_irq_restore(irq);
    return installed;
}

static bool install_crop_hooks(void) {
    const uint32_t targets[8] = {
        (uint32_t)(uintptr_t)fw_jpeg_encode,  (uint32_t)(uintptr_t)fw_jpeg_encode,
        (uint32_t)(uintptr_t)fw_exif_write,   (uint32_t)(uintptr_t)fw_exif_write,
        (uint32_t)(uintptr_t)fw_still_resize, (uint32_t)(uintptr_t)fw_still_resize,
        (uint32_t)(uintptr_t)fw_still_resize, (uint32_t)(uintptr_t)fw_still_resize,
    };
    for (unsigned i = 0u; i < 8u; ++i) {
        if (!install_bl_hook(&g_crop_hooks[i], targets[i])) {
            for (unsigned j = 0u; j < i; ++j) restore_hook_if_ours(&g_crop_hooks[j]);
            return false;
        }
    }
    return true;
}

static bool install_still_hook(void) {
    if (!install_bl_hook(&g_still_hook, (uint32_t)(uintptr_t)fw_still_submit))
        return false;
    g_crop_hooks_ready = install_crop_hooks();
    return true;
}

static bool install_efc_hooks(void) {
    const uint32_t targets[4] = {
        (uint32_t)(uintptr_t)fw_lens_efc_cap,
        (uint32_t)(uintptr_t)fw_decide_efc_or_eshtr,
        (uint32_t)(uintptr_t)fw_decide_efc_or_eshtr,
        (uint32_t)(uintptr_t)fw_decide_efc_or_eshtr,
    };
    for (unsigned i = 0u; i < 4u; ++i) {
        if (!install_bl_hook(&g_efc_hooks[i], targets[i])) {
            for (unsigned j = 0u; j < i; ++j) restore_hook_if_ours(&g_efc_hooks[j]);
            return false;
        }
    }
    return true;
}

static void efc_apply(bool enabled) {
    const int en = (g_efc_hooks_ready && enabled) ? 1 : 0;
    g_efc_unlock = (uint32_t)en;
    __asm__ volatile("dmb sy" ::: "memory");
    if (g_efc_hooks_ready && en != g_efc_prev) {
        const bool first = (g_efc_prev < 0);
        g_efc_prev = en;
        if (en || !first) efc_refresh_menu();
    }
}

static bool install_jpeg_hooks(void) {
    if (movie_recording()) return false;
    for (unsigned i = 0; i < 2u; ++i) {
        const g100d_hook_desc_t *h = &g_jpeg_hooks[i];
        uint32_t target;
        if (!decode_t2_bl_target(h->orig_hw0, h->orig_hw1, h->site_ram, &target) ||
            target != ((uint32_t)(uintptr_t)fw_jpeg_select & ~1u) ||
            (!verify_hook_site(h) && !hook_site_is_ours(h))) return false;
    }
    if (!ensure_aligned_hook(&g_jpeg_hooks[0]) || !ensure_aligned_hook(&g_jpeg_hooks[1]))
        return false;
    g_app.texture_unavailable = !install_still_hook();
    return true;
}

static bool lcd_same_pair(const uint32_t *front, const uint32_t *back) {
    uint32_t *f;
    const uint32_t *b;
    return lcd_pair(&f, &b, NULL) && f == front && b == back;
}

static bool lcd_current(const uint32_t *front, const uint32_t *back) {
    return atomic_load(&g_events.display_budget) && lcd_same_pair(front,back);
}

/* Playback can start between dispatch and the next overlay write. */
static bool lcd_shooting(const uint32_t *front, const uint32_t *back) {
    return live_view() && lcd_same_pair(front,back);
}

static void lcd_prepare(const void *src, uint32_t bytes) {
    fw_dcache_clean_inv((void *)src, bytes);
}

/* =========================================================================
 * Firmware update marker + controlled self-reload
 * ========================================================================= */
static bool read_update_marker(g100d_update_marker_t *out) {
    if (!out) return false;
    zero_bytes(out, sizeof(*out));
    const int n = sd_read_file(G100D_UPDATE_MARKER_PATH, g_cfg_buf,
                               (uint32_t)sizeof(g_cfg_buf) - 1u);
    if (n <= 0 || n >= (int)sizeof(g_cfg_buf)) return false;
    g_cfg_buf[n] = 0u;
    return g100d_update_marker_parse((const char *)g_cfg_buf, (size_t)n, out);
}

static bool acknowledge_update_marker(void) {
    g100d_update_marker_t marker;
    return !read_update_marker(&marker) || sd_write_file(G100D_UPDATE_MARKER_PATH, "done\n") == 5;
}

static bool reload_busy(void) {
    return !live_view() || atomic_load(&photo_busy) || atomic_load(&photo_pending);
}

/* The UI is idle during staging. Borrow the OSD and its unused tail up to
 * the first live BSS byte for both normal reload and fallback. */
static bool stage_image(const char *path, uint32_t *out_len, const g100d_update_marker_t *marker) {
    if (!out_len) return false;
    const uintptr_t start = (uintptr_t)__osd_start;
    const uintptr_t end = (uintptr_t)__bss_start;
    if (end <= start) return false;
    uint32_t cap = (uint32_t)(end - start);
    if (cap > G100D_LDR_SIZE) cap = G100D_LDR_SIZE;
    if (cap < 16u) return false;

    const int n = sd_read_file(path, __osd_start, cap);
    if (n < 8 || (uint32_t)n >= cap) return false;
    if (!g100d_verify_image(__osd_start, (size_t)n)) return false;
    if (marker) {
        if (marker->size != (uint32_t)n) return false;
        if (g100d_crc32(__osd_start, (size_t)n) != marker->crc32) return false;
    }
    *out_len = (uint32_t)n;
    return true;
}

static bool install_reload_stub(uint32_t src, uint32_t len, uint32_t task_id) {
    const uintptr_t s = (uintptr_t)g100d_reload_stub_start;
    const uintptr_t e = (uintptr_t)g100d_reload_stub_end;
    if (e <= s) return false;
    const uint32_t size = (uint32_t)(e - s);
    if (size == 0u || size > G100D_RELOAD_STUB_MAX) return false;
    uint8_t *dst = (uint8_t *)(uintptr_t)G100D_RELOAD_STUB_ADDR;
    const uint8_t *stub = g100d_reload_stub_start;
    for (uint32_t i = 0u; i < size; ++i) dst[i] = stub[i];

    volatile g100d_reload_control_t *ctl =
        (volatile g100d_reload_control_t *)(uintptr_t)G100D_RELOAD_CONTROL;
    ctl->src = src;
    ctl->len = len;
    ctl->task_id = task_id;
    ctl->magic = G100D_RELOAD_CONTROL_MAGIC;
    fw_dcache_clean((void *)dst, size);
    fw_dcache_clean((void *)(uintptr_t)G100D_RELOAD_CONTROL,
                    (uint32_t)sizeof(g100d_reload_control_t));
    __asm__ volatile("dmb sy" ::: "memory");
    g100d_icache_inv_all();
    return true;
}

/* Returns only when the candidate image was rejected before teardown. */
static bool start_reload(g100d_lcd_t *lcd, const g100d_update_marker_t *marker) {
    if (!lcd || reload_busy()) return false;
    if (g_state.task_id < 1u || g_state.task_id > 511u) return false;

    if (g_app.menu_open) prismanta_app_close_menu(&g_app);
    if (g_app.menu_open) return false;
    g100d_events_enable(&g_events, false);
    g100d_hold_display(&g_events, true);
    (void)lcd_pair(&lcd->front, &lcd->back, NULL);
    (void)g100d_lcd_present(lcd, NULL, NULL, 0u);
    g100d_hold_display(&g_events, false);

    uint32_t len = 0u;
    /* Recording may have started while reading the candidate from the SD card. */
    if (!stage_image(G100D_UPDATE_STAGE_PATH, &len, marker) || reload_busy()) {
        g100d_events_enable(&g_events, true);
        return false;
    }

    if (video_live && !video_change(0u,false)) {
        g100d_events_enable(&g_events,true);
        return false;
    }
    restore_runtime_hooks();
    /* Let any stock-thread callback that already entered a trampoline leave
     * the old image before the reloader starts overwriting it. */
    (void)ui_delay(150u);

    const bool armed_boot = !reload_busy() && record_boot("starting\n");
    if (!armed_boot ||
        !install_reload_stub((uint32_t)(uintptr_t)__osd_start, len, g_state.task_id)) {
        if (armed_boot) {
            (void)record_boot((g_state.boot_flags & PRISM_FLAG_FALLBACK_BAK) != 0u
                                  ? "ok_bak " PRISMANTA_BUILD_VERSION "\n"
                                  : "ok " PRISMANTA_BUILD_VERSION "\n");
        }
        (void)install_verified_hooks();
        g_efc_hooks_ready = install_efc_hooks();
        efc_apply(g_app.efc_unlock);
        if (g_app.library) prismanta_video_notice(&g_app,video_apply(g_library.video));
        if (!install_jpeg_hooks()) {
            restore_jpeg_hooks();
            g_app.grain_unavailable = 1u;
        }
        g100d_events_enable(&g_events, true);
        return false;
    }

    /* The replacement image starts a new style session. Release our
     * temporary style first, or it would capture Log as the original. */
    g_app.lut_index = 0u;
    if (!movie_recording()) prismanta_app_update_photo_style(&g_app);
    g_app.reload_requested = 0u;
    g100d_reload_switch(G100D_RELOAD_STACK_TOP, G100D_RELOAD_STUB_ADDR | 1u);
}

/* Switch to the previous known-good firmware (PRISM/FW.BAK) on boot failure.
 * Returns false only if FW.BAK is missing/invalid or reload setup fails. */
static bool start_fallback_reload(void) {
    if (g_state.task_id < 1u || g_state.task_id > 511u) return false;
    uint32_t len = 0u;
    if (!stage_image(G100D_BACKUP_STAGE_PATH, &len, NULL)) return false;
    restore_runtime_hooks();
    if (!record_boot("starting_bak\n")) return false;
    if (!install_reload_stub((uint32_t)(uintptr_t)__osd_start, len, g_state.task_id)) {
        return false;
    }
    g100d_reload_switch(G100D_RELOAD_STACK_TOP, G100D_RELOAD_STUB_ADDR | 1u);
}

/* All SD I/O and hook installation happen here, on our task stack, after
 * the stock LCD surfaces are available. The mount-hook entry stays RAM-only. */
static bool boot_initialize(void) {
    const int cfg_bytes = sd_read_file(G100D_CFG_PATH, g_cfg_buf, (uint32_t)sizeof(g_cfg_buf));
    const size_t cfg_len = (cfg_bytes > 0) ? (size_t)cfg_bytes : 0u;
    g_state.cfg_applied = g100d_parse_cfg((const char *)g_cfg_buf, cfg_len, &g_boot_cfg);

    const int run_bytes = sd_read_file(PRISM_RUN_PATH, g_cfg_buf, 32u);
    const size_t run_len = (run_bytes > 0) ? (size_t)run_bytes : 0u;
    const bool boot_armed =
        (g_state.boot_flags & (PRISM_FLAG_HOT_RELOAD | PRISM_FLAG_LOADER_ARMED)) != 0u;
    const g100d_boot_action_t action = g100d_boot_decide(
        (const char *)g_cfg_buf,
        run_len,
        g_boot_cfg.enabled != 0u,
        g_state.boot_status == PRISM_BOOT_SAFE_BYPASS || safe_start_requested(),
        boot_armed
    );

    if (action == G100D_BOOT_ACTION_SAFE_BYPASS) {
        restore_runtime_hooks();
        g_state.boot_status = PRISM_BOOT_SAFE_BYPASS;
        /* Preserve sticky failure/disabled/starting markers so a one-shot
         * safe-start never silently clears a crash guard or disable flag. */
        if (!ascii_starts_with((const char *)g_cfg_buf, run_len, "failed") &&
            !ascii_starts_with((const char *)g_cfg_buf, run_len, "verify_fail") &&
            !ascii_starts_with((const char *)g_cfg_buf, run_len, "disabled") &&
            !ascii_starts_with((const char *)g_cfg_buf, run_len, "starting")) {
            (void)sd_write_file(PRISM_RUN_PATH, "safe\n");
        }
        return false;
    }
    if (action == G100D_BOOT_ACTION_DISABLED) {
        restore_runtime_hooks();
        g_state.boot_status = PRISM_BOOT_DISABLED;
        (void)sd_write_file(PRISM_RUN_PATH, "disabled\n");
        return false;
    }
    if (action == G100D_BOOT_ACTION_HALT_FAILED) {
        restore_runtime_hooks();
        g_state.boot_status = PRISM_BOOT_FAILED_HALT;
        if (!ascii_starts_with((const char *)g_cfg_buf, run_len, "verify_fail")) {
            (void)sd_write_file(PRISM_RUN_PATH, "failed\n");
        }
        return false;
    }
    if (action == G100D_BOOT_ACTION_FALLBACK_BAK) {
        restore_runtime_hooks();
        (void)start_fallback_reload();
        g_state.boot_status = PRISM_BOOT_FAILED_HALT;
        (void)sd_write_file(PRISM_RUN_PATH, "failed\n");
        return false;
    }
    if (action == G100D_BOOT_ACTION_RUN_FALLBACK) {
        g_state.boot_flags |= PRISM_FLAG_FALLBACK_BAK;
    } else if (!record_boot("starting\n")) {
        g_state.boot_status = PRISM_BOOT_FAILED_HALT;
        return false;
    }

    static prismanta_hal_t camera;
    camera = *g100d_target_hal();
    camera.photo_style_set = style_set;
    camera.video_apply = video_apply;
    camera.efc_apply = efc_apply;
    prismanta_app_init(&g_app, &camera);
    /* The desktop simulator starts open. On camera the stock view owns input until triggered. */
    g_app.menu_open = 0u;
    g_app.lang_id = g_boot_cfg.lang_id;
    g_app.trigger_mode = g_boot_cfg.trigger_mode;
    g_app.auto_apply = g_boot_cfg.auto_apply;
    g_app.half_shutter_exit = g_boot_cfg.half_shutter_exit & 3u;
    (void)prismanta_library_mount(&g_app, &g_library, &workspace, profile_read, layout_write, &g_swatches);
    atomic_store(&g_events.mode, g_app.trigger_mode);

    if (!install_verified_hooks()) {
        restore_runtime_hooks();
        g_state.boot_status = PRISM_BOOT_VERIFY_FAILED;
        (void)sd_write_file(PRISM_RUN_PATH, "verify_fail\n");
        return false;
    }
    if (!install_jpeg_hooks()) {
        restore_jpeg_hooks();
        g_app.grain_unavailable = 1u;
    }
    g_efc_hooks_ready = install_efc_hooks();
    efc_apply(g_app.efc_unlock);
    return true;
}

static bool avio_visibility_available(void) {
    const uint32_t addr = (uint32_t)(uintptr_t)fw_avio_set_visibility & ~1u;
    const volatile uint16_t *p = (const volatile uint16_t *)(uintptr_t)addr;
    return p[0] == 0xB5F8u && p[1] == 0x461Cu;
}

static void set_overlay_hidden(bool *hidden, bool hide) {
    if (*hidden == hide) return;
    if (avio_visibility_available()) {
        (void)fw_avio_set_visibility(0u, G100D_AVIO_VIS_CLIENT,
                                     hide ? G100D_AVIO_VIS_HIDE_OSD0 : G100D_AVIO_VIS_ALL,
                                     G100D_AVIO_VIS_SYNC_CB);
    }
    *hidden = hide;
}

static void ui_task(uint32_t argument) {
    (void)argument;
    g100d_lcd_t lcd = {.words = G100D_LCD_WORDS, .current = lcd_current,
                       .prepare = lcd_prepare, .publish = fw_dcache_clean};

    /* Wait for the stock LCD manager before any SD I/O or hook installation. */
    for (;;) {
        uint32_t *front;
        const uint32_t *back;
        if (lcd_pair(&front, &back, NULL)) break;
        (void)ui_delay(25u);
    }
    if (!boot_initialize()) {
        for (;;) (void)ui_delay(500u);
    }
    stage_active_lut_if_changed();

    const uint32_t *painted = NULL, *stock = NULL;
    uint32_t now = 0u, last_input = 0u;
    prismanta_film_strip_t previous;
    previous.count = 0;
    uint32_t ready_since = 0u, shown_at = 0u;
    uint32_t last_live = 0u, idle_since = 0u;
    bool check_on_idle = false, allow_auto = false;
    g100d_info_t info;
    zero_bytes(&info, sizeof(info));
    g100d_guide_t guides[2];
    zero_bytes(guides, sizeof(guides));
    bool pending = prismanta_ready_ms(&g_app) != 0u, showing = false, warm_fonts = true;
    bool ready = false, was_menu_open = false, boot_ok = false, overlay_hidden = false;
    unsigned interrupted = 0u, display_hook_misses = 0u;
    for (;;) {
        const bool have_lcd = lcd_pair(&lcd.front, &lcd.back, NULL);
        if (!have_lcd || !ensure_aligned_hook(&g_display_hook)) {
            if (!boot_ok && have_lcd && ++display_hook_misses >= 80u) {
                restore_runtime_hooks();
                g_state.boot_status = PRISM_BOOT_VERIFY_FAILED;
                (void)sd_write_file(PRISM_RUN_PATH, "verify_fail\n");
                for (;;) (void)ui_delay(500u);
            }
            if (ready) {
                set_overlay_hidden(&overlay_hidden, false);
                zero_bytes(&info, sizeof(info));
                g100d_events_enable(&g_events, false);
                g100d_ui_close(&g_events.input, &g_app);
                painted = NULL;
                showing = false;
                interrupted = 0u;
                ready = false;
            }
            (void)ui_delay(50u);
            now += 50u;
            continue;
        }
        display_hook_misses = 0u;
        if (!ready) {
            g100d_events_enable(&g_events, true);
            ready_since = now;
            ready = true;
            if (!boot_ok) {
                boot_ok = true;
                video_start();
                g_state.boot_status = PRISM_BOOT_ACTIVE;
                if ((g_state.boot_flags & PRISM_FLAG_FALLBACK_BAK) != 0u) {
                    (void)record_boot("ok_bak " PRISMANTA_BUILD_VERSION "\n");
                } else if (record_boot("ok " PRISMANTA_BUILD_VERSION "\n")) {
                    allow_auto = acknowledge_update_marker();
                }
                if ((g_state.boot_flags & PRISM_FLAG_LOADER_ARMED) != 0u) {
                    uint8_t upd_hdr[G100D_UPD_HEADER_LEN];
                    if (sd_read_file(G100D_UPD_PACKAGE_PATH, upd_hdr,
                                     (uint32_t)sizeof(upd_hdr)) == (int)sizeof(upd_hdr) &&
                        g100d_is_loader_upd_header(upd_hdr, sizeof(upd_hdr))) {
                        (void)fw_fs_remove(G100D_UPD_PACKAGE_PATH);
                    }
                }
            }
        }
        const bool before_movie = g_library.movie;
        video_poll();
        if (before_movie != g_library.movie) zero_bytes(&info,sizeof(info));
        const bool shooting = live_view();
        if (g_app.library) {
            const uint8_t aspect = (uint8_t)atomic_load(&photo_aspect);
            if (g_library.frame.body != aspect) {
                g_library.frame.body = g_library.editing_frame.body = aspect;
            }
        }
        const bool resume = !atomic_load(&g_events.suspended) ||
                            (!atomic_load(&photo_busy) && !atomic_load(&photo_pending));
        bool changed = g100d_dispatch(&g_events, &g_app, now, shooting && resume);
        const bool opened = g_app.menu_open && !was_menu_open;
        if (opened || !shooting) {
            zero_bytes(&info, sizeof(info));
            guides[0].complete = guides[1].complete = false;
        }
        was_menu_open = g_app.menu_open != 0u;

        /* USB storage takes the camera out of live view. Check once after
         * returning, never poll the card while the host may own it. */
        const bool automatic = g_app.update_mode == PRISMANTA_UPDATE_AUTO;
        if (shooting) {
            if (last_live && now - last_live >= 1000u && automatic && allow_auto) {
                check_on_idle = true;
                idle_since = now;
            }
            last_live = now;
        }
        if (g_app.menu_open || !automatic) check_on_idle = false;
        if (check_on_idle && (!shooting || changed || g_events.input.held ||
            atomic_load(&photo_busy) || atomic_load(&photo_pending) ||
            atomic_load(&font_pending) || atomic_load(&style_pending))) idle_since = now;

        g100d_update_marker_t marker;
        const g100d_update_marker_t *request = NULL;
        if (opened || (check_on_idle && now - idle_since >= 800u)) {
            check_on_idle = false;
            const uint8_t before = g_app.update_available;
            g_app.update_available = g_app.update_mode != PRISMANTA_UPDATE_OFF &&
                                     !reload_busy() && read_update_marker(&marker);
            if (before != g_app.update_available) changed = true;
            if (g_app.update_available && allow_auto &&
                (automatic || g_app.update_mode == PRISMANTA_UPDATE_ON_MENU)) request = &marker;
        }
        if (g_app.reload_requested || request) {
            /* Only an explicit reload may proceed without a Studio request. */
            if (!request && read_update_marker(&marker)) request = &marker;
            g_app.reload_requested = 0u;
            set_overlay_hidden(&overlay_hidden, false);
            (void)start_reload(&lcd, request);
            /* Rejected candidate: the old image is intact and the stock view
             * was restored; resume the live loop without painting the menu. */
            g100d_events_enable(&g_events, true);
            painted = NULL;
            stock = NULL;
            showing = false;
            pending = false;
            previous.count = 0u;
            (void)ui_delay(25u);
            now += 25u;
            continue;
        }
        /* Keep glyph metrics stable across all bands and incremental paints.
         * An unavailable font service must never gate boot or menu access. */
        if (warm_fonts && !g_app.menu_open && !atomic_load(&font_pending) && font_available()) {
            warm_fonts = ensure_aligned_hook(&g_font_hook) && g100d_font_step(&g_font, now, post_font);
        } else if (warm_fonts && atomic_load(&font_pending) && now - g_font.submitted >= 500u) {
            g100d_font_cancel(&g_font);
            warm_fonts = false;
        }
        /* Consume delayed private messages before restoring stock dispatch. */
        if (!warm_fonts && (g_state.hooks_mask & PRISM_HOOK_FONT) &&
            !atomic_load(&font_pending) && !atomic_load(&style_pending)) {
            restore_hook_if_ours(&g_font_hook);
        }
        if (changed) last_input = now;
        /* The target draws OSD bands only, without the simulator's scene pass. */
        if (prismanta_app_advance_time(&g_app, now - g_app.elapsed_ms) && g_app.menu_open) {
            previous.count = 0u;
            changed = true;
        }
        stage_active_lut_if_changed();
        /* Grain can change without altering a single color-table node. */
        unsigned still = g100d_still_level(&g_app);
        /* One immutable job: 6 look bits, 10 date settings, 4 aspect bits. */
        if (!g_app.menu_open && !g_app.grain_unavailable && !g_app.texture_unavailable &&
            g_app.library && !g_library.movie) {
            if (g_library.stamp.color) still |= pm_stamp_pack(g_library.stamp) << 6;
            if (g_library.frame.ratio)
                still |= (unsigned)g_library.frame.ratio << 16;
        }
        atomic_store(&g_jpeg_level, still);
        /* Only the running UI task can announce a successful load. Wait for
         * the stock display to settle. Never take key capture for the notice. */
        if (g_app.menu_open || changed) pending = false;
        if (pending && g_events.input.held) ready_since = now;
        if (showing && (g_app.menu_open || g_events.input.held || changed ||
                        now - shown_at >= prismanta_ready_ms(&g_app) ||
                        painted != lcd.front || stock != lcd.back)) {
            if (!g_app.menu_open && painted == lcd.front && stock == lcd.back)
                (void)g100d_lcd_ready(&lcd, NULL, 0u, 0u);
            showing = false;
            painted = NULL;
        }
        const bool announce = pending && now - ready_since >= 350u;
        if (!atomic_load(&g_events.suspended) && (g_app.menu_open || announce || showing)) {
            const bool acquiring = !atomic_load(&g_events.display_budget);
            g100d_hold_display(&g_events, true);
            if (acquiring) {
                /* Allow an in-flight swap to finish, then sample the pair again. */
                painted = NULL;
                (void)ui_delay(16u);
                now += 16u;
                continue;
            }
            if (announce) {
                showing = g100d_lcd_ready(&lcd, workspace.pixels, sizeof(workspace.pixels), g_app.lang_id);
                pending = !showing && now - ready_since < 600u;
                if (showing) {
                    painted = lcd.front;
                    stock = lcd.back;
                    shown_at = now;
                }
            } else if (g_app.menu_open && (changed || painted != lcd.front || stock != lcd.back)) {
                /* No library calls during rendering. The SD transfer buffer is idle. */
                if (painted != lcd.front || stock != lcd.back) previous.count = 0;
                if (g100d_lcd_menu(&lcd, &g_app, workspace.pixels, sizeof(workspace.pixels), &previous)) {
                    set_overlay_hidden(&overlay_hidden, true);
                    painted = lcd.front;
                    stock = lcd.back;
                    interrupted = 0u;
                } else {
                    painted = NULL;
                    /* A rapidly changing LCD mode must not trap controls behind
                     * a menu that has never reached the screen. */
                    if (++interrupted >= 3u) {
                        set_overlay_hidden(&overlay_hidden, false);
                        g100d_events_enable(&g_events, false);
                        g100d_ui_close(&g_events.input, &g_app);
                        ready = false;
                        interrupted = 0u;
                    }
                }
            } else if (g_app.menu_open && now - last_input >= 85u) {
                prismanta_library_idle(&g_app);
            }
        } else {
            set_overlay_hidden(&overlay_hidden, false);
            if (painted == lcd.front && stock == lcd.back)
                (void)g100d_lcd_present(&lcd, NULL, NULL, 0u);
            painted = NULL;
            g100d_hold_display(&g_events, false);
            /* Live view must continue to swap stock frames normally. */
            if (!pending && shooting) {
                g100d_lcd_t view = lcd;
                view.current = lcd_shooting;
                if (info.cached || prismanta_info_visible(&g_app))
                    g100d_lcd_info(&view, &info, &g_app,
                                   workspace.pixels, sizeof(workspace.pixels));
                const pm_frame_t f = still >> 16 ? g_library.frame : (pm_frame_t){0};
                if (f.ratio || guides[0].front || guides[1].front)
                    g100d_lcd_guides(&view, guides, f, now);
            } else if (!shooting) {
                guides[0].front = guides[1].front = NULL;
                guides[0].complete = guides[1].complete = false;
            }
        }
        const uint32_t delay = g_app.menu_open ? 16u : (shooting && (still >> 16) ? 5u : 25u);
        (void)ui_delay(delay);
        now += delay;
    }
}

static const g100d_task_t ui_descriptor = {
    .attributes = 2u, .entry = ui_task, .priority = 150,
    .stack_bytes = sizeof(g_ui_stack), .stack = g_ui_stack
};

static int task_alive(void) {
    if (g_state.magic != PRISM_STATE_MAGIC ||
        g_state.task_id < 1u || g_state.task_id > 511u) {
        return 0;
    }
    const uint32_t *tcb =
        (const uint32_t *)(uintptr_t)(G100D_TCB_BASE +
            (g_state.task_id - 1u) * G100D_TCB_STRIDE);
    const uint32_t entry = tcb[0xD8u / 4u] & ~1u;
    return tcb[0] == 0x54485244u &&
           entry >= G100D_LDR_BASE && entry < G100D_BSS_START_ABI;
}

/* =========================================================================
 * Stage-2 Entry Point (called from entry.S @ 0x05380005)
 * ========================================================================= */
int prismanta_g100d_entry(uint32_t stage1_calls) {
    g100d_icache_inv_all();

    const bool hot_reload = stage1_calls == G100D_RELOAD_CALLS_MAGIC;
    volatile g100d_reload_control_t *reload_ctl =
        (volatile g100d_reload_control_t *)(uintptr_t)G100D_RELOAD_CONTROL;
    uint32_t hot_task_id = 0u;
    if (hot_reload) {
        if (reload_ctl->magic != G100D_RELOAD_CONTROL_MAGIC) return 0;
        hot_task_id = reload_ctl->task_id;
        if (hot_task_id < 1u || hot_task_id > 511u) return 0;
        const uint32_t *tcb = (const uint32_t *)(uintptr_t)(G100D_TCB_BASE +
            (hot_task_id - 1u) * G100D_TCB_STRIDE);
        if (tcb[0] != 0x54485244u) return 0;
    } else if (task_alive()) {
        g_state.boot_calls = stage1_calls;
        return (int)g_state.task_id;
    }

    /* Put any patched stock call sites back before memory is cleared and
     * before stock tasks can branch into stale code. The UI task installs
     * fresh hooks after the camera is ready. */
    restore_runtime_hooks();

    zero_u32_range(__bss_start, __bss_end);
    /* Keep the fixed UI stack and the reload region above it intact during
     * a self-reload; only .far data objects are cleared. */
    zero_u32_range(__far_start, __far_data_end);

    g_state.magic = PRISM_STATE_MAGIC;
    g_state.boot_calls = stage1_calls;
    g_state.serial = 1u;
    if (hot_reload) {
        g_state.task_id = hot_task_id;
        g_state.boot_flags |= PRISM_FLAG_HOT_RELOAD;
    } else if (stage1_calls == G100D_LOADER_CALLS_PRIMARY) {
        g_state.boot_flags |= PRISM_FLAG_LOADER_ARMED;
    } else if (stage1_calls == G100D_LOADER_CALLS_BACKUP) {
        g_state.boot_flags |= PRISM_FLAG_LOADER_ARMED | PRISM_FLAG_FALLBACK_BAK;
    }

    if (hot_reload) {
        /* Reuse the same TCB/priority/stack: update its recorded entry point
         * and continue the current task on the new build's fixed UI stack. */
        uint32_t *tcb = (uint32_t *)(uintptr_t)(G100D_TCB_BASE +
            (hot_task_id - 1u) * G100D_TCB_STRIDE);
        tcb[0xD8u / 4u] = (uint32_t)(uintptr_t)ui_task;
        g100d_dcache_clean_range((const void *)&tcb[0xD8u / 4u], 4u);
        reload_ctl->magic = 0u;
        g100d_reload_switch(G100D_UI_STACK_TOP, ((uint32_t)(uintptr_t)ui_task) | 1u);
    }

    /* Sample safe-start bypass while mount-entry stays RAM-only; ui_task
     * records BOOT.RUN="safe\n" and parks without installing any hooks, and
     * keeps task_alive() true so later mounts in this session stay bypassed. */
    if (safe_start_requested()) {
        g_state.boot_status = PRISM_BOOT_SAFE_BYPASS;
    }

    const int tid = ui_create(&ui_descriptor);
    if (tid <= 0) {
        g_state.boot_status = PRISM_BOOT_UI_FAILED;
        return 0;
    }
    g_state.task_id = (uint32_t)tid;
    return tid;
}
