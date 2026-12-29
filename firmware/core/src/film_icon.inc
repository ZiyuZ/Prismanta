/* The catalog key identifies a recipe, not necessarily the text on its
 * packaging. Keep the key intact for lookup, settings and scan variants. */
typedef struct {
    const char *key, *brand, *series, *mark;
    uint32_t wrap, stripe;
    bool dark_ink;
} pm_stock_t;

static const pm_stock_t *pm_stock_style(const char *name) {
    /* A missing mark takes the numeric designation from the model, including
     * suffixes such as 400H or 500T. Never synthesize initials from a name. */
    static const pm_stock_t styles[] = {
        {"Classic Neg", "FUJIFILM", "CLASSIC", "NEG.", 0x138251, 0xcb2440, false},
        {"Cl. Chrome", "FUJIFILM", "CLASSIC", "CHROME", 0x164c40, 0xf3bc38, false},
        {"ProNeg", "FUJIFILM", "PRO NEG.", "Hi", 0x175b50, 0xeeeece, false},
        {"Portra", "KODAK", "PORTRA", NULL, 0xf5ebd9, 0xf5971b, true},
        {"Ektar", "KODAK", "EKTAR", NULL, 0xac1932, 0xffbe28, false},
        {"Gold", "KODAK", "GOLD", NULL, 0xffc334, 0xcb2420, true},
        {"ColorPlus", "KODAK", "COLORPLUS", NULL, 0xb63024, 0xffb528, false},
        {"UltraMax", "KODAK", "ULTRAMAX", NULL, 0x1f509b, 0xfcb322, false},
        {"400H", "FUJIFILM", "PRO", "400H", 0xecefe0, 0x168657, true},
        {"Superia", "FUJIFILM", "SUPERIA", NULL, 0x0d8348, 0xd32947, false},
        {"Agfa", "AGFA", "AGFA", NULL, 0xd82e3a, 0xf0efdf, false},
        {"Velvia", "FUJIFILM", "VELVIA", NULL, 0x692778, 0x25ba77, false},
        {"Fortia", "FUJIFILM", "FORTIA SP", NULL, 0x14714d, 0xc7305b, false},
        {"Provia", "FUJIFILM", "PROVIA", NULL, 0x23498d, 0x22aa67, false},
        {"Kodachrome", "KODAK", "KODACHROME", NULL, 0xf6bd2d, 0xe34826, true},
        {"2383", "KODAK", "VISION", "2383", 0xb23323, 0xffb32f, false},
        {"2393", "KODAK", "VISION", "2393", 0x8a4227, 0xffb32f, false},
        {"CineStill 800", "CINESTILL", "CINESTILL", "800T", 0xa72e30, 0xe1d7bd, false},
        {"CineStill 50", "CINESTILL", "CINESTILL", "50D", 0x166c82, 0xe1d7bd, false},
        {"Vision3", "KODAK", "VISION3", NULL, 0x262c3b, 0xf29121, false},
        {"Eterna", "FUJIFILM", "FUJIFILM", "ETERNA", 0x15505b, 0x4ed8ba, false},
        {"Acros", "FUJIFILM", "ACROS", NULL, 0x282c30, 0xdbe0dd, false},
        {"Tri-X", "KODAK", "TRI-X", NULL, 0x262733, 0xf2ba28, false},
        {"HP5", "ILFORD", "HP5 PLUS", NULL, 0xf3f1e6, 0x12704b, true},
        {"GR Positive", "RICOH", "POSITIVE", "GR", 0x263341, 0x55c5e2, false},
        {"GR Negative", "RICOH", "NEGATIVE", "GR", 0x36333b, 0xff896a, false},
        {"GR Hi-Contrast", "RICOH", "B&W", "GR", 0x17191b, 0xe3e6ea, false},
        {"Neopan", "FUJIFILM", "NEOPAN", NULL, 0x30343b, 0x54b488, false},
        {"Mono", "FUJIFILM", "X-T3", "MONO", 0x343436, 0xd5d6da, false},
        {"Infrared", "KODAK", "INFRARED", "HIE", 0x343436, 0x9b2638, false},
        {"T-Max", "KODAK", "T-MAX", NULL, 0x363335, 0xb883ba, false},
        {"Delta", "ILFORD", "DELTA", NULL, 0xedece8, 0x4377aa, true},
        {"XP2", "ILFORD", "ILFORD", "XP2", 0xeeeeed, 0x323236, true},
        {"Ilford", "ILFORD", "ILFORD", NULL, 0xeeeeed, 0x323236, true},
        {"Pan F", "ILFORD", "PAN F", NULL, 0xeeeeed, 0x323236, true},
        {"Rollei", "ROLLEI", "ROLLEI", NULL, 0x333236, 0xd12b3c, false},
        {"Retro 100", "ROLLEI", "RETRO", NULL, 0x333236, 0xd12b3c, false},
        {"Polachrome", "POLAROID", "POLAROID", "CHROME", 0xecebe0, 0x3686bd, true},
        {"Polaroid", "POLAROID", "POLAROID", NULL, 0xecebe0, 0x3686bd, true},
        {"PX-100", "POLAROID", "PX", "100UV+", 0xecebe0, 0x3686bd, true},
        {"TimeZero", "POLAROID", "TIME", "ZERO", 0xecebe0, 0x3686bd, true},
        {"Fuji", "FUJIFILM", "FUJIFILM", NULL, 0x24724d, 0xe0dfce, false},
        {"Elite", "KODAK", "ELITE", NULL, 0xf1ba2f, 0x2268ae, true},
        {"ExtraColor", "KODAK", "EXTRA", NULL, 0xf1ba2f, 0x2268ae, true},
        {"BW400CN", "KODAK", "KODAK", "BW400CN", 0xfbc735, 0xb33e32, true},
        {"E100GX", "KODAK", "KODAK", "E100GX", 0xfbc735, 0xb33e32, true},
        {"E100G", "KODAK", "KODAK", "E100G", 0x214478, 0xfbc735, false},
        {"E100VS", "KODAK", "KODAK", "E100VS", 0xfbc735, 0xb33e32, true},
        {"X-Pro", "LOMO", "X-PRO", NULL, 0x28757c, 0x83c560, false},
        {"Lomo", "LOMO", "LOMO", NULL, 0xd24821, 0x332829, false},
        {"Sepia", "FUJIFILM", "X-T3", "SEPIA", 0x865536, 0xf2cf85, false},
        {"Aerochrome", "KODAK", "AERO", "IR", 0xb5336a, 0xf7bc54, false},
    };
    for (size_t i = 0; i < sizeof(styles) / sizeof(styles[0]); ++i)
        if (pm_str_contains_ci(name, styles[i].key)) return &styles[i];
    return NULL;
}

