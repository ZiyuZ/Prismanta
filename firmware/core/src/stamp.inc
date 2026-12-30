/* JPEG date imprint.
 * Coordinates are in quarter units, including the fringe around the digits. */
enum { STAMP_H = 104, STAMP_ORANGE = 1, STAMP_RED, STAMP_YELLOW };
static bool pm_stamp_wide(unsigned font) {
    return font == PM_STAMP_WIDE || font == PM_STAMP_THIN;
}
static int pm_stamp_width(unsigned font) { return pm_stamp_wide(font) ? 864 : 456; }
typedef struct { uint8_t digit[6], font; uint16_t start[3], quote; } pm_stamp_face_t;

static bool pm_stamp_valid_date(const uint8_t d[3]) {
    static const uint8_t days[] = {31,28,31,30,31,30,31,31,30,31,30,31};
    if (!d || d[0] > 99u || !d[1] || d[1] > 12u || !d[2]) return false;
    return d[2] <= days[d[1]-1u] + (d[1] == 2u && d[0]%4u == 0u);
}

unsigned pm_stamp_request(pm_stamp_t s, const uint8_t d[3]) {
    if (!s.color || s.color > STAMP_YELLOW || s.font >= PM_STAMP_FONTS || s.order > 2u || s.size > 2u ||
        s.corner > 3u || !pm_stamp_valid_date(d)) return 0u;
    return pm_stamp_pack(s) | ((unsigned)d[0] << PM_STAMP_YEAR_SHIFT) | ((unsigned)d[1] << PM_STAMP_MONTH_SHIFT) | ((unsigned)d[2] << PM_STAMP_DAY_SHIFT);
}

static pm_stamp_face_t pm_stamp_face(unsigned request) {
    static const uint8_t order[3][3] = {{0,1,2},{2,1,0},{1,2,0}};
    const pm_stamp_t s = pm_stamp_unpack(request);
    const unsigned fields[] = {(request>>PM_STAMP_YEAR_SHIFT)&127u, (request>>PM_STAMP_MONTH_SHIFT)&15u, request>>PM_STAMP_DAY_SHIFT};
    pm_stamp_face_t f;
    f.font = s.font;
    f.quote = 0u;
    for (unsigned i=0, x=0; i<3u; ++i, x+=(pm_stamp_wide(s.font) ? 352u : 152u)) {
        const unsigned field = order[s.order][i], n = fields[field];
        if (!field && !pm_stamp_wide(s.font)) {
            f.quote = (uint16_t)x;
            x += 24u;
        }
        f.start[i] = (uint16_t)x;
        /* Suppress the tens digit for single-digit months and days only. */
        f.digit[2u*i] = field && n < 10u ? 10u : (uint8_t)(n/10u);
        f.digit[2u*i+1u] = (uint8_t)(n%10u);
    }
    return f;
}

static int pm_stamp_abs(int n) { return n < 0 ? -n : n; }

/* Two overlapping diffusion radii. The classic mask uses round-ended
 * strokes. For the dot matrix, sum nearby lamps instead of clipping the
 * halo at the edge of each cell. */
static unsigned pm_stamp_glow(int along, int across, int half, int spread) {
    int end = pm_stamp_abs(along)-half;
    if (end < 0) end = 0;
    const unsigned i = (unsigned)((end*end + across*across)*spread)/64u;
    static const uint8_t profile[] = {
        222,194,170,149,131,116,103,91,81,72,65,58,52,47,43,39,
        36,33,30,27,25,23,22,20,19,17,16,15,14,13,13,12,
        11,10,10,9,9,8,8,7,7,7,6,6,6,5,5,5,
        5,4,4,4,4,4,3,3,3,3,3,3,3,2,2,2
    };
    return i < sizeof(profile) ? profile[i] : 0u;
}

static unsigned pm_stamp_dots(unsigned n, int x, int y) {
    static const uint8_t dots[10][7] = {
        {14,17,19,21,25,17,14}, {4,12,4,4,4,4,14}, {14,17,1,2,4,8,31},
        {30,1,1,14,1,1,30}, {2,6,10,18,31,2,2}, {31,16,16,30,1,1,30},
        {14,16,16,30,17,17,14}, {31,1,2,4,8,8,8}, {14,17,17,14,17,17,14},
        {14,17,17,15,1,1,14}
    };
    unsigned light = 0u;
    const int col = (x+144)/48-1, row = (y+192)/48-1;
    for (int j=row; j<=row+1; ++j) {
        if (j < 0 || j >= 7) continue;
        for (int i=col; i<=col+1; ++i) {
            if (i < 0 || i >= 5 || !(dots[n][j] & (16 >> i))) continue;
            light += pm_stamp_glow(x-48*(i-2),y-48*(j-3),0,3);
        }
    }
    return light;
}

