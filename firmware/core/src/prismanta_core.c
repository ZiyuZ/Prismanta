#include "prismanta_core.h"
#include "prismanta_library.h"
#include "prismanta_ui_font.h"

_Static_assert(sizeof(prismanta_app_t) <= 72u, "prismanta_app_t must stay <= 72 bytes");

/* Photo Style auto-switch session state. Lives outside prismanta_app_t (hard
 * 72-byte invariant) as a single-owner file static, mirroring the renderer's
 * static preview table. The owner pointer binds the session to the live app;
 * a different app calling in resets the session instead of inheriting another
 * app's switch. */
typedef struct {
    prismanta_app_t *owner;
    uint8_t tag_active;   /* tag we switched the body for, 0 = none */
    uint8_t saved_s;      /* body style bytes captured before our switch */
    uint8_t saved_c;
    uint8_t conflict;     /* body bytes diverged while we were active */
    bool kept_log;        /* body already supplied Log; never take over this selection */
    uint8_t warned_tag;   /* last unsupported tag notified, 0 = none */
    uint8_t notify_id;    /* PM_NOTIFY_*, 0 = no notification */
    uint8_t notify_tag;   /* tag the current notification refers to */
    uint16_t notify_ms;   /* remaining notification display time */
} pm_style_session_t;

static pm_style_session_t g_style;

static void pm_zero_style(void) {
    uint8_t *p = (uint8_t *)&g_style;
    for (size_t i = 0u; i < sizeof(g_style); ++i) {
        p[i] = 0u;
    }
}

enum {
    PM_NOTIFY_NONE = 0,
    PM_NOTIFY_SWITCHED,
    PM_NOTIFY_APPROX,
    PM_NOTIFY_RESTORED,
    PM_NOTIFY_CONFLICT,
    PM_NOTIFY_UNSUPPORTED,
};

/* =========================================================================
 * Static layout constants for 960x640 G100D OSD (Q.MENU-style overlay)
 * ========================================================================= */

/* The two edge bands frame the live image. Only the lower status line
 * and the two selection borders change when moving within a film page. */
#define STATUS_Y       ((int)PRISMANTA_STATUS_Y)
#define STATUS_H       (640 - STATUS_Y)
#define STATUS_BACK_X  822
#define STATUS_BACK_W  132
#define STATUS_PEEK_W  156
#define STATUS_TUNE_X  514
#define STATUS_TUNE_W  152
#define STATUS_HELP_X  (STATUS_TUNE_X - STATUS_TUNE_W)
#define STATUS_PEEK_X  (STATUS_BACK_X - STATUS_PEEK_W)
#define TAB_BAR_Y      5
#define TAB_BAR_H      52
#define HEADER_H       66
#define CONTENT_X      36
#define CONTENT_Y      411
#define CONTENT_W      888
#define CONTENT_H      144

/* Shared film and quick LUT shelf */
#define FILM_CARD_H    138
#define CARD_ART_Y     (FILM_SHELF_Y + 6)
#define CARD_ART_H     68
#define CARD_TITLE_Y   (CARD_ART_Y + CARD_ART_H + 4)
#define LUT_STRIP_H    24
#define FILM_CARD_GAP  6
#define FILM_SHELF_W   870
#define FILM_SHELF_X   (CONTENT_X + (CONTENT_W - FILM_SHELF_W) / 2)
static int pm_columns(const prismanta_app_t *a) { return a->large_text ? 5 : PRISMANTA_FILM_COLUMNS; }
static int pm_card_w(const prismanta_app_t *a) { return a->large_text ? 169 : 140; }
#define FILM_SHELF_Y   (CONTENT_Y + 3)



/* PREFS */
enum { PREF_KEY, PREF_PRESS, PREF_SHUTTER, PREF_OPEN,
       PREF_TRANSPARENCY, PREF_HIDE, PREF_INFO, PREF_SIZE,
       PREF_SEPARATE, PREF_TUNE, PREF_RESTORE,
       PREF_EFC, PREF_LIMIT, PREF_GATE, PREF_SCAN, PREF_HZ,
       PREF_BOOT, PREF_UPDATE, PREF_RELOAD,
       PREF_RATIO,
       PREF_STAMP, PREF_FONT, PREF_ORDER, PREF_STAMP_SIZE, PREF_CORNER, PREFS_ROWS };
_Static_assert(PREFS_ROWS <= 31, "Settings position must fit pref_row");

/* Neutral darkroom palette */
#define COL_TEXT_R     245u
#define COL_TEXT_G     245u
#define COL_TEXT_B     247u

#define COL_MUTED_R    190u
#define COL_MUTED_G    194u
#define COL_MUTED_B    202u

#define COL_DIM_R      104u
#define COL_DIM_G      108u
#define COL_DIM_B      120u

#define COL_GREEN_R    74u
#define COL_GREEN_G    222u
#define COL_GREEN_B    128u

#define COL_GLASS_R    12u
#define COL_GLASS_G    13u
#define COL_GLASS_B    17u

#define COL_CARD_R     22u
#define COL_CARD_G     24u
#define COL_CARD_B     30u

#define COL_SEL_R      34u
#define COL_SEL_G      38u
#define COL_SEL_B      47u

/* =========================================================================
 * Freestanding mini-helpers (zero libc, zero heap, zero mutable globals)
 * ========================================================================= */

static const char *pm_tr(uint8_t lang_id, const char *zh, const char *en) {
    return (lang_id == 0u) ? zh : en;
}

static size_t pm_strlen(const char *s) {
    size_t n = 0u;
    if (s == NULL) {
        return 0u;
    }
    while (s[n] != '\0') {
        ++n;
    }
    return n;
}

static char pm_ascii_lower(char c) {
    if (c >= 'A' && c <= 'Z') {
        return (char)(c + 32);
    }
    return c;
}

static int pm_str_contains_ci(const char *hay, const char *needle) {
    if (hay == NULL || needle == NULL || needle[0] == '\0') {
        return 0;
    }
    for (size_t i = 0u; hay[i] != '\0'; ++i) {
        size_t j = 0u;
        while (needle[j] != '\0' && hay[i + j] != '\0' &&
               pm_ascii_lower(hay[i + j]) == pm_ascii_lower(needle[j])) {
            ++j;
        }
        if (needle[j] == '\0') {
            return 1;
        }
    }
    return 0;
}

static uint32_t pm_u32_to_str(uint32_t val, char *dst, size_t cap) {
    char tmp[12];
    uint32_t len = 0u;
    if (dst == NULL || cap < 2u) {
        return 0u;
    }
    if (val == 0u) {
        dst[0] = '0';
        dst[1] = '\0';
        return 1u;
    }
    while (val > 0u && len < (uint32_t)sizeof(tmp)) {
        tmp[len++] = (char)('0' + (val % 10u));
        val /= 10u;
    }
    uint32_t out = 0u;
    while (len > 0u && (size_t)(out + 1u) < cap) {
        dst[out++] = tmp[--len];
    }
    dst[out] = '\0';
    return out;
}

static uint32_t pm_i32_to_str_signed(int32_t val, char *dst, size_t cap) {
    if (dst == NULL || cap < 3u) {
        return 0u;
    }
    if (val == 0) {
        dst[0] = '0';
        dst[1] = '\0';
        return 1u;
    }
    if (val > 0) {
        dst[0] = '+';
        return 1u + pm_u32_to_str((uint32_t)val, dst + 1, cap - 1u);
    }
    dst[0] = '-';
    return 1u + pm_u32_to_str((uint32_t)(-val), dst + 1, cap - 1u);
}

static void pm_zero_app(prismanta_app_t *app) {
    uint8_t *p = (uint8_t *)app;
    for (size_t i = 0u; i < sizeof(*app); ++i) {
        p[i] = 0u;
    }
}

static int32_t pm_clamp_i32(int32_t v, int32_t lo, int32_t hi) {
    if (v < lo) {
        return lo;
    }
    if (v > hi) {
        return hi;
    }
    return v;
}

#include "prismanta_stamp.h"
#include "stamp.inc"

static uint8_t pm_clamp_u8(int32_t v) {
    if (v < 0) {
        return 0u;
    }
    if (v > 255) {
        return 255u;
    }
    return (uint8_t)v;
}

static uint16_t pm_read_le16(const uint8_t *p) {
    return (uint16_t)((uint16_t)p[0] | (uint16_t)((uint16_t)p[1] << 8u));
}

static void pm_str_copy(char *dst, size_t cap, const char *src) {
    size_t i = 0u;
    if (dst == NULL || cap == 0u) {
        return;
    }
    if (src != NULL) {
        while (src[i] != '\0' && i + 1u < cap) {
            dst[i] = src[i];
            ++i;
        }
    }
    dst[i] = '\0';
}

static void pm_str_append(char *dst, size_t cap, const char *src) {
    const size_t n = pm_strlen(dst);
    if (n < cap) {
        pm_str_copy(dst + n, cap - n, src);
    }
}

/* =========================================================================
 * Dynamic Accent Theme (Amber / Leica Red / Teal / Mono)
 * ========================================================================= */

typedef struct {
    uint8_t r;
    uint8_t g;
    uint8_t b;
    uint8_t fg_r;
    uint8_t fg_g;
    uint8_t fg_b;
} pm_theme_t;

static pm_theme_t pm_get_theme(uint8_t accent_mode) {
    static const pm_theme_t THEMES[PRISMANTA_ACCENT_COUNT] = {
        {255u, 191u,   0u,  12u,  12u,  12u}, /* Q.MENU yellow */
        {236u,  54u,  60u, 252u, 252u, 254u}, /* Leica Red */
        { 56u, 189u, 182u,  10u,  22u,  22u}, /* Teal */
        {232u, 235u, 240u,  16u,  17u,  20u}, /* Mono */
    };
    return THEMES[accent_mode < PRISMANTA_ACCENT_COUNT ? accent_mode : 0u];
}

/* =========================================================================
 * Software framebuffer drawing primitives (bounds-checked, alpha-blended)
 * ========================================================================= */

/* first/end clip the physical storage without changing layout coordinates. */
typedef struct {
    uint16_t width, height;
    uint8_t *rgba;
    int32_t first, end;
    bool text_shadow, large;
} pm_layer_t;

static inline void pm_blend_px(
    pm_layer_t *fb,
    int32_t x,
    int32_t y,
    uint8_t r,
    uint8_t g,
    uint8_t b,
    uint8_t a
) {
    if (x < 0 || y < fb->first || x >= (int32_t)fb->width || y >= fb->end || a == 0u) {
        return;
    }
    const size_t idx = ((size_t)(y - fb->first) * (size_t)fb->width + (size_t)x) * 4u;
    uint8_t *px = &fb->rgba[idx];
    if (a == 255u) {
        px[0] = r;
        px[1] = g;
        px[2] = b;
        px[3] = 255u;
        return;
    }
    const uint32_t inv = (uint32_t)(255u - a);
    px[0] = (uint8_t)(((uint32_t)r * a + (uint32_t)px[0] * inv + 127u) / 255u);
    px[1] = (uint8_t)(((uint32_t)g * a + (uint32_t)px[1] * inv + 127u) / 255u);
    px[2] = (uint8_t)(((uint32_t)b * a + (uint32_t)px[2] * inv + 127u) / 255u);
    px[3] = (uint8_t)((uint32_t)a + ((uint32_t)px[3] * inv + 127u) / 255u);
}

static void pm_fill_rect(
    pm_layer_t *fb,
    int32_t x,
    int32_t y,
    int32_t w,
    int32_t h,
    uint8_t r,
    uint8_t g,
    uint8_t b,
    uint8_t a
) {
    const int32_t x0 = pm_clamp_i32(x, 0, (int32_t)fb->width);
    const int32_t y0 = pm_clamp_i32(y, fb->first, fb->end);
    const int32_t x1 = pm_clamp_i32(x + w, 0, (int32_t)fb->width);
    const int32_t y1 = pm_clamp_i32(y + h, fb->first, fb->end);
    if (x0 >= x1 || y0 >= y1 || a == 0u) {
        return;
    }
    if (a == 255u) {
        for (int32_t yy = y0; yy < y1; ++yy) {
            uint8_t *row = &fb->rgba[((size_t)(yy - fb->first) * (size_t)fb->width + (size_t)x0) * 4u];
            for (int32_t xx = x0; xx < x1; ++xx) {
                row[0] = r;
                row[1] = g;
                row[2] = b;
                row[3] = 255u;
                row += 4;
            }
        }
        return;
    }
    const uint32_t inv = (uint32_t)(255u - a);
    const uint32_t ra = (uint32_t)r * a + 127u;
    const uint32_t ga = (uint32_t)g * a + 127u;
    const uint32_t ba = (uint32_t)b * a + 127u;
    for (int32_t yy = y0; yy < y1; ++yy) {
        uint8_t *row = &fb->rgba[((size_t)(yy - fb->first) * (size_t)fb->width + (size_t)x0) * 4u];
        for (int32_t xx = x0; xx < x1; ++xx) {
            row[0] = (uint8_t)((ra + (uint32_t)row[0] * inv) / 255u);
            row[1] = (uint8_t)((ga + (uint32_t)row[1] * inv) / 255u);
            row[2] = (uint8_t)((ba + (uint32_t)row[2] * inv) / 255u);
            row[3] = (uint8_t)((uint32_t)a + ((uint32_t)row[3] * inv + 127u) / 255u);
            row += 4;
        }
    }
}

static int pm_in_rounded_rect(int32_t dx, int32_t dy, int32_t w, int32_t h, int32_t rad) {
    if (rad <= 0) {
        return 1;
    }
    int32_t cx = 0;
    int32_t cy = 0;
    int check = 0;
    if (dx < rad && dy < rad) {
        cx = rad - 1;
        cy = rad - 1;
        check = 1;
    } else if (dx >= w - rad && dy < rad) {
        cx = w - rad;
        cy = rad - 1;
        check = 1;
    } else if (dx < rad && dy >= h - rad) {
        cx = rad - 1;
        cy = h - rad;
        check = 1;
    } else if (dx >= w - rad && dy >= h - rad) {
        cx = w - rad;
        cy = h - rad;
        check = 1;
    }
    if (!check) {
        return 1;
    }
    const int32_t ox = dx - cx;
    const int32_t oy = dy - cy;
    return (ox * ox + oy * oy) <= (rad * rad);
}

static void pm_fill_rounded_rect(
    pm_layer_t *fb,
    int32_t x,
    int32_t y,
    int32_t w,
    int32_t h,
    int32_t rad,
    uint8_t r,
    uint8_t g,
    uint8_t b,
    uint8_t a
) {
    if (w <= 0 || h <= 0 || a == 0u) {
        return;
    }
    if (rad * 2 > w) {
        rad = w / 2;
    }
    if (rad * 2 > h) {
        rad = h / 2;
    }
    for (int32_t dy = pm_clamp_i32(fb->first - y, 0, h); dy < h && y + dy < fb->end; ++dy) {
        if (dy >= rad && dy < h - rad) {
            pm_fill_rect(fb, x, y + dy, w, 1, r, g, b, a);
        } else {
            int32_t lx = 0;
            while (lx < rad && !pm_in_rounded_rect(lx, dy, w, h, rad)) {
                ++lx;
            }
            pm_fill_rect(fb, x + lx, y + dy, w - lx * 2, 1, r, g, b, a);
        }
    }
}

static void pm_stroke_rect(
    pm_layer_t *fb,
    int32_t x,
    int32_t y,
    int32_t w,
    int32_t h,
    int32_t t,
    uint8_t r,
    uint8_t g,
    uint8_t b,
    uint8_t a
) {
    if (w <= 0 || h <= 0 || t <= 0) {
        return;
    }
    pm_fill_rect(fb, x, y, w, t, r, g, b, a);
    pm_fill_rect(fb, x, y + h - t, w, t, r, g, b, a);
    pm_fill_rect(fb, x, y + t, t, h - t * 2, r, g, b, a);
    pm_fill_rect(fb, x + w - t, y + t, t, h - t * 2, r, g, b, a);
}

static void pm_stroke_rect_dashed(
    pm_layer_t *fb,
    int32_t x,
    int32_t y,
    int32_t w,
    int32_t h,
    int32_t dash,
    int32_t gap,
    uint8_t r,
    uint8_t g,
    uint8_t b,
    uint8_t a
) {
    const int32_t step = dash + gap;
    if (w <= 0 || h <= 0 || step <= 0) {
        return;
    }
    for (int32_t dx = 0; dx < w; dx += step) {
        const int32_t seg = (dx + dash <= w) ? dash : (w - dx);
        pm_fill_rect(fb, x + dx, y, seg, 1, r, g, b, a);
        pm_fill_rect(fb, x + dx, y + h - 1, seg, 1, r, g, b, a);
    }
    for (int32_t dy = 0; dy < h; dy += step) {
        const int32_t seg = (dy + dash <= h) ? dash : (h - dy);
        pm_fill_rect(fb, x, y + dy, 1, seg, r, g, b, a);
        pm_fill_rect(fb, x + w - 1, y + dy, 1, seg, r, g, b, a);
    }
}

static void pm_stroke_rounded_rect(
    pm_layer_t *fb,
    int32_t x,
    int32_t y,
    int32_t w,
    int32_t h,
    int32_t rad,
    uint8_t r,
    uint8_t g,
    uint8_t b,
    uint8_t a
) {
    if (w <= 2 || h <= 2 || a == 0u) {
        return;
    }
    if (rad * 2 > w) {
        rad = w / 2;
    }
    if (rad * 2 > h) {
        rad = h / 2;
    }
    for (int32_t dy = pm_clamp_i32(fb->first - y, 0, h); dy < h && y + dy < fb->end; ++dy) {
        int32_t lx = 0;
        while (lx < rad && !pm_in_rounded_rect(lx, dy, w, h, rad)) {
            ++lx;
        }
        if (dy == 0 || dy == h - 1) {
            pm_fill_rect(fb, x + lx, y + dy, w - lx * 2, 1, r, g, b, a);
        } else {
            pm_blend_px(fb, x + lx, y + dy, r, g, b, a);
            pm_blend_px(fb, x + w - 1 - lx, y + dy, r, g, b, a);
        }
    }
}

/* =========================================================================
 * UTF-8 decoding and coverage lookup (zero heap, zero .bss)
 * ========================================================================= */

static uint32_t pm_utf8_next(const char **cursor) {
    const uint8_t *p = (const uint8_t *)(*cursor);
    if (p == NULL || p[0] == 0u) {
        return 0u;
    }
    const uint8_t b0 = p[0];
    if (b0 < 0x80u) {
        *cursor = (const char *)(p + 1);
        return (uint32_t)b0;
    }
    if ((b0 & 0xE0u) == 0xC0u && (p[1] & 0xC0u) == 0x80u) {
        const uint32_t cp = (((uint32_t)(b0 & 0x1Fu)) << 6u) | (uint32_t)(p[1] & 0x3Fu);
        *cursor = (const char *)(p + 2);
        return cp;
    }
    if ((b0 & 0xF0u) == 0xE0u && (p[1] & 0xC0u) == 0x80u && (p[2] & 0xC0u) == 0x80u) {
        const uint32_t cp =
            (((uint32_t)(b0 & 0x0Fu)) << 12u) |
            (((uint32_t)(p[1] & 0x3Fu)) << 6u) |
            (uint32_t)(p[2] & 0x3Fu);
        *cursor = (const char *)(p + 3);
        return cp;
    }
    if ((b0 & 0xF8u) == 0xF0u && (p[1] & 0xC0u) == 0x80u &&
        (p[2] & 0xC0u) == 0x80u && (p[3] & 0xC0u) == 0x80u) {
        const uint32_t cp =
            (((uint32_t)(b0 & 0x07u)) << 18u) |
            (((uint32_t)(p[1] & 0x3Fu)) << 12u) |
            (((uint32_t)(p[2] & 0x3Fu)) << 6u) |
            (uint32_t)(p[3] & 0x3Fu);
        *cursor = (const char *)(p + 4);
        return cp;
    }
    *cursor = (const char *)(p + 1);
    return (uint32_t)'?';
}

#define PM_GLYPH_COUNT (sizeof(PM_GLYPHS) / sizeof(PM_GLYPHS[0]))
_Static_assert(sizeof(PM_COVERAGE) / sizeof(PM_COVERAGE[0]) == PM_GLYPH_COUNT, "font index");
_Static_assert(sizeof(PM_FONT_ORDER) / sizeof(PM_FONT_ORDER[0]) == PM_GLYPH_COUNT, "font order");
_Static_assert(sizeof(PM_COVERAGE[0]) * 2u >= PRISMANTA_FONT_PX * PRISMANTA_FONT_PX, "font slot");

uint16_t prismanta_font_code(size_t index) {
    return index < PM_GLYPH_COUNT ? PM_GLYPHS[PM_FONT_ORDER[index]].code : 0u;
}

/* Accept one unpacked coverage mask. Validate before touching either the
 * metrics or the bitmap so an empty or oversized response preserves both. */
bool prismanta_font_replace(size_t index, const uint8_t *mask, size_t capacity, uint16_t side) {
    if (!mask || !side || side > 64u || capacity < (size_t)side * side ||
        index >= PM_GLYPH_COUNT || prismanta_font_code(index) == ' ') return false;
    index = PM_FONT_ORDER[index];
    unsigned left = side, top = side, right = 0u, bottom = 0u;
    for (unsigned y = 0; y < side; ++y) {
        for (unsigned x = 0; x < side; ++x) {
            if (!(mask[y * side + x] & 15u)) continue;
            if (x < left) left = x;
            if (y < top) top = y;
            if (x >= right) right = x + 1u;
            if (y >= bottom) bottom = y + 1u;
        }
    }
    if (!right || right > PRISMANTA_FONT_PX + 1u || bottom > PRISMANTA_FONT_PX + 3u ||
        right - left > PRISMANTA_FONT_PX || bottom - top > PRISMANTA_FONT_PX) return false;
    uint8_t *dst = PM_COVERAGE[index];
    unsigned pos = 0;
    for (unsigned y = top; y < bottom; ++y) {
        for (unsigned x = left; x < right; ++x, ++pos) {
            const uint8_t v = mask[y * side + x] & 15u;
            if (pos & 1u) dst[pos / 2u] |= v;
            else dst[pos / 2u] = (uint8_t)(v << 4);
        }
    }
    pm_glyph_t *gl = &PM_GLYPHS[index];
    gl->left = (int8_t)left;
    gl->top = (int8_t)((int)PRISMANTA_FONT_PX - 3 - (int)top);
    gl->width = (uint8_t)(right - left);
    gl->height = (uint8_t)(bottom - top);
    gl->advance = gl->code >= 0x3000u ? PRISMANTA_FONT_PX : (uint8_t)(right + 2u);
    return true;
}

