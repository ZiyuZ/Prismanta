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

static bool valid_display(const g100d_lcd_t *lcd) {
    if (!lcd || !lcd->front || !lcd->back || lcd->words < G100D_LCD_WORDS) return false;
    const uintptr_t f = (uintptr_t)lcd->front, b = (uintptr_t)lcd->back;
    if (((f | b) & 3u) || (f > b ? f - b : b - f) < G100D_LCD_WORDS * 4u) return false;
    return true;
}

/* The visible plane is scanned continuously. Build the menu off screen first;
 * the other LCD plane still belongs to Panasonic. Rows are lossless runs of
 * up to 960 pixels. A six-bit palette hit uses one word, a miss adds RGBA.
 * The panel and palette have one owner, shared with the serialized simulator. */
#if defined(__arm__)
__attribute__((section(".osd"), aligned(64)))
#endif
static union {
    /* present_rows flushes complete rows before the next worst-case row.
     * Keep 8 KiB available for image growth below the fixed BSS boundary. */
    uint16_t encoded[128u * 1024u / sizeof(uint16_t)];
    uint32_t label[PRISMANTA_INFO_WIDTH * PRISMANTA_INFO_HEIGHT];
} panel_storage;
#define runs panel_storage.encoded
static uint32_t palette[64];
_Static_assert(PRISMANTA_SIM_WIDTH < 1024u, "LCD run length");
_Static_assert(sizeof(runs) / sizeof(runs[0]) >= 3u * PRISMANTA_SIM_WIDTH, "LCD row must fit");

static void clear_palette(void) {
    for (unsigned i = 0; i < 64u; ++i) palette[i] = 0;
}

static unsigned color_key(uint32_t color) {
    const unsigned key = (color * 2654435761u) >> 26;
    return key ? key : 1u;
}

static size_t encode_row(const uint8_t *src, size_t end) {
    for (unsigned x = 0; x < PRISMANTA_SIM_WIDTH;) {
        const uint8_t *p = src + 4u * x;
        const uint32_t color = lcd_pixel(p);
        unsigned next = x + 1u;
        while (next < PRISMANTA_SIM_WIDTH) {
            const uint8_t *q = src + 4u * next;
            if (q[0] != p[0] || q[1] != p[1] || q[2] != p[2] || q[3] != p[3]) break;
            ++next;
        }
        const unsigned key = color_key(color);
        const unsigned length = next - x;
        if (palette[key] == color) {
            runs[end++] = (uint16_t)((key << 10) | length);
        } else {
            palette[key] = color;
            runs[end++] = (uint16_t)length;
            runs[end++] = (uint16_t)color;
            runs[end++] = (uint16_t)(color >> 16);
        }
        x = next;
    }
    return end;
}

static bool commit_rows(const g100d_lcd_t *lcd, uint32_t first, uint32_t end, bool restore) {
    const uint32_t offset = first * G100D_LCD_STRIDE;
    const uint32_t bytes = ((end - first - 1u) * G100D_LCD_STRIDE + PRISMANTA_SIM_WIDTH) * 4u;
    if (lcd->current && !lcd->current(lcd->front, lcd->back)) return false;
    if (restore && lcd->prepare) lcd->prepare(lcd->back + offset, bytes);
    clear_palette();
    size_t pos = 0;
    for (uint32_t y = first; y < end; ++y) {
        if (lcd->current && (y - first) % G100D_BAND_ROWS == 0u &&
            !lcd->current(lcd->front, lcd->back)) return false;
        uint32_t *dst = lcd->front + y * G100D_LCD_STRIDE;
        if (restore) {
            const uint32_t *src = lcd->back + y * G100D_LCD_STRIDE;
            for (unsigned x = 0; x < PRISMANTA_SIM_WIDTH; ++x) dst[x] = src[x];
            continue;
        }
        for (unsigned x = 0; x < PRISMANTA_SIM_WIDTH;) {
            const uint16_t token = runs[pos++];
            const unsigned key = token >> 10;
            uint32_t color = palette[key];
            if (!key) {
                color = (uint32_t)runs[pos] | ((uint32_t)runs[pos + 1u] << 16);
                pos += 2u;
                palette[color_key(color)] = color;
            }
            const unsigned stop = x + (token & 1023u);
            while (x < stop) dst[x++] = color;
        }
    }
    if (lcd->publish) lcd->publish(lcd->front + offset, bytes);
    return !lcd->current || lcd->current(lcd->front, lcd->back);
}

