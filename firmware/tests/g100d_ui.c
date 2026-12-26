#include "g100d_events.h"
#include "g100d_font.h"
#include "g100d_jpeg.h"
#include "prismanta_photo.h"
#include "prismanta_library.h"
#include <stdio.h>
#include <string.h>
#ifdef NDEBUG
#undef NDEBUG
#endif
#include <assert.h>

#define WIDTH PRISMANTA_SIM_WIDTH
#define HEIGHT PRISMANTA_SIM_HEIGHT
#define MARKER 0x5a3c467du
static uint32_t front[G100D_LCD_WORDS], back[G100D_LCD_WORDS];
static uint8_t band[G100D_BAND_BYTES], full[WIDTH * HEIGHT * 4u];
static uint8_t pack[PRISMANTA_NLUT_HEADER_LEN + PRISMANTA_NLUT_REC_SIZE * 64u];
static size_t pack_size;
static unsigned checks;
static bool swap_midframe(const uint32_t *a, const uint32_t *b) {
    assert(a == front && b == back);
    return ++checks < 3u;
}

static void verify_frame(prismanta_app_t *app) {
    prismanta_fb_t fb = { WIDTH, HEIGHT, full };
    memset(full, 0, sizeof(full));
    assert(prismanta_app_draw_osd(app, &fb, sizeof(full)));
    for (uint32_t y = 0; y < HEIGHT; y += G100D_BAND_ROWS) {
        uint32_t rows = HEIGHT - y;
        if (rows > G100D_BAND_ROWS) rows = G100D_BAND_ROWS;
        size_t bytes = rows * WIDTH * 4u;
        memset(band, 0, sizeof(band));
        assert(prismanta_app_draw_osd_rows(app, band, bytes, (uint16_t)y, (uint16_t)rows));
        assert(memcmp(band, full + y * WIDTH * 4u, bytes) == 0);
    }
    g100d_lcd_t lcd = {.front=front, .back=back, .words=G100D_LCD_WORDS};
    assert(g100d_lcd_present(&lcd, app, band, sizeof(band)));
    for (uint32_t y = 0; y < HEIGHT; ++y) {
        for (uint32_t x = 0; x < G100D_LCD_STRIDE; ++x) {
            uint32_t i = y * G100D_LCD_STRIDE + x;
            assert(back[i] == i);
            if (x >= WIDTH) {
                assert(front[i] == MARKER);
                continue;
            }
            const uint8_t *p = full + (y * WIDTH + x) * 4u;
            unsigned alpha = front[i] & 255u;
            assert(alpha == p[3]);
            for (unsigned c = 0; c < 3; ++c) {
                unsigned v = (front[i] >> (24u - 8u*c)) & 255u;
                assert((v * alpha + 127u) / 255u == p[c]);
            }
        }
    }
    assert(g100d_lcd_present(&lcd, NULL, NULL, 0));
    for (uint32_t i = 0; i < G100D_LCD_WORDS; ++i)
        assert(front[i] == (i % G100D_LCD_STRIDE < WIDTH ? i : MARKER));
}

static void test_ready(void) {
    static uint8_t notice[PRISMANTA_READY_WIDTH * PRISMANTA_READY_HEIGHT * 4u];
    g100d_lcd_t lcd = {.front=front, .back=back, .words=G100D_LCD_WORDS};
    const unsigned left = (WIDTH - PRISMANTA_READY_WIDTH) / 2u;
    assert(!g100d_lcd_ready(&lcd, notice, sizeof(notice)-1u, 0u));
    for (uint8_t lang = 0; lang < 2u; ++lang) {
        assert(g100d_lcd_ready(&lcd, notice, sizeof(notice), lang));
        for (unsigned y = 0; y < HEIGHT; ++y) {
            for (unsigned x = 0; x < G100D_LCD_STRIDE; ++x) {
                unsigned i = y * G100D_LCD_STRIDE + x;
                if (y - PRISMANTA_READY_Y < PRISMANTA_READY_HEIGHT && x - left < PRISMANTA_READY_WIDTH) {
                    const uint8_t *p = notice + ((y - PRISMANTA_READY_Y) * PRISMANTA_READY_WIDTH + x - left) * 4u;
                    assert(p[3] == 255u);
                    assert(front[i] == (((uint32_t)p[0]<<24) | ((uint32_t)p[1]<<16) | ((uint32_t)p[2]<<8) | 255u));
                } else assert(front[i] == MARKER);
                assert(back[i] == i);
            }
        }
        assert(g100d_lcd_ready(&lcd, NULL, 0, lang));
        for (unsigned i = 0; i < G100D_LCD_WORDS; ++i) {
            bool inside = i / G100D_LCD_STRIDE - PRISMANTA_READY_Y < PRISMANTA_READY_HEIGHT &&
                          i % G100D_LCD_STRIDE - left < PRISMANTA_READY_WIDTH;
            assert(front[i] == (inside ? back[i] : MARKER));
            front[i] = MARKER;
        }
    }
    puts("LCD: startup notice and stock rectangle restore verified");
}

