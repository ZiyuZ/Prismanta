#include "../../../firmware/core/include/prismanta_photo.h"

static uint8_t luma(const uint8_t *bgr) {
    return (uint8_t)((29u*bgr[0] + 150u*bgr[1] + 77u*bgr[2] + 128u) >> 8);
}

static uint8_t clip(int v) {
    return (uint8_t)(v < 0 ? 0 : (v > 255 ? 255 : v));
}

/* Apply only deltas, so a neutral mask leaves the original RGB pixels intact.
 * The preview approximates still development using 4:2:2 chroma pairs. */
void pm_preview_texture(uint8_t *bgra, unsigned width, unsigned height, unsigned diffusion,
                        unsigned halation, uint8_t *scratch, size_t bytes) {
    unsigned w = (width + 1u) & ~1u, h = (height + 1u) & ~1u;
    size_t n = (size_t)w*h;
    if (!width || !height || width > 6144u || height > 4608u ||
        bytes < 2*n + sizeof(pm_photo_work_t)) return;
    uint8_t *y = scratch;
    int8_t *uv = (int8_t *)(scratch + n);
    for (unsigned j = 0; j < h; ++j) {
        unsigned r = j < height ? j : height - 1;
        for (unsigned i = 0; i < w; ++i) {
            unsigned x = i < width ? i : width - 1;
            y[j*w+i] = luma(bgra + 4*(r*width+x));
            uv[j*w+i] = 0;
        }
    }
    if (!pm_photo_process(y, uv, w, h, w, w, 0, diffusion, halation,
                          (pm_photo_work_t *)(scratch + 2*n))) return;
    for (unsigned j = 0; j < height; ++j) {
        for (unsigned i = 0; i < width; ++i) {
            uint8_t *p = bgra + 4*(j*width+i);
            int delta = y[j*w+i] - luma(p);
            int cb = uv[j*w+(i&~1u)], cr = uv[j*w+(i|1u)];
            p[0] = clip(p[0] + delta + 454*cb/256);
            p[1] = clip(p[1] + delta - (88*cb + 183*cr)/256);
            p[2] = clip(p[2] + delta + 359*cr/256);
        }
    }
}
