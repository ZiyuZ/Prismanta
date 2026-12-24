/* Adapted from NOVA (c) 2026 frxncyyy and contributors. See LICENSE and README.md. */
/* NOVA's M-Film canister renderer, limited to one upright label at a time.
 * Calls must be serialized. No menu state, OS services or heap required. */
#include "canister.h"
typedef unsigned int u32;
typedef unsigned short u16;
typedef unsigned char u8;
#include "label_font.h"
#include "stocks.h"
typedef struct {
    int cx8, floor_y, scale, rot, light, leader, fast;
} can_pose;
static int kern_of(const font *f, int a, int b) {
    if (!f->kp || a < 0 || b < 0)
        return 0;
    for (int i = f->ks[a]; i < f->ks[a + 1]; i++)
        if (f->kp[i].b == b)
            return f->kp[i].k;
    return 0;
}

static int g_isqrt(u32 v) {
    u32 r = 0, bit = 1u << 30;
    while (bit > v)
        bit >>= 2;
    while (bit) {
        if (v >= r + bit) {
            v -= r + bit;
            r = (r >> 1) + bit;
        } else
            r >>= 1;
        bit >>= 2;
    }
    return (int)r;
}
static const short sin_q[65] = {0,    101,  201,  301,  401,  501,  601,  700,  799,  897,  995,  1092, 1189,
                                1285, 1380, 1474, 1567, 1660, 1751, 1842, 1931, 2019, 2106, 2191, 2276, 2359,
                                2440, 2520, 2598, 2675, 2751, 2824, 2896, 2967, 3035, 3102, 3166, 3229, 3290,
                                3349, 3406, 3461, 3513, 3564, 3612, 3659, 3703, 3745, 3784, 3822, 3857, 3889,
                                3920, 3948, 3973, 3996, 4017, 4036, 4052, 4065, 4076, 4085, 4091, 4095, 4096};
static int g_sin(int a) {
    a &= 0xffff;
    int q = a >> 14, t = a & 0x3fff;
    if (q & 1)
        t = 0x4000 - t;
    int i = t >> 8, f = t & 255;
    int v = i >= 64 ? 4096 : sin_q[i] + (((sin_q[i + 1] - sin_q[i]) * f) >> 8);
    return q & 2 ? -v : v;
}
static int g_cos(int a) { return g_sin(a + 0x4000); }
static const u32 RAMP_DEF[R_COUNT][4] = {
    {0x040303, 0, 0xFFFCF6, 0},          {0x050608, 0x878F98, 0xF4F7FA, 150},
    {0x080402, 0xF4A81C, 0xFFF2D2, 185}, {0x080202, 0xDF262D, 0xFFD8D4, 150},
    {0x080302, 0xEA5D1E, 0xFFDEC9, 160}, {0x060102, 0x9C1320, 0xF6C4C8, 120},
    {0x020604, 0x13894B, 0xD0F5DF, 140}, {0x040208, 0x5A2D8A, 0xE9DCF7, 120},
    {0x020508, 0x1E77C6, 0xD5EBFF, 150}, {0x050403, 0x4C3B2E, 0xDCCAB6, 130}};
static u32 lerp_rgb(u32 a, u32 b, int t, int n) {
    u32 r = 0;
    for (int s = 0; s < 24; s += 8) {
        int ca = (a >> s) & 255, cb = (b >> s) & 255;
        r |= (u32)(ca + (cb - ca) * t / n) << s;
    }
    return r | 0xff000000u;
}
#define LV_MAX 4095
#define LV12(l) ((l) * 4095 / 255)

static u32 rc(int r, int level) {
    int lv = level <= 0 ? 0 : level >= LV_MAX ? 255 : level >> 4;
    const u32 *d = RAMP_DEF[r];
    int mid = (int)d[3];
    if (!mid)
        return lerp_rgb(d[0], d[2], lv, 255);
    if (lv <= mid)
        return lerp_rgb(d[0], d[1], lv, mid);
    return lerp_rgb(d[1], d[2], lv - mid, 255 - mid);
}
static inline int clampi(int v, int lo, int hi) { return v < lo ? lo : v > hi ? hi : v; }
static inline int lit(int lv, int light) { return (lv * light) >> 8; }
static inline u32 mix2(u32 a, u32 b, int f) /* a -> b by f/256 */
{
    u32 rb = (((a & 0xff00ffu) * (u32)(256 - f) + (b & 0xff00ffu) * (u32)f) >> 8) & 0xff00ffu;
    u32 g = (((a & 0xff00u) * (u32)(256 - f) + (b & 0xff00u) * (u32)f) >> 8) & 0xff00u;
    return 0xff000000u | rb | g;
}
/* ---- geometry (full size, px) ---- */
#define R 50
#define RC 53
#define RS 19
#define HB 150
#define TB 9
#define BB 8
#define HS 12
#define TILT 56
#define TW 320
#define TH HB
#define U_FRONT (TW / 2)
/* All poses are upright with rotation zero. Only the central half of the
 * cylinder is visible. Leave a wide guard band for bilinear filtering. */
#define TEX_MARGIN 48
#define TEX_WIDTH (TW - 2 * TEX_MARGIN)
#define U_LIP (U_FRONT + TW * 82 / 360)
#define NPROF 256