static unsigned publishes;
static void count_publish(void *dst, uint32_t bytes) {
    assert((uint32_t *)dst >= front && (uint32_t *)dst + bytes / 4u <= front + G100D_LCD_WORDS);
    ++publishes;
}

static void test_cursor(prismanta_app_t app) {
    static uint32_t reference[G100D_LCD_WORDS];
    memcpy(reference, front, sizeof(front));
    g100d_lcd_t lcd = {.front=front, .back=back, .words=G100D_LCD_WORDS, .publish=count_publish};
    g100d_lcd_t expected = {.front=reference, .back=back, .words=G100D_LCD_WORDS};
    prismanta_film_strip_t cache = {0};
    app.menu_open = 1u;
    app.home = false;
    app.tab_index = PRISMANTA_TAB_FILMS;
    app.row_index = 1u;
    app.film_cursor = app.lut_index = 1u;
    for (unsigned n = 0; n <= 9u; ++n) {
        if (n && n <= 6u) prismanta_app_on_key(&app, PRISMANTA_KEY_REAR_NEXT);
        if (n == 7u) prismanta_app_on_key(&app, PRISMANTA_KEY_REAR_PREV);
        if (n == 8u) app.guide_mode = PRISMANTA_GUIDE_169;
        if (n == 9u) app.lang_id ^= 1u;
        publishes = 0;
        assert(g100d_lcd_menu(&lcd, &app, band, sizeof(band), &cache));
        /* Whole frame, or just the border pair and the completed status bar. */
        assert(publishes == ((!n || n == 5u || n >= 8u) ? 1u : 2u));
        assert(g100d_lcd_present(&expected, &app, band, sizeof(band)));
        assert(!memcmp(front, reference, sizeof(front)));
    }
    /* Long labels on later shelves must not bleed into the cursor border. */
    for (unsigned i = 0; i <= app.lut_count; ++i) {
        prismanta_app_on_key(&app, PRISMANTA_KEY_REAR_NEXT);
        assert(g100d_lcd_menu(&lcd, &app, band, sizeof(band), &cache));
        assert(g100d_lcd_present(&expected, &app, band, sizeof(band)));
        assert(!memcmp(front, reference, sizeof(front)));
    }
    lcd.current = swap_midframe;
    prismanta_app_on_key(&app, PRISMANTA_KEY_REAR_NEXT);
    assert(!g100d_lcd_menu(&lcd, &app, band, sizeof(band), &cache));
    assert(!cache.count);
    checks = 0u;
    for (unsigned i = 0; i < G100D_LCD_WORDS; ++i) front[i] = MARKER;
    puts("LCD: incremental cursor updates match full frames, page changes and swap abort verified");
}

