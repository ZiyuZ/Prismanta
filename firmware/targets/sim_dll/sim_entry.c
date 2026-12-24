#include "prismanta_core.h"
#include "prismanta_library.h"

#include <stdio.h>
#include <string.h>

#if defined(_WIN32)
#define PRISMANTA_EXPORT __declspec(dllexport)
#else
#define PRISMANTA_EXPORT __attribute__((visibility("default")))
#endif

#define SIM_LUT_PACK_CAP (4u * 1024u * 1024u)

static prismanta_app_t g_sim_app;
static prismanta_library_t g_library;
static uint8_t g_lut_pack_buf[SIM_LUT_PACK_CAP];
static uint8_t g_live_bg_rgba[PRISMANTA_SIM_WIDTH * PRISMANTA_SIM_HEIGHT * 4u];
static int g_has_live_bg = 0;

static int sim_file_read(const char *path, void *dst, size_t max_len, size_t *out_len) {
    if (path == NULL || path[0] == '\0' || dst == NULL || max_len == 0u || out_len == NULL) {
        return -1;
    }
    FILE *fp = fopen(path, "rb");
    if (fp == NULL) {
        return -2;
    }
    const size_t n = fread(dst, 1u, max_len, fp);
    const int err = ferror(fp);
    (void)fclose(fp);
    if (err != 0) {
        return -3;
    }
    *out_len = n;
    return 0;
}

static void sim_log_msg(const char *msg) {
    if (msg != NULL) {
        (void)fprintf(stderr, "[prismanta-sim] %s\n", msg);
    }
}

static const prismanta_hal_t g_sim_hal = {
    .ticks_ms = NULL,
    .file_read = sim_file_read,
    .file_write_atomic = NULL,
    .lut3d_apply_9x9x9 = NULL,
    .log_msg = sim_log_msg,
};

static uint8_t map_v9_guide_code(int guides) {
    switch (guides) {
        case 0:  return (uint8_t)PRISMANTA_GUIDE_OFF;
        case 1:  return (uint8_t)PRISMANTA_GUIDE_239;
        case 2:  return (uint8_t)PRISMANTA_GUIDE_200;
        case 3:  return (uint8_t)PRISMANTA_GUIDE_185;
        case 4:  return (uint8_t)PRISMANTA_GUIDE_169;
        case 5:  return (uint8_t)PRISMANTA_GUIDE_11;
        case 6:  return (uint8_t)PRISMANTA_GUIDE_11;
        case 7:  return (uint8_t)PRISMANTA_GUIDE_916;
        default: return (uint8_t)PRISMANTA_GUIDE_11;
    }
}

/* =========================================================================
 * Core shared implementation
 * ========================================================================= */

static int sim_init_impl(const char *lut_pack_path) {
    prismanta_app_init(&g_sim_app, &g_sim_hal);
    g_has_live_bg = 0;
    if (lut_pack_path != NULL && lut_pack_path[0] != '\0') {
        return prismanta_app_load_lut_pack(
            &g_sim_app,
            lut_pack_path,
            g_lut_pack_buf,
            sizeof(g_lut_pack_buf)
        );
    }
    return 0;
}

static void sim_open_impl(void) {
    g_sim_app.menu_open = 1u;
}

static int sim_is_open_impl(void) {
    return (int)g_sim_app.menu_open;
}

static void sim_set_lang_impl(int lang_id) {
    g_sim_app.lang_id = (uint8_t)(lang_id != 0 ? 1u : 0u);
}

static void sim_key_impl(int key_code) {
    prismanta_app_on_key(&g_sim_app, (prismanta_key_t)key_code);
}

static void sim_touch_impl(int x, int y, int phase) {
    prismanta_app_on_touch(&g_sim_app, (int32_t)x, (int32_t)y, (prismanta_touch_phase_t)phase);
}

static int sim_lut_active_impl(void) {
    return prismanta_app_is_lut_active(&g_sim_app);
}

static void sim_set_hud_demo_impl(int guides, int dim, int safe) {
    const uint8_t gm = map_v9_guide_code(guides);
    const uint8_t dm = (uint8_t)(dim < 0 ? 0 : (dim > 3 ? 3 : dim));
    const uint8_t sf = (uint8_t)(safe != 0 ? 1u : 0u);
    prismanta_app_set_hud(&g_sim_app, gm, dm, sf);
}

