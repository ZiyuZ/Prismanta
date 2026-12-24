#ifndef PRISMANTA_CORE_H
#define PRISMANTA_CORE_H

#include "hal.h"

#ifdef __cplusplus
extern "C" {
#endif

#define PRISMANTA_SIM_WIDTH       960u
#define PRISMANTA_SIM_HEIGHT      640u

#define PRISMANTA_NLUT_HEADER_LEN 8u
#define PRISMANTA_NLUT_REC_SIZE   2212u
#define PRISMANTA_NLUT_NAME_LEN   20u
#define PRISMANTA_NLUT_TBL_OFFSET 24u
#define PRISMANTA_NLUT_TBL_BYTES  2187u /* 9 * 9 * 9 * 3 */

typedef enum {
    PRISMANTA_TAB_FILMS  = 0,
    PRISMANTA_TAB_LUTS   = 1,
    PRISMANTA_TAB_TUNE   = 2,
    PRISMANTA_TAB_GUIDES = 3,
    PRISMANTA_TAB_PREFS  = 4,
    PRISMANTA_TAB_COUNT  = 5,
    /* Legacy alias */
    PRISMANTA_TAB_FILM   = PRISMANTA_TAB_FILMS,
} prismanta_tab_t;

typedef enum {
    PRISMANTA_GUIDE_OFF   = 0,
    PRISMANTA_GUIDE_239   = 1,
    PRISMANTA_GUIDE_200   = 2,
    PRISMANTA_GUIDE_185   = 3,
    PRISMANTA_GUIDE_169   = 4,
    PRISMANTA_GUIDE_11    = 5,
    PRISMANTA_GUIDE_45    = 6,
    PRISMANTA_GUIDE_916   = 7,
    PRISMANTA_GUIDE_COUNT = 8,
} prismanta_guide_t;

typedef enum {
    PRISMANTA_GRAIN_OFF   = 0,
    PRISMANTA_GRAIN_LOW   = 1,
    PRISMANTA_GRAIN_STD   = 2,
    PRISMANTA_GRAIN_HIGH  = 3,
    PRISMANTA_GRAIN_COUNT = 4,
} prismanta_grain_t;

typedef enum {
    PRISMANTA_TRIGGER_CLICK     = 0, /* Fn4 Click */
    PRISMANTA_TRIGGER_FN1_HOLD  = 1, /* Fn1 Hold */
    PRISMANTA_TRIGGER_MENU_HOLD = 2, /* MENU Hold */
    PRISMANTA_TRIGGER_DISP_HOLD = 3, /* DISP Hold */
    PRISMANTA_TRIGGER_COUNT     = 4,
    /* Legacy alias */
    PRISMANTA_TRIGGER_HOLD      = PRISMANTA_TRIGGER_FN1_HOLD,
} prismanta_trigger_mode_t;

typedef enum {
    PRISMANTA_ACCENT_AMBER = 0,
    PRISMANTA_ACCENT_RED   = 1,
    PRISMANTA_ACCENT_TEAL  = 2,
    PRISMANTA_ACCENT_MONO  = 3,
    PRISMANTA_ACCENT_COUNT = 4,
} prismanta_accent_t;

typedef struct {
    const prismanta_hal_t *hal;
    /* Attached NLUT pack (caller-owned static/FARPOOL buffer; zero heap). */
    union {
        const uint8_t *lut_pack_data;
        struct prismanta_library *library; /* Tagged by lut_rec_size == 0 */
    };
    size_t lut_pack_len;
    uint32_t elapsed_ms;
    uint32_t fav_mask;          /* Bit (idx - 1) set when film idx is starred */

    uint16_t lut_count;
    uint16_t lut_rec_size;

    /* Selection & favorite state (compact bitmask for up to 32 films). */
    uint16_t lut_index;         /* 0 = BYPASS, 1..lut_count = active pack record + 1 */
    uint16_t last_lut_index;    /* Remembered non-zero LUT for quick SET toggle */
    uint16_t film_cursor;       /* Film shelf selection: 0 = original, 1..lut_count = film */
    uint16_t lut_cursor;        /* Highlighted LUT (1..lut_count, 0 only when empty) */

    /* UI navigation state. */
    uint8_t menu_open;
    uint8_t lang_id;            /* 0 = ZH, 1 = EN */
    uint8_t tab_index;          /* prismanta_tab_t */
    uint8_t row_index;          /* 0 = tab bar, 1..N = active tab row */

    /* Real-time grading parameters (applied in Live View). */
    uint8_t lut_strength;       /* 0..100 */
    int8_t wb_warm;             /* -12..+12 (cool..warm) */
    int8_t wb_tint;             /* -12..+12 (green..magenta) */
    int8_t contrast;            /* -20..+20 */
    uint8_t grain_level;        /* prismanta_grain_t */

    /* Framing guides & body prefs. */
    uint8_t guide_mode;         /* prismanta_guide_t */
    uint8_t guide_dim;          /* 0..3 -> 0%, 35%, 60%, 85% */
    uint8_t guide_safe;         /* 0 = OFF, 1 = 90%, 2 = 80% */
    uint8_t trigger_mode;       /* prismanta_trigger_mode_t */
    uint8_t accent_mode;        /* prismanta_accent_t */
    uint8_t auto_apply;         /* 0 = OFF, 1 = ON */
    uint8_t half_shutter_exit;  /* 0 = OFF, 1 = ON */
    uint8_t hud_mode;           /* 0 = compact, 1 = extended */

    /* Touch drag tracking & peek mode. */
    uint8_t dial_edit;          /* SET toggles rear dial between rows and values. */
    uint8_t touch_target;       /* TOUCH_NONE when no slider is being dragged. */
    uint8_t peek_mode;          /* 0 = deck visible, 1 = full-bleed DISP peek */
} prismanta_app_t;

void prismanta_app_init(prismanta_app_t *app, const prismanta_hal_t *hal);

/* Attach an already-loaded NLUT/NOVALUTS.BIN buffer without copying. */
int prismanta_app_attach_lut_pack(prismanta_app_t *app, const uint8_t *data, size_t len);

/* Load an NLUT/NOVALUTS.BIN pack via hal->file_read into caller-provided buffer. */
int prismanta_app_load_lut_pack(prismanta_app_t *app, const char *path, uint8_t *buf, size_t cap);

void prismanta_app_set_hud(prismanta_app_t *app, uint8_t guide_mode, uint8_t dim_level, uint8_t safe_on);
int prismanta_app_is_lut_active(const prismanta_app_t *app);

void prismanta_app_close_menu(prismanta_app_t *app);
void prismanta_app_on_key(prismanta_app_t *app, prismanta_key_t key);
void prismanta_app_on_touch(prismanta_app_t *app, int32_t x, int32_t y, prismanta_touch_phase_t phase);

/* Draw only the controls and guides on a fresh, caller-owned premultiplied
 * RGBA8 surface. The underlying image and the camera's grading are untouched. */
/* Composite the same logical canvas onto storage for a contiguous row range. */
bool prismanta_app_draw_osd_rows(const prismanta_app_t *app, uint8_t *rgba, size_t capacity,
                                 uint16_t first, uint16_t count);
bool prismanta_app_draw_osd(const prismanta_app_t *app, prismanta_fb_t *fb, size_t capacity);

/* Renders using built-in neutral studio chart as Live View background. */
void prismanta_app_render(prismanta_app_t *app, uint32_t dt_ms, prismanta_fb_t *fb);

/* Renders using caller-supplied background RGBA8 frame (width*height*4) or neutral chart if NULL. */
void prismanta_app_render_with_bg(
    prismanta_app_t *app,
    uint32_t dt_ms,
    const uint8_t *bg_rgba,
    prismanta_fb_t *fb
);

#ifdef __cplusplus
}
#endif

#endif /* PRISMANTA_CORE_H */
