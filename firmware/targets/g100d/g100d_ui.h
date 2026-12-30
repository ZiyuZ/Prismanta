#ifndef G100D_UI_H
#define G100D_UI_H

#include "g100d_hal.h"
#include "prismanta_core.h"
#include "prismanta_frame.h"

#define G100D_LCD_STRIDE 1024u
#define G100D_LCD_WORDS (G100D_LCD_STRIDE * PRISMANTA_SIM_HEIGHT)
#define G100D_BAND_ROWS 12u
#define G100D_BAND_BYTES (G100D_BAND_ROWS * PRISMANTA_SIM_WIDTH * 4u)

typedef struct {
    uint32_t *front;
    const uint32_t *back;
    size_t words;
    bool (*current)(const uint32_t *front, const uint32_t *back);
    void (*prepare)(const void *src, uint32_t bytes);
    void (*publish)(void *dst, uint32_t bytes);
} g100d_lcd_t;

/* The UI task owns both the app and scratch storage while painting.
 * A null app restores the stock layer from the untouched back surface. */
bool g100d_lcd_present(const g100d_lcd_t *lcd, const prismanta_app_t *app, uint8_t *scratch, size_t capacity);

/* A zero count requires a full frame. Clear it on display loss or buffer swap. */
bool g100d_lcd_menu(const g100d_lcd_t *lcd, const prismanta_app_t *app, uint8_t *scratch,
                    size_t capacity, prismanta_film_strip_t *previous);
bool g100d_lcd_ready(const g100d_lcd_t *lcd, uint8_t *scratch, size_t capacity, uint8_t lang);

/* The live-view readout never owns stock display swaps. */
typedef struct {
    const uint32_t *front;
    pm_frame_t frame;
    uint32_t checked_ms;
    bool complete;
} g100d_guide_t;
void g100d_lcd_guides(const g100d_lcd_t *lcd, g100d_guide_t slots[2], pm_frame_t frame, uint32_t now);

typedef struct {
    const uint32_t *last, *painted[2];
    uint32_t checked_ms;
    uint16_t width;
    bool cached;
} g100d_info_t;
void g100d_lcd_info(const g100d_lcd_t *lcd, g100d_info_t *info, const prismanta_app_t *app,
                    uint8_t *scratch, size_t capacity);

#define G100D_OPEN_MS 550u
#define G100D_DEBOUNCE_MS 20u

typedef struct {
    uint32_t held, since_ms, repeat_ms;
    uint8_t pending_set, touch_down, wait_release;
} g100d_input_t;

/* Feed key changes and periodic samples on the same monotonic millisecond clock. */
bool g100d_input_keys(g100d_input_t *input, prismanta_app_t *app, uint32_t held, uint32_t now);
bool g100d_input_dial(g100d_input_t *input, prismanta_app_t *app, uint32_t dial);
bool g100d_input_touch(g100d_input_t *input, prismanta_app_t *app, uint16_t x, uint16_t y, uint16_t phase);
void g100d_ui_close(g100d_input_t *input, prismanta_app_t *app);
#endif