static void sim_set_bg_rgb_impl(const uint8_t *rgb, int w, int h) {
    if (rgb == NULL || w <= 0 || h <= 0) {
        g_has_live_bg = 0;
        return;
    }

    const int dst_w = (int)PRISMANTA_SIM_WIDTH;
    const int dst_h = (int)PRISMANTA_SIM_HEIGHT;

    /* Aspect-fill (cover) center-crop scaling into static 960x640 RGBA buffer. */
    const double src_aspect = (double)w / (double)h;
    const double dst_aspect = (double)dst_w / (double)dst_h;
    double crop_w = (double)w;
    double crop_h = (double)h;
    double off_x = 0.0;
    double off_y = 0.0;

    if (src_aspect > dst_aspect) {
        crop_w = (double)h * dst_aspect;
        off_x = ((double)w - crop_w) * 0.5;
    } else if (src_aspect < dst_aspect) {
        crop_h = (double)w / dst_aspect;
        off_y = ((double)h - crop_h) * 0.5;
    }

    const double step_x = crop_w / (double)dst_w;
    const double step_y = crop_h / (double)dst_h;

    for (int y = 0; y < dst_h; ++y) {
        double sy_f = off_y + ((double)y + 0.5) * step_y - 0.5;
        if (sy_f < 0.0) {
            sy_f = 0.0;
        }
        int sy0 = (int)sy_f;
        if (sy0 >= h - 1) {
            sy0 = h - 1;
        }
        const int sy1 = (sy0 + 1 < h) ? (sy0 + 1) : sy0;
        const double fy = sy_f - (double)sy0;
        const int fy_q = (int)(fy * 256.0 + 0.5);
        const int fy0_q = 256 - fy_q;

        uint8_t *dst_row = g_live_bg_rgba + (size_t)y * (size_t)dst_w * 4u;
        const uint8_t *src_row0 = rgb + (size_t)sy0 * (size_t)w * 3u;
        const uint8_t *src_row1 = rgb + (size_t)sy1 * (size_t)w * 3u;

        for (int x = 0; x < dst_w; ++x) {
            double sx_f = off_x + ((double)x + 0.5) * step_x - 0.5;
            if (sx_f < 0.0) {
                sx_f = 0.0;
            }
            int sx0 = (int)sx_f;
            if (sx0 >= w - 1) {
                sx0 = w - 1;
            }
            const int sx1 = (sx0 + 1 < w) ? (sx0 + 1) : sx0;
            const double fx = sx_f - (double)sx0;
            const int fx_q = (int)(fx * 256.0 + 0.5);
            const int fx0_q = 256 - fx_q;

            const uint8_t *p00 = src_row0 + (size_t)sx0 * 3u;
            const uint8_t *p01 = src_row0 + (size_t)sx1 * 3u;
            const uint8_t *p10 = src_row1 + (size_t)sx0 * 3u;
            const uint8_t *p11 = src_row1 + (size_t)sx1 * 3u;

            for (int c = 0; c < 3; ++c) {
                const int top = (int)p00[c] * fx0_q + (int)p01[c] * fx_q;
                const int bot = (int)p10[c] * fx0_q + (int)p11[c] * fx_q;
                int v = (top * fy0_q + bot * fy_q + 32768) >> 16;
                if (v < 0) {
                    v = 0;
                } else if (v > 255) {
                    v = 255;
                }
                dst_row[(size_t)x * 4u + (size_t)c] = (uint8_t)v;
            }
            dst_row[(size_t)x * 4u + 3u] = 255u;
        }
    }

    g_has_live_bg = 1;
}

static void sim_render_impl(uint32_t dt_ms, void *rgba_out) {
    prismanta_fb_t fb = {
        .width = (uint16_t)PRISMANTA_SIM_WIDTH,
        .height = (uint16_t)PRISMANTA_SIM_HEIGHT,
        .rgba = (uint8_t *)rgba_out,
    };
    prismanta_app_render_with_bg(
        &g_sim_app,
        dt_ms,
        g_has_live_bg ? g_live_bg_rgba : NULL,
        &fb
    );
}

/* =========================================================================
 * Exported ABI: v9_* (used by crates/prismanta-sim)
 * ========================================================================= */

PRISMANTA_EXPORT int v9_init(const char *lut_pack_path) {
    return sim_init_impl(lut_pack_path);
}

/* The host resolves UTF-8 card roots and restricts writes to the two settings files. */
PRISMANTA_EXPORT int prismanta_sim_card(pm_library_read_t read, pm_library_write_t write) {
    prismanta_app_t next;
    prismanta_app_init(&next, &g_sim_hal);
    int rc = prismanta_library_mount(&next, &g_library, read, write);
    if (rc != 0) {
        if (g_sim_app.lut_rec_size == 0u) prismanta_app_init(&g_sim_app, &g_sim_hal);
        return rc;
    }
    g_sim_app = next;
    return 0;
}

PRISMANTA_EXPORT void prismanta_sim_idle(void) {
    prismanta_library_idle(&g_sim_app);
}

/* The host reads Unicode paths and embedded packs. Commit only after validating
 * all declared records so a failed reload preserves the running preview. */