static void test_lcd(prismanta_app_t *app) {
    for (uint32_t i = 0; i < G100D_LCD_WORDS; ++i) {
        front[i] = MARKER;
        back[i] = i;
    }
    test_ready();
    test_cursor(*app);
    g100d_lcd_t lcd = {.front=front, .back=back, .words=G100D_LCD_WORDS-1u};
    assert(!g100d_lcd_present(&lcd, app, band, sizeof(band)));
    ++lcd.words;
    assert(!g100d_lcd_present(&lcd, app, band, sizeof(band)-1u));
    lcd.back = front+1;
    assert(!g100d_lcd_present(&lcd, app, band, sizeof(band)));
    lcd.back = back;
    lcd.current = swap_midframe;
    assert(!g100d_lcd_present(&lcd, app, band, sizeof(band)));
    for (unsigned i = 0; i < G100D_LCD_WORDS; ++i) assert(front[i] == MARKER);
    assert(!prismanta_app_draw_osd_rows(app, band, sizeof(band), HEIGHT-1u, 2u));
    assert(!prismanta_app_draw_osd_rows(app, band, sizeof(band), 0u, 13u));
    verify_frame(app);
    app->home = false;
    for (uint8_t tab = 0; tab < PRISMANTA_TAB_COUNT; ++tab) {
        app->tab_index = tab;
        app->lang_id = tab & 1u;
        app->guide_mode = tab;
        app->guide_safe = 1u;
        app->row_index = 0u;
        verify_frame(app);
        app->row_index = 1u;
        verify_frame(app);
        if (tab == PRISMANTA_TAB_TUNE) {
            prismanta_app_on_key(app, PRISMANTA_KEY_FRONT_PREV);
            assert(app->row_index == 9u && app->tune_first == 4u);
            verify_frame(app);
            prismanta_app_on_key(app, PRISMANTA_KEY_FRONT_NEXT);
            assert(app->row_index == 1u && !app->tune_first);
        }
    }
    app->peek_mode = 1u;
    verify_frame(app);
    prismanta_app_close_menu(app);
    verify_frame(app);
    puts("LCD: all menu pages, peek and HUD match RGBA, row padding, swap abort and restore verified");
}

static void test_triggers(prismanta_app_t *app) {
    static const uint32_t keys[] = {0x80000u, 0x100000u, 0x200000u, 0x400000u, 0x10u, 0x40u};
    static const prismanta_key_t menu[] = {
        PRISMANTA_KEY_FN1, PRISMANTA_KEY_FN2, PRISMANTA_KEY_FN3, PRISMANTA_KEY_FN4,
        PRISMANTA_KEY_SET, PRISMANTA_KEY_DISP
    };
    static const char *const names[] = {
        "fn4_click", "fn1_hold", "menu_hold", "disp_hold", "fn1_click", "fn2_click",
        "fn3_click", "menu_click", "disp_click", "fn2_hold", "fn3_hold", "fn4_hold"
    };
    g100d_boot_cfg_t cfg;
    char buf[40];
    const char invalid[] = "trigger=fn1\ntrigger_key=fn2_hold\ntrigger=3\ntrigger=S1";
    assert(!g100d_parse_cfg(invalid, sizeof(invalid)-1u, &cfg));
    for (unsigned i = 0; i < PRISMANTA_TRIGGER_KEYS; ++i) {
        const uint32_t key = keys[i];
        assert(g100d_translate_keys(key) == menu[i]);
        for (unsigned hold = 0; hold < 2; ++hold) {
            g100d_input_t in = {0};
            const uint8_t mode = prismanta_trigger_pairs[i][hold];
            snprintf(buf, sizeof(buf), "trigger=%s", names[mode]);
            assert(g100d_parse_cfg(buf, strlen(buf), &cfg) == 1 && cfg.trigger_mode == mode);
            app->trigger_mode = mode;
            prismanta_app_close_menu(app);
            const uint32_t other = keys[(i + 1u) % PRISMANTA_TRIGGER_KEYS];
            assert(!g100d_input_keys(&in, app, other, 0));
            assert(!g100d_input_keys(&in, app, other, 550));
            assert(!g100d_input_keys(&in, app, 0, 600));
            in = (g100d_input_t){0};
            assert(!g100d_input_keys(&in, app, G100D_KEY_S1, 0));
            assert(!g100d_input_keys(&in, app, 0, 100));
            assert(!g100d_input_keys(&in, app, key, 200));
            assert(!g100d_input_keys(&in, app, 0, 219));
            assert(!g100d_input_keys(&in, app, key, 300));
            assert(!g100d_input_keys(&in, app, key | G100D_KEY_UP, 350));
            assert(!g100d_input_keys(&in, app, 0, 400));
            assert(!g100d_input_keys(&in, app, key, 500));
            assert(!g100d_input_keys(&in, app, 0, hold ? 1049u : 1050u));
            assert(!app->menu_open);
            assert(!g100d_input_keys(&in, app, key, 1200));
            assert(!g100d_input_keys(&in, app, key, 1749));
            assert(g100d_input_keys(&in, app, hold ? key : 0u, hold ? 1750u : 1749u));
            assert(app->menu_open);
            if (hold) assert(!g100d_input_keys(&in, app, key, 2400));
            const uint32_t up = hold ? 2450u : 1749u;
            assert(!g100d_input_keys(&in, app, 0, up));
            assert(!g100d_input_keys(&in, app, key, up + 3u));
            assert(!g100d_input_keys(&in, app, 0, up + 5u));
            assert(app->menu_open && !in.pending_set);
            g100d_ui_close(&in, app);
            assert(!g100d_input_keys(&in, app, key, 3000));
            assert(g100d_input_keys(&in, app, 0, hold ? 3550u : 3020u));
            g100d_ui_close(&in, app);
        }
    }
    puts("Triggers: six raw keys, named shortcuts, debounce, chords, release and hold threshold verified");
}

