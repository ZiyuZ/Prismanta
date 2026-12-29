#include "g100d_hal.h"

/* =========================================================================
 * Minimal freestanding ASCII helpers (zero libc assumptions)
 * ========================================================================= */

static bool g100d_is_space(char c) {
    return (c == ' ') || (c == '\t') || (c == '\r');
}

static char g100d_to_lower(char c) {
    if (c >= 'A' && c <= 'Z') {
        return (char)(c + ('a' - 'A'));
    }
    return c;
}

static bool g100d_ieq(const char *s, size_t len, const char *lit) {
    size_t i = 0u;
    while (i < len && lit[i] != '\0') {
        if (g100d_to_lower(s[i]) != g100d_to_lower(lit[i])) {
            return false;
        }
        ++i;
    }
    return (i == len) && (lit[i] == '\0');
}

static void g100d_trim(const char **ptr, size_t *len) {
    const char *p = *ptr;
    size_t n = *len;
    while (n > 0u && g100d_is_space(p[0])) {
        ++p;
        --n;
    }
    while (n > 0u && g100d_is_space(p[n - 1u])) {
        --n;
    }
    *ptr = p;
    *len = n;
}

static int g100d_parse_bool(const char *val, size_t len, uint8_t *out) {
    if (g100d_ieq(val, len, "1") ||
        g100d_ieq(val, len, "on") ||
        g100d_ieq(val, len, "true") ||
        g100d_ieq(val, len, "yes")) {
        *out = 1u;
        return 1;
    }
    if (g100d_ieq(val, len, "0") ||
        g100d_ieq(val, len, "off") ||
        g100d_ieq(val, len, "false") ||
        g100d_ieq(val, len, "no")) {
        *out = 0u;
        return 1;
    }
    return 0;
}

static int g100d_parse_lang(const char *val, size_t len, uint8_t *out) {
    if (g100d_ieq(val, len, "0") ||
        g100d_ieq(val, len, "zh") ||
        g100d_ieq(val, len, "zh-cn") ||
        g100d_ieq(val, len, "cn")) {
        *out = 0u;
        return 1;
    }
    if (g100d_ieq(val, len, "1") ||
        g100d_ieq(val, len, "en") ||
        g100d_ieq(val, len, "en-us")) {
        *out = 1u;
        return 1;
    }
    return 0;
}

static int g100d_parse_trigger(const char *val, size_t len, uint8_t *out) {
    static const char *const names[PRISMANTA_TRIGGER_COUNT] = {
        "fn4_click", "fn1_hold", "menu_hold", "disp_hold", "fn1_click", "fn2_click",
        "fn3_click", "menu_click", "disp_click", "fn2_hold", "fn3_hold", "fn4_hold"
    };
    for (uint8_t i = 0; i < PRISMANTA_TRIGGER_COUNT; ++i) {
        if (g100d_ieq(val, len, names[i])) {
            *out = i;
            return 1;
        }
    }
    return 0;
}

/* =========================================================================
 * 9x9x9 Hardware 3D LUT Packer
 *
 * Group order inside each parity sub-lattice based on which axes sit at
 * index 8 (bit2 = Y, bit1 = Cr, bit0 = Cb):
 *   core, Y-face, Cb-face, Cr-face, YCb-edge, YCr-edge, CbCr-edge, corner
 * ========================================================================= */
static const uint8_t g_g100d_grp_order[8] = { 0u, 4u, 1u, 2u, 5u, 6u, 3u, 7u };

