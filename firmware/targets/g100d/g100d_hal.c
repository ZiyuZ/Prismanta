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
    if (g100d_ieq(val, len, "0") ||
        g100d_ieq(val, len, "fn4") ||
        g100d_ieq(val, len, "click") ||
        g100d_ieq(val, len, "fn4_click")) {
        *out = G100D_TRIGGER_FN4_CLICK;
        return 1;
    }
    if (g100d_ieq(val, len, "1") ||
        g100d_ieq(val, len, "fn1") ||
        g100d_ieq(val, len, "fn1_hold")) {
        *out = G100D_TRIGGER_FN1_HOLD;
        return 1;
    }
    if (g100d_ieq(val, len, "2") ||
        g100d_ieq(val, len, "menu") ||
        g100d_ieq(val, len, "menu_hold")) {
        *out = G100D_TRIGGER_MENU_HOLD;
        return 1;
    }
    if (g100d_ieq(val, len, "3") ||
        g100d_ieq(val, len, "disp") ||
        g100d_ieq(val, len, "disp_hold")) {
        *out = G100D_TRIGGER_DISP_HOLD;
        return 1;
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

prismanta_key_t g100d_translate_keys(
    uint32_t pressed_mask,
    uint32_t held_mask,
    uint8_t trigger_mode,
    uint8_t menu_open
) {
    if (menu_open == 0u) {
        switch (trigger_mode) {
            case G100D_TRIGGER_FN4_CLICK:
                return ((pressed_mask & G100D_KEY_FN4) != 0u)
                    ? PRISMANTA_KEY_FN1
                    : PRISMANTA_KEY_NONE;
            case G100D_TRIGGER_FN1_HOLD:
                return ((held_mask & G100D_KEY_FN1) != 0u)
                    ? PRISMANTA_KEY_FN1
                    : PRISMANTA_KEY_NONE;
            case G100D_TRIGGER_MENU_HOLD:
                return ((held_mask & G100D_KEY_CENTER) != 0u)
                    ? PRISMANTA_KEY_FN1
                    : PRISMANTA_KEY_NONE;
            case G100D_TRIGGER_DISP_HOLD:
                return ((held_mask & G100D_KEY_DISP) != 0u)
                    ? PRISMANTA_KEY_FN1
                    : PRISMANTA_KEY_NONE;
            default:
                return PRISMANTA_KEY_NONE;
        }
    }

    /* Instant half-shutter exit back to Live View takes highest priority. */
    if ((pressed_mask & G100D_KEY_S1) != 0u) {
        return PRISMANTA_KEY_BACK;
    }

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
    if ((pressed_mask & G100D_KEY_FN2) != 0u) {
        return PRISMANTA_KEY_FN2;
    }

    return PRISMANTA_KEY_NONE;
}

/* =========================================================================
 * Lightweight PRISM.CFG Parser
 * ========================================================================= */

void g100d_boot_cfg_defaults(g100d_boot_cfg_t *out) {
    if (out == NULL) {
        return;
    }
    out->lang_id = 0u;           /* ZH default */
    out->trigger_mode = G100D_TRIGGER_FN4_CLICK;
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

        if (g100d_ieq(key, key_len, "lang")) {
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

static const prismanta_hal_t g_g100d_hal = {
    .ticks_ms = g100d_hal_ticks_ms,
    .file_read = g100d_hal_file_read,
    .file_write_atomic = g100d_hal_file_write_atomic,
    .lut3d_apply_9x9x9 = g100d_hal_lut3d_apply_9x9x9,
    .log_msg = g100d_hal_log_msg,
};

const prismanta_hal_t *g100d_target_hal(void) {
    return &g_g100d_hal;
}