static const char *pm_stock_display_name(const char *name) {
    if (pm_str_contains_ci(name, "Classic Neg")) return "Classic Neg.";
    if (pm_str_contains_ci(name, "Cl. Chrome")) return "Classic Chrome";
    if (pm_str_contains_ci(name, "ProNeg")) return "PRO Neg. Hi";
    return name;
}

static const char *pm_stock_model(const char *name, const pm_stock_t *stock) {
    const char *display = pm_stock_display_name(name);
    if (display != name) return display;
    /* Omit a repeated brand only at the beginning of the name. */
    size_t i = 0;
    while (stock->brand[i] && pm_ascii_lower(name[i]) == pm_ascii_lower(stock->brand[i])) ++i;
    if (i && name[i] == ' ' && (!stock->brand[i] || (i == 4u && stock->brand[0] == 'F')))
        return name + i + 1u;
    return name;
}

static const char *pm_stock_mark(const pm_stock_t *stock, const char *model, char buf[8]) {
    if (stock->mark) return stock->mark;
    const char *digits = NULL;
    for (const char *p = model; *p; ++p)
        if (*p >= '0' && *p <= '9' && (p == model || p[-1] < '0' || p[-1] > '9'))
            digits = p;
    if (!digits) return "";
    size_t n = 0;
    while (digits[n] && digits[n] != ' ' && n < 7u) {
        buf[n] = digits[n];
        ++n;
    }
    buf[n] = 0;
    return buf;
}