/* Printable ASCII is contiguous. The remaining subset is sorted by codepoint. */
static const pm_glyph_t *pm_glyph(uint32_t cp) {
    if (cp >= 32u && cp <= 126u) return &PM_GLYPHS[cp - 32u];
    size_t lo = 95u, hi = sizeof(PM_GLYPHS) / sizeof(PM_GLYPHS[0]);
    while (lo < hi) {
        const size_t mid = (lo + hi) / 2u;
        if (PM_GLYPHS[mid].code == cp) return &PM_GLYPHS[mid];
        if (PM_GLYPHS[mid].code < cp) lo = mid + 1u;
        else hi = mid;
    }
    return &PM_GLYPHS['?' - 32];
}

static int32_t pm_advance(uint32_t cp, int32_t bold) {
    return pm_glyph(cp)->advance + bold;
}

static int32_t pm_text_w_ex(const char *text, int32_t bold, int32_t tracking) {
    if (!text) return 0;
    int32_t total = 0;
    uint32_t cp;
    while ((cp = pm_utf8_next(&text)) != 0u)
        total += pm_advance(cp, bold) + tracking;
    return total ? total - tracking - 1 : 0;
}

static int32_t pm_text_w(const char *text, int32_t bold) {
    return pm_text_w_ex(text, bold, 0);
}

/* Paint the shadow ahead of the ink in the same glyph pass. Include the
 * preceding source row so the shadow crosses LCD strip boundaries. */
static inline void pm_text_pixel(pm_layer_t *fb, int x, int y,
                                 uint8_t r, uint8_t g, uint8_t b, uint8_t a) {
    if (fb->text_shadow && (r > 128u || g > 128u || b > 128u))
        pm_blend_px(fb, x+1, y+1, 0, 0, 0, (uint8_t)(a * 3u / 4u));
    pm_blend_px(fb, x, y, r, g, b, a);
}

static void pm_draw_text_ex(
    pm_layer_t *fb,
    int32_t x,
    int32_t y,
    const char *text,
    int32_t bold,
    int32_t tracking,
    uint8_t r,
    uint8_t g,
    uint8_t b,
    uint8_t a
) {
    const int first = fb->first - fb->text_shadow;
    if (!text || !a || y - 12 >= fb->end || y + 24 <= first) return;
    uint32_t cp;
    while ((cp = pm_utf8_next(&text)) != 0u) {
        const pm_glyph_t *gl = pm_glyph(cp);
        const uint8_t *mask = PM_COVERAGE[gl - PM_GLYPHS];
        const int32_t top = y + 14 - gl->top;
        const int32_t left = x + gl->left;
        for (int32_t row = pm_clamp_i32(first - top, 0, gl->height);
             row < gl->height && top + row < fb->end; ++row) {
            uint32_t pos = (uint32_t)row * gl->width;
            uint32_t prev = 0;
            for (int32_t col = 0; col < gl->width + bold; ++col, ++pos) {
                const uint32_t bits = col < gl->width ? mask[pos / 2u] : 0u;
                const uint32_t value = (pos & 1u) ? bits & 15u : bits >> 4;
                const uint32_t coverage = bold && prev > value ? prev : value;
                prev = value;
                if (coverage) pm_text_pixel(fb, left + col, top + row, r, g, b,
                                          (uint8_t)((coverage * a + 7u) / 15u));
            }
        }
        x += gl->advance + bold + tracking;
    }
}

static void pm_draw_text(
    pm_layer_t *fb,
    int32_t x,
    int32_t y,
    const char *text,
    int32_t bold,
    uint8_t r,
    uint8_t g,
    uint8_t b,
    uint8_t a
) {
    pm_draw_text_ex(fb, x, y, text, bold, 0, r, g, b, a);
}

static void pm_draw_text_center(
    pm_layer_t *fb,
    int32_t box_x,
    int32_t box_y,
    int32_t box_w,
    int32_t box_h,
    const char *text,
    int32_t bold,
    uint8_t r,
    uint8_t g,
    uint8_t b,
    uint8_t a
) {
    const int32_t tw = pm_text_w(text, bold);
    pm_draw_text(fb, box_x + (box_w - tw) / 2, box_y + (box_h - 10) / 2, text, bold, r, g, b, a);
}

/* =========================================================================
 * Crisp Geometric Icons (vector/pixel-exact, zero heap)
 * ========================================================================= */

static void pm_chevron(pm_layer_t *fb, int x, int y, int dir, bool accent) {
    if (fb->first > y+10 || fb->end <= y-10) return;
    const uint8_t g = accent ? 191u : 255u, b = accent ? 0u : 255u;
    for (int i = -10; i <= 10; ++i) {
        const int dx = 5 - (i < 0 ? -i : i);
        const int left = x + dir*dx - 2;
        pm_fill_rect(fb, left, y+i, 4, 1, 255,g,b,255);
        pm_blend_px(fb, left-1,y+i,255,g,b,76);
        pm_blend_px(fb, left+4,y+i,255,g,b,76);
    }
}

/* =========================================================================
 * Built-in neutral studio chart & exact 9x9x9 YCbCr 6-bit LUT math
 * ========================================================================= */

static const uint8_t PM_LUT9_K[256] = {
    0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,
    1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,
    2,2,2,2,2,2,2,2,2,2,2,2,2,2,2,2,2,2,2,2,2,2,2,2,2,2,2,2,2,2,2,2,
    3,3,3,3,3,3,3,3,3,3,3,3,3,3,3,3,3,3,3,3,3,3,3,3,3,3,3,3,3,3,3,3,
    4,4,4,4,4,4,4,4,4,4,4,4,4,4,4,4,4,4,4,4,4,4,4,4,4,4,4,4,4,4,4,4,
    5,5,5,5,5,5,5,5,5,5,5,5,5,5,5,5,5,5,5,5,5,5,5,5,5,5,5,5,5,5,5,5,
    6,6,6,6,6,6,6,6,6,6,6,6,6,6,6,6,6,6,6,6,6,6,6,6,6,6,6,6,6,6,6,6,
    7,7,7,7,7,7,7,7,7,7,7,7,7,7,7,7,7,7,7,7,7,7,7,7,7,7,7,7,7,7,7,7,
};

static const uint16_t PM_LUT9_F[256] = {
      0,  8, 16, 24, 32, 40, 48, 56, 64, 72, 80, 88, 96,104,112,120,
    128,136,144,152,160,168,176,184,192,200,208,216,224,232,240,248,
      0,  8, 16, 24, 32, 40, 48, 56, 64, 72, 80, 88, 96,104,112,120,
    128,136,144,152,160,168,176,184,192,200,208,216,224,232,240,248,
      0,  8, 16, 24, 32, 40, 48, 56, 64, 72, 80, 88, 96,104,112,120,
    128,136,144,152,160,168,176,184,192,200,208,216,224,232,240,248,
      0,  8, 16, 24, 32, 40, 48, 56, 64, 72, 80, 88, 96,104,112,120,
    128,136,144,152,160,168,176,184,192,200,208,216,224,232,240,248,
      0,  8, 16, 24, 32, 40, 48, 56, 64, 72, 80, 88, 96,104,112,120,
    128,136,144,152,160,168,176,184,192,200,208,216,224,232,240,248,
      0,  8, 16, 24, 32, 40, 48, 56, 64, 72, 80, 88, 96,104,112,120,
    128,136,144,152,160,168,176,184,192,200,208,216,224,232,240,248,
      0,  8, 16, 24, 32, 40, 48, 56, 64, 72, 80, 88, 96,104,112,120,
    128,136,144,152,160,168,176,184,192,200,208,216,224,232,240,248,
      0,  8, 16, 24, 33, 41, 49, 57, 66, 74, 82, 90, 99,107,115,123,
    132,140,148,156,165,173,181,189,198,206,214,222,231,239,247,256,
};

static inline int32_t pm_lut9_q8_to_u8(int32_t q8v) {
    int32_t c;
    if (q8v <= (56 << 8)) {
        c = (q8v * 4 + 128) >> 8;
    } else {
        c = 224 + (((q8v - (56 << 8)) * 31) / 7 + 128) / 256;
    }
    return pm_clamp_i32(c, 0, 255);
}

static inline void pm_lut9_apply_rgb(
    const uint8_t *tbl,
    uint8_t r_in,
    uint8_t g_in,
    uint8_t b_in,
    int32_t *out_r,
    int32_t *out_g,
    int32_t *out_b
) {
    const int32_t ri = (int32_t)r_in;
    const int32_t gi = (int32_t)g_in;
    const int32_t bi = (int32_t)b_in;

    const int32_t y_in  = pm_clamp_i32((19595 * ri + 38470 * gi + 7471 * bi + 32768) >> 16, 0, 255);
    const int32_t cb_in = pm_clamp_i32(128 + ((-11059 * ri - 21709 * gi + 32768 * bi) >> 16), 0, 255);
    const int32_t cr_in = pm_clamp_i32(128 + ((32768 * ri - 27439 * gi - 5329 * bi) >> 16), 0, 255);

    const uint32_t ky = PM_LUT9_K[y_in];
    const uint32_t kb = PM_LUT9_K[cb_in];
    const uint32_t kr = PM_LUT9_K[cr_in];

    const int32_t fy = (int32_t)PM_LUT9_F[y_in];
    const int32_t fb = (int32_t)PM_LUT9_F[cb_in];
    const int32_t fr = (int32_t)PM_LUT9_F[cr_in];

    const int32_t fy0 = 256 - fy;
    const int32_t fb0 = 256 - fb;
    const int32_t fr0 = 256 - fr;

    const int32_t w00 = fy0 * fb0;
    const int32_t w01 = fy0 * fb;
    const int32_t w10 = fy  * fb0;
    const int32_t w11 = fy  * fb;

    const int32_t w000 = w00 * fr0;
    const int32_t w001 = w00 * fr;
    const int32_t w010 = w01 * fr0;
    const int32_t w011 = w01 * fr;
    const int32_t w100 = w10 * fr0;
    const int32_t w101 = w10 * fr;
    const int32_t w110 = w11 * fr0;
    const int32_t w111 = w11 * fr;

    const size_t base = ((size_t)ky * 9u + (size_t)kb) * 9u + (size_t)kr;
    const uint8_t *p000 = tbl + base * 3u;
    const uint8_t *p001 = p000 + 3u;
    const uint8_t *p010 = p000 + 27u;
    const uint8_t *p011 = p010 + 3u;
    const uint8_t *p100 = p000 + 243u;
    const uint8_t *p101 = p100 + 3u;
    const uint8_t *p110 = p100 + 27u;
    const uint8_t *p111 = p110 + 3u;

    const int32_t y_acc =
        w000 * (int32_t)p000[0] + w001 * (int32_t)p001[0] +
        w010 * (int32_t)p010[0] + w011 * (int32_t)p011[0] +
        w100 * (int32_t)p100[0] + w101 * (int32_t)p101[0] +
        w110 * (int32_t)p110[0] + w111 * (int32_t)p111[0];
    const int32_t cb_acc =
        w000 * (int32_t)p000[1] + w001 * (int32_t)p001[1] +
        w010 * (int32_t)p010[1] + w011 * (int32_t)p011[1] +
        w100 * (int32_t)p100[1] + w101 * (int32_t)p101[1] +
        w110 * (int32_t)p110[1] + w111 * (int32_t)p111[1];
    const int32_t cr_acc =
        w000 * (int32_t)p000[2] + w001 * (int32_t)p001[2] +
        w010 * (int32_t)p010[2] + w011 * (int32_t)p011[2] +
        w100 * (int32_t)p100[2] + w101 * (int32_t)p101[2] +
        w110 * (int32_t)p110[2] + w111 * (int32_t)p111[2];

    const int32_t y_out  = pm_lut9_q8_to_u8((y_acc + 32768) >> 16);
    const int32_t cb_out = pm_lut9_q8_to_u8((cb_acc + 32768) >> 16) - 128;
    const int32_t cr_out = pm_lut9_q8_to_u8((cr_acc + 32768) >> 16) - 128;

    int32_t ro = pm_clamp_i32(y_out + ((91881 * cr_out) >> 16), 0, 255);
    int32_t go = pm_clamp_i32(y_out - ((22554 * cb_out + 46802 * cr_out) >> 16), 0, 255);
    int32_t bo = pm_clamp_i32(y_out + ((116130 * cb_out) >> 16), 0, 255);

    *out_r = ro;
    *out_g = go;
    *out_b = bo;
}

#include "library.inc"
#include "frame.inc"

static const uint8_t *pm_pack_table(const prismanta_app_t *app, uint16_t idx) {
    if (!app->lut_pack_data || !idx) {
        return NULL;
    }
    const uint32_t rec_idx = (uint32_t)idx - 1u;
    if (rec_idx >= (uint32_t)app->lut_count ||
        app->lut_rec_size < PRISMANTA_NLUT_TBL_OFFSET + PRISMANTA_NLUT_TBL_BYTES) {
        return NULL;
    }
    const size_t off = PRISMANTA_NLUT_HEADER_LEN + (size_t)rec_idx * (size_t)app->lut_rec_size;
    if (off + (size_t)app->lut_rec_size > app->lut_pack_len) {
        return NULL;
    }
    return app->lut_pack_data + off + PRISMANTA_NLUT_TBL_OFFSET;
}

const uint8_t *prismanta_active_table(const prismanta_app_t *app) {
    if (!app || !app->lut_index) return NULL;
    const prismanta_library_t *l = pm_lib(app);
    if (l) return l->cache[l->current]+PRISMANTA_NLUT_HEADER_LEN+PRISMANTA_NLUT_TBL_OFFSET;
    return pm_pack_table(app, app->lut_index);
}

static uint8_t pm_quantize_node(int32_t c) {
    c = pm_clamp_i32(c, 0, 255);
    return (uint8_t)(c <= 224 ? (c + 2) / 4 : 56 + ((c - 224) * 7 + 15) / 31);
}

static int32_t pm_mix_node(int32_t input, int32_t graded, int32_t strength, int32_t contrast) {
    const int32_t mixed = (input - 128) * 100 + (graded - input) * strength;
    return pm_clamp_i32((mixed * (50 + contrast) + 128 * 5000 + 2500) / 5000, 0, 255);
}

static int32_t pm_vlog_code(unsigned value) {
    static const uint8_t curve[] = {32,35,39,45,52,59,65,71,77,83,88,93,97,101,105,109,113,116,119,122,125,128,131,133,136,138,141,143,145,147,149,151,153};
    const unsigned k = value >> 3, t = value & 7u;
    return (int32_t)((curve[k] * (8u - t) + curve[k + 1u] * t + 4u) >> 3);
}

/* Non-Log input only. Match studio/film.sdrToLog at table build time.
 * The inverse Classic 709 ramp corrects luma without changing chroma. */
static void pm_sdr_to_log(uint8_t rgb[3]) {
    static const uint8_t anchors[] = {4,28,80,140,204,242,255};
    const unsigned y = (19595u * rgb[0] + 38470u * rgb[1] + 7471u * rgb[2] + 32768u) >> 16;
    unsigned i = 1u;
    while (y > anchors[i]) ++i;
    const unsigned low = anchors[i - 1u], span = anchors[i] - low;
    const unsigned target = 32u * i + ((y > low ? y - low : 0u) * 32u + span / 2u) / span;
    const int32_t offset = (int32_t)target - pm_vlog_code(y);
    for (unsigned ch = 0; ch < 3u; ++ch)
        rgb[ch] = pm_clamp_u8(pm_vlog_code(rgb[ch]) + offset);
}

/* Integer counterpart of NlutRecord::with_tuning. Rebuild from the original
 * 729 nodes each time. Grain is spatial and cannot be encoded by a 3D LUT. */
const uint8_t *prismanta_output_table(const prismanta_app_t *app, uint8_t *dst, size_t capacity) {
    const uint8_t *src = prismanta_active_table(app);
    if (!src || !app->lut_strength) return NULL;
    const int32_t strength = app->lut_strength, con = app->contrast;
    const int32_t warm = app->wb_warm, tint = app->wb_tint;
    const bool log = !app->native_log && (src - PRISMANTA_NLUT_TBL_OFFSET)[20] == 0x8bu;
    if (strength == 100 && !con && !warm && !tint && !app->shadows && !app->highlights && !log) return src;
    if (!dst || capacity < PRISMANTA_NLUT_TBL_BYTES || dst == src) return NULL;
    // Strength alone is linear in the input grid. Keep out-of-gamut
    // corners intact instead of clipping them through an RGB round trip.
    if (!log && !con && !warm && !tint && !app->shadows && !app->highlights) {
        uint8_t *p = dst;
        static const uint8_t identity[9] = {0,8,16,24,32,40,48,56,63};
        for (unsigned i = 0; i < 729u; ++i) {
            const uint8_t base[3] = {identity[i / 81u], identity[i / 9u % 9u], identity[i % 9u]};
            for (unsigned c = 0; c < 3u; ++c) {
                const int32_t n = base[c] * (100 - strength) + *src++ * strength;
                // Round ties to even to avoid a color bias at half strength.
                *p++ = (uint8_t)((n + 49 + ((n / 100) & 1)) / 100);
            }
        }
        return dst;
    }
    static const uint8_t nodes[9] = {0,32,64,96,128,160,192,224,255};
    uint8_t *p = dst;
    for (unsigned i = 0u; i < 729u; ++i) {
        const int32_t y = nodes[i / 81u];
        const int32_t cb = nodes[(i / 9u) % 9u] - 128;
        const int32_t cr = nodes[i % 9u] - 128;
        const int32_t r = pm_clamp_i32(y + ((91881 * cr) >> 16), 0, 255);
        const int32_t g = pm_clamp_i32(y - ((22554 * cb + 46802 * cr) >> 16), 0, 255);
        const int32_t b = pm_clamp_i32(y + ((116130 * cb) >> 16), 0, 255);
        int32_t ro, go, bo;
        uint8_t rgb[3] = {pm_clamp_u8((r * 2 + 3 * warm) / 2), pm_clamp_u8((g * 100 + 77 * tint) / 100),
                          pm_clamp_u8((b * 40 - 51 * warm) / 40)};
        if (log) pm_sdr_to_log(rgb);
        pm_lut9_apply_rgb(src, rgb[0], rgb[1], rgb[2], &ro, &go, &bo);
        ro = pm_mix_node(r, ro, strength, con);
        go = pm_mix_node(g, go, strength, con);
        bo = pm_mix_node(b, bo, strength, con);
        const int lum = (77*ro + 150*go + 29*bo + 128) >> 8;
        const int d = lum < 128 ? 128-lum : lum-128;
        const int delta = (lum < 128 ? app->shadows : app->highlights) * d * (128-d) / 512;
        ro = pm_clamp_i32(ro+delta,0,255);
        go = pm_clamp_i32(go+delta,0,255);
        bo = pm_clamp_i32(bo+delta,0,255);
        *p++ = pm_quantize_node((19595 * ro + 38470 * go + 7471 * bo + 32768) >> 16);
        *p++ = pm_quantize_node(128 + ((-11059 * ro - 21709 * go + 32768 * bo) >> 16));
        *p++ = pm_quantize_node(128 + ((32768 * ro - 27439 * go - 5329 * bo) >> 16));
    }
    return dst;
}

static void pm_lut_name_at(const prismanta_app_t *app, uint16_t idx, char *out, size_t cap) {
    if (out == NULL || cap == 0u) {
        return;
    }
    out[0] = '\0';
    if (app == NULL || app->lut_count == 0u) {
        pm_str_copy(out, cap, pm_tr(app != NULL ? app->lang_id : 1u, "未加载", "No LUT Pack"));
        return;
    }
    if (idx == 0u) {
        pm_str_copy(out, cap, pm_tr(app->lang_id, "原图", "Original"));
        return;
    }
    const uint32_t rec_idx = (uint32_t)idx - 1u;
    if (rec_idx >= (uint32_t)app->lut_count) {
        pm_str_copy(out, cap, pm_tr(app->lang_id, "未知", "Unknown"));
        return;
    }
    if (pm_lib(app)) {
        const uint8_t *r = lib_item(pm_lib(app), pm_read_le16(lib_row(pm_lib(app), idx) + 10));
        if (r) {
            size_t i=0u;
            while (i+1u<cap && i<20u && r[8u+i]) {out[i]=(char)r[8u+i];++i;}
            out[i]=0;
        }
        return;
    }
    const size_t off = PRISMANTA_NLUT_HEADER_LEN + (size_t)rec_idx * (size_t)app->lut_rec_size;
    if (off + PRISMANTA_NLUT_NAME_LEN > app->lut_pack_len) {
        pm_str_copy(out, cap, "LUT");
        return;
    }
    const uint8_t *src = app->lut_pack_data + off;
    size_t i = 0u;
    while (i < PRISMANTA_NLUT_NAME_LEN && i + 1u < cap && src[i] != 0u) {
        const uint8_t c = src[i];
        out[i] = (c >= 0x20u && c <= 0x7Eu) ? (char)c : ' ';
        ++i;
    }
    /* Trim trailing spaces */
    while (i > 0u && out[i - 1u] == ' ') {
        --i;
    }
    out[i] = '\0';
}

static void pm_notify_hal_lut(const prismanta_app_t *app) {
    if (app->hal != NULL && app->hal->lut3d_apply_9x9x9 != NULL) {
        const uint8_t *tbl = prismanta_active_table(app);
        (void)app->hal->lut3d_apply_9x9x9(tbl, tbl != NULL ? PRISMANTA_NLUT_TBL_BYTES : 0u);
    }
}

