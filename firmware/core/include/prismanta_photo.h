#ifndef PRISMANTA_PHOTO_H
#define PRISMANTA_PHOTO_H
#include <stdint.h>
#include <stddef.h>

/* Highlight masks are sampled on a bounded grid. Work entirely in luma
 * except for a warm red fringe in surrounding darker pixels. Shared by
 * Studio and the camera. No access to the live-view or RAW buffers. */
#define PM_MASK_W 96u
#define PM_MASK_H 64u
typedef struct { uint8_t mask[PM_MASK_W*PM_MASK_H]; uint8_t line[PM_MASK_W]; } pm_photo_work_t;

static inline void pm_blur_line(uint8_t *p, unsigned n, unsigned stride, uint8_t *line) {
    for (unsigned i=0; i<n; ++i) line[i]=p[i*stride];
    for (unsigned i=0; i<n; ++i) {
        unsigned v=2u*line[i]+line[i ? i-1u : i]+line[i+1u<n ? i+1u : i];
        p[i*stride]=(uint8_t)((v+2u)>>2);
    }
}

static inline int pm_photo_process(uint8_t *y, int8_t *uv, unsigned w, unsigned h,
        unsigned yp, unsigned cp, unsigned sub, unsigned diffusion, unsigned halation,
        pm_photo_work_t *work) {
    if (!y || !uv || !work || w<2u || h<2u || w>6144u || h>4608u ||
        (w&1u) || (h&1u) || yp<w || cp<w || yp>16384u || cp>16384u || sub>1u ||
        diffusion>3u || halation>3u || !(diffusion|halation)) return 0;
    unsigned shift=1u;
    while ((w>>shift)>PM_MASK_W-2u || (h>>shift)>PM_MASK_H-2u) ++shift;
    const unsigned step=1u<<shift;
    const unsigned cols=(w+step-1u)>>shift, rows=(h+step-1u)>>shift;
    uint8_t *grid=work->mask;
    for (unsigned j=0;j<rows;j++) {
        for (unsigned i=0;i<cols;i++) {
            unsigned sum=0, count=0, peak=0;
            for (unsigned r=j*step;r<h && r<(j+1u)*step;r+=2u) {
                const uint8_t *row=y+r*yp;
                for (unsigned x=i*step;x<w && x<(i+1u)*step;x+=2u) {
                    const unsigned a=row[x]>178u ? row[x]-178u : 0u;
                    if (a>peak) peak=a;
                    sum+=a; ++count;
                }
            }
            grid[j*cols+i]=(uint8_t)((3u*sum/count+peak+2u)>>2);
        }
    }
    for (unsigned j=0;j<rows;j++) pm_blur_line(grid+j*cols,cols,1u,work->line);
    for (unsigned i=0;i<cols;i++) pm_blur_line(grid+i,rows,cols,work->line);
    /* Process in chroma pairs. Offset by a half cell for centre sampling. */
    for (unsigned r=0;r<h;r++) {
        uint8_t *row=y+r*yp;
        int8_t *chroma=uv+(r>>sub)*cp;
        unsigned ry=r>step/2u ? r-step/2u : 0u;
        unsigned j=ry>>shift, fy=ry&(step-1u);
        const uint8_t *a=grid+j*cols, *b=j+1u<rows ? a+cols : a;
        for (unsigned i=0;i<cols;i++)
            work->line[i]=(uint8_t)((a[i]*(step-fy)+b[i]*fy)>>shift);
        work->line[cols]=work->line[cols-1u];
        for (unsigned x=0;x<w;x+=2u) {
            unsigned rx=x>step/2u ? x-step/2u : 0u;
            unsigned i=rx>>shift, fx=rx&(step-1u);
            unsigned light=(work->line[i]*(step-fx)+work->line[i+1u]*fx)>>shift;
            if (!light) continue;
            unsigned v=(row[x]+(unsigned)row[x+1u])>>1;
            unsigned fringe=(light*halation*(255u-v)+1024u)>>11;
            unsigned glow=(light*diffusion+2u)>>2;
            for (unsigned k=0;k<2u;k++) {
                unsigned c=row[x+k];
                unsigned out=c+((glow*(255u-c)+128u)>>8)+(fringe>>1);
                row[x+k]=(uint8_t)(out>255u ? 255u : out);
            }
            if (fringe && !(r&sub)) {
                int cb=chroma[x]-(int)(fringe>>2);
                int cr=chroma[x+1u]+(int)fringe;
                chroma[x]=(int8_t)(cb < -128 ? -128 : cb);
                chroma[x+1u]=(int8_t)(cr > 127 ? 127 : cr);
            }
        }
    }
    return 1;
}
#endif