static void pm_wrapper_band(pm_layer_t *fb, int x, int y, int h, uint32_t rgb) {
    pm_fill_rect(fb, x, y, 54, h, (uint8_t)(rgb >> 16), (uint8_t)(rgb >> 8), (uint8_t)rgb, 255);
}

/* Use the camera font at full height for the model. Smaller print shares
 * its coverage masks. Scale the horizontal advance only when a line is long. */
static void pm_print_stock(pm_layer_t *fb, int cx, int baseline, const char *text,
                           int limit, int quarters, uint8_t ink) {
    const int first_row = fb->first - fb->text_shadow;
    if (baseline - 24 >= fb->end || baseline + 8 <= first_row) return;
    const int width = pm_text_w(text, 0);
    if (width <= 0) return;
    if (quarters == 4 && width <= limit) {
        pm_draw_text(fb, cx-width/2, baseline-14, text, 0, ink, ink, ink, 255);
        return;
    }
    const int span = pm_clamp_i32((width*quarters+2)/4, 1, limit);
    int pen = 0;
    uint32_t cp;
    while ((cp = pm_utf8_next(&text)) != 0u) {
        const pm_glyph_t *gl = pm_glyph(cp);
        const uint8_t *mask = PM_COVERAGE[gl - PM_GLYPHS];
        const int top = baseline - (gl->top*quarters+2)/4;
        const int left = cx-span/2+((pen+gl->left)*span+width/2)/width;
        const int w = (gl->width*span+width/2)/width;
        const int h = (gl->height*quarters+2)/4;
        pen += gl->advance;
        if (!w || !h || top >= fb->end || top+h <= first_row) continue;
        /* Fixed-point steps keep software division out of the pixel loop. */
        const int step_x = (gl->width << 16)/w;
        const int step_y = (gl->height << 16)/h;
        const int first = pm_clamp_i32(first_row-top, 0, h);
        for (int dx = 0; dx < w; ++dx) {
            const int u = ((dx*step_x + step_x/2) >> 8) - 128;
            const int col = u >> 8;
            const unsigned fx = (unsigned)u & 255u;
            const int right = col+1 < gl->width ? 1 : 0;
            for (int dy = first; dy < h && top+dy < fb->end; ++dy) {
                const int v = ((dy*step_y + step_y/2) >> 8) - 128;
                const int row = v >> 8;
                const unsigned fy = (unsigned)v & 255u;
                const int i = row*gl->width+col;
                const int j = row+1 < gl->height ? i+gl->width : i;
                const unsigned a = pm_mask_value(mask,i)*(256u-fx)+pm_mask_value(mask,i+right)*fx;
                const unsigned b = pm_mask_value(mask,j)*(256u-fx)+pm_mask_value(mask,j+right)*fx;
                const unsigned alpha = ((a*(256u-fy)+b*fy)*17u+32768u)>>16;
                if (alpha) pm_text_pixel(fb,left+dx,top+dy,ink,ink,ink,(uint8_t)alpha);
            }
        }
    }
}

/* Follow the curvature of the can at both crimped edges. Small opaque
 * segments avoid painting a full gradient over the lettering. */
static void pm_stock_rim(pm_layer_t *fb, int x, int y) {
    if (fb->first >= y+8 || fb->end <= y) return;
    static const uint8_t metal[] = {66,126,188,243,218,177,153,134,118,99,85,68,93,51};
    for (int i=0; i<14; ++i) {
        const int d = i<7 ? 6-i : i-7;
        const int top = y+2-d*d/16;
        const uint8_t v = metal[i];
        const int left = x-1+i*4;
        pm_fill_rect(fb,left,top,4,6,12,14,16,255);
        pm_fill_rect(fb,left,top+1,4,1,v,v,(uint8_t)(v+6),255);
        pm_fill_rect(fb,left,top+2,4,2,v/2,v/2,(uint8_t)(v/2+5),255);
        pm_fill_rect(fb,left,top+4,4,1,v/3,v/3,v/3,255);
    }
}