/* A card has disjoint slot ranges. A standalone NLUT pack can be browsed
 * from either tab, so only the active category owns a nonzero cursor. */
static bool pm_quick_active(const prismanta_app_t *app) {
    return pm_lib(app) ? app->lut_index > pm_lib(app)->films : app->lut_cursor != 0u;
}

static bool pm_browsing_quick(const prismanta_app_t *app) {
    return app->tab_index == PRISMANTA_TAB_LUTS ||
        (app->tab_index != PRISMANTA_TAB_FILMS && pm_quick_active(app));
}

static void pm_apply_lut_index(prismanta_app_t *app, uint16_t next_idx) {
    if (next_idx > app->lut_count) {
        next_idx = 0u;
    }
    if (pm_lib(app)) {
        if (lib_select(app,next_idx)) pm_notify_hal_lut(app);
        return;
    }
    const bool quick = pm_browsing_quick(app);
    app->lut_index = next_idx;
    app->film_cursor = quick ? 0u : next_idx;
    app->lut_cursor = quick ? next_idx : 0u;
    pm_notify_hal_lut(app);
}

/* Film and quick LUT slots share one active resource. Row zero only
 * clears its own category, so confirming an unchanged tab is harmless. */
static bool pm_other_category_active(const prismanta_app_t *app) {
    return app->lut_index && pm_browsing_quick(app) != pm_quick_active(app);
}

static bool pm_select_option(prismanta_app_t *app, uint16_t pos) {
    if (!pos && pm_other_category_active(app)) {
        if (app->tab_index == PRISMANTA_TAB_FILMS) app->film_cursor = 0u;
        else app->lut_cursor = 0u;
        return true;
    }
    if (pos != app->lut_index || pm_other_category_active(app)) pm_apply_lut_index(app, pos);
    if (app->lut_index != pos) return false;
    if (app->tab_index == PRISMANTA_TAB_FILMS) app->film_cursor = pos;
    if (!pos) app->lut_cursor = 0u;
    return true;
}

static void pm_truncate_to_width(char *text, int32_t max_w, int32_t bold) {
    if (text == NULL || pm_text_w(text, bold) <= max_w) {
        return;
    }
    const size_t len = pm_strlen(text);
    const char *end = text;
    const char *p = text;
    int32_t width = pm_text_w("..", bold);
    uint32_t cp;
    while ((cp = pm_utf8_next(&p)) != 0u) {
        width += pm_advance(cp, bold);
        if (width > max_w || (size_t)(p - text) + 2u > len) break;
        end = p;
    }
    pm_str_copy(text + (end - text), len - (size_t)(end - text) + 1u, "..");
}

/* Preserve whole words where possible. Never split a UTF-8 sequence. */
static void pm_heading_center(pm_layer_t *fb, int32_t x, int32_t y, int32_t w, int32_t h,
                              const char *text, int32_t bold, uint8_t r, uint8_t g, uint8_t b, uint8_t a);

static void pm_card_title(pm_layer_t *fb, int32_t x, int32_t y, int32_t w, const char *name, bool film) {
    if (fb->end <= y - 5 || fb->first >= y + 55) return;
    char title[32];
    pm_str_copy(title, sizeof(title), name);
    const int32_t tight = -1;
    int32_t width = 0, compact = 0;
    const char *p = title, *end = title, *space = NULL;
    while (*p) {
        if (*p == ' ') {
            space = p;
            /* Prefer "Fuji / Acros 100" to stranding the speed on its own. */
            if (film && pm_text_w_ex(p + 1, 0, -1) <= w) break;
        }
        const int32_t advance = pm_advance(pm_utf8_next(&p), 0);
        width += advance;
        compact += advance + tight;
        if (compact > w) break;
        if (width <= w) end = p;
    }
    if (fb->large && pm_text_w(title,0)*5/4 <= w) {
        pm_layer_t label = *fb;
        label.large = false;
        pm_heading_center(&label,x,y,w,52,title,0,244,245,248,255);
        return;
    }
    if (!*end && (!film || !space)) {
        pm_draw_text_center(fb, x, y, w, 52, title, 0, 244, 245, 248, 255);
        return;
    }
    /* Use the last available break when neither line can hold the model. */
    if (space && space != title) end = space;
    char line[32];
    pm_str_copy(line, (size_t)(end - title) + 1u, title);
    char *rest = title + (end - title);
    while (*rest == ' ') ++rest;
    if (fb->large && pm_text_w(line,0)*5/4 <= w && pm_text_w(rest,0)*5/4 <= w) {
        pm_layer_t label = *fb;
        label.large = false;
        pm_heading_center(&label,x,y-2,w,28,line,0,244,245,248,255);
        pm_heading_center(&label,x,y+26,w,28,rest,0,244,245,248,255);
        return;
    }
    const int32_t tracking = pm_text_w(line, 0) > w ? tight : 0;
    const int32_t tw = pm_text_w_ex(line, 0, tracking);
    pm_draw_text_ex(fb, x + (w - tw) / 2, y + 8, line, 0, tracking, 244, 245, 248, 255);
    const int32_t lower = film && pm_text_w(rest, 0) > w ? -1 : 0;
    int32_t rw = pm_text_w_ex(rest, 0, lower);
    if (rw > w) {
        pm_truncate_to_width(rest, w, 0);
        rw = pm_text_w_ex(rest, 0, lower);
    }
    pm_draw_text_ex(fb, x + (w - rw) / 2, y + 34, rest, 0, lower, 244, 245, 248, 255);
}

static void pm_render_studio_chart(pm_layer_t *fb) {
    const int32_t w = (int32_t)fb->width;
    const int32_t h = (int32_t)fb->height;
    const int32_t horizon = (h * 58) / 100;

    for (int32_t y = 0; y < h; ++y) {
        uint8_t r, g, b;
        if (y < horizon) {
            const int32_t t = (y * 255) / (horizon > 0 ? horizon : 1);
            r = (uint8_t)(72 + (136 * t) / 255);
            g = (uint8_t)(104 + (92 * t) / 255);
            b = (uint8_t)(148 + (28 * t) / 255);
        } else {
            const int32_t span = (h - horizon) > 0 ? (h - horizon) : 1;
            const int32_t t = ((y - horizon) * 255) / span;
            r = (uint8_t)(66 - (36 * t) / 255);
            g = (uint8_t)(68 - (37 * t) / 255);
            b = (uint8_t)(74 - (38 * t) / 255);
        }
        uint8_t *row = &fb->rgba[((size_t)y * (size_t)fb->width) * 4u];
        for (int32_t x = 0; x < w; ++x) {
            const int32_t dx = x - w / 2;
            const int32_t dy = y - (h * 38) / 100;
            const int32_t glow = 24 - (dx * dx * 2 + dy * dy * 3) / 12000;
            row[0] = pm_clamp_u8((int32_t)r + glow);
            row[1] = pm_clamp_u8((int32_t)g + glow);
            row[2] = pm_clamp_u8((int32_t)b + glow);
            row[3] = 255u;
            row += 4;
        }
    }

    pm_fill_rect(fb, 0, horizon - 4, w, 4, 212u, 198u, 178u, 90u);
    pm_fill_rect(fb, 80, horizon - 58, 120, 58, 48u, 52u, 60u, 220u);
    pm_fill_rect(fb, 200, horizon - 86, 62, 86, 40u, 45u, 53u, 230u);
    pm_fill_rect(fb, 710, horizon - 72, 150, 72, 46u, 50u, 58u, 220u);

    static const uint8_t SWATCHES[6][3] = {
        {115u,  82u,  68u},
        {194u, 150u, 130u},
        { 98u, 122u, 157u},
        { 87u, 108u,  67u},
        {195u,  88u,  74u},
        {224u, 163u,  46u},
    };
    const int32_t sw_w = 56;
    const int32_t sw_h = 46;
    const int32_t sw_gap = 8;
    const int32_t total_w = 6 * sw_w + 5 * sw_gap;
    const int32_t start_x = (w - total_w) / 2;
    const int32_t start_y = 226;

    pm_fill_rounded_rect(fb, start_x - 10, start_y - 10, total_w + 20, sw_h + 44, 6, 18u, 19u, 22u, 220u);
    for (int32_t i = 0; i < 6; ++i) {
        pm_fill_rect(
            fb,
            start_x + i * (sw_w + sw_gap),
            start_y,
            sw_w,
            sw_h,
            SWATCHES[i][0],
            SWATCHES[i][1],
            SWATCHES[i][2],
            255u
        );
    }

    const int32_t step_w = total_w / 8;
    for (int32_t i = 0; i < 8; ++i) {
        const uint8_t v = (uint8_t)(24 + i * 31);
        pm_fill_rect(fb, start_x + i * step_w, start_y + sw_h + 8, step_w, 16, v, v, v, 255u);
    }
}

/* =========================================================================
 * Bilingual Labels (lang_id: 0 = Simplified Chinese, 1 = English)
 * ========================================================================= */

static const char *pm_grain_label(uint8_t lang_id, uint8_t level) {
    switch (level) {
        case PRISMANTA_GRAIN_LOW:  return pm_tr(lang_id, "低", "LOW");
        case PRISMANTA_GRAIN_STD:  return pm_tr(lang_id, "标准", "STD");
        case PRISMANTA_GRAIN_HIGH: return pm_tr(lang_id, "强", "HIGH");
        default:                   return pm_tr(lang_id, "关闭", "OFF");
    }
}

static bool pm_trigger_hold(uint8_t mode) {
    return prismanta_trigger_pairs[prismanta_trigger_index(mode)][1] == mode;
}

static const uint8_t pm_update_order[PRISMANTA_UPDATE_COUNT] = {
    PRISMANTA_UPDATE_AUTO, PRISMANTA_UPDATE_ON_MENU, PRISMANTA_UPDATE_PROMPT, PRISMANTA_UPDATE_OFF,
};

static const uint8_t pm_transparency_order[PRISMANTA_TRANSPARENCY_COUNT] = {
    PRISMANTA_TRANSPARENCY_LOW, PRISMANTA_TRANSPARENCY_MEDIUM, PRISMANTA_TRANSPARENCY_HIGH,
};

static const char *pm_update_label(uint8_t lang, uint8_t mode) {
    switch (mode) {
        case PRISMANTA_UPDATE_OFF:  return pm_tr(lang, "关", "Off");
        case PRISMANTA_UPDATE_AUTO: return pm_tr(lang, "回到取景时", "Live view");
        case PRISMANTA_UPDATE_ON_MENU: return pm_tr(lang, "打开菜单时", "Menu open");
        default:                    return pm_tr(lang, "仅提示", "Notify only");
    }
}

/* =========================================================================
 * Frame Guides & Viewfinder HUD
 * ========================================================================= */

static void pm_draw_frame_guides(const prismanta_app_t *app, pm_layer_t *fb) {
    if (app->guide_mode == PRISMANTA_GUIDE_OFF) return;
    const pm_theme_t th = pm_get_theme(app->accent_mode);
    const int32_t w = (int32_t)fb->width, h = (int32_t)fb->height;
    int32_t gx = 0, gy = 0, gw = w, gh = h;
    switch (app->guide_mode) {
        case PRISMANTA_GUIDE_239:
            gh = (w * 100) / 239;
            gy = (h - gh) / 2;
            break;
        case PRISMANTA_GUIDE_200:
            gh = w / 2;
            gy = (h - gh) / 2;
            break;
        case PRISMANTA_GUIDE_185:
            gh = (w * 100) / 185;
            gy = (h - gh) / 2;
            break;
        case PRISMANTA_GUIDE_169:
            gh = (w * 9) / 16;
            gy = (h - gh) / 2;
            break;
        case PRISMANTA_GUIDE_11:
            gw = h;
            gx = (w - gw) / 2;
            break;
        case PRISMANTA_GUIDE_45:
            gw = (h * 4) / 5;
            gx = (w - gw) / 2;
            break;
        case PRISMANTA_GUIDE_916:
            gw = (h * 9) / 16;
            gx = (w - gw) / 2;
            break;
        default:
            return;
    }

    static const uint8_t DIM_ALPHA[4] = {0u, 89u, 153u, 217u};
    const uint8_t dim_a = DIM_ALPHA[app->guide_dim < 4u ? app->guide_dim : 2u];
    if (app->guide_safe != 0u) {
        const int32_t inset = app->guide_safe == 1u ? 5 : 10;
        pm_stroke_rect_dashed(fb, gx + gw * inset / 100, gy + gh * inset / 100,
                              gw - gw * inset * 2 / 100, gh - gh * inset * 2 / 100,
                              6, 5, 255u, 255u, 255u, 118u);
    }
    if (dim_a > 0u) {
        if (gy > 0) {
            pm_fill_rect(fb, 0, 0, w, gy, 0u, 0u, 0u, dim_a);
            pm_fill_rect(fb, 0, gy + gh, w, h - (gy + gh), 0u, 0u, 0u, dim_a);
        }
        if (gx > 0) {
            pm_fill_rect(fb, 0, gy, gx, gh, 0u, 0u, 0u, dim_a);
            pm_fill_rect(fb, gx + gw, gy, w - (gx + gw), gh, 0u, 0u, 0u, dim_a);
        }
    }

    /* Hairline frame border + accent L-brackets */
    pm_stroke_rect(fb, gx, gy, gw, gh, 1, 255u, 255u, 255u, 155u);
    const int32_t tick = 18;
    pm_fill_rect(fb, gx, gy, tick, 2, th.r, th.g, th.b, 235u);
    pm_fill_rect(fb, gx, gy, 2, tick, th.r, th.g, th.b, 235u);
    pm_fill_rect(fb, gx + gw - tick, gy, tick, 2, th.r, th.g, th.b, 235u);
    pm_fill_rect(fb, gx + gw - 2, gy, 2, tick, th.r, th.g, th.b, 235u);
    pm_fill_rect(fb, gx, gy + gh - 2, tick, 2, th.r, th.g, th.b, 235u);
    pm_fill_rect(fb, gx, gy + gh - tick, 2, tick, th.r, th.g, th.b, 235u);
    pm_fill_rect(fb, gx + gw - tick, gy + gh - 2, tick, 2, th.r, th.g, th.b, 235u);
    pm_fill_rect(fb, gx + gw - 2, gy + gh - tick, 2, tick, th.r, th.g, th.b, 235u);

}

/* Only headings use 30 px. Sample the same 24 px native/fallback masks at
 * 5:4, integrating coverage at cell boundaries. No second atlas or cache. */
static int32_t pm_heading_px(const pm_layer_t *fb, int32_t v) {
    return (v * (fb->large ? 6 : 5) + 2) / 4;
}

static int32_t pm_heading_width(const pm_layer_t *fb, const char *text, int32_t bold) {
    return pm_heading_px(fb,pm_text_w(text, bold));
}

static unsigned pm_mask_value(const uint8_t *mask, int32_t pos) {
    return ((unsigned)mask[pos / 2] >> ((pos & 1) ? 0 : 4)) & 15u;
}

static void pm_heading(pm_layer_t *fb, int32_t x, int32_t cy, const char *text, int32_t bold,
                       uint8_t r, uint8_t g, uint8_t b, uint8_t alpha) {
    const int first = fb->first - fb->text_shadow;
    if (cy - 26 >= fb->end || cy + 27 <= first) return;
    int32_t pen = 0;
    uint32_t cp;
    while ((cp = pm_utf8_next(&text)) != 0u) {
        const pm_glyph_t *gl = pm_glyph(cp);
        const uint8_t *mask = PM_COVERAGE[gl - PM_GLYPHS];
        const int32_t top = cy + (fb->large ? 13 : 11) - pm_heading_px(fb,gl->top);
        const int32_t left = x + pm_heading_px(fb,pen + gl->left);
        const int32_t w = pm_heading_px(fb,gl->width), h = pm_heading_px(fb,gl->height);
        pen += gl->advance + bold;
        for (int32_t y = pm_clamp_i32(first - top, 0, h); y < h && top + y < fb->end; ++y) {
            const int32_t sy = fb->large ? y * 2 / 3 : y * 4 / 5;
            const int32_t row = sy * gl->width;
            const unsigned fy = sy + 1 < gl->height ? (fb->large ? (unsigned)(y * 2 % 3) : (unsigned)pm_clamp_i32(y * 4 % 5 - 1, 0, 3)) : 0u;
            unsigned previous = 0;
            for (int32_t dx = 0; dx < w + bold; ++dx) {
                unsigned coverage = 0;
                if (dx < w) {
                    const int32_t sx = fb->large ? dx * 2 / 3 : dx * 4 / 5, pos = row + sx;
                    const unsigned fx = sx + 1 < gl->width ? (fb->large ? (unsigned)(dx * 2 % 3) : (unsigned)pm_clamp_i32(dx * 4 % 5 - 1, 0, 3)) : 0u;
                    const unsigned a = pm_mask_value(mask, pos);
                    const unsigned c = fx ? pm_mask_value(mask, pos + 1) : a;
                    const unsigned d = fy ? pm_mask_value(mask, pos + gl->width) : a;
                    const unsigned e = fx && fy ? pm_mask_value(mask, pos + gl->width + 1) : d;
                    coverage = ((4u - fy) * ((4u - fx) * a + fx * c) +
                                fy * ((4u - fx) * d + fx * e) + 8u) / 16u;
                }
                /* The embedded Latin face is already medium weight. A whole
                 * extra column closes counters on small letters like e and a. */
                const unsigned edge = cp < 128u ? (previous + 1u) / 2u : previous;
                const unsigned ink = bold && edge > coverage ? edge : coverage;
                if (ink) pm_text_pixel(fb, left + dx, top + y, r, g, b, (uint8_t)((ink * alpha + 7u) / 15u));
                previous = coverage;
            }
        }
    }
}

static void pm_heading_center(pm_layer_t *fb, int32_t x, int32_t y, int32_t w, int32_t h,
                              const char *text, int32_t bold, uint8_t r, uint8_t g, uint8_t b, uint8_t a) {
    pm_layer_t label = *fb;
    if (label.large && pm_heading_width(&label,text,bold) > w-4) label.large = false;
    pm_heading(&label, x + (w - pm_heading_width(&label,text,bold)) / 2, y + h / 2, text, bold, r, g, b, a);
}

#include "film_icon.inc"

static void pm_active_display_name(const prismanta_app_t *app, char *name, size_t size) {
    pm_lut_name_at(app, app->lut_index, name, size);
    if (app->lut_index && !pm_quick_active(app)) {
        const char *display = pm_stock_display_name(name);
        if (display != name) pm_str_copy(name, size, display);
    }
}

/* The action strip shares geometry with the touch targets. */
enum { PM_PIN_X = 386, PM_TUNE_X = 660, PM_VIEW_X = 792, PM_BACK_X = 888,
       PM_NOTICE_REMOVED = PM_VIDEO_FAILED + 1 };

static const uint8_t *pm_pin_target(const prismanta_app_t *a) {
    if (a->home || a->peek_mode || a->tab_index > PRISMANTA_TAB_LUTS ||
        a->focus != PM_FOCUS_VALUE || !pm_lib(a) || !pm_cursor(a) || !a->lut_index) return NULL;
    return lib_row(pm_lib(a), pm_position(a, pm_cursor(a)));
}

static void pm_draw_active_film(const prismanta_app_t *app, pm_layer_t *fb, pm_theme_t th) {
    /* Active Film / LUT name + strength */
    char lut_name[28];
    char pct[12];
    pm_active_display_name(app, lut_name, sizeof(lut_name));
    const uint32_t plen = pm_u32_to_str(app->lut_strength, pct, sizeof(pct));
    if (plen + 1u < sizeof(pct)) {
        pct[plen] = '%';
        pct[plen + 1u] = '\0';
    }
    const int lut_on = prismanta_app_is_lut_active(app);
    pm_fill_rounded_rect(
        fb, 20, STATUS_Y + STATUS_H / 2 - 4, 8, 8, 4,
        lut_on ? COL_GREEN_R : COL_DIM_R,
        lut_on ? COL_GREEN_G : COL_DIM_G,
        lut_on ? COL_GREEN_B : COL_DIM_B,
        255u
    );
    const int32_t name_x = 38;
    const bool picker = pm_pin_target(app) != NULL;
    const bool strength = app->lut_index && (!picker || app->lut_strength != 100u);
    if (app->lut_index) {
        const int32_t reserve = strength ? pm_heading_width(fb,pct, 0) + 32 : 12;
        pm_truncate_to_width(lut_name, ((picker ? PM_PIN_X : STATUS_TUNE_X) - name_x - reserve) * 4 / (fb->large ? 6 : 5), 1);
    }
    pm_heading(fb, name_x, STATUS_Y + STATUS_H / 2, lut_name, 1, COL_TEXT_R, COL_TEXT_G, COL_TEXT_B, 255u);
    if (strength) {
        const int32_t after_x = name_x + pm_heading_width(fb,lut_name, 1) + 8;
        pm_heading(fb, after_x + 9, STATUS_Y + STATUS_H / 2, pct, 0, th.r, th.g, th.b, 255u);
    }

}

/* Outlined keycaps distinguish the physical button from its action.
 * A null key denotes the return arrow on the camera's delete/back key. */
static void pm_key_hint(pm_layer_t *fb, int cx, int cy, const char *key, const char *label, bool accent) {
    if (cy-17 >= fb->end || cy+18 <= fb->first) return;
    const int w = key ? pm_text_w(key,0)+14 : 40;
    const int x = cx-(w+(*label ? 8+pm_text_w(label,0) : 0))/2;
    const uint8_t r = accent ? 255u : 242u, g = accent ? 191u : 242u, b = accent ? 0u : 242u;
    for (int i=0; i<2; ++i)
        pm_stroke_rounded_rect(fb,x+i,cy-16+i,w-2*i,32-2*i,5-i,r,g,b,255);
    if (key) {
        pm_draw_text_center(fb,x,cy-16,w,32,key,0,r,g,b,255);
    } else {
        pm_fill_rect(fb,x+10,cy-6,19,3,r,g,b,255);
        pm_fill_rect(fb,x+12,cy+5,17,3,r,g,b,255);
        pm_fill_rect(fb,x+28,cy-4,3,10,r,g,b,255);
        for (int j=-5; j<=5; ++j)
            pm_fill_rect(fb,x+8+(j<0?-j:j),cy-5+j,4,1,r,g,b,255);
    }
    if (*label) pm_draw_text(fb,x+w+8,cy-5,label,0,245,245,245,255);
}