void g100d_lut3d_pack(uint16_t *packed_out, const uint8_t *ycbcr6_2187) {
    if (packed_out == NULL || ycbcr6_2187 == NULL) {
        return;
    }

    uint32_t n = 0u;
    for (uint32_t d = 0u; d < 8u; ++d) {
        const uint32_t pb = d & 1u;
        const uint32_t pc = (d >> 1u) & 1u;
        const uint32_t pa = (d >> 2u) & 1u;

        for (uint32_t g = 0u; g < 8u; ++g) {
            const uint32_t want = (uint32_t)g_g100d_grp_order[g];

            for (uint32_t i = pa; i <= 8u; i += 2u) {          /* a = Y  */
                for (uint32_t k = pc; k <= 8u; k += 2u) {      /* c = Cb */
                    for (uint32_t j = pb; j <= 8u; j += 2u) {  /* b = Cr */
                        const uint32_t mask =
                            ((i == 8u ? 1u : 0u) << 2u) |
                            ((j == 8u ? 1u : 0u) << 1u) |
                            (k == 8u ? 1u : 0u);
                        if (mask != want) {
                            continue;
                        }

                        const uint32_t src_off = ((i * 9u + k) * 9u + j) * 3u;
                        const uint8_t *e = ycbcr6_2187 + src_off;
                        const uint32_t y_val  = (uint32_t)e[0] & 63u;
                        const uint32_t cb_val = (uint32_t)e[1] & 63u;
                        const uint32_t cr_val = (uint32_t)e[2] & 63u;

                        packed_out[2u * n]      = (uint16_t)y_val;
                        packed_out[2u * n + 1u] = (uint16_t)(cr_val | (cb_val << 6u));
                        ++n;
                    }
                }
            }
        }
    }
}

/* =========================================================================
 * Input Key Translator
 * ========================================================================= */

prismanta_key_t g100d_translate_keys(uint32_t pressed_mask) {
    if ((pressed_mask & G100D_KEY_DEL) != 0u) {
        return PRISMANTA_KEY_BACK;
    }
    if ((pressed_mask & G100D_KEY_UP) != 0u) {
        return PRISMANTA_KEY_UP;
    }
    if ((pressed_mask & G100D_KEY_DOWN) != 0u) {
        return PRISMANTA_KEY_DOWN;
    }
    if ((pressed_mask & G100D_KEY_LEFT) != 0u) {
        return PRISMANTA_KEY_LEFT;
    }
    if ((pressed_mask & G100D_KEY_RIGHT) != 0u) {
        return PRISMANTA_KEY_RIGHT;
    }
    if ((pressed_mask & G100D_KEY_DIAL_L) != 0u) {
        return PRISMANTA_KEY_DIAL_PREV;
    }
    if ((pressed_mask & G100D_KEY_DIAL_R) != 0u) {
        return PRISMANTA_KEY_DIAL_NEXT;
    }
    if ((pressed_mask & G100D_KEY_CENTER) != 0u) {
        return PRISMANTA_KEY_SET;
    }
    if ((pressed_mask & G100D_KEY_DISP) != 0u) {
        return PRISMANTA_KEY_DISP;
    }
    if ((pressed_mask & G100D_KEY_PLAY) != 0u) {
        return PRISMANTA_KEY_PLAY;
    }
    if ((pressed_mask & G100D_KEY_FN1) != 0u) {
        return PRISMANTA_KEY_FN1;
    }
    if (pressed_mask & G100D_KEY_FN2) return PRISMANTA_KEY_FN2;
    if (pressed_mask & G100D_KEY_FN3) return PRISMANTA_KEY_FN3;
    if (pressed_mask & G100D_KEY_FN4) return PRISMANTA_KEY_FN4;

    return PRISMANTA_KEY_NONE;
}

/* =========================================================================
 * Lightweight BOOT.CFG Parser
 * ========================================================================= */

void g100d_boot_cfg_defaults(g100d_boot_cfg_t *out) {
    if (out == NULL) {
        return;
    }
    out->enabled = 1u;           /* ON by default */
    out->lang_id = 0u;           /* ZH default */
    out->trigger_mode = PRISMANTA_TRIGGER_FN4_CLICK;
    out->auto_apply = 1u;        /* ON */
    out->half_shutter_exit = 1u; /* ON */
}

