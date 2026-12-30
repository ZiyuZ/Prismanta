#include "prismanta_core.h"
#include "prismanta_library.h"
#include "g100d_ui.h"

#include <stdio.h>
#include <string.h>
#include <time.h>

#if defined(_WIN32)
#define PRISMANTA_EXPORT __declspec(dllexport)
#else
#define PRISMANTA_EXPORT __attribute__((visibility("default")))
#endif

#define SIM_LUT_PACK_CAP (4u * 1024u * 1024u)

static prismanta_app_t g_sim_app;
static bool sim_movie;
static prismanta_library_t g_library;
static pm_workspace_t workspace;
static pm_swatch_table_t g_swatches;
static uint8_t g_lut_pack_buf[SIM_LUT_PACK_CAP];
static uint8_t g_live_bg_rgba[PRISMANTA_SIM_WIDTH * PRISMANTA_SIM_HEIGHT * 4u];
static int g_has_live_bg = 0;

static void sim_style_tick(void);

/* Host-only LCD timing preview. Capture the real target driver's publication
 * order, including the single border update on a stationary film shelf.
 * Charge all encoded rows to the corresponding commit, and one band for
 * sparse border edits. A complete staged frame appears in a single step.
 * This models visible progress, not measured ARM or SD card latency. */
#define LCD_BANDS ((PRISMANTA_SIM_HEIGHT + G100D_BAND_ROWS - 1u) / G100D_BAND_ROWS)
static struct {
    uint32_t front[G100D_LCD_WORDS], visible[G100D_LCD_WORDS];
    uint8_t scene[PRISMANTA_SIM_WIDTH * PRISMANTA_SIM_HEIGHT * 4u];
    prismanta_film_strip_t strip;
    unsigned count, done;
    struct { size_t start, bytes; unsigned due; } bands[LCD_BANDS];
} panel;

static void record_publish(void *dst, uint32_t bytes) {
    if (panel.count >= LCD_BANDS) return;
    const size_t start = (size_t)((uint32_t *)dst - panel.front);
    const unsigned rows = (bytes / 4u - 1u) / G100D_LCD_STRIDE + 1u;
    const unsigned cost = start % G100D_LCD_STRIDE ? G100D_BAND_ROWS : rows;
    const unsigned prev = panel.count ? panel.bands[panel.count - 1u].due : 0u;
    panel.bands[panel.count].due = prev + cost;
    panel.bands[panel.count].start = start;
    panel.bands[panel.count++].bytes = bytes;
}

/* elapsed == 0 submits a frame. Polling never advances app state or regrades
 * a scene. Zero budget is also used for the initial fully painted surface. */
PRISMANTA_EXPORT uint32_t prismanta_sim_lcd(uint8_t *out, size_t capacity,
                                            uint32_t budget, uint32_t elapsed) {
    if (!out || capacity < sizeof(panel.scene)) return 0;
    if (!elapsed) {
        sim_style_tick();
        prismanta_fb_t fb = {PRISMANTA_SIM_WIDTH, PRISMANTA_SIM_HEIGHT, panel.scene};
        prismanta_app_render_scene(&g_sim_app, 0, g_has_live_bg ? g_live_bg_rgba : NULL, &fb);
        const g100d_lcd_t lcd = {.front=panel.front, .back=panel.visible,
            .words=G100D_LCD_WORDS, .publish=record_publish};
        if (panel.done < panel.count || !budget) panel.strip.count = 0;
        panel.done = panel.count = 0;
        if (!g100d_lcd_menu(&lcd, &g_sim_app, workspace.scratch, sizeof(workspace.scratch),
                            &panel.strip)) return 0;
    }
    while (panel.done < panel.count &&
           (uint64_t)elapsed * PRISMANTA_SIM_HEIGHT >= (uint64_t)panel.bands[panel.done].due * budget) {
        size_t i = panel.bands[panel.done].start;
        memcpy(panel.visible + i, panel.front + i, panel.bands[panel.done++].bytes);
    }
    for (unsigned y = 0; y < PRISMANTA_SIM_HEIGHT; ++y) {
        for (unsigned x = 0; x < PRISMANTA_SIM_WIDTH; ++x) {
            const size_t i = (y * PRISMANTA_SIM_WIDTH + x) * 4u;
            const uint32_t p = panel.visible[y * G100D_LCD_STRIDE + x];
            const unsigned a = p & 255u;
            for (unsigned c = 0; c < 3u; ++c) {
                const unsigned fg = (p >> (24u - c * 8u)) & 255u;
                out[i + 2u - c] = (uint8_t)((fg * a + panel.scene[i + c] * (255u - a) + 127u) / 255u);
            }
            out[i + 3u] = 255u;
        }
    }
    return panel.count - panel.done;
}

