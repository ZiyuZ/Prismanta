#ifndef PRISMANTA_CORE_H
#define PRISMANTA_CORE_H

#include "hal.h"

#ifdef __cplusplus
extern "C" {
#endif

/* The build supplies the shared Prismanta release version. */
#ifdef PRISMANTA_BUILD_ID
#define PRISMANTA_BUILD_VERSION PRISMANTA_FIRMWARE_VERSION "+dev." PRISMANTA_BUILD_ID
#else
#define PRISMANTA_BUILD_VERSION PRISMANTA_FIRMWARE_VERSION
#endif

/* Still capture diagnostics are camera-only. Keep the 64-bit simulator
 * within the same 72-byte application state budget. */
#if defined(PRISMANTA_BUILD_ID) && UINTPTR_MAX == UINT32_MAX
#define PRISMANTA_STILL_DIAGNOSTICS 1
#endif

#define PRISMANTA_SIM_WIDTH       960u
#define PRISMANTA_SIM_HEIGHT      640u
#define PRISMANTA_STATUS_Y        584u
#define PRISMANTA_READY_WIDTH     256u
#define PRISMANTA_READY_HEIGHT    46u
#define PRISMANTA_READY_Y         96u
#define PRISMANTA_READY_MS        1600u

#define PRISMANTA_NLUT_HEADER_LEN 8u
#define PRISMANTA_NLUT_REC_SIZE   2212u
#define PRISMANTA_NLUT_NAME_LEN   20u
#define PRISMANTA_NLUT_TBL_OFFSET 24u
#define PRISMANTA_NLUT_TBL_BYTES  2187u /* 9 * 9 * 9 * 3 */

typedef enum {
    PRISMANTA_TAB_FILMS  = 0,
    PRISMANTA_TAB_LUTS   = 1,
    PRISMANTA_TAB_TUNE   = 2,
    PRISMANTA_TAB_PREFS  = 3,
    PRISMANTA_TAB_PICTURE = 4,
    PRISMANTA_TAB_COUNT  = 5,
} prismanta_tab_t;

/* The picker and tuning skip the middle row. Focus is never persisted. */
enum { PM_FOCUS_VALUE, PM_FOCUS_ITEM, PM_FOCUS_TOP };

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
    PRISMANTA_TRIGGER_FN4_CLICK     = 0, /* Fn4 Click */
    PRISMANTA_TRIGGER_FN1_HOLD  = 1, /* Fn1 Hold */
    PRISMANTA_TRIGGER_MENU_HOLD = 2, /* MENU Hold */
    PRISMANTA_TRIGGER_DISP_HOLD = 3, /* DISP Hold */
    PRISMANTA_TRIGGER_FN1_CLICK = 4,
    PRISMANTA_TRIGGER_FN2_CLICK = 5,
    PRISMANTA_TRIGGER_FN3_CLICK = 6,
    PRISMANTA_TRIGGER_MENU_CLICK = 7,
    PRISMANTA_TRIGGER_DISP_CLICK = 8,
    PRISMANTA_TRIGGER_FN2_HOLD = 9,
    PRISMANTA_TRIGGER_FN3_HOLD = 10,
    PRISMANTA_TRIGGER_FN4_HOLD = 11,
    PRISMANTA_TRIGGER_COUNT     = 12,
} prismanta_trigger_mode_t;

/* Picker order. Each row holds the short and long press IDs. */
#define PRISMANTA_TRIGGER_KEYS 6
static const uint8_t prismanta_trigger_pairs[PRISMANTA_TRIGGER_KEYS][2] = {
    { PRISMANTA_TRIGGER_FN1_CLICK, PRISMANTA_TRIGGER_FN1_HOLD },
    { PRISMANTA_TRIGGER_FN2_CLICK, PRISMANTA_TRIGGER_FN2_HOLD },
    { PRISMANTA_TRIGGER_FN3_CLICK, PRISMANTA_TRIGGER_FN3_HOLD },
    { PRISMANTA_TRIGGER_FN4_CLICK, PRISMANTA_TRIGGER_FN4_HOLD },
    { PRISMANTA_TRIGGER_MENU_CLICK, PRISMANTA_TRIGGER_MENU_HOLD },
    { PRISMANTA_TRIGGER_DISP_CLICK, PRISMANTA_TRIGGER_DISP_HOLD },
};

static inline uint8_t prismanta_trigger_index(uint8_t mode) {
    for (uint8_t i = 0; i < PRISMANTA_TRIGGER_KEYS; i++) {
        if (prismanta_trigger_pairs[i][0] == mode || prismanta_trigger_pairs[i][1] == mode) return i;
    }
    return 3u; /* Fn4 */
}

