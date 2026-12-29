#include "film_fixture.h"
#include <string.h>

static uint8_t frame[PRISMANTA_SIM_WIDTH * PRISMANTA_SIM_HEIGHT * 4u];
static uint8_t photo[sizeof(frame)];
static uint8_t one[PRISMANTA_NLUT_HEADER_LEN + PRISMANTA_NLUT_REC_SIZE];

/* Sample the label away from type, rim, caption and cursor. */
static const uint8_t *label_pixel(size_t cx) {
    return frame + 4u * (470u * PRISMANTA_SIM_WIDTH + cx);
}

/* Render each stock in the same slot, excluding the title and cursor. */
static uint32_t sprite_hash(prismanta_app_t *app) {
    prismanta_fb_t fb = { PRISMANTA_SIM_WIDTH, PRISMANTA_SIM_HEIGHT, frame };
    app->home = false;
    app->lut_strength = 0u;
    prismanta_app_render(app, 0u, &fb);
    uint32_t hash = 2166136261u;
    for (size_t y = 424u; y < 484u; ++y) {
        for (size_t x = 218u; x < 302u; ++x) {
            const size_t start = (y * PRISMANTA_SIM_WIDTH + x) * 4u;
            for (size_t c = 0u; c < 3u; ++c) {
                hash = (hash ^ frame[start + c]) * 16777619u;
            }
        }
    }
    return hash;
}

/* The test photo is uniform, so differences inside the card are foreground ink. */
static int has_detail(size_t x0, size_t y0, size_t width, size_t height) {
    const uint8_t *surface = frame + 4u * (450u * PRISMANTA_SIM_WIDTH + 65u);
    for (size_t y = y0; y < y0 + height; ++y) {
        for (size_t x = x0; x < x0 + width; ++x) {
            if (memcmp(frame + 4u * (y * PRISMANTA_SIM_WIDTH + x), surface, 4u) != 0) return 1;
        }
    }
    return 0;
}