/* Paint each surface once. Overlapping card fills hide the live image. */
static uint8_t pm_menu_opacity(const prismanta_app_t *app) {
    if (app->transparency == PRISMANTA_TRANSPARENCY_HIGH) return 96u;
    if (app->transparency == PRISMANTA_TRANSPARENCY_LOW) return 214u;
    return 148u;
}

static bool pm_in_prefs(const prismanta_app_t *a) {
    return !a->home && (a->tab_index == PRISMANTA_TAB_PREFS || a->tab_index == PRISMANTA_TAB_PICTURE);
}

static prismanta_key_t pm_view_key(const prismanta_app_t *a) {
    return pm_in_prefs(a) ? PRISMANTA_KEY_FN1 : PRISMANTA_KEY_DISP;
}

/* Keep the original numeric version and feature tags readable by older Studio. */
#define PM_IMAGE_LABEL "Prismanta v" PRISMANTA_FIRMWARE_VERSION "\0PRISM:LIB3\0PRISM:VIDEO1\0PRISM:BOOT1\0PRISM:FAV1"
#ifdef PRISMANTA_BUILD_ID
#define PM_VERSION_LABEL "v" PRISMANTA_BUILD_VERSION "\0" PM_IMAGE_LABEL "\0PRISM:DEV1:" PRISMANTA_BUILD_ID
#else
#define PM_VERSION_LABEL PM_IMAGE_LABEL
#endif

static void pm_draw_status(const prismanta_app_t *app, pm_layer_t *fb) {
    const pm_theme_t th = pm_get_theme(app->accent_mode);
    const uint8_t lang = app->lang_id;
    pm_fill_rect(fb, 0, STATUS_Y, 960, STATUS_H, 10,11,13,pm_menu_opacity(app));
    pm_fill_rect(fb, 0, STATUS_Y, 960, 2, 255,191,0,255);
    if (pm_in_prefs(app) && !app->peek_mode) {
        const char *hint = PM_VERSION_LABEL;
        if (app->row_index != PREF_RELOAD + 1u) {
            hint = pm_tr(lang,"上下换行   左右调整","Up/down row   L/R change");
        }
        pm_draw_text_center(fb,0,STATUS_Y,STATUS_HELP_X,STATUS_H,hint,0,244,245,248,255);
        pm_key_hint(fb, STATUS_HELP_X+STATUS_TUNE_W/2, STATUS_Y+STATUS_H/2, "DISP",
                    app->pref_help ? pm_tr(lang,"收起","Hide") : pm_tr(lang,"说明","Help"), app->pref_help);
    } else {
        pm_draw_active_film(app, fb, th);
    }
    const uint8_t *target = pm_pin_target(app);
    if (target) {
        const int mid = STATUS_Y + STATUS_H/2;
        const char *label = pm_favorite(target) ? pm_tr(lang,"取消收藏","Unfavorite") : pm_tr(lang,"收藏","Favorite");
        pm_key_hint(fb,(PM_PIN_X+PM_TUNE_X)/2,mid,pm_tr(lang,"长按 SET","Hold SET"),label,true);
        pm_key_hint(fb,(PM_TUNE_X+PM_VIEW_X)/2,mid,"Fn1",pm_tr(lang,"微调","Tune"),false);
        pm_key_hint(fb,(PM_VIEW_X+PM_BACK_X)/2,mid,"DISP","",false);
        pm_key_hint(fb,(PM_BACK_X+960)/2,mid,NULL,"",false);
        return;
    }
    const char *action = NULL, *key = "SET";
    if (!app->peek_mode) {
        if (app->home || app->focus != PM_FOCUS_VALUE) action = pm_tr(lang,"进入","Open");
        else if (app->tab_index <= PRISMANTA_TAB_LUTS) {
            if (app->lut_index && !pm_other_category_active(app)) {
                key = "Fn1";
                action = pm_tr(lang,"微调","Tune");
            }
        } else if (app->tab_index != PRISMANTA_TAB_PREFS || app->row_index != PREF_RELOAD + 1u) {
            action = pm_tr(lang,"确认","Apply");
        }
    }
    const int cy = STATUS_Y+STATUS_H/2;
    if (action) pm_key_hint(fb, STATUS_TUNE_X+STATUS_TUNE_W/2, cy, key, action, true);
    pm_key_hint(fb, STATUS_PEEK_X+STATUS_PEEK_W/2, cy, pm_view_key(app)==PRISMANTA_KEY_FN1 ? "Fn1" : "DISP",
                app->peek_mode ? pm_tr(lang,"菜单","Menu") : pm_tr(lang,"取景","View"), false);
    pm_key_hint(fb, STATUS_BACK_X+STATUS_BACK_W/2, cy, NULL,
                app->home && !app->peek_mode ? pm_tr(lang,"关闭","Close") : pm_tr(lang,"返回","Back"), false);
}

/* A self-contained, small notification surface. No full-screen clear or
 * simulated shooting controls are needed on the camera. */
bool prismanta_draw_ready(uint8_t *rgba, size_t capacity, uint8_t lang) {
    if (!rgba || capacity < PRISMANTA_READY_WIDTH * PRISMANTA_READY_HEIGHT * 4u) return false;
    pm_layer_t layer = {PRISMANTA_READY_WIDTH, PRISMANTA_READY_HEIGHT, rgba, 0, PRISMANTA_READY_HEIGHT, false,false};
    const char *text = pm_tr(lang, "Prismanta 已加载", "Prismanta loaded");
    const int32_t x = ((int32_t)layer.width - pm_text_w(text, 0) - 32) / 2;
    pm_fill_rect(&layer, 0, 0, layer.width, layer.height, 16, 17, 19, 255);
    pm_stroke_rect(&layer, 0, 0, layer.width, layer.height, 1, 148, 150, 153, 255);
    for (int32_t i = 0; i < 18; ++i) {
        const int32_t y = i < 6 ? 21 + i : 33 - i;
        pm_fill_rect(&layer, x + i, y, 2, 4, 255, 218, 0, 255);
    }
    pm_draw_text(&layer, x + 32, 18, text, 0, 255, 255, 255, 255);
    return true;
}

uint32_t prismanta_ready_ms(const prismanta_app_t *a) {
    if (a->boot_notice == PRISMANTA_BOOT_OFF) return 0u;
    return a->boot_notice == PRISMANTA_BOOT_BRIEF ? 700u : PRISMANTA_READY_MS;
}

bool prismanta_info_visible(const prismanta_app_t *a) {
    return !a->menu_open && a->lut_index && a->lut_strength &&
           (a->effect_info == PRISMANTA_INFO_ALWAYS ||
            (a->effect_info == PRISMANTA_INFO_BRIEF && a->display_ms));
}

/* Match the stock readouts: plain light text with a dark edge, no badge. */
static void pm_effect_line(const prismanta_app_t *a, pm_layer_t *fb, int x, int y) {
    char name[48], pct[8];
    pm_active_display_name(a, name, sizeof(name));
    if (a->lut_index) {
        pm_u32_to_str(a->lut_strength, pct, sizeof(pct));
        pm_str_append(pct, sizeof(pct), "%");
        pm_truncate_to_width(name, (int)PRISMANTA_INFO_WIDTH - pm_text_w(pct,0) - 22, 0);
        pm_str_append(name,sizeof(name),"  ");
        pm_str_append(name,sizeof(name),pct);
    }
    pm_layer_t label = *fb;
    pm_draw_text(&label,x+1,y+10,name,0,0,0,0,175);
    label.text_shadow = true;
    pm_draw_text(&label,x+2,y+11,name,0,250,250,250,255);
}

bool prismanta_draw_info(const prismanta_app_t *a, uint8_t *rgba, size_t capacity) {
    const size_t n = PRISMANTA_INFO_WIDTH * PRISMANTA_INFO_HEIGHT * 4u;
    if (!rgba || capacity < n || !prismanta_info_visible(a)) return false;
    for (size_t i = 0; i < n; ++i) rgba[i] = 0;
    pm_layer_t layer = {PRISMANTA_INFO_WIDTH,PRISMANTA_INFO_HEIGHT,rgba,0,PRISMANTA_INFO_HEIGHT,true,false};
    pm_effect_line(a,&layer,0,0);
    return true;
}

/* =========================================================================
 * Quick menu controls
 * ========================================================================= */

/* The frame follows input. A short underline marks the choice on other rows. */
static void pm_underline(pm_layer_t *fb, int center, int bottom) {
    pm_fill_rect(fb,center-24,bottom-4,48,4,255,191,0,255);
}

static void pm_selection(pm_layer_t *fb, int x, int y, int w, int h, bool focused) {
    if (focused) {
        pm_fill_rect(fb,x,y,w,h,59,46,17,255);
        pm_stroke_rect(fb,x,y,w,h,3,255,191,0,255);
    } else {
        pm_underline(fb,x+w/2,y+h);
    }
}

static void pm_q_label(pm_layer_t *fb, int x, int y, int w, int h, const char *label,
                       bool selected, bool focused) {
    if (selected) pm_selection(fb, x+1, y, w-2, h, focused);
    const uint8_t c = 245u;
    if ((pm_text_w(label,0)*5+2)/4 > w-6)
        pm_draw_text_center(fb, x, y, w, h, label, 0, c,c,c,255);
    else
        pm_heading_center(fb, x, y, w, h, label, 0, c,c,c,255);
}

static void pm_q_pointer(pm_layer_t *fb, int mid) {
    for (int i = 0; i < 8; ++i)
        pm_fill_rect(fb, mid-i, HEADER_H+7-i, 1+2*i, 1, 255,191,0,255);
}

static uint16_t pm_shelf_start(const prismanta_app_t *app, uint16_t count) {
    const uint16_t cursor = pm_cursor(app);
    const int32_t page = cursor / pm_columns(app);
    const int32_t last = (int32_t)count + 1 - pm_columns(app);
    return last > 0 ? (uint16_t)pm_clamp_i32(page * pm_columns(app), 0, last) : 0u;
}

static uint16_t pm_film_scroll_start(const prismanta_app_t *app) {
    return pm_shelf_start(app, pm_visible(app));
}

static int32_t pm_film_visible(const prismanta_app_t *app) {
    return pm_clamp_i32((int32_t)pm_visible(app) + 1, 1, pm_columns(app));
}

static uint16_t pm_shelf_at(uint16_t start, int32_t column) {
    return (uint16_t)((int32_t)start + column);
}

static uint32_t pm_border_rgb(const prismanta_app_t *app, const pm_theme_t *th, uint16_t row) {
    if (app->focus != PM_FOCUS_VALUE || row != pm_cursor(app)) return 0x24272eu;
    return ((uint32_t)th->r << 16) | ((uint32_t)th->g << 8) | th->b;
}

#define FILM_BORDER 3
bool prismanta_film_strip(const prismanta_app_t *app, prismanta_film_strip_t *strip) {
    if (!app || !strip || !app->menu_open || app->collapsed || app->peek_mode || app->comparing || app->home ||
        app->tab_index != PRISMANTA_TAB_FILMS || app->focus != PM_FOCUS_VALUE || !app->row_index || !pm_visible(app)) return false;
    prismanta_library_t *lib = pm_lib(app);
    if (lib && (lib->error || lib->notice_ms)) return false;
    const pm_theme_t th = pm_get_theme(app->accent_mode);
    strip->count = (uint8_t)pm_film_visible(app);
    strip->first = pm_film_scroll_start(app);
    strip->y = FILM_SHELF_Y;
    strip->width = (uint16_t)pm_card_w(app);
    strip->height = FILM_CARD_H;
    strip->thickness = FILM_BORDER;
    strip->accent = app->accent_mode;
    strip->opacity = pm_menu_opacity(app);
    strip->lang = app->lang_id;
    strip->guide = app->guide_mode;
    strip->dim = app->guide_dim;
    strip->safe = app->guide_safe;
    strip->favorites = 0u;
    strip->group = lib ? lib->filter : 0u;
    for (uint8_t i = 0; i < strip->count; ++i) {
        const uint16_t idx = pm_position(app, pm_shelf_at(strip->first, i));
        if (lib && idx && pm_favorite(lib_row(lib,idx))) strip->favorites |= (uint8_t)(1u << i);
        strip->cards[i].id = lib && idx ? lib_u32(lib_row(lib, idx)) : idx;
        strip->cards[i].x = (uint16_t)(FILM_SHELF_X + i * (pm_card_w(app) + FILM_CARD_GAP));
        strip->cards[i].rgb = pm_border_rgb(app, &th, pm_shelf_at(strip->first, i));
    }
    return true;
}

static void pm_page_arrows(pm_layer_t *fb, int height) {
    const int y = FILM_SHELF_Y + height/2;
    pm_chevron(fb, FILM_SHELF_X-11, y, -1, true);
    pm_chevron(fb, FILM_SHELF_X+FILM_SHELF_W+11, y, 1, true);
}

static void pm_favorite_mark(const prismanta_app_t *a, pm_layer_t *fb, uint16_t pos, int center) {
    if (!pos || !pm_lib(a) || !pm_favorite(lib_row(pm_lib(a),pos))) return;
    const int x = center + 33, y = CARD_ART_Y + 1;
    pm_fill_rect(fb,x,y,12,12,255,191,2,255);
    for (int i=0; i<5; ++i) {
        pm_fill_rect(fb,x,y+12+i,6-i,1,255,191,2,255);
        pm_fill_rect(fb,x+6+i,y+12+i,6-i,1,255,191,2,255);
    }
}

static void pm_draw_tab_films(const prismanta_app_t *app, const pm_theme_t *th, pm_layer_t *fb) {
    if (pm_visible(app) == 0u) {
        pm_draw_text_center(fb, CONTENT_X, CONTENT_Y, CONTENT_W, CONTENT_H,
            pm_tr(app->lang_id, "未加载胶片", "No films loaded"), 0, COL_MUTED_R, COL_MUTED_G, COL_MUTED_B, 230u);
        return;
    }
    const uint16_t start = pm_film_scroll_start(app);
    const int32_t vis = pm_film_visible(app);

    /* Touching the shelf edges wraps in both directions. */
    if (pm_visible(app) >= pm_columns(app)) pm_page_arrows(fb, FILM_CARD_H);

    for (int32_t i = 0; i < vis; ++i) {
        const uint16_t row = pm_shelf_at(start, i);
        const uint16_t idx = pm_position(app, row);
        const int32_t cx = FILM_SHELF_X + i * (pm_card_w(app) + FILM_CARD_GAP);
        const int32_t cy = FILM_SHELF_Y;
        const uint32_t border = pm_border_rgb(app, th, row);
        pm_stroke_rect(fb, cx, cy, pm_card_w(app), FILM_CARD_H, FILM_BORDER,
                       (uint8_t)(border >> 16), (uint8_t)(border >> 8), (uint8_t)border, 255);

        char name[24];
        if (idx) pm_lut_name_at(app, idx, name, sizeof(name));
        else pm_str_copy(name, sizeof(name), pm_tr(app->lang_id, "无胶片模拟", "No Film Simulation"));
        const pm_stock_t *stock = idx ? pm_stock_style(name) : NULL;
        const char *model = stock ? pm_stock_model(name, stock) : name;
        const int32_t center = cx + pm_card_w(app) / 2;
        if (app->focus != PM_FOCUS_VALUE && row == pm_cursor(app))
            pm_underline(fb,center,cy+FILM_CARD_H);
        /* Keep descenders inside the border-only cursor refresh area. */
        pm_layer_t inner = *fb;
        inner.text_shadow = false;
        pm_stock_icon(&inner, center, CARD_ART_Y, idx ? model : NULL, stock);
        pm_favorite_mark(app,fb,idx,center);
        inner.text_shadow = fb->text_shadow;
        const int32_t bottom = cy + FILM_CARD_H - FILM_BORDER;
        if (inner.end > bottom) inner.end = bottom;
        if (stock) {
            pm_print_stock(&inner, center, cy + (app->large_text ? 94 : 96), stock->brand, pm_card_w(app) - 12, app->large_text ? 4 : 3, 208);
            if (app->large_text && pm_text_w(model,0)*5/4 <= pm_card_w(app)-12) {
                inner.large = false;
                pm_heading_center(&inner,cx,cy+98,pm_card_w(app),30,model,0,250,250,250,255);
            } else pm_print_stock(&inner, center, cy+124, model, pm_card_w(app)-18, 4, 250);
        } else {
            pm_card_title(&inner, cx + 5, CARD_TITLE_Y, pm_card_w(app) - 10, name, true);
        }
    }
}

/* =========================================================================
 * Tab 2: LUTs — one page holds Off and all five default quick LUTs.
 * ========================================================================= */

#include "quick_icons.inc"
#include "library_menu.inc"



/* One color strip per recipe. On cards without PMW1 use only resident
 * tables. Opening a picker must never evict the user's current effect. */
static void pm_lut_strip(const prismanta_app_t *a, pm_layer_t *fb, uint16_t idx, int cx) {
    const int y = CARD_ART_Y + (CARD_ART_H - LUT_STRIP_H)/2;
    if (fb->first >= y+LUT_STRIP_H || fb->end <= y) return;
    static const uint8_t samples[][3] = {
        {39,46,65}, {76,145,174}, {123,151,96}, {212,140,95}, {235,224,202}
    };
    prismanta_library_t *l = pm_lib(a);
    const uint8_t *palette = NULL, *table = NULL;
    if (l) {
        const uint8_t *row = lib_row(l, idx);
        const unsigned k = pm_read_le16(row+10) & 4095u;
        if (l->swatches && k < l->items) {
            palette = l->swatches->bytes + 12u + 10u*k;
        } else {
            for (unsigned i=0; i<PM_CACHE_SIZE; ++i)
                if (l->cached[i] == lib_u32(row))
                    table = l->cache[i]+PRISMANTA_NLUT_HEADER_LEN+PRISMANTA_NLUT_TBL_OFFSET;
        }
    } else table = pm_pack_table(a, idx);
    if (!palette && !table) {
        pm_stroke_rect(fb,cx-50,y,100,LUT_STRIP_H,2,138,143,151,230);
        for (int i=1; i<5; ++i) pm_fill_rect(fb,cx-51+20*i,y,2,LUT_STRIP_H,138,143,151,230);
        return;
    }
    for (int i=0; i<5; ++i) {
        int32_t r,g,b;
        if (palette) {
            const unsigned p = pm_read_le16(palette+2*i);
            r = (int32_t)((p>>11)*255u/31u);
            g = (int32_t)(((p>>5)&63u)*255u/63u);
            b = (int32_t)((p&31u)*255u/31u);
        } else {
            pm_lut9_apply_rgb(table,samples[i][0],samples[i][1],samples[i][2],&r,&g,&b);
        }
        pm_fill_rect(fb,cx-50+20*i,y,20,LUT_STRIP_H,(uint8_t)r,(uint8_t)g,(uint8_t)b,255);
    }
    pm_stroke_rect(fb,cx-50,y,100,LUT_STRIP_H,1,255,255,255,62);
}

static void pm_draw_tab_luts(const prismanta_app_t *app, const pm_theme_t *th, pm_layer_t *fb) {
    const uint16_t count = pm_visible(app);
    const uint8_t lang = app->lang_id;
    if (!count) {
        const char *hint = pm_lib(app) && pm_lib(app)->films == app->lut_count
            ? pm_tr(lang, "请用 Studio 添加 LUT", "Add LUTs in Studio and sync to camera")
            : pm_tr(lang, "空", "Empty");
        pm_draw_text_center(fb, CONTENT_X, CONTENT_Y, CONTENT_W, CONTENT_H,
                            hint, 0, 180, 180, 190, 255);
        return;
    }

    const uint16_t start = pm_shelf_start(app, count);
    const int32_t h = FILM_CARD_H;
    if (count >= pm_columns(app)) pm_page_arrows(fb, h);
    for (int32_t col = 0; col < pm_columns(app); ++col) {
        const uint16_t row = pm_shelf_at(start, col);
        if (row > count) break;
        const int32_t x = FILM_SHELF_X + col * (pm_card_w(app) + FILM_CARD_GAP);
        const bool selected = row == pm_cursor(app);
        if (selected && app->focus == PM_FOCUS_VALUE) {
            pm_stroke_rect(fb, x, FILM_SHELF_Y, pm_card_w(app), h, FILM_BORDER, th->r, th->g, th->b, 255);
        } else if (selected) {
            pm_underline(fb,x+pm_card_w(app)/2,FILM_SHELF_Y+h);
        }
        char name[24];
        if (row) {
            const uint16_t idx = pm_position(app, row);
            const int center = x + pm_card_w(app)/2;
            pm_lut_strip(app, fb, idx, center);
            pm_favorite_mark(app,fb,idx,center);
            pm_lut_name_at(app, idx, name, sizeof(name));
        } else {
            pm_fill_rect(fb, x + pm_card_w(app) / 2 - 10, CARD_ART_Y + CARD_ART_H/2 - 2, 20, 4, 164, 168, 180, 255);
            pm_str_copy(name, sizeof(name), pm_tr(lang, "无 LUT", "No LUT"));
        }
        pm_card_title(fb, x + 5, CARD_TITLE_Y, pm_card_w(app) - 10, name, false);
    }
}

/* =========================================================================
 * Tab 3: TUNE — Real-time Strength, WB Warm/Cool, Tint, Contrast, Grain
 * ========================================================================= */

/* Q.MENU shares item descriptors between touch, dial input and rendering. */
enum { Q_STRENGTH, Q_WARM, Q_TINT, Q_CONTRAST, Q_SHADOW, Q_HIGHLIGHT,
       Q_DIFFUSE, Q_HALATION, Q_GRAIN, Q_SCAN };
