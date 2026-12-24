#include "g100d_events.h"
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
static uint8_t pack[PRISMANTA_NLUT_HEADER_LEN + PRISMANTA_NLUT_REC_SIZE * 21u];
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

static void test_lcd(prismanta_app_t *app) {
    for (uint32_t i = 0; i < G100D_LCD_WORDS; ++i) {
        front[i] = MARKER;
        back[i] = i;
    }
    g100d_lcd_t lcd = {.front=front, .back=back, .words=G100D_LCD_WORDS-1u};
    assert(!g100d_lcd_present(&lcd, app, band, sizeof(band)));
    ++lcd.words;
    assert(!g100d_lcd_present(&lcd, app, band, sizeof(band)-1u));
    lcd.back = front+1;
    assert(!g100d_lcd_present(&lcd, app, band, sizeof(band)));
    lcd.back = back;
    lcd.current = swap_midframe;
    assert(!g100d_lcd_present(&lcd, app, band, sizeof(band)));
    assert(front[0] != MARKER && front[2u * G100D_BAND_ROWS * G100D_LCD_STRIDE] == MARKER);
    assert(!prismanta_app_draw_osd_rows(app, band, sizeof(band), HEIGHT-1u, 2u));
    assert(!prismanta_app_draw_osd_rows(app, band, sizeof(band), 0u, 13u));
    for (uint8_t tab = 0; tab < PRISMANTA_TAB_COUNT; ++tab) {
        app->tab_index = tab;
        app->lang_id = tab & 1u;
        app->guide_mode = tab;
        app->guide_safe = 1u;
        verify_frame(app);
    }
    app->peek_mode = 1u;
    verify_frame(app);
    prismanta_app_close_menu(app);
    verify_frame(app);
    puts("LCD: all five pages, peek and HUD match RGBA, row padding, swap abort and restore verified");
}

static void test_keys(prismanta_app_t *app) {
    g100d_input_t in = {0};
    app->tab_index = PRISMANTA_TAB_FILMS;
    app->trigger_mode = G100D_TRIGGER_MENU_HOLD;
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
    assert(g100d_input_keys(&in, app, G100D_KEY_CENTER, 1020));
    assert(!g100d_input_keys(&in, app, 0, 1200));
    assert(active && active == app->lut_index);
    assert(!g100d_input_keys(&in, app, G100D_KEY_CENTER, 1300));
    assert(g100d_input_keys(&in, app, 0, 1350));
    assert(!app->lut_index);
    assert(g100d_input_keys(&in, app, G100D_KEY_UP, 1400));
    assert(g100d_input_keys(&in, app, G100D_KEY_DIAL_R, 1510));
    assert(app->tab_index == PRISMANTA_TAB_LUTS);
    assert(g100d_input_keys(&in, app, G100D_KEY_DOWN, 1610));
    assert(g100d_input_keys(&in, app, G100D_KEY_DIAL_R, 1680));
    assert(app->lut_index == 2u);
    assert(!g100d_input_touch(&in, app, 640, 0, 1));
    assert(!g100d_input_touch(&in, app, 0, 480, 1));
    assert(g100d_input_touch(&in, app, 70, 330, 3));
    assert(app->tab_index == PRISMANTA_TAB_FILMS);
    assert(g100d_input_touch(&in, app, 0, 0, 0));
    assert(!in.touch_down);
    app->half_shutter_exit = 0;
    assert(!g100d_input_keys(&in, app, G100D_KEY_S1, 1710));
    assert(app->menu_open);
    assert(!g100d_input_keys(&in, app, 0, 1740));
    app->half_shutter_exit = 1;
    assert(g100d_input_keys(&in, app, G100D_KEY_S1, 1800));
    assert(!app->menu_open);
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
    assert(!prismanta_app_attach_lut_pack(app, pack, sizeof(pack)));
    prismanta_app_close_menu(app);
    assert(!g100d_post_touch(&events, tap));
    assert(!g100d_post_keys(&events, G100D_KEY_FN4));
    assert(!g100d_dispatch(&events, app, 0));
    g100d_events_enable(&events, true);
    assert(!g100d_post_keys(&events, G100D_KEY_FN4));
    assert(!g100d_post_keys(&events, 0));
    assert(!app->menu_open);
    assert(g100d_dispatch(&events, app, 16));
    assert(app->menu_open);
    for (unsigned i = 0; i < 10; ++i) {
        assert(g100d_post_keys(&events, G100D_KEY_DIAL_R));
        assert(g100d_post_keys(&events, 0));
    }
    assert(g100d_dispatch(&events, app, 32));
    assert(app->lut_index == 11u);
    assert(g100d_post_keys(&events, G100D_KEY_CENTER));
    assert(g100d_post_keys(&events, G100D_KEY_CENTER | G100D_KEY_DIAL_R));
    assert(g100d_post_keys(&events, 0));
    assert(g100d_dispatch(&events, app, 48));
    assert(app->tab_index == PRISMANTA_TAB_LUTS && app->lut_index == 11u);
    assert(g100d_post_touch(&events, tap));
    assert(g100d_post_touch(&events, up));
    assert(g100d_dispatch(&events, app, 64));
    assert(app->tab_index == PRISMANTA_TAB_FILMS);
    assert(!events.input.touch_down);
    for (unsigned i = 0; i < G100D_EVENT_COUNT + 2; ++i)
        (void)g100d_post_keys(&events, i % 2u ? G100D_KEY_DOWN : 0u);
    assert(g100d_dispatch(&events, app, 80));
    assert(!app->menu_open && !g100d_post_touch(&events,tap));
    g100d_events_enable(&events, false);
    assert(!g100d_post_keys(&events, G100D_KEY_FN4));
    assert(!g100d_dispatch(&events, app, 96));
    assert(!app->menu_open);
    puts("Queue: bursts, SET + dial, touch ordering, overflow and display loss verified");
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
    app->contrast = 0;
    assert(prismanta_output_table(app, copy, sizeof(copy)) == copy);
    assert(memcmp(table,copy,sizeof(table)) != 0);
    app->lut_strength = 0u;
    assert(!prismanta_output_table(app, table, sizeof(table)));
    puts("Tuning: original, strength, contrast, grain independence and bypass verified");
}

int main(int argc, char **argv) {
    assert(argc == 2);
    FILE *file = fopen(argv[1], "rb");
    assert(file && fread(pack, 1, sizeof(pack), file)==sizeof(pack));
    fclose(file);
    prismanta_app_t app;
    prismanta_app_init(&app,g100d_target_hal());
    assert(!prismanta_app_attach_lut_pack(&app, pack, sizeof(pack)));
    test_lcd(&app);
    test_keys(&app);
    test_events(&app);
    test_tuning(&app);
    test_display_hold();
    return 0;
}
