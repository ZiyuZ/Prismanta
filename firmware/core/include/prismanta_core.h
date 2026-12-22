#ifndef PRISMANTA_CORE_H
#define PRISMANTA_CORE_H

#include "hal.h"

#ifdef __cplusplus
extern "C" {
#endif

#define PRISMANTA_SIM_WIDTH  960u
#define PRISMANTA_SIM_HEIGHT 640u

typedef struct {
    const prismanta_hal_t *hal;
    uint32_t elapsed_ms;
    uint8_t menu_open;
    uint8_t lang_id;
} prismanta_app_t;

void prismanta_app_init(prismanta_app_t *app, const prismanta_hal_t *hal);
void prismanta_app_on_key(prismanta_app_t *app, prismanta_key_t key);
void prismanta_app_on_touch(prismanta_app_t *app, int32_t x, int32_t y, prismanta_touch_phase_t phase);
void prismanta_app_render(prismanta_app_t *app, uint32_t dt_ms, prismanta_fb_t *fb);

#ifdef __cplusplus
}
#endif

#endif /* PRISMANTA_CORE_H */
