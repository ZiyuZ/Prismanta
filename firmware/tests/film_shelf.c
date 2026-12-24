#include "prismanta_core.h"
#include <stdio.h>
#include <string.h>

#define FILM_COUNT 21u
static uint8_t pack[PRISMANTA_NLUT_HEADER_LEN + FILM_COUNT * PRISMANTA_NLUT_REC_SIZE];
static uint8_t frame[PRISMANTA_SIM_WIDTH * PRISMANTA_SIM_HEIGHT * 4u];
static uint8_t photo[sizeof(frame)];
static uint8_t one[PRISMANTA_NLUT_HEADER_LEN + PRISMANTA_NLUT_REC_SIZE];

/* Render each stock alone in exactly the same slot. Compare the can, excluding
 * the title, cursor, and favorite marker. Changing the background is disabled. */
static uint32_t sprite_hash(prismanta_app_t *app) {
    prismanta_fb_t fb = { PRISMANTA_SIM_WIDTH, PRISMANTA_SIM_HEIGHT, frame };
    app->lut_strength = 0u;
    prismanta_app_render(app, 0u, &fb);
    uint32_t hash = 2166136261u;
    for (size_t y = 499u; y < 574u; ++y) {
        for (size_t x = 228u; x < 293u; ++x) {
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
    const uint8_t *surface = frame + 4u * (520u * PRISMANTA_SIM_WIDTH + 65u);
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
    prismanta_app_on_key(app, PRISMANTA_KEY_UP);
    prismanta_app_on_key(app, PRISMANTA_KEY_DIAL_NEXT);
    if (app->row_index || app->tab_index != PRISMANTA_TAB_FILMS) return 74;
    prismanta_app_on_touch(app, 910, 20, PRISMANTA_TOUCH_DOWN);
    if (app->menu_open) return 75;
    prismanta_app_on_touch(app, 900, 610, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_touch(app, 900, 610, PRISMANTA_TOUCH_UP);
    if (!app->menu_open || app->row_index != 1u || app->lut_index != active) return 76;
    puts("Direct menu access: last tab, no extra SET, one-step close and touch reopen verified");
    return 0;
}

static int test_tune_scroll(prismanta_app_t app) {
    const uint8_t strength = app.lut_strength;
    prismanta_app_on_touch(&app, 570, 444, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_touch(&app, 570, 444, PRISMANTA_TOUCH_UP);
    if (app.tab_index != PRISMANTA_TAB_TUNE || app.row_index != 1u || app.tune_first) return 80;
    prismanta_app_on_key(&app, PRISMANTA_KEY_REAR_NEXT);
    prismanta_app_on_key(&app, PRISMANTA_KEY_REAR_NEXT);
    if (app.row_index != 3u || app.tune_first) return 81;
    prismanta_app_on_key(&app, PRISMANTA_KEY_DOWN);
    if (app.row_index != 4u || app.tune_first != 1u) return 82;
    prismanta_app_on_key(&app, PRISMANTA_KEY_REAR_NEXT);
    if (app.row_index != 5u || app.tune_first != 2u) return 83;
    app.grain_level = 0u;
    prismanta_app_on_key(&app, PRISMANTA_KEY_SET);
    prismanta_app_on_key(&app, PRISMANTA_KEY_REAR_NEXT);
    if (!app.dial_edit || app.grain_level != 1u || app.tune_first != 2u) return 84;
    prismanta_app_on_key(&app, PRISMANTA_KEY_SET);
    prismanta_app_on_key(&app, PRISMANTA_KEY_REAR_NEXT);
    if (app.row_index != 1u || app.tune_first) return 85;

    /* Tap the track, then drag back across the sliders without editing them. */
    prismanta_app_on_touch(&app, 910, 610, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_touch(&app, 910, 610, PRISMANTA_TOUCH_UP);
    if (app.row_index != 3u || app.tune_first != 2u) return 86;
    prismanta_app_on_touch(&app, 910, 600, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_touch(&app, 250, 500, PRISMANTA_TOUCH_MOVE);
    prismanta_app_on_touch(&app, 250, 500, PRISMANTA_TOUCH_UP);
    if (app.tune_first || app.row_index != 3u || app.wb_tint || app.contrast ||
        app.grain_level != 1u || app.lut_strength != strength) return 87;
    prismanta_app_on_touch(&app, 910, 535, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_touch(&app, 910, 600, PRISMANTA_TOUCH_MOVE);
    prismanta_app_on_touch(&app, 910, 600, PRISMANTA_TOUCH_UP);
    if (app.tune_first != 2u) return 88;
    prismanta_app_on_touch(&app, 786, 538, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_touch(&app, 786, 538, PRISMANTA_TOUCH_UP);
    if (app.wb_tint || app.contrast) return 89;
    prismanta_app_on_touch(&app, 786, 550, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_touch(&app, 786, 550, PRISMANTA_TOUCH_UP);
    if (app.row_index != 4u || app.contrast != 20) return 90;
    prismanta_app_on_touch(&app, 800, 600, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_touch(&app, 800, 600, PRISMANTA_TOUCH_UP);
    if (app.row_index != 5u || app.grain_level != 3u) return 91;
    prismanta_app_on_touch(&app, 300, 470, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_touch(&app, 300, 470, PRISMANTA_TOUCH_UP);
    if (app.tab_index != PRISMANTA_TAB_LUTS || app.tune_first) return 92;
    /* No selection has nowhere to save adjustments. Zero strength still has a target. */
    app.lut_index = 0u;
    prismanta_app_on_key(&app, PRISMANTA_KEY_FRONT_NEXT);
    prismanta_app_on_key(&app, PRISMANTA_KEY_SET);
    prismanta_app_on_touch(&app, 226, 516, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_touch(&app, 226, 516, PRISMANTA_TOUCH_UP);
    if (app.tab_index != PRISMANTA_TAB_TUNE || app.row_index || app.dial_edit ||
        app.lut_strength != strength) return 93;
    app.lut_index = 1u;
    app.lut_strength = 0u;
    prismanta_app_on_key(&app, PRISMANTA_KEY_DOWN);
    prismanta_app_on_key(&app, PRISMANTA_KEY_RIGHT);
    if (app.lut_strength != 5u) return 94;
    puts("Tune: three visible rows, focus following, wrap, drag and inactive state verified");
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
    if (!has_detail(82u, 499u, 65u, 75u) || !has_detail(56u, 582u, 118u, 22u)) return 30;
    prismanta_app_on_touch(app, 100, 520, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_touch(app, 100, 520, PRISMANTA_TOUCH_UP);
    if (app->lut_index != 0u || app->film_cursor != 0u || app->lut_cursor != 0u) return 11;
    prismanta_app_render_with_bg(app, 0u, photo, &fb);
    if (memcmp(photo + offset, frame + offset, count) != 0) return 12;
    /* No-film has a cartridge outline and title, but no favorite star. */
    if (!has_detail(82u, 499u, 65u, 75u) || !has_detail(56u, 582u, 118u, 22u) ||
        has_detail(160u, 480u, 16u, 16u)) return 22;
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
    if (app->film_cursor != FILM_COUNT) return 24;
    prismanta_app_on_touch(app, 100, 520, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_touch(app, 100, 520, PRISMANTA_TOUCH_UP);
    if (app->lut_index != FILM_COUNT - 5u) return 25;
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
    prismanta_app_on_touch(app, 260, 444, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_touch(app, 260, 444, PRISMANTA_TOUCH_UP);
    if (app->tab_index != PRISMANTA_TAB_LUTS) return 15;
    prismanta_app_on_touch(app, 100, 484, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_touch(app, 100, 484, PRISMANTA_TOUCH_UP);
    if (app->lut_index != 1u || app->lut_cursor || app->film_cursor != 1u) return 16;
    prismanta_app_on_key(app, PRISMANTA_KEY_RIGHT);
    if (app->film_cursor || app->lut_cursor != 1u || app->lut_index != 1u) return 63;
    prismanta_app_on_key(app, PRISMANTA_KEY_FRONT_PREV);
    prismanta_app_on_key(app, PRISMANTA_KEY_RIGHT);
    if (app->film_cursor != 1u || app->lut_cursor || app->lut_index != 1u) return 64;
    prismanta_app_on_key(app, PRISMANTA_KEY_FRONT_NEXT);
    prismanta_app_on_key(app, PRISMANTA_KEY_RIGHT);
    if (app->lut_strength != 65u) return 65;
    prismanta_app_on_key(app, PRISMANTA_KEY_SET);
    if (app->menu_open || app->lut_index != 1u || app->lut_cursor != 1u) return 17;
    prismanta_app_on_key(app, PRISMANTA_KEY_FN1);
    if (app->row_index != 1u) return 79;
    if (app->lut_index != 1u) return 18;
    prismanta_app_on_key(app, PRISMANTA_KEY_UP);
    if (app->row_index || app->lut_index != 1u) return 66;
    prismanta_app_on_key(app, PRISMANTA_KEY_DOWN);
    prismanta_app_on_key(app, PRISMANTA_KEY_LEFT);
    if (app->lut_index || app->lut_cursor || app->row_index != 1u) return 19;
    prismanta_app_on_key(app, PRISMANTA_KEY_UP);
    if (app->row_index) return 61;
    memset(frame, 0, sizeof(frame));
    if (prismanta_app_draw_osd(app, &fb, sizeof(frame) - 1u)) return 20;
    if (!prismanta_app_draw_osd(app, &fb, sizeof(frame)) || frame[3] != 204u ||
        frame[offset + 3u] != 0u) return 21;
    puts("Film and LUT controls, original pixels, tuning restore and OSD alpha verified");
    return 0;
}

static int test_dials(prismanta_app_t *app) {
    prismanta_app_on_key(app, PRISMANTA_KEY_REAR_PREV);
    if (app->lut_index != 0u || app->film_cursor != 0u) return 31;
    prismanta_app_on_key(app, PRISMANTA_KEY_REAR_NEXT);
    prismanta_app_on_key(app, PRISMANTA_KEY_FRONT_NEXT);
    if (app->tab_index != PRISMANTA_TAB_LUTS || app->row_index != 1u) return 32;
    if (app->lut_cursor || app->lut_index != 1u || app->film_cursor != 1u) return 33;
    prismanta_app_on_key(app, PRISMANTA_KEY_REAR_PREV);
    if (app->lut_cursor != FILM_COUNT || app->lut_index != FILM_COUNT) return 62;
    prismanta_app_on_key(app, PRISMANTA_KEY_REAR_NEXT);
    prismanta_app_on_key(app, PRISMANTA_KEY_REAR_NEXT);
    if (app->lut_index != 1u || app->lut_strength != 90u) return 34;
    prismanta_app_on_key(app, PRISMANTA_KEY_FRONT_NEXT);
    prismanta_app_on_key(app, PRISMANTA_KEY_REAR_NEXT);
    if (app->tab_index != PRISMANTA_TAB_TUNE || app->row_index != 2u || app->wb_warm) return 35;
    prismanta_app_on_key(app, PRISMANTA_KEY_SET);
    for (int i = 0; i < 15; ++i) prismanta_app_on_key(app, PRISMANTA_KEY_REAR_NEXT);
    if (app->row_index != 2u || app->wb_warm != 12 || !app->dial_edit) return 36;
    prismanta_app_on_key(app, PRISMANTA_KEY_SET);
    prismanta_app_on_key(app, PRISMANTA_KEY_REAR_PREV);
    if (app->row_index != 1u || app->wb_warm != 12 || app->dial_edit) return 37;
    prismanta_app_on_key(app, PRISMANTA_KEY_SET);
    prismanta_app_on_key(app, PRISMANTA_KEY_FRONT_NEXT);
    if (app->tab_index != PRISMANTA_TAB_PREFS || app->dial_edit) return 38;
    prismanta_app_on_key(app, PRISMANTA_KEY_REAR_PREV);
    if (app->tab_index != PRISMANTA_TAB_PREFS || app->row_index != 4u) return 40;
    prismanta_app_on_key(app, PRISMANTA_KEY_SET);
    if (app->half_shutter_exit || app->dial_edit) return 41;
    const uint8_t accent = app->accent_mode, restore = app->auto_apply;
    prismanta_app_on_key(app, PRISMANTA_KEY_REAR_PREV);
    prismanta_app_on_key(app, PRISMANTA_KEY_SET);
    if (app->row_index != 3u || app->auto_apply == restore || app->dial_edit) return 51;
    prismanta_app_on_touch(app, 560, 560, PRISMANTA_TOUCH_DOWN);
    if (app->auto_apply || app->row_index != 3u) return 52;
    prismanta_app_on_touch(app, 800, 593, PRISMANTA_TOUCH_DOWN);
    if (!app->half_shutter_exit || app->row_index != 4u || app->accent_mode != accent) return 53;
    prismanta_app_on_touch(app, 560, 580, PRISMANTA_TOUCH_DOWN);
    if (!app->half_shutter_exit || app->row_index != 4u) return 54;
    prismanta_app_on_touch(app, 265, 520, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_touch(app, 700, 520, PRISMANTA_TOUCH_DOWN);
    if (app->row_index != 4u) return 59;
    prismanta_app_on_touch(app, 800, 520, PRISMANTA_TOUCH_DOWN);
    if (app->trigger_mode != PRISMANTA_TRIGGER_FN4_HOLD) return 55;
    prismanta_app_on_touch(app, 510, 485, PRISMANTA_TOUCH_DOWN);
    if (app->trigger_mode != PRISMANTA_TRIGGER_FN3_HOLD) return 56;
    for (unsigned i = 0; i < 6; ++i) prismanta_app_on_key(app, PRISMANTA_KEY_RIGHT);
    if (app->trigger_mode != PRISMANTA_TRIGGER_FN3_HOLD) return 57;
    prismanta_app_on_touch(app, 890, 485, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_key(app, PRISMANTA_KEY_REAR_NEXT);
    prismanta_app_on_key(app, PRISMANTA_KEY_SET);
    if (app->trigger_mode != PRISMANTA_TRIGGER_FN4_CLICK) return 58;
    prismanta_app_on_key(app, PRISMANTA_KEY_FRONT_NEXT);
    if (app->tab_index != PRISMANTA_TAB_FILMS) return 42;
    /* A single reported dial uses the focused level. */
    prismanta_app_on_key(app, PRISMANTA_KEY_UP);
    prismanta_app_on_key(app, PRISMANTA_KEY_DIAL_NEXT);
    prismanta_app_on_key(app, PRISMANTA_KEY_DIAL_NEXT);
    if (app->tab_index != PRISMANTA_TAB_TUNE || app->row_index != 0u) return 43;
    prismanta_app_on_key(app, PRISMANTA_KEY_DOWN);
    prismanta_app_on_key(app, PRISMANTA_KEY_SET);
    prismanta_app_on_key(app, PRISMANTA_KEY_DIAL_PREV);
    if (app->lut_strength != 85u) return 44;
    prismanta_app_on_key(app, PRISMANTA_KEY_DISP);
    prismanta_app_on_key(app, PRISMANTA_KEY_FRONT_PREV);
    prismanta_app_on_key(app, PRISMANTA_KEY_REAR_NEXT);
    if (app->tab_index != PRISMANTA_TAB_TUNE || app->lut_index != 2u || app->dial_edit) return 45;
    prismanta_app_on_key(app, PRISMANTA_KEY_BACK);
    prismanta_app_on_key(app, PRISMANTA_KEY_REAR_NEXT);
    prismanta_app_on_key(app, PRISMANTA_KEY_FRONT_NEXT);
    if (app->menu_open || app->lut_index != 2u || app->tab_index != PRISMANTA_TAB_TUNE) return 46;
    puts("Front, rear and single dial navigation verified");
    return 0;
}

int main(int argc, char **argv) {
    if (argc != 2) return 1;
    FILE *fp = fopen(argv[1], "rb");
    if (fp == NULL) return 2;
    const size_t bytes = fread(pack, 1u, sizeof(pack), fp);
    if (fclose(fp) != 0 || bytes != sizeof(pack)) return 3;
    prismanta_app_t app;
    prismanta_app_init(&app, NULL);
    if (prismanta_app_attach_lut_pack(&app, pack, sizeof(pack)) != 0 ||
        app.lut_count != FILM_COUNT) return 4;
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
    uint32_t hashes[FILM_COUNT + 1u];
    for (size_t i = 0; i <= FILM_COUNT; ++i) {
        if (i < FILM_COUNT) {
            memcpy(one + PRISMANTA_NLUT_HEADER_LEN,
                   pack + PRISMANTA_NLUT_HEADER_LEN + i * PRISMANTA_NLUT_REC_SIZE,
                   PRISMANTA_NLUT_REC_SIZE);
        } else {
            memset(one + PRISMANTA_NLUT_HEADER_LEN, 'X', PRISMANTA_NLUT_NAME_LEN);
        }
        if (prismanta_app_attach_lut_pack(&app, one, sizeof(one)) != 0) return 5;
        hashes[i] = sprite_hash(&app);
        for (size_t j = 0; j < i; ++j) {
            if (hashes[j] == hashes[i]) {
                fprintf(stderr, "Identical canisters %zu and %zu\n", j, i);
                return 6;
            }
        }
    }
    puts("21 distinct stock canisters and unknown card fallback verified");
    return 0;
}