typedef struct {
    u16 pal[16];
    int npal, gloss, leader_ramp, leader_lv;
    u8 tex[TEX_WIDTH * TH / 2];
} slot;
static slot label;
#ifdef PM_STUDIO_LABEL_AA
static slot *const cur = &label;
/* Desktop only. Keep glyph ink and 4-bit coverage separate until lighting
 * has been applied. The camera's 16-entry palette cannot store all blends. */
static u8 glyph_ink[TW * TH];
#else
/* One menu shows at most five labels. Keep their procedural textures across
 * row bands. The keys are zero-initialized separately from raw workspace. */
#if defined(__arm__)
__attribute__((section(".osd"), aligned(64)))
#endif
static slot other_labels[4];
static slot *cur;
static const filmspec *label_keys[5];
static unsigned next_label;
#endif
static inline int tget(const slot *c, int u, int v) {
    if (u < TEX_MARGIN || u >= TW - TEX_MARGIN) return 0;
    int i = (u - TEX_MARGIN) * TH + v;
    u8 b = c->tex[i >> 1];
    return (i & 1) ? b >> 4 : b & 15;
}
static inline void tset(slot *c, int u, int v, int k) {
    if (u < TEX_MARGIN || u >= TW - TEX_MARGIN) return;
    int i = (u - TEX_MARGIN) * TH + v;
#ifdef PM_STUDIO_LABEL_AA
    glyph_ink[u * TH + v] = 0;
#endif
    u8 *b = &c->tex[i >> 1];
    *b = (u8)((i & 1) ? ((*b & 15) | k << 4) : ((*b & 0xf0) | k));
}
static int pal_find(slot *c, int ramp, int lv) {
    int best = 0, bd = 1 << 30;
    for (int i = 0; i < c->npal; i++) {
        int r = c->pal[i] >> 12, l = c->pal[i] & 0xfff,
            d = (l > lv ? l - lv : lv - l) + (r != ramp ? 3000 : 0);
        if (d < bd) {
            bd = d;
            best = i;
        }
    }
    if (bd <= 24)
        return best;
    if (c->npal < 16) {
        c->pal[c->npal] = (u16)(ramp << 12 | lv);
        return c->npal++;
    }
    return best;
}
static int ink(int ramp, int level) { return pal_find(cur, ramp, LV12(level)); }
static inline int wrap_u(int u) { return u < 0 ? u + TW : u >= TW ? u - TW : u; }
static void tex_put(int u, int v, int k, int cov) {
    if (cov <= 0 || v < 0 || v >= TH)
        return;
    u = wrap_u(u);
#ifdef PM_STUDIO_LABEL_AA
    glyph_ink[u * TH + v] = (u8)((k << 4) | cov);
#else
    if (cov >= 14) {
        tset(cur, u, v, k);
        return;
    }
    int q = cov < 6 ? 4 : cov < 10 ? 8 : 12; /* three steps between the two inks */
    int t = tget(cur, u, v);
    if (t == k)
        return;
    int rt = cur->pal[t] >> 12, lt = cur->pal[t] & 0xfff, rk = cur->pal[k] >> 12, lk = cur->pal[k] & 0xfff;
    int lv = lt + (lk - lt) * q / 15, r = rt == rk ? rt : (q >= 8 ? rk : rt);
    tset(cur, u, v, pal_find(cur, r, lv));
#endif
}
static void tex_rect(int u, int v, int w, int h, int k) {
    if (v < 0) {
        h += v;
        v = 0;
    }
    if (v + h > TH)
        h = TH - v;
    for (int i = u; i < u + w && h > 0; i++) {
        int uu = wrap_u(i);
        for (int j = 0; j < h; j++)
            tset(cur, uu, v + j, k);
    }
}
static const glyph *gl(const font *f, char ch, int *gi) {
    for (int i = 0; i < f->n; i++)
        if (f->cp[i] == (u8)ch) {
            *gi = i;
            return &f->g[i];
        }
    *gi = -1;
    return 0;
}
static void tex_glyph(const font *f, const glyph *g, int u, int v, int k, int vertical) {
    const u8 *p = asset_blob + g->off;
    int col = 0, row = 0, oy = g->by - f->ascent;
    while (row < g->h) {
        int b = *p++, run, val;
        if (b & 0x80) {
            run = (b & 0x7f) + 1;
            val = 0;
        } else {
            run = (b >> 4) + 1;
            val = b & 15;
        }
        while (run--) {
            if (val) {
                int gx = g->bx + col, gy = oy + row;
                if (vertical)
                    tex_put(u + gy, v - gx, k, val);
                else
                    tex_put(u + gx, v + gy, k, val);
            }
            if (++col == g->w) {
                col = 0;
                row++;
            }
        }
    }
}
static int tw(const font *f, const char *s, int track) {
    int pen = 0, prev = -1;
    while (*s) {
        int i;
        const glyph *g = gl(f, *s++, &i);
        if (!g)
            continue;
        if (prev >= 0)
            pen += track + kern_of(f, prev, i);
        pen += g->adv16;
        prev = i;
    }
    return (pen + 8) >> 4;
}
static int tex_text(const font *f, int u, int base, const char *s, int k, int track, int align) {
    int w = tw(f, s, track), pen = (u - (align + 1) * w / 2) * 16;
    for (const char *q = s; *q; q++) {
        int gi;
        const glyph *g = gl(f, *q, &gi);
        if (!g)
            continue;
        tex_glyph(f, g, (pen + 8) >> 4, base, k, 0);
        pen += g->adv16 + track;
    }
    return w;
}
static void tex_vtext(const font *f, int u, int v, const char *s, int k, int track) {
    int w = tw(f, s, track), pen = (v + w / 2) * 16;
    for (const char *q = s; *q; q++) {
        int gi;
        const glyph *g = gl(f, *q, &gi);
        if (!g)
            continue;
        tex_glyph(f, g, u, (pen + 8) >> 4, k, 1);
        pen -= g->adv16 + track;
    }
}
static void tex_dx(int u, int v, int iso, int steel, int paint) {
    static const int isos[] = {25, 50, 64, 100, 125, 160, 200, 400, 800, 1600, 3200};
    int code = 0;
    for (int i = 0; i < 11; i++)
        if (isos[i] == iso)
            code = i + 3;
    int row1 = 1 | (code << 1), row2 = 1 | (5 << 1) | 0x20;
    for (int i = 0; i < 6; i++) {
        tex_rect(u + i * 7, v, 6, 8, (row1 >> i) & 1 ? steel : paint);
        tex_rect(u + i * 7, v + 9, 6, 8, (row2 >> i) & 1 ? steel : paint);
    }
}
static void tex_barcode(int u, int v, int h, const char *seed, int k) {
    u32 x = 2166136261u;
    for (const char *s = seed; *s; s++)
        x = (x ^ (u8)*s) * 16777619u;
    int pos = u;
    for (int i = 0; i < 18; i++) {
        x = x * 1103515245u + 12345u;
        int bar = 1 + (int)((x >> 16) % 2), gap = 1 + (int)((x >> 20) % 2),
            hh = (i == 0 || i == 9 || i == 17) ? h + 3 : h;
        tex_rect(pos, v, bar, hh, k);
        pos += bar + gap;
    }
}
static void paint_common(int text, int iso, const char *process, const char *seed) {
    int steel = ink(R_METAL, 205), black = ink(R_GRAY, 16), felt = ink(R_GRAY, 9);
    tex_rect(U_LIP - 5, 0, 10, TH, felt);
    tex_rect(U_LIP - 7, 0, 2, TH, steel);
    tex_rect(U_LIP + 5, 0, 2, TH, steel);
    int u_dx = U_LIP + 22;
    tex_rect(u_dx - 3, TH / 2 - 12, 48, 24, black);
    tex_dx(u_dx, TH / 2 - 9, iso, steel, black);
    tex_text(&F_LSM, u_dx + 21, TH / 2 - 20, "135-36", text, 16, 0);
    tex_barcode(U_LIP + 76, TH - 52, 26, seed, text);
    char b[32];
    const char *pp = "PROCESS ";
    int n = 0;
    while (pp[n]) {
        b[n] = pp[n];
        n++;
    }
    for (int i = 0; process[i] && n < 30; i++)
        b[n++] = process[i];
    b[n] = 0;
    tex_vtext(&F_LSM, 64, TH / 2, b, text, 16);
}
static void tex_text_fit(const font *f, int u, int base, const char *s, int k, int track) {
    while (track > -32 && tw(f, s, track) > 108)
        track -= 4;
    tex_text(f, u, base, s, k, track, 0);
}
static int linkpair(const unsigned char *p) { return ink(p[0] < R_COUNT ? p[0] : R_GRAY, p[1]); }
static void paint_parts(const filmspec *l, const char *process, int iso, const char *seed) {
    const int u = U_FRONT - 4;
    int bg = linkpair(l->ink[0]), band = linkpair(l->ink[1]), acc = linkpair(l->ink[2]),
        txt = linkpair(l->ink[3]), num = linkpair(l->ink[4]);
    char bottom[40];
    int n = 0;
    if (l->sub[0]) {
        for (int i = 0; l->sub[i] && n < 24; i++)
            bottom[n++] = l->sub[i];
        bottom[n++] = ' ';
        bottom[n++] = ' ';
    }
    for (const char *q = "135-36"; *q; q++)
        bottom[n++] = *q;
    bottom[n] = 0;
    tex_rect(0, 0, TW, TH, bg);
    const font *word = tw(&F_LNAME, l->word, -32) <= 108 ? &F_LNAME : &F_LSM;
    switch (l->style) {
    case LS_CAP:
        tex_rect(0, 0, TW, 24, band);
        tex_rect(0, 24, TW, 4, acc);
        tex_text_fit(&F_LSM, u, 17, l->top, acc, 24);
        tex_text_fit(word, u, 58, l->word, txt, 40);
        tex_text(&F_LBIG, u, 112, l->num, num, 0, 0);
        tex_rect(0, 120, TW, 3, acc);
        tex_rect(0, 125, TW, 9, band);
        tex_text_fit(&F_LSM, u, 147, bottom, txt, 16);
        break;
    case LS_STRIPES:
        tex_rect(0, 6, TW, 5, acc);
        tex_rect(0, TH - 11, TW, 5, acc);
        tex_text_fit(&F_LSM, u, 30, l->top, acc, 24);
        tex_text_fit(word, u, 60, l->word, txt, 40);
        tex_text(&F_LBIG, u, 116, l->num, num, 0, 0);
        tex_text_fit(&F_LSM, u, 133, bottom, txt, 16);
        break;
    default:
        tex_rect(0, 36, TW, 34, band);
        tex_text_fit(&F_LSM, u, 26, l->top, acc, 40);
        tex_text_fit(word, u, 63, l->word, txt, 48);
        tex_text(&F_LBIG, u, 122, l->num, num, 0, 0);
        tex_text_fit(&F_LSM, u, 140, bottom, num, 16);
        break;
    }
    paint_common(txt, iso, process, seed);
    if (l->leader) {
        cur->leader_ramp = R_GRAY;
        cur->leader_lv = LV12(l->leader);
    }
}
/* the eight films M-Film paints by hand (fos_film.c paint_label), verbatim */
static void paint_builtin(int which, const char *process, int iso, const char *seed) {
    const int u = U_FRONT - 4;
    const char *exp = "135-36";
    switch (which) {
    case 1: {
        int cream = ink(R_GRAY, 226), yel = ink(R_AMBER, 188), org = ink(R_ORANGE, 160),
            red = ink(R_RED, 150), blk = ink(R_GRAY, 22);
        tex_rect(0, 0, TW, TH, cream);
        tex_rect(0, 0, TW, 24, yel);
        tex_rect(0, 24, TW, 4, org);
        tex_text(&F_LSM, u, 17, "KODAK PROFESSIONAL", red, 24, 0);
        tex_text(&F_LNAME, u, 58, "PORTRA", blk, 40, 0);
        tex_text(&F_LBIG, u, 112, "400", blk, 0, 0);
        tex_rect(0, 120, TW, 3, org);
        tex_rect(0, 125, TW, 9, yel);
        tex_text(&F_LSM, u, 147, exp, blk, 16, 0);
        tex_vtext(&F_LNAME, u - 62, 76, "KODAK", red, 24);
        paint_common(blk, iso, process, seed);
        break;
    }
    case 2: {
        int blk = ink(R_GRAY, 20), red = ink(R_RED, 150), wht = ink(R_GRAY, 238);
        tex_rect(0, 0, TW, TH, blk);
        tex_rect(0, 10, TW, 3, red);
        tex_rect(0, TH - 13, TW, 3, red);
        tex_text(&F_LNAME, u, 44, "CINESTILL", wht, 24, 0);
        int w = tw(&F_LBIG, "800T", 0), x0 = u - w / 2, w8 = tex_text(&F_LBIG, x0, 104, "800", wht, 0, -1);
        tex_text(&F_LBIG, x0 + w8, 104, "T", red, 0, -1);
        tex_text(&F_LSM, u, 124, "TUNGSTEN 3200K", red, 24, 0);
        tex_text(&F_LSM, u, 139, exp, wht, 16, 0);
        paint_common(wht, iso, process, seed);
        break;
    }
    case 3: {
        int crim = ink(R_CRIMSON, 128), yel = ink(R_AMBER, 188), wht = ink(R_GRAY, 240);
        tex_rect(0, 0, TW, TH, crim);
        tex_rect(0, 6, TW, 5, yel);
        tex_rect(0, TH - 11, TW, 5, yel);
        tex_text(&F_LSM, u, 30, "KODAK PROFESSIONAL", yel, 24, 0);
        tex_text(&F_LNAME, u, 60, "EKTAR", wht, 48, 0);
        tex_text(&F_LBIG, u, 116, "100", yel, 0, 0);
        tex_text(&F_LSM, u, 132, exp, wht, 16, 0);
        paint_common(wht, iso, process, seed);
        break;
    }
    case 4: {
        int yel = ink(R_AMBER, 190), red = ink(R_RED, 148), blk = ink(R_GRAY, 22), wht = ink(R_GRAY, 240);
        tex_rect(0, 0, TW, TH, yel);
        tex_rect(0, 36, TW, 32, red);
        tex_text(&F_LSM, u, 24, "KODAK", red, 48, 0);
        tex_text(&F_LNAME, u, 62, "GOLD", wht, 56, 0);
        tex_text(&F_LBIG, u, 122, "200", blk, 0, 0);
        tex_text(&F_LSM, u, 140, exp, blk, 16, 0);
        tex_vtext(&F_LSM, u - 60, 96, "COLOR", red, 24);
        paint_common(blk, iso, process, seed);
        break;
    }
    case 5: {
        int grn = ink(R_GREEN, 140), wht = ink(R_GRAY, 240), red = ink(R_RED, 150), dk = ink(R_GREEN, 70);
        tex_rect(0, 0, TW, TH, grn);
        tex_rect(0, 72, TW, 52, dk);
        tex_rect(0, 124, TW, 3, red);
        tex_text(&F_LSM, u, 24, "FUJIFILM", wht, 48, 0);
        tex_text(&F_LNAME, u, 58, "SUPERIA", wht, 24, 0);
        tex_text(&F_LBIG, u, 118, "400", wht, 0, 0);
        tex_text(&F_LSM, u, 142, exp, wht, 16, 0);
        paint_common(wht, iso, process, seed);
        break;
    }
    case 6: {
        int vio = ink(R_VIOLET, 118), wht = ink(R_GRAY, 240), lil = ink(R_VIOLET, 225);
        tex_rect(0, 0, TW, TH, vio);
        tex_rect(0, 0, TW, 6, lil);
        tex_rect(0, TH - 6, TW, 6, lil);
        tex_text(&F_LSM, u, 28, "FUJICHROME", wht, 32, 0);
        tex_text(&F_LNAME, u, 58, "VELVIA", wht, 40, 0);
        tex_text(&F_LBIG, u, 116, "50", lil, 0, 0);
        tex_text(&F_LSM, u, 134, "RVP 50  ", wht, 24, 0);
        paint_common(wht, iso, process, seed);
        cur->leader_lv = LV12(70);
        break;
    }
    case 7: {
        int wht = ink(R_GRAY, 236), blk = ink(R_GRAY, 20), blu = ink(R_BLUE, 160);
        tex_rect(0, 0, TW, TH, wht);
        tex_rect(0, 40, TW, 76, blk);
        tex_rect(0, 116, TW, 3, blu);
        tex_text(&F_LNAME, u, 32, "ILFORD", blk, 48, 0);
        tex_text(&F_LBIG, u, 92, "HP5", wht, 0, 0);
        tex_text(&F_LSM, u, 108, "PLUS", blu, 64, 0);
        tex_text(&F_LNAME, u - 16, 142, "400", blk, 24, 0);
        tex_text(&F_LSM, u + 30, 141, exp, blk, 0, 0);
        paint_common(blk, iso, process, seed);
        cur->leader_ramp = R_GRAY;
        cur->leader_lv = LV12(52);
        break;
    }
    case 8: {
        int blk = ink(R_GRAY, 18), yel = ink(R_AMBER, 190), wht = ink(R_GRAY, 238), red = ink(R_RED, 150);
        tex_rect(0, 0, TW, TH, blk);
        tex_rect(0, 14, TW, 50, yel);
        tex_text(&F_LSM, u, 30, "KODAK", blk, 48, 0);
        tex_text(&F_LNAME, u, 56, "TRI-X", blk, 40, 0);
        tex_text(&F_LBIG, u, 120, "400", wht, 0, 0);
        tex_text(&F_LSM, u - 30, 138, "TX", red, 16, 0);
        tex_text(&F_LSM, u + 14, 138, exp, wht, 16, 0);
        paint_common(wht, iso, process, seed);
        cur->leader_ramp = R_GRAY;
        cur->leader_lv = LV12(48);
        break;
    }
    }
}
/* ---- drawing ---- */
typedef struct {
    short body, u, uf, cov, metal, spool, ex, sx;
    int ex2, sx2, gain, offs, top8, cap8, sp_top8, sp_bot8;
} can_col;
#define MAX_COLS 106
static can_col cols[MAX_COLS];
typedef struct {
    int s, r8, rc8, rs8, cx8, e_c, e_s, tb8, hb8, bb8, hs8, yc8, xl, xr, x0, x1;
} can_geo;
static int arc8(int dx8, int r8) {
    int q = r8 * r8 - dx8 * dx8;
    if (q <= 0)
        return 0;
    return g_isqrt((u32)q >> 8) * 16 * TILT / 256;
}
#define PROF(d, inv) clampi(((d) * (inv)) >> 16, 0, NPROF - 1)
static int prepare(const slot *c, const can_pose *p, can_geo *g, int cx0, int cx1) {
    int s = p->scale;
    if (s <= 0)
        return 0;
    g->s = s;
    g->r8 = R * s;
    g->rc8 = RC * s;
    g->rs8 = RS * s;
    g->cx8 = p->cx8;
    g->e_c = g->rc8 * TILT / 256;
    g->e_s = g->rs8 * TILT / 256;
    g->tb8 = TB * s;
    g->hb8 = HB * s;
    g->bb8 = BB * s;
    g->hs8 = HS * s;
    g->yc8 = p->floor_y * 256 - (g->e_c + g->tb8 + g->hb8 + g->bb8);
    g->xl = (g->cx8 - g->rc8) >> 8;
    g->xr = (g->cx8 + g->rc8 + 255) >> 8;
    if (g->xr - g->xl > MAX_COLS)
        return 0;
    g->x0 = clampi(g->xl, cx0, cx1);
    g->x1 = clampi(g->xr, cx0, cx1);
    int inv_pb = (NPROF << 16) / (2 * g->r8), inv_pc = (NPROF << 16) / (2 * g->rc8),
        inv_ps = (NPROF << 16) / (2 * g->rs8);
    int inv_ec = (1 << 28) / g->rc8, inv_es = (1 << 28) / g->rs8, fade = p->light, gloss = c ? c->gloss : 220;
    for (int x = g->x0; x < g->x1; x++) {
        can_col *k = &cols[x - g->xl];
        int dx8 = x * 256 + 128 - g->cx8, adx = dx8 < 0 ? -dx8 : dx8;
        k->body = adx < g->r8;
        int pi = k->body ? PROF(dx8 + g->r8, inv_pb) : PROF(dx8 + g->rc8, inv_pc);
        int tex_pos = ((prof_ang[pi] + p->rot) & 0xffff) * TW + U_FRONT * 65536;
        k->u = (short)wrap_u(tex_pos >> 16);
        k->uf = (short)((tex_pos >> 8) & 0xff);
        k->cov = (short)clampi(128 + (g->rc8 - adx), 0, 256);
        k->metal = (short)lit(prof_metal[PROF(dx8 + g->rc8, inv_pc)], fade);
        int arc_c = arc8(dx8, g->rc8);
        k->top8 = g->yc8 + arc_c;
        k->cap8 = g->yc8 - arc_c - 512;
        k->ex = (short)clampi((dx8 * inv_ec) >> 16, -8192, 8192);
        k->sx = (short)clampi((clampi(dx8, -4 * g->rs8, 4 * g->rs8) * inv_es) >> 16, -16384, 16384);
        k->ex2 = k->ex * k->ex;
        k->sx2 = k->sx * k->sx;
        if (adx < g->rs8) {
            int arc_s = arc8(dx8, g->rs8);
            k->spool = (short)lit(prof_dark[PROF(dx8 + g->rs8, inv_ps)], fade);
            k->sp_top8 = g->yc8 - g->hs8 + arc_s;
            k->sp_bot8 = g->yc8 + arc_s;
            if (g->yc8 - g->hs8 - arc_s - 256 < k->cap8)
                k->cap8 = g->yc8 - g->hs8 - arc_s - 256;
        } else
            k->spool = -1;
        int sp = (prof_spec[pi] * gloss) >> 8;
        k->gain = ((prof_light[pi] * (256 - sp)) >> 8) * fade;
        k->offs = (sp * LV_MAX * fade) >> 16;
    }
    return 1;
}