int g100d_parse_cfg(const char *buf, size_t len, g100d_boot_cfg_t *out) {
    if (out == NULL) {
        return -1;
    }
    g100d_boot_cfg_defaults(out);
    if (buf == NULL || len == 0u) {
        return 0;
    }

    int applied = 0;
    size_t pos = 0u;
    while (pos < len) {
        const size_t line_start = pos;
        while (pos < len && buf[pos] != '\n') {
            ++pos;
        }
        const char *line = buf + line_start;
        size_t line_len = pos - line_start;
        if (pos < len && buf[pos] == '\n') {
            ++pos;
        }

        g100d_trim(&line, &line_len);
        if (line_len == 0u || line[0] == '#' || line[0] == ';') {
            continue;
        }

        size_t eq = 0u;
        while (eq < line_len && line[eq] != '=') {
            ++eq;
        }
        if (eq == 0u || eq >= line_len) {
            continue;
        }

        const char *key = line;
        size_t key_len = eq;
        const char *val = line + eq + 1u;
        size_t val_len = line_len - eq - 1u;

        g100d_trim(&key, &key_len);
        g100d_trim(&val, &val_len);
        if (key_len == 0u || val_len == 0u) {
            continue;
        }

        if (g100d_ieq(key, key_len, "enabled")) {
            applied += g100d_parse_bool(val, val_len, &out->enabled);
        } else if (g100d_ieq(key, key_len, "lang")) {
            applied += g100d_parse_lang(val, val_len, &out->lang_id);
        } else if (g100d_ieq(key, key_len, "trigger")) {
            applied += g100d_parse_trigger(val, val_len, &out->trigger_mode);
        } else if (g100d_ieq(key, key_len, "auto_apply")) {
            applied += g100d_parse_bool(val, val_len, &out->auto_apply);
        } else if (g100d_ieq(key, key_len, "half_shutter_exit")) {
            applied += g100d_parse_bool(val, val_len, &out->half_shutter_exit);
        }
    }

    return applied;
}

static bool g100d_prefix_eq(const char *buf, size_t len, const char *lit) {
    size_t i = 0u;
    while (lit[i] != '\0') {
        if (i >= len || buf[i] != lit[i]) {
            return false;
        }
        ++i;
    }
    return true;
}

g100d_boot_action_t g100d_boot_decide(
    const char *boot_run,
    size_t boot_run_len,
    bool cfg_enabled,
    bool safe_key,
    bool is_hot_reload
) {
    if (safe_key) {
        return G100D_BOOT_ACTION_SAFE_BYPASS;
    }
    if (!cfg_enabled) {
        return G100D_BOOT_ACTION_DISABLED;
    }
    if (boot_run != NULL && boot_run_len > 0u) {
        if (g100d_prefix_eq(boot_run, boot_run_len, "starting_bak")) {
            return is_hot_reload ? G100D_BOOT_ACTION_RUN_FALLBACK
                                 : G100D_BOOT_ACTION_HALT_FAILED;
        }
        if (g100d_prefix_eq(boot_run, boot_run_len, "starting")) {
            return is_hot_reload ? G100D_BOOT_ACTION_RUN_PRIMARY
                                 : G100D_BOOT_ACTION_FALLBACK_BAK;
        }
        if (g100d_prefix_eq(boot_run, boot_run_len, "failed") ||
            g100d_prefix_eq(boot_run, boot_run_len, "verify_fail")) {
            return is_hot_reload ? G100D_BOOT_ACTION_RUN_PRIMARY
                                 : G100D_BOOT_ACTION_HALT_FAILED;
        }
    }
    return G100D_BOOT_ACTION_RUN_PRIMARY;
}

/* =========================================================================
 * Firmware Update Marker + Fallback CRC-32 (IEEE, bitwise, zero tables)
 * ========================================================================= */

uint32_t g100d_crc32(const uint8_t *data, size_t len) {
    uint32_t crc = 0xFFFFFFFFu;
    if (data == NULL) return 0u;
    for (size_t i = 0u; i < len; ++i) {
        crc ^= data[i];
        for (unsigned b = 0u; b < 8u; ++b) {
            crc = (crc & 1u) ? ((crc >> 1u) ^ 0xEDB88320u) : (crc >> 1u);
        }
    }
    return ~crc;
}

static uint32_t g100d_rd_le32(const uint8_t *p) {
    return (uint32_t)p[0] | ((uint32_t)p[1] << 8u) |
           ((uint32_t)p[2] << 16u) | ((uint32_t)p[3] << 24u);
}