#define Q_TOP (TAB_BAR_Y-4)
#define Q_STEP 156
#define Q_LEFT 90
#define Q_VALUES 478
#define Q_RESET_Y (Q_VALUES+64)
#define Q_RESET_W 184
#define Q_VISIBLE 5
typedef struct { int lo, hi, step, value; } pm_range_t;

static bool pm_jpeg_controls(const prismanta_app_t *a) {
    return !a->grain_unavailable && !(pm_lib(a) && pm_lib(a)->movie);
}

static int pm_q_item(const prismanta_app_t *a, int index) {
    if (index >= Q_DIFFUSE && !pm_jpeg_controls(a)) return Q_SCAN;
    if (index >= Q_DIFFUSE && a->texture_unavailable) index += 2;
    return index;
}

static int32_t pm_tune_count(const prismanta_app_t *a) {
    prismanta_library_t *l = pm_lib(a);
    const bool scans = l && a->lut_index && a->lut_index <= l->films && lib_scan(l, a->lut_index, 1u);
    return 6 + (pm_jpeg_controls(a) ? (a->texture_unavailable ? 1 : 3) : 0) + (scans ? 1 : 0);
}



static void pm_follow_tune_row(prismanta_app_t *a) {
    if (!a) return;
    if (a->tab_index == PRISMANTA_TAB_TUNE && !a->lut_index) a->row_index = 0u;
    if (a->tab_index != PRISMANTA_TAB_TUNE || !a->row_index) { a->tune_first = 0; return; }
    const int count = pm_tune_count(a);
    if (a->row_index > count) a->row_index = 1u;
    a->tune_row = (uint8_t)(a->row_index & 15u);
    a->tune_first = (uint8_t)pm_clamp_i32((int)a->row_index - 3, 0, count - Q_VISIBLE) & 15u;
}

static pm_range_t pm_range(const prismanta_app_t *a, int item) {
    switch (item) {
        case Q_STRENGTH: return (pm_range_t){0,100,5,a->lut_strength};
        case Q_WARM: return (pm_range_t){-12,12,1,a->wb_warm};
        case Q_TINT: return (pm_range_t){-12,12,1,a->wb_tint};
        case Q_CONTRAST: return (pm_range_t){-20,20,2,a->contrast};
        case Q_SHADOW: return (pm_range_t){-3,3,1,a->shadows};
        case Q_HIGHLIGHT: return (pm_range_t){-3,3,1,a->highlights};
        case Q_DIFFUSE: return (pm_range_t){0,3,1,a->diffusion};
        case Q_HALATION: return (pm_range_t){0,3,1,a->halation};
        case Q_GRAIN: return (pm_range_t){0,3,1,a->grain_level};
        default: return (pm_range_t){0,0,1,0};
    }
}

static uint8_t pm_q_defaults(const prismanta_app_t *a) {
    prismanta_library_t *l = pm_lib(a);
    return l && a->lut_index ? lib_scan(l,a->lut_index,0u)[6] : 0u;
}

/* Studio may supply non-zero white balance and grain for a film. Compare
 * with the same base scan and settings that PLAY restores. */
static bool pm_q_modified(const prismanta_app_t *a, int item, uint8_t defaults) {
    if (item == Q_SCAN) {
        prismanta_library_t *l = pm_lib(a);
        return l && a->lut_index && (lib_row(l,a->lut_index)[9] >> 3) != 0;
    }
    int base = 0;
    if (item == Q_STRENGTH) base = 100;
    if (item == Q_WARM) base = lib_tone(defaults >> 2);
    if (item == Q_TINT) base = lib_tone(defaults >> 5);
    if (item == Q_GRAIN) base = defaults & 3u;
    return pm_range(a,item).value != base;
}

static bool pm_q_can_reset(const prismanta_app_t *a, int count, uint8_t defaults) {
    for (int i=0; i<count; ++i)
        if (pm_q_modified(a, pm_q_item(a,i), defaults)) return true;
    return false;
}

static void pm_q_adjust(prismanta_app_t *a, int dir) {
    const int item = pm_q_item(a, (int)a->row_index - 1);
    const pm_range_t r = pm_range(a,item);
    const int n = pm_clamp_i32(r.value + dir*r.step, r.lo, r.hi);
    switch (item) {
        case Q_STRENGTH: a->lut_strength = (uint8_t)n; break;
        case Q_WARM: a->wb_warm = (int8_t)n; break;
        case Q_TINT: a->wb_tint = (int8_t)n; break;
        case Q_CONTRAST: a->contrast = (int8_t)n; break;
        case Q_SHADOW: a->shadows = (int8_t)n; break;
        case Q_HIGHLIGHT: a->highlights = (int8_t)n; break;
        case Q_DIFFUSE: a->diffusion = (uint8_t)n; break;
        case Q_HALATION: a->halation = (uint8_t)n; break;
        case Q_GRAIN: a->grain_level = (uint8_t)n; break;
        case Q_SCAN: lib_step_scan(a,dir); break;
        default: break;
    }
}

static const char *pm_q_value(int item, int n, uint8_t lang, char buf[16]) {
    if (item == Q_DIFFUSE) {
        static const char *const frac[4] = {NULL, "1/8", "1/4", "1/2"};
        return (n >= 1 && n <= 3) ? frac[n] : pm_tr(lang, "关", "OFF");
    }
    if (item == Q_HALATION) {
        static const char *const pct[4] = {NULL, "30%", "60%", "100%"};
        return (n >= 1 && n <= 3) ? pct[n] : pm_tr(lang, "关", "OFF");
    }
    if (item >= Q_DIFFUSE) return pm_grain_label(lang,(uint8_t)n);
    if (item == Q_STRENGTH) {
        const uint32_t len = pm_u32_to_str((uint32_t)n,buf,16);
        buf[len] = '%'; buf[len+1u] = 0;
    } else (void)pm_i32_to_str_signed(n,buf,16);
    return buf;
}

static void pm_draw_tab_tune(const prismanta_app_t *a, pm_layer_t *fb) {
    static const char *const zh[] = {"强度","色温","色调","对比","阴影","高光","黑柔","光晕","颗粒","版本"};
    static const char *const en[] = {"Strength","Warmth","Tint","Contrast","Shadows","Highlights","Diffusion","Halation","Grain","Version"};
    if (!a->lut_index || !a->row_index) return;
    static const pm_symbol_t icons[] = {
        ICON_LEVEL, ICON_TEMP, ICON_TINT, ICON_CONTRAST, ICON_SHADOW,
        ICON_SUN, ICON_MIST, ICON_HALO, ICON_GRAIN, ICON_SCAN
    };
    const int lang = a->lang_id, focus = (int)a->row_index - 1;
    const int count = pm_tune_count(a);
    if (focus >= count) return;
    const int first = pm_clamp_i32(a->tune_first, 0, count-Q_VISIBLE);
    const int item = pm_q_item(a,focus);
    const uint8_t defaults = pm_q_defaults(a);
    pm_fill_rect(fb, 80, Q_VALUES-6, 800, 70, 10,11,13,pm_menu_opacity(a));
    if (fb->end > Q_RESET_Y && fb->first < STATUS_Y && pm_q_can_reset(a,count,defaults)) {
        const char *label = pm_tr(a->lang_id,"重置微调","Reset all");
        const int x = (960-pm_text_w(label,0)-44)/2;
        pm_fill_rect(fb,480-Q_RESET_W/2,Q_RESET_Y,Q_RESET_W,STATUS_Y-Q_RESET_Y,10,11,13,pm_menu_opacity(a));
        pm_stroke_rounded_rect(fb,x,Q_RESET_Y+7,34,27,4,242,242,242,255);
        for (int j=-8; j<=8; ++j)
            pm_fill_rect(fb,x+12,Q_RESET_Y+20+j,14-(j<0?-j:j)*3/2,1,242,242,242,255);
        pm_draw_text(fb,x+44,Q_RESET_Y+15,label,0,242,242,242,255);
    }
    if (first) pm_chevron(fb, 46, TAB_BAR_Y+TAB_BAR_H/2, -1, false);
    if (first+Q_VISIBLE < count) pm_chevron(fb, 914, TAB_BAR_Y+TAB_BAR_H/2, 1, false);
    for (int i=0; i<Q_VISIBLE; ++i) {
        const int x=Q_LEFT+i*Q_STEP;
        const int id=pm_q_item(a,first+i);
        const bool active=first+i==focus;
        pm_q_tab(fb, x, Q_STEP, icons[id], lang ? en[id] : zh[id], active, a->focus == PM_FOCUS_TOP);
        if (pm_q_modified(a,id,defaults))
            pm_fill_rounded_rect(fb,x+Q_STEP-15,TAB_BAR_Y+6,8,8,4,255,191,0,255);
    }
    if (a->focus == PM_FOCUS_TOP) pm_q_pointer(fb, Q_LEFT+(focus-first)*Q_STEP+Q_STEP/2);
    if (item==Q_SCAN) {
        prismanta_library_t *l=pm_lib(a);
        const unsigned v=lib_row(l,a->lut_index)[9]>>3;
        const uint8_t *scan=lib_scan(l,a->lut_index,v);
        char name[21];
        name[0] = name[20] = 0;
        if (scan && v) lib_copy((uint8_t *)name,scan+8,20u);
        pm_chevron(fb,170,Q_VALUES+29,-1,true);
        pm_chevron(fb,790,Q_VALUES+29,1,true);
        pm_q_label(fb,200,Q_VALUES+3,560,52,v ? name : pm_tr(a->lang_id,"标准","Standard"),
                   true, a->focus == PM_FOCUS_VALUE);
    } else {
        const pm_range_t range=pm_range(a,item);
        for (int i=-3;i<=3;i++) {
            const int n=range.value+i*range.step, x=480+112*i-54;
            if (n<range.lo || n>range.hi) continue;
            char label[16];
            pm_q_label(fb, x-1, Q_VALUES+3, 110, 52, pm_q_value(item,n,a->lang_id,label),
                       i == 0, a->focus == PM_FOCUS_VALUE);
        }
    }
}

/* Camera preferences */
/* Browsing groups and items never changes a preference. */
static const uint8_t pm_pref_groups[] = {PREF_KEY, PREF_TRANSPARENCY, PREF_SEPARATE, PREF_EFC,
                                         PREF_BOOT, PREF_RATIO, PREF_STAMP, PREFS_ROWS};
enum { SETTINGS_GROUPS = 5, PREF_GROUPS = 7 };
static int pm_group_base(const prismanta_app_t *a) {
    return a->tab_index == PRISMANTA_TAB_PICTURE ? SETTINGS_GROUPS : 0;
}
static int pm_tab_count(const prismanta_app_t *a) {
    return pm_group_base(a) ? PREF_GROUPS-SETTINGS_GROUPS : SETTINGS_GROUPS;
}
static int pm_pref_group(int row) {
    int group = 0;
    while (group < PREF_GROUPS-1 && row >= pm_pref_groups[group+1]) ++group;
    return group;
}
static bool pm_scan_visible(const prismanta_app_t *a) {
    return pm_lib(a) && (pm_lib(a)->editing.flags & PM_VIDEO_SCAN);
}
static int pm_group_rows(const prismanta_app_t *a, int group) {
    return pm_pref_groups[group+1]-pm_pref_groups[group] -
           (pm_pref_groups[group+1] == PREF_HZ+1 && !pm_scan_visible(a));
}
static void pm_frequency(prismanta_app_t *a, int delta) {
    prismanta_library_t *l = pm_lib(a);
    if (l) l->editing.frequency = (uint16_t)pm_clamp_i32(l->editing.frequency+delta,240,10000);
}
static int pm_pref_count(int row) {
    switch (row) {
        case PREF_RATIO: return PM_RATIO_COUNT;
        case PREF_KEY: return PRISMANTA_TRIGGER_KEYS;
        case PREF_HIDE: case PREF_OPEN: case PREF_STAMP: case PREF_CORNER: return 4;
        case PREF_SHUTTER: case PREF_ORDER: case PREF_STAMP_SIZE: return 3;
        case PREF_FONT: return PM_STAMP_FONTS;
        case PREF_INFO: case PREF_BOOT: case PREF_TRANSPARENCY: return 3;
        case PREF_UPDATE: return PRISMANTA_UPDATE_COUNT;
        case PREF_RELOAD: return 1;
        default: return 2;
    }
}
static int pm_pref_first(int row, int selected) {
    return row == PREF_RATIO ? pm_clamp_i32(selected-2,0,PM_RATIO_COUNT-5) : 0;
}
/* The saved flag bits are independent of menu order. */
static uint8_t pm_video_flag(int row) {
    switch (row) {
        case PREF_SEPARATE: return PM_VIDEO_SEPARATE;
        case PREF_LIMIT: return PM_VIDEO_EXTEND;
        case PREF_GATE: return PM_VIDEO_GATE;
        case PREF_SCAN: return PM_VIDEO_SCAN;
        default: return 0u;
    }
}
static int pm_pref_index(const prismanta_app_t *a, int row) {
    if (row == PREF_RATIO) return pm_lib(a) ? pm_lib(a)->editing_frame.ratio : 0;
    if (row >= PREF_STAMP) {
        if (!pm_lib(a)) return 0;
        const pm_stamp_t s = pm_lib(a)->editing_stamp;
        switch (row) {
            case PREF_STAMP: return s.color;
            case PREF_FONT: return s.font;
            case PREF_ORDER: return s.order;
            case PREF_STAMP_SIZE: return (s.size+1)%3;
            default: return s.corner;
        }
    }
    const uint8_t mask = pm_video_flag(row);
    if (mask) return pm_lib(a) && (pm_lib(a)->editing.flags & mask);
    switch (row) {
        case PREF_KEY: return prismanta_trigger_index(a->trigger_mode);
        case PREF_PRESS: return pm_trigger_hold(a->trigger_mode);
        case PREF_SHUTTER: return a->half_shutter_exit;
        case PREF_TUNE: return a->temporary_tune;
        case PREF_HIDE: return a->hide_after;
        case PREF_INFO: return a->effect_info;
        case PREF_SIZE: return a->large_text;
        case PREF_OPEN: return a->open_page;
        case PREF_RESTORE: return a->auto_apply;
        case PREF_BOOT: return a->boot_notice;
        case PREF_EFC: return a->efc_unlock;
        case PREF_UPDATE: case PREF_TRANSPARENCY:
            for (int i = 0; i < pm_pref_count(row); ++i)
                if (row == PREF_UPDATE ? pm_update_order[i] == a->update_mode :
                                         pm_transparency_order[i] == a->transparency) return i;
            break;
        default: break;
    }
    return 0;
}
static void pm_set_pref(prismanta_app_t *a, int row, unsigned i) {
    if (row >= PREF_RATIO && (!pm_lib(a) || pm_lib(a)->movie ||
                              a->grain_unavailable || a->texture_unavailable)) return;
    if (row == PREF_RATIO) {
        pm_lib(a)->editing_frame.ratio = (uint8_t)i;
        return;
    }
    if (row >= PREF_STAMP) {
        pm_stamp_t *s = &pm_lib(a)->editing_stamp;
        switch (row) {
            case PREF_STAMP: s->color = (uint8_t)i; break;
            case PREF_FONT: s->font = (uint8_t)i; break;
            case PREF_ORDER: s->order = (uint8_t)i; break;
            case PREF_STAMP_SIZE: s->size = (uint8_t)((i+2u)%3u); break;
            default: s->corner = (uint8_t)i; break;
        }
        return;
    }
    const uint8_t mask = pm_video_flag(row);
    if (mask) {
        prismanta_library_t *l = pm_lib(a);
        if (l) {
            l->editing.flags = (uint8_t)((l->editing.flags & ~mask) | (i ? mask : 0u));
        }
        return;
    }
    switch (row) {
        case PREF_KEY: a->trigger_mode = prismanta_trigger_pairs[i][pm_trigger_hold(a->trigger_mode)]; break;
        case PREF_PRESS: a->trigger_mode = prismanta_trigger_pairs[prismanta_trigger_index(a->trigger_mode)][i]; break;
        case PREF_SHUTTER: a->half_shutter_exit = (unsigned)i & 3u; break;
        case PREF_TUNE: a->temporary_tune = i != 0; break;
        case PREF_TRANSPARENCY: a->transparency = pm_transparency_order[i] & 3u; break;
        case PREF_HIDE: a->hide_after = i & 3u; break;
        case PREF_INFO: a->effect_info = i & 3u; break;
        case PREF_SIZE: a->large_text = i != 0; break;
        case PREF_OPEN: a->open_page = i & 3u; break;
        case PREF_RESTORE: a->auto_apply = i != 0; break;
        case PREF_BOOT: a->boot_notice = i & 3u; break;
        case PREF_UPDATE: a->update_mode = pm_update_order[i]; break;
        case PREF_EFC: a->efc_unlock = i != 0; break;
        default: break;
    }
}
static const char *pm_pref_value(const prismanta_app_t *a, int row, int i) {
    static const char *const keys[] = {"Fn1", "Fn2", "Fn3", "Fn4", "SET", "DISP"};
    static const char *const levels[][2] = {{"低","Low"},{"中","Medium"},{"高","High"}};
    static const char *const pages[][2] = {{"上次位置","Last position"},{"主菜单","Home"},{"胶片模拟","Film"},{"LUT","LUT"}};
    static const char *const delay[] = {"", "1 s", "2 s", "3 s"};
    static const char *const ratios[PM_RATIO_COUNT] = {"","1:1","4:5","9:16","3:2","16:9","1.85:1","2:1","2.39:1","65:24"};
    const uint8_t lang = a->lang_id;
    static const char *const colors[][2] = {{"关","Off"},{"经典橙","Classic orange"},{"柔红","Soft red"},{"暖黄","Warm yellow"}};
    static const char *const fonts[PM_STAMP_FONTS][2] = {
        {"经典","Classic"},{"短段","Short"},{"柔光","Soft"},{"宽体","Wide"},
        {"细体","Thin"},{"斜体","Italic"},{"点阵","Dot"}
    };
    static const char *const orders[][2] = {{"年月日","YY MM DD"},{"日月年","DD MM YY"},{"月日年","MM DD YY"}};
    static const char *const corners[][2] = {{"右下","Bottom right"},{"左下","Bottom left"},{"右上","Top right"},{"左上","Top left"}};
    static const char *const sizes[][2] = {{"小","Small"},{"中","Medium"},{"大","Large"}};
    const char *off = pm_tr(lang,"关","Off");
    switch (row) {
        case PREF_KEY: return keys[i];
        case PREF_RATIO: return i ? ratios[i] : pm_tr(lang,"原比例","Original");
        case PREF_STAMP: return colors[i][lang != 0u];
        case PREF_FONT: return fonts[i][lang != 0u];
        case PREF_ORDER: return orders[i][lang != 0u];
        case PREF_CORNER: return corners[i][lang != 0u];
        case PREF_STAMP_SIZE: return sizes[i][lang != 0u];
        case PREF_PRESS: return i ? pm_tr(lang,"长按","Long") : pm_tr(lang,"短按","Short");
        case PREF_SHUTTER: return i == 2 ? pm_tr(lang,"临时隐藏","Hide temporarily") : i ? pm_tr(lang,"退出菜单","Close menu") : pm_tr(lang,"保持菜单","Keep open");
        case PREF_TUNE: return i ? pm_tr(lang,"还原微调","Reset edits") : pm_tr(lang,"保留微调","Keep edits");
        case PREF_TRANSPARENCY: return levels[i][lang != 0u];
        case PREF_HIDE: return i ? delay[i] : off;
        case PREF_INFO: return i == 2 ? off : i ? pm_tr(lang,"常驻","Always") : pm_tr(lang,"短暂","Brief");
        case PREF_SIZE: return i ? pm_tr(lang,"大","Large") : pm_tr(lang,"标准","Standard");
        case PREF_OPEN: return pages[i][lang != 0u];
        case PREF_BOOT: return i == 2 ? off : i ? pm_tr(lang,"短暂","Brief") : pm_tr(lang,"完整","Full");
        case PREF_SEPARATE: return i ? pm_tr(lang,"独立","Separate") : pm_tr(lang,"共用","Shared");
        case PREF_LIMIT: return i ? pm_tr(lang,"延长","Extended") : pm_tr(lang,"原厂","Stock");
        case PREF_GATE: return i ? "4:3" : off;
        case PREF_UPDATE: return pm_update_label(lang, pm_update_order[i]);
        case PREF_RELOAD: return a->update_available ? pm_tr(lang,"发现新固件  MENU/SET","Update ready  MENU/SET")
                                                     : pm_tr(lang,"按 MENU/SET","Press MENU/SET");
        default: return i ? pm_tr(lang,"开","On") : off;
    }
}
/* Keep both touch rows fixed when the explanation changes or DISP toggles. */
#define PREF_ROW_H       64
#define PREF_ITEMS_Y     428
#define PREF_VALUES_Y    (PREF_ITEMS_Y + PREF_ROW_H)
#define PREF_HELP_BOTTOM (PREF_ITEMS_Y - 10)
#define PREF_HELP_TOP    (PREF_HELP_BOTTOM - 72)
#define PREF_TOAST_Y     (PREF_HELP_TOP - 44)