static void sim_log_msg(const char *msg) {
    if (msg != NULL) {
        (void)fprintf(stderr, "[prismanta-sim] %s\n", msg);
    }
}

/* Simulated body Photo Style bytes. The host injects them (menu emulation)
 * and reads back whatever the firmware's auto-switch wrote. The mapping
 * mirrors the G100D target so tests exercise the real tag table. */
static uint8_t sim_style_s, sim_style_c;

static void sim_photo_style_get(uint8_t *s, uint8_t *c) {
    if (s != NULL) {
        *s = sim_style_s;
    }
    if (c != NULL) {
        *c = sim_style_c;
    }
}

static void sim_photo_style_set(uint8_t s, uint8_t c) {
    sim_style_s = s;
    sim_style_c = c;
}

static void sim_style_tick(void) {
    prismanta_app_update_photo_style(&g_sim_app);
}

PRISMANTA_EXPORT uint32_t prismanta_sim_notice_ms(uint32_t dt_ms) {
    if (prismanta_app_advance_time(&g_sim_app, dt_ms)) panel.strip.count = 0u;
    return prismanta_redraw_ms(&g_sim_app);
}

static bool sim_date(uint8_t d[3]) {
    const time_t now = time(NULL);
    const struct tm *t = localtime(&now);
    if (!t) return false;
    d[0] = (uint8_t)(t->tm_year%100);
    d[1] = (uint8_t)(t->tm_mon+1);
    d[2] = (uint8_t)t->tm_mday;
    return true;
}

static const prismanta_hal_t g_sim_hal = {
    .date = sim_date,
    .ticks_ms = NULL,
    .file_read = NULL,
    .file_write_atomic = NULL,
    .lut3d_apply_9x9x9 = NULL,
    .log_msg = sim_log_msg,
    .photo_style_map = g100d_photo_style_map,
    .photo_style_get = sim_photo_style_get,
    .photo_style_set = sim_photo_style_set,
    .photo_style_is_log = g100d_native_log,
};