static void test_keys(prismanta_app_t *app) {
    g100d_input_t in = {0};
    app->tab_index = PRISMANTA_TAB_FILMS;
    app->home = false;
    app->trigger_mode = PRISMANTA_TRIGGER_MENU_HOLD;
    assert(!g100d_input_keys(&in, app, G100D_KEY_CENTER, 5));
    assert(!g100d_input_keys(&in, app, 0, 500));
    assert(!app->menu_open);
    assert(!g100d_input_keys(&in, app, G100D_KEY_CENTER, UINT32_MAX-199u));
    assert(!g100d_input_keys(&in, app, G100D_KEY_CENTER, 349));
    assert(g100d_input_keys(&in, app, G100D_KEY_CENTER, 350));
    assert(app->menu_open);
    assert(!g100d_input_keys(&in, app, 0, 400));
    uint16_t active = app->lut_index;
    assert(!g100d_input_keys(&in, app, G100D_KEY_CENTER, 500));
    assert(!g100d_input_keys(&in, app, G100D_KEY_CENTER, 1020));
    assert(app->row_index == 1u && active && active == app->lut_index);
    assert(g100d_input_keys(&in, app, 0, 1200));
    assert(!app->menu_open && app->lut_index == active);
    prismanta_app_on_key(app, PRISMANTA_KEY_FN1);
    assert(g100d_input_keys(&in, app, G100D_KEY_DEL, 1400));
    assert(app->home);
    assert(g100d_input_keys(&in, app, G100D_KEY_DIAL_R, 1510));
    assert(app->tab_index == PRISMANTA_TAB_LUTS);
    assert(!g100d_input_keys(&in, app, G100D_KEY_CENTER, 1600));
    assert(g100d_input_keys(&in, app, 0, 1650));
    assert(!app->home);
    assert(app->lut_cursor == 0u && app->film_cursor == active);
    assert(g100d_input_keys(&in, app, G100D_KEY_DIAL_R, 1680));
    assert(app->lut_index == 1u && app->lut_cursor == 1u && app->film_cursor == 0u);
    assert(!g100d_input_touch(&in, app, 640, 0, 1));
    assert(!g100d_input_touch(&in, app, 0, 480, 1));
    assert(g100d_input_touch(&in, app, 600, 458, 3));
    assert(app->home && app->film_cursor == active);
    assert(g100d_input_touch(&in, app, 0, 0, 0));
    assert(!in.touch_down);
    prismanta_app_on_key(app, PRISMANTA_KEY_SET);
    prismanta_app_on_key(app, PRISMANTA_KEY_RIGHT);
    app->half_shutter_exit = 0;
    assert(!g100d_input_keys(&in, app, G100D_KEY_S1, 1710));
    assert(app->menu_open);
    assert(!g100d_input_keys(&in, app, 0, 1740));
    app->half_shutter_exit = 1;
    assert(g100d_input_keys(&in, app, G100D_KEY_S1, 1800));
    assert(!app->menu_open);
    prismanta_app_on_key(app, PRISMANTA_KEY_FN1);
    assert(!app->home && app->tab_index == PRISMANTA_TAB_LUTS && app->lut_cursor == 1u);
    prismanta_app_close_menu(app);
    puts("Input: time wrap, trigger, short/long SET, shared dial, touch and shutter verified");
}

