#include "prismanta_core.h"
#include "prismanta_library.h"
#include "prismanta_zh_font.h"
#include "canister.h"

_Static_assert(sizeof(prismanta_app_t) <= 64u, "prismanta_app_t must stay <= 64 bytes");

/* =========================================================================
 * Static layout constants for 960x640 G100D OSD (Leica / Lumix S9 darkroom)
 * ========================================================================= */

#define TOPBAR_H       38
#define TOPBAR_BACK_X  834
#define TOPBAR_BACK_W  106
#define TOPBAR_PEEK_W  78
#define TOPBAR_PEEK_X  (TOPBAR_BACK_X - TOPBAR_PEEK_W - 8)

#define DECK_X         20
#define DECK_Y         422
#define DECK_W         920
#define DECK_H         202
#define DECK_R         12

#define TAB_BAR_X      36
#define TAB_BAR_Y      (DECK_Y + 8)
#define TAB_BAR_W      888
#define TAB_BAR_H      32

#define CONTENT_X      36
#define CONTENT_Y      (DECK_Y + 50)
#define CONTENT_W      888
#define CONTENT_H      144

/* FILMS horizontal 35mm canister shelf */
#define FILM_VIS_COUNT 6
#define FILM_STOCK_COUNT (FILM_VIS_COUNT - 1)
#define FILM_CARD_W    136
#define FILM_CARD_H    138
#define FILM_CARD_GAP  10
#define FILM_SHELF_X   (CONTENT_X + 11)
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
#define TUNE_ROW_H     26
#define TUNE_ROW_GAP   3
#define TUNE_SLIDER_X  226
#define TUNE_SLIDER_W  592

/* GUIDES & PREFS */
#define GUIDE_ROW_H    40
#define GUIDE_ROW_GAP  10
#define PREFS_ROW_H    31
#define PREFS_ROW_GAP  6

/* Touch drag targets */
#define TOUCH_NONE          0u
#define TOUCH_LUTS_STRENGTH 1u
#define TOUCH_TUNE_STRENGTH 2u
#define TOUCH_TUNE_WARM     3u
#define TOUCH_TUNE_TINT     4u
#define TOUCH_TUNE_CONTRAST 5u

/* Neutral darkroom palette */
#define COL_TEXT_R     245u
#define COL_TEXT_G     245u
#define COL_TEXT_B     247u

#define COL_MUTED_R    152u
#define COL_MUTED_G    156u
#define COL_MUTED_B    168u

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
 * Crisp Proportional 8x12 Bitmap Font (bit 0 = leftmost column, row 9 = base)
 * Uppercase rows 1..9, lowercase x-height rows 4..9, descenders rows 10..11.
 * Stored strictly in .rodata (~1.2 KiB total).
 * ========================================================================= */

typedef struct {
    uint8_t w;
    uint8_t r[12];
} pm_glyph12_t;

static const pm_glyph12_t PM_FONT_12[95] = {
    /* 0x20 ' ' */ {3, {0,0,0,0,0,0,0,0,0,0,0,0}},
    /* 0x21 '!' */ {2, {0,0x01,0x01,0x01,0x01,0x01,0x01,0,0x01,0x01,0,0}},
    /* 0x22 '"' */ {3, {0,0x05,0x05,0x05,0,0,0,0,0,0,0,0}},
    /* 0x23 '#' */ {6, {0,0,0x12,0x12,0x3F,0x12,0x12,0x3F,0x12,0x12,0,0}},
    /* 0x24 '$' */ {5, {0x04,0x0E,0x15,0x05,0x06,0x0C,0x14,0x15,0x0E,0x04,0,0}},
    /* 0x25 '%' */ {6, {0,0x22,0x15,0x12,0x08,0x04,0x12,0x2A,0x11,0,0,0}},
    /* 0x26 '&' */ {6, {0,0x0C,0x12,0x12,0x0C,0x2A,0x11,0x11,0x2E,0,0,0}},
    /* 0x27 '\''*/ {2, {0,0x01,0x01,0x01,0,0,0,0,0,0,0,0}},
    /* 0x28 '(' */ {3, {0,0x04,0x02,0x02,0x01,0x01,0x01,0x02,0x02,0x04,0,0}},
    /* 0x29 ')' */ {3, {0,0x01,0x02,0x02,0x04,0x04,0x04,0x02,0x02,0x01,0,0}},
    /* 0x2A '*' */ {5, {0,0,0x04,0x15,0x0E,0x15,0x04,0,0,0,0,0}},
    /* 0x2B '+' */ {5, {0,0,0,0x04,0x04,0x1F,0x04,0x04,0,0,0,0}},
    /* 0x2C ',' */ {2, {0,0,0,0,0,0,0,0,0x02,0x02,0x01,0}},
    /* 0x2D '-' */ {4, {0,0,0,0,0,0x0F,0,0,0,0,0,0}},
    /* 0x2E '.' */ {2, {0,0,0,0,0,0,0,0,0x01,0x01,0,0}},
    /* 0x2F '/' */ {4, {0,0x08,0x08,0x04,0x04,0x02,0x02,0x01,0x01,0,0,0}},
    /* 0x30 '0' */ {6, {0,0x0E,0x11,0x11,0x19,0x15,0x13,0x11,0x11,0x0E,0,0}},
    /* 0x31 '1' */ {5, {0,0x04,0x06,0x05,0x04,0x04,0x04,0x04,0x04,0x1F,0,0}},
    /* 0x32 '2' */ {6, {0,0x0E,0x11,0x10,0x10,0x08,0x04,0x02,0x01,0x1F,0,0}},
    /* 0x33 '3' */ {6, {0,0x0E,0x11,0x10,0x10,0x0C,0x10,0x10,0x11,0x0E,0,0}},
    /* 0x34 '4' */ {6, {0,0x08,0x0C,0x0A,0x09,0x09,0x1F,0x08,0x08,0x08,0,0}},
    /* 0x35 '5' */ {6, {0,0x1F,0x01,0x01,0x0F,0x11,0x10,0x10,0x11,0x0E,0,0}},
    /* 0x36 '6' */ {6, {0,0x0E,0x11,0x01,0x0F,0x11,0x11,0x11,0x11,0x0E,0,0}},
    /* 0x37 '7' */ {6, {0,0x1F,0x10,0x10,0x08,0x08,0x04,0x04,0x02,0x02,0,0}},
    /* 0x38 '8' */ {6, {0,0x0E,0x11,0x11,0x11,0x0E,0x11,0x11,0x11,0x0E,0,0}},
    /* 0x39 '9' */ {6, {0,0x0E,0x11,0x11,0x11,0x1E,0x10,0x10,0x11,0x0E,0,0}},
    /* 0x3A ':' */ {2, {0,0,0,0x01,0x01,0,0,0,0x01,0x01,0,0}},
    /* 0x3B ';' */ {2, {0,0,0,0x02,0x02,0,0,0,0x02,0x02,0x01,0}},
    /* 0x3C '<' */ {5, {0,0,0x08,0x04,0x02,0x01,0x02,0x04,0x08,0,0,0}},
    /* 0x3D '=' */ {5, {0,0,0,0,0x1F,0,0x1F,0,0,0,0,0}},
    /* 0x3E '>' */ {5, {0,0,0x01,0x02,0x04,0x08,0x04,0x02,0x01,0,0,0}},
    /* 0x3F '?' */ {5, {0,0x0E,0x11,0x10,0x08,0x04,0x04,0,0x04,0x04,0,0}},
    /* 0x40 '@' */ {7, {0,0x1E,0x21,0x2D,0x35,0x35,0x1D,0x01,0x21,0x1E,0,0}},
    /* 0x41 'A' */ {6, {0,0x04,0x0A,0x0A,0x11,0x11,0x1F,0x11,0x11,0x11,0,0}},
    /* 0x42 'B' */ {6, {0,0x0F,0x11,0x11,0x11,0x0F,0x11,0x11,0x11,0x0F,0,0}},
    /* 0x43 'C' */ {6, {0,0x1E,0x21,0x01,0x01,0x01,0x01,0x01,0x21,0x1E,0,0}},
    /* 0x44 'D' */ {6, {0,0x0F,0x11,0x21,0x21,0x21,0x21,0x21,0x11,0x0F,0,0}},
    /* 0x45 'E' */ {5, {0,0x1F,0x01,0x01,0x01,0x0F,0x01,0x01,0x01,0x1F,0,0}},
    /* 0x46 'F' */ {5, {0,0x1F,0x01,0x01,0x01,0x0F,0x01,0x01,0x01,0x01,0,0}},
    /* 0x47 'G' */ {6, {0,0x1E,0x21,0x01,0x01,0x39,0x21,0x21,0x21,0x1E,0,0}},
    /* 0x48 'H' */ {6, {0,0x21,0x21,0x21,0x21,0x3F,0x21,0x21,0x21,0x21,0,0}},
    /* 0x49 'I' */ {3, {0,0x07,0x02,0x02,0x02,0x02,0x02,0x02,0x02,0x07,0,0}},
    /* 0x4A 'J' */ {5, {0,0x10,0x10,0x10,0x10,0x10,0x10,0x11,0x11,0x0E,0,0}},
    /* 0x4B 'K' */ {6, {0,0x11,0x09,0x05,0x03,0x03,0x05,0x09,0x11,0x21,0,0}},
    /* 0x4C 'L' */ {5, {0,0x01,0x01,0x01,0x01,0x01,0x01,0x01,0x01,0x1F,0,0}},
    /* 0x4D 'M' */ {7, {0,0x41,0x63,0x55,0x49,0x49,0x41,0x41,0x41,0x41,0,0}},
    /* 0x4E 'N' */ {6, {0,0x21,0x23,0x25,0x25,0x29,0x29,0x31,0x21,0x21,0,0}},
    /* 0x4F 'O' */ {6, {0,0x1E,0x21,0x21,0x21,0x21,0x21,0x21,0x21,0x1E,0,0}},
    /* 0x50 'P' */ {6, {0,0x0F,0x11,0x21,0x21,0x11,0x0F,0x01,0x01,0x01,0,0}},
    /* 0x51 'Q' */ {6, {0,0x1E,0x21,0x21,0x21,0x21,0x21,0x29,0x11,0x2E,0,0}},
    /* 0x52 'R' */ {6, {0,0x0F,0x11,0x21,0x21,0x11,0x0F,0x09,0x11,0x21,0,0}},
    /* 0x53 'S' */ {6, {0,0x1E,0x21,0x01,0x02,0x0C,0x10,0x20,0x21,0x1E,0,0}},
    /* 0x54 'T' */ {5, {0,0x1F,0x04,0x04,0x04,0x04,0x04,0x04,0x04,0x04,0,0}},
    /* 0x55 'U' */ {6, {0,0x21,0x21,0x21,0x21,0x21,0x21,0x21,0x21,0x1E,0,0}},
    /* 0x56 'V' */ {6, {0,0x21,0x21,0x11,0x11,0x12,0x0A,0x0A,0x04,0x04,0,0}},
    /* 0x57 'W' */ {7, {0,0x41,0x41,0x41,0x49,0x49,0x55,0x55,0x22,0x22,0,0}},
    /* 0x58 'X' */ {6, {0,0x21,0x21,0x12,0x0C,0x0C,0x12,0x21,0x21,0x21,0,0}},
    /* 0x59 'Y' */ {6, {0,0x21,0x21,0x12,0x12,0x0C,0x04,0x04,0x04,0x04,0,0}},
    /* 0x5A 'Z' */ {6, {0,0x3F,0x20,0x10,0x08,0x08,0x04,0x02,0x01,0x3F,0,0}},
    /* 0x5B '[' */ {3, {0,0x07,0x01,0x01,0x01,0x01,0x01,0x01,0x01,0x07,0,0}},
    /* 0x5C '\\'*/ {4, {0,0x01,0x01,0x02,0x02,0x04,0x04,0x08,0x08,0,0,0}},
    /* 0x5D ']' */ {3, {0,0x07,0x04,0x04,0x04,0x04,0x04,0x04,0x04,0x07,0,0}},
    /* 0x5E '^' */ {5, {0,0x04,0x0A,0x11,0,0,0,0,0,0,0,0}},
    /* 0x5F '_' */ {5, {0,0,0,0,0,0,0,0,0,0,0x1F,0}},
    /* 0x60 '`' */ {3, {0,0x01,0x02,0,0,0,0,0,0,0,0,0}},
    /* 0x61 'a' */ {5, {0,0,0,0,0x0E,0x10,0x1E,0x11,0x11,0x1E,0,0}},
    /* 0x62 'b' */ {5, {0,0x01,0x01,0x01,0x0F,0x11,0x11,0x11,0x11,0x0F,0,0}},
    /* 0x63 'c' */ {5, {0,0,0,0,0x0E,0x11,0x01,0x01,0x11,0x0E,0,0}},
    /* 0x64 'd' */ {5, {0,0x10,0x10,0x10,0x1E,0x11,0x11,0x11,0x11,0x1E,0,0}},
    /* 0x65 'e' */ {5, {0,0,0,0,0x0E,0x11,0x1F,0x01,0x11,0x0E,0,0}},
    /* 0x66 'f' */ {4, {0,0x0C,0x02,0x02,0x0F,0x02,0x02,0x02,0x02,0x02,0,0}},
    /* 0x67 'g' */ {5, {0,0,0,0,0x1E,0x11,0x11,0x11,0x11,0x1E,0x10,0x0E}},
    /* 0x68 'h' */ {5, {0,0x01,0x01,0x01,0x0F,0x11,0x11,0x11,0x11,0x11,0,0}},
    /* 0x69 'i' */ {2, {0,0x01,0,0,0x01,0x01,0x01,0x01,0x01,0x01,0,0}},
    /* 0x6A 'j' */ {3, {0,0x04,0,0,0x04,0x04,0x04,0x04,0x04,0x04,0x04,0x03}},
    /* 0x6B 'k' */ {5, {0,0x01,0x01,0x01,0x11,0x09,0x05,0x03,0x05,0x11,0,0}},
    /* 0x6C 'l' */ {2, {0,0x01,0x01,0x01,0x01,0x01,0x01,0x01,0x01,0x02,0,0}},
    /* 0x6D 'm' */ {7, {0,0,0,0,0x37,0x49,0x49,0x49,0x49,0x49,0,0}},
    /* 0x6E 'n' */ {5, {0,0,0,0,0x0F,0x11,0x11,0x11,0x11,0x11,0,0}},
    /* 0x6F 'o' */ {5, {0,0,0,0,0x0E,0x11,0x11,0x11,0x11,0x0E,0,0}},
    /* 0x70 'p' */ {5, {0,0,0,0,0x0F,0x11,0x11,0x11,0x11,0x0F,0x01,0x01}},
    /* 0x71 'q' */ {5, {0,0,0,0,0x1E,0x11,0x11,0x11,0x11,0x1E,0x10,0x10}},
    /* 0x72 'r' */ {4, {0,0,0,0,0x0D,0x03,0x01,0x01,0x01,0x01,0,0}},
    /* 0x73 's' */ {5, {0,0,0,0,0x1E,0x01,0x0E,0x10,0x10,0x0F,0,0}},
    /* 0x74 't' */ {4, {0,0,0x02,0x02,0x0F,0x02,0x02,0x02,0x02,0x0C,0,0}},
    /* 0x75 'u' */ {5, {0,0,0,0,0x11,0x11,0x11,0x11,0x11,0x1E,0,0}},
    /* 0x76 'v' */ {5, {0,0,0,0,0x11,0x11,0x11,0x0A,0x0A,0x04,0,0}},
    /* 0x77 'w' */ {7, {0,0,0,0,0x41,0x41,0x49,0x49,0x55,0x22,0,0}},
    /* 0x78 'x' */ {5, {0,0,0,0,0x11,0x0A,0x04,0x04,0x0A,0x11,0,0}},
    /* 0x79 'y' */ {5, {0,0,0,0,0x11,0x11,0x11,0x11,0x1E,0x10,0x10,0x0E}},
    /* 0x7A 'z' */ {5, {0,0,0,0,0x1F,0x08,0x04,0x02,0x01,0x1F,0,0}},
    /* 0x7B '{' */ {4, {0,0x0C,0x02,0x02,0x02,0x01,0x02,0x02,0x02,0x0C,0,0}},
    /* 0x7C '|' */ {2, {0,0x01,0x01,0x01,0x01,0x01,0x01,0x01,0x01,0x01,0x01,0}},
    /* 0x7D '}' */ {4, {0,0x03,0x04,0x04,0x04,0x08,0x04,0x04,0x04,0x03,0,0}},
    /* 0x7E '~' */ {5, {0,0,0,0,0,0x0A,0x15,0,0,0,0,0}},
};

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
 * UTF-8 decoding & CJK 14x14 binary search lookup (zero heap, zero .bss)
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