static void sim_open_impl(void) {
    if (!g_sim_app.menu_open) prismanta_app_on_key(&g_sim_app, PRISMANTA_KEY_FN1);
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
    const uint8_t gm = guides >= 0 && guides < PRISMANTA_GUIDE_COUNT ?
        (uint8_t)guides : (uint8_t)PRISMANTA_GUIDE_OFF;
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
    sim_style_tick();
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

/* Composite the camera's notice on a single frame. The host owns its timer. */
PRISMANTA_EXPORT uint32_t prismanta_sim_ready(uint8_t *rgba, size_t capacity) {
    if (!prismanta_ready_ms(&g_sim_app) || !rgba || capacity < PRISMANTA_SIM_WIDTH * PRISMANTA_SIM_HEIGHT * 4u ||
        !prismanta_draw_ready(workspace.scratch, sizeof(workspace.scratch), g_sim_app.lang_id))
        return 0u;
    const size_t x = (PRISMANTA_SIM_WIDTH - PRISMANTA_READY_WIDTH) / 2u;
    const size_t bytes = PRISMANTA_READY_WIDTH * 4u;
    for (size_t y = 0; y < PRISMANTA_READY_HEIGHT; ++y) {
        size_t offset = ((PRISMANTA_READY_Y + y) * PRISMANTA_SIM_WIDTH + x) * 4u;
        memcpy(rgba + offset, workspace.scratch + y * bytes, bytes);
    }
    return prismanta_ready_ms(&g_sim_app);
}

/* The host resolves UTF-8 card roots and restricts writes to the two settings files. */
PRISMANTA_EXPORT int prismanta_sim_card(pm_library_read_t read, pm_library_write_t write, int preview) {
    prismanta_app_t next;
    prismanta_app_init(&next, &g_sim_hal);
    int rc = prismanta_library_mount(&next, &g_library, &workspace, read, write, &g_swatches);
    if (rc != 0) {
        if (g_sim_app.lut_rec_size == 0u) prismanta_app_init(&g_sim_app, &g_sim_hal);
        return rc;
    }
    /* An explicit Studio selection takes precedence over the opening page. */
    next.menu_open = (uint8_t)(preview != 0);
    sim_movie = false;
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
        prismanta_app_init(&g_sim_app, &g_sim_hal);
        g_has_live_bg = 0;
        return 0;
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

/* Pack selections are zero-based. Original (-1) preserves the last grade. */
PRISMANTA_EXPORT int prismanta_sim_select(int index, int tab, int strength, int warm,
                                          int tint, int contrast, int grain) {
    if (index == -1 && tab == 0) {
        g_sim_app.home = false;
        g_sim_app.previous = 0u;
        g_sim_app.tab_index = PRISMANTA_TAB_FILMS;
        g_sim_app.row_index = 1u;
        g_sim_app.lut_index = 0u;
        g_sim_app.film_cursor = 0u;
        g_sim_app.lut_cursor = 0u;
        return 0;
    }
    if (index < 0 || index >= g_sim_app.lut_count || tab < 0 || tab > 1 ||
        strength < 0 || strength > 100 || warm < -12 || warm > 12 ||
        tint < -12 || tint > 12 || contrast < -20 || contrast > 20 ||
        grain < 0 || grain >= PRISMANTA_GRAIN_COUNT) {
        return -1;
    }
    const uint16_t id = (uint16_t)(index + 1);
    g_sim_app.home = false;
    g_sim_app.previous = id;
    g_sim_app.original[4] = (uint8_t)tab;
    g_sim_app.lut_index = id;
    g_sim_app.last_lut_index = id;
    g_sim_app.film_cursor = tab == PRISMANTA_TAB_FILMS ? id : 0u;
    g_sim_app.lut_cursor = tab == PRISMANTA_TAB_LUTS ? id : 0u;
    g_sim_app.tab_index = (uint8_t)tab;
    g_sim_app.row_index = 1u;
    g_sim_app.lut_strength = (uint8_t)strength;
    g_sim_app.wb_warm = (int8_t)warm;
    g_sim_app.wb_tint = (int8_t)tint;
    g_sim_app.contrast = (int8_t)contrast;
    g_sim_app.grain_level = (uint8_t)grain;
    return 0;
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
    if (!g_sim_app.menu_open) prismanta_video_mode(&g_sim_app,sim_movie);
}

PRISMANTA_EXPORT void prismanta_sim_movie(int movie) {
    prismanta_app_cancel_menu(&g_sim_app);
    sim_movie = movie != 0;
    prismanta_video_mode(&g_sim_app,sim_movie);
    panel.strip.count = 0u;
    prismanta_app_on_key(&g_sim_app,PRISMANTA_KEY_FN1);
}

PRISMANTA_EXPORT void prismanta_sim_touch(int x, int y, int phase) {
    sim_touch_impl(x, y, phase);
    if (!g_sim_app.menu_open) prismanta_video_mode(&g_sim_app,sim_movie);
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

/* Body Photo Style bytes for auto-switch tests: inject with set, read back
 * what the firmware wrote with get. Packed as s | (c << 8). */
PRISMANTA_EXPORT void prismanta_sim_body_style_set(uint32_t sc) {
    sim_style_s = (uint8_t)(sc & 0xFFu);
    sim_style_c = (uint8_t)((sc >> 8) & 0xFFu);
}

PRISMANTA_EXPORT uint32_t prismanta_sim_body_style_get(void) {
    return (uint32_t)sim_style_s | ((uint32_t)sim_style_c << 8);
}