bool g100d_verify_image(const uint8_t *data, size_t len) {
    if (data == NULL || len < 8u) return false;
    if (g100d_rd_le32(data) != 0x30303147u) return false; /* 'G100' */
    if (len >= 24u) {
        const uint8_t *ft = data + len - 16u;
        if (g100d_rd_le32(ft) == 0x54464D50u) { /* 'PMFT' */
            const uint32_t payload_len = g100d_rd_le32(ft + 4u);
            const uint32_t expected_crc = g100d_rd_le32(ft + 8u);
            if (payload_len != (uint32_t)(len - 16u)) return false;
            if (g100d_crc32(data, (size_t)payload_len) != expected_crc) return false;
        }
    }
    return true;
}

static bool g100d_parse_u32_dec(const char *p, size_t n, uint32_t *out) {
    if (n == 0u || n > 10u) return false;
    uint32_t v = 0u;
    for (size_t i = 0u; i < n; ++i) {
        if (p[i] < '0' || p[i] > '9') return false;
        const uint32_t d = (uint32_t)(p[i] - '0');
        if (v > (UINT32_MAX - d) / 10u) return false;
        v = v * 10u + d;
    }
    *out = v;
    return true;
}

static bool g100d_parse_u32_hex(const char *p, size_t n, uint32_t *out) {
    if (n > 2u && p[0] == '0' && (p[1] == 'x' || p[1] == 'X')) {
        p += 2u;
        n -= 2u;
    }
    if (n == 0u || n > 8u) return false;
    uint32_t v = 0u;
    for (size_t i = 0u; i < n; ++i) {
        const char c = g100d_to_lower(p[i]);
        uint32_t d;
        if (c >= '0' && c <= '9') d = (uint32_t)(c - '0');
        else if (c >= 'a' && c <= 'f') d = (uint32_t)(c - 'a' + 10);
        else return false;
        v = (v << 4u) | d;
    }
    *out = v;
    return true;
}

bool g100d_update_marker_parse(const char *buf, size_t len, g100d_update_marker_t *out) {
    if (buf == NULL || out == NULL || len == 0u) return false;
    for (size_t i = 0u; i < sizeof(out->version); ++i) out->version[i] = '\0';
    out->present = false;
    out->size = 0u;
    out->crc32 = 0u;
    bool header = false, have_size = false, have_crc = false;
    size_t pos = 0u;
    while (pos < len) {
        size_t end = pos;
        while (end < len && buf[end] != '\n' && buf[end] != '\r') ++end;
        const char *line = buf + pos;
        size_t ln = end - pos;
        g100d_trim(&line, &ln);
        if (ln > 0u) {
            if (!header) {
                if (!g100d_ieq(line, ln, G100D_UPDATE_MARKER_MAGIC)) return false;
                header = true;
            } else {
                size_t eq = 0u;
                while (eq < ln && line[eq] != '=') ++eq;
                if (eq > 0u && eq < ln) {
                    const char *key = line;
                    size_t kn = eq;
                    const char *val = line + eq + 1u;
                    size_t vn = ln - eq - 1u;
                    g100d_trim(&key, &kn);
                    g100d_trim(&val, &vn);
                    if (g100d_ieq(key, kn, "size")) {
                        if (!g100d_parse_u32_dec(val, vn, &out->size)) return false;
                        have_size = true;
                    } else if (g100d_ieq(key, kn, "crc32")) {
                        if (!g100d_parse_u32_hex(val, vn, &out->crc32)) return false;
                        have_crc = true;
                    } else if (g100d_ieq(key, kn, "version")) {
                        const size_t n = vn < sizeof(out->version) - 1u ? vn : sizeof(out->version) - 1u;
                        for (size_t i = 0u; i < n; ++i) out->version[i] = val[i];
                        out->version[n] = '\0';
                    }
                }
            }
        }
        pos = end;
        while (pos < len && (buf[pos] == '\n' || buf[pos] == '\r')) ++pos;
    }
    if (!header || !have_size || !have_crc || out->size < 8u) return false;
    out->present = true;
    return true;
}