static const char *const pm_pref_help[PREFS_ROWS][2] = {
    [PREF_RATIO] = {"JPEG 按取景框裁切  RAW 保留原图","JPEG follows the frame. RAW stays uncropped."},
    [PREF_STAMP] = {"日期取自相机时钟","The date comes from the camera clock"},
    [PREF_FONT] = {"选择日期印记的字体","Choose the date stamp font"},
    [PREF_ORDER] = {"选择年月日的顺序","Choose the date format"},
    [PREF_STAMP_SIZE] = {"调整日期数字的大小","Set the size of the digits"},
    [PREF_CORNER] = {"日期印在画面内  竖拍时随照片转动","Inside the frame, rotating with the photo"},
    [PREF_KEY] = {"取景时打开菜单的按键","Key to open Prismanta in live view"},
    [PREF_PRESS] = {"短按或长按打开菜单","Tap or hold to open the menu"},
    [PREF_SHUTTER] = {"临时隐藏时松开快门返回菜单","Release the shutter to return after hiding"},
    [PREF_TUNE] = {"还原时清除上次的微调","Reset clears the previous adjustments"},
    [PREF_TRANSPARENCY] = {"高透明度可显示更多取景画面","High reveals more of the live view"},
    [PREF_HIDE] = {"转动拨轮再次显示列表","Turn a dial to show the list again"},
    [PREF_INFO] = {"短暂模式下确认后显示 2 s","Brief shows the look for 2 s"},
    [PREF_SIZE] = {"大字每页显示 5 个效果","Large shows five looks per page"},
    [PREF_OPEN] = {"按快捷键时打开的页面","Choose the opening page"},
    [PREF_RESTORE] = {"关闭后开机时使用原厂色彩","When off, start without a film or LUT"},
    [PREF_BOOT] = {"开机提示的显示时长","Startup message duration"},
    [PREF_SEPARATE] = {"独立时按拍摄模式保存效果和微调","Separate saves each mode's look and edits"},
    [PREF_LIMIT] = {"延长单次录像时长并保留原厂温度保护","Extend recording time and keep thermal protection"},
    [PREF_GATE] = {"使用 MP4 录制 4:3 视频时请关闭 4K 照片","Use MP4 and turn off 4K Photo for 4:3 video"},
    [PREF_SCAN] = {"微调快门频率可减少视频闪烁","Fine-tune shutter to reduce flicker"},
    [PREF_HZ] = {"仅在视频 M / S 模式生效","Video M / S mode only"},
    [PREF_UPDATE] = {"仅提示模式下打开菜单时显示更新提示","Notify only shows a message on menu open"},
    [PREF_RELOAD] = {"重载卡上的 Prismanta 固件","Reload Prismanta from the card"},
    [PREF_EFC] = {"开启后在原厂快门菜单中选择 EFC","Select EFC in the camera shutter menu"}
};
static const char *const pm_pref_hint[PREFS_ROWS][2] = {
    [PREF_STAMP] = {"日期只印在 JPEG 上","The date appears on the JPEG only"},
    [PREF_TUNE] = {"切换胶片或 LUT 时的微调设置","Adjustments when switching films or LUTs"},
    [PREF_HIDE] = {"自动收起胶片和 LUT 列表","Auto-hide film and LUT lists"},
    [PREF_INFO] = {"取景时显示当前效果和强度","Show the effect name and strength in live view"},
    [PREF_RESTORE] = {"开机时恢复上次使用的胶片或 LUT","Restore last film or LUT on startup"},
    [PREF_SEPARATE] = {"照片与视频的色彩设置","Photo and video color settings"},
    [PREF_GATE] = {"切换 4K 画幅后进入回放再返回取景","Enter and exit playback to apply 4K framing"},
    [PREF_SCAN] = {"仅在视频 M / S 模式生效","Video M / S mode only"},
    [PREF_HZ] = {"SET + 拨轮 0.1 Hz / 左右键 10 Hz","SET + dial 0.1 Hz / L/R 10 Hz"},
    [PREF_UPDATE] = {"设置新固件的自动加载方式","Choose when to load new firmware from the card"},
    [PREF_EFC] = {"第三方电子镜头可使用电子前帘快门","Enable EFC for third-party electronic lenses"}
};

static void pm_draw_pref_help(const prismanta_app_t *a, pm_layer_t *fb, int row, uint8_t lang) {
    const int bottom = row == PREF_RATIO ? PREF_VALUES_Y-10 : PREF_HELP_BOTTOM;
    if (fb->end <= bottom-72 || fb->first >= bottom) return;
    const char *title = pm_pref_hint[row][lang];
    if (row >= PREF_RATIO) {
        const prismanta_library_t *l = pm_lib(a);
        if (row > PREF_STAMP && !l->editing_stamp.color)
            title = pm_tr(lang,"选择颜色后开启日期印记","Choose a color to turn on the date stamp");
    } else if (!a->pref_help && row != PREF_EFC && row != PREF_GATE && row != PREF_SCAN && row != PREF_HZ) return;
    const char *detail = a->pref_help ? pm_pref_help[row][lang] : NULL;
    if (!title) {
        title = detail;
        detail = NULL;
    }
    if (!title) return;
    const int y = bottom - (detail ? 72 : 40);
    if (fb->end <= y) return;
    int width = pm_text_w(title,0);
    const int second = detail ? pm_text_w(detail,0) : 0;
    if (second > width) width = second;
    pm_fill_rounded_rect(fb,480-width/2-16,y,width+32,bottom-y,6,10,11,13,208);
    pm_draw_text_center(fb,CONTENT_X,y,CONTENT_W,40,title,0,255,255,255,255);
    if (detail)
        pm_draw_text_center(fb,CONTENT_X,y+32,CONTENT_W,40,detail,0,228,230,234,255);
}

static void pm_draw_tab_prefs(const prismanta_app_t *a, pm_layer_t *fb) {
    static const char *const groups[][2] = {
        {"操作","Controls"},{"显示","Display"},{"色彩","Color"},{"增强","Enhance"},{"系统","System"},
        {"画幅","Aspect"},{"日期印记","Date stamp"}
    };
    static const char *const items[PREFS_ROWS][2] = {
        {"菜单快捷键","Menu key"},{"按键方式","Press"},{"半按快门","Half-press"},{"菜单入口","Open to"},
        {"透明度","Transparency"},{"自动收起","Auto-hide"},{"效果显示","Show effect"},{"文字大小","Text size"},
        {"照片与视频","Photo / Video"},{"切换效果","Switch looks"},{"开机恢复","Restore on boot"},
        {"电子前帘","EFC"},{"录像时长","Rec. time"},{"Open Gate","Open Gate"},{"同步扫描","Sync scan"},{"快门频率","Shutter Hz"},
        {"启动提示","Startup notice"},{"加载新固件","Load new firmware"},{"重新加载固件","Reload firmware"},
        {NULL,NULL},
        {"颜色","Color"},{"字体","Font"},{"日期格式","Date format"},{"字号","Size"},{"位置","Position"}
    };
    const int row = pm_clamp_i32((int)a->row_index-1, 0, PREFS_ROWS-1);
    const int group = pm_pref_group(row);
    const uint8_t lang = a->lang_id != 0u;
    const int base = pm_group_base(a), tabs = pm_tab_count(a), step = CONTENT_W/tabs;
    for (int i = 0; i < tabs; ++i)
        pm_q_label(fb, CONTENT_X+i*step, TAB_BAR_Y, step, 52, groups[base+i][lang],
                   base+i == group, a->focus == PM_FOCUS_TOP);
    if (a->focus == PM_FOCUS_TOP) pm_q_pointer(fb, CONTENT_X+(group-base)*step+step/2);
    const int first = pm_pref_groups[group], count = pm_group_rows(a,group);
    const bool unavailable = ((pm_video_flag(row) || row == PREF_HZ) && !pm_lib(a)) ||
        (first >= PREF_RATIO && (!pm_lib(a) || pm_lib(a)->movie || a->grain_unavailable || a->texture_unavailable));
    if (!unavailable) pm_draw_pref_help(a,fb,row,lang);
    if (row == PREF_RATIO) {
        pm_fill_rect(fb,CONTENT_X,PREF_VALUES_Y,CONTENT_W,PREF_ROW_H,10,11,13,pm_menu_opacity(a));
    } else {
        if (fb->end <= PREF_ITEMS_Y) return;
        pm_fill_rect(fb,CONTENT_X,PREF_ITEMS_Y,CONTENT_W,2*PREF_ROW_H,10,11,13,pm_menu_opacity(a));
        pm_fill_rect(fb,CONTENT_X+12,PREF_VALUES_Y-1,CONTENT_W-24,2,255,255,255,78);
        for (int i = 0; i < count; ++i) {
            /* Round up to the first pixel that maps to each touch target. */
            const int x = CONTENT_X+(i*CONTENT_W+count-1)/count;
            const int pitch = CONTENT_X+((i+1)*CONTENT_W+count-1)/count-x;
            pm_q_label(fb,x+3,PREF_ITEMS_Y+6,pitch-6,PREF_ROW_H-12,items[first+i][lang],
                       first+i == row, a->focus == PM_FOCUS_ITEM);
        }
    }
    if (fb->end <= PREF_VALUES_Y) return;
    if (unavailable) {
        pm_draw_text_center(fb,CONTENT_X,PREF_VALUES_Y,CONTENT_W,PREF_ROW_H,
                            first >= PREF_RATIO ? pm_tr(lang,"JPEG 不可用","JPEG unavailable") :
                            pm_tr(lang,"请加载资源库","Load a library first"),0,240,240,240,255);
        return;
    }
    if (row == PREF_HZ) {
        const unsigned hz = pm_lib(a)->editing.frequency;
        char value[18];
        const unsigned len = pm_u32_to_str(hz/10u,value,sizeof(value));
        value[len] = '.';
        value[len+1] = (char)('0'+hz%10u);
        value[len+2] = 0;
        pm_str_append(value,sizeof(value)," Hz");
        const char *const labels[] = {"-10","-0.1",value,"+0.1","+10"};
        for (int i=0; i<5; ++i)
            pm_q_label(fb,CONTENT_X+i*step,PREF_VALUES_Y+6,step,PREF_ROW_H-12,labels[i],i==2,a->focus == PM_FOCUS_VALUE);
        return;
    }
    const int n = row == PREF_RATIO ? 5 : pm_pref_count(row), w = CONTENT_W/n;
    const int selected = pm_pref_index(a,row), start = pm_pref_first(row,selected);
    const int width = n == 1 ? 460 : pm_clamp_i32(w-4,0,220);
    for (int i = 0; i < n; ++i)
        pm_q_label(fb, CONTENT_X+i*w+(w-width)/2,PREF_VALUES_Y+6,width,PREF_ROW_H-12,pm_pref_value(a,row,start+i),
                   start+i == selected, a->focus == PM_FOCUS_VALUE);
    if (start) pm_chevron(fb,CONTENT_X+7,PREF_VALUES_Y+PREF_ROW_H/2,-1,false);
    if (start+n < pm_pref_count(row)) pm_chevron(fb,CONTENT_X+CONTENT_W-7,PREF_VALUES_Y+PREF_ROW_H/2,1,false);
}

static void pm_draw_menu_deck(const prismanta_app_t *app, pm_layer_t *fb) {
    const pm_theme_t th = pm_get_theme(app->accent_mode);
    const uint8_t lang = app->lang_id;

    if (fb->first < HEADER_H) {
        pm_fill_rect(fb, 0, 0, 960, HEADER_H, 10,11,13,pm_menu_opacity(app));
        pm_fill_rect(fb, 0, HEADER_H-2, 960, 2, 255,191,0,255);
    }
    const int toast_y = pm_in_prefs(app) ? PREF_TOAST_Y : 355;
    if (pm_lib(app) && pm_lib(app)->error) {
        pm_fill_rounded_rect(fb,360,toast_y,240,31,6,28,29,34,245);
        pm_draw_text_center(fb,360,toast_y,240,31,pm_lib(app)->error==1u?pm_tr(lang,"读取失败","Read failed"):pm_tr(lang,"保存失败","Save failed"),0,255,195,126,255);
    } else if (pm_lib(app) && pm_lib(app)->notice_ms) {
        const char *msg;
        switch (pm_lib(app)->video_notice) {
        case PM_NOTICE_REMOVED: msg=pm_tr(lang,"已取消收藏","Removed from favorites"); break;
        case PM_VIDEO_BUSY: msg=pm_tr(lang,"拍摄结束后再试","Try again after shooting"); break;
        case PM_VIDEO_FORMAT: msg=pm_tr(lang,"请关闭 4K 照片并选择 MP4","Turn off 4K Photo and select MP4"); break;
        default: msg=pm_tr(lang,"视频设置未生效","Video settings not applied"); break;
        }
        const int width = pm_text_w(msg,0) + 32;
        const int left = (960 - width)/2;
        pm_fill_rounded_rect(fb,left,toast_y,width,31,6,28,29,34,245);
        pm_draw_text_center(fb,left,toast_y,width,31,msg,0,255,195,126,255);
    } else if (app->update_available) {
        pm_fill_rounded_rect(fb,270,toast_y,420,31,6,28,29,34,245);
        pm_draw_text_center(fb,270,toast_y,420,31,
                            pm_tr(lang,"发现新固件 / 可在设置中重载","Update ready, reload in Settings"),
                            0,th.r,th.g,th.b,255);
    }
    if (app->home) {
        pm_draw_home(app, fb);
        return;
    }
    if (pm_picker(app)) {
        if (fb->first < HEADER_H+8) pm_draw_groups(app, fb);
        if (fb->end <= CONTENT_Y-4) return;
        pm_fill_rect(fb, CONTENT_X-12, CONTENT_Y-4, CONTENT_W+24, CONTENT_H+8, 10,11,13,pm_menu_opacity(app));
    }
    switch (app->tab_index) {
        case PRISMANTA_TAB_FILMS: pm_draw_tab_films(app, &th, fb); break;
        case PRISMANTA_TAB_LUTS: pm_draw_tab_luts(app, &th, fb); break;
        case PRISMANTA_TAB_TUNE: pm_draw_tab_tune(app, fb); break;
        default: pm_draw_tab_prefs(app, fb); break;
    }
}

/* =========================================================================
 * State manipulation helpers
 * ========================================================================= */

static void pm_step_lut(prismanta_app_t *app, int32_t dir) {
    const int32_t n = (int32_t)pm_visible(app) + 1;
    if (n > 1) pm_choose(app, (uint16_t)(((int32_t)pm_cursor(app) + (dir % n) + n) % n));
}

static void pm_flush_steps(prismanta_app_t *a) {
    prismanta_library_t *l = pm_lib(a);
    if (!l || !l->pending_steps) return;
    if (a->menu_open && pm_picker(a)) pm_step_lut(a, l->pending_steps);
    l->pending_steps = 0;
}

void prismanta_library_input_batch(prismanta_app_t *app, bool begin) {
    prismanta_library_t *l = pm_lib(app);
    if (!l) return;
    pm_flush_steps(app);
    l->batching = begin ? 1u : 0u;
}

static void pm_step_top(prismanta_app_t *a, int dir) {
    if (pm_picker(a)) {
        pm_change_group(a, dir, 0);
    } else if (pm_in_prefs(a)) {
        const int group = pm_pref_group((int)a->row_index - 1);
        const int base = pm_group_base(a), tabs = pm_tab_count(a);
        a->row_index = (uint8_t)(1 + pm_pref_groups[base + (group-base+dir+tabs)%tabs]);
        if (a->row_index == PREF_RATIO+1u && a->focus == PM_FOCUS_ITEM) a->focus = PM_FOCUS_VALUE;
    } else {
        const int rows = pm_tune_count(a);
        a->row_index = (uint8_t)(((int)a->row_index - 1 + rows + dir) % rows + 1);
    }
}

static void pm_pref_key(prismanta_app_t *a, prismanta_key_t key, int dir) {
    const int row = (int)a->row_index - 1;
    const int group = pm_pref_group(row);
    if (key == PRISMANTA_KEY_FN2) {
        a->focus = PM_FOCUS_TOP;
    } else if (key != PRISMANTA_KEY_LEFT && key != PRISMANTA_KEY_RIGHT &&
               key != PRISMANTA_KEY_ADJUST_PREV && key != PRISMANTA_KEY_ADJUST_NEXT) {
        return;
    }
    if (a->focus == PM_FOCUS_TOP) {
        pm_step_top(a, dir);
    } else if (a->focus == PM_FOCUS_ITEM) {
        const int first = pm_pref_groups[group], count = pm_group_rows(a,group);
        a->row_index = (uint8_t)(1 + first + (row - first + dir + count) % count);
    } else if (row == PREF_HZ) {
        const bool fine = key == PRISMANTA_KEY_ADJUST_PREV || key == PRISMANTA_KEY_ADJUST_NEXT;
        pm_frequency(a, fine ? dir : dir*100);
    } else {
        const int count = pm_pref_count(row);
        pm_set_pref(a, row, (unsigned)((pm_pref_index(a,row) + dir + count) % count));
    }
}



void prismanta_app_init(prismanta_app_t *app, const prismanta_hal_t *hal) {
    if (app == NULL) {
        return;
    }
    /* Re-initializing the session's owner app: undo any active body switch
     * before dropping the session, so a re-init never strands the body in a
     * switched style. */
    if (g_style.owner == app) {
        if (g_style.tag_active != 0u && hal != NULL && hal->photo_style_set != NULL) {
            hal->photo_style_set(g_style.saved_s, g_style.saved_c);
        }
        pm_zero_style();
    }
    pm_zero_app(app);
    app->hal = hal;
    app->menu_open = 1u;
    app->home = true;
    app->lang_id = 1u;
    app->tab_index = (uint8_t)PRISMANTA_TAB_FILMS;
    app->row_index = 1u;
    app->lut_index = 0u;
    app->last_lut_index = 1u;
    app->film_cursor = 0u;
    app->lut_cursor = 0u;
    app->lut_strength = 100u;
    app->wb_warm = 0;
    app->wb_tint = 0;
    app->contrast = 0;
    app->grain_level = (uint8_t)PRISMANTA_GRAIN_OFF;
    app->guide_mode = (uint8_t)PRISMANTA_GUIDE_OFF;
    app->guide_dim = 2u; /* 60% */
    app->guide_safe = 0u;
    app->trigger_mode = (uint8_t)PRISMANTA_TRIGGER_FN4_CLICK;
    app->accent_mode = (uint8_t)PRISMANTA_ACCENT_AMBER;
    app->update_mode = (uint8_t)PRISMANTA_UPDATE_AUTO;
    app->auto_apply = 1u;
    app->half_shutter_exit = 2u;
    app->update_available = 0u;
    app->reload_requested = 0u;
}

int prismanta_app_attach_lut_pack(prismanta_app_t *app, const uint8_t *data, size_t len) {
    if (app == NULL || data == NULL || len < PRISMANTA_NLUT_HEADER_LEN) {
        return -1;
    }
    if (data[0] != 'N' || data[1] != 'L' || data[2] != 'U' || data[3] != 'T') {
        return -2;
    }
    const uint16_t count = pm_read_le16(data + 4u);
    const uint16_t rec_size = pm_read_le16(data + 6u);
    if (rec_size < PRISMANTA_NLUT_REC_SIZE || count == 0u) {
        return -3;
    }
    if ((size_t)count > (len - PRISMANTA_NLUT_HEADER_LEN) / (size_t)rec_size) {
        return -4;
    }
    app->lut_pack_data = data;
    app->lut_pack_len = PRISMANTA_NLUT_HEADER_LEN + (uint32_t)count * rec_size;
    app->lut_count = count;
    app->lut_rec_size = rec_size;
    app->lut_index = 1u;
    app->last_lut_index = 1u;
    app->film_cursor = (uint16_t)(app->tab_index != PRISMANTA_TAB_LUTS);
    app->lut_cursor = (uint16_t)(app->tab_index == PRISMANTA_TAB_LUTS);
    pm_notify_hal_lut(app);
    return 0;
}

int prismanta_app_load_lut_pack(prismanta_app_t *app, const char *path, uint8_t *buf, size_t cap) {
    if (app == NULL || app->hal == NULL || app->hal->file_read == NULL ||
        path == NULL || buf == NULL || cap == 0u) {
        return -1;
    }
    size_t out_len = 0u;
    const int rc = app->hal->file_read(path, buf, cap, &out_len);
    if (rc != 0 || out_len < PRISMANTA_NLUT_HEADER_LEN || out_len > cap) {
        return -2;
    }
    return prismanta_app_attach_lut_pack(app, buf, out_len);
}

void prismanta_app_set_hud(prismanta_app_t *app, uint8_t guide_mode, uint8_t dim_level, uint8_t safe_on) {
    if (app == NULL) {
        return;
    }
    app->guide_mode = guide_mode < PRISMANTA_GUIDE_COUNT ? guide_mode : (uint8_t)PRISMANTA_GUIDE_OFF;
    app->guide_dim = dim_level <= 3u ? dim_level : 2u;
    app->guide_safe = safe_on <= 2u ? safe_on : (safe_on ? 1u : 0u);
}

int prismanta_app_is_lut_active(const prismanta_app_t *app) {
    if (app == NULL || app->lut_strength == 0u) {
        return 0;
    }
    return prismanta_active_table(app) != NULL ? 1 : 0;
}

/* =========================================================================
 * Photo Style base-tag auto-switch
 * ========================================================================= */
/* Tag protocol bytes live in the camera resource record: +21/+22 hold the
 * 'P','S' magic and +23 the PRISMANTA_STYLE_* tag.
 * The record starts PRISMANTA_NLUT_TBL_OFFSET bytes before the node table. */
#define PM_STYLE_TAG_OFF 21u
#define PM_STYLE_NOTIFY_MS 2600u

static uint8_t pm_active_style_tag(const prismanta_app_t *app) {
    if (!prismanta_app_is_lut_active(app)) {
        return 0u;
    }
    const uint8_t *table = prismanta_active_table(app);
    if (table == NULL) {
        return 0u;
    }
    prismanta_library_t *l = pm_lib(app);
    if (l && app->lut_index > l->films) {
        const unsigned choice = lib_row(l, app->lut_index)[9] >> 3;
        if (choice) return pm_body_choices[choice];
    }
    const uint8_t *rec = table - PRISMANTA_NLUT_TBL_OFFSET;
    return (rec[PM_STYLE_TAG_OFF] == 'P' && rec[PM_STYLE_TAG_OFF + 1u] == 'S')
               ? rec[PM_STYLE_TAG_OFF + 2u]
               : 0u;
}