typedef enum {
    PRISMANTA_ACCENT_AMBER = 0,
    PRISMANTA_ACCENT_RED   = 1,
    PRISMANTA_ACCENT_TEAL  = 2,
    PRISMANTA_ACCENT_MONO  = 3,
    PRISMANTA_ACCENT_COUNT = 4,
} prismanta_accent_t;

/* Firmware-update check policy when the menu opens. Stored in layout byte 22. */
typedef enum {
    PRISMANTA_UPDATE_PROMPT = 0,
    PRISMANTA_UPDATE_OFF    = 1,
    PRISMANTA_UPDATE_AUTO   = 2,
    PRISMANTA_UPDATE_ON_MENU = 3,
    PRISMANTA_UPDATE_COUNT  = 4,
} prismanta_update_mode_t;

/* Layout byte 19, bits 2–3. Zero is the default for existing cards. */
typedef enum {
    PRISMANTA_TRANSPARENCY_MEDIUM,
    PRISMANTA_TRANSPARENCY_LOW,
    PRISMANTA_TRANSPARENCY_HIGH,
    PRISMANTA_TRANSPARENCY_COUNT
} prismanta_transparency_t;

enum { PRISMANTA_OPEN_LAST, PRISMANTA_OPEN_HOME, PRISMANTA_OPEN_FILMS, PRISMANTA_OPEN_LUTS };
enum { PRISMANTA_INFO_BRIEF, PRISMANTA_INFO_ALWAYS, PRISMANTA_INFO_OFF };
enum { PRISMANTA_BOOT_FULL, PRISMANTA_BOOT_BRIEF, PRISMANTA_BOOT_OFF };

typedef struct {
    const prismanta_hal_t *hal;
    /* Attached NLUT pack (caller-owned static/FARPOOL buffer; zero heap). */
    union {
        const uint8_t *lut_pack_data;
        struct prismanta_library *library; /* Tagged by lut_rec_size == 0 */
    };
    uint32_t lut_pack_len;
    uint32_t elapsed_ms;

    uint16_t lut_count;
    uint16_t lut_rec_size;

    /* Active resource and shelf positions. */
    uint16_t lut_index;         /* 0 = BYPASS, 1..lut_count = active pack record + 1 */
    uint16_t last_lut_index;    /* Last non-zero resource in the card layout */
    uint16_t film_cursor;       /* Film shelf selection: 0 = original, 1..lut_count = film */
    uint16_t lut_cursor;        /* Quick LUT card, 0 = No LUT */

    /* UI navigation state. */
    uint8_t menu_open;
    uint8_t lang_id;            /* 0 = ZH, 1 = EN */
    uint8_t tab_index;          /* prismanta_tab_t */
    uint8_t row_index;          /* 0 = tab strip, 1..N = panel row */

    /* Real-time grading parameters (applied in Live View). */
    uint8_t lut_strength;       /* 0..100 */
    int8_t wb_warm;             /* -12..+12 (cool..warm) */
    int8_t wb_tint;             /* -12..+12 (green..magenta) */
    int8_t contrast;            /* -20..+20 */
    int8_t shadows, highlights; /* -3..+3, zero preserves the original curve */
    uint8_t diffusion, halation;

    uint8_t grain_level;        /* Native JPEG selector only. */

    /* Framing guides & body prefs. */
    uint8_t guide_mode;         /* prismanta_guide_t */
    uint8_t guide_dim;          /* 0..3 -> 0%, 35%, 60%, 85% */
    uint8_t guide_safe;         /* 0 = OFF, 1 = 90%, 2 = 80% */
    uint8_t trigger_mode;       /* prismanta_trigger_mode_t */
    uint8_t accent_mode;        /* prismanta_accent_t */
    uint8_t update_mode;        /* prismanta_update_mode_t */
    /* Session navigation, never serialized with the camera preferences. */
    uint8_t pref_row : 5;       /* One-based, zero until Settings is visited. */
    uint8_t pref_focus : 2;
    bool tune_top : 1;

    uint16_t previous;          /* Selection on entry to the shooting menu. */
    uint16_t display_ms;        /* Picker idle timeout or brief live-view label. */
    uint8_t original[7];        /* Tuning or preferences before editing. */
    bool native_log : 1;
    bool texture_unavailable : 1;
    bool home : 1;
    bool auto_apply : 1;
    uint8_t half_shutter_exit : 2; /* 0 keep, 1 exit, 2 hide */
    uint8_t transparency : 2;  /* prismanta_transparency_t */
    uint8_t tune_first : 4;     /* First visible parameter, zero based. */
    uint8_t tune_row : 4;       /* Last selected parameter in Tune (1-based). */
    bool peek_mode : 1;         /* Full-bleed DISP peek */
    bool grain_unavailable : 1; /* Preserve saved values if the target cannot apply grain. */
    bool update_available : 1;  /* Target found a valid pending update marker. */
    bool reload_requested : 1;  /* Target must perform the controlled self-reload. */
    uint8_t hide_after : 2;
    uint8_t effect_info : 2;
    uint8_t open_page : 2;
    uint8_t boot_notice : 2;
    bool large_text : 1;
    bool temporary_tune : 1;
    uint8_t focus : 2;
    bool pref_help : 1;         /* DISP, only while browsing camera settings. */
    bool film_top : 1;
    bool lut_top : 1;
    bool comparing : 1;         /* Fn3 held, never persisted. */
    bool efc_unlock : 1;        /* Unlock EFC shutter for 3rd-party electronic lenses. */
    bool collapsed : 1;
} prismanta_app_t;

