#include "g100d_events.h"
#include "g100d_font.h"
#include "g100d_jpeg.h"
#include "g100d_lut_swap.h"
#include "prismanta_photo.h"
#include "prismanta_library.h"
#include "film_fixture.h"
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
            prismanta_app_on_key(app, PRISMANTA_KEY_UP);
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

static void begin_scan(g100d_events_t *q, prismanta_app_t *app, uint8_t mode, uint32_t now) {
    *q = (g100d_events_t){0};
    prismanta_app_close_menu(app);
    app->trigger_mode = mode;
    g100d_events_enable(q, true);
    assert(!g100d_dispatch(q, app, now, true));
}

/* Physical state, press, repeat, release, second key bank and front dial. */
static void scan(g100d_events_t *q, uint32_t held, uint32_t down, uint32_t repeat,
                 uint32_t up, const uint8_t fn[4], bool lock_hold, uint32_t mask, uint32_t tap) {
    uint32_t p[] = {held, down, repeat, up, 0x100u, 0x100u};
    const uint32_t want[] = {held & ~mask, (down & ~mask) | tap,
                             repeat & ~mask, (up & ~mask) | tap, 0x100u, 0x100u};
    g100d_scan_keys(q, p, true, fn, lock_hold);
    assert(!memcmp(p, want, sizeof(p)));
}