static unsigned pm_stamp_taper(int along, int across) {
    /* 216 exp(-i/16) + 14 exp(-i/34), including a faint defocused fringe. */
    static const uint8_t profile[] = {
        230,217,204,192,181,170,160,151,142,134,126,119,112,105,99,94,
        88,83,78,74,70,66,62,58,55,52,49,46,44,41,39,37,
        35,33,31,29,28,26,25,23,22,21,20,19,18,17,16,15,
        14,13,13,12,11,11,10,10,9,9,8,8,7,7,7,6,
        6,6,6,5,5,5,5,4,4,4,4,4,3,3,3,3,
        3,3,3,2,2,2,2,2,2,2,2,2,2,2,1,1,
    };
    const unsigned q = (unsigned)(along*along) >> 7;
    const unsigned i = (q*(q+16u) + 4u*(unsigned)(across*across)) >> 6;
    return i < sizeof(profile) ? profile[i] : 0u;
}

static unsigned pm_stamp_ray(int along, int across, int half) {
    /* Short and long diffusion radii, sampled at squared distances. */
    static const uint8_t profile[] = {
        234,216,200,185,171,159,147,136,126,117,109,101,93,87,81,75,
        70,65,60,56,52,49,45,42,39,37,34,32,30,28,26,25,
        23,22,20,19,18,17,16,15,14,13,13,12,11,11,10,9,
        9,9,8,8,7,7,7,6,6,6,5,5,5,5,5,4,
        4,4,4,4,3,3,3,3,3,3,3,3,3,2,2,2,
        2,2,2,2,2,2,2,2,2,2,1,1,1,1,1,1,
    };
    int end = pm_stamp_abs(along)-half;
    if (end < 0) end = 0;
    const unsigned i = (unsigned)(end*end + across*across)/16u;
    if (i >= 256u) return 0u;
    /* Let the lamp fall off gradually before the end of each aperture. */
    const unsigned fade = (unsigned)(along*along)/128u;
    /* Smooth out the hard cutoff at the edge of thin apertures. */
    const unsigned core = i < sizeof(profile) ? profile[i] : 0u;
    return ((core*7u+pm_stamp_glow(along,across,half,1))*(256u-fade))>>11;
}

static unsigned pm_stamp_ink(const pm_stamp_face_t *f, int x, int y) {
    static const uint8_t segments[2][10] = {
        {63,6,91,79,102,109,125,7,127,111},
        {63,6,91,79,102,109,124,39,127,103}
    };
    const bool compact = !pm_stamp_wide(f->font);
    const bool rounded = f->font == PM_STAMP_CLASSIC || f->font == PM_STAMP_SLANT;
    const int quote = 4*f->quote;
    if (!compact || f->font == PM_STAMP_SHORT) {
        if (!compact) y -= (x-1664)/96;
        /* Small fixed variations in the edge of the projected mask. */
        unsigned scatter = (unsigned)(x/5)*0x9e3779b9u ^ (unsigned)((y+20)/5)*0x85ebca6bu;
        scatter = (scatter ^ (scatter>>16))*0x7feb352du;
        x += (int)((scatter>>24)*3u/256u)-1;
        y += (int)(((scatter>>16)&255u)*3u/256u)-1;
    }
    if (compact && x >= quote && x < quote+96) {
        if (f->font == PM_STAMP_DOTS)
            return pm_stamp_glow(x-quote-54,y-64,0,3) + pm_stamp_glow(x-quote-42,y-112,0,3);
        if (f->font == PM_STAMP_SOFT)
            return pm_stamp_taper((y-84)*2,x-quote-48+(y-84)/4);
        if (f->font == PM_STAMP_SHORT)
            return pm_stamp_ray(y-86,(x-quote-48+(y-86)/4)*3/4,18);
        return pm_stamp_glow(y-84,x-quote-48+(y-84)/4,28,1);
    }

    const unsigned pair = x >= 4*f->start[2] ? 2u : x >= 4*f->start[1] ? 1u : 0u;
    x -= 4*f->start[pair];
    const int pitch = compact ? 256 : 320;
    if (x < 0 || x >= 2*pitch) return 0u;
    const unsigned slot = pair*2u + (unsigned)(x >= pitch);
    const unsigned n = f->digit[slot];
    if (n >= 10u) return 0u;
    x -= x >= pitch ? pitch+pitch/2 : pitch/2;
    y -= 208;
    if (f->font == PM_STAMP_DOTS) return pm_stamp_dots(n,x,y);
    if (rounded) {
        x += y/(f->font == PM_STAMP_SLANT ? 8 : 20);
    } else if (f->font == PM_STAMP_SOFT) {
        y += y/12;
        x += y/12;
    } else if (compact) {
        x += y/14;
        y += y/14;
    } else {
        x = x*9/10 + y/60;
    }
    const unsigned bits = segments[!compact][n];
    const unsigned horizontal = y < -76 ? 1u : y > 76 ? 8u : 64u;
    const unsigned vertical = x < 0 ? (y < 0 ? 32u : 16u) : (y < 0 ? 2u : 4u);
    const int dy = horizontal == 64u ? y : pm_stamp_abs(y)-152;
    const int dx = pm_stamp_abs(x)-76, ay = pm_stamp_abs(y)-76;
    unsigned light = 0u;
    if (rounded) {
        const int spread = f->font == PM_STAMP_SLANT ? 2 : 1;
        if (bits & horizontal) light = pm_stamp_glow(x,dy,42,spread);
        if (bits & vertical) {
            const unsigned v = pm_stamp_glow(ay,dx,42,spread);
            if (v > light) light = v;
        }
        return light;
    }
    if (f->font == PM_STAMP_SOFT) {
        if (bits & horizontal) light = pm_stamp_taper(x,dy);
        if (bits & vertical) light += pm_stamp_taper(ay,dx);
    } else {
        const int width = compact ? 6 : f->font == PM_STAMP_WIDE ? 4 : 7;
        const int half = compact ? 45 : 69;
        if (bits & horizontal) light = pm_stamp_ray(x,dy*width/8,half);
        if (bits & vertical) {
            const unsigned v = pm_stamp_ray(ay,dx*width/8,half);
            if (v > light) light = v;
        }
    }
    static const uint8_t gain[] = {63,67,64,61,66,62};
    return (light*gain[slot]+32u)>>6;
}