static u8 *target;
static int stride;
static int first_row;
static inline void put(int x, int y, u32 color, int cov) {
    if (cov <= 0)
        return;
    u8 *p = target + 4 * ((y - first_row) * stride + x);
    u32 a = cov >= 255 ? 255u : (u32)cov;
    for (int i = 0; i < 4; i++) {
        u32 source = i == 3 ? 255u : (color >> (16 - i * 8)) & 255u;
        p[i] = (u8)((source * a + 127u) / 255u + ((u32)p[i] * (255u - a) + 127u) / 255u);
    }
}
static void draw_leader(const slot *c, const can_pose *p, int y_body_top, int s, int cx0, int cx1, int cy0,
                        int cy1) {
    int lip = (U_LIP - U_FRONT) * 65536 / TW - p->rot, sn = g_sin(lip);
    if (sn < 900)
        return;
    int len = (70 * s >> 8) * p->leader / 256 * sn / 4096, tongue = 50 * s / 256 * sn / 4096;
    if (len < 4)
        return;
    int x0 = (p->cx8 >> 8) + (R * s / 256) * sn / 4096 - 3 * s / 256, fw8 = 112 * s,
        mid8 = y_body_top * 256 + HB * s / 2;
    int full = len - tongue > len * 28 / 100 ? len - tongue : len * 28 / 100, curve = 12 * s / 256 + 1;
    int perf_w = clampi(8 * s / 256, 2, 20), pitch = clampi(15 * s / 256, 4, 40), end_r = 9 * s / 256 + 1,
        ramp = c->leader_ramp, inv_len = 65536 / len;
    int xa = clampi(x0, cx0, cx1), xb = clampi(x0 + len, cx0, cx1);
    for (int x = xa; x < xb; x++) {
        int t = x - x0, depth = (t * inv_len) >> 8, hw8 = (fw8 / 2) * (256 - depth * 40 / 256) >> 8,
            cy8 = mid8 - depth * s / 64, top8 = cy8 - hw8, bot8 = cy8 + hw8;
        if (t > full) {
            int k = t - full, f = k >= curve ? 4096 : (4096 - g_cos(k * 32768 / curve)) / 2;
            top8 = cy8 - hw8 + ((hw8 * f) >> 12);
            int rem = len - t;
            if (rem < end_r) {
                int dy = g_isqrt((u32)(end_r * end_r - (end_r - rem) * (end_r - rem))) * 256,
                    c8 = (top8 + bot8) / 2;
                if (top8 < c8 - dy)
                    top8 = c8 - dy;
                if (bot8 > c8 + dy)
                    bot8 = c8 + dy;
            }
        }
        if (bot8 <= top8)
            continue;
        int ph = (t + pitch / 2) % pitch, perf_col = ph < perf_w && t > 2;
        int along = 3000 + 1100 * g_sin(depth * 128 + 0x2000) / 4096 - (t < 3 ? 1400 : 0),
            lv_along = lit(c->leader_lv, along * 256 / 4096), sheen_k = (LV_MAX - lv_along) * 60;
        int ya = clampi(top8 >> 8, cy0, cy1), yb = clampi((bot8 >> 8) + 1, cy0, cy1);
        int dv = 4096 * 256 / (2 * hw8 > 0 ? 2 * hw8 : 1), v = ((ya * 256 + 128 - (cy8 - hw8)) * dv) >> 8;
        int h1 = perf_col && t <= full ? 300 : 1 << 20, h2 = perf_col ? 3316 : 1 << 20;
        for (int y = ya; y < yb; y++, v += dv) {
            int yc = y * 256 + 128,
                cov = clampi(128 + (yc - top8), 0, 256) * clampi(128 + (bot8 - yc), 0, 256) >> 8;
            if (cov <= 0)
                continue;
            if ((unsigned)(v - h1) < 480 || (unsigned)(v - h2) < 480)
                continue;
            int sheen = 4096 - (v > 1300 ? v - 1300 : 1300 - v) * 5,
                lv = lv_along + (sheen > 0 ? (sheen * sheen_k) >> 20 : 0);
            put(x, y, rc(ramp, lit(lv, p->light)), cov);
        }
    }
}
static void draw_cap(const can_geo *g, int rot, int fade, int cy0, int cy1) {
    int ya = clampi(((g->yc8 - g->hs8 - g->e_s) >> 8) - 2, cy0, cy1),
        yb = clampi(((g->yc8 + g->e_c) >> 8) + 2, ya, cy1);
    if (yb - ya > 64)
        yb = ya + 64;
    if (yb <= ya)
        return;
    static struct {
        int ey2, sy, sy2, rim, disc, inv;
    } rows[64];
    int ec = g->e_c ? g->e_c : 1, es = g->e_s ? g->e_s : 1, inv_e = (1 << 28) / ec, inv_s = (1 << 28) / es;
    for (int y = ya; y < yb; y++) {
        int yc = y * 256 + 128, j = y - ya, ey = (clampi(yc - g->yc8, -4 * ec, 4 * ec) * inv_e) >> 16,
            sy = (clampi(yc - (g->yc8 - g->hs8), -4 * es, 4 * es) * inv_s) >> 16;
        rows[j].ey2 = ey * ey;
        rows[j].sy = sy;
        rows[j].sy2 = sy * sy;
        rows[j].rim = LV12(150) - ey * LV12(60) / 4096;
        rows[j].disc = LV12(96) - ey * LV12(22) / 4096;
        int gy = 2 * (ey < 0 ? -ey : ey) * 256 / ec;
        rows[j].inv = (1 << 24) / (gy > 64 ? gy : 64);
    }
    int cs = g_cos(rot * 2), sn = g_sin(rot * 2);
    for (int x = g->x0; x < g->x1; x++) {
        const can_col *k = &cols[x - g->xl];
        if (k->cov <= 0)
            continue;
        int gx = 2 * (k->ex < 0 ? -k->ex : k->ex) * 256 / g->rc8, inv_x = (1 << 24) / (gx > 64 ? gx : 64);
        int y0 = clampi(k->cap8 >> 8, ya, yb), rim_x = k->ex * LV12(40) / 4096,
            disc_x = k->ex * LV12(30) / 4096;
        int spool_top = LV12(34) - k->sx * LV12(14) / 4096, slot_x = cs * k->sx;
        for (int y = y0; y < yb; y++) {
            int yc = y * 256 + 128, j = y - ya;
            if (yc >= k->top8)
                break;
            int rho2 = (k->ex2 + rows[j].ey2) >> 12;
            if (rho2 > 4096 + 400)
                continue;
            int inv = rows[j].inv < inv_x ? rows[j].inv : inv_x, cov = 128 + (((4096 - rho2) * inv) >> 16);
            if (cov <= 0)
                continue;
            if (cov > 256)
                cov = 256;
            if (k->cov < 256)
                cov = cov * k->cov >> 8;
            int ramp = R_METAL, lv, srho2 = (k->sx2 + rows[j].sy2) >> 12;
            if (srho2 <= 4096) {
                ramp = R_GRAY;
                int along = (slot_x + sn * rows[j].sy) >> 12,
                    sl = along > -1000 && along < 1000 && srho2 < 3000;
                lv = sl ? LV12(8) : srho2 > 3300 ? LV12(48) : spool_top;
                lv = clampi(lit(lv, fade), 0, LV_MAX);
            } else if (k->spool >= 0 && yc >= k->sp_top8 && yc < k->sp_bot8) {
                ramp = R_GRAY;
                lv = k->spool;
            } else {
                lv = rho2 > 3250 ? rows[j].rim - rim_x - (rho2 > 3900 ? LV12(40) : 0)
                                 : (srho2 < 4096 * 5 / 3 ? LV12(60) : rows[j].disc - disc_x);
                lv = clampi(lit(lv, fade), 0, LV_MAX);
            }
            put(x, y, rc(ramp, lv), cov);
        }
    }
}
static inline int row_at(int edge8, int a) { return (edge8 + a - 128 + 255) >> 8; }
/* this column's colour for every palette entry under its light */
static void col_colours(const slot *c, const can_col *k, u32 *out) {
    for (int i = 0; i < c->npal; i++) {
        int r = c->pal[i] >> 12, lv = (((c->pal[i] & 0xfff) * k->gain) >> 16) + k->offs;
        out[i] = rc(r, lv);
    }
}
static inline u32 label_colour(const slot *c, const u32 *col, int u, int v) {
    u32 base = col[tget(c, u, v)];
#ifdef PM_STUDIO_LABEL_AA
    int glyph_pixel = glyph_ink[u * TH + v];
    if (glyph_pixel)
        return mix2(base, col[glyph_pixel >> 4], ((glyph_pixel & 15) * 256 + 7) / 15);
#endif
    return base;
}
static void draw_body(const slot *c, const can_geo *g, const can_pose *p, int cy0, int cy1) {
    int ds = 65536 / g->s, band_t = g->tb8, body_b = g->tb8 + g->hb8, band_b = body_b + g->bb8,
        fade = p->light;
    int step_t = 65536 / (band_t ? band_t : 1), step_b = 65536 / (g->bb8 ? g->bb8 : 1);
    int lip_hi = lit(LV12(40), fade), groove = lit(LV12(70), fade), ridge = lit(LV12(30), fade),
        filter = !p->fast;
    for (int x = g->x0; x < g->x1; x++) {
        const can_col *k = &cols[x - g->xl];
        if (k->cov <= 0)
            continue;
        int ya = clampi(row_at(k->top8, 0), cy0, cy1), yb = clampi(row_at(k->top8, band_t), cy0, cy1),
            yc_ = clampi(row_at(k->top8, body_b), cy0, cy1), yd = clampi(row_at(k->top8, band_b), cy0, cy1),
            y;
        int f = ((ya * 256 + 128 - k->top8) * step_t) >> 8;
        for (y = ya; y < yb; y++, f += step_t) {
            int lv = k->metal + (f < 70 ? lip_hi : 0) - (f > 210 ? groove : 0);
            put(x, y, rc(R_METAL, clampi(lv, 0, LV_MAX)), k->cov);
        }
        if (k->body && yb < yc_ && c) {
            u32 col[16];
            col_colours(c, k, col);
            int u0 = k->u, u1 = k->u + 1 < TW ? k->u + 1 : 0, uf = k->uf;
            int v8 = ((yb * 256 + 128 - k->top8 - band_t) * ds) >> 8, ye = yc_;
            if (v8 < 0)
                v8 = 0;
            if (((v8 + (ye - yb - 1) * ds) >> 8) >= TH)
                ye = yb + ((TH * 256 - 1 - v8) / ds) + 1;
            for (y = yb; y < ye; y++, v8 += ds) {
                int v = v8 >> 8;
                if (v >= TH)
                    v = TH - 1;
                u32 cc = label_colour(c, col, u0, v);
                if (filter && uf) {
                    u32 next = label_colour(c, col, u1, v);
                    if (next != cc)
                        cc = mix2(cc, next, uf);
                }
                put(x, y, cc, k->cov);
            }
        }
        int rel = yc_ * 256 + 128 - k->top8;
        f = ((rel - body_b) * step_b) >> 8;
        for (y = yc_; y < yd; y++, rel += 256, f += step_b) {
            int lv = k->metal - (f < 50 ? groove : 0) + (f > 140 && f < 200 ? ridge : 0), cov = k->cov,
                below = rel - (band_b - 256);
            if (below > 0)
                cov = cov * (256 - below) >> 8;
            put(x, y, rc(R_METAL, clampi(lv, 0, LV_MAX)), cov);
        }
    }
}