static g100d_events_t events;
static void test_display_hold(void) {
    uint32_t index = MARKER;
    g100d_events_enable(&events, true);
    assert(!g100d_keep_front(&events, 1u, &index) && index == MARKER);
    g100d_hold_display(&events, true);
    assert(!g100d_keep_front(&events, 2u, &index) && index == MARKER);
    assert(!g100d_keep_front(&events, 0u, NULL));
    assert(g100d_keep_front(&events, 1u, &index) && index == 1u);
    for (unsigned i = 0; i < 200u; ++i) {
        g100d_hold_display(&events, true);
        assert(g100d_keep_front(&events, 0u, &index) && !index);
    }
    for (unsigned i = 0; i < 100u; ++i) (void)g100d_keep_front(&events, 1u, &index);
    index = MARKER;
    assert(!g100d_keep_front(&events, 1u, &index) && index == MARKER);
    g100d_hold_display(&events, true);
    g100d_hold_display(&events, false);
    assert(!g100d_keep_front(&events, 0u, &index));
    g100d_hold_display(&events, true);
    g100d_events_enable(&events, false);
    assert(!g100d_keep_front(&events, 0u, &index));
    puts("LCD: menu hold, invalid index, timeout, release and display loss verified");
}

static void test_events(prismanta_app_t *app) {
    const uint16_t tap[5] = {70u, 330u, 0u, 0u, 1u};
    const uint16_t up[5] = {70u, 330u, 0u, 0u, 2u};
    prismanta_app_init(app, g100d_target_hal());
    assert(!prismanta_app_attach_lut_pack(app, pack, pack_size));
    prismanta_app_close_menu(app);
    assert(!g100d_post_touch(&events, tap));
    assert(!g100d_post_keys(&events, G100D_KEY_FN4, 0u));
    assert(!g100d_dispatch(&events, app, 0));
    g100d_events_enable(&events, true);
    assert(!g100d_post_keys(&events, G100D_KEY_FN4, 0u));
    assert(!g100d_dispatch(&events, app, 0));
    assert(!g100d_post_keys(&events, 0, 0u));
    assert(!app->menu_open);
    assert(g100d_dispatch(&events, app, 20));
    assert(app->menu_open);
    uint8_t tab_before = app->tab_index;
    assert(g100d_post_keys(&events, 0, G100D_FRONT_DIAL_NEXT));
    assert(g100d_post_keys(&events, 0, 0u));
    assert(g100d_dispatch(&events, app, 24));
    assert(app->tab_index == (uint8_t)((tab_before + 1u) % PRISMANTA_TAB_COUNT));
    assert(g100d_post_keys(&events, 0, G100D_FRONT_DIAL_PREV));
    assert(g100d_post_keys(&events, 0, 0u));
    assert(g100d_dispatch(&events, app, 28));
    assert(app->tab_index == tab_before && app->home);
    assert(g100d_post_keys(&events, G100D_KEY_CENTER, 0u));
    assert(g100d_post_keys(&events, 0, 0u));
    assert(g100d_dispatch(&events, app, 30));
    assert(!app->home);
    for (unsigned i = 0; i < 10; ++i) {
        assert(g100d_post_keys(&events, G100D_KEY_DIAL_R, 0u));
        assert(g100d_post_keys(&events, 0, 0u));
    }
    assert(g100d_dispatch(&events, app, 32));
    assert(app->lut_index == 11u);
    assert(g100d_post_keys(&events, G100D_KEY_CENTER, 0u));
    assert(g100d_post_keys(&events, G100D_KEY_CENTER | G100D_KEY_DIAL_R, 0u));
    assert(g100d_post_keys(&events, 0, 0u));
    assert(g100d_dispatch(&events, app, 48));
    assert(app->tab_index == PRISMANTA_TAB_FILMS && app->lut_index == 11u && app->menu_open);
    assert(g100d_post_touch(&events, tap));
    assert(g100d_post_touch(&events, up));
    assert(g100d_dispatch(&events, app, 64));
    assert(app->tab_index == PRISMANTA_TAB_FILMS);
    assert(!events.input.touch_down);
    for (unsigned i = 0; i < G100D_EVENT_COUNT + 2; ++i)
        (void)g100d_post_keys(&events, i % 2u ? G100D_KEY_DOWN : 0u, 0u);
    assert(g100d_dispatch(&events, app, 80));
    assert(!app->menu_open && !g100d_post_touch(&events,tap));
    g100d_events_enable(&events, false);
    assert(!g100d_post_keys(&events, G100D_KEY_FN4, 0u));
    assert(!g100d_dispatch(&events, app, 96));
    assert(!app->menu_open);
    puts("Queue: bursts, front dial, SET + dial, touch ordering, overflow and display loss verified");
}