typedef struct { unsigned r,g,b; } pm_exposure_t;

/* The older mask has a diffuse red fringe and an amber core. The other
 * masks use the film response below. Color never affects spacing or size. */
static bool pm_stamp_diffuse(unsigned font) {
    return font == PM_STAMP_CLASSIC || font == PM_STAMP_SLANT || font == PM_STAMP_DOTS;
}
static pm_exposure_t pm_stamp_dose(pm_stamp_t s, unsigned ink, unsigned x, unsigned y) {
    unsigned grain = (x*0x9e3779b9u) ^ (y*0x85ebca6bu);
    grain = (grain ^ (grain>>16))*0x7feb352du;
    if (pm_stamp_diffuse(s.font)) {
        const unsigned raw = (ink*(240u+(grain>>27))+128u)>>8;
        const unsigned a = raw>240u ? 240u : raw;
        const unsigned hot = a*a/256u;
        const unsigned green = s.color == STAMP_RED ? 4u : s.color == STAMP_YELLOW ? 17u : 10u;
        const unsigned red=a*(480u-a)/248u;
        const unsigned g=hot*green/16u;
        return (pm_exposure_t){red,g>red ? red : g,hot*a/1024u};
    }
    const unsigned a = (ink*(235u+(grain>>27))+128u)>>8;
    const unsigned power = a*a;
    /* A weak red tail survives outside the bright core of the stroke. */
    const unsigned halo = a/2u;
    if (s.color == STAMP_RED)
        return (pm_exposure_t){power/15u+halo,power/1080u,power/1670u};
    if (s.color == STAMP_YELLOW)
        return (pm_exposure_t){power/12u+halo,power/36u,power/305u};
    const unsigned g = power*(a+128u)/55200u;
    return (pm_exposure_t){power/7u+halo,g,g/12u};
}

/* Approximate linear light by the square of the encoded value. For
 * normalized light L = E/(1+E), adding exposure D before the shoulder
 * gives L' = L + (1-L)^2 D/(1+(1-L)D). Evaluate only the increment,
 * without a floating point inverse curve or division by zero at white. */
static int pm_stamp_gain(int value, unsigned dose, bool diffuse) {
    if (!dose) return 0;
    const unsigned base = (unsigned)pm_clamp_i32(value,0,255);
    if (diffuse) return (int)(dose*(255u-base)/256u);
    const unsigned room = 65025u-base*base;
    const unsigned extra = (room*dose)>>16;
    if (!extra) return 0;
    const unsigned target = base*base + room*extra/(1024u+extra);
    unsigned out = 0;
    for (unsigned bit=128u; bit; bit>>=1) {
        const unsigned candidate = out+bit;
        if (candidate*candidate <= target) out = candidate;
    }
    return (int)(out-base);
}