static bool present_rows(const g100d_lcd_t *lcd, const prismanta_app_t *app, uint8_t *scratch,
                         size_t capacity, uint32_t start) {
    const uint32_t height = PRISMANTA_SIM_HEIGHT;
    if (!app) return commit_rows(lcd, 0u, height, true);
    clear_palette();
    uint32_t first = start;
    size_t used = 0;
    for (uint32_t y = start; y < height; y += G100D_BAND_ROWS) {
        uint32_t n = height - y;
        if (n > G100D_BAND_ROWS) n = G100D_BAND_ROWS;
        if (lcd->current && !lcd->current(lcd->front, lcd->back)) return false;
        for (uint32_t i = 0; i < n * PRISMANTA_SIM_WIDTH * 4u; ++i) scratch[i] = 0u;
        if (!prismanta_app_draw_osd_rows(app, scratch, capacity, (uint16_t)y, (uint16_t)n)) return false;
        for (uint32_t row = 0; row < n; ++row) {
            /* Reserve the worst case for one row. For unusually noisy content,
             * finish this group before starting a new independently coded one. */
            if (used + 3u * PRISMANTA_SIM_WIDTH > sizeof(runs) / sizeof(runs[0])) {
                if (!commit_rows(lcd, first, y + row, false)) return false;
                first = y + row;
                clear_palette();
                used = 0;
            }
            used = encode_row(scratch + row * PRISMANTA_SIM_WIDTH * 4u, used);
        }
    }
    return commit_rows(lcd, first, height, false);
}

bool g100d_lcd_present(const g100d_lcd_t *lcd, const prismanta_app_t *app, uint8_t *scratch, size_t capacity) {
    if (!valid_display(lcd) || (app && (!scratch || capacity < G100D_BAND_BYTES))) return false;
    return present_rows(lcd, app, scratch, capacity, 0u);
}

static bool same_page(const prismanta_film_strip_t *a, const prismanta_film_strip_t *b) {
    if (!a->count || a->count != b->count || a->first != b->first || a->width != b->width ||
        a->opacity != b->opacity || a->accent != b->accent || a->lang != b->lang || a->guide != b->guide ||
        a->group != b->group || a->favorites != b->favorites || a->dim != b->dim || a->safe != b->safe) return false;
    for (uint8_t i = 0; i < b->count; ++i)
        if (a->cards[i].id != b->cards[i].id) return false;
    return true;
}

/* On a fixed shelf the canisters and labels never change on cursor movement.
 * Paint only the solid edges, then publish all changed borders together. */
static bool update_borders(const g100d_lcd_t *lcd, const prismanta_film_strip_t *old,
                           const prismanta_film_strip_t *next) {
    const uint32_t w = next->width, h = next->height, t = next->thickness;
    uint32_t left = PRISMANTA_SIM_WIDTH, right = 0;
    for (uint8_t i = 0; i < next->count; ++i) {
        if (old->cards[i].rgb == next->cards[i].rgb) continue;
        if (lcd->current && !lcd->current(lcd->front, lcd->back)) return false;
        const uint32_t x = next->cards[i].x;
        const uint32_t color = (next->cards[i].rgb << 8) | 255u;
        if (x < left) left = x;
        right = x + w;
        for (uint32_t y = 0; y < h; ++y) {
            uint32_t *row = lcd->front + (next->y + y) * G100D_LCD_STRIDE + x;
            if (y < t || y >= h - t) {
                for (uint32_t j = 0; j < w; ++j) row[j] = color;
            } else {
                for (uint32_t j = 0; j < t; ++j) row[j] = row[w - 1u - j] = color;
            }
        }
    }
    if (right && lcd->publish)
        lcd->publish(lcd->front + next->y * G100D_LCD_STRIDE + left,
                     ((h - 1u) * G100D_LCD_STRIDE + right - left) * 4u);
    return true;
}

bool g100d_lcd_menu(const g100d_lcd_t *lcd, const prismanta_app_t *app, uint8_t *scratch,
                    size_t capacity, prismanta_film_strip_t *previous) {
    if (!previous) return false;
    prismanta_film_strip_t next;
    if (!app || !valid_display(lcd) || !scratch || capacity < G100D_BAND_BYTES) {
        previous->count = 0;
        return false;
    }
    const bool shelf = prismanta_film_strip(app, &next);
    const bool partial = shelf && same_page(previous, &next);
    const bool ok = (!partial || update_borders(lcd, previous, &next)) &&
        present_rows(lcd, app, scratch, capacity, partial ? PRISMANTA_STATUS_Y : 0u);
    if (ok && shelf) {
        /* The freestanding ARM build has no libc struct-copy helper. */
        for (size_t i = 0; i < sizeof(next); ++i)
            ((unsigned char *)previous)[i] = ((const unsigned char *)&next)[i];
    } else previous->count = 0;
    return ok;
}

/* Stock swaps remain enabled. Use distinctive neutral RGBA words so a
 * change of aspect clears only our own marks, never a stock icon. */