static void test_tuning(prismanta_app_t *app) {
    static uint8_t table[PRISMANTA_NLUT_TBL_BYTES], copy[PRISMANTA_NLUT_TBL_BYTES];
    const uint8_t *source = prismanta_active_table(app);
    assert(source);
    app->lut_strength = 100u;
    assert(prismanta_output_table(app, table, sizeof(table)) == source);
    app->wb_warm = -6;
    app->wb_tint = 7;
    app->contrast = -12;
    app->lut_strength = 50u;
    assert(!prismanta_output_table(app, table, sizeof(table)-1u));
    assert(prismanta_output_table(app, table, sizeof(table)) == table);
    assert(memcmp(table,source,sizeof(table)) != 0);
    for (size_t i = 0; i < sizeof(table); ++i) assert(table[i] < 64u);
    app->grain_level = 3u;
    assert(prismanta_output_table(app, copy, sizeof(copy)) == copy);
    assert(!memcmp(table,copy,sizeof(table)));
    app->shadows = 3;
    app->highlights = -2;
    assert(prismanta_output_table(app, copy, sizeof(copy)) == copy);
    assert(memcmp(table, copy, sizeof(table)));
    app->shadows = app->highlights = 0;
    app->contrast = 0;
    assert(prismanta_output_table(app, copy, sizeof(copy)) == copy);
    assert(memcmp(table,copy,sizeof(table)) != 0);
    app->lut_strength = 0u;
    assert(!prismanta_output_table(app, table, sizeof(table)));
    puts("Tuning: original, strength, contrast, grain independence and bypass verified");
}

static void test_texture(void) {
    static pm_photo_work_t work;
    static uint8_t y[128*196];
    static int8_t uv[128*196];
    uint32_t q[14] = {[8]=190, [9]=126, [10]=196, [11]=196, [12]=0x20800000u, [13]=0x20900000u};
    g100d_planes_t p;
    assert(g100d_photo_planes(q, &p) && p.uv_len == 196u*126u);
    q[0] = 1;
    assert(g100d_photo_planes(q, &p) && p.uv_len == 196u*63u);
    q[13] = q[12]+1u;
    assert(!g100d_photo_planes(q, &p));
    assert(!g100d_photo_plane(0x45380000u,1024u));
    assert(!g100d_photo_plane(0x2ffffff0u,64u));
    assert(!g100d_photo_plane(0x70000000u,64u));
    assert(g100d_native_log(14,0) && g100d_native_log(8,14));
    assert(!g100d_native_log(4,14) && !g100d_native_log(9,3));
    for (unsigned sub=0; sub<=1u; ++sub) {
        memset(y, 20, sizeof(y));
        memset(uv, 0, sizeof(uv));
        for (int i=0; i<126; i++) memset(y+196*i,255,96);
        assert(!pm_photo_process(y,uv,190,126,196,196,sub,0,0,&work));
        assert(!pm_photo_process(y,uv,190,126,188,196,sub,1,2,&work));
        assert(pm_photo_process(y,uv,190,126,196,196,sub,3,0,&work));
        assert(y[96]>20 && y[189]==20 && uv[97]==0);
        assert(pm_photo_process(y,uv,190,126,196,196,sub,0,3,&work));
        assert(uv[97]>0 && uv[96]<0 && uv[189]==0);
        assert(uv[(126u>>sub)*196u+97u]==0 && y[190]==20 && uv[190]==0);
    }
}