typedef struct { unsigned left, top, w, h; } pm_stamp_rect_t;
static pm_stamp_rect_t pm_stamp_rect(pm_stamp_t s, unsigned w, unsigned h) {
    /* Size relative to the short edge. Align the crop to whole chroma samples. */
    /* Thousandths of the short edge. Card values 0/1/2 mean Medium/Large/Small. */
    static const uint8_t scale[2][3] = {{50,64,38},{40,50,32}};
    const unsigned inset = s.font == PM_STAMP_WIDE ? 8u : s.font == PM_STAMP_THIN ? 11u : 15u;
    const unsigned width = (unsigned)pm_stamp_width(s.font);
    const unsigned height = scale[pm_stamp_wide(s.font)][s.size];
    const unsigned dh = (((w<h ? w:h)*height+1000u)/2000u)*2u;
    const unsigned dw = ((dh*width/STAMP_H)+1u)&~1u;
    const unsigned mx = (w*inset/100u)&~1u;
    const unsigned my = (h*(pm_stamp_wide(s.font) ? 9u : 7u)/100u)&~1u;
    const unsigned left = s.corner&1u ? mx : w-mx-dw;
    const unsigned top = s.corner&2u ? my : h-my-dh;
    return (pm_stamp_rect_t){left,top,dw,dh};
}

bool pm_stamp_apply(uint8_t *y, int8_t *uv, unsigned w, unsigned h,
                    unsigned yp, unsigned cp, unsigned sub, unsigned request) {
    const pm_stamp_t s = pm_stamp_unpack(request);
    if (!y || !uv || !s.color || !(request>>PM_STAMP_DAY_SHIFT) || (request>>PM_STAMP_DAY_SHIFT)>31u ||
        !((request>>PM_STAMP_MONTH_SHIFT)&15u) || ((request>>PM_STAMP_MONTH_SHIFT)&15u)>12u || sub>1u ||
        w<64u || h<64u || w>6144u || h>4608u || ((w|h)&1u) ||
        yp<w || cp<w || yp>16384u || cp>16384u) return false;
    const pm_stamp_face_t face = pm_stamp_face(request);
    const pm_stamp_rect_t rect = pm_stamp_rect(s,w,h);
    const unsigned left = rect.left, top = rect.top, dh = rect.h, dw = rect.w;
    const unsigned width = (unsigned)pm_stamp_width(s.font);
    const bool diffuse = pm_stamp_diffuse(s.font);
    /* Signed/Cr, as in pm_photo_process. Blend each chroma sample once. */
    for (unsigned j=0; j<dh; j+=1u<<sub) {
        int ys[2];
        for (unsigned r=0; r<=sub; ++r) ys[r]=(int)(((j+r)*4u*STAMP_H+2u*STAMP_H)/dh);
        int8_t *chroma = uv + ((top+j)>>sub)*cp + left;
        for (unsigned i=0; i<dw; i+=2u) {
            const unsigned x0 = (4u*i+2u)*width;
            const int xs[2] = {(int)(x0/dw),(int)((x0+4u*width)/dw)};
            int cb=0, cr=0;
            for (unsigned r=0; r<=sub; ++r) {
                uint8_t *pixel = y+(top+j+r)*yp+left+i;
                const int py = ys[r];
                for (unsigned k=0; k<2u; ++k) {
                    const int px = xs[k];
                    const unsigned a = pm_stamp_ink(&face,px,py);
                    if (!a) continue;
                    const pm_exposure_t light = pm_stamp_dose(s,a,i+k,j+r);
                    /* Expose the existing image instead of painting over it.
                     * Compute only the RGB increments and convert back once. */
                    const int bg = pixel[k], u = chroma[i], v = chroma[i+1u];
                    const int dr = pm_stamp_gain(bg+359*v/256,light.r,diffuse);
                    const int dg = pm_stamp_gain(bg-(88*u+183*v)/256,light.g,diffuse);
                    const int db = pm_stamp_gain(bg+454*u/256,light.b,diffuse);
                    const int dy = (77*dr+150*dg+29*db+128)/256;
                    pixel[k] = (uint8_t)pm_clamp_i32(bg+dy,0,255);
                    cb += (db-dy)*144;
                    cr += (dr-dy)*183;
                }
            }
            if (cb || cr) {
                const int divisor = 512 << sub;
                chroma[i] = (int8_t)pm_clamp_i32(chroma[i]+cb/divisor,-128,127);
                chroma[i+1u] = (int8_t)pm_clamp_i32(chroma[i+1u]+cr/divisor,-128,127);
            }
        }
    }
    return true;
}