PRISMANTA_EXPORT int prismanta_sim_init_pack(const uint8_t *data, size_t len) {
    if (len == 0u) {
        return sim_init_impl(NULL);
    }
    if (data == NULL || len > sizeof(g_lut_pack_buf)) {
        return -1;
    }
    prismanta_app_t next;
    prismanta_app_init(&next, &g_sim_hal);
    const int rc = prismanta_app_attach_lut_pack(&next, data, len);
    if (rc != 0) {
        return rc;
    }
    const uint16_t count = (uint16_t)((uint16_t)data[4] | ((uint16_t)data[5] << 8));
    if (next.lut_count != count) {
        return -5;
    }
    memcpy(g_lut_pack_buf, data, len);
    next.lut_pack_data = g_lut_pack_buf;
    g_sim_app = next;
    g_has_live_bg = 0;
    return 0;
}

PRISMANTA_EXPORT void v9_open(void) {
    sim_open_impl();
}

/* Studio uses zero-based records. An empty film slot (-1) preserves the last grade. */
PRISMANTA_EXPORT int prismanta_sim_select(int index, int tab, int strength, int warm,
                                          int tint, int contrast, int grain) {
    if (index == -1 && tab == 0) {
        g_sim_app.dial_edit = 0u;
        g_sim_app.tab_index = PRISMANTA_TAB_FILMS;
        g_sim_app.row_index = 1u;
        g_sim_app.lut_index = 0u;
        g_sim_app.film_cursor = 0u;
        return 0;
    }
    if (index < 0 || index >= g_sim_app.lut_count || tab < 0 || tab > 1 ||
        strength < 0 || strength > 100 || warm < -12 || warm > 12 ||
        tint < -12 || tint > 12 || contrast < -20 || contrast > 20 ||
        grain < 0 || grain >= PRISMANTA_GRAIN_COUNT) {
        return -1;
    }
    const uint16_t id = (uint16_t)(index + 1);
    g_sim_app.dial_edit = 0u;
    g_sim_app.lut_index = id;
    g_sim_app.last_lut_index = id;
    g_sim_app.film_cursor = id;
    g_sim_app.lut_cursor = id;
    g_sim_app.tab_index = (uint8_t)tab;
    g_sim_app.row_index = 1u;
    g_sim_app.lut_strength = (uint8_t)strength;
    g_sim_app.wb_warm = (int8_t)warm;
    g_sim_app.wb_tint = (int8_t)tint;
    g_sim_app.contrast = (int8_t)contrast;
    g_sim_app.grain_level = (uint8_t)grain;
    return 0;
}


PRISMANTA_EXPORT int v9_is_open(void) {
    return sim_is_open_impl();
}

PRISMANTA_EXPORT void v9_set_lang(int lang_id) {
    sim_set_lang_impl(lang_id);
}

PRISMANTA_EXPORT void v9_key(int key_code) {
    sim_key_impl(key_code);
}

PRISMANTA_EXPORT void v9_touch(int x, int y, int phase) {
    sim_touch_impl(x, y, phase);
}

PRISMANTA_EXPORT void v9_render(uint32_t dt_ms, void *rgba_out) {
    sim_render_impl(dt_ms, rgba_out);
}

PRISMANTA_EXPORT int v9_lut_active(void) {
    return sim_lut_active_impl();
}

PRISMANTA_EXPORT void v9_set_hud_demo(int guides, int dim, int safe) {
    sim_set_hud_demo_impl(guides, dim, safe);
}

PRISMANTA_EXPORT void v9_set_bg_rgb(const uint8_t *rgb, int w, int h) {
    sim_set_bg_rgb_impl(rgb, w, h);
}

/* =========================================================================
 * Exported ABI aliases: prismanta_sim_*
 * ========================================================================= */

PRISMANTA_EXPORT int prismanta_sim_init(const char *lut_pack_path) {
    return sim_init_impl(lut_pack_path);
}

PRISMANTA_EXPORT void prismanta_sim_open(void) {
    sim_open_impl();
}

PRISMANTA_EXPORT int prismanta_sim_is_open(void) {
    return sim_is_open_impl();
}

PRISMANTA_EXPORT void prismanta_sim_set_lang(int lang_id) {
    sim_set_lang_impl(lang_id);
}

PRISMANTA_EXPORT void prismanta_sim_key(int key_code) {
    sim_key_impl(key_code);
}

PRISMANTA_EXPORT void prismanta_sim_touch(int x, int y, int phase) {
    sim_touch_impl(x, y, phase);
}

PRISMANTA_EXPORT void prismanta_sim_render(uint32_t dt_ms, void *rgba_out) {
    sim_render_impl(dt_ms, rgba_out);
}

PRISMANTA_EXPORT int prismanta_sim_lut_active(void) {
    return sim_lut_active_impl();
}

PRISMANTA_EXPORT void prismanta_sim_set_hud_demo(int guides, int dim, int safe) {
    sim_set_hud_demo_impl(guides, dim, safe);
}

PRISMANTA_EXPORT void prismanta_sim_set_bg_rgb(const uint8_t *rgb, int w, int h) {
    sim_set_bg_rgb_impl(rgb, w, h);
}