static const char *pm_style_tag_name(uint8_t tag, uint8_t lang) {
    switch (tag) {
    case PRISMANTA_STYLE_STD: return pm_tr(lang, "标准", "Standard");
    case PRISMANTA_STYLE_NAT: return pm_tr(lang, "自然", "Natural");
    case PRISMANTA_STYLE_VLOG: return "V-Log L";
    case PRISMANTA_STYLE_CNEV2: return "Cinelike V2";
    case PRISMANTA_STYLE_VIVD: return pm_tr(lang, "鲜明", "Vivid");
    case PRISMANTA_STYLE_LMONOD: return "L.Monochrome D";
    case PRISMANTA_STYLE_PORT: return pm_tr(lang, "人像", "Portrait");
    case PRISMANTA_STYLE_LAND: return pm_tr(lang, "风景", "Landscape");
    case PRISMANTA_STYLE_LMONO: return "L.Monochrome";
    case PRISMANTA_STYLE_CNED2: return "Cinelike D2";
    case PRISMANTA_STYLE_LCLASN: return "L.Classic Neo";
    case PRISMANTA_STYLE_709L: return "Like709";
    case PRISMANTA_STYLE_FLAT: return "Flat";
    case PRISMANTA_STYLE_LEICAMONO: return "LEICA Monochrome";
    case PRISMANTA_STYLE_MONO: return pm_tr(lang, "单色", "Monochrome");
    case PRISMANTA_STYLE_CNED: return "Cinelike D";
    case PRISMANTA_STYLE_CNEV: return "Cinelike V";
    case PRISMANTA_STYLE_CUST: return pm_tr(lang, "自定义", "Custom");
    case PRISMANTA_STYLE_SCNY: return pm_tr(lang, "风景", "Scenery");
    default: return "Unknown";
    }
}

static void pm_style_notify(prismanta_app_t *app, uint8_t id, uint8_t tag) {
    g_style.notify_id = id;
    g_style.notify_tag = tag;
    g_style.notify_ms = PM_STYLE_NOTIFY_MS;
    if (app->hal != NULL && app->hal->log_msg != NULL) {
        char msg[64];
        const char *name = pm_style_tag_name(tag, 1u);
        switch (id) {
        case PM_NOTIFY_SWITCHED:
            pm_str_copy(msg, sizeof(msg), "photo-style: body switched to ");
            pm_str_append(msg, sizeof(msg), name);
            break;
        case PM_NOTIFY_APPROX:
            pm_str_copy(msg, sizeof(msg), "photo-style: approximating with ");
            pm_str_append(msg, sizeof(msg), name);
            break;
        case PM_NOTIFY_RESTORED:
            pm_str_copy(msg, sizeof(msg), "photo-style: body style restored");
            break;
        case PM_NOTIFY_CONFLICT:
            pm_str_copy(msg, sizeof(msg), "photo-style: manual body style change detected");
            break;
        default:
            pm_str_copy(msg, sizeof(msg), "photo-style: no auto-switch for ");
            pm_str_append(msg, sizeof(msg), name);
            break;
        }
        app->hal->log_msg(msg);
    }
}

void prismanta_app_update_photo_style(prismanta_app_t *app) {
    if (app == NULL || app->hal == NULL || app->hal->photo_style_map == NULL ||
        app->hal->photo_style_get == NULL || app->hal->photo_style_set == NULL) {
        return;
    }
    if (g_style.owner != app) {
        /* A different app took over: drop any stale session state. */
        pm_zero_style();
        g_style.owner = app;
    }
    const uint8_t tag = pm_active_style_tag(app);
    if (g_style.kept_log) {
        if (tag == PRISMANTA_STYLE_VLOG) return;
        g_style.kept_log = false;
    }
    uint8_t applied = tag;
    int mapped = tag != 0u ? app->hal->photo_style_map(tag) : -1;
    /* Prefer a native match. Keep the original tag for session tracking. */
    if (mapped < 0) {
        switch (tag) {
        case PRISMANTA_STYLE_LEICAMONO: applied = PRISMANTA_STYLE_LMONOD; break;
        case PRISMANTA_STYLE_CNED2: applied = PRISMANTA_STYLE_CNED; break;
        case PRISMANTA_STYLE_CNEV2: applied = PRISMANTA_STYLE_CNEV; break;
        default: break;
        }
        if (applied != tag) mapped = app->hal->photo_style_map(applied);
    }

    if (g_style.tag_active != 0u) {
        uint8_t s = 0u, c = 0u;
        app->hal->photo_style_get(&s, &c);
        if (tag == g_style.tag_active && mapped == (int)s && mapped == (int)c) {
            return; /* Steady state: our switch is in effect. */
        }
        if (tag == g_style.tag_active && mapped >= 0) {
            /* Same LUT, but the body bytes diverged: the user changed the
             * style by hand. Never fight them mid-LUT; restore on cancel. */
            if (g_style.conflict == 0u) {
                g_style.conflict = 1u;
                pm_style_notify(app, PM_NOTIFY_CONFLICT, tag);
            }
            return;
        }
        /* The LUT changed or was deactivated: restore the saved bytes. */
        app->hal->photo_style_set(g_style.saved_s, g_style.saved_c);
        pm_style_notify(app, PM_NOTIFY_RESTORED, g_style.tag_active);
        g_style.tag_active = 0u;
        g_style.conflict = 0u;
        /* Fall through: a newly activated LUT may need its own switch. */
    }

    if (tag == 0u) {
        g_style.warned_tag = 0u;
        return;
    }
    if (mapped < 0) {
        if (tag == PRISMANTA_STYLE_VLOG && app->native_log) return;
        if (g_style.warned_tag != tag) {
            g_style.warned_tag = tag;
            pm_style_notify(app, PM_NOTIFY_UNSUPPORTED, tag);
        }
        return;
    }
    g_style.warned_tag = 0u;
    if (g_style.tag_active == tag) {
        return;
    }
    {
        uint8_t s = 0u, c = 0u;
        app->hal->photo_style_get(&s, &c);
        /* Check the actual pair after restoring any previous LUT. A custom
         * Log slot can carry user tuning that the fixed Log slot lacks. */
        if (tag == PRISMANTA_STYLE_VLOG && app->hal->photo_style_is_log != NULL &&
            app->hal->photo_style_is_log(s, c)) {
            g_style.kept_log = true;
            return;
        }
        g_style.saved_s = s;
        g_style.saved_c = c;
        app->hal->photo_style_set((uint8_t)mapped, (uint8_t)mapped);
        g_style.tag_active = tag;
        pm_style_notify(app, applied == tag ? PM_NOTIFY_SWITCHED : PM_NOTIFY_APPROX, applied);
    }
}

uint32_t prismanta_app_notice_ms(const prismanta_app_t *app) {
    return g_style.owner == app ? g_style.notify_ms : 0u;
}

uint32_t prismanta_redraw_ms(const prismanta_app_t *a) {
    uint32_t notice = prismanta_app_notice_ms(a);
    if (a->menu_open && pm_lib(a) && pm_lib(a)->notice_ms && (!notice || pm_lib(a)->notice_ms < notice))
        notice = pm_lib(a)->notice_ms;
    if (a->comparing) return notice;
    return notice && (!a->display_ms || notice < a->display_ms) ? notice : a->display_ms;
}

static void pm_reset_idle(prismanta_app_t *a) {
    if (!a->menu_open) return;
    a->collapsed = false;
    a->display_ms = pm_picker(a) && !a->peek_mode ? (uint16_t)(1000u * a->hide_after) : 0u;
}

bool prismanta_app_advance_time(prismanta_app_t *app, uint32_t dt_ms) {
    app->elapsed_ms += dt_ms;
    prismanta_library_t *l = pm_lib(app);
    const bool hide_notice = l && app->menu_open && l->notice_ms && l->notice_ms <= dt_ms;
    if (l && app->menu_open && l->notice_ms)
        l->notice_ms = hide_notice ? 0u : (uint16_t)(l->notice_ms-dt_ms);
    const uint32_t left = prismanta_app_notice_ms(app);
    if (left) g_style.notify_ms = dt_ms >= left ? 0u : (uint16_t)(left - dt_ms);
    if (app->comparing) return hide_notice || (left && dt_ms >= left);
    const bool expired = app->display_ms && dt_ms >= app->display_ms;
    if (expired) {
        app->display_ms = 0u;
        app->collapsed = app->menu_open && pm_picker(app) && !app->peek_mode;
    } else if (app->display_ms) {
        app->display_ms = (uint16_t)(app->display_ms - dt_ms);
    }
    return hide_notice || expired || (left && dt_ms >= left);
}

static void pm_draw_style_notify(const prismanta_app_t *app, pm_layer_t *fb) {
    if (fb->end <= 84 || fb->first >= 118 || !prismanta_app_notice_ms(app)) {
        return;
    }
    const uint8_t lang = app->lang_id;
    char text[64];
    const char *name = pm_style_tag_name(g_style.notify_tag, lang);
    switch (g_style.notify_id) {
    case PM_NOTIFY_SWITCHED:
    case PM_NOTIFY_APPROX:
        pm_str_copy(text, sizeof(text), pm_tr(lang, "格调已切换为 ", "Photo Style set to "));
        pm_str_append(text, sizeof(text), name);
        if (g_style.notify_id == PM_NOTIFY_APPROX)
            pm_str_append(text, sizeof(text), pm_tr(lang, " (近似)", " (approx.)"));
        break;
    case PM_NOTIFY_RESTORED:
        pm_str_copy(text, sizeof(text), pm_tr(lang, "已恢复原格调", "Original Photo Style restored"));
        break;
    case PM_NOTIFY_CONFLICT:
        pm_str_copy(text, sizeof(text), pm_tr(lang, "机身格调已调整", "Manual style change detected"));
        break;
    default:
        if (g_style.notify_tag == PRISMANTA_STYLE_CUST || g_style.notify_tag == PRISMANTA_STYLE_VLOG) {
            pm_str_copy(text, sizeof(text), pm_tr(lang, "请用机身选择 ", "Select on camera: "));
            pm_str_append(text, sizeof(text), name);
        } else {
            pm_str_copy(text, sizeof(text), name);
            pm_str_append(text, sizeof(text), pm_tr(lang, " 未自动切换", " - no auto-switch"));
        }
        break;
    }
    const int32_t tw = pm_text_w(text, 0);
    const int32_t w = tw + 32;
    const int32_t x = ((int32_t)fb->width - w) / 2;
    pm_fill_rounded_rect(fb, x, 84, w, 34, 10, 16, 19, 22, 234);
    pm_draw_text_center(fb, x, 84, w, 34, text, 0, 255, 202, 50, 255);
}

static void pm_remember_position(prismanta_app_t *a) {
    const bool top = a->focus == PM_FOCUS_TOP;
    switch (a->tab_index) {
        case PRISMANTA_TAB_PICTURE:
            if (pm_lib(a)) {
                pm_lib(a)->picture_row = a->row_index;
                pm_lib(a)->picture_focus = a->focus;
            }
            break;
        case PRISMANTA_TAB_PREFS:
            a->pref_row = a->row_index & 31u;
            a->pref_focus = a->focus;
            break;
        case PRISMANTA_TAB_TUNE:  a->tune_top = top; break;
        case PRISMANTA_TAB_FILMS: a->film_top = top; break;
        case PRISMANTA_TAB_LUTS:  a->lut_top = top; break;
    }
}

static void pm_restore_picker_focus(prismanta_app_t *a) {
    const bool top = a->tab_index == PRISMANTA_TAB_FILMS ? a->film_top : a->lut_top;
    a->focus = top && pm_group_count(a) > 1u ? PM_FOCUS_TOP : PM_FOCUS_VALUE;
}

static void pm_enter(prismanta_app_t *a) {
    prismanta_library_t *l = pm_lib(a);
    a->home = false;
    a->row_index = 1u;
    a->previous = a->lut_index;
    a->original[4] = (uint8_t)pm_quick_active(a);
    if (a->tab_index == PRISMANTA_TAB_PICTURE) {
        a->pref_help = false;
        a->focus = PM_FOCUS_VALUE;
        a->row_index = PREF_RATIO+1u;
        if (l) {
            l->editing_frame = l->frame;
            l->editing_stamp = l->stamp;
            if (l->picture_row) {
                a->row_index = l->picture_row;
                a->focus = l->picture_focus & 3u;
            }
        }
        return;
    }
    if (a->tab_index == PRISMANTA_TAB_PREFS) {
        a->pref_help = false;
        if (l) l->editing = l->video;
        a->focus = a->pref_row ? a->pref_focus : PM_FOCUS_ITEM;
        if (a->pref_row) a->row_index = a->pref_row;
        if (a->row_index == PREF_HZ + 1u && !pm_scan_visible(a))
            a->row_index = PREF_SCAN + 1u;
        a->original[0] = a->trigger_mode;
        a->original[1] = lib_controls(a);
        a->original[2] = lib_display(a);
        a->original[3] = a->update_mode;
        a->original[4] = a->efc_unlock ? 1u : 0u;
        return;
    }
    if (l) {
        l->pinned = a->lut_index ? l->current : PM_CACHE_SIZE;
        pm_headings(a);
        pm_filter(a, l->groups[a->tab_index]);
        if (!l->visible || (a->lut_index && !pm_other_category_active(a) && !l->cursor)) {
            pm_filter(a, 1u);
        }
    }
    pm_restore_picker_focus(a);
}

static void pm_tune(prismanta_app_t *a) {
    if (!pm_picker(a) || !pm_cursor(a) || !a->lut_index || pm_other_category_active(a)) return;
    pm_remember_position(a);
    prismanta_library_t *l = pm_lib(a);
    if (l) {
        l->tune_pin = l->current;
        l->original_variant = lib_row(l, a->lut_index)[9];
    }
    lib_put(a->original+5,lib_photo(a),2u);
    a->original[0] = a->lut_strength;
    a->original[1] = (uint8_t)a->wb_warm;
    a->original[2] = (uint8_t)a->wb_tint;
    a->original[3] = (uint8_t)a->contrast;
    a->original[4] = (uint8_t)((a->original[4] & 1u) | ((unsigned)a->grain_level << 1));
    a->tab_index = PRISMANTA_TAB_TUNE;
    a->focus = PM_FOCUS_VALUE;
    if (a->tune_top) a->focus = PM_FOCUS_TOP;
    a->row_index = a->tune_row ? a->tune_row : 1u;
    pm_follow_tune_row(a);
}

/* Only commit on SET or shutter. A preview must not change the saved card
 * revision. Keep the original cache entry pinned for immediate cancellation. */
static void pm_finish_pins(prismanta_app_t *a, bool apply) {
    prismanta_library_t *l = pm_lib(a);
    if (!l) return;
    if (l->video_notice == PM_NOTICE_REMOVED) l->notice_ms = 0;
    for (uint16_t i = 1u; i <= a->lut_count; ++i) {
        uint8_t *s = lib_row(l, i);
        if (s[9] & PM_TOGGLE) {
            s[9] &= (uint8_t)~PM_TOGGLE;
            if (apply) s[9] ^= PM_UNLISTED;
        }
    }
    /* Pinning survives a temporary tuning change, even when switching away
     * and removing the current LUT in the same operation. */
    if (l->temporary_pos)
        l->saved_row[9] = (uint8_t)((l->saved_row[9] & ~PM_UNLISTED) |
                                   (lib_row(l,l->temporary_pos)[9] & PM_UNLISTED));
    if (apply && l->temporary_pos && (l->temporary_pos != a->lut_index || !a->temporary_tune)) {
        if (l->temporary_pos != a->lut_index)
            lib_copy(lib_row(l,l->temporary_pos), l->saved_row, sizeof(l->saved_row));
        l->temporary_pos = 0u;
    }
    /* Keep the preview in RAM until another effect is confirmed. Only the
     * original tuning and scan go to the card, even on an unrelated save. */
    if (apply && l->tune_pin < PM_CACHE_SIZE && a->temporary_tune && !l->temporary_pos && a->lut_index) {
        l->temporary_pos = a->lut_index;
        lib_copy(l->saved_row, lib_row(l,a->lut_index), sizeof(l->saved_row));
        if (a->lut_index <= l->films) l->saved_row[9] = (uint8_t)((l->original_variant & 0xfau) |
            (l->saved_row[9] & PM_UNLISTED));
    }
    if (apply && l->tune_pin < PM_CACHE_SIZE && a->lut_index && a->lut_index <= l->films) {
        uint8_t *flags = lib_row(l, a->lut_index) + 9;
        if ((*flags >> 3) != (l->original_variant >> 3)) *flags |= 2u;
    }
    l->tune_pin = l->pinned = PM_CACHE_SIZE;
}

void prismanta_app_close_menu(prismanta_app_t *a) {
    if (!a || !a->menu_open) return;
    a->comparing = false;
    prismanta_library_t *l = pm_lib(a);
    if (l && !a->home && a->tab_index == PRISMANTA_TAB_PREFS &&
        (l->editing.flags != l->video.flags || l->editing.frequency != l->video.frequency)) {
        const unsigned result = a->hal && a->hal->video_apply ? a->hal->video_apply(l->editing) : PM_VIDEO_OK;
        prismanta_video_notice(a,result);
        if (result == PM_VIDEO_BUSY || result == PM_VIDEO_FORMAT || result == PM_VIDEO_FAILED) {
            a->peek_mode = false;
            return;
        }
        if ((l->editing.flags & PM_VIDEO_SEPARATE) && !(l->video.flags & PM_VIDEO_SEPARATE)) {
            l->other_active = a->lut_index;
            l->other_last = a->last_lut_index;
            for (uint16_t i=1; i<=a->lut_count; ++i) {
                uint8_t *r = lib_row(l,i);
                lib_grade(r+12,i==l->temporary_pos ? l->saved_row : r);
            }
        }
        l->video = l->editing;
        if (!(l->video.flags & PM_VIDEO_SEPARATE)) l->movie = false;
    }
    if (!a->home && a->tab_index == PRISMANTA_TAB_PREFS && a->hal && a->hal->efc_apply)
        a->hal->efc_apply(a->efc_unlock);
    a->collapsed = false;
    if (l && !a->home && a->tab_index == PRISMANTA_TAB_PICTURE) {
        l->stamp = l->editing_stamp;
        l->frame = l->editing_frame;
    }
    a->display_ms = !a->home && !pm_in_prefs(a) && a->lut_index &&
                    a->effect_info == PRISMANTA_INFO_BRIEF ? 2000u : 0u;
    if (!a->home) {
        pm_remember_position(a);
        pm_finish_pins(a, true);
        if (a->lut_index) a->last_lut_index = a->lut_index;
        if (pm_lib(a)) (void)prismanta_library_save(a);
    }
    a->menu_open = 0u;
    a->peek_mode = false;
}

static void pm_back(prismanta_app_t *a) {
    if (a->peek_mode) {
        a->peek_mode = false;
        return; /* Preserve the current setting or tuning parameter. */
    }
    if (a->home) {
        prismanta_app_close_menu(a);
        return;
    }
    pm_remember_position(a);
    if (a->tab_index == PRISMANTA_TAB_TUNE) {
        prismanta_library_t *l = pm_lib(a);
        if (l && l->tune_pin < PM_CACHE_SIZE) {
            lib_row(l, a->lut_index)[9] = l->original_variant;
            l->current = l->tune_pin;
            l->tune_pin = PM_CACHE_SIZE;
        }
        a->lut_strength = a->original[0];
        a->wb_warm = (int8_t)a->original[1];
        a->wb_tint = (int8_t)a->original[2];
        a->contrast = (int8_t)a->original[3];
        a->grain_level = a->original[4] >> 1;
        lib_set_photo(a,pm_read_le16(a->original+5));
        a->tab_index = pm_quick_active(a) ? PRISMANTA_TAB_LUTS : PRISMANTA_TAB_FILMS;
        pm_restore_picker_focus(a);
    } else {
        if (a->tab_index == PRISMANTA_TAB_PREFS) {
            if (pm_lib(a)) pm_lib(a)->editing = pm_lib(a)->video;
            a->trigger_mode = a->original[0];
            lib_preferences(a, a->original[1], a->original[2]);
            a->update_mode = a->original[3];
            a->efc_unlock = (a->original[4] & 1u) != 0u;
        } else if (a->tab_index == PRISMANTA_TAB_PICTURE) {
            if (pm_lib(a)) {
                pm_lib(a)->editing_stamp = pm_lib(a)->stamp;
                pm_lib(a)->editing_frame = pm_lib(a)->frame;
            }
        } else {
            pm_apply_lut_index(a, a->previous);
            if (!pm_lib(a)) {
                a->lut_cursor = (a->original[4] & 1u) ? a->previous : 0u;
                a->film_cursor = a->lut_cursor ? 0u : a->previous;
            }
            pm_finish_pins(a, false);
        }
        a->home = true;
    }
    a->row_index = 1u;
}

void prismanta_app_cancel_menu(prismanta_app_t *a) {
    if (!a || !a->menu_open) return;
    /* An interruption rolls back the preview, not the navigation. */
    const uint8_t tab = a->tab_index;
    const bool home = a->home;
    a->peek_mode = false;
    if (a->tab_index == PRISMANTA_TAB_TUNE) pm_back(a);
    if (!a->home) pm_back(a);
    prismanta_app_close_menu(a);
    a->tab_index = tab;
    a->home = home;
}

static void pm_page(prismanta_app_t *a, bool next) {
    a->focus = PM_FOCUS_VALUE;
    const unsigned columns = (unsigned)pm_columns(a);
    if (pm_visible(a) < columns) return;
    const unsigned pages = (unsigned)pm_visible(a) / columns + 1u;
    const unsigned page = pm_cursor(a) / columns;
    pm_choose(a, (uint16_t)(((page + (next ? 1u : pages - 1u)) % pages) * columns));
}

