#ifndef PRISMANTA_PHOTO_H
#define PRISMANTA_PHOTO_H
#include <stdint.h>
#include <stddef.h>

/* Integer-only optical Highlight Diffusion (Black Mist / HDF) and film-base
 * red-orange Halation for YUV422 (sub=0) and YUV420 (sub=1) still images.
 * Shared by the G100D camera firmware and Studio preview. Zero float, zero
 * 64-bit division, zero static BSS: caller supplies transient scratch memory. */

static inline int pm_clamp_i(int v, int lo, int hi) {
    return v < lo ? lo : (v > hi ? hi : v);
}

static inline unsigned pm_photo_grid_shift(unsigned w) {
    if (w >= 3200u) return 4u;
    if (w >= 1600u) return 3u;
    if (w >= 800u)  return 2u;
    return 1u;
}

static inline size_t pm_photo_scratch_bytes(unsigned w, unsigned h,
                                            unsigned diffusion, unsigned halation) {
    if (w < 64u || h < 64u || w > 6144u || h > 4608u ||
        diffusion > 3u || halation > 3u || !(diffusion | halation))
        return 0u;
    const unsigned shf = pm_photo_grid_shift(w);
    const unsigned step = 1u << shf;
    const size_t sw = (size_t)((w + step - 1u) >> shf);
    const size_t sh = (size_t)((h + step - 1u) >> shf);
    const size_t n = sw * sh;
    const size_t planes = (diffusion && halation) ? 6u : (diffusion ? 5u : 3u);
    return (planes * n * sizeof(int16_t) + 63u) & ~(size_t)63u;
}

static inline void pm_blur_h(const int16_t *src, int16_t *dst, int w, int h, int rad) {
    if (rad <= 0) {
        const int n = w * h;
        for (int i = 0; i < n; ++i) dst[i] = src[i];
        return;
    }
    const int div = 2 * rad + 1;
    const int inv = (65536 + (div >> 1)) / div;
    for (int y = 0; y < h; ++y) {
        const int16_t *sr = src + y * w;
        int16_t *dr = dst + y * w;
        int sum = (int)sr[0] * (rad + 1);
        for (int i = 1; i <= rad; ++i) {
            const int ix = i < w ? i : (w - 1);
            sum += (int)sr[ix];
        }
        for (int x = 0; x < w; ++x) {
            const int v = sum >= 0 ? ((sum * inv + 32768) >> 16)
                                   : -(((-sum) * inv + 32768) >> 16);
            dr[x] = (int16_t)v;
            const int xr = (x + rad + 1 < w) ? (x + rad + 1) : (w - 1);
            const int xl = (x - rad >= 0) ? (x - rad) : 0;
            sum += (int)sr[xr] - (int)sr[xl];
        }
    }
}

static inline void pm_blur_v(const int16_t *src, int16_t *dst, int w, int h, int rad) {
    if (rad <= 0) {
        const int n = w * h;
        for (int i = 0; i < n; ++i) dst[i] = src[i];
        return;
    }
    const int div = 2 * rad + 1;
    const int inv = (65536 + (div >> 1)) / div;
    for (int x = 0; x < w; ++x) {
        int sum = (int)src[x] * (rad + 1);
        for (int i = 1; i <= rad; ++i) {
            const int iy = i < h ? i : (h - 1);
            sum += (int)src[iy * w + x];
        }
        for (int y = 0; y < h; ++y) {
            const int v = sum >= 0 ? ((sum * inv + 32768) >> 16)
                                   : -(((-sum) * inv + 32768) >> 16);
            dst[y * w + x] = (int16_t)v;
            const int yb = (y + rad + 1 < h) ? (y + rad + 1) : (h - 1);
            const int yt = (y - rad >= 0) ? (y - rad) : 0;
            sum += (int)src[yb * w + x] - (int)src[yt * w + x];
        }
    }
}

static inline void pm_gauss3(const int16_t *src, int16_t *out, int16_t *tmp,
                             int w, int h, int rad) {
    pm_blur_h(src, tmp, w, h, rad);
    pm_blur_v(tmp, out, w, h, rad);
    pm_blur_h(out, tmp, w, h, rad);
    pm_blur_v(tmp, out, w, h, rad);
    pm_blur_h(out, tmp, w, h, rad);
    pm_blur_v(tmp, out, w, h, rad);
}

