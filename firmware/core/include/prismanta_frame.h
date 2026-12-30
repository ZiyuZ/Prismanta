#ifndef PRISMANTA_FRAME_H
#define PRISMANTA_FRAME_H
#include <stdbool.h>
#include <stdint.h>

enum { PM_ORIGINAL, PM_SQUARE, PM_PORTRAIT, PM_VERTICAL, PM_32, PM_169,
       PM_185, PM_200, PM_239, PM_XPAN, PM_RATIO_COUNT };
enum { PM_BORDER_OFF, PM_BORDER_BLACK, PM_BORDER_WHITE };
enum { PM_BODY_43, PM_BODY_32, PM_BODY_169, PM_BODY_11, PM_BODY_COUNT };
typedef struct { uint8_t ratio, border, width, body; } pm_frame_t;
typedef struct { unsigned x, y, w, h; } pm_window_t;

/* Body aspect describes the LCD margins only. JPEG dimensions come from
 * the validated output planes. A zero width code selects the medium size. */
static inline unsigned pm_frame_pack(pm_frame_t f) {
    return f.ratio | ((unsigned)f.border << 4) | ((unsigned)f.width << 6) | ((unsigned)f.body << 8);
}
static inline pm_frame_t pm_frame_unpack(unsigned v) {
    const pm_frame_t f = {v & 15u, (v >> 4) & 3u, (v >> 6) & 3u, (v >> 8) & 3u};
    if (f.ratio >= PM_RATIO_COUNT || f.border > PM_BORDER_WHITE || f.width > 2u) return (pm_frame_t){0};
    return f;
}
pm_window_t pm_frame_view(unsigned body);
pm_window_t pm_frame_preview(pm_frame_t f);
void pm_frame_apply(uint8_t *y, int8_t *uv, unsigned w, unsigned h,
                    unsigned yp, unsigned cp, unsigned sub, pm_frame_t f, unsigned date);
#endif