static void pm_key_impl(prismanta_app_t *a, prismanta_key_t key) {
    if (!a) return;
    if (!a->menu_open) {
        if (key == PRISMANTA_KEY_FN1 || key == PRISMANTA_KEY_SET || key == PRISMANTA_KEY_BACK) {
            a->menu_open = 1u;
            if (a->open_page == PRISMANTA_OPEN_HOME) {
                a->home = true;
                a->tab_index = pm_quick_active(a) ? PRISMANTA_TAB_LUTS : PRISMANTA_TAB_FILMS;
            } else if (a->open_page == PRISMANTA_OPEN_FILMS || a->open_page == PRISMANTA_OPEN_LUTS) {
                a->home = false;
                a->tab_index = a->open_page == PRISMANTA_OPEN_LUTS ? PRISMANTA_TAB_LUTS : PRISMANTA_TAB_FILMS;
            }
            if (!a->home) {
                /* Rebuild the picker and its cancellation snapshot before
                 * entering Tune. Never index the two shelves with TAB_TUNE. */
                const bool tune = a->tab_index == PRISMANTA_TAB_TUNE;
                if (tune) a->tab_index = pm_quick_active(a) ? PRISMANTA_TAB_LUTS : PRISMANTA_TAB_FILMS;
                pm_enter(a);
                if (tune) pm_tune(a);
            }
        }
        return;
    }
    if (key == PRISMANTA_KEY_HALF_PRESS) {
        if (a->half_shutter_exit == 1u) prismanta_app_close_menu(a);
        return;
    }
    if (key == PRISMANTA_KEY_BACK) {
        if (!a->peek_mode && pm_in_prefs(a) && a->pref_help)
            a->pref_help = false;
        else pm_back(a);
        return;
    }
    if (key == pm_view_key(a)) {
        a->peek_mode = !a->peek_mode;
        return;
    }
    if (key == PRISMANTA_KEY_DISP && !a->peek_mode && pm_in_prefs(a)) {
        a->pref_help = !a->pref_help;
        return;
    }
    if (key == PRISMANTA_KEY_SET && !a->home && !a->peek_mode && a->focus != PM_FOCUS_VALUE)
        key = PRISMANTA_KEY_DOWN;
    const bool vertical = key == PRISMANTA_KEY_UP || key == PRISMANTA_KEY_DOWN;
    const bool horizontal = key == PRISMANTA_KEY_LEFT || key == PRISMANTA_KEY_RIGHT;
    const int dir = key == PRISMANTA_KEY_UP || key == PRISMANTA_KEY_LEFT ||
                    key == PRISMANTA_KEY_FN2 || key == PRISMANTA_KEY_ADJUST_PREV ? -1 : 1;
    if (a->peek_mode && key != PRISMANTA_KEY_SET && !(horizontal && pm_picker(a))) return;
    if (a->home) {
        if (vertical || horizontal) {
            const int i = a->tab_index == PRISMANTA_TAB_PICTURE ? 2 : a->tab_index;
            a->tab_index = pm_home_tab((i + dir + 4) % 4);
        } else if (key == PRISMANTA_KEY_SET) {
            a->peek_mode = false;
            pm_enter(a);
        }
        return;
    }
    if (vertical) {
        if (pm_in_prefs(a) && a->row_index != PREF_RATIO+1u) {
            if (dir < 0 && a->focus < PM_FOCUS_TOP) ++a->focus;
            if (dir > 0 && a->focus != PM_FOCUS_VALUE) --a->focus;
        } else if (!pm_picker(a) || pm_group_count(a) > 1u) {
            if (dir < 0) a->focus = PM_FOCUS_TOP;
            else a->focus = PM_FOCUS_VALUE;
        }
        return;
    }
    if (key == PRISMANTA_KEY_SET) {
        const bool reload = pm_in_prefs(a) && a->row_index == PREF_RELOAD + 1u &&
                            a->focus == PM_FOCUS_VALUE && !a->peek_mode;
        prismanta_app_close_menu(a);
        if (reload && !a->menu_open) a->reload_requested = 1;
    } else if (pm_in_prefs(a)) {
        pm_pref_key(a, key, dir);
    } else if (horizontal && a->focus == PM_FOCUS_TOP && !a->peek_mode) {
        pm_step_top(a, dir);
    } else if (horizontal) {
        if (pm_picker(a)) pm_step_lut(a, dir);
        else pm_q_adjust(a, dir);
    } else if (key == PRISMANTA_KEY_FN1) {
        pm_tune(a);
    } else if (pm_picker(a) && key == PRISMANTA_KEY_FN2) {
        pm_page(a, false);
    } else if (key == PRISMANTA_KEY_MANAGE && pm_pin_target(a)) {
        prismanta_library_t *l = pm_lib(a);
        uint8_t *row = lib_row(l, pm_position(a, pm_cursor(a)));
        row[9] ^= PM_TOGGLE;
        if (!l->notice_ms || l->video_notice == PM_NOTICE_REMOVED) {
            l->video_notice = PM_NOTICE_REMOVED;
            l->notice_ms = pm_favorite(row) ? 0u : 1100u;
        }
        if (l->filter) pm_headings(a);
    } else if (key == PRISMANTA_KEY_PLAY && a->tab_index == PRISMANTA_TAB_TUNE) {
        if (pm_q_modified(a,Q_SCAN,0u) && !pm_quick_active(a)) {
            lib_step_scan(a, 0);
            if (pm_q_modified(a,Q_SCAN,0u)) return;
        }
        a->lut_strength = 100u;
        a->contrast = 0;
        const uint8_t defaults = pm_q_defaults(a);
        a->wb_warm = lib_tone(defaults >> 2);
        a->wb_tint = lib_tone(defaults >> 5);
        a->shadows = a->highlights = 0;
        if (pm_jpeg_controls(a)) {
            a->grain_level = defaults & 3u;
            if (!a->texture_unavailable) a->diffusion = a->halation = 0u;
        }
    }
}

void prismanta_app_on_key(prismanta_app_t *app, prismanta_key_t key) {
    if (!app) return;
    prismanta_library_t *l = pm_lib(app);
    if (key == PRISMANTA_KEY_FN3 || key == PRISMANTA_KEY_FN3_UP) {
        pm_flush_steps(app);
        app->comparing = key == PRISMANTA_KEY_FN3 && app->menu_open && prismanta_app_is_lut_active(app);
        return;
    }
    if (app->comparing && key != PRISMANTA_KEY_HALF_PRESS && key != PRISMANTA_KEY_BACK) return;
    /* The front dial is a shortcut, never a focus change. Finish any queued
     * turns on the old shelf before switching categories. */
    if ((key == PRISMANTA_KEY_FRONT_PREV || key == PRISMANTA_KEY_FRONT_NEXT) &&
        app->menu_open && !app->home && !app->peek_mode &&
        (!pm_picker(app) || pm_group_count(app) > 1u)) {
        pm_flush_steps(app);
        pm_step_top(app, key == PRISMANTA_KEY_FRONT_PREV ? -1 : 1);
        pm_reset_idle(app);
        pm_follow_tune_row(app);
        return;
    }
    switch (key) {
    case PRISMANTA_KEY_FRONT_PREV: case PRISMANTA_KEY_REAR_PREV: case PRISMANTA_KEY_DIAL_PREV:
        key = PRISMANTA_KEY_LEFT; break;
    case PRISMANTA_KEY_FRONT_NEXT: case PRISMANTA_KEY_REAR_NEXT: case PRISMANTA_KEY_DIAL_NEXT:
        key = PRISMANTA_KEY_RIGHT; break;
    default: break;
    }
    if (l && l->batching && app->menu_open && pm_picker(app) &&
        (app->focus == PM_FOCUS_VALUE || app->peek_mode)) {
        pm_reset_idle(app);
        switch (key) {
        case PRISMANTA_KEY_LEFT: --l->pending_steps; return;
        case PRISMANTA_KEY_RIGHT: ++l->pending_steps; return;
        default: pm_flush_steps(app); break;
        }
    }
    pm_key_impl(app, key);
    pm_reset_idle(app);
    pm_follow_tune_row(app);
}



static void pm_touch_impl(prismanta_app_t *app, int32_t x, int32_t y, prismanta_touch_phase_t phase) {
    if (app == NULL) {
        return;
    }
    if (phase == PRISMANTA_TOUCH_UP) {
        return;
    }

    if (phase != PRISMANTA_TOUCH_DOWN) {
        return;
    }

    if (!app->menu_open) {
        if (x >= 850 && x <= 952 && y >= 584 && y <= 632) {
            pm_key_impl(app, PRISMANTA_KEY_SET);
        }
        return;
    }

    if (y >= STATUS_Y && y < 640) {
        if (pm_pin_target(app)) {
            if (x >= PM_BACK_X) pm_key_impl(app, PRISMANTA_KEY_BACK);
            else if (x >= PM_VIEW_X) pm_key_impl(app, PRISMANTA_KEY_DISP);
            else if (x >= PM_TUNE_X) pm_tune(app);
            else if (x >= PM_PIN_X) pm_key_impl(app, PRISMANTA_KEY_MANAGE);
            return;
        }
        if (x >= STATUS_BACK_X && x < 960) pm_key_impl(app, PRISMANTA_KEY_BACK);
        else if (x >= STATUS_PEEK_X) pm_key_impl(app, pm_view_key(app));
        else if (!app->peek_mode && x >= STATUS_TUNE_X && x < STATUS_TUNE_X+STATUS_TUNE_W) {
            if (pm_picker(app) && app->focus == PM_FOCUS_VALUE) pm_tune(app);
            else if (app->focus != PM_FOCUS_VALUE || !pm_in_prefs(app) || app->row_index != PREF_RELOAD + 1u)
                pm_key_impl(app, PRISMANTA_KEY_SET);
        } else if (!app->peek_mode && pm_in_prefs(app) && x >= STATUS_HELP_X && x < STATUS_TUNE_X)
            pm_key_impl(app, PRISMANTA_KEY_DISP);
        return;
    }
    if (app->peek_mode) return;
    if (app->home) {
        if (y >= HOME_Y && y < HOME_Y + HOME_H && x >= CONTENT_X && x < CONTENT_X + CONTENT_W) {
            app->tab_index = pm_home_tab((x - CONTENT_X) / HOME_W);
            pm_enter(app);
        }
        return;
    }
    if (pm_picker(app) && y >= TAB_BAR_Y && y < TAB_BAR_Y + TAB_BAR_H &&
        x >= CONTENT_X && x < CONTENT_X + CONTENT_W) {
        if (pm_group_count(app) <= 1u) return;
        app->focus = PM_FOCUS_TOP;
        const int start = pm_group_start(app);
        if (x < CONTENT_X + 16 && start) pm_change_group(app, -1, 0);
        else if (x >= CONTENT_X + CONTENT_W - 16 && start + 5 < pm_group_count(app)) pm_change_group(app, 1, 0);
        else pm_change_group(app, 0, start + (x - CONTENT_X) / (CONTENT_W / pm_group_columns(app)));
        return;
    }

    if (pm_picker(app) && (y < CONTENT_Y || y >= CONTENT_Y + CONTENT_H)) {
        return;
    }

    if (app->tab_index == PRISMANTA_TAB_FILMS && app->lut_count > 0u) {
        app->row_index = 1u;
        /* Left/right scroll arrows */
        if (x >= CONTENT_X-12 && x < FILM_SHELF_X) {
            pm_page(app, false);
            return;
        }
        if (x >= FILM_SHELF_X + FILM_SHELF_W &&
            x < CONTENT_X + CONTENT_W + 12) {
            pm_page(app, true);
            return;
        }
        const uint16_t start = pm_film_scroll_start(app);
        const int32_t vis = pm_film_visible(app);
        for (int32_t i = 0; i < vis; ++i) {
            const int32_t cx = FILM_SHELF_X + i * (pm_card_w(app) + FILM_CARD_GAP);
            const int32_t cy = FILM_SHELF_Y;
            if (x >= cx && x < cx + pm_card_w(app) && y >= cy && y < cy + FILM_CARD_H) {
                const uint16_t idx = pm_shelf_at(start, i);
                app->focus = PM_FOCUS_VALUE;
                pm_choose(app, idx);
                return;
            }
        }
    } else if (app->tab_index == PRISMANTA_TAB_LUTS) {
        app->row_index = 1u;
        const uint16_t count = pm_visible(app);
        if (!count) return;
        if (x < CONTENT_X-12 || x >= CONTENT_X + CONTENT_W+12) return;
        if (x < FILM_SHELF_X || x >= FILM_SHELF_X + FILM_SHELF_W) {
            pm_page(app, x >= FILM_SHELF_X);
            return;
        }
        const int32_t dx = x - FILM_SHELF_X;
        if (dx % (pm_card_w(app) + FILM_CARD_GAP) >= pm_card_w(app)) return;
        const uint16_t start = pm_shelf_start(app, count);
        const uint16_t row = pm_shelf_at(start, dx / (pm_card_w(app) + FILM_CARD_GAP));
        app->focus = PM_FOCUS_VALUE;
        pm_choose(app, row);
    } else if (app->tab_index == PRISMANTA_TAB_TUNE) {
        if (!app->lut_index || y < Q_TOP || x < 0 || x >= 960) return;
        if (y < HEADER_H) {
            app->focus = PM_FOCUS_TOP;
            if (x < Q_LEFT) pm_key_impl(app,PRISMANTA_KEY_LEFT);
            else if (x >= Q_LEFT+Q_VISIBLE*Q_STEP) pm_key_impl(app,PRISMANTA_KEY_RIGHT);
            else app->row_index=(uint8_t)(app->tune_first+1+(x-Q_LEFT)/Q_STEP);
        } else if (y >= Q_RESET_Y && y < STATUS_Y) {
            if (x >= 480-Q_RESET_W/2 && x < 480+Q_RESET_W/2 &&
                pm_q_can_reset(app,pm_tune_count(app),pm_q_defaults(app)))
                pm_key_impl(app,PRISMANTA_KEY_PLAY);
        } else if (y < Q_VALUES || y >= Q_VALUES+58) return;
        else if (pm_q_item(app,(int)app->row_index-1)==Q_SCAN) {
            app->focus = PM_FOCUS_VALUE;
            if (x<300 || x>660) lib_step_scan(app,x<480?-1:1);
            else prismanta_app_close_menu(app);
        } else if (x>=88 && x<872) {
            app->focus = PM_FOCUS_VALUE;
            const int dir=(x-88)/112-3;
            const pm_range_t r=pm_range(app,pm_q_item(app,(int)app->row_index-1));
            if (!dir) prismanta_app_close_menu(app);
            else if (r.value+dir*r.step>=r.lo && r.value+dir*r.step<=r.hi) pm_q_adjust(app,dir);
        }
    } else if (pm_in_prefs(app)) {
        if (x < CONTENT_X || x >= CONTENT_X+CONTENT_W || y < Q_TOP) return;
        if (y < HEADER_H) {
            app->focus = PM_FOCUS_TOP;
            app->row_index = (uint8_t)(1+pm_pref_groups[pm_group_base(app)+(x-CONTENT_X)*pm_tab_count(app)/CONTENT_W]);
            return;
        }
        const int row = pm_clamp_i32((int)app->row_index-1,0,PREFS_ROWS-1);
        if (row != PREF_RATIO && y >= PREF_ITEMS_Y && y < PREF_VALUES_Y) {
            const int group = pm_pref_group(row);
            const int first = pm_pref_groups[group], count = pm_group_rows(app,group);
            app->focus = PM_FOCUS_ITEM;
            app->row_index = (uint8_t)(first+1+((x-CONTENT_X)*count)/CONTENT_W);
            return;
        }
        if (y < PREF_VALUES_Y || y >= PREF_VALUES_Y+PREF_ROW_H) return;
        if (row == PREF_HZ) {
            app->focus = PM_FOCUS_VALUE;
            static const int delta[] = {-100,-1,0,1,100};
            const int step = delta[(x-CONTENT_X)*5/CONTENT_W];
            if (step) pm_frequency(app,step);
            else prismanta_app_close_menu(app);
            return;
        }
        const int n = row == PREF_RATIO ? 5 : pm_pref_count(row);
        const int w = CONTENT_W/n;
        const int col = (x-CONTENT_X)/w;
        const int width = n == 1 ? 460 : pm_clamp_i32(w-4, 0, 220);
        const int offset = (x-CONTENT_X)%w - (w-width)/2;
        if (col >= n || offset < 0 || offset >= width) return;
        app->focus = PM_FOCUS_VALUE;
        if (row == PREF_RELOAD) pm_key_impl(app, PRISMANTA_KEY_SET);
        else pm_set_pref(app, row, (unsigned)(col+pm_pref_first(row,pm_pref_index(app,row))));
    }
}

/* =========================================================================
 * Live-View Real-Time Rendering Pipeline (LUT + WB + Contrast + Grain)
 * ========================================================================= */

void prismanta_app_on_touch(prismanta_app_t *app,int32_t x,int32_t y,prismanta_touch_phase_t phase) {
    if (!app || app->comparing) return;
    pm_flush_steps(app);
    if (phase == PRISMANTA_TOUCH_DOWN && app->collapsed) {
        pm_reset_idle(app);
        return;
    }
    pm_touch_impl(app,x,y,phase);
    if (phase != PRISMANTA_TOUCH_UP) pm_reset_idle(app);
    pm_follow_tune_row(app);
}

void prismanta_app_render_scene(
    prismanta_app_t *app,
    uint32_t dt_ms,
    const uint8_t *bg_rgba,
    prismanta_fb_t *fb
) {
    if (app == NULL || fb == NULL || fb->rgba == NULL || fb->width == 0u || fb->height == 0u) {
        return;
    }
    (void)prismanta_app_advance_time(app, dt_ms);

    const uint32_t w = (uint32_t)fb->width;
    const uint32_t h = (uint32_t)fb->height;
    /* The host renderer is serialized. */
    static uint8_t preview_table[PRISMANTA_NLUT_TBL_BYTES];
    const uint8_t *lut_tbl = app->comparing ? NULL : prismanta_output_table(app, preview_table, sizeof(preview_table));
    /* Grain belongs to the camera JPEG encoder, not live view. */

    const uint8_t *src_rgba = bg_rgba;
    if (src_rgba == NULL) {
        pm_layer_t chart = {fb->width, fb->height, fb->rgba, 0, fb->height, false,false};
        pm_render_studio_chart(&chart);
        src_rgba = fb->rgba;
    }

    /* Turning the effect off suspends every adjustment without resetting it. */
    if (lut_tbl == NULL) {
        if (bg_rgba != NULL) {
            const size_t total = (size_t)w * (size_t)h;
            for (size_t i = 0u; i < total; ++i) {
                const size_t off = i * 4u;
                fb->rgba[off]      = bg_rgba[off];
                fb->rgba[off + 1u] = bg_rgba[off + 1u];
                fb->rgba[off + 2u] = bg_rgba[off + 2u];
                fb->rgba[off + 3u] = 255u;
            }
        }
    } else {
        for (uint32_t y = 0u; y < h; ++y) {
            const size_t row_base = (size_t)y * (size_t)w * 4u;
            for (uint32_t x = 0u; x < w; ++x) {
                const size_t off = row_base + (size_t)x * 4u;
                int32_t r = (int32_t)src_rgba[off];
                int32_t g = (int32_t)src_rgba[off + 1u];
                int32_t b = (int32_t)src_rgba[off + 2u];

                pm_lut9_apply_rgb(lut_tbl, (uint8_t)r, (uint8_t)g, (uint8_t)b, &r, &g, &b);

                fb->rgba[off]      = pm_clamp_u8(r);
                fb->rgba[off + 1u] = pm_clamp_u8(g);
                fb->rgba[off + 2u] = pm_clamp_u8(b);
                fb->rgba[off + 3u] = 255u;
            }
        }
    }

}

void prismanta_app_render_with_bg(prismanta_app_t *app, uint32_t dt_ms, const uint8_t *bg_rgba,
                                  prismanta_fb_t *fb) {
    if (!app || !fb || !fb->rgba) return;
    prismanta_app_render_scene(app, dt_ms, bg_rgba, fb);
    (void)prismanta_app_draw_osd(app, fb, (size_t)fb->width * fb->height * 4u);
}

bool prismanta_app_draw_osd(const prismanta_app_t *app, prismanta_fb_t *fb, size_t capacity) {
    if (app == NULL || fb == NULL || fb->rgba == NULL ||
        fb->width != PRISMANTA_SIM_WIDTH || fb->height != PRISMANTA_SIM_HEIGHT ||
        capacity < (size_t)PRISMANTA_SIM_WIDTH * PRISMANTA_SIM_HEIGHT * 4u) {
        return false;
    }
    return prismanta_app_draw_osd_rows(app, fb->rgba, capacity, 0u, fb->height);
}

bool prismanta_app_draw_osd_rows(const prismanta_app_t *app, uint8_t *rgba, size_t capacity,
                                 uint16_t first, uint16_t count) {
    if (!app || !rgba || !count || (uint32_t)first + count > PRISMANTA_SIM_HEIGHT ||
        capacity < (size_t)count * PRISMANTA_SIM_WIDTH * 4u) return false;
    pm_layer_t surface = {PRISMANTA_SIM_WIDTH, PRISMANTA_SIM_HEIGHT, rgba, first, (int32_t)first + count,
                          app->menu_open && app->transparency == PRISMANTA_TRANSPARENCY_HIGH, app->large_text};
    pm_layer_t *fb = &surface;
    pm_draw_frame_guides(app, fb);
    pm_draw_frame(app,fb);
    if (app->comparing) return true;

    if (app->collapsed) {
        pm_effect_line(app,fb,20,STATUS_Y+10);
        return true;
    }
    if (app->menu_open) {
        if (app->peek_mode && !app->home && app->tab_index == PRISMANTA_TAB_PICTURE) return true;
        if (fb->end > STATUS_Y) pm_draw_status(app, fb);
        if (!app->peek_mode && (first < HEADER_H+8 || (fb->end > PREF_TOAST_Y && first < STATUS_Y))) {
            pm_draw_menu_deck(app, fb);
        }
        pm_draw_style_notify(app, fb);
    } else if (prismanta_info_visible(app)) {
        pm_effect_line(app,fb,PRISMANTA_INFO_X,PRISMANTA_INFO_Y);
    }
    return true;
}

void prismanta_app_render(prismanta_app_t *app, uint32_t dt_ms, prismanta_fb_t *fb) {
    prismanta_app_render_with_bg(app, dt_ms, NULL, fb);
}