static void test_jpeg(prismanta_app_t *app) {
    test_texture();
    memset(&events, 0, sizeof(events));
    static const unsigned fields[] = {3, 6, 8, 13, 18, 20, 22, 26};
    uint32_t fx[31], expected[31];
    app->menu_open = 0u;
    app->grain_level = PRISMANTA_GRAIN_HIGH;
    app->lut_strength = 0u;
    assert(!g100d_still_level(app));
    app->lut_strength = 100u;
    assert(g100d_still_level(app) == 3u);
    app->diffusion = 2u;
    app->halation = 3u;
    assert(g100d_still_level(app) == 59u);
    app->texture_unavailable = 1u;
    assert(g100d_still_level(app) == 3u);
    app->texture_unavailable = false;
    app->diffusion = app->halation = 0u;
    app->menu_open = 1u;
    assert(!g100d_still_level(app));
    app->home = false;
    app->grain_unavailable = 1u;
    app->tab_index = PRISMANTA_TAB_TUNE;
    app->row_index = 3u;
    prismanta_app_on_key(app, PRISMANTA_KEY_DOWN);
    assert(app->row_index == 4u && app->tune_first == 1u);
    prismanta_app_on_touch(app, 230, 500, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_touch(app, 230, 500, PRISMANTA_TOUCH_UP);
    assert(app->row_index == 4u && app->grain_level == 3u);
    app->menu_open = 0u;
    assert(!g100d_still_level(app));
    app->grain_unavailable = 0u;
    g100d_events_enable(&events, true);
    for (unsigned level = 0; level <= 4u; ++level) {
        app->grain_level = (uint8_t)level;
        assert(g100d_still_level(app) == (level <= 3u ? level : 0u));
        for (unsigned mask = 0; mask < 256u; ++mask) {
            for (unsigned i = 0; i < 31u; ++i) fx[i] = MARKER + i;
            for (unsigned i = 0; i < 8u; ++i) fx[fields[i]] = (mask >> i) & 1u;
            memcpy(expected, fx, sizeof(fx));
            const bool eligible = !mask && level && level <= 3u;
            if (eligible) {
                expected[22] = 1u;
                expected[23] = level;
                expected[24] = expected[25] = 0u;
            }
            assert(g100d_request_grain(fx, level, &events, false) == eligible);
            assert(!memcmp(fx, expected, sizeof(fx)));
        }
    }
    memset(fx, 0, sizeof(fx));
    memset(expected, 0, sizeof(expected));
    assert(!g100d_request_grain(NULL, 3u, &events, false));
    for (unsigned mask = 0u; mask < 16u; ++mask) {
        const bool busy = g100d_movie_busy((mask & 1u) ? 0x10000u : 0u,
                                           (uint8_t)(mask & 2u), (uint8_t)(mask & 4u),
                                           (uint8_t)(mask & 8u));
        assert(busy == (mask != 0u));
        if (busy) assert(!g100d_request_grain(fx, 3u, &events, busy));
    }
    atomic_store(&events.capture, 1u);
    assert(!g100d_request_grain(fx, 3u, &events, false));
    atomic_store(&events.capture, 0u);
    atomic_store(&events.overflow, 1u);
    assert(!g100d_request_grain(fx, 3u, &events, false));
    atomic_store(&events.overflow, 0u);
    atomic_store(&events.missed, G100D_MAX_MISSED_SCANS + 1u);
    assert(!g100d_request_grain(fx, 3u, &events, false));
    atomic_store(&events.missed, 0u);
    g100d_events_enable(&events, false);
    assert(!g100d_request_grain(fx, 3u, &events, false));
    assert(!memcmp(fx, expected, sizeof(fx)));
    puts("Still JPEG: grain levels, 1280 effect combinations and stock fallback verified");
}

static unsigned posts, glyphs;
static bool queue_font(void) {
    ++posts;
    return true;
}

static int draw_test_mask(const uint8_t *style, const uint16_t *text, uint8_t *out, int w, int h) {
    assert(style[0] == PRISMANTA_FONT_PX && style[1] == PRISMANTA_FONT_PX);
    assert(text[0] >= 0x3000u && !text[1] && w == 40 && h == 40);
    ++glyphs;
    out[41] = out[42] = out[43] = 15u;
    return 0;
}

static void test_fonts(void) {
    static g100d_font_t timeout, job;
    static uint8_t mask[40 * 40], before[PRISMANTA_READY_WIDTH * PRISMANTA_READY_HEIGHT * 4u];
    assert(prismanta_draw_ready(before, sizeof(before), 0));
    assert(prismanta_font_code(1u) == 'P');
    assert(!prismanta_font_replace(1u, mask, sizeof(mask), 40));
    mask[1599] = 15u;
    assert(!prismanta_font_replace(1u, mask, sizeof(mask), 40));
    assert(!prismanta_font_replace(1u, mask, sizeof(mask)-1u, 40));
    assert(!prismanta_font_replace(9999, mask, sizeof(mask), 40));
    assert(g100d_font_step(&timeout, UINT32_MAX-100u, queue_font));
    assert(g100d_font_step(&timeout, 398u, queue_font));
    assert(!g100d_font_step(&timeout, 399u, queue_font));
    g100d_font_service(&timeout, draw_test_mask);
    assert(posts == 1u && glyphs == 0u);
    assert(prismanta_draw_ready(full, sizeof(full), 0));
    assert(!memcmp(before, full, sizeof(before)));
    for (unsigned now = 0; g100d_font_step(&job, now, queue_font); now += 25u) {
        assert(now < 3000u);
        g100d_font_service(&job, draw_test_mask);
        g100d_font_service(&job, draw_test_mask);
    }
    assert(glyphs + 95u == job.index && glyphs > 100u && !prismanta_font_code(job.index));
    assert(prismanta_draw_ready(full, sizeof(full), 0));
    assert(memcmp(before, full, sizeof(before)));
    puts("Font: partial masks, fallback, async preload, duplicate and late replies verified");
}

static void test_update_marker(void) {
    static const char ok[] =
        "prism-update-v1\r\nversion=1.2.3\r\nsize=135152\r\ncrc32=0A1B2C3D\r\n";
    static const char bad_magic[] =
        "prism-update-v2\nsize=8\ncrc32=00000000\n";
    static const char bad_size[] =
        "prism-update-v1\nsize=abc\ncrc32=0\n";
    static const char missing_crc[] =
        "prism-update-v1\nsize=8\n";
    g100d_update_marker_t marker;
    assert(g100d_crc32((const uint8_t *)"123456789", 9u) == 0xCBF43926u);
    assert(g100d_update_marker_parse(ok, strlen(ok), &marker));
    assert(marker.present && marker.size == 135152u && marker.crc32 == 0x0A1B2C3Du);
    assert(!strcmp(marker.version, "1.2.3"));
    assert(!g100d_update_marker_parse(bad_magic, strlen(bad_magic), &marker));
    assert(!g100d_update_marker_parse(bad_size, strlen(bad_size), &marker));
    assert(!g100d_update_marker_parse(missing_crc, strlen(missing_crc), &marker));
    assert(!g100d_update_marker_parse(ok, 0u, &marker));
    puts("Update marker: CRC-32, version/size parsing and rejection verified");
}

int main(int argc, char **argv) {
    assert(argc == 2);
    FILE *file = fopen(argv[1], "rb");
    assert(file);
    pack_size = fread(pack, 1, sizeof(pack), file);
    assert(pack_size >= PRISMANTA_NLUT_HEADER_LEN);
    fclose(file);
    prismanta_app_t app;
    prismanta_app_init(&app,g100d_target_hal());
    assert(!prismanta_app_attach_lut_pack(&app, pack, pack_size));
    test_lcd(&app);
    test_triggers(&app);
    test_keys(&app);
    test_events(&app);
    test_tuning(&app);
    test_jpeg(&app);
    test_display_hold();
    test_fonts();
    test_update_marker();
    return 0;
}
