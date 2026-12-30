/* Center the requested opening on whole chroma pairs. No resampling. */
static pm_window_t pm_fit(unsigned w, unsigned h, unsigned a, unsigned b) {
    unsigned x=0u, y=0u;
    if (w*b > h*a) x=((w*b-h*a+2u*b)/(4u*b))*2u;
    else y=((h*a-w*b+2u*a)/(4u*a))*2u;
    return (pm_window_t){x,y,w-2u*x,h-2u*y};
}

static pm_window_t pm_frame_window(unsigned w, unsigned h, pm_frame_t f) {
    static const uint8_t ratios[PM_RATIO_COUNT][2] = {
        {0,0},{1,1},{4,5},{9,16},{3,2},{16,9},{185,100},{2,1},{239,100},{65,24}
    };
    static const uint8_t widths[] = {3, 2, 4};
    const unsigned edge = w < h ? w : h;
    const unsigned d = f.border ? ((edge*widths[f.width]+100u)/200u)*2u : 0u;
    pm_window_t r = {0,0,w-2u*d,h-2u*d};
    if (f.ratio) r = pm_fit(r.w,r.h,ratios[f.ratio][0],ratios[f.ratio][1]);
    r.x += d;
    r.y += d;
    return r;
}

pm_window_t pm_frame_view(unsigned body) {
    static const uint8_t aspects[PM_BODY_COUNT][2] = {{4,3},{3,2},{16,9},{1,1}};
    const uint8_t *p = aspects[body < PM_BODY_COUNT ? body : PM_BODY_43];
    return pm_fit(PRISMANTA_SIM_WIDTH,PRISMANTA_SIM_HEIGHT,p[0],p[1]);
}

pm_window_t pm_frame_preview(pm_frame_t f) {
    const pm_window_t v = pm_frame_view(f.body);
    pm_window_t r = pm_frame_window(v.w,v.h,f);
    r.x += v.x;
    r.y += v.y;
    return r;
}

/* Write only the masked spans. Never touch row padding or allocate another
 * full image. The camera stores signed, interleaved Cb/Cr, neutral at zero. */
static void pm_mask_plane(uint8_t *p, unsigned pitch, unsigned w, unsigned h,
                          pm_window_t r, unsigned sub, uint8_t ink) {
    const unsigned top = r.y >> sub, bottom = (r.y+r.h) >> sub;
    for (unsigned j=0; j<(h>>sub); ++j) {
        uint8_t *row = p+j*pitch;
        if (j<top || j>=bottom) {
            for (unsigned i=0; i<w; ++i) row[i]=ink;
        } else {
            for (unsigned i=0; i<r.x; ++i) row[i]=row[w-1u-i]=ink;
        }
    }
}

void pm_frame_apply(uint8_t *y, int8_t *uv, unsigned w, unsigned h,
                    unsigned yp, unsigned cp, unsigned sub, pm_frame_t f, unsigned date) {
    if (!y || !uv || sub>1u || w<64u || h<64u || w>6144u || h>4608u ||
        ((w|h)&1u) || yp<w || cp<w || yp>16384u || cp>16384u ||
        f.ratio>=PM_RATIO_COUNT || f.width>2u || f.border>PM_BORDER_WHITE) return;
    const pm_window_t r = pm_frame_window(w,h,f);
    if (r.w < 64u || r.h < 64u) return;
    if (r.x || r.y) {
        pm_mask_plane(y,yp,w,h,r,0u,f.border==PM_BORDER_WHITE ? 255u : 0u);
        pm_mask_plane((uint8_t *)uv,cp,w,h,r,sub,0u);
    }
    if (date) (void)pm_stamp_apply(y+r.y*yp+r.x,uv+(r.y>>sub)*cp+r.x,
                                   r.w,r.h,yp,cp,sub,date);
}

static pm_frame_t pm_current_frame(const prismanta_app_t *a) {
    const prismanta_library_t *l = pm_lib(a);
    if (!l || l->movie || a->grain_unavailable || a->texture_unavailable) return (pm_frame_t){0};
    return a->menu_open && !a->home && a->tab_index == PRISMANTA_TAB_PICTURE ?
           l->editing_frame : l->frame;
}

static void pm_draw_frame(const prismanta_app_t *a, pm_layer_t *fb) {
    const pm_frame_t f = pm_current_frame(a);
    if (!f.ratio && !f.border) return;
    const pm_window_t view = pm_frame_view(f.body), r = pm_frame_preview(f);
    const uint8_t c = f.border == PM_BORDER_WHITE ? 255u : 0u;
    const int x=(int)view.x, y=(int)view.y, w=(int)view.w, h=(int)view.h;
    const int dx=(int)r.x-x, dy=(int)r.y-y;
    pm_fill_rect(fb,x,y,w,dy,c,c,c,255);
    pm_fill_rect(fb,x,y+h-dy,w,dy,c,c,c,255);
    pm_fill_rect(fb,x,y+dy,dx,h-2*dy,c,c,c,255);
    pm_fill_rect(fb,x+w-dx,y+dy,dx,h-2*dy,c,c,c,255);
}