static inline void pm_dual_lobe(int16_t *src_io, int16_t *out_l1, int16_t *tmp,
                                int w, int h, int r1, int g1, int r2, int g2, int rshift) {
    const int n = w * h;
    pm_gauss3(src_io, out_l1, tmp, w, h, r1);
    pm_gauss3(src_io, src_io, tmp, w, h, r2);
    for (int i = 0; i < n; ++i) {
        const int v = ((int)out_l1[i] * g1 + (int)src_io[i] * g2) >> rshift;
        src_io[i] = (int16_t)pm_clamp_i(v, -32000, 32000);
    }
}

static inline int pm_photo_process(uint8_t *y_plane, int8_t *uv_plane,
                                   unsigned w, unsigned h, unsigned yp, unsigned cp,
                                   unsigned sub, unsigned diffusion, unsigned halation,
                                   void *scratch, size_t scratch_bytes) {
    if (!y_plane || !uv_plane || !scratch ||
        w < 64u || h < 64u || w > 6144u || h > 4608u ||
        ((w | h) & 1u) || yp < w || cp < w || yp > 16384u || cp > 16384u ||
        sub > 1u || diffusion > 3u || halation > 3u || !(diffusion | halation))
        return 0;

    const size_t need = pm_photo_scratch_bytes(w, h, diffusion, halation);
    if (!need || scratch_bytes < need) return 0;

    const unsigned shf = pm_photo_grid_shift(w);
    const int step = (int)(1u << shf);
    const int sw = (int)((w + (unsigned)step - 1u) >> shf);
    const int sh = (int)((h + (unsigned)step - 1u) >> shf);
    const int n = sw * sh;

    int16_t *p0 = (int16_t *)scratch;
    int16_t *p1 = p0 + n;
    int16_t *p2 = p1 + n;
    int16_t *g_by  = diffusion ? p0 : NULL;
    int16_t *g_bcb = diffusion ? p1 : NULL;
    int16_t *g_bcr = diffusion ? p2 : NULL;
    int16_t *work  = diffusion ? (p2 + n) : p1;
    int16_t *tmp   = diffusion ? (work + n) : p2;
    int16_t *g_hal = halation ? (diffusion ? (tmp + n) : p0) : NULL;

    /* Pass 1: Peak-channel highlight extraction & area-averaged downsample. */
    const int sstep = (step >= 4) ? 2 : 1;
    const int iw = (int)w;
    const int ih = (int)h;
    int any_highlight = 0;

    for (int gy = 0; gy < sh; ++gy) {
        const int y0 = gy << shf;
        const int y1 = (y0 + step < ih) ? (y0 + step) : ih;
        for (int gx = 0; gx < sw; ++gx) {
            const int x0 = gx << shf;
            const int x1 = (x0 + step < iw) ? (x0 + step) : iw;
            int sy = 0, scb = 0, scr = 0, shal = 0, cnt = 0;
            for (int y = y0; y < y1; y += sstep) {
                const uint8_t *yr = y_plane + (size_t)y * yp;
                const int8_t *uvr = uv_plane + (size_t)((unsigned)y >> sub) * cp;
                for (int x = x0; x < x1; x += sstep) {
                    const int yv = (int)yr[x];
                    const int uvx = x & ~1;
                    const int cb = (int)uvr[uvx];
                    const int cr = (int)uvr[uvx + 1];
                    const int re = yv + cr + (cr >> 2) + (cr >> 3);
                    const int be = yv + cb + (cb >> 1) + (cb >> 2);
                    int pk = yv;
                    if (re > pk) pk = re;
                    if (be > pk) pk = be;
                    if (pk > 255) pk = 255;

                    if (diffusion && pk > 162) {
                        const int ex = pk - 162;
                        const int e = (ex * ex * 135) >> 8;
                        sy += e;
                        scb += (cb * e) >> 8;
                        scr += (cr * e) >> 8;
                    }
                    if (halation && pk > 202) {
                        const int ex = pk - 202;
                        shal += (ex * ex * 420) >> 8;
                    }
                    ++cnt;
                }
            }
            const int idx = gy * sw + gx;
            if (cnt > 0) {
                if (diffusion) {
                    const int vy = sy / cnt;
                    if (vy) any_highlight = 1;
                    g_by[idx]  = (int16_t)vy;
                    g_bcb[idx] = (int16_t)(scb / cnt);
                    g_bcr[idx] = (int16_t)(scr / cnt);
                }
                if (halation) {
                    const int vh = shal / cnt;
                    if (vh) any_highlight = 1;
                    g_hal[idx] = (int16_t)vh;
                }
            } else {
                if (diffusion) { g_by[idx] = 0; g_bcb[idx] = 0; g_bcr[idx] = 0; }
                if (halation) { g_hal[idx] = 0; }
            }
        }
    }

    if (!any_highlight) return 1;

    /* Pass 2: Dual-lobe Gaussian PSF + color-coupled soft compression. */
    if (diffusion) {
        static const uint8_t gt_tab[4] = {0u, 62u, 128u, 210u};
        static const uint8_t gw_tab[4] = {0u, 48u, 108u, 185u};
        int rt = sw / 54; if (rt < 2) rt = 2;
        int rw = sw / 14; if (rw < 6) rw = 6;
        const int gt = (int)gt_tab[diffusion];
        const int gw = (int)gw_tab[diffusion];

        pm_dual_lobe(g_by,  work, tmp, sw, sh, rt, gt, rw, gw, 10);
        pm_dual_lobe(g_bcb, work, tmp, sw, sh, rt, gt, rw, gw, 10);
        pm_dual_lobe(g_bcr, work, tmp, sw, sh, rt, gt, rw, gw, 10);

        for (int i = 0; i < n; ++i) {
            const int ry = (int)g_by[i];
            if (ry <= 0) {
                g_by[i] = 0; g_bcb[i] = 0; g_bcr[i] = 0;
                continue;
            }
            int cy = (ry * 260) / (ry + 220);
            if (cy > 240) cy = 240;
            const int denom = ry + 12;
            const int ccb = ((int)g_bcb[i] * cy * 218) / (denom * 256);
            const int ccr = ((int)g_bcr[i] * cy * 218) / (denom * 256);
            g_by[i]  = (int16_t)cy;
            g_bcb[i] = (int16_t)pm_clamp_i(ccb, -128, 127);
            g_bcr[i] = (int16_t)pm_clamp_i(ccr, -128, 127);
        }
    }

    if (halation) {
        static const uint8_t hg_tab[4] = {0u, 52u, 92u, 140u};
        int rh1 = sw / 85; if (rh1 < 2) rh1 = 2;
        int rh2 = sw / 32; if (rh2 < 4) rh2 = 4;
        const int hg = (int)hg_tab[halation];

        pm_dual_lobe(g_hal, work, tmp, sw, sh, rh1, 180, rh2, 110, 10);
        for (int i = 0; i < n; ++i) {
            const int rh = ((int)g_hal[i] * hg) >> 8;
            if (rh <= 0) { g_hal[i] = 0; continue; }
            int ch = (rh * 255) / (rh + 180);
            if (ch > 240) ch = 240;
            g_hal[i] = (int16_t)ch;
        }
    }

    /* Pass 3: Bilinear upsample + blend with zero-span culling. */
    const int max_fy = (sh - 1) << 8;
    const int max_fx = (sw - 1) << 8;
    const int half_step = step >> 1;

    for (int y = 0; y < ih; ++y) {
        int fy = (((y * 2 + 1) << 7) >> shf) - 128;
        if (fy < 0) fy = 0;
        else if (fy > max_fy) fy = max_fy;
        const int gy0 = fy >> 8;
        const int wy = fy & 255;
        const int iwy = 256 - wy;
        const int gy1 = (gy0 + 1 < sh) ? (gy0 + 1) : gy0;
        const int row0 = gy0 * sw;
        const int row1 = gy1 * sw;

        uint8_t *yr = y_plane + (size_t)y * yp;
        const int do_uv = (sub == 0u) || ((y & 1) == 0);
        int8_t *uvr = do_uv ? (uv_plane + (size_t)((unsigned)y >> sub) * cp) : NULL;

        int x = 0;
        while (x < iw) {
            const int fx0 = (((x * 2 + 1) << 7) >> shf) - 128;
            int gx0, gx1, x_end;
            if (fx0 < 0) {
                gx0 = 0; gx1 = 0;
                x_end = half_step;
            } else if (fx0 >= max_fx) {
                gx0 = sw - 1; gx1 = sw - 1;
                x_end = iw;
            } else {
                gx0 = fx0 >> 8;
                gx1 = gx0 + 1;
                x_end = (gx1 << shf) + half_step;
            }
            if (x_end <= x) x_end = x + 1;
            if (x_end > iw) x_end = iw;

            int hy0 = 0, hy1 = 0, hcb0 = 0, hcb1 = 0, hcr0 = 0, hcr1 = 0;
            int hh0 = 0, hh1 = 0;
            if (diffusion) {
                hy0  = ((int)g_by[row0 + gx0]  * iwy + (int)g_by[row1 + gx0]  * wy + 128) >> 8;
                hy1  = ((int)g_by[row0 + gx1]  * iwy + (int)g_by[row1 + gx1]  * wy + 128) >> 8;
                hcb0 = ((int)g_bcb[row0 + gx0] * iwy + (int)g_bcb[row1 + gx0] * wy + 128) >> 8;
                hcb1 = ((int)g_bcb[row0 + gx1] * iwy + (int)g_bcb[row1 + gx1] * wy + 128) >> 8;
                hcr0 = ((int)g_bcr[row0 + gx0] * iwy + (int)g_bcr[row1 + gx0] * wy + 128) >> 8;
                hcr1 = ((int)g_bcr[row0 + gx1] * iwy + (int)g_bcr[row1 + gx1] * wy + 128) >> 8;
            }
            if (halation) {
                hh0 = ((int)g_hal[row0 + gx0] * iwy + (int)g_hal[row1 + gx0] * wy + 128) >> 8;
                hh1 = ((int)g_hal[row0 + gx1] * iwy + (int)g_hal[row1 + gx1] * wy + 128) >> 8;
            }

            if ((hy0 | hy1 | hh0 | hh1) == 0) {
                x = x_end;
                continue;
            }

            int wx = (gx0 == gx1) ? 0 : (fx0 & 255);
            const int dwx = (gx0 == gx1) ? 0 : (256 >> shf);

            for (; x < x_end; ++x, wx += dwx) {
                const int iwx = 256 - wx;
                const int y_orig = (int)yr[x];
                int y_new = y_orig;
                const int inv_y = 255 - y_orig;
                int d_cb = 0, d_cr = 0;

                const int uv_here = do_uv && ((x & 1) == 0) && (x + 1 < iw);
                if (diffusion) {
                    const int hy = (hy0 * iwx + hy1 * wx + 128) >> 8;
                    if (hy > 0) {
                        y_new += (hy * (255 - y_new)) >> 8;
                        if (uv_here) {
                            const int hcb = (hcb0 * iwx + hcb1 * wx + 128) >> 8;
                            const int hcr = (hcr0 * iwx + hcr1 * wx + 128) >> 8;
                            d_cb += (hcb * inv_y) >> 8;
                            d_cr += (hcr * inv_y) >> 8;
                        }
                    }
                }

                if (halation) {
                    const int hh = (hh0 * iwx + hh1 * wx + 128) >> 8;
                    if (hh > 0) {
                        const int ring = (hh * inv_y) >> 8;
                        y_new += (ring * 90) >> 8;
                        if (uv_here) {
                            d_cr += (ring * 165) >> 8;
                            d_cb -= (ring * 68) >> 8;
                        }
                    }
                }

                if (y_new > 255) y_new = 255;
                yr[x] = (uint8_t)y_new;

                if (uv_here && (d_cb | d_cr)) {
                    const int cb = (int)uvr[x] + d_cb;
                    const int cr = (int)uvr[x + 1] + d_cr;
                    uvr[x]     = (int8_t)pm_clamp_i(cb, -128, 127);
                    uvr[x + 1] = (int8_t)pm_clamp_i(cr, -128, 127);
                }
            }
        }
    }

    return 1;
}
#endif