static void pm_stock_icon(pm_layer_t *fb, int cx, int y, const char *name, const pm_stock_t *stock) {
    if (y >= fb->end || y + 68 <= fb->first) return;
    const int x = cx - 27;
    /* The spool stays centred above the title. The perforated leader
     * extends to the right without shifting the optical centre. */
    if (!name) {
        for (int i = 0; i < 2; ++i) {
            pm_stroke_rect(fb, cx-9+i, y+i, 18-2*i, 8, 1, 186,193,201,255);
            pm_stroke_rounded_rect(fb,x+i,y+6+i,54-2*i,62-2*i,4-i,186,193,201,255);
            pm_stroke_rect(fb,x+53,y+17+i,19-i,40-2*i,1,186,193,201,255);
        }
        pm_fill_rect(fb,x,y+12,54,2,186,193,201,255);
        pm_fill_rect(fb,x,y+60,54,2,186,193,201,255);
        pm_fill_rect(fb,cx-10,y+35,20,4,186,193,201,255);
    } else {
        pm_fill_rounded_rect(fb,x+52,y+17,20,40,3,113,82,61,255);
        pm_fill_rect(fb,x+53,y+25,19,24,68,48,37,255);
        pm_fill_rect(fb,x+54,y+17,5,40,0,0,0,112);
        pm_fill_rect(fb,x+59,y+17,3,40,0,0,0,52);
        pm_fill_rect(fb,x+69,y+18,2,38,255,185,115,38);
        pm_fill_rounded_rect(fb,cx-9,y,18,9,2,107,110,113,255);
        pm_fill_rect(fb,cx-7,y+1,14,6,42,45,47,255);
        pm_fill_rect(fb,cx-5,y+1,3,6,168,171,175,255);
        pm_fill_rounded_rect(fb,x-1,y+6,56,62,4,14,16,18,255);
        static const pm_stock_t generic = {NULL, NULL, "", "FILM", 0x48566a, 0xcbd1d9, false};
        const pm_stock_t *style = stock ? stock : &generic;
        pm_wrapper_band(fb,x,y+12,48,style->wrap);
        uint32_t stripe = style->stripe;
        if (pm_str_contains_ci(name, "Portra")) {
            if (pm_str_contains_ci(name," NC")) stripe = 0x639566;
            if (pm_str_contains_ci(name," VC")) stripe = 0xc35168;
            if (pm_str_contains_ci(name," UC")) stripe = 0x7967a2;
        }
        pm_wrapper_band(fb,x,y+14,3,stripe);
        pm_wrapper_band(fb,x,y+52,4,stripe);
        pm_wrapper_band(fb,x,y+57,1,stripe);
        /* Narrow vertical shading bands keep the centre clear for type. */
        static const uint8_t shade[] = {182,142,110,81,58,36,22,10};
        for (int i = 0; i < 8; ++i) {
            pm_fill_rect(fb,x+i,y+12,1,48,0,0,0,shade[i]);
            pm_fill_rect(fb,x+52-2*i,y+12,2,48,0,0,0,shade[i]);
        }
        pm_fill_rect(fb,x+7,y+12,3,48,255,255,255,30);
        pm_fill_rect(fb,x+10,y+12,3,48,255,255,255,59);
        pm_fill_rect(fb,x+13,y+12,4,48,255,255,255,34);
        pm_fill_rect(fb,x+17,y+12,5,48,255,255,255,15);
        pm_fill_rect(fb,x+50,y+12,1,48,255,255,255,38);
        pm_stock_rim(fb,x,y+5);
        pm_stock_rim(fb,x,y+59);
        if (fb->first < y+51 && fb->end > y+17) {
            char buf[8];
            const char *code = pm_stock_mark(style, name, buf);
            const uint8_t c = style->dark_ink ? 18u : 255u;
            pm_print_stock(fb, cx, y+28, style->series, 46, 2, c);
            pm_print_stock(fb, cx, y+49, code, 46, pm_strlen(code) > 4u ? 3 : 4, c);
        }
    }
    for (int i = 0; i < 2; ++i) {
        const uint8_t c = name ? 24u : 186u;
        pm_fill_rect(fb,x+59+6*i,y+20,4,3,c,c,c,255);
        pm_fill_rect(fb,x+59+6*i,y+51,4,3,c,c,c,255);
    }
}
