#ifndef G100D_JPEG_H
#define G100D_JPEG_H

#include "g100d_events.h"

/* Called by the UI owner only. The JPEG task never reads mutable slot data. */
static inline unsigned g100d_still_level(const prismanta_app_t *app) {
    if (app->grain_unavailable || app->menu_open || !prismanta_app_is_lut_active(app) ||
        app->grain_level >= PRISMANTA_GRAIN_COUNT) return 0u;
    return app->grain_level;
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