static const pm_zh_glyph_t *pm_zh_lookup(uint16_t cp) {
    int32_t lo = 0;
    int32_t hi = (int32_t)PM_ZH_GLYPH_COUNT - 1;
    while (lo <= hi) {
        const int32_t mid = lo + (hi - lo) / 2;
        const uint16_t mcp = PM_ZH_FONT[mid].codepoint;
        if (mcp == cp) {
            return &PM_ZH_FONT[mid];
        }
        if (mcp < cp) {
            lo = mid + 1;
        } else {
            hi = mid - 1;
        }
    }
    return NULL;
}

static int32_t pm_text_w_ex(const char *text, int32_t bold, int32_t tracking) {
    if (text == NULL || text[0] == '\0') {
        return 0;
    }
    int32_t total = 0;
    const char *p = text;
    uint32_t cp;
    while ((cp = pm_utf8_next(&p)) != 0u) {
        if (cp >= 0x20u && cp <= 0x7Eu) {
            total += (int32_t)PM_FONT_12[cp - 0x20u].w + 1 + tracking + (bold ? 1 : 0);
        } else if (cp <= 0xFFFFu && pm_zh_lookup((uint16_t)cp) != NULL) {
            total += (int32_t)PM_ZH_GLYPH_W + tracking;
        } else {
            total += (int32_t)PM_FONT_12[(uint8_t)'?' - 0x20u].w + 1 + tracking + (bold ? 1 : 0);
        }
    }
    const int32_t trail = 1 + tracking;
    return (total > trail) ? (total - trail) : total;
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
    /* A narrow OSD band only needs glyphs that intersect it. */
    if (text == NULL || a == 0u || y - 2 >= fb->end || y + 12 <= fb->first) {
        return;
    }
    int32_t cx = x;
    const char *p = text;
    uint32_t cp;
    while ((cp = pm_utf8_next(&p)) != 0u) {
        if (cp > 0x7Eu && cp <= 0xFFFFu) {
            const pm_zh_glyph_t *zh = pm_zh_lookup((uint16_t)cp);
            if (zh != NULL) {
                /* Align 14x14 CJK cell center with 8x12 Latin cap-height midline. */
                const int32_t zy = y - 2;
                for (int32_t row = pm_clamp_i32(fb->first - zy, 0, (int32_t)PM_ZH_GLYPH_H);
                     row < (int32_t)PM_ZH_GLYPH_H && zy + row < fb->end; ++row) {
                    const uint16_t mask = zh->rows[row];
                    if (mask == 0u) {
                        continue;
                    }
                    for (int32_t col = 0; col < (int32_t)PM_ZH_GLYPH_W; ++col) {
                        if ((mask & (uint16_t)(1u << (uint32_t)((int32_t)PM_ZH_GLYPH_W - 1 - col))) != 0u) {
                            pm_blend_px(fb, cx + col, zy + row, r, g, b, a);
                        }
                    }
                }
                cx += (int32_t)PM_ZH_GLYPH_W + tracking;
                continue;
            }
        }
        uint8_t ch = (cp >= 0x20u && cp <= 0x7Eu) ? (uint8_t)cp : (uint8_t)'?';
        const pm_glyph12_t *gl = &PM_FONT_12[ch - 0x20u];
        for (int32_t row = pm_clamp_i32(fb->first - y, 0, 12); row < 12 && y + row < fb->end; ++row) {
            const uint8_t bits = gl->r[row];
            if (bits == 0u) {
                continue;
            }
            for (int32_t col = 0; col < (int32_t)gl->w; ++col) {
                if ((bits & (uint8_t)(1u << (uint32_t)col)) != 0u) {
                    pm_blend_px(fb, cx + col, y + row, r, g, b, a);
                    if (bold) {
                        pm_blend_px(fb, cx + col + 1, y + row, r, g, b, a);
                    }
                }
            }
        }
        cx += (int32_t)gl->w + 1 + tracking + (bold ? 1 : 0);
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

static void pm_icon_tab(
    pm_layer_t *fb,
    uint8_t tab_id,
    int32_t x,
    int32_t y,
    uint8_t r,
    uint8_t g,
    uint8_t b,
    uint8_t a
) {
    if (tab_id == PRISMANTA_TAB_FILMS) {
        /* Mini film canister icon (11x11) */
        pm_fill_rect(fb, x + 3, y + 0, 3, 2, r, g, b, a);
        pm_fill_rect(fb, x + 1, y + 2, 7, 1, r, g, b, a);
        pm_stroke_rect(fb, x + 1, y + 3, 7, 7, 1, r, g, b, a);
        pm_fill_rect(fb, x + 1, y + 10, 7, 1, r, g, b, a);
        pm_fill_rect(fb, x + 8, y + 4, 3, 4, r, g, b, (uint8_t)((uint32_t)a * 2u / 3u));
    } else if (tab_id == PRISMANTA_TAB_LUTS) {
        /* Stacked layers icon (11x11) */
        pm_fill_rect(fb, x + 1, y + 1, 9, 2, r, g, b, a);
        pm_fill_rect(fb, x + 1, y + 5, 9, 2, r, g, b, (uint8_t)((uint32_t)a * 3u / 4u));
        pm_fill_rect(fb, x + 1, y + 9, 9, 2, r, g, b, (uint8_t)((uint32_t)a / 2u));
    } else if (tab_id == PRISMANTA_TAB_TUNE) {
        /* Horizontal sliders icon (11x11) */
        pm_fill_rect(fb, x + 0, y + 2, 11, 1, r, g, b, a);
        pm_fill_rect(fb, x + 3, y + 1, 2, 3, r, g, b, a);
        pm_fill_rect(fb, x + 0, y + 6, 11, 1, r, g, b, a);
        pm_fill_rect(fb, x + 7, y + 5, 2, 3, r, g, b, a);
        pm_fill_rect(fb, x + 0, y + 10, 11, 1, r, g, b, a);
        pm_fill_rect(fb, x + 2, y + 9, 2, 3, r, g, b, a);
    } else if (tab_id == PRISMANTA_TAB_GUIDES) {
        /* Corner frame brackets icon (11x11) */
        pm_fill_rect(fb, x + 0, y + 1, 4, 1, r, g, b, a);
        pm_fill_rect(fb, x + 0, y + 1, 1, 4, r, g, b, a);
        pm_fill_rect(fb, x + 7, y + 1, 4, 1, r, g, b, a);
        pm_fill_rect(fb, x + 10, y + 1, 1, 4, r, g, b, a);
        pm_fill_rect(fb, x + 0, y + 10, 4, 1, r, g, b, a);
        pm_fill_rect(fb, x + 0, y + 7, 1, 4, r, g, b, a);
        pm_fill_rect(fb, x + 7, y + 10, 4, 1, r, g, b, a);
        pm_fill_rect(fb, x + 10, y + 7, 1, 4, r, g, b, a);
    } else {
        /* Precision dial / gear icon (11x11) */
        pm_stroke_rounded_rect(fb, x + 1, y + 1, 9, 9, 4, r, g, b, a);
        pm_fill_rect(fb, x + 5, y + 3, 1, 3, r, g, b, a);
        pm_fill_rect(fb, x + 4, y + 4, 3, 3, r, g, b, a);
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
    if (pm_lib(app)) return idx && idx<=app->lut_count && (lib_row(pm_lib(app),idx)[9]&1u);
    if (app == NULL || idx == 0u || idx > 32u) {
        return 0;
    }
    return ((app->fav_mask & (1u << (uint32_t)(idx - 1u))) != 0u) ? 1 : 0;
}

static void pm_toggle_fav(prismanta_app_t *app, uint16_t idx) {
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

static void pm_apply_lut_index(prismanta_app_t *app, uint16_t next_idx) {
    if (next_idx > app->lut_count) {
        next_idx = 0u;
    }
    if (pm_lib(app)) {
        lib_store_tuning(app);
        if (lib_select(app,next_idx)) pm_notify_hal_lut(app);
        return;
    }
    app->lut_index = next_idx;
    app->film_cursor = next_idx;
    if (next_idx != 0u) {
        app->last_lut_index = next_idx;
        app->lut_cursor = next_idx;
    }
    pm_notify_hal_lut(app);
}

/* Keep the selection and its tuning while the effect is off. */
static void pm_toggle_selection(prismanta_app_t *app, uint16_t idx) {
    if (idx == 0u || idx > app->lut_count) {
        return;
    }
    if (idx == app->lut_index && app->lut_strength != 0u) {
        pm_apply_lut_index(app, 0u);
    } else {
        if (app->lut_strength == 0u) {
            app->lut_strength = 100u;
        }
        pm_apply_lut_index(app, idx);
    }
}

static void pm_truncate_to_width(char *text, int32_t max_w, int32_t bold) {
    if (text == NULL || pm_text_w(text, bold) <= max_w) {
        return;
    }
    size_t len = pm_strlen(text);
    while (len > 3u && pm_text_w(text, bold) > max_w - 8) {
        do {
            --len;
        } while (len > 0u && (((uint8_t)text[len]) & 0xC0u) == 0x80u);
        text[len] = '\0';
    }
    if (len >= 2u) {
        text[len] = '.';
        text[len + 1u] = '.';
        text[len + 2u] = '\0';
    }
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

static const char *pm_trigger_label(uint8_t lang_id, uint8_t mode) {
    switch (mode) {
        case PRISMANTA_TRIGGER_FN1_HOLD:  return pm_tr(lang_id, "Fn1 长按", "Fn1 Hold");
        case PRISMANTA_TRIGGER_MENU_HOLD: return pm_tr(lang_id, "MENU 长按", "MENU Hold");
        case PRISMANTA_TRIGGER_DISP_HOLD: return pm_tr(lang_id, "DISP 长按", "DISP Hold");
        default:                          return pm_tr(lang_id, "Fn4 单击", "Fn4 Click");
    }
}

static const char *pm_accent_label(uint8_t lang_id, uint8_t mode) {
    switch (mode) {
        case PRISMANTA_ACCENT_RED:  return pm_tr(lang_id, "徕卡红", "Leica Red");
        case PRISMANTA_ACCENT_TEAL: return pm_tr(lang_id, "青绿", "Teal");
        case PRISMANTA_ACCENT_MONO: return pm_tr(lang_id, "单色", "Mono");
        default:                    return pm_tr(lang_id, "琥珀", "Amber");
    }
}

/* =========================================================================
 * Frame Guides & Viewfinder HUD
 * ========================================================================= */

static void pm_draw_frame_guides(const prismanta_app_t *app, pm_layer_t *fb) {
    if (app->guide_mode == PRISMANTA_GUIDE_OFF) {
        return;
    }
    const pm_theme_t th = pm_get_theme(app->accent_mode);
    const int32_t w = (int32_t)fb->width;
    const int32_t h = (int32_t)fb->height;
    int32_t gx = 0;
    int32_t gy = 0;
    int32_t gw = w;
    int32_t gh = h;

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

    static const uint8_t DIM_ALPHA[4] = {0u, 89u, 153u, 217u}; /* 0%, 35%, 60%, 85% */
    const uint8_t dim_a = DIM_ALPHA[app->guide_dim < 4u ? app->guide_dim : 2u];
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

    if (app->guide_safe != 0u) {
        const int32_t inset_pct = (app->guide_safe == 1u) ? 5 : 10; /* 90% or 80% safe */
        const int32_t sx = gx + (gw * inset_pct) / 100;
        const int32_t sy = gy + (gh * inset_pct) / 100;
        const int32_t sw = gw - (gw * inset_pct * 2) / 100;
        const int32_t sh = gh - (gh * inset_pct * 2) / 100;
        pm_stroke_rect_dashed(fb, sx, sy, sw, sh, 6, 5, 255u, 255u, 255u, 118u);
    }
}

static void pm_draw_top_bar(const prismanta_app_t *app, pm_layer_t *fb) {
    const pm_theme_t th = pm_get_theme(app->accent_mode);
    const uint8_t lang = app->lang_id;

    pm_fill_rect(fb, 0, 0, (int32_t)fb->width, TOPBAR_H, 10u, 11u, 14u, app->peek_mode ? 168u : 204u);
    pm_fill_rect(fb, 0, TOPBAR_H - 1, (int32_t)fb->width, 1, 255u, 255u, 255u, app->peek_mode ? 16u : 20u);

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
        fb, 20, 15, 8, 8, 4,
        lut_on ? COL_GREEN_R : COL_DIM_R,
        lut_on ? COL_GREEN_G : COL_DIM_G,
        lut_on ? COL_GREEN_B : COL_DIM_B,
        255u
    );
    pm_draw_text(fb, 34, 14, lut_name, 1, COL_TEXT_R, COL_TEXT_G, COL_TEXT_B, 255u);
    if (app->lut_index != 0u) {
        const int32_t after_x = 34 + pm_text_w(lut_name, 1) + 8;
        pm_fill_rect(fb, after_x, 18, 2, 2, COL_DIM_R, COL_DIM_G, COL_DIM_B, 255u);
        pm_draw_text(fb, after_x + 9, 14, pct, 0, th.r, th.g, th.b, 255u);
        if (pm_is_fav(app, app->lut_index)) {
            pm_icon_star(fb, after_x + pm_text_w(pct, 0) + 21, 18, 1, th.r, th.g, th.b, 255u);
        }
    }

    /* DISP Peek badge (clickable to toggle full-bleed preview) */
    const char *peek_lbl = app->peek_mode
        ? pm_tr(lang, "菜单", "Menu")
        : pm_tr(lang, "取景", "View");
    pm_fill_rounded_rect(
        fb, TOPBAR_PEEK_X, 7, TOPBAR_PEEK_W, 24, 6,
        app->peek_mode ? th.r : 28u,
        app->peek_mode ? th.g : 31u,
        app->peek_mode ? th.b : 38u,
        app->peek_mode ? 240u : 218u
    );
    pm_draw_text_center(
        fb, TOPBAR_PEEK_X, 7, TOPBAR_PEEK_W, 24, peek_lbl,
        app->peek_mode ? 1 : 0,
        app->peek_mode ? th.fg_r : COL_TEXT_R,
        app->peek_mode ? th.fg_g : COL_TEXT_G,
        app->peek_mode ? th.fg_b : COL_TEXT_B,
        app->peek_mode ? 255u : 220u
    );

    /* Subtle Frame Guide ratio badge to the left of DISP */
    const int guide_on = (app->guide_mode != PRISMANTA_GUIDE_OFF);
    const char *glabel = guide_on ? pm_guide_label(lang, app->guide_mode) : "3:2";
    const int32_t gw = pm_text_w(glabel, 0) + 18;
    const int32_t gx = TOPBAR_PEEK_X - gw - 8;
    pm_fill_rounded_rect(fb, gx, 7, gw, 24, 6, 22u, 24u, 30u, 190u);
    if (guide_on) {
        pm_stroke_rounded_rect(fb, gx, 7, gw, 24, 6, th.r, th.g, th.b, 130u);
    }
    pm_draw_text_center(
        fb, gx, 7, gw, 24, glabel, 0,
        guide_on ? th.r : COL_MUTED_R,
        guide_on ? th.g : COL_MUTED_G,
        guide_on ? th.b : COL_MUTED_B,
        255u
    );

    /* Fn4 / BACK toggle chip */
    pm_fill_rounded_rect(fb, TOPBAR_BACK_X, 7, TOPBAR_BACK_W, 24, 6, 28u, 31u, 38u, 218u);
    pm_draw_text_center(
        fb, TOPBAR_BACK_X, 7, TOPBAR_BACK_W, 24,
        pm_tr(lang, "返回", "Back"), 0,
        COL_TEXT_R, COL_TEXT_G, COL_TEXT_B, 238u
    );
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

/* Column zero is always the empty (original image) choice. Only the stock
 * columns scroll. Use the same mapping for rendering and touch input. */
static uint16_t pm_film_scroll_start(const prismanta_app_t *app) {
    if (pm_films(app) <= FILM_STOCK_COUNT) {
        return 1u;
    }
    const int32_t cursor = app->film_cursor != 0u ? app->film_cursor : (app->last_lut_index<=pm_films(app)?app->last_lut_index:1u);
    return (uint16_t)pm_clamp_i32(cursor - FILM_STOCK_COUNT / 2, 1,
                                 (int32_t)pm_films(app) - FILM_STOCK_COUNT + 1);
}

static int32_t pm_film_visible(const prismanta_app_t *app) {
    return 1 + (pm_films(app) < FILM_STOCK_COUNT ? (int32_t)pm_films(app) : FILM_STOCK_COUNT);
}

static uint16_t pm_film_at(uint16_t start, int32_t column) {
    return column == 0 ? 0u : (uint16_t)((int32_t)start + column - 1);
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

static void pm_draw_tab_films(const prismanta_app_t *app, const pm_theme_t *th, pm_layer_t *fb) {
    if (pm_films(app) == 0u) {
        pm_draw_text_center(fb, CONTENT_X, CONTENT_Y, CONTENT_W, CONTENT_H,
            pm_tr(app->lang_id, "未加载胶片", "No films loaded"), 0, COL_MUTED_R, COL_MUTED_G, COL_MUTED_B, 230u);
        return;
    }
    const uint16_t start = pm_film_scroll_start(app);
    const int32_t vis = pm_film_visible(app);

    /* Left/Right scroll edge chevrons */
    if (start > 1u) {
        pm_icon_chevron_l(fb, CONTENT_X + 1, CONTENT_Y + 67, th->r, th->g, th->b, 220u);
    } else {
        pm_icon_chevron_l(fb, CONTENT_X + 1, CONTENT_Y + 67, COL_DIM_R, COL_DIM_G, COL_DIM_B, 90u);
    }
    if ((uint32_t)start + (uint32_t)FILM_STOCK_COUNT - 1u < (uint32_t)pm_films(app)) {
        pm_icon_chevron_r(fb, CONTENT_X + CONTENT_W - 7, CONTENT_Y + 67, th->r, th->g, th->b, 220u);
    } else {
        pm_icon_chevron_r(fb, CONTENT_X + CONTENT_W - 7, CONTENT_Y + 67, COL_DIM_R, COL_DIM_G, COL_DIM_B, 90u);
    }

    for (int32_t i = 0; i < vis; ++i) {
        const uint16_t idx = pm_film_at(start, i);
        const int32_t cx = FILM_SHELF_X + i * (FILM_CARD_W + FILM_CARD_GAP);
        const int32_t cy = FILM_SHELF_Y;
        const int is_active = (app->lut_index == idx && (idx == 0u || app->lut_strength != 0u));
        const int is_focused = (app->row_index >= 1u && app->film_cursor == idx);
        const int is_fav = pm_is_fav(app, idx);

        /* Card surface — restrained tonal hierarchy (borders only on focused/active) */
        if (is_focused && is_active) {
            pm_fill_rounded_rect(fb, cx, cy, FILM_CARD_W, FILM_CARD_H, 9, 36u, 38u, 46u, 242u);
            pm_stroke_rounded_rect(fb, cx, cy, FILM_CARD_W, FILM_CARD_H, 9, th->r, th->g, th->b, 215u);
        } else if (is_focused) {
            pm_fill_rounded_rect(fb, cx, cy, FILM_CARD_W, FILM_CARD_H, 9, COL_SEL_R, COL_SEL_G, COL_SEL_B, 235u);
            pm_stroke_rounded_rect(fb, cx, cy, FILM_CARD_W, FILM_CARD_H, 9, 255u, 255u, 255u, 96u);
        } else if (is_active) {
            pm_fill_rounded_rect(fb, cx, cy, FILM_CARD_W, FILM_CARD_H, 9, 30u, 33u, 40u, 232u);
            pm_stroke_rounded_rect(fb, cx, cy, FILM_CARD_W, FILM_CARD_H, 9, th->r, th->g, th->b, 120u);
        } else {
            pm_fill_rounded_rect(fb, cx, cy, FILM_CARD_W, FILM_CARD_H, 9, COL_CARD_R, COL_CARD_G, COL_CARD_B, 186u);
        }

        if (pm_lib(app) && idx && !lib_u32(lib_row(pm_lib(app),idx))) {
            pm_stroke_rounded_rect(fb,cx+46,cy+31,44,58,5,126,130,142,180);
            pm_draw_text_center(fb,cx,cy+32,FILM_CARD_W,56,"+",1,200,202,210,255);
            char number[8];(void)pm_u32_to_str(idx,number,sizeof(number));
            pm_draw_text_center(fb,cx,cy+107,FILM_CARD_W,22,number,0,152,156,168,255);
            continue;
        }
        char name[24];
        if (idx == 0u) {
            pm_str_copy(name, sizeof(name), pm_tr(app->lang_id, "无胶片模拟", "No Film Simulation"));
            pm_icon_no_film(fb, cx + (FILM_CARD_W - 55) / 2, cy + 30,
                            is_active ? th->r : COL_MUTED_R,
                            is_active ? th->g : COL_MUTED_G,
                            is_active ? th->b : COL_MUTED_B);
        } else {
            pm_icon_star(
                fb, cx + FILM_CARD_W - 14, cy + 12, is_fav,
                is_fav ? th->r : COL_DIM_R,
                is_fav ? th->g : COL_DIM_G,
                is_fav ? th->b : COL_DIM_B,
                is_fav ? 255u : 130u
            );
            pm_lut_name_at(app, idx, name, sizeof(name));
            (void)pm_film_draw_rows(name, fb->rgba, fb->width, fb->height,
                               cx + (FILM_CARD_W - 65) / 2, cy + 24, 0, fb->first, fb->end);
        }

        /* Film title below canister */
        pm_truncate_to_width(name, FILM_CARD_W - 12, is_active ? 1 : 0);
        pm_draw_text_center(
            fb, cx + 4, cy + 107, FILM_CARD_W - 8, 22, name,
            is_active ? 1 : 0,
            (is_active || is_focused) ? COL_TEXT_R : COL_MUTED_R,
            (is_active || is_focused) ? COL_TEXT_G : COL_MUTED_G,
            (is_active || is_focused) ? COL_TEXT_B : COL_MUTED_B,
            255u
        );

        /* Bottom active accent bar */
        if (is_active) {
            pm_fill_rounded_rect(fb, cx + 44, cy + FILM_CARD_H - 5, FILM_CARD_W - 88, 2, 1, th->r, th->g, th->b, 240u);
        }
    }
}

/* =========================================================================
 * Tab 2: LUTS — Live LUT Browser + Inspector & Strength
 * ========================================================================= */

static uint16_t pm_lut_scroll_start(const prismanta_app_t *app) {
    if (pm_quick(app) <= LUT_VIS_ROWS) {
        return 1u;
    }
    const int32_t start = pm_clamp_i32((int32_t)app->lut_cursor - 2, 1,
                                        (int32_t)pm_quick(app) - LUT_VIS_ROWS + 1);
    return (uint16_t)start;
}

static void pm_draw_tab_luts(const prismanta_app_t *app, const pm_theme_t *th, pm_layer_t *fb) {
    const uint8_t lang = app->lang_id;
    const uint16_t total = pm_quick(app);
    if (total == 0u) {
        pm_draw_text_center(fb, CONTENT_X, CONTENT_Y, CONTENT_W, CONTENT_H,
            pm_lib(app)?pm_tr(lang,"+ 添加 LUT","+ Add LUT"):pm_tr(lang, "未加载 LUT", "No LUTs loaded"), 0, COL_MUTED_R, COL_MUTED_G, COL_MUTED_B, 230u);
        return;
    }
    const uint16_t start = pm_lut_scroll_start(app);

    /* Left list rows */
    for (int32_t i = 0; i < LUT_VIS_ROWS; ++i) {
        const uint16_t idx = (uint16_t)((int32_t)start + i);
        if (idx > total) {
            break;
        }
        const int32_t ry = CONTENT_Y + i * (LUT_ROW_H + LUT_ROW_GAP);
        const int selected = (app->row_index >= 1u && app->lut_cursor == idx);
        const int active = (app->lut_index == pm_lut_pos(app,idx) && app->lut_strength != 0u);

        if (selected) {
            pm_fill_rounded_rect(fb, LUT_LIST_X, ry, LUT_LIST_W - 10, LUT_ROW_H, 6, COL_SEL_R, COL_SEL_G, COL_SEL_B, 236u);
            pm_fill_rounded_rect(fb, LUT_LIST_X + 2, ry + 6, 3, LUT_ROW_H - 12, 1, th->r, th->g, th->b, 255u);
        } else {
            pm_fill_rounded_rect(fb, LUT_LIST_X, ry, LUT_LIST_W - 10, LUT_ROW_H, 6, COL_CARD_R, COL_CARD_G, COL_CARD_B, 176u);
        }

        /* Index badge */
        char num[8];
        if (idx < 10u) {
            num[0] = '0';
            num[1] = (char)('0' + idx);
            num[2] = '\0';
        } else {
            (void)pm_u32_to_str(idx, num, sizeof(num));
        }
        pm_draw_text(fb, LUT_LIST_X + 12, ry + 8, num, 0, COL_DIM_R, COL_DIM_G, COL_DIM_B, 255u);

        char name[32];
        pm_lut_name_at(app, pm_lut_pos(app,idx), name, sizeof(name));
        pm_draw_text(
            fb, LUT_LIST_X + 38, ry + 8, name, active ? 1 : 0,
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
    if (total > LUT_VIS_ROWS) {
        const int32_t sbx = LUT_LIST_X + LUT_LIST_W - 5;
        const int32_t sbh = CONTENT_H;
        pm_fill_rounded_rect(fb, sbx, CONTENT_Y, 4, sbh, 2, 42u, 46u, 56u, 150u);
        const int32_t th_h = pm_clamp_i32((sbh * LUT_VIS_ROWS) / (int32_t)total, 18, sbh);
        const int32_t th_y = CONTENT_Y + ((sbh - th_h) * ((int32_t)start - 1)) / ((int32_t)total - LUT_VIS_ROWS);
        pm_fill_rounded_rect(fb, sbx, th_y, 4, th_h, 2, th->r, th->g, th->b, 210u);
    }

    /* Right inspector panel (borderless tonal surface for S9 restraint) */
    pm_fill_rounded_rect(fb, LUT_INSP_X, CONTENT_Y, LUT_INSP_W, CONTENT_H - 2, 9, COL_CARD_R, COL_CARD_G, COL_CARD_B, 210u);

    const uint16_t show_idx = app->lut_cursor <= pm_quick(app) ? pm_lut_pos(app,app->lut_cursor) : app->lut_index;
    const uint8_t strength = pm_lib(app) && show_idx && show_idx != app->lut_index
        ? lib_row(pm_lib(app), show_idx)[4] : app->lut_strength;
    char sname[28];
    pm_lut_name_at(app, show_idx, sname, sizeof(sname));
    const pm_lut_chip_t st = pm_lut_chip_for_name(sname, show_idx);

    /* Color chip swatch + title + star toggle */
    pm_fill_rounded_rect(fb, LUT_INSP_X + 16, CONTENT_Y + 16, 12, 32, 3, st.body_r, st.body_g, st.body_b, 255u);
    pm_fill_rect(fb, LUT_INSP_X + 16, CONTENT_Y + 24, 12, 6, st.stripe_r, st.stripe_g, st.stripe_b, 255u);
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
    pm_draw_text(fb, LUT_INSP_X + 16, CONTENT_Y + 62, pm_tr(lang, "强度", "Strength"), 0, COL_MUTED_R, COL_MUTED_G, COL_MUTED_B, 255u);
    pm_draw_text(fb, LUT_INSP_X + LUT_INSP_W - 16 - pm_text_w(pct, 1), CONTENT_Y + 62, pct, 1, th->r, th->g, th->b, 255u);
    pm_draw_slider_linear(fb, th, LUT_INSP_X + 16, CONTENT_Y + 82, LUT_INSP_W - 32, (int32_t)strength, 0, 100, app->row_index >= 1u);

    const int is_active_show = app->lut_index == show_idx && prismanta_app_is_lut_active(app);
    pm_draw_pill(
        fb, th, LUT_INSP_X + 16, CONTENT_Y + 104, 144, 28,
        is_active_show ? pm_tr(lang, "关闭 LUT", "LUT Off") : pm_tr(lang, "应用", "Apply"),
        !is_active_show
    );
    pm_draw_pill(
        fb, th, LUT_INSP_X + 170, CONTENT_Y + 104, 144, 28,
        pm_tr(lang, "恢复默认", "Reset 100%"),
        0
    );
}

/* =========================================================================
 * Tab 3: TUNE — Real-time Strength, WB Warm/Cool, Tint, Contrast, Grain
 * ========================================================================= */

static void pm_draw_tab_tune(const prismanta_app_t *app, const pm_theme_t *th, pm_layer_t *fb) {
    const uint8_t lang = app->lang_id;
    static const char *const LABELS_ZH[5] = {
        "强度", "色温", "色调", "对比", "颗粒",
    };
    static const char *const LABELS_EN[5] = {
        "Strength", "Temperature", "Tint", "Contrast", "Grain",
    };
    const char *const *labels = (lang == 0u) ? LABELS_ZH : LABELS_EN;

    for (int32_t r = 0; r < 5; ++r) {
        const int32_t ry = CONTENT_Y + r * (TUNE_ROW_H + TUNE_ROW_GAP);
        const int focused = (app->row_index == (uint8_t)(r + 1));

        if (focused) {
            pm_fill_rounded_rect(fb, CONTENT_X, ry, CONTENT_W, TUNE_ROW_H, 6, COL_SEL_R, COL_SEL_G, COL_SEL_B, 232u);
            pm_fill_rounded_rect(fb, CONTENT_X + 2, ry + 6, 3, TUNE_ROW_H - 12, 1, th->r, th->g, th->b, 255u);
        } else {
            pm_fill_rounded_rect(fb, CONTENT_X, ry, CONTENT_W, TUNE_ROW_H, 6, COL_CARD_R, COL_CARD_G, COL_CARD_B, 176u);
        }

        pm_draw_text(
            fb, CONTENT_X + 16, ry + 8, labels[r], focused ? 1 : 0,
            focused ? COL_TEXT_R : COL_MUTED_R,
            focused ? COL_TEXT_G : COL_MUTED_G,
            focused ? COL_TEXT_B : COL_MUTED_B,
            255u
        );

        char val_buf[16];
        if (r == 0) {
            pm_draw_slider_linear(fb, th, TUNE_SLIDER_X, ry + 10, TUNE_SLIDER_W, (int32_t)app->lut_strength, 0, 100, focused);
            const uint32_t n = pm_u32_to_str(app->lut_strength, val_buf, sizeof(val_buf));
            if (n + 1u < sizeof(val_buf)) { val_buf[n] = '%'; val_buf[n + 1u] = '\0'; }
            pm_draw_text_center(fb, TUNE_SLIDER_X + TUNE_SLIDER_W + 10, ry, 84, TUNE_ROW_H, val_buf, 1, th->r, th->g, th->b, 255u);
        } else if (r == 1) {
            pm_draw_slider_bipolar(
                fb, th, TUNE_SLIDER_X, ry + 10, TUNE_SLIDER_W, (int32_t)app->wb_warm, 12,
                88u, 152u, 236u, 238u, 168u, 72u, focused
            );
            (void)pm_i32_to_str_signed((int32_t)app->wb_warm, val_buf, sizeof(val_buf));
            pm_draw_text_center(fb, TUNE_SLIDER_X + TUNE_SLIDER_W + 10, ry, 84, TUNE_ROW_H, val_buf, 1,
                app->wb_warm != 0 ? th->r : COL_MUTED_R,
                app->wb_warm != 0 ? th->g : COL_MUTED_G,
                app->wb_warm != 0 ? th->b : COL_MUTED_B, 255u);
        } else if (r == 2) {
            pm_draw_slider_bipolar(
                fb, th, TUNE_SLIDER_X, ry + 10, TUNE_SLIDER_W, (int32_t)app->wb_tint, 12,
                74u, 206u, 124u, 224u, 96u, 186u, focused
            );
            (void)pm_i32_to_str_signed((int32_t)app->wb_tint, val_buf, sizeof(val_buf));
            pm_draw_text_center(fb, TUNE_SLIDER_X + TUNE_SLIDER_W + 10, ry, 84, TUNE_ROW_H, val_buf, 1,
                app->wb_tint != 0 ? th->r : COL_MUTED_R,
                app->wb_tint != 0 ? th->g : COL_MUTED_G,
                app->wb_tint != 0 ? th->b : COL_MUTED_B, 255u);
        } else if (r == 3) {
            pm_draw_slider_bipolar(
                fb, th, TUNE_SLIDER_X, ry + 10, TUNE_SLIDER_W, (int32_t)app->contrast, 20,
                140u, 148u, 166u, th->r, th->g, th->b, focused
            );
            (void)pm_i32_to_str_signed((int32_t)app->contrast, val_buf, sizeof(val_buf));
            pm_draw_text_center(fb, TUNE_SLIDER_X + TUNE_SLIDER_W + 10, ry, 84, TUNE_ROW_H, val_buf, 1,
                app->contrast != 0 ? th->r : COL_MUTED_R,
                app->contrast != 0 ? th->g : COL_MUTED_G,
                app->contrast != 0 ? th->b : COL_MUTED_B, 255u);
        } else {
            for (uint8_t g = 0u; g < 4u; ++g) {
                pm_draw_pill(fb, th, TUNE_SLIDER_X + (int32_t)g * 149, ry + 3, 142, TUNE_ROW_H - 6, pm_grain_label(lang, g), app->grain_level == g);
            }
            pm_draw_text_center(fb, TUNE_SLIDER_X + TUNE_SLIDER_W + 10, ry, 84, TUNE_ROW_H, pm_grain_label(lang, app->grain_level), 1,
                app->grain_level != 0u ? th->r : COL_MUTED_R,
                app->grain_level != 0u ? th->g : COL_MUTED_G,
                app->grain_level != 0u ? th->b : COL_MUTED_B, 255u);
        }
    }
}

/* =========================================================================
 * Tab 4: GUIDES — Framing HUD (8 Aspects, Dimming, Safe Area)
 * ========================================================================= */

static void pm_draw_tab_guides(const prismanta_app_t *app, const pm_theme_t *th, pm_layer_t *fb) {
    const uint8_t lang = app->lang_id;
    /* Row 1: Frame Guide (8 aspects) */
    const int32_t y0 = CONTENT_Y + 2;
    const int f0 = (app->row_index == 1u);
    pm_fill_rounded_rect(fb, CONTENT_X, y0, CONTENT_W, GUIDE_ROW_H, 8, f0 ? COL_SEL_R : COL_CARD_R, f0 ? COL_SEL_G : COL_CARD_G, f0 ? COL_SEL_B : COL_CARD_B, f0 ? 232u : 182u);
    if (f0) {
        pm_fill_rounded_rect(fb, CONTENT_X + 2, y0 + 8, 3, GUIDE_ROW_H - 16, 1, th->r, th->g, th->b, 255u);
    }
    pm_draw_text(fb, CONTENT_X + 16, y0 + 14, pm_tr(lang, "参考线", "Frame Guide"), f0 ? 1 : 0, f0 ? COL_TEXT_R : COL_MUTED_R, f0 ? COL_TEXT_G : COL_MUTED_G, f0 ? COL_TEXT_B : COL_MUTED_B, 255u);

    const int32_t gx0 = CONTENT_X + 166;
    const int32_t gw = 84;
    const int32_t ggap = 5;
    for (uint8_t g = 0u; g < PRISMANTA_GUIDE_COUNT; ++g) {
        pm_draw_pill(fb, th, gx0 + (int32_t)g * (gw + ggap), y0 + 6, gw, GUIDE_ROW_H - 12, pm_guide_label(lang, g), app->guide_mode == g);
    }

    /* Row 2: Outer Dimming (0% / 35% / 60% / 85%) */
    const int32_t y1 = y0 + GUIDE_ROW_H + GUIDE_ROW_GAP;
    const int f1 = (app->row_index == 2u);
    pm_fill_rounded_rect(fb, CONTENT_X, y1, CONTENT_W, GUIDE_ROW_H, 8, f1 ? COL_SEL_R : COL_CARD_R, f1 ? COL_SEL_G : COL_CARD_G, f1 ? COL_SEL_B : COL_CARD_B, f1 ? 232u : 182u);
    if (f1) {
        pm_fill_rounded_rect(fb, CONTENT_X + 2, y1 + 8, 3, GUIDE_ROW_H - 16, 1, th->r, th->g, th->b, 255u);
    }
    pm_draw_text(fb, CONTENT_X + 16, y1 + 14, pm_tr(lang, "外框压暗", "Outer Dim"), f1 ? 1 : 0, f1 ? COL_TEXT_R : COL_MUTED_R, f1 ? COL_TEXT_G : COL_MUTED_G, f1 ? COL_TEXT_B : COL_MUTED_B, 255u);
    static const char *const DIMS[4] = {"0%", "35%", "60%", "85%"};
    for (uint8_t d = 0u; d < 4u; ++d) {
        pm_draw_pill(fb, th, gx0 + (int32_t)d * 179, y1 + 6, 170, GUIDE_ROW_H - 12, DIMS[d], app->guide_dim == d);
    }

    /* Row 3: Safe Area (OFF / 90% / 80%) */
    const int32_t y2 = y1 + GUIDE_ROW_H + GUIDE_ROW_GAP;
    const int f2 = (app->row_index == 3u);
    pm_fill_rounded_rect(fb, CONTENT_X, y2, CONTENT_W, GUIDE_ROW_H, 8, f2 ? COL_SEL_R : COL_CARD_R, f2 ? COL_SEL_G : COL_CARD_G, f2 ? COL_SEL_B : COL_CARD_B, f2 ? 232u : 182u);
    if (f2) {
        pm_fill_rounded_rect(fb, CONTENT_X + 2, y2 + 8, 3, GUIDE_ROW_H - 16, 1, th->r, th->g, th->b, 255u);
    }
    pm_draw_text(fb, CONTENT_X + 16, y2 + 14, pm_tr(lang, "安全框", "Safe Area"), f2 ? 1 : 0, f2 ? COL_TEXT_R : COL_MUTED_R, f2 ? COL_TEXT_G : COL_MUTED_G, f2 ? COL_TEXT_B : COL_MUTED_B, 255u);
    const char *safes[3] = {pm_tr(lang, "关闭", "OFF"), "90%", "80%"};
    for (uint8_t s = 0u; s < 3u; ++s) {
        pm_draw_pill(fb, th, gx0 + (int32_t)s * 239, y2 + 6, 229, GUIDE_ROW_H - 12, safes[s], app->guide_safe == s);
    }
}

/* =========================================================================
 * Tab 5: PREFS — Body Prefs & Live Accent Theme Switcher
 * ========================================================================= */

static void pm_draw_tab_prefs(const prismanta_app_t *app, const pm_theme_t *th, pm_layer_t *fb) {
    const uint8_t lang = app->lang_id;
    static const char *const LABELS_ZH[4] = {
        "唤起按键", "强调色", "开机保持", "半按退出",
    };
    static const char *const LABELS_EN[4] = {
        "Trigger Key", "Accent Color", "Remember film", "Half-Shutter Exit",
    };
    const char *const *labels = (lang == 0u) ? LABELS_ZH : LABELS_EN;
    const int32_t px0 = CONTENT_X + 196;

    for (int32_t r = 0; r < 4; ++r) {
        const int32_t ry = CONTENT_Y + r * (PREFS_ROW_H + PREFS_ROW_GAP);
        const int focused = (app->row_index == (uint8_t)(r + 1));

        pm_fill_rounded_rect(fb, CONTENT_X, ry, CONTENT_W, PREFS_ROW_H, 7, focused ? COL_SEL_R : COL_CARD_R, focused ? COL_SEL_G : COL_CARD_G, focused ? COL_SEL_B : COL_CARD_B, focused ? 230u : 182u);
        if (focused) {
            pm_fill_rounded_rect(fb, CONTENT_X + 2, ry + 7, 3, PREFS_ROW_H - 14, 1, th->r, th->g, th->b, 255u);
        }
        pm_draw_text(
            fb, CONTENT_X + 16, ry + 10, labels[r], focused ? 1 : 0,
            focused ? COL_TEXT_R : COL_MUTED_R,
            focused ? COL_TEXT_G : COL_MUTED_G,
            focused ? COL_TEXT_B : COL_MUTED_B,
            255u
        );

        if (r == 0) {
            for (uint8_t m = 0u; m < PRISMANTA_TRIGGER_COUNT; ++m) {
                pm_draw_pill(fb, th, px0 + (int32_t)m * 172, ry + 4, 162, PREFS_ROW_H - 8, pm_trigger_label(lang, m), app->trigger_mode == m);
            }
        } else if (r == 1) {
            for (uint8_t a = 0u; a < PRISMANTA_ACCENT_COUNT; ++a) {
                const int32_t ax = px0 + (int32_t)a * 172;
                const int active = (app->accent_mode == a);
                const pm_theme_t sw = pm_get_theme(a);
                pm_draw_pill(fb, th, ax, ry + 4, 162, PREFS_ROW_H - 8, pm_accent_label(lang, a), active);
                /* Live accent swatch dot inside pill */
                pm_fill_rounded_rect(fb, ax + 12, ry + 11, 9, 9, 4, sw.r, sw.g, sw.b, 255u);
                if (active) {
                    pm_stroke_rounded_rect(fb, ax + 11, ry + 10, 11, 11, 5, th->fg_r, th->fg_g, th->fg_b, 160u);
                }
            }
        } else if (r == 2) {
            pm_draw_pill(fb, th, px0, ry + 4, 162, PREFS_ROW_H - 8, pm_tr(lang, "关", "OFF"), app->auto_apply == 0u);
            pm_draw_pill(fb, th, px0 + 172, ry + 4, 162, PREFS_ROW_H - 8, pm_tr(lang, "开", "ON"), app->auto_apply != 0u);
        } else {
            pm_draw_pill(fb, th, px0, ry + 4, 162, PREFS_ROW_H - 8, pm_tr(lang, "关", "OFF"), app->half_shutter_exit == 0u);
            pm_draw_pill(fb, th, px0 + 172, ry + 4, 162, PREFS_ROW_H - 8, pm_tr(lang, "开", "ON"), app->half_shutter_exit != 0u);
        }
    }
}

/* =========================================================================
 * Bottom Darkroom Deck Frame & 5-Tab Bar
 * ========================================================================= */

#include "library_menu.inc"

static void pm_draw_menu_deck(const prismanta_app_t *app, pm_layer_t *fb) {
    const pm_theme_t th = pm_get_theme(app->accent_mode);
    const uint8_t lang = app->lang_id;

    /* Main translucent darkroom glass deck (LUMIX S9 restrained glass) */
    pm_fill_rounded_rect(fb, DECK_X, DECK_Y, DECK_W, DECK_H, DECK_R, COL_GLASS_R, COL_GLASS_G, COL_GLASS_B, 214u);
    pm_stroke_rounded_rect(fb, DECK_X, DECK_Y, DECK_W, DECK_H, DECK_R, 255u, 255u, 255u, 22u);
    /* Top specular highlight hairline */
    pm_fill_rect(fb, DECK_X + 18, DECK_Y + 1, DECK_W - 36, 1, 255u, 255u, 255u, 24u);

    if (pm_lib(app) && pm_lib(app)->error) {
        pm_fill_rounded_rect(fb,360,382,240,31,6,28,29,34,245);
        pm_draw_text_center(fb,360,382,240,31,pm_lib(app)->error==1u?pm_tr(lang,"读取失败","Read failed"):pm_tr(lang,"保存失败","Save failed"),0,255,195,126,255);
    }
    if (pm_lib(app) && pm_lib(app)->mode) {lib_draw(app,&th,fb);return;}
    /* 5-Tab horizontal strip */
    static const char *const TAB_LABELS_ZH[PRISMANTA_TAB_COUNT] = {
        "胶片", "LUT", "微调", "参考线", "设置"
    };
    static const char *const TAB_LABELS_EN[PRISMANTA_TAB_COUNT] = {
        "Films", "LUTs", "Adjust", "Guides", "Settings"
    };
    const char *const *tab_labels = (lang == 0u) ? TAB_LABELS_ZH : TAB_LABELS_EN;
    const int32_t tab_w = 172;
    const int32_t tab_gap = 7;

    for (uint8_t t = 0u; t < PRISMANTA_TAB_COUNT; ++t) {
        const int32_t tx = TAB_BAR_X + (int32_t)t * (tab_w + tab_gap);
        const int active = (app->tab_index == t);
        const int tab_focus = active && (app->row_index == 0u);

        if (active) {
            pm_fill_rounded_rect(fb, tx, TAB_BAR_Y, tab_w, TAB_BAR_H, 7, 30u, 34u, 42u, 228u);
            pm_fill_rounded_rect(fb, tx + 28, TAB_BAR_Y + TAB_BAR_H - 3, tab_w - 56, 2, 1, th.r, th.g, th.b, 255u);
            if (pm_lib(app) && (t == PRISMANTA_TAB_FILMS || t == PRISMANTA_TAB_LUTS)) {
                for (int i = 0; i < 3; ++i) {
                    pm_fill_rounded_rect(fb, tx + tab_w - 30 + i * 6, TAB_BAR_Y + TAB_BAR_H / 2 - 2,
                                         4, 4, 2, th.r, th.g, th.b, 245u);
                }
            }
            if (tab_focus) {
                pm_stroke_rounded_rect(fb, tx, TAB_BAR_Y, tab_w, TAB_BAR_H, 7, th.r, th.g, th.b, 195u);
            }
        }

        const int32_t track = (lang == 0u) ? 1 : 1;
        const int32_t lw = pm_text_w_ex(tab_labels[t], active ? 1 : 0, track);
        const int32_t content_x = tx + (tab_w - (17 + lw)) / 2;
        pm_icon_tab(
            fb, t, content_x, TAB_BAR_Y + 10,
            active ? th.r : COL_DIM_R,
            active ? th.g : COL_DIM_G,
            active ? th.b : COL_DIM_B,
            255u
        );
        pm_draw_text_ex(
            fb, content_x + 17, TAB_BAR_Y + 11, tab_labels[t], active ? 1 : 0, track,
            active ? COL_TEXT_R : COL_MUTED_R,
            active ? COL_TEXT_G : COL_MUTED_G,
            active ? COL_TEXT_B : COL_MUTED_B,
            255u
        );
    }

    /* Hairline divider beneath tabs */
    pm_fill_rect(fb, DECK_X + 18, TAB_BAR_Y + TAB_BAR_H + 5, DECK_W - 36, 1, 255u, 255u, 255u, 16u);

    /* Active tab content */
    switch (app->tab_index) {
        case PRISMANTA_TAB_FILMS:  pm_draw_tab_films(app, &th, fb); break;
        case PRISMANTA_TAB_LUTS:   pm_draw_tab_luts(app, &th, fb); break;
        case PRISMANTA_TAB_TUNE:   pm_draw_tab_tune(app, &th, fb); break;
        case PRISMANTA_TAB_GUIDES: pm_draw_tab_guides(app, &th, fb); break;
        default:                   pm_draw_tab_prefs(app, &th, fb); break;
    }

    if (app->dial_edit && app->row_index > 0u) {
        const int32_t row = (int32_t)app->row_index - 1;
        const int guides = app->tab_index == PRISMANTA_TAB_GUIDES;
        const int tune = app->tab_index == PRISMANTA_TAB_TUNE;
        const int32_t h = guides ? GUIDE_ROW_H : (tune ? TUNE_ROW_H : PREFS_ROW_H);
        const int32_t gap = guides ? GUIDE_ROW_GAP : (tune ? TUNE_ROW_GAP : PREFS_ROW_GAP);
        const int32_t y = CONTENT_Y + (guides ? 2 : 0) + row * (h + gap);
        pm_stroke_rounded_rect(fb, CONTENT_X, y, CONTENT_W, h, guides ? 8 : (tune ? 6 : 7),
                               th.r, th.g, th.b, 255u);
    }
}

/* =========================================================================
 * State manipulation helpers
 * ========================================================================= */

static uint8_t pm_tab_max_row(uint8_t tab_index) {
    switch (tab_index) {
        case PRISMANTA_TAB_FILMS:  return 1u;
        case PRISMANTA_TAB_LUTS:   return 1u;
        case PRISMANTA_TAB_TUNE:   return 5u;
        case PRISMANTA_TAB_GUIDES: return 3u;
        case PRISMANTA_TAB_PREFS:  return 4u;
        default:                   return 1u;
    }
}

static void pm_step_lut(prismanta_app_t *app, int32_t dir) {
    if (pm_lib(app)) {
        const int32_t n=(int32_t)PM_FILM_SLOTS+1;
        const uint16_t next=(uint16_t)(((int32_t)app->film_cursor+dir+n)%n);
        if (next && !lib_u32(lib_row(pm_lib(app),next))) {
            app->film_cursor=next;
        } else pm_apply_lut_index(app,next);
        return;
    }
    if (app->lut_count == 0u) {
        return;
    }
    const int32_t total = (int32_t)app->lut_count + 1;
    int32_t next = (int32_t)app->lut_index + dir;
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
    if (!pm_lib(app)) return 1;
    uint16_t pos = pm_lut_pos(app, app->lut_cursor);
    if (!pos) return 0;
    if (pos != app->lut_index) pm_apply_lut_index(app, pos);
    return app->lut_index == pos;
}

static void pm_adjust_current(prismanta_app_t *app, int32_t dir) {
    if (app->row_index == 0u) {
        pm_step_tab(app, dir);
        return;
    }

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
            } else if (app->row_index == 5u) {
                app->grain_level = (uint8_t)pm_clamp_i32((int32_t)app->grain_level + dir, 0, 3);
            }
            break;
        case PRISMANTA_TAB_GUIDES:
            if (app->row_index == 1u) {
                int32_t g = ((int32_t)app->guide_mode + dir + (int32_t)PRISMANTA_GUIDE_COUNT) % (int32_t)PRISMANTA_GUIDE_COUNT;
                app->guide_mode = (uint8_t)g;
            } else if (app->row_index == 2u) {
                app->guide_dim = (uint8_t)pm_clamp_i32((int32_t)app->guide_dim + dir, 0, 3);
            } else if (app->row_index == 3u) {
                int32_t s = ((int32_t)app->guide_safe + dir + 3) % 3;
                app->guide_safe = (uint8_t)s;
            }
            break;
        case PRISMANTA_TAB_PREFS:
            if (app->row_index == 1u) {
                int32_t m = ((int32_t)app->trigger_mode + dir + (int32_t)PRISMANTA_TRIGGER_COUNT) % (int32_t)PRISMANTA_TRIGGER_COUNT;
                app->trigger_mode = (uint8_t)m;
            } else if (app->row_index == 2u) {
                int32_t a = ((int32_t)app->accent_mode + dir + (int32_t)PRISMANTA_ACCENT_COUNT) % (int32_t)PRISMANTA_ACCENT_COUNT;
                app->accent_mode = (uint8_t)a;
            } else if (app->row_index == 3u) {
                app->auto_apply = (uint8_t)(app->auto_apply ? 0u : 1u);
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
    const int shared = key == PRISMANTA_KEY_DIAL_PREV || key == PRISMANTA_KEY_DIAL_NEXT;
    const int32_t dir = (key == PRISMANTA_KEY_FRONT_PREV || key == PRISMANTA_KEY_REAR_PREV ||
                         key == PRISMANTA_KEY_DIAL_PREV) ? -1 : 1;
    if (app->peek_mode) {
        if (!front) {
            pm_step_lut(app, dir);
        }
        return;
    }
    if (front || (shared && app->row_index == 0u)) {
        pm_step_tab(app, dir);
        /* A single dial stays on the tab strip until DOWN or SET. */
        if (front) {
            app->row_index = 1u;
        }
    } else if (app->tab_index == PRISMANTA_TAB_FILMS) {
        app->row_index = 1u;
        pm_step_lut(app, dir);
    } else if (app->tab_index == PRISMANTA_TAB_LUTS) {
        app->row_index = 1u;
        if (pm_quick(app) != 0u) {
            const int32_t n = (int32_t)pm_quick(app);
            const int32_t next = ((int32_t)app->lut_cursor - 1 + dir + n) % n;
            pm_apply_lut_index(app, pm_lut_pos(app,(uint16_t)(next+1)));
        }
    } else if (app->dial_edit) {
        pm_adjust_current(app, dir);
    } else {
        const int32_t rows = pm_tab_max_row(app->tab_index);
        if (app->row_index == 0u) {
            app->row_index = dir > 0 ? 1u : (uint8_t)rows;
        } else {
            app->row_index = (uint8_t)(((int32_t)app->row_index - 1 + dir + rows) % rows + 1);
        }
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
    app->trigger_mode = (uint8_t)PRISMANTA_TRIGGER_CLICK;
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
    app->film_cursor = 1u;
    app->lut_cursor = 1u;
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
    prismanta_library_t *lib=pm_lib(app);
    if (lib && app->menu_open && !app->peek_mode) {
        if (lib->mode) {lib_key(app,key);return;}
        if (app->tab_index==PRISMANTA_TAB_FILMS || app->tab_index==PRISMANTA_TAB_LUTS) {
            const int film=app->tab_index==PRISMANTA_TAB_FILMS;
            uint16_t pos=film?app->film_cursor:pm_lut_pos(app,app->lut_cursor);
            if (key==PRISMANTA_KEY_MANAGE || key==PRISMANTA_KEY_FN1 ||
                (key==PRISMANTA_KEY_SET && app->row_index && ((!film && !pos) ||
                (film && pos && !lib_u32(lib_row(lib,pos))) || (film && !pos && !app->last_lut_index)))) {
                lib_open(app,pos);return;
            }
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
    if (key == PRISMANTA_KEY_BACK) {
        app->menu_open = (uint8_t)(app->menu_open ? 0u : 1u);
        app->peek_mode = 0u;
        app->touch_target = TOUCH_NONE;
        return;
    }

    if (!app->menu_open) {
        if (key == PRISMANTA_KEY_SET || key == PRISMANTA_KEY_FN1) {
            app->menu_open = 1u;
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

    /* Menu open shortcuts */
    if (key == PRISMANTA_KEY_PLAY) {
        if (app->tab_index == PRISMANTA_TAB_FILMS) {
            pm_toggle_fav(app, app->film_cursor);
        } else if (app->tab_index == PRISMANTA_TAB_LUTS) {
            pm_toggle_fav(app, pm_lut_pos(app,app->lut_cursor));
        } else if (app->tab_index == PRISMANTA_TAB_TUNE) {
            app->lut_strength = 100u;
            app->wb_warm = 0;
            app->wb_tint = 0;
            app->contrast = 0;
            app->grain_level = (uint8_t)PRISMANTA_GRAIN_OFF;
        } else {
            app->menu_open = 0u;
            app->peek_mode = 0u;
        }
        return;
    }

    const uint8_t max_row = pm_tab_max_row(app->tab_index);
    switch (key) {
        case PRISMANTA_KEY_UP:
            if (app->tab_index == PRISMANTA_TAB_LUTS && app->row_index >= 1u) {
                if (app->lut_cursor > 1u) {
                    --app->lut_cursor;
                } else {
                    app->row_index = 0u;
                }
            } else if (app->row_index > 0u) {
                --app->row_index;
            }
            break;
        case PRISMANTA_KEY_DOWN:
            if (app->tab_index == PRISMANTA_TAB_LUTS) {
                if (app->row_index == 0u) {
                    app->row_index = 1u;
                } else if (app->lut_cursor < pm_quick(app)) {
                    ++app->lut_cursor;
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
            if (app->row_index == 0u) {
                app->row_index = 1u;
            } else if (app->tab_index == PRISMANTA_TAB_FILMS) {
                if (lib && !app->film_cursor && app->last_lut_index > PM_FILM_SLOTS) {
                    pm_apply_lut_index(app, 0u);
                } else {
                    pm_toggle_selection(app, app->film_cursor != 0u ? app->film_cursor : app->last_lut_index);
                }
            } else if (app->tab_index == PRISMANTA_TAB_LUTS) {
                pm_toggle_selection(app, pm_lut_pos(app,app->lut_cursor));
            } else if (app->tab_index == PRISMANTA_TAB_PREFS && app->row_index >= 3u) {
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
    if (pm_lib(app) && !pm_lib(app)->mode) {
        lib_store_tuning(app);
        if (!app->dial_edit && (pm_lib(app)->dirty || key==PRISMANTA_KEY_SET ||
            key==PRISMANTA_KEY_BACK || app->tab_index==PRISMANTA_TAB_PREFS))
            (void)prismanta_library_save(app);
    }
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
        if (app->touch_target != TOUCH_NONE) {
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
            app->menu_open = 1u;
        }
        return;
    }

    /* Top bar Fn4 / BACK button */
    if (y >= 0 && y <= TOPBAR_H && x >= TOPBAR_BACK_X - 8 && x <= 952) {
        app->menu_open = 0u;
        app->peek_mode = 0u;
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

    /* 5-Tab bar */
    if (y >= TAB_BAR_Y && y <= TAB_BAR_Y + TAB_BAR_H) {
        const int32_t tab_w = 172;
        const int32_t tab_gap = 7;
        for (uint8_t t = 0u; t < PRISMANTA_TAB_COUNT; ++t) {
            const int32_t tx = TAB_BAR_X + (int32_t)t * (tab_w + tab_gap);
            if (x >= tx && x <= tx + tab_w) {
                if (pm_lib(app) && t == app->tab_index &&
                    (t == PRISMANTA_TAB_FILMS || t == PRISMANTA_TAB_LUTS)) {
                    lib_open(app, t == PRISMANTA_TAB_FILMS ? app->film_cursor : pm_lut_pos(app, app->lut_cursor));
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
        if (x > FILM_SHELF_X + FILM_VIS_COUNT * (FILM_CARD_W + FILM_CARD_GAP) - FILM_CARD_GAP &&
            x <= CONTENT_X + CONTENT_W) {
            pm_step_lut(app, 1);
            return;
        }
        const uint16_t start = pm_film_scroll_start(app);
        const int32_t vis = pm_film_visible(app);
        for (int32_t i = 0; i < vis; ++i) {
            const int32_t cx = FILM_SHELF_X + i * (FILM_CARD_W + FILM_CARD_GAP);
            const int32_t cy = FILM_SHELF_Y;
            if (x >= cx && x <= cx + FILM_CARD_W && y >= cy && y <= cy + FILM_CARD_H) {
                const uint16_t idx = pm_film_at(start, i);
                if (idx == 0u) {
                    if (app->lut_index != 0u || app->film_cursor) {
                        pm_apply_lut_index(app, 0u);
                    }
                    return;
                }
                if (pm_lib(app) && !lib_u32(lib_row(pm_lib(app),idx))) {lib_open(app,idx);return;}
                /* Tapping top-right star toggles Favorite */
                if (x >= cx + FILM_CARD_W - 28 && y <= cy + 28) {
                    pm_toggle_fav(app, idx);
                    return;
                }
                pm_toggle_selection(app, idx);
                return;
            }
        }
    } else if (app->tab_index == PRISMANTA_TAB_LUTS) {
        app->row_index = 1u;
        if (pm_lib(app) && !pm_quick(app)) {lib_open(app,0);return;}
        if (x >= LUT_LIST_X && x <= LUT_LIST_X + LUT_LIST_W) {
            const uint16_t start = pm_lut_scroll_start(app);
            const int32_t row = (y - CONTENT_Y) / (LUT_ROW_H + LUT_ROW_GAP);
            if (row >= 0 && row < LUT_VIS_ROWS) {
                const uint16_t idx = (uint16_t)((int32_t)start + row);
                if (idx <= pm_quick(app)) {
                    if (idx > 0u && x >= LUT_LIST_X + LUT_LIST_W - 60 && x <= LUT_LIST_X + LUT_LIST_W - 34) {
                        pm_toggle_fav(app, pm_lut_pos(app,idx));
                    } else {
                        pm_apply_lut_index(app, pm_lut_pos(app,idx));
                    }
                }
            }
        } else if (x >= LUT_INSP_X && x <= LUT_INSP_X + LUT_INSP_W) {
            const uint16_t show_idx = app->lut_cursor <= pm_quick(app) ? pm_lut_pos(app,app->lut_cursor) : app->lut_index;
            if (show_idx > 0u && x >= LUT_INSP_X + LUT_INSP_W - 38 && y <= CONTENT_Y + 46) {
                pm_toggle_fav(app, show_idx);
            } else if (y >= CONTENT_Y + 68 && y <= CONTENT_Y + 98) {
                if (!pm_focus_quick(app)) return;
                app->touch_target = TOUCH_LUTS_STRENGTH;
                pm_apply_touch_slider(app, TOUCH_LUTS_STRENGTH, x);
            } else if (y >= CONTENT_Y + 100 && y <= CONTENT_Y + 136) {
                if (x < LUT_INSP_X + 165) {
                    pm_toggle_selection(app, show_idx);
                } else if (pm_focus_quick(app)) {
                    app->lut_strength = 100u;
                }
            }
        }
    } else if (app->tab_index == PRISMANTA_TAB_TUNE) {
        const int32_t r = (y - CONTENT_Y) / (TUNE_ROW_H + TUNE_ROW_GAP);
        if (r >= 0 && r < 5) {
            app->row_index = (uint8_t)(r + 1);
            if (r < 4 && x >= TUNE_SLIDER_X - 8 && x <= TUNE_SLIDER_X + TUNE_SLIDER_W + 8) {
                const uint8_t target = (uint8_t)(TOUCH_TUNE_STRENGTH + (uint8_t)r);
                app->touch_target = target;
                pm_apply_touch_slider(app, target, x);
            } else if (r == 4 && x >= TUNE_SLIDER_X && x <= TUNE_SLIDER_X + TUNE_SLIDER_W) {
                const int32_t g = (x - TUNE_SLIDER_X) / 149;
                app->grain_level = (uint8_t)pm_clamp_i32(g, 0, 3);
            }
        }
    } else if (app->tab_index == PRISMANTA_TAB_GUIDES) {
        const int32_t y0 = CONTENT_Y + 2;
        const int32_t y1 = y0 + GUIDE_ROW_H + GUIDE_ROW_GAP;
        const int32_t y2 = y1 + GUIDE_ROW_H + GUIDE_ROW_GAP;
        const int32_t gx0 = CONTENT_X + 166;
        if (y >= y0 && y <= y0 + GUIDE_ROW_H) {
            app->row_index = 1u;
            if (x >= gx0) {
                const int32_t g = (x - gx0) / 89;
                if (g >= 0 && g < (int32_t)PRISMANTA_GUIDE_COUNT) {
                    app->guide_mode = (uint8_t)g;
                }
            }
        } else if (y >= y1 && y <= y1 + GUIDE_ROW_H) {
            app->row_index = 2u;
            if (x >= gx0) {
                const int32_t d = (x - gx0) / 179;
                if (d >= 0 && d < 4) {
                    app->guide_dim = (uint8_t)d;
                }
            }
        } else if (y >= y2 && y <= y2 + GUIDE_ROW_H) {
            app->row_index = 3u;
            if (x >= gx0) {
                const int32_t s = (x - gx0) / 239;
                if (s >= 0 && s < 3) {
                    app->guide_safe = (uint8_t)s;
                }
            }
        }
    } else if (app->tab_index == PRISMANTA_TAB_PREFS) {
        const int32_t r = (y - CONTENT_Y) / (PREFS_ROW_H + PREFS_ROW_GAP);
        const int32_t px0 = CONTENT_X + 196;
        if (r >= 0 && r < 4 && x >= px0) {
            app->row_index = (uint8_t)(r + 1);
            const int32_t col = (x - px0) / 172;
            if (r == 0 && col >= 0 && col < (int32_t)PRISMANTA_TRIGGER_COUNT) {
                app->trigger_mode = (uint8_t)col;
            } else if (r == 1 && col >= 0 && col < (int32_t)PRISMANTA_ACCENT_COUNT) {
                app->accent_mode = (uint8_t)col;
            } else if (r == 2 && (col == 0 || col == 1)) {
                app->auto_apply = (uint8_t)col;
            } else if (r == 3 && (col == 0 || col == 1)) {
                app->half_shutter_exit = (uint8_t)col;
            }
        }
    }
}

/* =========================================================================
 * Live-View Real-Time Rendering Pipeline (LUT + WB + Contrast + Grain)
 * ========================================================================= */

void prismanta_app_on_touch(prismanta_app_t *app,int32_t x,int32_t y,prismanta_touch_phase_t phase) {
    pm_touch_impl(app,x,y,phase);
    if (pm_lib(app) && !pm_lib(app)->mode && phase==PRISMANTA_TOUCH_UP)
        (void)prismanta_library_save(app);
}

void prismanta_app_render_with_bg(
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

    (void)prismanta_app_draw_osd(app, fb, (size_t)w * h * 4u);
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
