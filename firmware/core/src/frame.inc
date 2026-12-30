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
    if (!f.ratio || f.ratio >= PM_RATIO_COUNT) return (pm_window_t){0,0,w,h};
    return pm_fit(w,h,ratios[f.ratio][0],ratios[f.ratio][1]);
}

static pm_window_t pm_frame_view(unsigned body) {
    static const uint8_t aspects[PM_BODY_COUNT][2] = {{4,3},{3,2},{16,9},{1,1}};
    const uint8_t *p = aspects[body < PM_BODY_COUNT ? body : PM_BODY_43];
    return pm_fit(PRISMANTA_SIM_WIDTH,PRISMANTA_SIM_HEIGHT,p[0],p[1]);
}

bool pm_frame_guides(pm_frame_t f, pm_window_t rects[PM_GUIDE_RECTS]) {
    if (!f.ratio) return false;
    const pm_window_t v = pm_frame_view(f.body);
    const pm_window_t r = pm_frame_window(v.w,v.h,f);
    const unsigned x = v.x+r.x, y = v.y+r.y, t = 2u;
    if (r.x) {
        rects[0] = (pm_window_t){v.x,v.y,r.x,v.h};
        rects[1] = (pm_window_t){x+r.w,v.y,r.x,v.h};
    } else if (r.y) {
        rects[0] = (pm_window_t){v.x,v.y,v.w,r.y};
        rects[1] = (pm_window_t){v.x,y+r.h,v.w,r.y};
    } else return false;
    rects[2] = (pm_window_t){x,y,r.w,t};
    rects[3] = (pm_window_t){x,y+r.h-t,r.w,t};
    rects[4] = (pm_window_t){x,y+t,t,r.h-2u*t};
    rects[5] = (pm_window_t){x+r.w-t,y+t,t,r.h-2u*t};
    return true;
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
        f.ratio>=PM_RATIO_COUNT) return;
    const pm_window_t r = pm_frame_window(w,h,f);
    if (r.w < 64u || r.h < 64u) return;
    if (r.x || r.y) {
        pm_mask_plane(y,yp,w,h,r,0u,f.white ? 255u : 0u);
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
    pm_window_t rects[PM_GUIDE_RECTS];
    if (!pm_frame_guides(pm_current_frame(a),rects)) return;
    for (unsigned i=0; i<PM_GUIDE_RECTS; ++i) {
        const pm_window_t r = rects[i];
        const uint8_t c = i < 2u ? 0u : 255u;
        pm_fill_rect(fb,(int)r.x,(int)r.y,(int)r.w,(int)r.h,c,c,c,
                     i < 2u ? PM_SHADE_ALPHA : PM_LINE_ALPHA);
    }
}
