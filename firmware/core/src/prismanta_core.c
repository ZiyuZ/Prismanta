#include "prismanta_core.h"
#include "prismanta_library.h"
#include "prismanta_ui_font.h"
#include "canister.h"

_Static_assert(sizeof(prismanta_app_t) <= 64u, "prismanta_app_t must stay <= 64 bytes");

/* =========================================================================
 * Static layout constants for 960x640 G100D OSD (Leica / Lumix S9 darkroom)
 * ========================================================================= */

#define TOPBAR_H       PRISMANTA_BAR_HEIGHT
#define TOPBAR_BACK_X  834
#define TOPBAR_BACK_W  106
#define TOPBAR_PEEK_W  100
#define TOPBAR_PEEK_X  (TOPBAR_BACK_X - TOPBAR_PEEK_W - 8)

#define DECK_X         20
#define DECK_Y         422
#define DECK_W         920
#define DECK_H         202
#define DECK_R         12

#define TAB_BAR_X      36
#define TAB_BAR_Y      (DECK_Y + 3)
#define TAB_BAR_W      888
#define TAB_BAR_H      38

#define CONTENT_X      36
#define CONTENT_Y      (DECK_Y + 50)
#define CONTENT_W      888
#define CONTENT_H      144

/* FILMS horizontal 35mm canister shelf */
#define FILM_VIS_COUNT PRISMANTA_FILM_COLUMNS
#define FILM_CARD_W    140
#define FILM_CARD_H    138
#define FILM_CARD_GAP  6
#define FILM_SHELF_W   (FILM_VIS_COUNT * (FILM_CARD_W + FILM_CARD_GAP) - FILM_CARD_GAP)
#define FILM_SHELF_X   (CONTENT_X + (CONTENT_W - FILM_SHELF_W) / 2)
#define FILM_SHELF_Y   (CONTENT_Y + 3)

/* LUTS split browser */
#define LUT_LIST_X     CONTENT_X
#define LUT_LIST_W     542
#define LUT_ROW_H      26
#define LUT_ROW_GAP    3
#define LUT_VIS_ROWS   5
#define LUT_INSP_X     (CONTENT_X + 558)
#define LUT_INSP_W     (CONTENT_W - 558)

/* TUNE rows */
#define TUNE_VISIBLE   3
#define TUNE_ROW_H     36
#define TUNE_ROW_GAP   4
#define TUNE_STEP      (TUNE_ROW_H + TUNE_ROW_GAP)
#define TUNE_H         (TUNE_VISIBLE * TUNE_STEP - TUNE_ROW_GAP)
#define TUNE_Y         (CONTENT_Y + CONTENT_H - TUNE_H)
#define TUNE_ROW_W     (CONTENT_W - 32)
#define TUNE_SCROLL_X  (CONTENT_X + TUNE_ROW_W)
#define TUNE_SLIDER_X  226
#define TUNE_SLIDER_W  560
#define TUNE_GRAIN_STEP ((TUNE_SCROLL_X - 12 - TUNE_SLIDER_X) / 4)

/* PREFS */
#define PREFS_ROWS     4
#define PREFS_ROW_H    33
#define PREFS_ROW_GAP  4
#define PREFS_OPTION_W 204
#define PREFS_STEP     (PREFS_OPTION_W + 8)
#define PREFS_PICKER_W (PREFS_STEP + PREFS_OPTION_W)
#define PREFS_PICKER_X (CONTENT_X + CONTENT_W - 16 - PREFS_PICKER_W)

