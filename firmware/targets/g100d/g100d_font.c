#include "g100d_font.h"

enum { IDLE, QUEUED, BUSY, FINISHED, STOPPED };

void g100d_font_cancel(g100d_font_t *job) {
    atomic_store(&job->state, STOPPED);
}

void g100d_font_service(g100d_font_t *job, g100d_raster_t raster) {
    unsigned expected = QUEUED;
    if (!atomic_compare_exchange_strong(&job->state, &expected, BUSY)) return;
    const uint8_t style[12] = {PRISMANTA_FONT_PX, PRISMANTA_FONT_PX};
    for (unsigned i = 0; i < job->count; ++i) {
        const uint16_t text[] = {prismanta_font_code(job->index + i), 0u};
        uint8_t *dst = job->mask[i];
        for (size_t j = 0; j < sizeof(job->mask[i]); ++j) dst[j] = 0;
        if (raster(style, text, dst, G100D_MASK_SIDE, G100D_MASK_SIDE) != 0)
            for (size_t j = 0; j < sizeof(job->mask[i]); ++j) dst[j] = 0;
    }
    expected = BUSY;
    (void)atomic_compare_exchange_strong(&job->state, &expected, FINISHED);
}

/* Never wait on the other task. A late reply can only touch this fixed mailbox. */
bool g100d_font_step(g100d_font_t *job, uint32_t now, bool (*post)(void)) {
    unsigned state = atomic_load(&job->state);
    if (state == STOPPED) return false;
    if (state == QUEUED || state == BUSY) {
        if (now - job->submitted < 500u) return true;
        g100d_font_cancel(job);
        return false;
    }
    if (state == FINISHED) {
        for (unsigned i = 0; i < job->count; ++i) {
            const bool ok = prismanta_font_replace(job->index + i, job->mask[i],
                                                    sizeof(job->mask[i]), G100D_MASK_SIDE);
            job->failures = ok ? 0u : job->failures + 1u;
        }
        job->index += job->count;
    }
    /* The native rasterizer only returns ink bounds. Keep the embedded
     * proportional metrics and antialiased masks for Latin text and numbers. */
    job->count = 0;
    while (prismanta_font_code(job->index) && prismanta_font_code(job->index) < 0x3000u)
        ++job->index;
    while (job->count < G100D_FONT_BATCH && prismanta_font_code(job->index + job->count) >= 0x3000u)
        ++job->count;
    if (job->count && job->failures < 8u) {
        job->submitted = now;
        atomic_store(&job->state, QUEUED);
        if (post()) return true;
    }
    atomic_store(&job->state, STOPPED);
    return false;
}