static const filmspec *lookup(const char *record) {
    for (unsigned i = 0; i < sizeof(filmdb) / sizeof(filmdb[0]); i++) {
        const char *a = record, *b = filmdb[i].record;
        while (*a && *a == *b) {
            ++a;
            ++b;
        }
        if (*a == *b)
            return &filmdb[i];
    }
    return &SPEC_CARD;
}
static void prepare_label(const filmspec *s) {
#ifndef PM_STUDIO_LABEL_AA
    unsigned index = 0;
    while (index < 5 && label_keys[index] != s) ++index;
    const int miss = index == 5;
    if (miss) {
        index = next_label;
        next_label = (next_label + 1u) % 5u;
    }
    cur = index ? &other_labels[index - 1u] : &label;
    if (!miss) return;
    label_keys[index] = s;
#endif
    cur->npal = 0;
    cur->gloss = 220;
    cur->leader_ramp = R_LEADER;
    cur->leader_lv = LV12(120);
#ifdef PM_STUDIO_LABEL_AA
    for (unsigned i = 0; i < sizeof(glyph_ink); ++i)
        glyph_ink[i] = 0;
#endif
    for (unsigned i = 0; i < sizeof(cur->tex); ++i)
        cur->tex[i] = 0;
    if (s->painter)
        paint_builtin(s->painter, s->process, s->iso, s->name);
    else
        paint_parts(s, s->process, s->iso, s->name);
}