static int test_direct_access(prismanta_app_t *app) {
    const uint16_t active = app->lut_index;
    if (!app->menu_open || app->row_index != 1u || app->tab_index != PRISMANTA_TAB_FILMS) return 70;
    prismanta_app_on_key(app, PRISMANTA_KEY_FRONT_PREV);
    if (app->tab_index != PRISMANTA_TAB_PREFS || app->row_index != 1u) return 71;
    prismanta_app_on_key(app, PRISMANTA_KEY_BACK);
    if (app->menu_open) return 72;
    prismanta_app_on_key(app, PRISMANTA_KEY_FN1);
    if (!app->menu_open || app->tab_index != PRISMANTA_TAB_PREFS || !app->row_index) return 73;
    prismanta_app_on_key(app, PRISMANTA_KEY_DIAL_NEXT);
    if (!app->home || app->tab_index != PRISMANTA_TAB_FILMS) return 74;
    prismanta_app_on_touch(app, 910, 610, PRISMANTA_TOUCH_DOWN);
    if (app->menu_open) return 75;
    prismanta_app_on_touch(app, 900, 610, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_touch(app, 900, 610, PRISMANTA_TOUCH_UP);
    if (!app->menu_open || app->row_index != 1u || app->lut_index != active) return 76;
    prismanta_app_on_key(app, PRISMANTA_KEY_SET);
    if (app->home) return 77;
    prismanta_app_close_menu(app);
    prismanta_app_on_key(app, PRISMANTA_KEY_FN1);
    if (app->home || app->tab_index != PRISMANTA_TAB_FILMS) return 78;
    return 0;
}

static int test_tune_scroll(prismanta_app_t app) {
    const uint8_t strength = app.lut_strength;
    prismanta_app_on_touch(&app, 608, 610, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_touch(&app, 608, 610, PRISMANTA_TOUCH_UP);
    if (app.tab_index != PRISMANTA_TAB_TUNE || app.row_index != 1u || app.tune_first) return 80;
    prismanta_app_on_key(&app, PRISMANTA_KEY_UP);
    prismanta_app_on_key(&app, PRISMANTA_KEY_REAR_NEXT);
    prismanta_app_on_key(&app, PRISMANTA_KEY_FRONT_NEXT);
    if (app.row_index != 3u || app.tune_first) return 81;
    prismanta_app_on_key(&app, PRISMANTA_KEY_RIGHT);
    if (app.row_index != 4u || app.tune_first != 1u) return 82;
    prismanta_app_on_key(&app, PRISMANTA_KEY_FRONT_NEXT);
    if (app.row_index != 5u || app.tune_first != 2u) return 83;
    prismanta_app_on_key(&app, PRISMANTA_KEY_DOWN);
    prismanta_app_on_key(&app, PRISMANTA_KEY_REAR_NEXT);
    if (app.shadows != 1) return 84;
    prismanta_app_on_touch(&app, 610, 510, PRISMANTA_TOUCH_DOWN);
    if (app.shadows != 2) return 85;
    prismanta_app_on_key(&app, PRISMANTA_KEY_UP);
    prismanta_app_on_key(&app, PRISMANTA_KEY_FRONT_NEXT);
    prismanta_app_on_key(&app, PRISMANTA_KEY_DOWN);
    prismanta_app_on_key(&app, PRISMANTA_KEY_REAR_PREV);
    if (app.highlights != -1) return 86;
    prismanta_app_on_key(&app, PRISMANTA_KEY_UP);
    prismanta_app_on_key(&app, PRISMANTA_KEY_FRONT_NEXT);
    prismanta_app_on_key(&app, PRISMANTA_KEY_DOWN);
    prismanta_app_on_key(&app, PRISMANTA_KEY_REAR_NEXT);
    if (app.diffusion != 1) return 87;
    prismanta_app_on_touch(&app, 640, 30, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_touch(&app, 704, 510, PRISMANTA_TOUCH_DOWN);
    if (app.halation != 2) return 88;
    prismanta_app_on_key(&app, PRISMANTA_KEY_UP);
    prismanta_app_on_key(&app, PRISMANTA_KEY_FRONT_NEXT);
    prismanta_app_on_key(&app, PRISMANTA_KEY_DOWN);
    prismanta_app_on_key(&app, PRISMANTA_KEY_REAR_NEXT);
    if (app.grain_level != 1u || app.tune_first != 4u) return 89;
    prismanta_app_on_key(&app, PRISMANTA_KEY_UP);
    prismanta_app_on_key(&app, PRISMANTA_KEY_FRONT_NEXT);
    if (app.row_index != 1u || app.tune_first) return 90;
    prismanta_app_on_key(&app, PRISMANTA_KEY_BACK);
    if (app.tab_index != PRISMANTA_TAB_FILMS || app.shadows || app.highlights || app.halation ||
        app.diffusion || app.grain_level || app.lut_strength != strength) return 92;
    prismanta_app_on_key(&app, PRISMANTA_KEY_LEFT);
    prismanta_app_on_key(&app, PRISMANTA_KEY_FN1);
    if (app.tab_index == PRISMANTA_TAB_TUNE || app.lut_index) return 93;
    prismanta_app_on_key(&app, PRISMANTA_KEY_RIGHT);
    app.lut_strength = 0u;
    prismanta_app_on_key(&app, PRISMANTA_KEY_FN1);
    prismanta_app_on_key(&app, PRISMANTA_KEY_RIGHT);
    if (app.lut_strength != 5u) return 94;
    prismanta_app_on_touch(&app, 480, 561, PRISMANTA_TOUCH_DOWN);
    if (app.lut_strength != 100u || app.tab_index != PRISMANTA_TAB_TUNE) return 95;
    prismanta_app_on_key(&app, PRISMANTA_KEY_REAR_PREV);
    prismanta_app_on_key(&app, PRISMANTA_KEY_PLAY);
    if (app.lut_strength != 100u || app.tab_index != PRISMANTA_TAB_TUNE) return 96;
    puts("Q.MENU: parameter strip, front/rear dial, touch, cancel and bypass verified");
    return 0;
}

static int test_effect_switch(prismanta_app_t *app) {
    prismanta_fb_t fb = { PRISMANTA_SIM_WIDTH, PRISMANTA_SIM_HEIGHT, frame };
    for (size_t i = 0u; i < sizeof(photo); i += 4u) {
        photo[i] = 121u;
        photo[i + 1u] = 85u;
        photo[i + 2u] = 48u;
        photo[i + 3u] = 255u;
    }
    app->wb_warm = 9;
    app->wb_tint = -5;
    app->contrast = 7;
    app->grain_level = 3u;
    app->lut_strength = 65u;
    const size_t offset = PRISMANTA_SIM_WIDTH * 4u * 80u;
    const size_t count = PRISMANTA_SIM_WIDTH * 4u * 300u;
    prismanta_app_render_with_bg(app, 0u, photo, &fb);
    if (memcmp(photo + offset, frame + offset, count) == 0) return 10;
    if (!has_detail(82u, 425u, 65u, 62u) || !has_detail(56u, 511u, 118u, 22u)) return 30;
    prismanta_app_on_touch(app, 100, 520, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_touch(app, 100, 520, PRISMANTA_TOUCH_UP);
    if (app->lut_index != 0u || app->film_cursor != 0u || app->lut_cursor != 0u) return 11;
    prismanta_app_render_with_bg(app, 0u, photo, &fb);
    if (memcmp(photo + offset, frame + offset, count) != 0) return 12;
    /* No-film has a cartridge outline and title, but no favorite star. */
    if (!has_detail(82u, 425u, 65u, 62u) || !has_detail(56u, 511u, 118u, 22u) ||
        has_detail(160u, 422u, 16u, 16u)) return 22;
    prismanta_app_on_key(app, PRISMANTA_KEY_PLAY);
    if (app->lut_index || !app->menu_open) return 23;
    prismanta_app_on_key(app, PRISMANTA_KEY_SET);
    if (app->menu_open || app->lut_index != 0u) return 60;
    prismanta_app_on_key(app, PRISMANTA_KEY_FN1);
    if (app->row_index != 1u) return 79;
    prismanta_app_on_key(app, PRISMANTA_KEY_RIGHT);
    if (app->lut_index != 1u || app->lut_strength != 65u || app->wb_warm != 9 ||
        app->wb_tint != -5 || app->contrast != 7 || app->grain_level != 3u) return 13;
    prismanta_app_on_touch(app, 100, 490, PRISMANTA_TOUCH_DOWN);
    if (app->lut_index != 0u) return 14;
    prismanta_app_on_touch(app, 100, 490, PRISMANTA_TOUCH_UP);
    prismanta_app_on_key(app, PRISMANTA_KEY_LEFT);
    if (app->film_cursor != app->lut_count) return 24;
    prismanta_app_on_touch(app, 100, 520, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_touch(app, 100, 520, PRISMANTA_TOUCH_UP);
    if (app->lut_index != app->lut_count - 5u) return 25;
    const uint16_t chosen = app->lut_index;
    prismanta_app_on_key(app, PRISMANTA_KEY_SET);
    if (app->menu_open || app->lut_index != chosen) return 26;
    prismanta_app_on_key(app, PRISMANTA_KEY_FN1);
    if (app->row_index != 1u) return 79;
    for (int i = 0; i < 6; ++i) prismanta_app_on_key(app, PRISMANTA_KEY_RIGHT);
    if (app->film_cursor != 0u || app->lut_index != 0u) return 27;
    prismanta_app_on_touch(app, 255, 520, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_touch(app, 255, 520, PRISMANTA_TOUCH_UP);
    if (app->lut_index != 1u) return 28;
    prismanta_app_on_touch(app, 255, 520, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_touch(app, 255, 520, PRISMANTA_TOUCH_UP);
    if (app->lut_index != 1u) return 29;
    prismanta_app_on_key(app, PRISMANTA_KEY_SET);
    prismanta_app_on_key(app, PRISMANTA_KEY_FN1);
    prismanta_app_on_key(app, PRISMANTA_KEY_BACK);
    prismanta_app_on_touch(app, 460, 30, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_touch(app, 460, 30, PRISMANTA_TOUCH_UP);
    if (app->tab_index != PRISMANTA_TAB_LUTS) return 15;
    prismanta_app_on_touch(app, 100, 484, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_touch(app, 100, 484, PRISMANTA_TOUCH_UP);
    if (app->lut_index != 1u || app->lut_cursor || app->film_cursor != 1u) return 16;
    prismanta_app_on_key(app, PRISMANTA_KEY_RIGHT);
    if (app->film_cursor || app->lut_cursor != 1u || app->lut_index != 1u) return 63;
    prismanta_app_on_key(app, PRISMANTA_KEY_BACK);
    if (!app->home || app->film_cursor != 1u) return 66;
    prismanta_app_on_key(app, PRISMANTA_KEY_LEFT);
    prismanta_app_on_key(app, PRISMANTA_KEY_SET);
    if (app->film_cursor != 1u || app->lut_cursor || app->lut_index != 1u) return 64;
    prismanta_app_on_key(app, PRISMANTA_KEY_BACK);
    prismanta_app_on_key(app, PRISMANTA_KEY_FRONT_NEXT);
    prismanta_app_on_key(app, PRISMANTA_KEY_SET);
    prismanta_app_on_key(app, PRISMANTA_KEY_RIGHT);
    if (app->lut_strength != 65u) return 65;
    prismanta_app_on_key(app, PRISMANTA_KEY_SET);
    if (app->menu_open || app->lut_index != 1u || app->lut_cursor != 1u) return 17;
    prismanta_app_on_key(app, PRISMANTA_KEY_FN1);
    if (app->row_index != 1u) return 79;
    if (app->lut_index != 1u) return 18;
    prismanta_app_on_key(app, PRISMANTA_KEY_UP);
    if (app->home || app->lut_index != 1u) return 66;
    prismanta_app_on_key(app, PRISMANTA_KEY_DOWN);
    prismanta_app_on_key(app, PRISMANTA_KEY_LEFT);
    if (app->lut_index || app->lut_cursor || app->row_index != 1u) return 19;
    prismanta_app_on_key(app, PRISMANTA_KEY_UP);
    if (app->home) return 61;
    memset(frame, 0, sizeof(frame));
    if (prismanta_app_draw_osd(app, &fb, sizeof(frame) - 1u)) return 20;
    if (!prismanta_app_draw_osd(app, &fb, sizeof(frame)) || frame[3] != 148u ||
        frame[offset + 3u] != 0u) return 21;
    puts("Film and LUT controls, original pixels, tuning restore and OSD alpha verified");
    return 0;
}

static int test_dials(prismanta_app_t *app) {
    prismanta_app_on_key(app, PRISMANTA_KEY_SET);
    prismanta_app_on_key(app, PRISMANTA_KEY_REAR_NEXT);
    if (app->lut_index != 2u) return 32;
    prismanta_app_on_key(app, PRISMANTA_KEY_FN1);
    prismanta_app_on_key(app, PRISMANTA_KEY_UP);
    prismanta_app_on_key(app, PRISMANTA_KEY_FRONT_NEXT);
    if (app->tab_index != PRISMANTA_TAB_TUNE || app->row_index != 2u) return 35;
    prismanta_app_on_key(app, PRISMANTA_KEY_DOWN);
    for (int i = 0; i < 15; ++i) prismanta_app_on_key(app, PRISMANTA_KEY_REAR_NEXT);
    if (app->wb_warm != 12) return 36;
    prismanta_app_on_key(app, PRISMANTA_KEY_BACK);
    if (app->wb_warm || app->lut_index != 2u || app->home) return 37;
    prismanta_app_on_key(app, PRISMANTA_KEY_BACK);
    if (app->lut_index != 1u || !app->home) return 38;
    prismanta_app_on_key(app, PRISMANTA_KEY_FRONT_PREV);
    prismanta_app_on_key(app, PRISMANTA_KEY_SET);
    prismanta_app_on_key(app, PRISMANTA_KEY_UP);
    prismanta_app_on_key(app, PRISMANTA_KEY_LEFT);
    if (app->tab_index != PRISMANTA_TAB_PREFS || app->row_index != 17u) return 40;
    prismanta_app_on_key(app, PRISMANTA_KEY_DOWN);
    prismanta_app_on_key(app, PRISMANTA_KEY_DOWN);
    const uint8_t update = app->update_mode;
    prismanta_app_on_key(app, PRISMANTA_KEY_RIGHT);
    if (app->update_mode == update) return 60;
    prismanta_app_on_key(app, PRISMANTA_KEY_LEFT);
    if (app->update_mode != update) return 60;
    prismanta_app_on_key(app, PRISMANTA_KEY_FN2);
    prismanta_app_on_key(app, PRISMANTA_KEY_FN2);
    prismanta_app_on_key(app, PRISMANTA_KEY_DOWN);
    prismanta_app_on_key(app, PRISMANTA_KEY_REAR_NEXT);
    prismanta_app_on_key(app, PRISMANTA_KEY_DOWN);
    const uint8_t accent = app->accent_mode, restore = app->auto_apply;
    prismanta_app_on_key(app, PRISMANTA_KEY_RIGHT);
    if (app->row_index != 10u || app->auto_apply == restore) return 51;
    prismanta_app_on_touch(app, 248, 510, PRISMANTA_TOUCH_DOWN);
    if (app->auto_apply) return 52;
    prismanta_app_on_touch(app, 110, 30, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_touch(app, 640, 460, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_key(app, PRISMANTA_KEY_DOWN);
    prismanta_app_on_key(app, PRISMANTA_KEY_RIGHT);
    if (app->half_shutter_exit) return 41;
    prismanta_app_on_touch(app, 712, 524, PRISMANTA_TOUCH_DOWN);
    if (!app->half_shutter_exit || app->row_index != 3u || app->accent_mode != accent) return 53;
    prismanta_app_on_touch(app, 470, 524, PRISMANTA_TOUCH_DOWN);
    if (!app->half_shutter_exit || app->row_index != 3u) return 54;
    prismanta_app_on_touch(app, 265, 460, PRISMANTA_TOUCH_DOWN);
    if (app->row_index != 2u) return 59;
    prismanta_app_on_touch(app, 700, 524, PRISMANTA_TOUCH_DOWN);
    if (app->trigger_mode != PRISMANTA_TRIGGER_FN4_HOLD) return 55;
    prismanta_app_on_touch(app, 110, 460, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_touch(app, 410, 524, PRISMANTA_TOUCH_DOWN);
    if (app->trigger_mode != PRISMANTA_TRIGGER_FN3_HOLD) return 56;
    for (unsigned i = 0; i < 6; ++i) prismanta_app_on_key(app, PRISMANTA_KEY_RIGHT);
    if (app->trigger_mode != PRISMANTA_TRIGGER_FN3_HOLD) return 57;
    prismanta_app_on_touch(app, 550, 524, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_key(app, PRISMANTA_KEY_UP);
    prismanta_app_on_key(app, PRISMANTA_KEY_RIGHT);
    prismanta_app_on_key(app, PRISMANTA_KEY_DOWN);
    prismanta_app_on_key(app, PRISMANTA_KEY_RIGHT);
    prismanta_app_on_key(app, PRISMANTA_KEY_SET);
    if (app->trigger_mode != PRISMANTA_TRIGGER_FN4_CLICK || app->menu_open) return 58;
    prismanta_app_on_key(app, PRISMANTA_KEY_FN1);
    prismanta_app_on_key(app, PRISMANTA_KEY_DIAL_NEXT);
    prismanta_app_on_key(app, PRISMANTA_KEY_SET);
    prismanta_app_on_key(app, PRISMANTA_KEY_FN1);
    prismanta_app_on_key(app, PRISMANTA_KEY_DIAL_PREV);
    if (app->lut_strength != 85u) return 44;
    prismanta_app_on_key(app, PRISMANTA_KEY_DISP);
    prismanta_app_on_key(app, PRISMANTA_KEY_BACK);
    if (app->peek_mode || app->tab_index != PRISMANTA_TAB_TUNE) return 45;
    prismanta_app_on_key(app, PRISMANTA_KEY_SET);
    if (app->menu_open || app->lut_strength != 85u || app->tab_index != PRISMANTA_TAB_FILMS) return 46;
    puts("Front, rear and single dial navigation verified");
    return 0;
}

int main(int argc, char **argv) {
    if (argc != 2) return 1;
    if (!load_test_films(argv[1])) return 2;
    prismanta_app_t app;
    prismanta_app_init(&app, NULL);
    if (prismanta_app_attach_lut_pack(&app, pack, sizeof(pack)) != 0) return 4;
    const size_t count = app.lut_count;
    const int direct = test_direct_access(&app);
    if (direct) return direct;
    const int tune = test_tune_scroll(app);
    if (tune) return tune;
    const int result = test_effect_switch(&app);
    if (result != 0) return result;
    prismanta_app_init(&app, NULL);
    if (prismanta_app_attach_lut_pack(&app, pack, sizeof(pack)) != 0) return 4;
    const int dial_result = test_dials(&app);
    if (dial_result != 0) return dial_result;
    prismanta_app_init(&app, NULL);
    memcpy(one, pack, PRISMANTA_NLUT_HEADER_LEN);
    one[4] = 1u;
    one[5] = 0u;
    uint32_t hashes[TEST_FILMS + 1u];
    for (size_t i = 0; i <= count; ++i) {
        if (i < count) {
            memcpy(one + PRISMANTA_NLUT_HEADER_LEN,
                   pack + PRISMANTA_NLUT_HEADER_LEN + i * PRISMANTA_NLUT_REC_SIZE,
                   PRISMANTA_NLUT_REC_SIZE);
        } else {
            memset(one + PRISMANTA_NLUT_HEADER_LEN, 'X', PRISMANTA_NLUT_NAME_LEN);
        }
        if (prismanta_app_attach_lut_pack(&app, one, sizeof(one)) != 0) return 5;
        hashes[i] = sprite_hash(&app);
        if (i == 0u) {
            /* Classic Neg has a green wrapper. Off keeps its centre empty. */
            const uint8_t *classic = label_pixel(261u);
            const uint8_t *empty = label_pixel(115u);
            if (classic[1] < classic[0]+50 || classic[1] < classic[2]+30 || empty[1] > 55u) return 7;
            if (!has_detail(220u, 495u, 80u, 17u) || !has_detail(220u, 518u, 80u, 20u))
                return 8;
        }
        for (size_t j = 0; j < i; ++j) {
            if (hashes[j] == hashes[i]) {
                fprintf(stderr, "Identical icons %zu and %zu\n", j, i);
                return 6;
            }
        }
    }
    printf("%zu distinct stock icons and unknown card fallback verified\n", count);
    return 0;
}
