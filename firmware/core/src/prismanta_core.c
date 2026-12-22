#include "prismanta_core.h"

void prismanta_app_init(prismanta_app_t *app, const prismanta_hal_t *hal) {
    if (app == NULL) {
        return;
    }
    app->hal = hal;
    app->elapsed_ms = 0u;
    app->menu_open = 1u;
    app->lang_id = 0u;
}

void prismanta_app_on_key(prismanta_app_t *app, prismanta_key_t key) {
    if (app == NULL) {
        return;
    }
    if (key == PRISMANTA_KEY_BACK) {
        app->menu_open = (uint8_t)(app->menu_open ? 0u : 1u);
    }
}

void prismanta_app_on_touch(prismanta_app_t *app, int32_t x, int32_t y, prismanta_touch_phase_t phase) {
    (void)app;
    (void)x;
    (void)y;
    (void)phase;
}

void prismanta_app_render(prismanta_app_t *app, uint32_t dt_ms, prismanta_fb_t *fb) {
    if (app == NULL || fb == NULL || fb->rgba == NULL) {
        return;
    }
    app->elapsed_ms += dt_ms;

    const size_t total_pixels = (size_t)fb->width * (size_t)fb->height;
    const uint8_t bg_r = app->menu_open ? 18u : 8u;
    const uint8_t bg_g = app->menu_open ? 20u : 10u;
    const uint8_t bg_b = app->menu_open ? 26u : 14u;

    for (size_t i = 0; i < total_pixels; ++i) {
        fb->rgba[i * 4u + 0u] = bg_r;
        fb->rgba[i * 4u + 1u] = bg_g;
        fb->rgba[i * 4u + 2u] = bg_b;
        fb->rgba[i * 4u + 3u] = 255u;
    }
}