static int draw_rows(const char *record, unsigned char *rgba, int width, int height,
                     int x, int y, int large, int first, int end, int compact) {
    const int w = large ? 172 : 65, h = large ? 196 : 75;
    if (first < 0 || first >= end || end > height)
        return -1;
    if (!record || !rgba || x < 0 || y < 0 || width < w || height < h || width > 8192 || height > 8192 ||
        x > width - w || y > height - h)
        return -1;
    const filmspec *s = lookup(record);
    const int top = first > y ? first : y, bottom = end < y + h ? end : y + h;
    if (top >= bottom)
        return s == &SPEC_CARD ? 0 : 1;
    first_row = first;
    prepare_label(s);
    target = rgba;
    stride = width;
    can_pose pose = {(x + (large ? 55 : 22)) * 256, y + (large ? 194 : 74), large ? 256 : 98, 0, 256, 256, 0};
    if (compact && !large)
        pose = (can_pose){(x + 23) * 256, y + 65, 86, 0, 256, 256, 0};
    can_geo g;
    if (!prepare(cur, &pose, &g, x, x + w))
        return -1;
    draw_leader(cur, &pose, (g.yc8 + g.tb8) >> 8, g.s, x, x + w, top, bottom);
    draw_cap(&g, pose.rot, pose.light, top, bottom);
    draw_body(cur, &g, &pose, top, bottom);
    target = 0;
    return s == &SPEC_CARD ? 0 : 1;
}

int pm_film_draw(const char *record, unsigned char *rgba, int width, int height, int x, int y, int large) {
    return draw_rows(record, rgba, width, height, x, y, large, 0, height, 0);
}
int pm_film_draw_rows(const char *record, unsigned char *rgba, int width, int height,
                      int x, int y, int large, int first, int end) {
    return draw_rows(record, rgba, width, height, x, y, large, first, end, 0);
}
int pm_film_draw_shelf_rows(const char *record, unsigned char *rgba, int width, int height,
                            int x, int y, int first, int end) {
    return draw_rows(record, rgba, width, height, x, y, 0, first, end, 1);
}