static void test_triggers(prismanta_app_t *app) {
    static const uint32_t keys[] = {0x80000u, 0x80u, 0x4000u, 0x400000u, 0x10u, 0x40u};
    static const char *const names[] = {
        "fn4_click", "fn1_hold", "menu_hold", "disp_hold", "fn1_click", "fn2_click",
        "fn3_click", "menu_click", "disp_click", "fn2_hold", "fn3_hold", "fn4_hold"
    };
    g100d_boot_cfg_t cfg;
    char buf[40];
    const char invalid[] = "trigger=fn1\ntrigger_key=fn2_hold\ntrigger=3\ntrigger=S1";
    assert(!g100d_parse_cfg(invalid, sizeof(invalid)-1u, &cfg));
    assert(g100d_viewfinder(1, 0x1001, false));
    assert(!g100d_viewfinder(1, 0x1001, true));
    assert(!g100d_viewfinder(1, 0x3001, false));
    assert(!g100d_viewfinder(110, 0x10db, false));
    assert(!g100d_viewfinder(171, 0x4056, false));
    assert(!g100d_viewfinder(2, 0x1001, false));
    assert(g100d_translate_keys(G100D_REC_FN2) == PRISMANTA_KEY_BACK);

    g100d_events_t q;
    for (unsigned i = 0; i < PRISMANTA_TRIGGER_KEYS; ++i) {
        const uint32_t k = keys[i];
        const uint8_t click = prismanta_trigger_pairs[i][0], hold = prismanta_trigger_pairs[i][1];
        uint8_t fn[4] = {0, 0x35, 0x33, 0};
        for (unsigned h = 0; h < 2; ++h) {
            const uint8_t mode = prismanta_trigger_pairs[i][h];
            snprintf(buf, sizeof(buf), "trigger=%s", names[mode]);
            assert(g100d_parse_cfg(buf, strlen(buf), &cfg) == 1 && cfg.trigger_mode == mode);
            begin_scan(&q, app, mode, 0);
            scan(&q, k | G100D_KEY_UP, k | G100D_KEY_UP, 0, 0, fn, false, 0, 0);
            scan(&q, 0, 0, 0, k | G100D_KEY_UP, fn, false, 0, 0);
            assert(!g100d_dispatch(&q, app, 600, true));
            uint32_t p[] = {k, k, k, 0, 0, 1};
            g100d_scan_keys(&q, p, false, fn, false);
            assert(p[0] == k && p[1] == k && p[2] == k && p[5] == 1);
            assert(!g100d_dispatch(&q, app, 1200, false) && !app->menu_open);
        }

        /* A click replaces a native toggle immediately, even if held. */
        begin_scan(&q, app, click, 0);
        scan(&q, k, k, 0, 0, fn, false, k, 0);
        assert(g100d_dispatch(&q, app, 1, true) && app->menu_open);
        scan(&q, k, 0, k, 0, fn, false, k, 0);
        assert(!g100d_dispatch(&q, app, 850, true));
        scan(&q, 0, 0, 0, k, fn, false, k, 0);
        scan(&q, k, k, 0, 0, fn, false, k, 0);
        scan(&q, 0, 0, 0, k, fn, false, k, 0);
        assert(!g100d_dispatch(&q, app, 855, true) && !q.input.pending_set && app->menu_open);
        assert(g100d_dispatch(&q, app, 900, false) && !app->menu_open);

        /* One native tap in the release packet. No repeat or later replay. */
        begin_scan(&q, app, hold, 0);
        scan(&q, k, k, 0, 0, fn, false, k, 0);
        scan(&q, k, 0, k, 0, fn, false, k, 0);
        assert(!g100d_dispatch(&q, app, 549, true));
        scan(&q, 0, 0, 0, k, fn, false, k, k);
        const uint32_t next[] = {G100D_KEY_S1, G100D_KEY_S1, G100D_KEY_S1,
                                 keys[(i + 1u) % PRISMANTA_TRIGGER_KEYS], G100D_KEY_UP};
        for (unsigned j = 0; j < sizeof(next)/sizeof(*next); ++j) {
            scan(&q, next[j], next[j], 0, 0, fn, false, 0, 0);
            scan(&q, 0, 0, 0, next[j], fn, false, 0, 0);
        }
        assert(!g100d_dispatch(&q, app, 700, true) && !app->menu_open);

        begin_scan(&q, app, hold, UINT32_MAX - 199u);
        scan(&q, k, k, 0, 0, fn, false, k, 0);
        assert(!g100d_dispatch(&q, app, 349, true));
        assert(g100d_dispatch(&q, app, 350, true) && app->menu_open);
        scan(&q, 0, 0, 0, k, fn, false, k, 0);
        assert(!g100d_dispatch(&q, app, 400, true) && !q.input.pending_set);

        begin_scan(&q, app, hold, 0);
        scan(&q, k, k, 0, 0, fn, false, k, 0);
        scan(&q, k | G100D_KEY_UP, G100D_KEY_UP, k, 0, fn, false, k, 0);
        scan(&q, 0, 0, 0, k | G100D_KEY_UP, fn, false, k, 0);
        assert(!g100d_dispatch(&q, app, 600, true) && !app->menu_open);

        /* A stale UI or a scene change must never consume the next key. */
        begin_scan(&q, app, hold, 0);
        scan(&q, k, k, 0, 0, fn, false, k, 0);
        assert(!g100d_dispatch(&q, app, 550, false));
        scan(&q, 0, 0, 0, k, fn, false, 0, 0);
        assert(!g100d_dispatch(&q, app, 575, true) && !app->menu_open);
        scan(&q, k, k, 0, 0, fn, false, k, 0);
        atomic_store(&q.missed, G100D_MAX_MISSED_SCANS);
        scan(&q, G100D_KEY_S1, G100D_KEY_S1, 0, k, fn, false, 0, 0);
        assert(g100d_dispatch(&q, app, 1200, true) && !app->menu_open);

        if (i >= 4u) continue;
        fn[i] = 0x1fu;
        begin_scan(&q, app, click, 0);
        scan(&q, k, k, 0, 0, fn, false, 0, 0);
        assert(!g100d_dispatch(&q, app, 550, true));
        scan(&q, k, 0, k, 0, fn, false, 0, 0);
        scan(&q, 0, 0, 0, k, fn, false, 0, 0);
        assert(!g100d_dispatch(&q, app, 600, true));
        scan(&q, k, k, 0, 0, fn, false, 0, 0);
        scan(&q, k | G100D_KEY_S1, G100D_KEY_S1, 0, 0, fn, false, 0, 0);
        scan(&q, 0, 0, 0, k | G100D_KEY_S1, fn, false, 0, 0);
        assert(!g100d_dispatch(&q, app, 625, true));
        scan(&q, k, k, 0, 0, fn, false, 0, 0);
        assert(!g100d_dispatch(&q, app, 650, true));
        scan(&q, 0, 0, 0, k, fn, false, 0, 0);
        scan(&q, k, k, 0, 0, fn, false, k, 0);
        scan(&q, 0, 0, 0, k, fn, false, k, 0);
        assert(g100d_dispatch(&q, app, 675, true) && app->menu_open);
        begin_scan(&q, app, click, 0);
        scan(&q, k, k, 0, 0, fn, true, k, 0);
        assert(g100d_dispatch(&q, app, 1, true) && app->menu_open);
    }
    prismanta_app_close_menu(app);
    puts("Triggers: REC masks, AF/AE sharing, toggles, 550 ms, chords, scene changes and clean release verified");
}