/* Small read-only overlay shared by the LCD task and the simulator. */
#define PRISMANTA_INFO_WIDTH 320u
#define PRISMANTA_INFO_HEIGHT 34u
#define PRISMANTA_INFO_X 24u
#define PRISMANTA_INFO_Y 92u
bool prismanta_info_visible(const prismanta_app_t *app);
bool prismanta_draw_info(const prismanta_app_t *app, uint8_t *rgba, size_t capacity);
uint32_t prismanta_redraw_ms(const prismanta_app_t *app);
uint32_t prismanta_ready_ms(const prismanta_app_t *app);

/* The opaque borders can be replaced without reconstructing the canisters.
 * All coordinates and colors come from the same layout as the full painter. */
#define PRISMANTA_FILM_COLUMNS 6
typedef struct {
    uint32_t id, rgb;
    uint16_t x;
} prismanta_film_card_t;

typedef struct {
    prismanta_film_card_t cards[PRISMANTA_FILM_COLUMNS];
    uint16_t first, y, width, height;
    uint8_t count, thickness, accent, lang, guide, dim, safe, group, opacity, favorites;
} prismanta_film_strip_t;

bool prismanta_film_strip(const prismanta_app_t *app, prismanta_film_strip_t *strip);
bool prismanta_draw_ready(uint8_t *rgba, size_t capacity, uint8_t lang);

/* Renderer owner only, between frames. Each slot starts with a fallback. */
#define PRISMANTA_FONT_PX 24u
uint16_t prismanta_font_code(size_t index);
bool prismanta_font_replace(size_t index, const uint8_t *mask, size_t capacity, uint16_t side);

void prismanta_app_init(prismanta_app_t *app, const prismanta_hal_t *hal);

/* Attach an already-loaded NLUT/NOVALUTS.BIN buffer without copying. */
int prismanta_app_attach_lut_pack(prismanta_app_t *app, const uint8_t *data, size_t len);

/* Load an NLUT/NOVALUTS.BIN pack via hal->file_read into caller-provided buffer. */
int prismanta_app_load_lut_pack(prismanta_app_t *app, const char *path, uint8_t *buf, size_t cap);

void prismanta_app_set_hud(prismanta_app_t *app, uint8_t guide_mode, uint8_t dim_level, uint8_t safe_on);
int prismanta_app_is_lut_active(const prismanta_app_t *app);

/* Photo Style auto-switch poll. The target calls this once per UI iteration
 * (never while recording); the simulator calls it once per rendered frame.
 * Reads the active resource's base-style tag and switches/restores the body
 * style bytes through the HAL. Safe to call with any HAL (NULL members are
 * treated as "no auto-switch support"). */
void prismanta_app_update_photo_style(prismanta_app_t *app);
/* Advance the OSD clock without rendering the scene. Returns true when
 * an expired notification needs a full menu repaint. */
bool prismanta_app_advance_time(prismanta_app_t *app, uint32_t dt_ms);
uint32_t prismanta_app_notice_ms(const prismanta_app_t *app);

void prismanta_app_close_menu(prismanta_app_t *app);
void prismanta_app_cancel_menu(prismanta_app_t *app);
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
void prismanta_app_render_scene(prismanta_app_t *app, uint32_t dt_ms, const uint8_t *bg_rgba,
                                prismanta_fb_t *fb);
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
