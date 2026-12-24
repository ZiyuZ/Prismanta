#include "g100d_ui.h"

/* The camera reads 0xRRGGBBAA words with straight alpha. The shared painter
 * accumulates premultiplied RGBA bytes. Never reinterpret one as the other. */
static uint32_t straight(uint32_t c, uint32_t a) {
    return c >= a ? 255u : (c * 255u + a / 2u) / a;
}

static uint32_t lcd_pixel(const uint8_t *p) {
    uint32_t a = p[3];
    if (!a) return 0u;
    uint32_t r = p[0], g = p[1], b = p[2];
    if (a != 255u) {
        r = straight(r, a);
        g = straight(g, a);
        b = straight(b, a);
    }
    return (r << 24) | (g << 16) | (b << 8) | a;
}

bool g100d_lcd_present(const g100d_lcd_t *lcd, const prismanta_app_t *app, uint8_t *scratch, size_t capacity) {
    if (!lcd || !lcd->front || !lcd->back || lcd->words < G100D_LCD_WORDS ||
        (app && (!scratch || capacity < G100D_BAND_BYTES))) return false;
    const uintptr_t f = (uintptr_t)lcd->front, b = (uintptr_t)lcd->back;
    if (((f | b) & 3u) || (f > b ? f - b : b - f) < G100D_LCD_WORDS * 4u) return false;
    for (uint32_t y = 0; y < PRISMANTA_SIM_HEIGHT; y += G100D_BAND_ROWS) {
        uint32_t n = PRISMANTA_SIM_HEIGHT - y;
        if (n > G100D_BAND_ROWS) n = G100D_BAND_ROWS;
        const uint32_t first = y * G100D_LCD_STRIDE;
        const uint32_t bytes = ((n - 1u) * G100D_LCD_STRIDE + PRISMANTA_SIM_WIDTH) * 4u;
        if (app) {
            for (uint32_t i = 0; i < n * PRISMANTA_SIM_WIDTH * 4u; ++i) scratch[i] = 0u;
            if (!prismanta_app_draw_osd_rows(app, scratch, capacity, (uint16_t)y, (uint16_t)n)) return false;
        }
        if (lcd->current && !lcd->current(lcd->front, lcd->back)) return false;
        if (!app && lcd->prepare) lcd->prepare(lcd->back + first, bytes);
        for (uint32_t row = 0; row < n; ++row) {
            uint32_t offset = first + row * G100D_LCD_STRIDE;
            uint32_t *dst = lcd->front + offset;
            if (app) {
                const uint8_t *src = scratch + row * PRISMANTA_SIM_WIDTH * 4u;
                /* Glass panels and transparent rows are mostly flat. Avoid
                 * three divides per pixel for runs of the same RGBA value. */
                uint32_t previous = 0u, color = 0u;
                for (uint32_t x = 0; x < PRISMANTA_SIM_WIDTH; ++x, src += 4) {
                    const uint32_t rgba = (uint32_t)src[0] | ((uint32_t)src[1] << 8) |
                                          ((uint32_t)src[2] << 16) | ((uint32_t)src[3] << 24);
                    if (rgba != previous) {
                        color = lcd_pixel(src);
                        previous = rgba;
                    }
                    dst[x] = color;
                }
            } else {
                for (uint32_t x = 0; x < PRISMANTA_SIM_WIDTH; ++x) dst[x] = lcd->back[offset + x];
            }
        }
        if (lcd->publish) lcd->publish(lcd->front + first, bytes);
    }
    return !lcd->current || lcd->current(lcd->front, lcd->back);
}
