/* 28px monochrome symbols for the quick menu. Use the label's ink so
 * reversing a selection needs no second set of assets. */
typedef enum {
    ICON_ALL, ICON_NEGATIVE, ICON_SLIDE, ICON_CINEMA, ICON_MONO, ICON_INSTANT,
    ICON_SPARK, ICON_QUICK, ICON_CUSTOM, ICON_LEVEL, ICON_TEMP,
    ICON_TINT, ICON_CONTRAST, ICON_SHADOW, ICON_SUN, ICON_MIST, ICON_HALO,
    ICON_GRAIN, ICON_SCAN, ICON_DIGITAL, ICON_PORTRAIT, ICON_LANDSCAPE
} pm_symbol_t;

/* 36 px main menu symbols, with a shared 3 px stroke and optical center. */
static void pm_home_symbol(pm_layer_t *fb, int item, int x, int y, uint8_t c) {
    if (y+36 <= fb->first || y >= fb->end) return;
    if (item == 0) {
        pm_stroke_rect(fb,x,y+4,25,30,3,c,c,c,255);
        pm_fill_rect(fb,x+7,y,11,5,c,c,c,255);
        pm_fill_rect(fb,x+2,y+10,20,3,c,c,c,255);
        pm_fill_rect(fb,x+2,y+25,20,3,c,c,c,255);
        pm_fill_rect(fb,x+8,y+16,9,6,c,c,c,255);
        pm_stroke_rect(fb,x+22,y+10,14,18,3,c,c,c,255);
        pm_fill_rect(fb,x+28,y+15,3,3,c,c,c,255);
        pm_fill_rect(fb,x+28,y+20,3,3,c,c,c,255);
    } else if (item == 1) {
        for (int i=0; i<9; ++i) {
            const int left=x+1+(i%3)*13, top=y+1+(i/3)*13;
            if (i==2 || i==4 || i==6) pm_stroke_rect(fb,left,top,9,9,3,c,c,c,255);
            else pm_fill_rect(fb,left,top,9,9,c,c,c,255);
        }
    } else if (item == 2) {
        pm_stroke_rect(fb,x,y+3,36,30,3,c,c,c,255);
        pm_fill_rounded_rect(fb,x+22,y+9,7,7,3,c,c,c,255);
        for (int i=0; i<10; ++i)
            pm_fill_rect(fb,x+14-i,y+17+i,2*i+1,1,c,c,c,255);
    } else {
        for (int i=0; i<3; ++i) {
            const int knob = i==1 ? 21 : 5;
            pm_fill_rect(fb,x,y+4+i*13,36,3,c,c,c,255);
            pm_fill_rounded_rect(fb,x+knob,y+i*13,10,10,4,c,c,c,255);
        }
    }
}

