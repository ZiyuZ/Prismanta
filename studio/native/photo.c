#include "../../firmware/core/include/prismanta_photo.h"

static uint8_t luma(const uint8_t *rgb) {
    return (uint8_t)((77u*rgb[0] + 150u*rgb[1] + 29u*rgb[2] + 128u) >> 8);
}

static int8_t chroma_b(const uint8_t *rgb) {
    int v = (-43*(int)rgb[0] - 85*(int)rgb[1] + 128*(int)rgb[2] + 128) >> 8;
    return (int8_t)pm_clamp_i(v, -128, 127);
}

static int8_t chroma_r(const uint8_t *rgb) {
    int v = (128*(int)rgb[0] - 107*(int)rgb[1] - 21*(int)rgb[2] + 128) >> 8;
    return (int8_t)pm_clamp_i(v, -128, 127);
}

static uint8_t clip(int v) {
    return (uint8_t)(v < 0 ? 0 : (v > 255 ? 255 : v));
}

/* Apply deltas from the shared dual-lobe optical YUV processor so Studio
 * preview matches the G100D camera still pipeline (color-preserving Diffusion
 * and red-orange Halation). */
void pm_preview_texture(uint8_t *rgba, unsigned width, unsigned height, unsigned diffusion,
                        unsigned halation, uint8_t *scratch, size_t bytes) {
    const unsigned w = (width + 1u) & ~1u;
    const unsigned h = (height + 1u) & ~1u;
    const size_t n = (size_t)w * h;
    const size_t need = pm_photo_scratch_bytes(w, h, diffusion, halation);
    const size_t work_off = (2u * n + 63u) & ~(size_t)63u;
    if (!width || !height || !need || bytes < work_off + need) return;
    uint8_t *y = scratch;
    int8_t *uv = (int8_t *)(scratch + n);
    for (unsigned j = 0u; j < h; ++j) {
        const unsigned r = j < height ? j : height - 1u;
        for (unsigned i = 0u; i < w; ++i) {
            const unsigned x = i < width ? i : width - 1u;
            const uint8_t *p = rgba + 4u * (r * width + x);
            y[j * w + i] = luma(p);
        }
        for (unsigned i = 0u; i < w; i += 2u) {
            const unsigned x0 = i < width ? i : width - 1u;
            const unsigned x1 = (i + 1u) < width ? (i + 1u) : width - 1u;
            const uint8_t *p0 = rgba + 4u * (r * width + x0);
            const uint8_t *p1 = rgba + 4u * (r * width + x1);
            uv[j * w + i]      = (int8_t)(((int)chroma_b(p0) + (int)chroma_b(p1)) >> 1);
            uv[j * w + i + 1u] = (int8_t)(((int)chroma_r(p0) + (int)chroma_r(p1)) >> 1);
        }
    }
    if (!pm_photo_process(y, uv, w, h, w, w, 0u, diffusion, halation,
                          scratch + work_off, bytes - work_off)) return;
    for (unsigned j = 0u; j < height; ++j) {
        for (unsigned i = 0u; i < width; ++i) {
            uint8_t *p = rgba + 4u * (j * width + i);
            const unsigned i0 = i & ~1u;
            const unsigned x1 = (i0 + 1u) < width ? (i0 + 1u) : width - 1u;
            const uint8_t *p0 = rgba + 4u * (j * width + i0);
            const uint8_t *p1 = rgba + 4u * (j * width + x1);
            const int orig_cb = ((int)chroma_b(p0) + (int)chroma_b(p1)) >> 1;
            const int orig_cr = ((int)chroma_r(p0) + (int)chroma_r(p1)) >> 1;
            const int dy = (int)y[j * w + i] - (int)luma(p);
            const int dcb = (int)uv[j * w + i0] - orig_cb;
            const int dcr = (int)uv[j * w + i0 + 1u] - orig_cr;
            p[0] = clip((int)p[0] + dy + (359 * dcr) / 256);
            p[1] = clip((int)p[1] + dy - (88 * dcb + 183 * dcr) / 256);
            p[2] = clip((int)p[2] + dy + (454 * dcb) / 256);
        }
    }
}
