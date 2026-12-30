#ifndef PRISMANTA_FRAME_H
#define PRISMANTA_FRAME_H
#include <stdbool.h>
#include <stdint.h>

enum { PM_ORIGINAL, PM_SQUARE, PM_PORTRAIT, PM_VERTICAL, PM_32, PM_169,
       PM_185, PM_200, PM_239, PM_XPAN, PM_RATIO_COUNT };
enum { PM_BODY_43, PM_BODY_32, PM_BODY_169, PM_BODY_11, PM_BODY_COUNT };
typedef struct { uint8_t ratio, white, body; } pm_frame_t;
typedef struct { unsigned x, y, w, h; } pm_window_t;

/* Body aspect is inferred for live view only and never saved to the card.
 * JPEG dimensions come from the validated planes. */
static inline unsigned pm_frame_pack(pm_frame_t f) {
    return f.ratio | ((unsigned)f.white << 4);
}
static inline pm_frame_t pm_frame_unpack(unsigned v) {
    const pm_frame_t f = {v & 15u, (v >> 4) & 1u, PM_BODY_43};
    if (f.ratio >= PM_RATIO_COUNT) return (pm_frame_t){0};
    return f;
}
/* Four 2 px strips containing the thin outline and its corner marks. */
enum { PM_GUIDE_TOP, PM_GUIDE_BOTTOM, PM_GUIDE_LEFT, PM_GUIDE_RIGHT, PM_GUIDE_RECTS,
       PM_GUIDE_ARM = 24, PM_LINE_ALPHA = 120, PM_CORNER_ALPHA = 238 };
bool pm_frame_guides(pm_frame_t f, pm_window_t rects[PM_GUIDE_RECTS]);
void pm_frame_apply(uint8_t *y, int8_t *uv, unsigned w, unsigned h,
                    unsigned yp, unsigned cp, unsigned sub, pm_frame_t f, unsigned date);
#endif
