#ifndef PRISMANTA_STAMP_H
#define PRISMANTA_STAMP_H
#include <stdbool.h>
#include <stdint.h>

typedef struct {
    uint8_t color, order, size, corner, font;
} pm_stamp_t;
enum { PM_STAMP_CLASSIC, PM_STAMP_SHORT, PM_STAMP_SOFT, PM_STAMP_WIDE,
       PM_STAMP_THIN, PM_STAMP_SLANT, PM_STAMP_DOTS, PM_STAMP_FONTS };

/* 1008 combinations. The upper 16 bits of a shot request freeze YY/MM/DD,
 * leaving six bits in the JPEG job for grain, diffusion and halation. */
enum { PM_STAMP_YEAR_SHIFT = 10, PM_STAMP_MONTH_SHIFT = 17, PM_STAMP_DAY_SHIFT = 21 };
static inline unsigned pm_stamp_pack(pm_stamp_t s) {
    return s.color + 4u*(s.corner + 4u*(s.size + 3u*(s.order + 3u*s.font)));
}
static inline pm_stamp_t pm_stamp_unpack(unsigned v) {
    v &= 1023u;
    if (v >= 144u*PM_STAMP_FONTS) return (pm_stamp_t){0};
    return (pm_stamp_t){v & 3u, (uint8_t)((v/48u)%3u), (uint8_t)((v/16u)%3u),
                        (v/4u)&3u, (uint8_t)(v/144u)};
}
unsigned pm_stamp_request(pm_stamp_t s, const uint8_t date[3]);
bool pm_stamp_apply(uint8_t *y, int8_t *uv, unsigned w, unsigned h,
                    unsigned yp, unsigned cp, unsigned sub, unsigned request);
#endif