static void pm_symbol(pm_layer_t *fb, pm_symbol_t id, int x, int y, uint8_t c) {
    if (y+28 <= fb->first || y >= fb->end) return;
    switch (id) {
    case ICON_ALL:
        for (int i=0; i<4; ++i)
            pm_fill_rect(fb,x+15*(i%2),y+15*(i/2),12,12,c,c,c,255);
        break;
    case ICON_NEGATIVE:
    case ICON_SLIDE:
        pm_stroke_rect(fb,x,y+3,28,22,3,c,c,c,255);
        pm_fill_rect(fb,x+7,y+12,14,4,c,c,c,255);
        if (id==ICON_SLIDE) pm_fill_rect(fb,x+12,y+7,4,14,c,c,c,255);
        break;
    case ICON_PORTRAIT:
        pm_fill_rounded_rect(fb,x+8,y+1,12,13,6,c,c,c,255);
        pm_fill_rounded_rect(fb,x+2,y+16,24,11,5,c,c,c,255);
        break;
    case ICON_LANDSCAPE:
        pm_fill_rounded_rect(fb,x+3,y+2,7,7,3,c,c,c,255);
        for (int j=0; j<18; ++j) {
            const int r = j*9/17;
            pm_fill_rect(fb,x+18-r,y+7+j,2*r+1,1,c,c,c,255);
            if (j>=6) {
                const int left = (j-6)*7/11;
                pm_fill_rect(fb,x+7-left,y+7+j,2*left+1,1,c,c,c,255);
            }
        }
        break;
    case ICON_CINEMA:
        pm_stroke_rect(fb,x,y+2,28,24,2,c,c,c,255);
        for (int i=0; i<3; ++i) {
            pm_fill_rect(fb,x+4+i*8,y+6,4,3,c,c,c,255);
            pm_fill_rect(fb,x+4+i*8,y+19,4,3,c,c,c,255);
        }
        break;
    case ICON_INSTANT:
        pm_stroke_rect(fb,x+2,y,24,28,3,c,c,c,255);
        pm_fill_rect(fb,x+2,y+19,24,6,c,c,c,255);
        break;
    case ICON_DIGITAL:
        pm_stroke_rect(fb,x,y+6,28,20,3,c,c,c,255);
        pm_fill_rect(fb,x+8,y+2,12,5,c,c,c,255);
        for (int i=0; i<3; ++i)
            pm_stroke_rounded_rect(fb,x+7+i,y+9+i,14-2*i,14-2*i,7-i,c,c,c,255);
        pm_fill_rect(fb,x+21,y+10,3,2,c,c,c,255);
        break;
    case ICON_SPARK:
        for (int j=-12; j<=12; ++j) {
            const int d = j < 0 ? -j : j;
            const int r = (12-d)*(12-d)/13;
            pm_fill_rect(fb,x+13-r,y+14+j,2*r+2,1,c,c,c,255);
        }
        pm_fill_rect(fb,x+21,y+1,2,8,c,c,c,255);
        pm_fill_rect(fb,x+18,y+4,8,2,c,c,c,255);
        break;
    case ICON_QUICK:
        pm_fill_rect(fb,x+4,y+1,20,18,c,c,c,255);
        for (int j=0; j<8; ++j) {
            pm_fill_rect(fb,x+4,y+19+j,10-j,1,c,c,c,255);
            pm_fill_rect(fb,x+14+j,y+19+j,10-j,1,c,c,c,255);
        }
        break;
    case ICON_CUSTOM:
        pm_stroke_rect(fb,x,y+6,28,20,3,c,c,c,255);
        pm_fill_rect(fb,x,y+2,12,5,c,c,c,255);
        break;
    case ICON_LEVEL:
        for (int i=0; i<4; ++i)
            pm_fill_rect(fb,x+i*7,y+20-i*6,5,6+i*6,c,c,c,255);
        break;
    case ICON_TEMP:
        for (int i=0; i<3; ++i)
            pm_stroke_rounded_rect(fb,x+9+i,y+i,10-2*i,22-i,5-i,c,c,c,255);
        pm_fill_rounded_rect(fb,x+6,y+13,16,15,7,c,c,c,255);
        for (int i=0; i<3; ++i) pm_fill_rect(fb,x+21,y+1+5*i,5,2,c,c,c,255);
        break;
    case ICON_TINT:
        pm_stroke_rect(fb,x+1,y+1,26,26,2,c,c,c,255);
        pm_fill_rect(fb,x+13,y+4,2,20,c,c,c,255);
        pm_fill_rect(fb,x+4,y+13,20,2,c,c,c,255);
        pm_fill_rect(fb,x+16,y+7,5,5,c,c,c,255);
        break;
    case ICON_MIST:
        for (int i=0; i<4; ++i)
            pm_fill_rounded_rect(fb,x+(i%2)*6,y+3+i*6,22,3,1,c,c,c,255);
        break;
    case ICON_GRAIN:
        for (int i=0; i<16; ++i)
            pm_fill_rect(fb,x+7*(i%4),y+7*(i/4),i%3 ? 3 : 5,i%3 ? 3 : 5,c,c,c,255);
        break;
    case ICON_SCAN:
        pm_stroke_rect(fb,x,y+7,22,20,3,c,c,c,255);
        pm_fill_rect(fb,x+6,y+1,22,3,c,c,c,255);
        pm_fill_rect(fb,x+25,y+1,3,20,c,c,c,255);
        break;
    case ICON_MONO:
    case ICON_CONTRAST:
    case ICON_SHADOW:
    case ICON_SUN:
    case ICON_HALO:
        for (int j=0; j<28; ++j) {
            if (y+j < fb->first || y+j >= fb->end) continue;
            for (int i=0; i<28; ++i) {
                const int u=2*i-27, v=2*j-27;
                const int d=u*u+v*v;
                bool ink = d<=27*27 && (d>=21*21 || u<0);
                if (id==ICON_SHADOW) ink = d<=27*27 && (u+10)*(u+10)+(v+10)*(v+10)>24*24;
                if (id==ICON_HALO) ink = d<=11*11 || (d>=22*22 && d<=27*27);
                if (id==ICON_SUN) ink = d<=14*14 || (d>=20*20 && d<=28*28 &&
                    (u*u<16 || v*v<16 || (u-v)*(u-v)<25 || (u+v)*(u+v)<25));
                if (ink) pm_blend_px(fb,x+i,y+j,c,c,c,255);
            }
        }
        break;
    }
}

static void pm_q_tab(pm_layer_t *fb, int x, int width, pm_symbol_t icon, const char *label, bool active, bool focused) {
    if (fb->first >= HEADER_H) return;
    const uint8_t c = 245u;
    const int size = pm_heading_width(fb,label,0);
    const bool small = size+48 > width;
    const int text = small ? pm_text_w(label,0) : size;
    if (text+42 > width) {
        pm_q_label(fb,x,TAB_BAR_Y,width,TAB_BAR_H,label,active,focused);
        return;
    }
    const int left = x+(width-text-38)/2;
    if (active) pm_selection(fb,x+1,TAB_BAR_Y,width-2,TAB_BAR_H,focused);
    pm_symbol(fb,icon,left,TAB_BAR_Y+TAB_BAR_H/2-14,c);
    if (small) pm_draw_text_center(fb,left+38,TAB_BAR_Y,text,TAB_BAR_H,label,0,c,c,c,255);
    else pm_heading(fb,left+38,TAB_BAR_Y+TAB_BAR_H/2,label,0,c,c,c,255);
}
