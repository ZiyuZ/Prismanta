#include "prismanta_core.h"

#if defined(_WIN32)
#define PRISMANTA_EXPORT __declspec(dllexport)
#else
#define PRISMANTA_EXPORT __attribute__((visibility("default")))
#endif

static prismanta_app_t g_sim_app;

PRISMANTA_EXPORT int prismanta_sim_init(const char *lut_pack_path) {
    (void)lut_pack_path;
    prismanta_app_init(&g_sim_app, NULL);
    return 0;
}

PRISMANTA_EXPORT void prismanta_sim_open(void) {
    g_sim_app.menu_open = 1u;
}

PRISMANTA_EXPORT int prismanta_sim_is_open(void) {
    return (int)g_sim_app.menu_open;
}

PRISMANTA_EXPORT void prismanta_sim_set_lang(int lang_id) {
    g_sim_app.lang_id = (uint8_t)(lang_id != 0 ? 1u : 0u);
}

PRISMANTA_EXPORT void prismanta_sim_key(int key_code) {
    prismanta_app_on_key(&g_sim_app, (prismanta_key_t)key_code);
}

PRISMANTA_EXPORT void prismanta_sim_touch(int x, int y, int phase) {
    prismanta_app_on_touch(&g_sim_app, (int32_t)x, (int32_t)y, (prismanta_touch_phase_t)phase);
}

PRISMANTA_EXPORT void prismanta_sim_render(uint32_t dt_ms, void *rgba_out) {
    prismanta_fb_t fb = {
        .width = (uint16_t)PRISMANTA_SIM_WIDTH,
        .height = (uint16_t)PRISMANTA_SIM_HEIGHT,
        .rgba = (uint8_t *)rgba_out,
    };
    prismanta_app_render(&g_sim_app, dt_ms, &fb);
}
