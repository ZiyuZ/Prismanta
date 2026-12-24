#ifndef G100D_FONT_H
#define G100D_FONT_H
#include "prismanta_core.h"
#include <stdatomic.h>

#define G100D_FONT_BATCH 4u
#define G100D_MASK_SIDE 40u
typedef int (*g100d_raster_t)(const uint8_t *, const uint16_t *, uint8_t *, int, int);
typedef struct {
    atomic_uint state;
    unsigned index, count, failures;
    uint32_t submitted;
    uint8_t mask[G100D_FONT_BATCH][G100D_MASK_SIDE * G100D_MASK_SIDE];
} g100d_font_t;

/* Only the stock UI task rasterizes. Only the Prismanta task edits the cache. */
void g100d_font_service(g100d_font_t *job, g100d_raster_t raster);
void g100d_font_cancel(g100d_font_t *job);
bool g100d_font_step(g100d_font_t *job, uint32_t now, bool (*post)(void));
#endif