bool g100d_is_loader_upd_header(const uint8_t *hdr, size_t len) {
    if (hdr == NULL || len < G100D_UPD_HEADER_LEN) {
        return false;
    }
    if (hdr[0] != (uint8_t)'U' || hdr[1] != (uint8_t)'P' ||
        hdr[2] != (uint8_t)'D' || hdr[3] != 0u) {
        return false;
    }
    static const uint8_t model[7] = { 'M', 'C', '3', '2', '3', '1', 0u };
    for (size_t i = 0u; i < sizeof(model); ++i) {
        if (hdr[12u + i] != model[i]) {
            return false;
        }
    }
    const uint16_t v0 = (uint16_t)((uint16_t)hdr[28] | ((uint16_t)hdr[29] << 8u));
    const uint16_t v1 = (uint16_t)((uint16_t)hdr[30] | ((uint16_t)hdr[31] << 8u));
    return v0 == G100D_UPD_LOADER_VERSION && v1 == G100D_UPD_LOADER_VERSION;
}

/* =========================================================================
 * Pre-Patch Original-Word Safety Verifier
 * ========================================================================= */

bool g100d_verify_original_words(
    const uint32_t *addr,
    const uint32_t *expected,
    size_t count
) {
    if (addr == NULL || expected == NULL || count == 0u) {
        return false;
    }

    const volatile uint32_t *live = (const volatile uint32_t *)addr;
    for (size_t i = 0u; i < count; ++i) {
        if (live[i] != expected[i]) {
            return false;
        }
    }
    return true;
}

/* =========================================================================
 * Target HAL Table (zero .bss/.data overhead; zero runtime Flash writes)
 * ========================================================================= */

static uint32_t g100d_hal_ticks_ms(void) {
    return 0u;
}

static int g100d_hal_file_read(const char *path, void *dst, size_t max_len, size_t *out_len) {
    (void)path;
    (void)dst;
    (void)max_len;
    if (out_len != NULL) {
        *out_len = 0u;
    }
    return -1;
}

static int g100d_hal_file_write_atomic(const char *path, const void *src, size_t len) {
    /* Camera runtime code never writes Flash; SD atomic write is bound by the loader. */
    (void)path;
    (void)src;
    (void)len;
    return -1;
}

static int g100d_hal_lut3d_apply_9x9x9(const uint8_t *packed_lut, size_t len) {
    if (packed_lut == NULL || (len != G100D_LUT3D_RAW_BYTES && len != G100D_LUT3D_PACKED_BYTES)) {
        return -1;
    }
    /* Bound to the FARPOOL ISP double-buffer slot by the RAM loader. */
    return -1;
}

static void g100d_hal_log_msg(const char *msg) {
    (void)msg;
}

static void g100d_hal_photo_style_get(uint8_t *s, uint8_t *c) {
    /* Read the master: it is the sync source and what the stock apply
     * reads, so it reflects a set() immediately (the live copy lags the
     * background sync by up to ~0.5 s). */
    if (s != NULL) {
        *s = *(const volatile uint8_t *)G100D_STYLE_MASTER_S_RAM;
    }
    if (c != NULL) {
        *c = *(const volatile uint8_t *)G100D_STYLE_MASTER_C_RAM;
    }
}

static void g100d_hal_photo_style_set(uint8_t s, uint8_t c) {
    /* RAM cells only; never Flash. Write the master (sync source, read by
     * the stock apply on events such as shutter half-press) and the live
     * copy (instant OSD); the background sync propagates the master to all
     * other copies within ~0.5 s. */
    *(volatile uint8_t *)G100D_STYLE_MASTER_S_RAM = s;
    *(volatile uint8_t *)G100D_STYLE_MASTER_C_RAM = c;
    *(volatile uint8_t *)G100D_STYLE_S_RAM = s;
    *(volatile uint8_t *)G100D_STYLE_C_RAM = c;
}

static const prismanta_hal_t g_g100d_hal = {
    .ticks_ms = g100d_hal_ticks_ms,
    .file_read = g100d_hal_file_read,
    .file_write_atomic = g100d_hal_file_write_atomic,
    .lut3d_apply_9x9x9 = g100d_hal_lut3d_apply_9x9x9,
    .log_msg = g100d_hal_log_msg,
    .photo_style_map = g100d_photo_style_map,
    .photo_style_get = g100d_hal_photo_style_get,
    .photo_style_set = g100d_hal_photo_style_set,
    .photo_style_is_log = g100d_native_log,
};

const prismanta_hal_t *g100d_target_hal(void) {
    return &g_g100d_hal;
}