#define GUIDE_WHITE  (0xfefdfc00u | PM_LINE_ALPHA)
#define GUIDE_CORNER (0xffbf0200u | PM_CORNER_ALPHA)

static bool guide_rects(const g100d_lcd_t *lcd, const pm_window_t *rects, bool clear) {
    /* Paint crisp 1 px subtle white edges with 2 px amber L-brackets at the
     * four corners. Distinctive RGBA words let clear remove only our own marks. */
    for (unsigned i=0u; i<PM_GUIDE_RECTS; ++i) {
        const pm_window_t r = rects[i];
        if (!r.w || !r.h) continue;
        const bool horiz = i < PM_GUIDE_LEFT;
        const unsigned arm = horiz ? PM_GUIDE_ARM : PM_GUIDE_ARM - 2u;
        const unsigned line_row = i == PM_GUIDE_TOP ? 0u : r.h - 1u;
        const unsigned line_col = i == PM_GUIDE_LEFT ? 0u : r.w - 1u;
        const uint32_t offset = r.y*G100D_LCD_STRIDE + r.x;
        const uint32_t bytes = ((r.h-1u)*G100D_LCD_STRIDE + r.w)*4u;
        uint32_t *base = lcd->front + offset;
        if (lcd->current && !lcd->current(lcd->front,lcd->back)) return false;
        if (lcd->prepare) lcd->prepare(base,bytes);
        if (lcd->current && !lcd->current(lcd->front,lcd->back)) return false;
        bool dirty = false;
        for (unsigned y=0; y<r.h; ++y) {
            if ((y & 15u) == 0u && lcd->current && !lcd->current(lcd->front,lcd->back)) {
                if (dirty && lcd->publish) lcd->publish(base,bytes);
                return false;
            }
            uint32_t *p = base + y*G100D_LCD_STRIDE;
            for (unsigned x=0; x<r.w; ++x) {
                const bool corner = horiz ? (x < arm || x >= r.w - arm)
                                          : (y < arm || y >= r.h - arm);
                if (!corner && (horiz ? (y != line_row) : (x != line_col))) continue;
                const uint32_t ink = corner ? GUIDE_CORNER : GUIDE_WHITE;
                if (clear ? (p[x] == GUIDE_WHITE || p[x] == GUIDE_CORNER)
                          : !(p[x] & 255u)) {
                    p[x] = clear ? 0u : ink;
                    dirty = true;
                }
            }
        }
        if (dirty && lcd->publish) lcd->publish(base,bytes);
    }
    return !lcd->current || lcd->current(lcd->front,lcd->back);
}

/* A half-press or partial HUD redraw can wipe part of the current surface
 * without changing its address. Probe three spread-out points per outline edge. */
static bool guides_present(const g100d_lcd_t *lcd, const pm_window_t *rects) {
    for (unsigned i=0u; i<PM_GUIDE_RECTS; ++i) {
        const pm_window_t r = rects[i];
        if (!r.w || !r.h) continue;
        if (lcd->current && !lcd->current(lcd->front,lcd->back)) return false;
        const bool horiz = i < PM_GUIDE_LEFT;
        const unsigned line_row = i == PM_GUIDE_TOP ? 0u : r.h - 1u;
        const unsigned line_col = i == PM_GUIDE_LEFT ? 0u : r.w - 1u;
        for (unsigned k=1u; k<=3u; ++k) {
            const unsigned px = r.x + (horiz ? (r.w*k)/4u : line_col);
            const unsigned py = r.y + (horiz ? line_row : (r.h*k)/4u);
            const uint32_t *p = lcd->front + py*G100D_LCD_STRIDE + px;
            if (lcd->prepare) lcd->prepare(p,4u);
            if (!(*p&255u)) return false;
        }
    }
    return true;
}

void g100d_lcd_guides(const g100d_lcd_t *lcd, g100d_guide_t slots[2], pm_frame_t f, uint32_t now) {
    if (!valid_display(lcd)) return;
    const unsigned i = (uintptr_t)lcd->front > (uintptr_t)lcd->back ? 1u : 0u;
    g100d_guide_t *s = slots+i;
    pm_window_t rects[PM_GUIDE_RECTS];
    if (s->front == lcd->front && (s->frame.body != f.body || s->frame.ratio != f.ratio)) {
        if (pm_frame_guides(s->frame,rects) && !guide_rects(lcd,rects,true)) return;
        s->front = NULL;
        s->complete = false;
    }
    if (!pm_frame_guides(f,rects)) {
        s->front = NULL;
        s->complete = false;
        return;
    }
    if (s->front == lcd->front && s->complete && now-s->checked_ms < 100u &&
        guides_present(lcd,rects)) return;
    /* Invalidate the off-screen slot on swap so switching back repaints immediately. */
    slots[1u-i].complete = false;
    s->front = lcd->front;
    s->frame = f;
    s->checked_ms = now;
    s->complete = guide_rects(lcd,rects,false);
}

