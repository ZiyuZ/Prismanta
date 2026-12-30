#ifndef G100D_JPEG_H
#define G100D_JPEG_H

#include "g100d_events.h"

/* Called by the UI owner only. The JPEG task never reads mutable slot data. */
static inline unsigned g100d_still_level(const prismanta_app_t *app) {
    if (app->grain_unavailable || app->menu_open || !prismanta_app_is_lut_active(app) ||
        app->grain_level >= PRISMANTA_GRAIN_COUNT) return 0u;
    if (app->texture_unavailable || app->diffusion > 3u || app->halation > 3u)
        return app->grain_level;
    return app->grain_level | ((unsigned)app->diffusion << 2) | ((unsigned)app->halation << 4);
}

/* MC3231 direct-CPU still plane mapping (matches stock FUN_00490ebe direct
 * path: banks 0, 1, 2, 4, 12, 13). Non-CPU-mapped banks such as 0xB8/0xBA
 * (bank 11) return 0 so still_submit uses the stock DMA bounce path. */
static inline uint32_t g100d_photo_plane(uint32_t raw, uint32_t length) {
    const uint32_t bank = raw >> 28;
    const uint32_t offset = raw & 0x0fffffffu;
    if (!length || length > 0x10000000u - offset) return 0;
    if (bank == 2u) return raw;
    if (bank == 12u || bank == 13u) return offset | 0xc0000000u;
    if ((bank != 0u && bank != 1u && bank != 4u) || offset < 0x00100000u ||
        (offset < 0x06000000u && offset + length > 0x04a80000u)) return 0;
    return offset;
}

/* MC3231 pool 0x10 CPU pointer conversion (verified at V1.5 0x04E50F20). */
static inline uint32_t g100d_pool_plane(uint32_t raw, uint32_t length) {
    const uint32_t bank = raw >> 28;
    const uint32_t offset = raw & 0x0fffffffu;
    if (!length || length > 0x10000000u - offset) return 0;
    if (bank == 2u) return raw;
    if (bank >= 5u) return offset | 0xc0000000u;
    if (offset < 0x00100000u ||
        (offset < 0x06000000u && offset + length > 0x04a80000u)) return 0;
    return offset;
}

typedef struct {
    uint32_t y, uv, y_len, uv_len;
} g100d_planes_t;

static inline bool g100d_photo_geom(const uint32_t *q, uint32_t *y_len, uint32_t *uv_len) {
    if (!q || !y_len || !uv_len || q[0] > 1u || q[8] < 64u || q[8] > 6144u ||
        q[9] < 64u || q[9] > 4608u || ((q[8] | q[9]) & 1u) ||
        q[10] < q[8] || q[11] < q[8] || q[10] > 16384u || q[11] > 16384u)
        return false;
    *y_len = q[10] * q[9];
    *uv_len = q[11] * (q[9] >> q[0]);
    return true;
}

static inline bool g100d_photo_planes(const uint32_t *q, g100d_planes_t *p) {
    if (!p || !g100d_photo_geom(q, &p->y_len, &p->uv_len)) return false;
    p->y = g100d_photo_plane(q[12], p->y_len);
    p->uv = g100d_photo_plane(q[13], p->uv_len);
    return p->y && p->uv && (p->y + p->y_len <= p->uv || p->uv + p->uv_len <= p->y);
}

/* MC3231 passes a private 31-word effects record to the stock still selector.
 * Never change a shared setting, capture buffer, or an existing effect. */
static inline bool g100d_request_grain(uint32_t *effects, unsigned level,
                                      const g100d_events_t *events, bool recording) {
    if (!effects || !level || level >= PRISMANTA_GRAIN_COUNT || recording ||
        !atomic_load(&events->ready) || atomic_load(&events->capture) ||
        atomic_load(&events->overflow) || atomic_load(&events->missed) > G100D_MAX_MISSED_SCANS)
        return false;
    static const uint8_t enabled_at[] = {3, 6, 8, 13, 18, 20, 22, 26};
    for (unsigned i = 0; i < sizeof(enabled_at); ++i)
        if (effects[enabled_at[i]]) return false;
    effects[23] = level;
    effects[24] = 0u;
    effects[25] = 0u;
    effects[22] = 1u;
    return true;
}

#endif