/* Touch drag targets */
#define TOUCH_NONE          0u
#define TOUCH_LUTS_STRENGTH 1u
#define TOUCH_TUNE_STRENGTH 2u
#define TOUCH_TUNE_WARM     3u
#define TOUCH_TUNE_TINT     4u
#define TOUCH_TUNE_CONTRAST 5u
/* Higher values encode the finger's offset in the scrollbar thumb. */
#define TOUCH_TUNE_SCROLL   6u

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
        {229u, 169u,  76u,  18u,  16u,  12u}, /* Amber */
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
    if (!text || !a || y - 12 >= fb->end || y + 24 <= fb->first) return;
    uint32_t cp;
    while ((cp = pm_utf8_next(&text)) != 0u) {
        const pm_glyph_t *gl = pm_glyph(cp);
        const uint8_t *mask = PM_COVERAGE[gl - PM_GLYPHS];
        const int32_t top = y + 14 - gl->top;
        const int32_t left = x + gl->left;
        for (int32_t row = pm_clamp_i32(fb->first - top, 0, gl->height);
             row < gl->height && top + row < fb->end; ++row) {
            uint32_t pos = (uint32_t)row * gl->width;
            uint32_t prev = 0;
            for (int32_t col = 0; col < gl->width + bold; ++col, ++pos) {
                const uint32_t bits = col < gl->width ? mask[pos / 2u] : 0u;
                const uint32_t value = (pos & 1u) ? bits & 15u : bits >> 4;
                const uint32_t coverage = bold && prev > value ? prev : value;
                prev = value;
                if (coverage) pm_blend_px(fb, left + col, top + row, r, g, b,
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

static void pm_icon_star(
    pm_layer_t *fb,
    int32_t cx,
    int32_t cy,
    int filled,
    uint8_t r,
    uint8_t g,
    uint8_t b,
    uint8_t a
) {
    /* 11x11 crisp 5-point star mask */
    static const uint16_t STAR_FILL[11] = {
        0x0020, 0x0020, 0x0070, 0x0070, 0x07FE, 0x03FC, 0x01F8, 0x01F8, 0x039C, 0x0606, 0x0000
    };
    static const uint16_t STAR_LINE[11] = {
        0x0020, 0x0020, 0x0050, 0x0050, 0x078E, 0x0204, 0x0108, 0x0108, 0x0294, 0x0402, 0x0000
    };
    const uint16_t *rows = filled ? STAR_FILL : STAR_LINE;
    const int32_t ox = cx - 5;
    const int32_t oy = cy - 5;
    for (int32_t ry = 0; ry < 11; ++ry) {
        const uint16_t mask = rows[ry];
        for (int32_t rx = 0; rx < 11; ++rx) {
            if ((mask & (uint16_t)(1u << (uint32_t)(10 - rx))) != 0u) {
                pm_blend_px(fb, ox + rx, oy + ry, r, g, b, a);
            }
        }
    }
}

static void pm_icon_check(
    pm_layer_t *fb,
    int32_t x,
    int32_t y,
    uint8_t r,
    uint8_t g,
    uint8_t b,
    uint8_t a
) {
    pm_blend_px(fb, x + 0, y + 4, r, g, b, a);
    pm_blend_px(fb, x + 1, y + 5, r, g, b, a);
    pm_blend_px(fb, x + 2, y + 6, r, g, b, a);
    pm_blend_px(fb, x + 3, y + 5, r, g, b, a);
    pm_blend_px(fb, x + 4, y + 4, r, g, b, a);
    pm_blend_px(fb, x + 5, y + 3, r, g, b, a);
    pm_blend_px(fb, x + 6, y + 2, r, g, b, a);
    pm_blend_px(fb, x + 7, y + 1, r, g, b, a);
    pm_blend_px(fb, x + 2, y + 5, r, g, b, a);
    pm_blend_px(fb, x + 3, y + 4, r, g, b, a);
    pm_blend_px(fb, x + 4, y + 3, r, g, b, a);
    pm_blend_px(fb, x + 5, y + 2, r, g, b, a);
    pm_blend_px(fb, x + 6, y + 1, r, g, b, a);
}

static void pm_icon_chevron_l(pm_layer_t *fb, int32_t x, int32_t y, uint8_t r, uint8_t g, uint8_t b, uint8_t a) {
    for (int32_t i = 0; i < 5; ++i) {
        pm_blend_px(fb, x + 4 - i, y + i, r, g, b, a);
        pm_blend_px(fb, x + 5 - i, y + i, r, g, b, a);
        pm_blend_px(fb, x + i, y + 4 + i, r, g, b, a);
        pm_blend_px(fb, x + 1 + i, y + 4 + i, r, g, b, a);
    }
}

static void pm_icon_chevron_r(pm_layer_t *fb, int32_t x, int32_t y, uint8_t r, uint8_t g, uint8_t b, uint8_t a) {
    for (int32_t i = 0; i < 5; ++i) {
        pm_blend_px(fb, x + i, y + i, r, g, b, a);
        pm_blend_px(fb, x + 1 + i, y + i, r, g, b, a);
        pm_blend_px(fb, x + 4 - i, y + 4 + i, r, g, b, a);
        pm_blend_px(fb, x + 5 - i, y + 4 + i, r, g, b, a);
    }
}

/* =========================================================================
 * LUT inspector color chips
 * ========================================================================= */

typedef struct {
    uint8_t body_r, body_g, body_b;
    uint8_t stripe_r, stripe_g, stripe_b;
} pm_lut_chip_t;

static pm_lut_chip_t pm_lut_chip_for_name(const char *name, uint16_t idx) {
    pm_lut_chip_t st;

    if (pm_str_contains_ci(name, "classic neg")) {
        st.body_r = 212u; st.body_g = 114u; st.body_b = 72u;
        st.stripe_r = 46u; st.stripe_g = 94u; st.stripe_b = 78u;
    } else if (pm_str_contains_ci(name, "chrome")) {
        st.body_r = 72u; st.body_g = 96u; st.body_b = 118u;
        st.stripe_r = 216u; st.stripe_g = 176u; st.stripe_b = 94u;
    } else if (pm_str_contains_ci(name, "portra 160")) {
        st.body_r = 234u; st.body_g = 196u; st.body_b = 116u;
        st.stripe_r = 186u; st.stripe_g = 132u; st.stripe_b = 64u;
    } else if (pm_str_contains_ci(name, "portra")) {
        st.body_r = 232u; st.body_g = 174u; st.body_b = 76u;
        st.stripe_r = 176u; st.stripe_g = 72u; st.stripe_b = 46u;
    } else if (pm_str_contains_ci(name, "ektar")) {
        st.body_r = 198u; st.body_g = 48u; st.body_b = 44u;
        st.stripe_r = 240u; st.stripe_g = 184u; st.stripe_b = 56u;
    } else if (pm_str_contains_ci(name, "gold")) {
        st.body_r = 236u; st.body_g = 188u; st.body_b = 44u;
        st.stripe_r = 188u; st.stripe_g = 38u; st.stripe_b = 34u;
    } else if (pm_str_contains_ci(name, "ultramax")) {
        st.body_r = 232u; st.body_g = 152u; st.body_b = 42u;
        st.stripe_r = 34u; st.stripe_g = 94u; st.stripe_b = 178u;
    } else if (pm_str_contains_ci(name, "400h")) {
        st.body_r = 82u; st.body_g = 166u; st.body_b = 148u;
        st.stripe_r = 236u; st.stripe_g = 238u; st.stripe_b = 236u;
    } else if (pm_str_contains_ci(name, "superia")) {
        st.body_r = 36u; st.body_g = 142u; st.body_b = 98u;
        st.stripe_r = 216u; st.stripe_g = 56u; st.stripe_b = 64u;
    } else if (pm_str_contains_ci(name, "agfa") || pm_str_contains_ci(name, "vista")) {
        st.body_r = 218u; st.body_g = 62u; st.body_b = 52u;
        st.stripe_r = 246u; st.stripe_g = 198u; st.stripe_b = 48u;
    } else if (pm_str_contains_ci(name, "velvia")) {
        st.body_r = 44u; st.body_g = 132u; st.body_b = 92u;
        st.stripe_r = 186u; st.stripe_g = 56u; st.stripe_b = 144u;
    } else if (pm_str_contains_ci(name, "provia")) {
        st.body_r = 48u; st.body_g = 104u; st.body_b = 178u;
        st.stripe_r = 68u; st.stripe_g = 188u; st.stripe_b = 146u;
    } else if (pm_str_contains_ci(name, "kodachrome")) {
        st.body_r = 212u; st.body_g = 162u; st.body_b = 44u;
        st.stripe_r = 196u; st.stripe_g = 42u; st.stripe_b = 38u;
    } else if (pm_str_contains_ci(name, "2383")) {
        st.body_r = 48u; st.body_g = 86u; st.body_b = 106u;
        st.stripe_r = 224u; st.stripe_g = 146u; st.stripe_b = 58u;
    } else if (pm_str_contains_ci(name, "800t")) {
        st.body_r = 34u; st.body_g = 86u; st.body_b = 142u;
        st.stripe_r = 226u; st.stripe_g = 52u; st.stripe_b = 56u;
    } else if (pm_str_contains_ci(name, "50d")) {
        st.body_r = 216u; st.body_g = 166u; st.body_b = 64u;
        st.stripe_r = 44u; st.stripe_g = 144u; st.stripe_b = 178u;
    } else if (pm_str_contains_ci(name, "250d") || pm_str_contains_ci(name, "vision")) {
        st.body_r = 168u; st.body_g = 92u; st.body_b = 52u;
        st.stripe_r = 238u; st.stripe_g = 192u; st.stripe_b = 76u;
    } else if (pm_str_contains_ci(name, "eterna")) {
        st.body_r = 66u; st.body_g = 108u; st.body_b = 104u;
        st.stripe_r = 152u; st.stripe_g = 186u; st.stripe_b = 172u;
    } else if (pm_str_contains_ci(name, "acros")) {
        st.body_r = 46u; st.body_g = 49u; st.body_b = 54u;
        st.stripe_r = 212u; st.stripe_g = 216u; st.stripe_b = 222u;
    } else if (pm_str_contains_ci(name, "tri-x") || pm_str_contains_ci(name, "trix")) {
        st.body_r = 38u; st.body_g = 38u; st.body_b = 42u;
        st.stripe_r = 236u; st.stripe_g = 192u; st.stripe_b = 52u;
    } else if (pm_str_contains_ci(name, "hp5") || pm_str_contains_ci(name, "ilford")) {
        st.body_r = 56u; st.body_g = 58u; st.body_b = 64u;
        st.stripe_r = 172u; st.stripe_g = 176u; st.stripe_b = 184u;
    } else {
        static const uint8_t FALLBACK[6][3] = {
            {194u, 118u,  72u},
            { 68u, 134u, 154u},
            {154u,  96u, 132u},
            { 82u, 146u, 102u},
            {198u, 152u,  68u},
            {108u, 114u, 132u},
        };
        const size_t k = (size_t)(idx % 6u);
        st.body_r = FALLBACK[k][0];
        st.body_g = FALLBACK[k][1];
        st.body_b = FALLBACK[k][2];
        st.stripe_r = 236u; st.stripe_g = 236u; st.stripe_b = 238u;
    }
    return st;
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

/* Fast deterministic organic film grain hash (no PRNG state, zero .bss) */
static inline int32_t pm_grain_noise(uint32_t x, uint32_t y) {
    uint32_t h = (x * 374761393u) + (y * 668265263u);
    h = (h ^ (h >> 13u)) * 1274126177u;
    h ^= (h >> 16u);
    /* Centered triangular-ish distribution: sum of two 5-bit samples -> -31..+31 */
    const int32_t a = (int32_t)(h & 0x1Fu);
    const int32_t b = (int32_t)((h >> 8u) & 0x1Fu);
    return (a + b) - 31;
}

#include "library.inc"

const uint8_t *prismanta_active_table(const prismanta_app_t *app) {
    const prismanta_library_t *l=pm_lib(app);
    if (l) return app->lut_index ? l->cache[l->current]+PRISMANTA_NLUT_HEADER_LEN+PRISMANTA_NLUT_TBL_OFFSET : NULL;
    if (app == NULL || app->lut_pack_data == NULL || app->lut_index == 0u) {
        return NULL;
    }
    const uint32_t rec_idx = (uint32_t)app->lut_index - 1u;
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

static uint8_t pm_quantize_node(int32_t c) {
    c = pm_clamp_i32(c, 0, 255);
    return (uint8_t)(c <= 224 ? (c + 2) / 4 : 56 + ((c - 224) * 7 + 15) / 31);
}

static int32_t pm_mix_node(int32_t input, int32_t graded, int32_t strength, int32_t contrast) {
    const int32_t mixed = (input - 128) * 100 + (graded - input) * strength;
    return pm_clamp_i32((mixed * (50 + contrast) + 128 * 5000 + 2500) / 5000, 0, 255);
}

/* Integer counterpart of NlutRecord::with_tuning. Rebuild from the original
 * 729 nodes each time. Grain is spatial and cannot be encoded by a 3D LUT. */
const uint8_t *prismanta_output_table(const prismanta_app_t *app, uint8_t *dst, size_t capacity) {
    const uint8_t *src = prismanta_active_table(app);
    if (!src || !app->lut_strength) return NULL;
    const int32_t strength = app->lut_strength, con = app->contrast;
    const int32_t warm = app->wb_warm, tint = app->wb_tint;
    if (strength == 100 && !con && !warm && !tint) return src;
    if (!dst || capacity < PRISMANTA_NLUT_TBL_BYTES || dst == src) return NULL;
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
        pm_lut9_apply_rgb(src, pm_clamp_u8((r * 2 + 3 * warm) / 2),
                         pm_clamp_u8((g * 100 + 77 * tint) / 100),
                         pm_clamp_u8((b * 40 - 51 * warm) / 40), &ro, &go, &bo);
        ro = pm_mix_node(r, ro, strength, con);
        go = pm_mix_node(g, go, strength, con);
        bo = pm_mix_node(b, bo, strength, con);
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
        const uint8_t *r=lib_find(pm_lib(app),lib_u32(lib_row(pm_lib(app),idx)));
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

static int pm_is_fav(const prismanta_app_t *app, uint16_t idx) {
    if (!app || (pm_lib(app) ? idx <= PM_FILM_SLOTS : !app->lut_cursor)) return 0;
    if (pm_lib(app)) return idx && idx<=app->lut_count && (lib_row(pm_lib(app),idx)[9]&1u);
    if (app == NULL || idx == 0u || idx > 32u) {
        return 0;
    }
    return ((app->fav_mask & (1u << (uint32_t)(idx - 1u))) != 0u) ? 1 : 0;
}

static void pm_toggle_fav(prismanta_app_t *app, uint16_t idx) {
    if (!app || (pm_lib(app) ? idx <= PM_FILM_SLOTS :
                 app->tab_index != PRISMANTA_TAB_LUTS && !app->lut_cursor)) return;
    if (pm_lib(app)) {
        if (idx && idx<=app->lut_count && lib_u32(lib_row(pm_lib(app),idx))) {
            lib_row(pm_lib(app),idx)[9]^=1u;
            (void)prismanta_library_save(app);
        }
        return;
    }
    if (app == NULL || idx == 0u || idx > 32u || idx > app->lut_count) {
        return;
    }
    app->fav_mask ^= (1u << (uint32_t)(idx - 1u));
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
    return pm_lib(app) ? app->lut_index > PM_FILM_SLOTS : app->lut_cursor != 0u;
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
        lib_store_tuning(app);
        if (lib_select(app,next_idx)) pm_notify_hal_lut(app);
        return;
    }
    const bool quick = pm_browsing_quick(app);
    app->lut_index = next_idx;
    app->film_cursor = quick ? 0u : next_idx;
    app->lut_cursor = quick ? next_idx : 0u;
    if (next_idx != 0u) {
        app->last_lut_index = next_idx;
    }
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
static void pm_card_title(pm_layer_t *fb, int32_t x, int32_t y, int32_t w, const char *name, bool film) {
    if (fb->end <= y - 5 || fb->first >= y + 55) return;
    /* The full name stays in the header and identifies the sprite. */
    const bool kodachrome = film && pm_strlen(name) == sizeof("Kodak Kodachrome 64") - 1u &&
                            pm_str_contains_ci(name, "Kodak Kodachrome 64");
    if (kodachrome) name += sizeof("Kodak ") - 1u;
    char title[32];
    pm_str_copy(title, sizeof(title), name);
    const int32_t tight = kodachrome ? -2 : -1;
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

static const char *pm_guide_label(uint8_t lang_id, uint8_t guide_mode) {
    switch (guide_mode) {
        case PRISMANTA_GUIDE_239: return "2.39:1";
        case PRISMANTA_GUIDE_200: return "2:1";
        case PRISMANTA_GUIDE_185: return "1.85:1";
        case PRISMANTA_GUIDE_169: return "16:9";
        case PRISMANTA_GUIDE_11:  return "1:1";
        case PRISMANTA_GUIDE_45:  return "4:5";
        case PRISMANTA_GUIDE_916: return "9:16";
        default:                  return pm_tr(lang_id, "关闭", "OFF");
    }
}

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

static void pm_step_trigger(prismanta_app_t *app, int32_t dir) {
    const int32_t index = prismanta_trigger_index(app->trigger_mode);
    const int32_t next = (index + dir + PRISMANTA_TRIGGER_KEYS) % PRISMANTA_TRIGGER_KEYS;
    app->trigger_mode = prismanta_trigger_pairs[next][pm_trigger_hold(app->trigger_mode)];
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
static int32_t pm_heading_px(int32_t v) {
    return (v * 5 + 2) / 4;
}

static int32_t pm_heading_width(const char *text, int32_t bold) {
    return pm_heading_px(pm_text_w(text, bold));
}

static unsigned pm_mask_value(const uint8_t *mask, int32_t pos) {
    return ((unsigned)mask[pos / 2] >> ((pos & 1) ? 0 : 4)) & 15u;
}

static void pm_heading(pm_layer_t *fb, int32_t x, int32_t cy, const char *text, int32_t bold,
                       uint8_t r, uint8_t g, uint8_t b, uint8_t alpha) {
    if (cy - 21 >= fb->end || cy + 22 <= fb->first) return;
    int32_t pen = 0;
    uint32_t cp;
    while ((cp = pm_utf8_next(&text)) != 0u) {
        const pm_glyph_t *gl = pm_glyph(cp);
        const uint8_t *mask = PM_COVERAGE[gl - PM_GLYPHS];
        const int32_t top = cy + 11 - pm_heading_px(gl->top);
        const int32_t left = x + pm_heading_px(pen + gl->left);
        const int32_t w = pm_heading_px(gl->width), h = pm_heading_px(gl->height);
        pen += gl->advance + bold;
        for (int32_t y = pm_clamp_i32(fb->first - top, 0, h); y < h && top + y < fb->end; ++y) {
            const int32_t sy = y * 4 / 5;
            const int32_t row = sy * gl->width;
            const unsigned fy = sy + 1 < gl->height ? (unsigned)pm_clamp_i32(y * 4 % 5 - 1, 0, 3) : 0u;
            unsigned previous = 0;
            for (int32_t dx = 0; dx < w + bold; ++dx) {
                unsigned coverage = 0;
                if (dx < w) {
                    const int32_t sx = dx * 4 / 5, pos = row + sx;
                    const unsigned fx = sx + 1 < gl->width ? (unsigned)pm_clamp_i32(dx * 4 % 5 - 1, 0, 3) : 0u;
                    const unsigned a = pm_mask_value(mask, pos);
                    const unsigned c = fx ? pm_mask_value(mask, pos + 1) : a;
                    const unsigned d = fy ? pm_mask_value(mask, pos + gl->width) : a;
                    const unsigned e = fx && fy ? pm_mask_value(mask, pos + gl->width + 1) : d;
                    coverage = ((4u - fy) * ((4u - fx) * a + fx * c) +
                                fy * ((4u - fx) * d + fx * e) + 8u) / 16u;
                }
                const unsigned ink = bold && previous > coverage ? previous : coverage;
                if (ink) pm_blend_px(fb, left + dx, top + y, r, g, b, (uint8_t)((ink * alpha + 7u) / 15u));
                previous = coverage;
            }
        }
    }
}

static void pm_heading_center(pm_layer_t *fb, int32_t x, int32_t y, int32_t w, int32_t h,
                              const char *text, int32_t bold, uint8_t r, uint8_t g, uint8_t b, uint8_t a) {
    pm_heading(fb, x + (w - pm_heading_width(text, bold)) / 2, y + h / 2, text, bold, r, g, b, a);
}

static void pm_draw_active_film(const prismanta_app_t *app, pm_layer_t *fb, pm_theme_t th) {
    /* Active Film / LUT name + strength */
    char lut_name[28];
    char pct[12];
    pm_lut_name_at(app, app->lut_index, lut_name, sizeof(lut_name));
    const uint32_t plen = pm_u32_to_str(app->lut_strength, pct, sizeof(pct));
    if (plen + 1u < sizeof(pct)) {
        pct[plen] = '%';
        pct[plen + 1u] = '\0';
    }
    const int lut_on = prismanta_app_is_lut_active(app);
    pm_fill_rounded_rect(
        fb, 20, TOPBAR_H / 2 - 4, 8, 8, 4,
        lut_on ? COL_GREEN_R : COL_DIM_R,
        lut_on ? COL_GREEN_G : COL_DIM_G,
        lut_on ? COL_GREEN_B : COL_DIM_B,
        255u
    );
    int32_t name_x = 34;
    if (app->lut_index) {
        const char *category = pm_quick_active(app) ? "LUT" : pm_tr(app->lang_id, "胶片", "Film");
        pm_heading(fb, name_x, TOPBAR_H / 2, category, 0, COL_MUTED_R, COL_MUTED_G, COL_MUTED_B, 255u);
        name_x += pm_heading_width(category, 0) + 12;
        const int32_t reserve = app->guide_mode ? 290 : 160;
        pm_truncate_to_width(lut_name, (TOPBAR_PEEK_X - name_x - reserve) * 4 / 5, 1);
    }
    pm_heading(fb, name_x, TOPBAR_H / 2, lut_name, 1, COL_TEXT_R, COL_TEXT_G, COL_TEXT_B, 255u);
    if (app->lut_index != 0u) {
        const int32_t after_x = name_x + pm_heading_width(lut_name, 1) + 8;
        pm_fill_rect(fb, after_x, TOPBAR_H / 2 - 1, 2, 2, COL_DIM_R, COL_DIM_G, COL_DIM_B, 255u);
        pm_heading(fb, after_x + 9, TOPBAR_H / 2, pct, 0, th.r, th.g, th.b, 255u);
        if (pm_is_fav(app, app->lut_index)) {
            pm_icon_star(fb, after_x + pm_heading_width(pct, 0) + 21, TOPBAR_H / 2, 1, th.r, th.g, th.b, 255u);
        }
    }

}

static void pm_draw_top_bar(const prismanta_app_t *app, pm_layer_t *fb) {
    const pm_theme_t th = pm_get_theme(app->accent_mode);
    const uint8_t lang = app->lang_id;

    pm_fill_rect(fb, 0, 0, (int32_t)fb->width, TOPBAR_H, 10u, 11u, 14u, app->peek_mode ? 168u : 204u);
    pm_fill_rect(fb, 0, TOPBAR_H - 1, (int32_t)fb->width, 1, 255u, 255u, 255u, app->peek_mode ? 16u : 20u);
    if (app->tab_index == PRISMANTA_TAB_PREFS && !app->peek_mode) {
        /* Studio reads this same NUL-terminated label from the loader. */
        pm_heading(fb, 20, TOPBAR_H / 2, "Prismanta v" PRISMANTA_FIRMWARE_VERSION "\0PRISM:PMS2", 1,
                     COL_TEXT_R, COL_TEXT_G, COL_TEXT_B, 255u);
    } else {
        pm_draw_active_film(app, fb, th);
    }

    /* DISP Peek badge (clickable to toggle full-bleed preview) */
    const char *peek_lbl = app->peek_mode
        ? pm_tr(lang, "菜单", "Menu")
        : pm_tr(lang, "取景", "View");
    pm_fill_rounded_rect(
        fb, TOPBAR_PEEK_X, 4, TOPBAR_PEEK_W, 36, 6,
        app->peek_mode ? th.r : 28u,
        app->peek_mode ? th.g : 31u,
        app->peek_mode ? th.b : 38u,
        app->peek_mode ? 240u : 218u
    );
    pm_heading_center(
        fb, TOPBAR_PEEK_X, 4, TOPBAR_PEEK_W, 36, peek_lbl,
        app->peek_mode ? 1 : 0,
        app->peek_mode ? th.fg_r : COL_TEXT_R,
        app->peek_mode ? th.fg_g : COL_TEXT_G,
        app->peek_mode ? th.fg_b : COL_TEXT_B,
        app->peek_mode ? 255u : 220u
    );

    /* A simulator guide is optional. The camera does not report a crop ratio. */
    if (app->guide_mode != PRISMANTA_GUIDE_OFF) {
        const char *glabel = pm_guide_label(lang, app->guide_mode);
        const int32_t gw = pm_heading_width(glabel, 0) + 18;
        const int32_t gx = TOPBAR_PEEK_X - gw - 8;
        pm_fill_rounded_rect(fb, gx, 4, gw, 36, 6, 22u, 24u, 30u, 190u);
        pm_heading_center(fb, gx, 4, gw, 36, glabel, 0, th.r, th.g, th.b, 255u);
    }

    /* Close the menu from any tab. */
    pm_fill_rounded_rect(fb, TOPBAR_BACK_X, 4, TOPBAR_BACK_W, 36, 6, 28u, 31u, 38u, 218u);
    pm_heading_center(
        fb, TOPBAR_BACK_X, 4, TOPBAR_BACK_W, 36,
        pm_tr(lang, "关闭", "Close"), 0,
        COL_TEXT_R, COL_TEXT_G, COL_TEXT_B, 238u
    );
}

/* A self-contained, small notification surface. No full-screen clear or
 * simulated shooting controls are needed on the camera. */
bool prismanta_draw_ready(uint8_t *rgba, size_t capacity, uint8_t lang) {
    if (!rgba || capacity < PRISMANTA_READY_WIDTH * PRISMANTA_READY_HEIGHT * 4u) return false;
    pm_layer_t layer = {PRISMANTA_READY_WIDTH, PRISMANTA_READY_HEIGHT, rgba, 0, PRISMANTA_READY_HEIGHT};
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

static void pm_draw_live_view_hud(const prismanta_app_t *app, pm_layer_t *fb) {
    const pm_theme_t th = pm_get_theme(app->accent_mode);
    const uint8_t lang = app->lang_id;

    /* Super-clean minimal bottom-left status chip: "● Classic Neg · 90%" */
    char lut_name[28];
    char pct[12];
    pm_lut_name_at(app, app->lut_index, lut_name, sizeof(lut_name));
    const uint32_t plen = pm_u32_to_str(app->lut_strength, pct, sizeof(pct));
    if (plen + 1u < sizeof(pct)) {
        pct[plen] = '%';
        pct[plen + 1u] = '\0';
    }

    const int lut_on = prismanta_app_is_lut_active(app);
    const int fav = pm_is_fav(app, app->lut_index);
    const int32_t nw = pm_text_w(lut_name, 1);
    const int32_t pw = pm_text_w(pct, 0);
    const int32_t chip_w = 28 + nw + (app->lut_index != 0u ? 16 + pw : 0) + (fav ? 18 : 0) + 14;
    const int32_t chip_x = 20;
    const int32_t chip_y = 592;

    pm_fill_rounded_rect(fb, chip_x, chip_y, chip_w, 28, 14, COL_GLASS_R, COL_GLASS_G, COL_GLASS_B, 176u);

    pm_fill_rounded_rect(
        fb, chip_x + 12, chip_y + 10, 8, 8, 4,
        lut_on ? COL_GREEN_R : COL_DIM_R,
        lut_on ? COL_GREEN_G : COL_DIM_G,
        lut_on ? COL_GREEN_B : COL_DIM_B,
        255u
    );
    pm_draw_text(fb, chip_x + 26, chip_y + 9, lut_name, 1, COL_TEXT_R, COL_TEXT_G, COL_TEXT_B, 255u);
    if (app->lut_index != 0u) {
        pm_fill_rect(fb, chip_x + 26 + nw + 7, chip_y + 13, 2, 2, COL_MUTED_R, COL_MUTED_G, COL_MUTED_B, 255u);
        pm_draw_text(fb, chip_x + 26 + nw + 16, chip_y + 9, pct, 0, th.r, th.g, th.b, 255u);
    }
    if (fav) {
        pm_icon_star(fb, chip_x + 26 + nw + 16 + pw + 11, chip_y + 14, 1, th.r, th.g, th.b, 255u);
    }

    /* Minimal bottom-right MENU chip */
    const int32_t rx = 868;
    pm_fill_rounded_rect(fb, rx, chip_y, 72, 28, 14, COL_GLASS_R, COL_GLASS_G, COL_GLASS_B, 176u);
    pm_draw_text_center(fb, rx, chip_y, 72, 28, pm_tr(lang, "菜单", "MENU"), 0, COL_TEXT_R, COL_TEXT_G, COL_TEXT_B, 224u);

    if (app->hud_mode != 0u && app->guide_mode != PRISMANTA_GUIDE_OFF) {
        const char *gl = pm_guide_label(lang, app->guide_mode);
        const int32_t gw = pm_text_w(gl, 0) + 20;
        pm_fill_rounded_rect(fb, rx - gw - 8, chip_y, gw, 28, 14, COL_GLASS_R, COL_GLASS_G, COL_GLASS_B, 160u);
        pm_stroke_rounded_rect(fb, rx - gw - 8, chip_y, gw, 28, 14, th.r, th.g, th.b, 120u);
        pm_draw_text_center(fb, rx - gw - 8, chip_y, gw, 28, gl, 0, th.r, th.g, th.b, 255u);
    }
}

/* =========================================================================
 * Reusable UI widgets (darkroom minimal style — tonal restraint)
 * ========================================================================= */

static void pm_draw_pill(
    pm_layer_t *fb,
    const pm_theme_t *th,
    int32_t x,
    int32_t y,
    int32_t w,
    int32_t h,
    const char *label,
    int active
) {
    if (active) {
        pm_fill_rounded_rect(fb, x, y, w, h, 6, th->r, th->g, th->b, 246u);
        pm_draw_text_center(fb, x, y, w, h, label, 1, th->fg_r, th->fg_g, th->fg_b, 255u);
    } else {
        pm_fill_rounded_rect(fb, x, y, w, h, 6, 28u, 31u, 39u, 208u);
        pm_draw_text_center(fb, x, y, w, h, label, 0, COL_TEXT_R, COL_TEXT_G, COL_TEXT_B, 210u);
    }
}

static void pm_draw_slider_linear(
    pm_layer_t *fb,
    const pm_theme_t *th,
    int32_t x,
    int32_t y,
    int32_t w,
    int32_t val,
    int32_t min_v,
    int32_t max_v,
    int focused
) {
    const int32_t h = 6;
    pm_fill_rounded_rect(fb, x, y, w, h, 3, 46u, 50u, 62u, 255u);
    const int32_t span = (max_v > min_v) ? (max_v - min_v) : 1;
    const int32_t fill_w = (w * pm_clamp_i32(val - min_v, 0, span)) / span;
    if (fill_w > 0) {
        pm_fill_rounded_rect(fb, x, y, fill_w, h, 3, th->r, th->g, th->b, 255u);
    }
    const int32_t kx = x + fill_w;
    pm_fill_rounded_rect(fb, kx - 6, y - 4, 12, 14, 4, COL_TEXT_R, COL_TEXT_G, COL_TEXT_B, 255u);
    if (focused) {
        pm_stroke_rounded_rect(fb, kx - 7, y - 5, 14, 16, 4, th->r, th->g, th->b, 230u);
    }
}

static void pm_draw_slider_bipolar(
    pm_layer_t *fb,
    const pm_theme_t *th,
    int32_t x,
    int32_t y,
    int32_t w,
    int32_t val,
    int32_t abs_max,
    uint8_t lo_r, uint8_t lo_g, uint8_t lo_b,
    uint8_t hi_r, uint8_t hi_g, uint8_t hi_b,
    int focused
) {
    const int32_t h = 6;
    const int32_t mid = x + w / 2;
    pm_fill_rounded_rect(fb, x, y, w, h, 3, 44u, 48u, 58u, 255u);
    /* Subtle end-tint hints */
    pm_fill_rounded_rect(fb, x, y, 28, h, 3, lo_r, lo_g, lo_b, 92u);
    pm_fill_rounded_rect(fb, x + w - 28, y, 28, h, 3, hi_r, hi_g, hi_b, 92u);
    /* Center zero tick */
    pm_fill_rect(fb, mid, y - 3, 1, h + 6, 255u, 255u, 255u, 90u);

    const int32_t clamped = pm_clamp_i32(val, -abs_max, abs_max);
    const int32_t off = ((w / 2) * clamped) / (abs_max > 0 ? abs_max : 1);
    if (off > 0) {
        pm_fill_rounded_rect(fb, mid, y, off, h, 3, hi_r, hi_g, hi_b, 235u);
    } else if (off < 0) {
        pm_fill_rounded_rect(fb, mid + off, y, -off, h, 3, lo_r, lo_g, lo_b, 235u);
    }
    const int32_t kx = mid + off;
    pm_fill_rounded_rect(fb, kx - 6, y - 4, 12, 14, 4, COL_TEXT_R, COL_TEXT_G, COL_TEXT_B, 255u);
    if (focused) {
        pm_stroke_rounded_rect(fb, kx - 7, y - 5, 14, 16, 4, th->r, th->g, th->b, 230u);
    }
}

/* =========================================================================
 * Tab 1: FILMS — Visual 35mm Canister Shelf
 * ========================================================================= */

/* Slot zero participates in paging like every other slot. */
static uint16_t pm_film_scroll_start(const prismanta_app_t *app) {
    const int32_t page = app->film_cursor / FILM_VIS_COUNT;
    const int32_t last = (int32_t)pm_films(app) + 1 - FILM_VIS_COUNT;
    return last > 0 ? (uint16_t)pm_clamp_i32(page * FILM_VIS_COUNT, 0, last) : 0u;
}

static int32_t pm_film_visible(const prismanta_app_t *app) {
    return pm_clamp_i32((int32_t)pm_films(app) + 1, 1, FILM_VIS_COUNT);
}

static uint16_t pm_film_at(uint16_t start, int32_t column) {
    return (uint16_t)((int32_t)start + column);
}

/* Hollow cartridge with a minus in place of the stock label. */
static void pm_icon_no_film(pm_layer_t *fb, int32_t x, int32_t y,
                            uint8_t r, uint8_t g, uint8_t b) {
    pm_stroke_rect(fb, x + 12, y, 14, 8, 2, r, g, b, 230u);
    pm_stroke_rect(fb, x + 36, y + 16, 19, 36, 2, r, g, b, 185u);
    for (int32_t i = 0; i < 2; ++i) {
        pm_fill_rect(fb, x + 41 + i * 6, y + 20, 3, 3, r, g, b, 185u);
        pm_fill_rect(fb, x + 41 + i * 6, y + 45, 3, 3, r, g, b, 185u);
        pm_stroke_rounded_rect(fb, x + i, y + 6 + i, 38 - 2 * i, 56 - 2 * i,
                               5 - i, r, g, b, 230u);
    }
    pm_fill_rect(fb, x + 2, y + 12, 34, 2, r, g, b, 185u);
    pm_fill_rect(fb, x + 2, y + 54, 34, 2, r, g, b, 185u);
    pm_fill_rounded_rect(fb, x + 11, y + 33, 16, 3, 1, r, g, b, 255u);
}

static uint32_t pm_border_rgb(const prismanta_app_t *app, const pm_theme_t *th, uint16_t idx) {
    const bool selected = idx ? !pm_quick_active(app) && app->lut_index == idx && app->lut_strength :
        !app->lut_index || pm_other_category_active(app);
    const bool focused = app->row_index && app->film_cursor == idx;
    if (selected)
        return ((uint32_t)th->r << 16) | ((uint32_t)th->g << 8) | th->b;
    return focused ? 0xe6e9efu : 0x24272eu;
}

#define FILM_BORDER 3
bool prismanta_film_strip(const prismanta_app_t *app, prismanta_film_strip_t *strip) {
    if (!app || !strip || !app->menu_open || app->peek_mode || app->dial_edit ||
        app->tab_index != PRISMANTA_TAB_FILMS || !app->row_index || !pm_films(app)) return false;
    prismanta_library_t *lib = pm_lib(app);
    if (lib && (lib->mode || lib->error)) return false;
    const pm_theme_t th = pm_get_theme(app->accent_mode);
    strip->count = (uint8_t)pm_film_visible(app);
    strip->first = pm_film_scroll_start(app);
    strip->y = FILM_SHELF_Y;
    strip->width = FILM_CARD_W;
    strip->height = FILM_CARD_H;
    strip->thickness = FILM_BORDER;
    strip->accent = app->accent_mode;
    strip->lang = app->lang_id;
    strip->guide = app->guide_mode;
    strip->dim = app->guide_dim;
    strip->safe = app->guide_safe;
    for (uint8_t i = 0; i < strip->count; ++i) {
        const uint16_t idx = pm_film_at(strip->first, i);
        strip->cards[i].id = lib && idx ? lib_u32(lib_row(lib, idx)) : idx;
        strip->cards[i].x = (uint16_t)(FILM_SHELF_X + i * (FILM_CARD_W + FILM_CARD_GAP));
        strip->cards[i].rgb = pm_border_rgb(app, &th, idx);
    }
    return true;
}

static void pm_draw_tab_films(const prismanta_app_t *app, const pm_theme_t *th, pm_layer_t *fb) {
    if (pm_films(app) == 0u) {
        pm_draw_text_center(fb, CONTENT_X, CONTENT_Y, CONTENT_W, CONTENT_H,
            pm_tr(app->lang_id, "未加载胶片", "No films loaded"), 0, COL_MUTED_R, COL_MUTED_G, COL_MUTED_B, 230u);
        return;
    }
    const uint16_t start = pm_film_scroll_start(app);
    const int32_t vis = pm_film_visible(app);

    /* Left/Right scroll edge chevrons */
    if (start > 0u) {
        pm_icon_chevron_l(fb, CONTENT_X + 1, CONTENT_Y + 67, th->r, th->g, th->b, 220u);
    } else {
        pm_icon_chevron_l(fb, CONTENT_X + 1, CONTENT_Y + 67, COL_DIM_R, COL_DIM_G, COL_DIM_B, 90u);
    }
    if ((uint32_t)start + FILM_VIS_COUNT <= (uint32_t)pm_films(app)) {
        pm_icon_chevron_r(fb, CONTENT_X + CONTENT_W - 7, CONTENT_Y + 67, th->r, th->g, th->b, 220u);
    } else {
        pm_icon_chevron_r(fb, CONTENT_X + CONTENT_W - 7, CONTENT_Y + 67, COL_DIM_R, COL_DIM_G, COL_DIM_B, 90u);
    }

    for (int32_t i = 0; i < vis; ++i) {
        const uint16_t idx = pm_film_at(start, i);
        const int32_t cx = FILM_SHELF_X + i * (FILM_CARD_W + FILM_CARD_GAP);
        const int32_t cy = FILM_SHELF_Y;
        const uint32_t border = pm_border_rgb(app, th, idx);
        pm_fill_rect(fb, cx, cy, FILM_CARD_W, FILM_CARD_H, 24, 26, 31, 224);
        pm_stroke_rect(fb, cx, cy, FILM_CARD_W, FILM_CARD_H, FILM_BORDER,
                       (uint8_t)(border >> 16), (uint8_t)(border >> 8), (uint8_t)border, 255);

        /* Anchor the barrel to the title centre, excluding the protruding leader. */
        const int32_t body_x = cx + FILM_CARD_W / 2;
        const int32_t icon_bottom = cy + 72;
        char name[24];
        if (idx == 0u) {
            pm_str_copy(name, sizeof(name), pm_tr(app->lang_id, "无胶片模拟", "No Film Simulation"));
            pm_icon_no_film(fb, body_x - 19, icon_bottom - 62,
                            COL_MUTED_R, COL_MUTED_G, COL_MUTED_B);
        } else {
            pm_lut_name_at(app, idx, name, sizeof(name));
            (void)pm_film_draw_shelf_rows(name, fb->rgba, fb->width, fb->height,
                                          body_x - 23, icon_bottom - 65, fb->first, fb->end);
        }

        /* Keep descenders inside the border-only cursor refresh area. */
        pm_layer_t inner = *fb;
        const int32_t bottom = cy + FILM_CARD_H - FILM_BORDER;
        if (inner.end > bottom) inner.end = bottom;
        pm_card_title(&inner, cx + 5, cy + 78, FILM_CARD_W - 10, name, true);
    }
}

/* =========================================================================
 * Tab 2: LUTS — Live LUT Browser + Inspector & Strength
 * ========================================================================= */

static uint16_t pm_lut_scroll_start(const prismanta_app_t *app) {
    const int32_t last = (int32_t)pm_quick(app) + 1 - LUT_VIS_ROWS;
    return last > 0 ? (uint16_t)pm_clamp_i32((int32_t)app->lut_cursor - 2, 0, last) : 0u;
}

static void pm_draw_tab_luts(const prismanta_app_t *app, const pm_theme_t *th, pm_layer_t *fb) {
    const uint8_t lang = app->lang_id;
    const uint16_t total = pm_quick(app);
    const uint16_t start = pm_lut_scroll_start(app);

    /* Left list rows */
    for (int32_t i = 0; i < LUT_VIS_ROWS; ++i) {
        const uint16_t idx = (uint16_t)((int32_t)start + i);
        if (idx > total) {
            break;
        }
        const int32_t ry = CONTENT_Y + i * (LUT_ROW_H + LUT_ROW_GAP);
        const int selected = (app->row_index >= 1u && app->lut_cursor == idx);
        const int active = idx ? pm_quick_active(app) && app->lut_index == pm_lut_pos(app,idx) && app->lut_strength :
            !app->lut_index || pm_other_category_active(app);

        if (selected) {
            pm_fill_rounded_rect(fb, LUT_LIST_X, ry, LUT_LIST_W - 10, LUT_ROW_H, 6, COL_SEL_R, COL_SEL_G, COL_SEL_B, 236u);
            pm_fill_rounded_rect(fb, LUT_LIST_X + 2, ry + 6, 3, LUT_ROW_H - 12, 1, th->r, th->g, th->b, 255u);
        } else {
            pm_fill_rounded_rect(fb, LUT_LIST_X, ry, LUT_LIST_W - 10, LUT_ROW_H, 6, COL_CARD_R, COL_CARD_G, COL_CARD_B, 176u);
        }

        /* Index badge */
        char num[8];
        if (!idx) {
            pm_str_copy(num, sizeof(num), "-");
        } else if (idx < 10u) {
            num[0] = '0';
            num[1] = (char)('0' + idx);
            num[2] = '\0';
        } else {
            (void)pm_u32_to_str(idx, num, sizeof(num));
        }
        pm_draw_text(fb, LUT_LIST_X + 8, ry + 8, num, 0, COL_DIM_R, COL_DIM_G, COL_DIM_B, 255u);

        char name[32];
        if (idx) pm_lut_name_at(app, pm_lut_pos(app,idx), name, sizeof(name));
        else pm_str_copy(name, sizeof(name), pm_tr(lang, "无 LUT", "No LUT"));
        pm_draw_text(
            fb, LUT_LIST_X + 68, ry + 8, name, active ? 1 : 0,
            (active || selected) ? COL_TEXT_R : COL_MUTED_R,
            (active || selected) ? COL_TEXT_G : COL_MUTED_G,
            (active || selected) ? COL_TEXT_B : COL_MUTED_B,
            255u
        );

        /* Favorite star */
        if (pm_is_fav(app, pm_lut_pos(app,idx))) {
            pm_icon_star(fb, LUT_LIST_X + LUT_LIST_W - 48, ry + 13, 1, th->r, th->g, th->b, 255u);
        }

        /* Active green check */
        if (active) {
            pm_icon_check(fb, LUT_LIST_X + LUT_LIST_W - 28, ry + 9, COL_GREEN_R, COL_GREEN_G, COL_GREEN_B, 255u);
        }
    }

    /* Slim scrollbar */
    if (total + 1u > LUT_VIS_ROWS) {
        const int32_t sbx = LUT_LIST_X + LUT_LIST_W - 5;
        const int32_t sbh = CONTENT_H;
        pm_fill_rounded_rect(fb, sbx, CONTENT_Y, 4, sbh, 2, 42u, 46u, 56u, 150u);
        const int32_t count = (int32_t)total + 1;
        const int32_t th_h = pm_clamp_i32((sbh * LUT_VIS_ROWS) / count, 18, sbh);
        const int32_t th_y = CONTENT_Y + ((sbh - th_h) * start) / (count - LUT_VIS_ROWS);
        pm_fill_rounded_rect(fb, sbx, th_y, 4, th_h, 2, th->r, th->g, th->b, 210u);
    }

    /* Right inspector panel (borderless tonal surface for S9 restraint) */
    pm_fill_rounded_rect(fb, LUT_INSP_X, CONTENT_Y, LUT_INSP_W, CONTENT_H - 2, 9, COL_CARD_R, COL_CARD_G, COL_CARD_B, 210u);

    const uint16_t show_idx = app->lut_cursor <= pm_quick(app) ? pm_lut_pos(app,app->lut_cursor) : app->lut_index;
    if (!show_idx) {
        pm_draw_text_center(fb, LUT_INSP_X, CONTENT_Y, LUT_INSP_W, CONTENT_H,
            pm_lib(app) ? pm_tr(lang, "长按 SET 添加 LUT", "Hold SET to add a LUT") :
                          pm_tr(lang, "无 LUT", "No LUT"), 0, COL_MUTED_R, COL_MUTED_G, COL_MUTED_B, 255u);
        return;
    }
    const uint8_t strength = pm_lib(app) && show_idx && show_idx != app->lut_index
        ? lib_row(pm_lib(app), show_idx)[4] : app->lut_strength;
    char sname[28];
    pm_lut_name_at(app, show_idx, sname, sizeof(sname));
    const pm_lut_chip_t st = pm_lut_chip_for_name(sname, show_idx);

    /* Color chip swatch + title + star toggle */
    pm_fill_rounded_rect(fb, LUT_INSP_X + 16, CONTENT_Y + 16, 12, 32, 3, st.body_r, st.body_g, st.body_b, 255u);
    pm_fill_rect(fb, LUT_INSP_X + 16, CONTENT_Y + 24, 12, 6, st.stripe_r, st.stripe_g, st.stripe_b, 255u);
    pm_truncate_to_width(sname, LUT_INSP_W - 76, 1);
    pm_draw_text(fb, LUT_INSP_X + 36, CONTENT_Y + 24, sname, 1, COL_TEXT_R, COL_TEXT_G, COL_TEXT_B, 255u);
    if (show_idx > 0u) {
        const int fav = pm_is_fav(app, show_idx);
        pm_icon_star(
            fb, LUT_INSP_X + LUT_INSP_W - 22, CONTENT_Y + 26, fav,
            fav ? th->r : COL_DIM_R, fav ? th->g : COL_DIM_G, fav ? th->b : COL_DIM_B, 255u
        );
    }

    /* Strength slider */
    char pct[12];
    const uint32_t plen = pm_u32_to_str(strength, pct, sizeof(pct));
    if (plen + 1u < sizeof(pct)) {
        pct[plen] = '%';
        pct[plen + 1u] = '\0';
    }
    pm_draw_text(fb, LUT_INSP_X + 16, CONTENT_Y + 72, pm_tr(lang, "强度", "Strength"), 0, COL_MUTED_R, COL_MUTED_G, COL_MUTED_B, 255u);
    pm_draw_text(fb, LUT_INSP_X + LUT_INSP_W - 16 - pm_text_w(pct, 1), CONTENT_Y + 72, pct, 1, th->r, th->g, th->b, 255u);
    pm_draw_slider_linear(fb, th, LUT_INSP_X + 16, CONTENT_Y + 102, LUT_INSP_W - 32, (int32_t)strength, 0, 100, app->row_index >= 1u);

}

/* =========================================================================
 * Tab 3: TUNE — Real-time Strength, WB Warm/Cool, Tint, Contrast, Grain
 * ========================================================================= */

static int32_t pm_tune_count(const prismanta_app_t *app) {
    return app->grain_unavailable ? 4 : 5;
}

static int32_t pm_deck_inset(const prismanta_app_t *app) {
    return app->tab_index == PRISMANTA_TAB_TUNE ? CONTENT_H - TUNE_H : 0;
}

/* Keep the viewport stationary until the cursor crosses a visible edge. */
static void pm_follow_tune_row(prismanta_app_t *app) {
    if (!app) return;
    if (app->tab_index == PRISMANTA_TAB_TUNE && !app->lut_index) {
        app->row_index = 0u;
        app->dial_edit = 0u;
    }
    if (app->tab_index != PRISMANTA_TAB_TUNE || !app->row_index) {
        app->tune_first = 0;
        return;
    }
    const int32_t row = app->row_index - 1;
    const int32_t first = pm_clamp_i32(app->tune_first, row + 1 - TUNE_VISIBLE, row);
    app->tune_first = (uint8_t)pm_clamp_i32(first, 0, pm_tune_count(app) - TUNE_VISIBLE) & 3u;
}

static int32_t pm_tune_thumb_h(const prismanta_app_t *app) {
    return TUNE_H * TUNE_VISIBLE / pm_tune_count(app);
}

static int32_t pm_tune_thumb_y(const prismanta_app_t *app) {
    return TUNE_Y + (TUNE_H - pm_tune_thumb_h(app)) * app->tune_first /
                    (pm_tune_count(app) - TUNE_VISIBLE);
}

static void pm_draw_tab_tune(const prismanta_app_t *app, const pm_theme_t *th, pm_layer_t *fb) {
    const uint8_t lang = app->lang_id;
    if (!app->lut_index) {
        pm_draw_text_center(fb, CONTENT_X, TUNE_Y, CONTENT_W, TUNE_H,
            pm_tr(lang, "请选择胶片或 LUT", "Select a film or LUT to adjust"), 0,
            COL_MUTED_R, COL_MUTED_G, COL_MUTED_B, 255u);
        return;
    }
    static const char *const LABELS_ZH[5] = {
        "强度", "色温", "色调", "对比", "JPEG 颗粒",
    };
    static const char *const LABELS_EN[5] = {
        "Strength", "Temperature", "Tint", "Contrast", "JPEG grain",
    };
    const char *const *labels = (lang == 0u) ? LABELS_ZH : LABELS_EN;

    const int32_t track_x = TUNE_SCROLL_X + 17;
    pm_fill_rounded_rect(fb, track_x, TUNE_Y, 6, TUNE_H, 3, 69, 73, 84, 200);
    pm_fill_rounded_rect(fb, track_x, pm_tune_thumb_y(app), 6, pm_tune_thumb_h(app), 3,
                         th->r, th->g, th->b, 255);
    for (int32_t i = 0; i < TUNE_VISIBLE; ++i) {
        const int32_t r = app->tune_first + i;
        const int32_t ry = TUNE_Y + i * TUNE_STEP;
        if (ry >= fb->end || ry + TUNE_ROW_H <= fb->first) continue;
        const int focused = (app->row_index == (uint8_t)(r + 1));

        if (focused) {
            pm_fill_rounded_rect(fb, CONTENT_X, ry, TUNE_ROW_W, TUNE_ROW_H, 6, COL_SEL_R, COL_SEL_G, COL_SEL_B, 232u);
            pm_fill_rounded_rect(fb, CONTENT_X + 2, ry + 6, 3, TUNE_ROW_H - 12, 1, th->r, th->g, th->b, 255u);
        } else {
            pm_fill_rounded_rect(fb, CONTENT_X, ry, TUNE_ROW_W, TUNE_ROW_H, 6, COL_CARD_R, COL_CARD_G, COL_CARD_B, 176u);
        }

        pm_draw_text(
            fb, CONTENT_X + 16, ry + (TUNE_ROW_H - 10) / 2, labels[r], focused ? 1 : 0,
            focused ? COL_TEXT_R : COL_MUTED_R,
            focused ? COL_TEXT_G : COL_MUTED_G,
            focused ? COL_TEXT_B : COL_MUTED_B,
            255u
        );

        char val_buf[16];
        if (r == 0) {
            pm_draw_slider_linear(fb, th, TUNE_SLIDER_X, ry + (TUNE_ROW_H - 6) / 2, TUNE_SLIDER_W, (int32_t)app->lut_strength, 0, 100, focused);
            const uint32_t n = pm_u32_to_str(app->lut_strength, val_buf, sizeof(val_buf));
            if (n + 1u < sizeof(val_buf)) { val_buf[n] = '%'; val_buf[n + 1u] = '\0'; }
            pm_draw_text_center(fb, TUNE_SLIDER_X + TUNE_SLIDER_W + 10, ry, 84, TUNE_ROW_H, val_buf, 1, th->r, th->g, th->b, 255u);
        } else if (r == 1) {
            pm_draw_slider_bipolar(
                fb, th, TUNE_SLIDER_X, ry + (TUNE_ROW_H - 6) / 2, TUNE_SLIDER_W, (int32_t)app->wb_warm, 12,
                88u, 152u, 236u, 238u, 168u, 72u, focused
            );
            (void)pm_i32_to_str_signed((int32_t)app->wb_warm, val_buf, sizeof(val_buf));
            pm_draw_text_center(fb, TUNE_SLIDER_X + TUNE_SLIDER_W + 10, ry, 84, TUNE_ROW_H, val_buf, 1,
                app->wb_warm != 0 ? th->r : COL_MUTED_R,
                app->wb_warm != 0 ? th->g : COL_MUTED_G,
                app->wb_warm != 0 ? th->b : COL_MUTED_B, 255u);
        } else if (r == 2) {
            pm_draw_slider_bipolar(
                fb, th, TUNE_SLIDER_X, ry + (TUNE_ROW_H - 6) / 2, TUNE_SLIDER_W, (int32_t)app->wb_tint, 12,
                74u, 206u, 124u, 224u, 96u, 186u, focused
            );
            (void)pm_i32_to_str_signed((int32_t)app->wb_tint, val_buf, sizeof(val_buf));
            pm_draw_text_center(fb, TUNE_SLIDER_X + TUNE_SLIDER_W + 10, ry, 84, TUNE_ROW_H, val_buf, 1,
                app->wb_tint != 0 ? th->r : COL_MUTED_R,
                app->wb_tint != 0 ? th->g : COL_MUTED_G,
                app->wb_tint != 0 ? th->b : COL_MUTED_B, 255u);
        } else if (r == 3) {
            pm_draw_slider_bipolar(
                fb, th, TUNE_SLIDER_X, ry + (TUNE_ROW_H - 6) / 2, TUNE_SLIDER_W, (int32_t)app->contrast, 20,
                140u, 148u, 166u, th->r, th->g, th->b, focused
            );
            (void)pm_i32_to_str_signed((int32_t)app->contrast, val_buf, sizeof(val_buf));
            pm_draw_text_center(fb, TUNE_SLIDER_X + TUNE_SLIDER_W + 10, ry, 84, TUNE_ROW_H, val_buf, 1,
                app->contrast != 0 ? th->r : COL_MUTED_R,
                app->contrast != 0 ? th->g : COL_MUTED_G,
                app->contrast != 0 ? th->b : COL_MUTED_B, 255u);
        } else {
            for (uint8_t g = 0u; g < 4u; ++g) {
                pm_draw_pill(fb, th, TUNE_SLIDER_X + g * TUNE_GRAIN_STEP, ry + 2,
                             TUNE_GRAIN_STEP - 6, TUNE_ROW_H - 4, pm_grain_label(lang, g),
                             app->grain_level == g);
            }
        }
    }
}

/* Camera preferences */
static void pm_draw_tab_prefs(const prismanta_app_t *app, const pm_theme_t *th, pm_layer_t *fb) {
    const uint8_t lang = app->lang_id;
    static const char *const LABELS_ZH[PREFS_ROWS] = {
        "唤起菜单的按键", "按键方式", "开机时恢复上次使用的胶片或 LUT", "半按快门退出菜单",
    };
    static const char *const LABELS_EN[PREFS_ROWS] = {
        "Menu shortcut", "Press type", "Restore last film or LUT on startup", "Half-press shutter to close menu",
    };
    const char *const *labels = (lang == 0u) ? LABELS_ZH : LABELS_EN;
    const int32_t px0 = PREFS_PICKER_X;

    for (int32_t r = 0; r < PREFS_ROWS; ++r) {
        const int32_t ry = CONTENT_Y + r * (PREFS_ROW_H + PREFS_ROW_GAP);
        const int focused = (app->row_index == (uint8_t)(r + 1));

        pm_fill_rounded_rect(fb, CONTENT_X, ry, CONTENT_W, PREFS_ROW_H, 7, focused ? COL_SEL_R : COL_CARD_R, focused ? COL_SEL_G : COL_CARD_G, focused ? COL_SEL_B : COL_CARD_B, focused ? 230u : 182u);
        if (focused) {
            pm_fill_rounded_rect(fb, CONTENT_X + 2, ry + 7, 3, PREFS_ROW_H - 14, 1, th->r, th->g, th->b, 255u);
        }
        pm_draw_text(
            fb, CONTENT_X + 16, ry + (PREFS_ROW_H - 10) / 2, labels[r], focused ? 1 : 0,
            focused ? COL_TEXT_R : COL_MUTED_R,
            focused ? COL_TEXT_G : COL_MUTED_G,
            focused ? COL_TEXT_B : COL_MUTED_B,
            255u
        );

        const int32_t py = ry + 3, ph = PREFS_ROW_H - 6;
        if (r == 0) {
            static const char *const keys[PRISMANTA_TRIGGER_KEYS] = {
                "Fn1", "Fn2", "Fn3", "Fn4", "MENU/SET", "DISP"
            };
            pm_draw_pill(fb, th, px0, py, PREFS_PICKER_W, ph, keys[prismanta_trigger_index(app->trigger_mode)], 1);
            pm_icon_chevron_l(fb, px0 + 15, ry + 12, th->fg_r, th->fg_g, th->fg_b, 255u);
            pm_icon_chevron_r(fb, px0 + PREFS_PICKER_W - 21, ry + 12, th->fg_r, th->fg_g, th->fg_b, 255u);
        } else {
            const bool enabled = r == 1 ? pm_trigger_hold(app->trigger_mode) :
                                 r == 2 ? app->auto_apply : app->half_shutter_exit;
            pm_draw_pill(fb, th, px0, py, PREFS_OPTION_W, ph,
                         r == 1 ? pm_tr(lang, "短按", "Short") : pm_tr(lang, "关", "OFF"), !enabled);
            pm_draw_pill(fb, th, px0 + PREFS_STEP, py, PREFS_OPTION_W, ph,
                         r == 1 ? pm_tr(lang, "长按", "Long") : pm_tr(lang, "开", "ON"), enabled);
        }
    }
}

/* =========================================================================
 * Bottom Darkroom Deck Frame & Tab Bar
 * ========================================================================= */

#include "library_menu.inc"

static const char *pm_tab_label(const prismanta_app_t *app, uint8_t tab) {
    static const char *const zh[] = { "胶片模拟", "LUT", "微调", "设置" };
    static const char *const en[] = { "Films", "LUTs", "Adjust", "Settings" };
    return pm_tr(app->lang_id, zh[tab], en[tab]);
}

static void pm_draw_menu_deck(const prismanta_app_t *app, pm_layer_t *fb) {
    const pm_theme_t th = pm_get_theme(app->accent_mode);
    const uint8_t lang = app->lang_id;

    const int32_t inset = pm_deck_inset(app);
    const int32_t deck_y = DECK_Y + inset;
    const int32_t tab_y = TAB_BAR_Y + inset;
    pm_fill_rounded_rect(fb, DECK_X, deck_y, DECK_W, DECK_H - inset, DECK_R, COL_GLASS_R, COL_GLASS_G, COL_GLASS_B, 214u);
    pm_stroke_rounded_rect(fb, DECK_X, deck_y, DECK_W, DECK_H - inset, DECK_R, 255u, 255u, 255u, 22u);
    pm_fill_rect(fb, DECK_X + 18, deck_y + 1, DECK_W - 36, 1, 255u, 255u, 255u, 24u);

    if (pm_lib(app) && pm_lib(app)->error) {
        pm_fill_rounded_rect(fb,360,382,240,31,6,28,29,34,245);
        pm_draw_text_center(fb,360,382,240,31,pm_lib(app)->error==1u?pm_tr(lang,"读取失败","Read failed"):pm_tr(lang,"保存失败","Save failed"),0,255,195,126,255);
    }
    if (pm_lib(app) && pm_lib(app)->mode) {lib_draw(app,&th,fb);return;}

    /* UP can focus the tabs without hiding the controls. */
    const int32_t tab_gap = 8;
    const int32_t tab_w = (TAB_BAR_W + tab_gap) / PRISMANTA_TAB_COUNT - tab_gap;

    for (uint8_t t = 0u; t < PRISMANTA_TAB_COUNT; ++t) {
        const int32_t tx = TAB_BAR_X + (int32_t)t * (tab_w + tab_gap);
        const int active = (app->tab_index == t);

        if (active) {
            pm_fill_rounded_rect(fb, tx, tab_y, tab_w, TAB_BAR_H, 7, 30u, 34u, 42u, 228u);
            pm_fill_rounded_rect(fb, tx + 28, tab_y + TAB_BAR_H - 3, tab_w - 56, 2, 1, th.r, th.g, th.b, 255u);
            if (!app->row_index) {
                pm_stroke_rounded_rect(fb, tx, tab_y, tab_w, TAB_BAR_H, 7, th.r, th.g, th.b, 195u);
            }
            if (pm_lib(app) && t == PRISMANTA_TAB_LUTS) {
                for (int i = 0; i < 3; ++i) {
                    pm_fill_rounded_rect(fb, tx + tab_w - 30 + i * 6, tab_y + TAB_BAR_H / 2 - 2,
                                         4, 4, 2, th.r, th.g, th.b, 245u);
                }
            }
        }

        pm_heading_center(
            fb, tx, tab_y, tab_w, TAB_BAR_H - 4, pm_tab_label(app, t), 0,
            active ? COL_TEXT_R : COL_MUTED_R,
            active ? COL_TEXT_G : COL_MUTED_G,
            active ? COL_TEXT_B : COL_MUTED_B,
            255u
        );
    }

    /* Hairline divider beneath tabs */
    pm_fill_rect(fb, DECK_X + 18, tab_y + TAB_BAR_H + 5, DECK_W - 36, 1, 255u, 255u, 255u, 16u);

    /* Active tab content */
    switch (app->tab_index) {
        case PRISMANTA_TAB_FILMS:  pm_draw_tab_films(app, &th, fb); break;
        case PRISMANTA_TAB_LUTS:   pm_draw_tab_luts(app, &th, fb); break;
        case PRISMANTA_TAB_TUNE:   pm_draw_tab_tune(app, &th, fb); break;
        default:                   pm_draw_tab_prefs(app, &th, fb); break;
    }

    if (app->dial_edit && app->row_index > 0u) {
        const int32_t row = (int32_t)app->row_index - 1;
        const int tune = app->tab_index == PRISMANTA_TAB_TUNE;
        const int32_t h = tune ? TUNE_ROW_H : PREFS_ROW_H;
        const int32_t gap = tune ? TUNE_ROW_GAP : PREFS_ROW_GAP;
        const int32_t y = tune ? TUNE_Y + (row - app->tune_first) * (h + gap)
                               : CONTENT_Y + row * (h + gap);
        pm_stroke_rounded_rect(fb, CONTENT_X, y, tune ? TUNE_ROW_W : CONTENT_W, h, tune ? 6 : 7,
                               th.r, th.g, th.b, 255u);
    }
}

/* =========================================================================
 * State manipulation helpers
 * ========================================================================= */

static uint8_t pm_tab_max_row(const prismanta_app_t *app) {
    switch (app->tab_index) {
        case PRISMANTA_TAB_FILMS:  return 1u;
        case PRISMANTA_TAB_LUTS:   return 1u;
        case PRISMANTA_TAB_TUNE:   return (uint8_t)pm_tune_count(app);
        case PRISMANTA_TAB_PREFS:  return PREFS_ROWS;
        default:                   return 1u;
    }
}

static void pm_step_lut(prismanta_app_t *app, int32_t dir) {
    if (pm_browsing_quick(app)) {
        const int32_t n = (int32_t)pm_quick(app) + 1;
        const uint16_t next = (uint16_t)(((int32_t)app->lut_cursor + dir + n) % n);
        (void)pm_select_option(app, pm_lut_pos(app, next));
        return;
    }
    if (pm_lib(app)) {
        const int32_t n = (int32_t)PM_FILM_SLOTS + 1;
        const uint16_t next = (uint16_t)(((int32_t)app->film_cursor + dir + n) % n);
        (void)pm_select_option(app, next);
        return;
    }
    if (app->lut_count == 0u) {
        return;
    }
    const int32_t total = (int32_t)app->lut_count + 1;
    int32_t next = (int32_t)app->film_cursor + dir;
    if (next < 0) {
        next = total - 1;
    } else if (next >= total) {
        next = 0;
    }
    pm_apply_lut_index(app, (uint16_t)next);
}

static void pm_step_tab(prismanta_app_t *app, int32_t dir) {
    app->tab_index = (uint8_t)(((int32_t)app->tab_index + dir + PRISMANTA_TAB_COUNT) % PRISMANTA_TAB_COUNT);
    app->dial_edit = 0u;
}

/* An inspector may be focused on a quick entry while a film is still active. */
static int pm_focus_quick(prismanta_app_t *app) {
    if (!app->lut_cursor) return 0;
    if (!pm_lib(app)) return 1;
    uint16_t pos = pm_lut_pos(app, app->lut_cursor);
    if (!pos) return 0;
    if (pos != app->lut_index) pm_apply_lut_index(app, pos);
    return app->lut_index == pos;
}

static void pm_adjust_current(prismanta_app_t *app, int32_t dir) {
    switch (app->tab_index) {
        case PRISMANTA_TAB_FILMS:
            pm_step_lut(app, dir);
            break;
        case PRISMANTA_TAB_LUTS:
            if (!pm_focus_quick(app)) break;
            app->lut_strength = (uint8_t)pm_clamp_i32((int32_t)app->lut_strength + dir * 5, 0, 100);
            break;
        case PRISMANTA_TAB_TUNE:
            if (app->row_index == 1u) {
                app->lut_strength = (uint8_t)pm_clamp_i32((int32_t)app->lut_strength + dir * 5, 0, 100);
            } else if (app->row_index == 2u) {
                app->wb_warm = (int8_t)pm_clamp_i32((int32_t)app->wb_warm + dir, -12, 12);
            } else if (app->row_index == 3u) {
                app->wb_tint = (int8_t)pm_clamp_i32((int32_t)app->wb_tint + dir, -12, 12);
            } else if (app->row_index == 4u) {
                app->contrast = (int8_t)pm_clamp_i32((int32_t)app->contrast + dir * 2, -20, 20);
            } else if (app->row_index == 5u && !app->grain_unavailable) {
                app->grain_level = (uint8_t)pm_clamp_i32((int32_t)app->grain_level + dir, 0, 3);
            }
            break;
        case PRISMANTA_TAB_PREFS:
            if (app->row_index == 1u) {
                pm_step_trigger(app, dir);
            } else if (app->row_index == 2u) {
                app->trigger_mode = prismanta_trigger_pairs[prismanta_trigger_index(app->trigger_mode)]
                                                           [!pm_trigger_hold(app->trigger_mode)];
            } else if (app->row_index == 3u) {
                app->auto_apply ^= 1u;
            } else if (app->row_index == 4u) {
                app->half_shutter_exit = (uint8_t)(app->half_shutter_exit ? 0u : 1u);
            }
            break;
        default:
            break;
    }
}

static void pm_turn_dial(prismanta_app_t *app, prismanta_key_t key) {
    if (!app->menu_open || app->touch_target != TOUCH_NONE) {
        return;
    }
    const int front = key == PRISMANTA_KEY_FRONT_PREV || key == PRISMANTA_KEY_FRONT_NEXT;
    const int32_t dir = (key == PRISMANTA_KEY_FRONT_PREV || key == PRISMANTA_KEY_REAR_PREV ||
                         key == PRISMANTA_KEY_DIAL_PREV) ? -1 : 1;
    if (app->peek_mode) {
        if (!front) {
            pm_step_lut(app, dir);
        }
        return;
    }
    const int shared = key == PRISMANTA_KEY_DIAL_PREV || key == PRISMANTA_KEY_DIAL_NEXT;
    if (front || (shared && !app->row_index)) {
        pm_step_tab(app, dir);
        if (front) app->row_index = 1u;
    } else if (app->tab_index == PRISMANTA_TAB_FILMS || app->tab_index == PRISMANTA_TAB_LUTS) {
        app->row_index = 1u;
        pm_step_lut(app, dir);
    } else if (app->dial_edit) {
        pm_adjust_current(app, dir);
    } else {
        const int32_t rows = pm_tab_max_row(app);
        if (!app->row_index) app->row_index = dir > 0 ? 1u : (uint8_t)rows;
        else app->row_index = (uint8_t)(((int32_t)app->row_index - 1 + dir + rows) % rows + 1);
    }
}

static void pm_apply_touch_slider(prismanta_app_t *app, uint8_t target, int32_t x) {
    if (target == TOUCH_LUTS_STRENGTH) {
        const int32_t sx = LUT_INSP_X + 16;
        const int32_t sw = LUT_INSP_W - 32;
        const int32_t rel = pm_clamp_i32(x - sx, 0, sw);
        app->lut_strength = (uint8_t)pm_clamp_i32(((rel * 100 + sw / 2) / sw + 2) / 5 * 5, 0, 100);
        return;
    }
    const int32_t rel = pm_clamp_i32(x - TUNE_SLIDER_X, 0, TUNE_SLIDER_W);
    if (target == TOUCH_TUNE_STRENGTH) {
        app->lut_strength = (uint8_t)pm_clamp_i32(((rel * 100 + TUNE_SLIDER_W / 2) / TUNE_SLIDER_W + 2) / 5 * 5, 0, 100);
    } else if (target == TOUCH_TUNE_WARM) {
        app->wb_warm = (int8_t)pm_clamp_i32((rel * 24 + TUNE_SLIDER_W / 2) / TUNE_SLIDER_W - 12, -12, 12);
    } else if (target == TOUCH_TUNE_TINT) {
        app->wb_tint = (int8_t)pm_clamp_i32((rel * 24 + TUNE_SLIDER_W / 2) / TUNE_SLIDER_W - 12, -12, 12);
    } else if (target == TOUCH_TUNE_CONTRAST) {
        const int32_t raw = (rel * 40 + TUNE_SLIDER_W / 2) / TUNE_SLIDER_W - 20;
        app->contrast = (int8_t)pm_clamp_i32((raw / 2) * 2, -20, 20);
    }
}

/* =========================================================================
 * Public API
 * ========================================================================= */

void prismanta_app_init(prismanta_app_t *app, const prismanta_hal_t *hal) {
    if (app == NULL) {
        return;
    }
    pm_zero_app(app);
    app->hal = hal;
    app->menu_open = 1u;
    app->lang_id = 1u;
    app->tab_index = (uint8_t)PRISMANTA_TAB_FILMS;
    app->row_index = 1u;
    app->lut_index = 0u;
    app->last_lut_index = 1u;
    app->film_cursor = 0u;
    app->lut_cursor = 0u;
    app->lut_strength = 90u;
    app->wb_warm = 0;
    app->wb_tint = 0;
    app->contrast = 0;
    app->grain_level = (uint8_t)PRISMANTA_GRAIN_OFF;
    app->guide_mode = (uint8_t)PRISMANTA_GUIDE_OFF;
    app->guide_dim = 2u; /* 60% */
    app->guide_safe = 0u;
    app->trigger_mode = (uint8_t)PRISMANTA_TRIGGER_FN4_CLICK;
    app->accent_mode = (uint8_t)PRISMANTA_ACCENT_AMBER;
    app->auto_apply = 1u;
    app->half_shutter_exit = 1u;
    app->hud_mode = 1u;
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
    app->lut_pack_len = len;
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

static void pm_key_impl(prismanta_app_t *app, prismanta_key_t key) {
    if (app == NULL) {
        return;
    }
    prismanta_library_t *lib = pm_lib(app);
    if (lib && app->menu_open && app->row_index && !app->peek_mode) {
        if (lib->mode) {
            lib_key(app, key);
            return;
        }
        if (app->tab_index == PRISMANTA_TAB_LUTS &&
            (key == PRISMANTA_KEY_MANAGE || key == PRISMANTA_KEY_FN1)) {
            lib_open(app, pm_lut_pos(app, app->lut_cursor));
            return;
        }
    }
    if (key >= PRISMANTA_KEY_FRONT_PREV && key <= PRISMANTA_KEY_DIAL_NEXT) {
        pm_turn_dial(app, key);
        return;
    }
    if (key == PRISMANTA_KEY_BACK || key == PRISMANTA_KEY_DISP || key == PRISMANTA_KEY_PLAY ||
        key == PRISMANTA_KEY_UP || key == PRISMANTA_KEY_DOWN) {
        app->dial_edit = 0u;
    }
    if (key == PRISMANTA_KEY_BACK && app->menu_open) {
        prismanta_app_close_menu(app);
        return;
    }

    if (!app->menu_open) {
        if (key == PRISMANTA_KEY_SET || key == PRISMANTA_KEY_FN1 || key == PRISMANTA_KEY_BACK) {
            app->menu_open = 1u;
            if (!app->row_index) app->row_index = 1u;
            app->peek_mode = 0u;
        } else if (key == PRISMANTA_KEY_LEFT) {
            pm_step_lut(app, -1);
        } else if (key == PRISMANTA_KEY_RIGHT) {
            pm_step_lut(app, 1);
        } else if (key == PRISMANTA_KEY_DISP) {
            app->hud_mode = (uint8_t)(app->hud_mode ? 0u : 1u);
        } else if (key == PRISMANTA_KEY_PLAY) {
            pm_toggle_fav(app, app->lut_index);
        }
        return;
    }

    /* DISP toggles full-bleed Peek mode while menu is open */
    if (key == PRISMANTA_KEY_DISP) {
        app->peek_mode = (uint8_t)(app->peek_mode ? 0u : 1u);
        app->touch_target = TOUCH_NONE;
        return;
    }

    /* Peek mode shortcuts: full-bleed LUT auditioning */
    if (app->peek_mode) {
        if (key == PRISMANTA_KEY_LEFT) {
            pm_step_lut(app, -1);
        } else if (key == PRISMANTA_KEY_RIGHT) {
            pm_step_lut(app, 1);
        } else if (key == PRISMANTA_KEY_PLAY) {
            pm_toggle_fav(app, app->lut_index);
        } else if (key == PRISMANTA_KEY_SET) {
            app->peek_mode = 0u;
        }
        return;
    }

    if (!app->row_index) {
        if (key == PRISMANTA_KEY_LEFT || key == PRISMANTA_KEY_RIGHT)
            pm_step_tab(app, key == PRISMANTA_KEY_LEFT ? -1 : 1);
        else if (key == PRISMANTA_KEY_SET || key == PRISMANTA_KEY_DOWN || key == PRISMANTA_KEY_MANAGE)
            app->row_index = 1u;
        return;
    }

    /* Menu open shortcuts */
    if (key == PRISMANTA_KEY_FN2 && app->tab_index == PRISMANTA_TAB_LUTS) {
        if (pm_focus_quick(app)) app->lut_strength = 100u;
        return;
    }
    if (key == PRISMANTA_KEY_PLAY) {
        if (app->tab_index == PRISMANTA_TAB_FILMS) return;
        if (app->tab_index == PRISMANTA_TAB_LUTS) {
            pm_toggle_fav(app, pm_lut_pos(app,app->lut_cursor));
        } else if (app->tab_index == PRISMANTA_TAB_TUNE) {
            app->lut_strength = 100u;
            app->wb_warm = 0;
            app->wb_tint = 0;
            app->contrast = 0;
            if (!app->grain_unavailable) app->grain_level = (uint8_t)PRISMANTA_GRAIN_OFF;
        } else {
            prismanta_app_close_menu(app);
        }
        return;
    }

    const uint8_t max_row = pm_tab_max_row(app);
    switch (key) {
        case PRISMANTA_KEY_UP:
            if (app->tab_index == PRISMANTA_TAB_LUTS) {
                if (app->lut_cursor > 0u) {
                    pm_step_lut(app, -1);
                } else {
                    app->row_index = 0u;
                }
            } else {
                --app->row_index;
            }
            break;
        case PRISMANTA_KEY_DOWN:
            if (app->tab_index == PRISMANTA_TAB_LUTS) {
                if (app->lut_cursor < pm_quick(app)) {
                    pm_step_lut(app, 1);
                }
            } else if (app->row_index < max_row) {
                ++app->row_index;
            }
            break;
        case PRISMANTA_KEY_LEFT:
            pm_adjust_current(app, -1);
            break;
        case PRISMANTA_KEY_RIGHT:
            pm_adjust_current(app, 1);
            break;
        case PRISMANTA_KEY_SET:
            if (app->tab_index == PRISMANTA_TAB_FILMS || app->tab_index == PRISMANTA_TAB_LUTS) {
                const uint16_t pos = app->tab_index == PRISMANTA_TAB_FILMS ?
                    app->film_cursor : pm_lut_pos(app, app->lut_cursor);
                if (pm_select_option(app, pos)) prismanta_app_close_menu(app);
            } else if (app->tab_index == PRISMANTA_TAB_PREFS && app->row_index >= 2u) {
                pm_adjust_current(app, 1);
            } else {
                app->dial_edit = (uint8_t)!app->dial_edit;
            }
            break;
        default:
            break;
    }
}

void prismanta_app_close_menu(prismanta_app_t *app) {
    if (!app) return;
    app->menu_open = 0u;
    app->peek_mode = 0u;
    app->dial_edit = 0u;
    app->touch_target = TOUCH_NONE;
    if (pm_lib(app)) {
        pm_lib(app)->mode = PM_NORMAL;
        (void)prismanta_library_save(app);
    }
}

void prismanta_app_on_key(prismanta_app_t *app,prismanta_key_t key) {
    pm_key_impl(app,key);
    pm_follow_tune_row(app);
    if (pm_lib(app) && !pm_lib(app)->mode) {
        lib_store_tuning(app);
        if (!app->dial_edit && (pm_lib(app)->dirty || key==PRISMANTA_KEY_SET ||
            key==PRISMANTA_KEY_BACK || app->tab_index==PRISMANTA_TAB_PREFS))
            (void)prismanta_library_save(app);
    }
}

static void pm_scroll_tune(prismanta_app_t *app, int32_t y) {
    const int32_t travel = TUNE_H - pm_tune_thumb_h(app);
    const int32_t grab = (int32_t)app->touch_target - (int32_t)TOUCH_TUNE_SCROLL;
    const int32_t offset = pm_clamp_i32(y - TUNE_Y - grab, 0, travel);
    const int32_t first = (offset * (pm_tune_count(app) - TUNE_VISIBLE) + travel / 2) / travel;
    app->tune_first = (uint8_t)first & 3u;
    app->row_index = (uint8_t)pm_clamp_i32(app->row_index, first + 1, first + TUNE_VISIBLE);
}

static void pm_touch_impl(prismanta_app_t *app, int32_t x, int32_t y, prismanta_touch_phase_t phase) {
    if (app == NULL) {
        return;
    }
    if (phase == PRISMANTA_TOUCH_UP) {
        app->touch_target = TOUCH_NONE;
        return;
    }
    if (phase == PRISMANTA_TOUCH_MOVE) {
        if (app->touch_target >= TOUCH_TUNE_SCROLL) {
            pm_scroll_tune(app, y);
        } else if (app->touch_target != TOUCH_NONE) {
            pm_apply_touch_slider(app, app->touch_target, x);
        }
        return;
    }
    if (phase != PRISMANTA_TOUCH_DOWN) {
        return;
    }
    app->dial_edit = 0u;
    if (pm_lib(app) && pm_lib(app)->mode) {lib_touch(app,x,y);return;}

    if (!app->menu_open) {
        if (x >= 850 && x <= 952 && y >= 584 && y <= 632) {
            pm_key_impl(app, PRISMANTA_KEY_SET);
        }
        return;
    }

    /* Top bar back button */
    if (y >= 0 && y <= TOPBAR_H && x >= TOPBAR_BACK_X - 8 && x <= 952) {
        pm_key_impl(app, PRISMANTA_KEY_BACK);
        return;
    }

    /* Top bar DISP peek toggle */
    if (y >= 0 && y <= TOPBAR_H && x >= TOPBAR_PEEK_X - 4 && x <= TOPBAR_PEEK_X + TOPBAR_PEEK_W + 4) {
        app->peek_mode = (uint8_t)(app->peek_mode ? 0u : 1u);
        app->touch_target = TOUCH_NONE;
        return;
    }

    /* In Peek mode, ignore deck taps while viewfinder is full-bleed */
    if (app->peek_mode) {
        return;
    }

    /* Tab bar */
    const int32_t tab_y = TAB_BAR_Y + pm_deck_inset(app);
    if (y >= tab_y && y < tab_y + TAB_BAR_H) {
        const int32_t tab_gap = 8;
        const int32_t tab_w = (TAB_BAR_W + tab_gap) / PRISMANTA_TAB_COUNT - tab_gap;
        for (uint8_t t = 0u; t < PRISMANTA_TAB_COUNT; ++t) {
            const int32_t tx = TAB_BAR_X + (int32_t)t * (tab_w + tab_gap);
            if (x >= tx && x <= tx + tab_w) {
                if (pm_lib(app) && t == app->tab_index && t == PRISMANTA_TAB_LUTS) {
                    lib_open(app, pm_lut_pos(app, app->lut_cursor));
                    return;
                }
                app->tab_index = t;
                app->row_index = 1u;
                return;
            }
        }
    }

    if (y < CONTENT_Y || y >= CONTENT_Y + CONTENT_H) {
        return;
    }

    if (app->tab_index == PRISMANTA_TAB_FILMS && app->lut_count > 0u) {
        app->row_index = 1u;
        /* Left/right scroll arrows */
        if (x >= CONTENT_X && x < FILM_SHELF_X) {
            pm_step_lut(app, -1);
            return;
        }
        if (x >= FILM_SHELF_X + FILM_SHELF_W &&
            x <= CONTENT_X + CONTENT_W) {
            pm_step_lut(app, 1);
            return;
        }
        const uint16_t start = pm_film_scroll_start(app);
        const int32_t vis = pm_film_visible(app);
        for (int32_t i = 0; i < vis; ++i) {
            const int32_t cx = FILM_SHELF_X + i * (FILM_CARD_W + FILM_CARD_GAP);
            const int32_t cy = FILM_SHELF_Y;
            if (x >= cx && x < cx + FILM_CARD_W && y >= cy && y < cy + FILM_CARD_H) {
                const uint16_t idx = pm_film_at(start, i);
                (void)pm_select_option(app, idx);
                return;
            }
        }
    } else if (app->tab_index == PRISMANTA_TAB_LUTS) {
        app->row_index = 1u;
        if (x >= LUT_LIST_X && x <= LUT_LIST_X + LUT_LIST_W) {
            const uint16_t start = pm_lut_scroll_start(app);
            const int32_t row = (y - CONTENT_Y) / (LUT_ROW_H + LUT_ROW_GAP);
            if (row >= 0 && row < LUT_VIS_ROWS) {
                const uint16_t idx = (uint16_t)((int32_t)start + row);
                if (idx <= pm_quick(app)) {
                    if (idx > 0u && x >= LUT_LIST_X + LUT_LIST_W - 60 && x <= LUT_LIST_X + LUT_LIST_W - 34) {
                        pm_toggle_fav(app, pm_lut_pos(app,idx));
                    } else {
                        (void)pm_select_option(app, pm_lut_pos(app,idx));
                    }
                }
            }
        } else if (x >= LUT_INSP_X && x <= LUT_INSP_X + LUT_INSP_W) {
            const uint16_t show_idx = app->lut_cursor <= pm_quick(app) ? pm_lut_pos(app,app->lut_cursor) : app->lut_index;
            if (show_idx > 0u && x >= LUT_INSP_X + LUT_INSP_W - 38 && y <= CONTENT_Y + 46) {
                pm_toggle_fav(app, show_idx);
            } else if (y >= CONTENT_Y + 86 && y <= CONTENT_Y + 118) {
                if (!pm_focus_quick(app)) return;
                app->touch_target = TOUCH_LUTS_STRENGTH;
                pm_apply_touch_slider(app, TOUCH_LUTS_STRENGTH, x);
            }
        }
    } else if (app->tab_index == PRISMANTA_TAB_TUNE) {
        if (!app->lut_index || y < TUNE_Y || x < CONTENT_X || x >= DECK_X + DECK_W) return;
        if (x >= TUNE_SCROLL_X) {
            const int32_t grab = y - pm_tune_thumb_y(app);
            const int32_t h = pm_tune_thumb_h(app);
            app->touch_target = (uint8_t)((int32_t)TOUCH_TUNE_SCROLL +
                                          (grab >= 0 && grab < h ? grab : h / 2));
            pm_scroll_tune(app, y);
            return;
        }
        if ((y - TUNE_Y) % TUNE_STEP >= TUNE_ROW_H) return;
        const int32_t r = app->tune_first + (y - TUNE_Y) / TUNE_STEP;
        app->row_index = (uint8_t)(r + 1);
        if (r < 4 && x >= TUNE_SLIDER_X - 8 && x <= TUNE_SLIDER_X + TUNE_SLIDER_W + 8) {
            app->touch_target = (uint8_t)(TOUCH_TUNE_STRENGTH + (uint8_t)r);
            pm_apply_touch_slider(app, app->touch_target, x);
        } else if (r == 4 && !app->grain_unavailable && x >= TUNE_SLIDER_X) {
            const int32_t dx = x - TUNE_SLIDER_X;
            if (dx < TUNE_GRAIN_STEP * 4 && dx % TUNE_GRAIN_STEP < TUNE_GRAIN_STEP - 6)
                app->grain_level = (uint8_t)(dx / TUNE_GRAIN_STEP);
        }
    } else if (app->tab_index == PRISMANTA_TAB_PREFS) {
        const int32_t dx = x - PREFS_PICKER_X;
        const int32_t dy = y - CONTENT_Y;
        if (dx < 0 || dy < 0 || dx >= PREFS_PICKER_W) return;
        const int32_t r = dy / (PREFS_ROW_H + PREFS_ROW_GAP);
        if (r >= PREFS_ROWS || dy % (PREFS_ROW_H + PREFS_ROW_GAP) >= PREFS_ROW_H ||
            (r != 0 && dx % PREFS_STEP >= PREFS_OPTION_W)) return;
        const int32_t col = dx / PREFS_STEP;
        app->row_index = (uint8_t)(r + 1);
        if (r == 0) pm_step_trigger(app, dx < PREFS_PICKER_W / 2 ? -1 : 1);
        else if (r == 1) app->trigger_mode = prismanta_trigger_pairs[prismanta_trigger_index(app->trigger_mode)][col];
        else if (r == 2) app->auto_apply = (uint8_t)col;
        else app->half_shutter_exit = (uint8_t)col;
    }
}

/* =========================================================================
 * Live-View Real-Time Rendering Pipeline (LUT + WB + Contrast + Grain)
 * ========================================================================= */

void prismanta_app_on_touch(prismanta_app_t *app,int32_t x,int32_t y,prismanta_touch_phase_t phase) {
    pm_touch_impl(app,x,y,phase);
    pm_follow_tune_row(app);
    if (pm_lib(app) && !pm_lib(app)->mode && phase==PRISMANTA_TOUCH_UP)
        (void)prismanta_library_save(app);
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
    app->elapsed_ms += dt_ms;

    const uint32_t w = (uint32_t)fb->width;
    const uint32_t h = (uint32_t)fb->height;
    /* The host renderer is serialized, as is the canister painter. */
    static uint8_t preview_table[PRISMANTA_NLUT_TBL_BYTES];
    const uint8_t *lut_tbl = prismanta_output_table(app, preview_table, sizeof(preview_table));
    static const int32_t GRAIN_AMP[4] = {0, 8, 15, 24};
    const int32_t grain_amp = GRAIN_AMP[app->grain_level < 4u ? app->grain_level : 0u];

    const uint8_t *src_rgba = bg_rgba;
    if (src_rgba == NULL) {
        pm_layer_t chart = {fb->width, fb->height, fb->rgba, 0, fb->height};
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

                if (grain_amp != 0) {
                    const int32_t luma = pm_clamp_i32((r * 77 + g * 150 + b * 29) >> 8, 0, 255);
                    int32_t diff = luma - 128;
                    if (diff < 0) {
                        diff = -diff;
                    }
                    const int32_t mid_w = 256 - diff; /* Stronger in midtones, gentle in blacks/whites */
                    const int32_t n = (pm_grain_noise(x, y) * grain_amp * mid_w) >> 13;
                    r += n;
                    g += n;
                    b += n;
                }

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
    pm_layer_t surface = {PRISMANTA_SIM_WIDTH, PRISMANTA_SIM_HEIGHT, rgba, first, (int32_t)first + count};
    pm_layer_t *fb = &surface;
    pm_draw_frame_guides(app, fb);

    if (app->menu_open) {
        if (first < TOPBAR_H) pm_draw_top_bar(app, fb);
        if (!app->peek_mode && fb->end > 380 && first < DECK_Y + DECK_H) {
            pm_draw_menu_deck(app, fb);
        }
    } else {
        pm_draw_live_view_hud(app, fb);
    }
    return true;
}

void prismanta_app_render(prismanta_app_t *app, uint32_t dt_ms, prismanta_fb_t *fb) {
    prismanta_app_render_with_bg(app, dt_ms, NULL, fb);
}