static void test_keys(prismanta_app_t *app) {
    g100d_input_t in = {0};
    app->tab_index = PRISMANTA_TAB_FILMS;
    app->home = false;
    prismanta_app_on_key(app, PRISMANTA_KEY_FN1);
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
    puts("Input: short/long SET, shared dial, touch and shutter verified");
}

static void test_settings_dials(void) {
    static prismanta_library_t lib;
    prismanta_app_t app;
    g100d_input_t in = {0};
    prismanta_app_init(&app, NULL);
    app.library = &lib;
    lib.video.frequency = 600u;
    prismanta_app_on_key(&app, PRISMANTA_KEY_FRONT_PREV);
    prismanta_app_on_key(&app, PRISMANTA_KEY_SET);
    assert(!app.home && app.tab_index == PRISMANTA_TAB_PREFS);

    /* The rear dial follows the row chosen by touch or arrows. */
    assert(g100d_input_touch(&in, &app, 420, 345, 1));
    assert(g100d_input_touch(&in, &app, 420, 345, 0));
    assert(app.row_index == 3u && app.focus == PM_FOCUS_ITEM);
    prismanta_app_on_key(&app, PRISMANTA_KEY_DOWN);
    assert(g100d_input_keys(&in, &app, G100D_KEY_DIAL_R, 120));
    assert(!app.half_shutter_exit && app.focus == PM_FOCUS_VALUE);
    assert(g100d_input_dial(&in, &app, G100D_FRONT_DIAL_NEXT));
    assert(app.row_index == 5u && app.focus == PM_FOCUS_VALUE);
    prismanta_app_on_key(&app, PRISMANTA_KEY_UP);
    prismanta_app_on_key(&app, PRISMANTA_KEY_UP);
    assert(g100d_input_keys(&in, &app, G100D_KEY_DIAL_L, 160));
    assert(app.row_index == 1u && !app.half_shutter_exit);
    prismanta_app_on_key(&app, PRISMANTA_KEY_BACK);
    assert(app.home && app.half_shutter_exit);

    /* Sync scan adds a fifth item. SET + either dial must not commit. */
    prismanta_app_on_key(&app, PRISMANTA_KEY_SET);
    prismanta_app_on_touch(&app, 650, 30, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_key(&app, PRISMANTA_KEY_DOWN);
    prismanta_app_on_key(&app, PRISMANTA_KEY_REAR_PREV);
    assert(app.row_index == 15u && !lib.editing.flags);
    prismanta_app_on_key(&app, PRISMANTA_KEY_REAR_NEXT);
    assert(app.row_index == 12u);
    prismanta_app_on_key(&app, PRISMANTA_KEY_REAR_PREV);
    prismanta_app_on_key(&app, PRISMANTA_KEY_DOWN);
    prismanta_app_on_key(&app, PRISMANTA_KEY_RIGHT);
    prismanta_app_on_key(&app, PRISMANTA_KEY_UP);
    prismanta_app_on_key(&app, PRISMANTA_KEY_REAR_NEXT);
    assert(app.row_index == 16u && lib.editing.flags == PM_VIDEO_SCAN);
    prismanta_app_on_key(&app, PRISMANTA_KEY_DOWN);
    assert(!g100d_input_keys(&in, &app, G100D_KEY_CENTER, 200));
    assert(g100d_input_keys(&in, &app, G100D_KEY_CENTER | G100D_KEY_DIAL_R, 210));
    assert(!g100d_input_keys(&in, &app, 0, 220));
    assert(app.menu_open && app.row_index == 16u && lib.editing.frequency == 601u);
    assert(!g100d_input_keys(&in, &app, G100D_KEY_CENTER, 230));
    assert(g100d_input_dial(&in, &app, G100D_FRONT_DIAL_PREV));
    assert(!g100d_input_keys(&in, &app, 0, 240));
    assert(app.menu_open && lib.editing.frequency == 600u);
    prismanta_app_on_key(&app, PRISMANTA_KEY_LEFT);
    assert(lib.editing.frequency == 500u);
    prismanta_app_on_key(&app, PRISMANTA_KEY_BACK);
    assert(!lib.editing.flags && lib.editing.frequency == 600u);
    puts("Settings: dial shortcuts, touch, scan frequency and cancel verified");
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

static bool post_scan(g100d_events_t *q, uint32_t held, uint32_t dial) {
    const uint8_t fn[4] = {0};
    uint32_t p[] = {held, held & ~q->physical, 0, q->physical & ~held, 0, dial};
    g100d_scan_keys(q, p, true, fn, false);
    if (!atomic_load(&q->capture)) return false;
    assert(!(p[0] | p[1] | p[2] | p[3] | p[5]));
    return true;
}

static void test_events(prismanta_app_t *app) {
    const uint16_t tap[5] = {70u, 330u, 0u, 0u, 1u};
    const uint16_t up[5] = {70u, 330u, 0u, 0u, 2u};
    prismanta_app_init(app, g100d_target_hal());
    assert(!prismanta_app_attach_lut_pack(app, pack, sizeof(pack)));
    prismanta_app_close_menu(app);
    assert(!g100d_post_touch(&events, tap));
    assert(!post_scan(&events, G100D_KEY_FN4, 0u));
    assert(!g100d_dispatch(&events, app, 0, true));
    g100d_events_enable(&events, true);
    assert(!post_scan(&events, G100D_KEY_FN4, 0u));
    assert(!g100d_dispatch(&events, app, 0, true));
    assert(!post_scan(&events, 0, 0u));
    assert(!app->menu_open);
    const uint8_t fn[4] = {0};
    scan(&events, G100D_KEY_FN4, G100D_KEY_FN4, 0, 0, fn, false, G100D_KEY_FN4, 0);
    scan(&events, 0, 0, 0, G100D_KEY_FN4, fn, false, G100D_KEY_FN4, 0);
    assert(g100d_dispatch(&events, app, 20, true));
    assert(app->menu_open);
    uint8_t tab_before = app->tab_index;
    assert(post_scan(&events, 0, G100D_FRONT_DIAL_NEXT));
    assert(post_scan(&events, 0, 0u));
    assert(g100d_dispatch(&events, app, 24, true));
    assert(app->tab_index == (uint8_t)((tab_before + 1u) % PRISMANTA_TAB_COUNT));
    assert(post_scan(&events, 0, G100D_FRONT_DIAL_PREV));
    assert(post_scan(&events, 0, 0u));
    assert(g100d_dispatch(&events, app, 28, true));
    assert(app->tab_index == tab_before && app->home);
    assert(post_scan(&events, G100D_KEY_CENTER, 0u));
    assert(post_scan(&events, 0, 0u));
    assert(g100d_dispatch(&events, app, 30, true));
    assert(!app->home);
    for (unsigned i = 0; i < 10; ++i) {
        assert(post_scan(&events, G100D_KEY_DIAL_R, 0u));
        assert(post_scan(&events, 0, 0u));
    }
    assert(g100d_dispatch(&events, app, 32, true));
    assert(app->lut_index == 11u);
    assert(post_scan(&events, G100D_KEY_CENTER, 0u));
    assert(post_scan(&events, G100D_KEY_CENTER | G100D_KEY_DIAL_R, 0u));
    assert(post_scan(&events, 0, 0u));
    assert(g100d_dispatch(&events, app, 48, true));
    assert(app->tab_index == PRISMANTA_TAB_FILMS && app->lut_index == 12u && app->menu_open);
    assert(g100d_post_touch(&events, tap));
    assert(g100d_post_touch(&events, up));
    assert(g100d_dispatch(&events, app, 64, true));
    assert(app->tab_index == PRISMANTA_TAB_FILMS);
    assert(!events.input.touch_down);
    for (unsigned i = 0; i < G100D_EVENT_COUNT + 2; ++i)
        (void)post_scan(&events, i % 2u ? G100D_KEY_DOWN : 0u, 0u);
    assert(g100d_dispatch(&events, app, 80, true));
    assert(!app->menu_open && !g100d_post_touch(&events,tap));
    g100d_events_enable(&events, false);
    assert(!post_scan(&events, G100D_KEY_FN4, 0u));
    assert(!g100d_dispatch(&events, app, 96, true));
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
    static uint8_t work[65536];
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
    assert(!g100d_photo_plane(0xb8000000u,64u));
    assert(g100d_pool_plane(0xb8000000u,64u) == 0xc8000000u);
    assert(g100d_native_log(14,0) && g100d_native_log(8,14));
    assert(!g100d_native_log(4,14) && !g100d_native_log(9,3));
    for (unsigned sub=0; sub<=1u; ++sub) {
        memset(y, 20, sizeof(y));
        memset(uv, 0, sizeof(uv));
        for (int i=0; i<126; i++) memset(y+196*i,255,96);
        assert(!pm_photo_process(y,uv,190,126,196,196,sub,0,0,work,sizeof(work)));
        assert(!pm_photo_process(y,uv,190,126,188,196,sub,1,2,work,sizeof(work)));
        assert(pm_photo_process(y,uv,190,126,196,196,sub,3,0,work,sizeof(work)));
        assert(y[96]>20 && y[189]==20 && uv[97]==0);
        assert(pm_photo_process(y,uv,190,126,196,196,sub,0,3,work,sizeof(work)));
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
    prismanta_app_on_key(app, PRISMANTA_KEY_UP);
    prismanta_app_on_key(app, PRISMANTA_KEY_RIGHT);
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

static void test_boot_safety(void) {
    g100d_boot_cfg_t cfg;
    /* Corrupted / empty BOOT.CFG falls back to safe defaults with enabled=1. */
    assert(g100d_parse_cfg(NULL, 0u, &cfg) == 0);
    assert(cfg.enabled == 1u && cfg.lang_id == 0u &&
           cfg.trigger_mode == PRISMANTA_TRIGGER_FN4_CLICK &&
           cfg.auto_apply == 1u && cfg.half_shutter_exit == 1u);
    static const char garbage[] = "\x01\xFFnot-a-cfg\n===\nenabled=maybe\nlang=jp\n";
    assert(g100d_parse_cfg(garbage, sizeof(garbage) - 1u, &cfg) == 0);
    assert(cfg.enabled == 1u && cfg.lang_id == 0u);

    /* Explicit temporary disable via BOOT.CFG. */
    static const char off_cfg[] = "enabled=0\nlang=en\n";
    assert(g100d_parse_cfg(off_cfg, strlen(off_cfg), &cfg) == 2);
    assert(cfg.enabled == 0u && cfg.lang_id == 1u);

    /* Safe-start key always wins over config and previous boot state. */
    assert(g100d_boot_decide("starting\n", 9u, true, true, false) == G100D_BOOT_ACTION_SAFE_BYPASS);
    assert(g100d_boot_decide("failed\n", 7u, false, true, false) == G100D_BOOT_ACTION_SAFE_BYPASS);

    /* Temporary disable overrides boot history when safe key is not held. */
    assert(g100d_boot_decide("ok 0.2.0\n", 9u, false, false, false) == G100D_BOOT_ACTION_DISABLED);
    assert(g100d_boot_decide("starting\n", 9u, false, false, false) == G100D_BOOT_ACTION_DISABLED);

    /* Normal cold boot states. */
    assert(g100d_boot_decide(NULL, 0u, true, false, false) == G100D_BOOT_ACTION_RUN_PRIMARY);
    assert(g100d_boot_decide("ok 0.2.0\n", 9u, true, false, false) == G100D_BOOT_ACTION_RUN_PRIMARY);
    assert(g100d_boot_decide("ok_bak 0.1.9\n", 13u, true, false, false) == G100D_BOOT_ACTION_RUN_PRIMARY);
    assert(g100d_boot_decide("safe\n", 5u, true, false, false) == G100D_BOOT_ACTION_RUN_PRIMARY);
    assert(g100d_boot_decide("disabled\n", 9u, true, false, false) == G100D_BOOT_ACTION_RUN_PRIMARY);
    assert(g100d_boot_decide("updated\n", 8u, true, false, false) == G100D_BOOT_ACTION_RUN_PRIMARY);

    /* Previous FW.BIN crash -> fallback to FW.BAK (cold), or continue primary (hot reload). */
    assert(g100d_boot_decide("starting\n", 9u, true, false, false) == G100D_BOOT_ACTION_FALLBACK_BAK);
    assert(g100d_boot_decide("starting\n", 9u, true, false, true) == G100D_BOOT_ACTION_RUN_PRIMARY);

    /* FW.BAK hot reload runs as fallback; cold boot seeing starting_bak halts permanently. */
    assert(g100d_boot_decide("starting_bak\n", 13u, true, false, true) == G100D_BOOT_ACTION_RUN_FALLBACK);
    assert(g100d_boot_decide("starting_bak\n", 13u, true, false, false) == G100D_BOOT_ACTION_HALT_FAILED);

    /* Sticky failed / verify_fail states never oscillate across reboots. */
    assert(g100d_boot_decide("failed\n", 7u, true, false, false) == G100D_BOOT_ACTION_HALT_FAILED);
    assert(g100d_boot_decide("verify_fail\n", 12u, true, false, false) == G100D_BOOT_ACTION_HALT_FAILED);

    /* Image verification: G100 magic + optional PMFT CRC-32 integrity footer. */
    uint8_t img[32] = { 'G', '1', '0', '0', 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12 };
    assert(!g100d_verify_image(NULL, 16u));
    assert(!g100d_verify_image(img, 7u));
    assert(g100d_verify_image(img, 16u)); /* Legacy build without PMFT footer */
    const uint32_t crc = g100d_crc32(img, 16u);
    img[16] = 'P'; img[17] = 'M'; img[18] = 'F'; img[19] = 'T';
    img[20] = 16u; img[21] = 0u;  img[22] = 0u;  img[23] = 0u;
    img[24] = (uint8_t)crc; img[25] = (uint8_t)(crc >> 8u);
    img[26] = (uint8_t)(crc >> 16u); img[27] = (uint8_t)(crc >> 24u);
    assert(g100d_verify_image(img, 32u));
    img[7] ^= 0x01u; /* Single-bit body corruption must be rejected */
    assert(!g100d_verify_image(img, 32u));
    img[7] ^= 0x01u;
    img[20] = 15u; /* Length mismatch must be rejected */
    assert(!g100d_verify_image(img, 32u));

    /* Auto-cleanup guard: match only MC3231 0x0151 persistent loader UPD. */
    uint8_t upd[G100D_UPD_HEADER_LEN] = {
        'U', 'P', 'D', 0,  0, 2, 0, 0,  0, 2, 0, 0,
        'M', 'C', '3', '2', '3', '1', 0, 0,  0, 0, 0, 0,
        0, 0, 0, 0,  0x51, 0x01, 0x51, 0x01
    };
    assert(!g100d_is_loader_upd_header(NULL, sizeof(upd)));
    assert(!g100d_is_loader_upd_header(upd, sizeof(upd) - 1u));
    assert(g100d_is_loader_upd_header(upd, sizeof(upd)));
    upd[28] = 0x52u; upd[30] = 0x52u; /* Restore package 0x0152 must NOT be removed */
    assert(!g100d_is_loader_upd_header(upd, sizeof(upd)));
    upd[28] = 0x60u; upd[30] = 0x60u; /* Future stock 0x0160 must NOT be removed */
    assert(!g100d_is_loader_upd_header(upd, sizeof(upd)));
    upd[28] = 0x51u; upd[30] = 0x51u; upd[12] = 'X'; /* Wrong model */
    assert(!g100d_is_loader_upd_header(upd, sizeof(upd)));
    puts("Boot safety: defaults, temporary disable, FW.BAK rollback, PMFT CRC-32, UPD cleanup guard and sticky failure guard verified");
}

static uint8_t body_slot, body_base;
static unsigned style_writes;

static void read_style(uint8_t *slot, uint8_t *base) {
    *slot = body_slot;
    *base = body_base;
}

static void write_style(uint8_t slot, uint8_t base) {
    ++style_writes;
    body_slot = slot;
    body_base = base;
}

static void test_log_switch(void) {
    static uint8_t adjusted[PRISMANTA_NLUT_TBL_BYTES];
    prismanta_hal_t hal = *g100d_target_hal();
    hal.photo_style_get = read_style;
    hal.photo_style_set = write_style;
    prismanta_app_t app;
    prismanta_app_init(&app, &hal);
    assert(!prismanta_app_attach_lut_pack(&app, pack, sizeof(pack)));
    uint8_t *log_rec = pack + PRISMANTA_NLUT_HEADER_LEN;
    uint8_t *std_rec = log_rec + PRISMANTA_NLUT_REC_SIZE;
    uint8_t saved[8];
    memcpy(saved, log_rec + 20, 4);
    memcpy(saved + 4, std_rec + 20, 4);
    log_rec[20] = 0x8bu;
    log_rec[21] = std_rec[21] = 'P';
    log_rec[22] = std_rec[22] = 'S';
    log_rec[23] = PRISMANTA_STYLE_VLOG;
    std_rec[23] = PRISMANTA_STYLE_STD;
    app.lut_strength = 100u;
    app.lut_index = 1u;
    body_slot = 7u;
    body_base = 2u;
    style_writes = 0u;
    prismanta_app_update_photo_style(&app);
    assert(body_slot == 14u && body_base == 14u && style_writes == 1u);
    app.native_log = g100d_native_log(body_slot, body_base);
    assert(prismanta_output_table(&app, adjusted, sizeof(adjusted)) == prismanta_active_table(&app));
    prismanta_app_update_photo_style(&app);
    assert(style_writes == 1u);

    /* A rejected switch or manual adjustment must not cause a write loop.
     * The non-Log input still uses the existing approximation. */
    body_slot = body_base = 0u;
    app.native_log = g100d_native_log(body_slot, body_base);
    prismanta_app_update_photo_style(&app);
    assert(style_writes == 1u);
    assert(prismanta_output_table(&app, adjusted, sizeof(adjusted)) == adjusted);
    app.lut_index = 0u;
    prismanta_app_update_photo_style(&app);
    assert(body_slot == 7u && body_base == 2u);

    app.lut_index = 1u;
    prismanta_app_update_photo_style(&app);
    assert(body_slot == 14u && body_base == 14u);
    app.lut_index = 2u;
    prismanta_app_update_photo_style(&app);
    assert(body_slot == 0u && body_base == 0u);
    app.lut_strength = 0u;
    prismanta_app_update_photo_style(&app);
    assert(body_slot == 7u && body_base == 2u);

    /* An original custom Log preset survives both direct use and a detour
     * through another LUT that temporarily changes the camera style. */
    body_slot = 8u;
    body_base = 14u;
    style_writes = 0u;
    app.lut_strength = 100u;
    app.lut_index = 1u;
    prismanta_app_update_photo_style(&app);
    assert(style_writes == 0u && body_slot == 8u);
    app.lut_index = 2u;
    prismanta_app_update_photo_style(&app);
    app.lut_index = 1u;
    prismanta_app_update_photo_style(&app);
    assert(style_writes == 2u && body_slot == 8u && body_base == 14u);
    prismanta_app_init(&app, &hal);
    assert(style_writes == 2u);
    memcpy(log_rec + 20, saved, 4);
    memcpy(std_rec + 20, saved + 4, 4);
}

static void test_lut_swap_cache(void) {
    /* The engine caught up before VSync (also the timeout path). A new
     * staging pass must not skip the selected LUT on a stale cache hit. */
    atomic_uint state = G100D_SWAP_ARMED;
    uint32_t staged_id = 42u;
    g100d_cancel_lut_swap(&state, &staged_id);
    assert(atomic_load(&state) == G100D_SWAP_IDLE && staged_id == 0u);

    /* VSync won the race and already published the matching buffer. */
    staged_id = 42u;
    g100d_cancel_lut_swap(&state, &staged_id);
    assert(atomic_load(&state) == G100D_SWAP_IDLE && staged_id == 42u);
    puts("LUT: cancelled swaps invalidate the cache, completed swaps retain it");
}

int main(int argc, char **argv) {
    assert(argc == 2);
    assert(load_test_films(argv[1]));
    test_log_switch();
    test_lut_swap_cache();
    prismanta_app_t app;
    prismanta_app_init(&app,g100d_target_hal());
    assert(!prismanta_app_attach_lut_pack(&app, pack, sizeof(pack)));
    test_lcd(&app);
    test_triggers(&app);
    test_keys(&app);
    test_settings_dials();
    test_events(&app);
    test_tuning(&app);
    test_jpeg(&app);
    test_display_hold();
    test_fonts();
    test_update_marker();
    test_boot_safety();
    return 0;
}