/* Reuse the idle menu buffer for one line of stock-style text. Only the
 * currently visible plane may be touched. Yield the entire line to Panasonic
 * if any stock icon appears there. Never restore from a stale screen copy. */
void g100d_lcd_info(const g100d_lcd_t *lcd, g100d_info_t *info, const prismanta_app_t *app,
                    uint8_t *scratch, size_t capacity) {
    const bool show = app && prismanta_info_visible(app);
    if (!valid_display(lcd)) return;
    const unsigned slot = (uintptr_t)lcd->front > (uintptr_t)lcd->back ? 1u : 0u;
    const bool ours = info->painted[slot] == lcd->front;
    if (!show && !ours) { info->last = NULL; return; }
    /* Recheck a stationary plane occasionally: stock icons can disappear
     * without a buffer swap. */
    if (show && info->last == lcd->front && app->elapsed_ms-info->checked_ms < 250u) return;
    uint32_t *mask = panel_storage.label;
    const unsigned w = PRISMANTA_INFO_WIDTH, h = PRISMANTA_INFO_HEIGHT;
    if (show && !info->cached) {
        if (!prismanta_draw_info(app, scratch, capacity)) return;
        info->width = 0u;
        for (unsigned i = 0; i < w*h; ++i) {
            mask[i] = lcd_pixel(scratch+4u*i);
            if (mask[i] && i%w >= info->width) info->width = (uint16_t)(i%w+1u);
        }
        info->cached = true;
    }
    uint32_t *base = lcd->front + PRISMANTA_INFO_Y*G100D_LCD_STRIDE + PRISMANTA_INFO_X;
    const uint32_t bytes = ((h-1u)*G100D_LCD_STRIDE+w)*4u;
    if (lcd->current && !lcd->current(lcd->front,lcd->back)) return;
    if (lcd->prepare) lcd->prepare(base,bytes);
    bool clear = show;
    for (unsigned y=0; clear && y<h; ++y) {
        for (unsigned x=0; x<info->width; ++x) {
            const uint32_t p = base[y*G100D_LCD_STRIDE+x];
            if ((p & 255u) && p != GUIDE_WHITE && p != GUIDE_CORNER &&
                !(ours && p == mask[y*w+x])) { clear = false; break; }
        }
    }
    if (lcd->current && !lcd->current(lcd->front,lcd->back)) return;
    info->last = show ? lcd->front : NULL;
    if (show) info->checked_ms = app->elapsed_ms;
    if (!clear && !ours) return;
    bool changed = false;
    for (unsigned y=0; y<h; ++y) {
        for (unsigned x=0; x<info->width; ++x) {
            const uint32_t ink = mask[y*w+x];
            if (!ink) continue;
            uint32_t *p = base + y*G100D_LCD_STRIDE+x;
            if (clear && (!(*p & 255u) || *p == GUIDE_WHITE || *p == GUIDE_CORNER)) { *p = ink; changed = true; }
            else if (!clear && *p == ink) { *p = 0; changed = true; }
        }
    }
    info->painted[slot] = clear ? lcd->front : NULL;
    if (changed && lcd->publish) lcd->publish(base,bytes);
}

/* Paint only the notification rectangle over the stock UI. A null scratch
 * restores that rectangle from the untouched stock plane. */
bool g100d_lcd_ready(const g100d_lcd_t *lcd, uint8_t *scratch, size_t capacity, uint8_t lang) {
    if (!valid_display(lcd) || (scratch && !prismanta_draw_ready(scratch, capacity, lang))) return false;
    if (lcd->current && !lcd->current(lcd->front, lcd->back)) return false;
    const uint32_t first = PRISMANTA_READY_Y * G100D_LCD_STRIDE +
                           (PRISMANTA_SIM_WIDTH - PRISMANTA_READY_WIDTH) / 2u;
    const uint32_t bytes = ((PRISMANTA_READY_HEIGHT - 1u) * G100D_LCD_STRIDE + PRISMANTA_READY_WIDTH) * 4u;
    if (!scratch && lcd->prepare) lcd->prepare(lcd->back + first, bytes);
    for (uint32_t y = 0; y < PRISMANTA_READY_HEIGHT; ++y) {
        const uint32_t start = first + y * G100D_LCD_STRIDE;
        for (uint32_t x = 0; x < PRISMANTA_READY_WIDTH; ++x)
            lcd->front[start + x] = scratch ? lcd_pixel(scratch + 4u * (y * PRISMANTA_READY_WIDTH + x))
                                           : lcd->back[start + x];
    }
    if (lcd->publish) lcd->publish(lcd->front + first, bytes);
    return !lcd->current || lcd->current(lcd->front, lcd->back);
}
