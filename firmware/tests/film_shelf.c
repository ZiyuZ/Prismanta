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
    if (app->lut_index != 0u || app->film_cursor != 0u || app->lut_cursor != 1u) return 11;
    prismanta_app_render_with_bg(app, 0u, photo, &fb);
    if (memcmp(photo + offset, frame + offset, count) != 0) return 12;
    /* No-film has a cartridge outline and title, but no favorite star. */
    if (!has_detail(82u, 499u, 65u, 75u) || !has_detail(56u, 582u, 118u, 22u) ||
        has_detail(160u, 480u, 16u, 16u)) return 22;
    prismanta_app_on_key(app, PRISMANTA_KEY_PLAY);
    if (app->fav_mask != 0u) return 23;
    prismanta_app_on_key(app, PRISMANTA_KEY_SET);
    if (app->lut_index != 1u || app->lut_strength != 65u || app->wb_warm != 9 ||
        app->wb_tint != -5 || app->contrast != 7 || app->grain_level != 3u) return 13;
    prismanta_app_on_touch(app, 100, 490, PRISMANTA_TOUCH_DOWN);
    if (app->lut_index != 0u) return 14;
    prismanta_app_on_touch(app, 100, 490, PRISMANTA_TOUCH_UP);
    prismanta_app_on_key(app, PRISMANTA_KEY_LEFT);
    if (app->film_cursor != FILM_COUNT) return 24;
    prismanta_app_on_touch(app, 100, 520, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_touch(app, 100, 520, PRISMANTA_TOUCH_UP);
    if (app->lut_index != 0u || app->last_lut_index != FILM_COUNT) return 25;
    prismanta_app_on_key(app, PRISMANTA_KEY_SET);
    if (app->lut_index != FILM_COUNT) return 26;
    prismanta_app_on_key(app, PRISMANTA_KEY_RIGHT);
    if (app->film_cursor != 0u || app->lut_index != 0u) return 27;
    prismanta_app_on_touch(app, 255, 520, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_touch(app, 255, 520, PRISMANTA_TOUCH_UP);
    if (app->lut_index != FILM_COUNT - 4u) return 28;
    prismanta_app_on_key(app, PRISMANTA_KEY_SET);
    prismanta_app_on_key(app, PRISMANTA_KEY_RIGHT);
    if (app->lut_index != 1u) return 29;
    prismanta_app_on_touch(app, 260, 444, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_touch(app, 260, 444, PRISMANTA_TOUCH_UP);
    if (app->tab_index != PRISMANTA_TAB_LUTS) return 15;
    prismanta_app_on_touch(app, 100, 484, PRISMANTA_TOUCH_DOWN);
    prismanta_app_on_touch(app, 100, 484, PRISMANTA_TOUCH_UP);
    if (app->lut_index != 1u) return 16;
    prismanta_app_on_key(app, PRISMANTA_KEY_SET);
    if (app->lut_index != 0u || app->lut_cursor != 1u) return 17;
    prismanta_app_on_key(app, PRISMANTA_KEY_SET);
    if (app->lut_index != 1u) return 18;
    prismanta_app_on_key(app, PRISMANTA_KEY_UP);
    if (app->row_index != 0u || app->lut_cursor != 1u) return 19;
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
    prismanta_app_on_key(app, PRISMANTA_KEY_REAR_PREV);
    if (app->lut_cursor != FILM_COUNT || app->lut_index != FILM_COUNT) return 33;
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
    if (app->tab_index != PRISMANTA_TAB_GUIDES || app->dial_edit) return 38;
    prismanta_app_on_key(app, PRISMANTA_KEY_SET);
    prismanta_app_on_key(app, PRISMANTA_KEY_REAR_NEXT);
    if (app->guide_mode != 1u) return 39;
    prismanta_app_on_key(app, PRISMANTA_KEY_FRONT_NEXT);
    prismanta_app_on_key(app, PRISMANTA_KEY_REAR_PREV);
    if (app->tab_index != PRISMANTA_TAB_PREFS || app->row_index != 4u) return 40;
    prismanta_app_on_key(app, PRISMANTA_KEY_SET);
    if (app->half_shutter_exit || app->dial_edit) return 41;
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
