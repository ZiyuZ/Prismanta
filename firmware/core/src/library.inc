/* Storage for card-backed menus. Raw NLUT previews still use the memory-pack path. */
/* Disk film: bit 0 = favorite. Disk LUT and both RAM rows: bit 2 = unlisted.
 * In RAM bit 0 is a pending change, discarded on Back and committed on SET. */
enum { PM_UNLISTED = 4, PM_TOGGLE = 1, PM_FILM_FAVORITE = 1 };

static bool pm_favorite(const uint8_t *s) {
    return ((s[9] & PM_UNLISTED) != 0u) == ((s[9] & PM_TOGGLE) != 0u);
}
/* PMS2 byte 9, bits 3..7: film scan or LUT body style (studio/film.BodyStyle).
 * Zero follows the author's NLUT tag; one leaves the body style untouched. */
static const uint8_t pm_body_choices[] = {
    0, 0, PRISMANTA_STYLE_STD, PRISMANTA_STYLE_VIVD, PRISMANTA_STYLE_NAT,
    PRISMANTA_STYLE_MONO, PRISMANTA_STYLE_LMONO, PRISMANTA_STYLE_LMONOD,
    PRISMANTA_STYLE_SCNY, PRISMANTA_STYLE_PORT, PRISMANTA_STYLE_CUST,
    PRISMANTA_STYLE_CNED, PRISMANTA_STYLE_CNEV, PRISMANTA_STYLE_VLOG
};
static prismanta_library_t *pm_lib(const prismanta_app_t *a) {
    return a != NULL && a->lut_rec_size == 0u ? a->library : NULL;
}
static uint32_t lib_u32(const uint8_t *p) {
    return (uint32_t)pm_read_le16(p) | ((uint32_t)pm_read_le16(p + 2) << 16);
}
static void lib_put(uint8_t *p, uint32_t n, unsigned len) {
    for (unsigned i = 0u; i < len; ++i)
        p[i] = (uint8_t)(n >> (i * 8u));
}
static uint32_t lib_sum(const uint8_t *p, size_t n) {
    uint32_t h = 2166136261u;
    for (size_t i = 0u; i < n; ++i)
        h = (h ^ p[i]) * 16777619u;
    return h;
}
static void lib_copy(uint8_t *dst, const uint8_t *src, size_t n) {
    for (size_t i = 0; i < n; ++i)
        dst[i] = src[i];
}
static uint8_t *lib_row(prismanta_library_t *l, uint16_t pos) {
    return l->layout + 32u + ((size_t)pos - 1u) * 18u;
}
static const uint8_t *lib_item(const prismanta_library_t *l, uint16_t i) {
    return l->index + 12u + (size_t)(i & 4095u) * 28u;
}
/* Reuse the spare layout buffer during mount. Build chains backwards so
 * a lookup still returns the first matching catalog record. */
static void lib_build_lookup(prismanta_library_t *l) {
    for (unsigned i = 0; i < PM_LIB_ITEMS; ++i) l->work->lookup.head[i] = l->items;
    for (uint16_t i = l->items; i > 0u;) {
        --i;
        const unsigned bucket = lib_u32(lib_item(l, i)) % PM_LIB_ITEMS;
        l->work->lookup.next[i] = l->work->lookup.head[bucket];
        l->work->lookup.head[bucket] = i;
        l->work->lookup.seen[i] = 0u;
    }
}
static uint16_t lib_find(const prismanta_library_t *l, uint32_t id) {
    if (!id) return l->items;
    for (uint16_t i = l->work->lookup.head[id % PM_LIB_ITEMS]; i < l->items; i = l->work->lookup.next[i])
        if (lib_u32(lib_item(l, i)) == id) return i;
    return l->items;
}
static uint16_t pm_visible(const prismanta_app_t *a) {
    return pm_lib(a) ? pm_lib(a)->visible : a->lut_count;
}
static uint16_t pm_position(const prismanta_app_t *a, uint16_t row) {
    return pm_lib(a) && row ? pm_lib(a)->view[row - 1u] : row;
}
static uint16_t pm_cursor(const prismanta_app_t *a) {
    return pm_lib(a) ? pm_lib(a)->cursor :
        (a->tab_index == PRISMANTA_TAB_FILMS ? a->film_cursor : a->lut_cursor);
}
static const char *lib_file(unsigned n) { return (n & 1u) ? "USER1.DAT" : "USER0.DAT"; }
static uint32_t lib_valid(const uint8_t *p, int len, unsigned file) {
    if (len < 24) return 0u;
    if (lib_u32(p) != 0x32534D50u || ((p[23] >> 2) & 3u) == 3u || (p[23] >> 6) == 3u) return 0u;
    const uint32_t rev = lib_u32(p + 4);
    const uint32_t q = pm_read_le16(p + 12);
    /* The header counts LUTs only. All preceding rows are film slots. */
    const bool extended = (p[19] & 128u) != 0u;
    const unsigned header = extended ? 32u : 24u, stride = extended ? 18u : 12u;
    if ((unsigned)len < header) return 0u;
    const uint32_t rows = ((uint32_t)len - header) / stride;
    if ((rev & 1u) != file || rows > PM_LIB_ITEMS || q >= rows || (uint32_t)len != header + rows * stride)
        return 0u;
    if (extended && (p[24] > 15u || pm_read_le16(p+26) < 240u || pm_read_le16(p+26) > 10000u ||
                     pm_read_le16(p+28) > rows || pm_read_le16(p+30) > rows)) return 0u;
    if (lib_u32(p + 8) != (rev ^ lib_sum(p + 12, (size_t)len - 12u)))
        return 0u;
    /* Validate both candidates before picking the newer revision. */
    for (unsigned i = 0; i < rows - q; ++i) {
        const uint8_t *row = p + header + i * stride;
        const uint32_t id = lib_u32(row);
        if (!id || (row[9] & PM_UNLISTED)) return 0u;
        for (unsigned j = 0; j < i; ++j)
            if (lib_u32(p + header + j * stride) == id) return 0u;
    }
    return rev;
}

/* A film keeps its primary ID. The upper five flag bits select a scan in
 * catalog order. Alternate scans have category zero and share a family tag. */
static const uint8_t *lib_scan(prismanta_library_t *l, uint16_t pos, unsigned variant) {
    const uint8_t *base = lib_item(l, pm_read_le16(lib_row(l, pos) + 10));
    if (!variant) return base;
    if (!base[7] || pos > l->films) return NULL;
    for (uint16_t i = 0; i < l->items; ++i) {
        const uint8_t *r = lib_item(l, i);
        if (r[4] && !r[5] && r[7] == base[7] && !--variant) return r;
    }
    return NULL;
}

/* Load on selection only. Never evict the displayed record on a failed read. */
static int lib_fetch(prismanta_library_t *l, uint16_t pos, int select) {
    const uint8_t *row = lib_row(l, pos);
    const uint8_t *record = lib_scan(l, pos, pos <= l->films ? row[9] >> 3 : 0u);
    if (!record) return 0;
    const uint32_t id = lib_u32(record);
    if (!id)
        return 0;
    for (uint8_t i = 0; i < PM_CACHE_SIZE; ++i) {
        if (l->cached[i] == id) {
            if (select)
                l->current = i;
            return 1;
        }
    }
    char path[13] = "00000000.LUT";
    for (unsigned i = 0; i < 8u; ++i)
        path[7u - i] = "0123456789ABCDEF"[(id >> (4u * i)) & 15u];
    uint8_t *p = l->work->scratch;
    if (l->read(path, p, PM_RESOURCE_BYTES) != (int)PM_RESOURCE_BYTES || lib_u32(p) != 0x54554C4Eu ||
        pm_read_le16(p + 4) != 1u || pm_read_le16(p + 6) != PRISMANTA_NLUT_REC_SIZE ||
        (lib_sum(p, PM_RESOURCE_BYTES) ^ (pos <= l->films ? 0x80000000u : 0u)) != id)
        return 0;
    do {
        l->hand = (uint8_t)((l->hand + 1u) % PM_CACHE_SIZE);
    } while (l->hand == l->current || l->hand == l->pinned || l->hand == l->tune_pin);
    lib_copy(l->cache[l->hand], p, PM_RESOURCE_BYTES);
    l->cached[l->hand] = id;
    if (select)
        l->current = l->hand;
    return 1;
}
static void lib_step_scan(prismanta_app_t *a, int dir) {
    prismanta_library_t *l = pm_lib(a);
    if (!l || !a->lut_index || a->lut_index > l->films) return;
    uint8_t *s = lib_row(l, a->lut_index);
    const uint8_t old = s[9];
    unsigned next = old >> 3;
    if (dir == 0) next = 0;
    else if (dir > 0) {
        if (++next > 31u || !lib_scan(l, a->lut_index, next)) next = 0;
    } else if (next) --next;
    else while (next < 31u && lib_scan(l, a->lut_index, next + 1u)) ++next;
    s[9] = (uint8_t)((old & 7u) | (next << 3));
    if (!lib_fetch(l, a->lut_index, 1)) {
        s[9] = old;
        l->error = 1u;
    } else if (l->error == 1u) l->error = 0;
}
/* PMS2 row 10..11 stores 10 bits on disk. In memory, six bits share
 * the grain byte and four sit above the 12-bit catalog index. */
_Static_assert(PM_LIB_ITEMS <= 4096u, "catalog index width");
static int8_t lib_tone(unsigned bits) { return (int8_t)((int)((bits & 7u) ^ 4u) - 4); }
static uint16_t lib_photo(const prismanta_app_t *a) {
    return (uint16_t)(((unsigned)a->shadows & 7u) | (((unsigned)a->highlights & 7u) << 3) |
                      ((unsigned)a->diffusion << 6) | ((unsigned)a->halation << 8));
}
static void lib_set_photo(prismanta_app_t *a, unsigned bits) {
    a->shadows = lib_tone(bits);
    a->highlights = lib_tone(bits >> 3);
    a->diffusion = (uint8_t)((bits >> 6) & 3u);
    a->halation = (uint8_t)((bits >> 8) & 3u);
}
static unsigned lib_row_photo(const uint8_t *s) {
    return (s[8] >> 2) | (((unsigned)s[11] >> 4) << 6);
}
static void lib_pack_photo(uint8_t *s, unsigned bits) {
    s[8] = (uint8_t)((s[8] & 3u) | ((bits & 63u) << 2));
    s[11] = (uint8_t)((s[11] & 15u) | ((bits >> 6) << 4));
}
static uint8_t lib_controls(const prismanta_app_t *a) {
    const unsigned shutter = a->half_shutter_exit == 2u ? 16u : a->half_shutter_exit * 2u;
    return (uint8_t)(a->auto_apply | shutter | ((unsigned)a->transparency << 2) |
                     ((unsigned)a->large_text << 5) | ((unsigned)a->temporary_tune << 6));
}
static uint8_t lib_display(const prismanta_app_t *a) {
    return (uint8_t)(a->hide_after | (a->effect_info << 2) | (a->open_page << 4) | (a->boot_notice << 6));
}
static void lib_preferences(prismanta_app_t *a, uint8_t controls, uint8_t display) {
    a->auto_apply = controls & 1u;
    a->half_shutter_exit = (controls & 16u) ? 2u : ((controls >> 1) & 1u);
    a->transparency = (controls >> 2) & 3u;
    if (a->transparency >= PRISMANTA_TRANSPARENCY_COUNT)
        a->transparency = PRISMANTA_TRANSPARENCY_MEDIUM;
    /* Bit 4 was the dial swap option. Keep the other bits in place. */
    a->large_text = (controls & 32u) != 0u;
    a->temporary_tune = (controls & 64u) != 0u;
    a->hide_after = display & 3u;
    a->effect_info = (display >> 2) & 3u;
    a->open_page = (display >> 4) & 3u;
    a->boot_notice = (display >> 6) & 3u;
}
static void lib_store_tuning(prismanta_library_t *l, const prismanta_app_t *a) {
    if (!a->lut_index || a->lut_index > a->lut_count) return;
    uint8_t *s = lib_row(l, a->lut_index);
    if (!lib_u32(s)) return;
    const unsigned photo = lib_photo(a);
    if (lib_row_photo(s) != photo) {
        lib_pack_photo(s, photo);
        s[9] |= 2u;
    }
    const uint8_t values[5] = {a->lut_strength, (uint8_t)a->wb_warm, (uint8_t)a->wb_tint,
                               (uint8_t)a->contrast, (uint8_t)((s[8] & 252u) | a->grain_level)};
    for (unsigned j = 0; j < 5u; ++j) {
        if (s[j + 4u] != values[j]) {
            s[j + 4u] = values[j];
            s[9] |= 2u;
        }
    }
}
static int lib_select(prismanta_app_t *a, uint16_t pos) {
    prismanta_library_t *l = pm_lib(a);
    if (pos != 0u) {
        if (pos > a->lut_count || !lib_fetch(l, pos, 1)) {
            l->error = 1u;
            return 0;
        }
        const uint8_t *s = lib_row(l, pos);
        a->lut_strength = s[4];
        a->wb_warm = (int8_t)s[5];
        a->wb_tint = (int8_t)s[6];
        a->contrast = (int8_t)s[7];
        a->grain_level = s[8] & 3u;
        lib_set_photo(a, lib_row_photo(s));
        /* Last confirmed selection stays pinned until SET or half shutter. */
    }
    a->lut_cursor = pos > l->films ? (uint16_t)(pos - l->films) : 0u;
    a->film_cursor = pos <= l->films ? pos : 0u;
    a->lut_index = pos;
    l->prefetch = 0u;
    if (l->error == 1u)
        l->error = 0u;
    return 1;
}
void prismanta_library_idle(prismanta_app_t *a) {
    static const int8_t offsets[] = {1, -1, 2, -2};
    prismanta_library_t *l = pm_lib(a);
    if (!l || !a->lut_index || a->home || l->prefetch >= sizeof(offsets) / sizeof(offsets[0]))
        return;
    const int32_t i = (int32_t)l->cursor + offsets[l->prefetch++];
    if (i > 0 && i <= l->visible)
        (void)lib_fetch(l, l->view[i - 1], 0);
}

/* The active half always occupies the normal fields. Keep JPEG-only effects
 * and Quick membership shared. Bytes 12..17 hold the other mode's grade. */
static void lib_grade(uint8_t *to, const uint8_t *r) {
    lib_copy(to,r+4,4u);
    to[4] = r[9] & 0xfau;
    to[5] = r[8] >> 2;
}
static void lib_swap_grade(uint8_t *r) {
    uint8_t tmp[6];
    lib_grade(tmp,r);
    lib_copy(r+4,r+12,4u);
    r[9] = (uint8_t)((r[9] & 5u) | r[16]);
    r[8] = (uint8_t)((r[8] & 3u) | ((unsigned)r[17] << 2));
    lib_copy(r+12,tmp,6u);
}

void prismanta_video_mode(prismanta_app_t *a, bool movie) {
    prismanta_library_t *l = pm_lib(a);
    if (!l) return;
    movie = movie && (l->video.flags & PM_VIDEO_SEPARATE);
    if (movie == l->movie) return;
    if (l->temporary_pos) {
        lib_copy(lib_row(l,l->temporary_pos),l->saved_row,12u);
        l->temporary_pos = 0u;
    }
    for (uint16_t i=1; i<=a->lut_count; ++i) lib_swap_grade(lib_row(l,i));
    const uint16_t active = a->lut_index, last = a->last_lut_index;
    if (!lib_select(a,l->other_active)) {
        (void)lib_select(a,0u);
        l->error = 1u;
    }
    a->last_lut_index = l->other_last;
    l->other_active = active;
    l->other_last = last;
    l->movie = movie;
    a->previous = a->lut_index;
    a->display_ms = 0;
    if (!a->home && a->tab_index <= PRISMANTA_TAB_LUTS && a->lut_index)
        a->tab_index = a->lut_index > l->films ? PRISMANTA_TAB_LUTS : PRISMANTA_TAB_FILMS;
}

void prismanta_video_notice(prismanta_app_t *a, unsigned result) {
    prismanta_library_t *l = pm_lib(a);
    if (l) {
        l->video_notice = (uint8_t)result;
        l->notice_ms = result == PM_VIDEO_OK ? 0u : 3000u;
    }
}

int prismanta_library_mount(prismanta_app_t *a, prismanta_library_t *l, pm_workspace_t *work, pm_library_read_t read,
                            pm_library_write_t write, pm_swatch_table_t *swatches) {
    if (!a || !l || !work || !read)
        return -1;
    l->work = work;
    const int n = read("INDEX.PMI", l->index, sizeof(l->index));
    if (n < 12 || lib_u32(l->index) != 0x31494D50u)
        return -2;
    const uint32_t count = lib_u32(l->index + 4);
    if (!count || count > PM_LIB_ITEMS || (uint32_t)n != 12u + count * 28u ||
        lib_sum(l->index + 12, (size_t)n - 12u) != lib_u32(l->index + 8))
        return -2;
    l->items = (uint16_t)count;
    const int n0 = read(lib_file(0), l->layout, sizeof(l->layout));
    const int n1 = read(lib_file(1), l->work->scratch, sizeof(l->work->scratch));
    const uint32_t v0 = lib_valid(l->layout, n0, 0u), v1 = lib_valid(l->work->scratch, n1, 1u);
    if (!v0 && !v1)
        return -3;
    if (v1 > v0)
        lib_copy(l->layout, l->work->scratch, (size_t)n1);
    const uint8_t *p = l->layout;
    const bool extended = (p[19] & 128u) != 0u;
    uint16_t total = (uint16_t)(((v1 > v0 ? n1 : n0) - (extended ? 32 : 24)) / (extended ? 18 : 12));
    if (total > l->items) return -4;
    if (!extended) {
        for (uint16_t i=total; i>0; --i) {
            const uint8_t *src = p+24u+12u*(i-1u);
            uint8_t *dst = lib_row(l,i);
            for (int j=11; j>=0; --j) dst[j] = src[j];
        }
    }
    l->video = (pm_video_t){.frequency = extended ? pm_read_le16(p+26) : 500u,
                            .flags = extended ? p[24] : 0u};
    l->editing = l->video;
    l->stamp = pm_stamp_unpack(extended ? p[25] | ((unsigned)(p[20] >> 6) << 8) : 0u);
    l->editing_stamp = l->stamp;
    const unsigned ratio = (p[20] >> 2) & 15u;
    l->frame = (pm_frame_t){.ratio = (uint8_t)(ratio < PM_RATIO_COUNT ? ratio : PM_ORIGINAL)};
    l->editing_frame = l->frame;
    l->picture_row = l->picture_focus = 0u;
    l->movie = false;
    l->notice_ms = 0;
    l->films = (uint16_t)(total - pm_read_le16(p + 12));
    /* Build the in-memory catalog once. The index remains resident, tables
     * are still loaded on demand. Remap disk settings before caching the item index. */
    lib_build_lookup(l);
    for (uint16_t i = 1; i <= total; ++i) {
        uint8_t *row = lib_row(l, i);
        const uint16_t k = lib_find(l, lib_u32(row));
        if (k == l->items || l->work->lookup.seen[k]) return -4;
        l->work->lookup.seen[k] = 1u;
        const uint8_t *r = lib_item(l, k);
        if ((r[4] != 0u) != (i <= l->films) || row[4] > 100u || (int8_t)row[5] < -12 ||
            (int8_t)row[5] > 12 || (int8_t)row[6] < -12 || (int8_t)row[6] > 12 || (int8_t)row[7] < -20 ||
            (int8_t)row[7] > 20 || row[8] >= PRISMANTA_GRAIN_COUNT)
            return -4;
        if (i > l->films && (row[9] >> 3) >= sizeof(pm_body_choices)) return -4;
        /* Film bit 0 is a favorite on disk. Normalize to the LUT flags in RAM. */
        if (i <= l->films && !(row[9] & PM_FILM_FAVORITE)) row[9] |= PM_UNLISTED;
        row[9] &= (uint8_t)~PM_TOGGLE;
        const unsigned bits = pm_read_le16(row + 10);
        if (bits > 1023u || lib_tone(bits) == -4 || lib_tone(bits >> 3) == -4) return -4;
        lib_put(row + 10, k, 2u);
        lib_pack_photo(row, bits);
        if (i <= l->films && (!r[5] || !lib_scan(l, i, row[9] >> 3))) return -4;
        if (!(l->video.flags & PM_VIDEO_SEPARATE)) lib_grade(row+12,row);
        else if (row[12]>100u || (int8_t)row[13]<-12 || (int8_t)row[13]>12 ||
                 (int8_t)row[14]<-12 || (int8_t)row[14]>12 ||
                 (int8_t)row[15]<-20 || (int8_t)row[15]>20 || (row[16]&5u) || row[17]>63u ||
                 lib_tone(row[17])==-4 || lib_tone(row[17]>>3)==-4 ||
                 (i <= l->films ? !lib_scan(l,i,row[16]>>3) : (row[16]>>3)>=sizeof(pm_body_choices))) return -4;
    }
    for (uint16_t i = 0; i < l->items; ++i) {
        const uint8_t *r = lib_item(l, i);
        if (r[4] || l->work->lookup.seen[i]) continue;
        if (total >= PM_LIB_ITEMS) return -4;
        uint8_t *row = lib_row(l, ++total);
        lib_copy(row, r, 4u);
        row[4] = 100u;
        row[5] = row[6] = row[7] = 0u;
        row[8] = r[6] & 3u;
        row[9] = PM_UNLISTED;
        lib_put(row + 10, i, 2u);
        lib_grade(row+12,row);
    }
    /* Optional PMW1 colors cover the entire index, independently of the
     * working set of full LUTs. Rendering never calls the SD driver. */
    l->swatches = NULL;
    const size_t bytes = 10u * count;
    if (swatches && read("SWATCH.PMI", swatches->bytes, sizeof(swatches->bytes)) == (int)(bytes+12u) &&
        lib_u32(swatches->bytes) == 0x31574D50u &&
        lib_u32(swatches->bytes+4) == lib_u32(l->index+8) &&
        lib_u32(swatches->bytes+8) == lib_sum(swatches->bytes+12,bytes))
        l->swatches = swatches;
    l->read = read;
    l->write = write;
    l->groups[0] = l->groups[1] = l->filter = 0u;
    l->cursor = l->visible = 0u;
    l->tune_pin = l->pinned = PM_CACHE_SIZE;
    l->heading_count = 0u;
    l->batching = 0u;
    l->temporary_pos = 0u;
    l->pending_steps = 0;
    for (unsigned tab = 0; tab < 2u; ++tab)
        for (unsigned g = 0; g < PM_MENU_GROUPS; ++g) l->remembered[tab][g] = 0u;
    l->error = 0u;
    l->hand = 0u;
    l->current = 0u;
    l->prefetch = 0u;
    for (unsigned i = 0; i < PM_CACHE_SIZE; ++i)
        l->cached[i] = 0u;
    a->lut_rec_size = 0u;
    a->library = l;
    a->lut_count = total;
    if (p[18] < PRISMANTA_TRIGGER_COUNT) a->trigger_mode = p[18];
    a->lang_id = p[21] & 1u;
    a->efc_unlock = (p[21] & 2u) != 0u;
    a->accent_mode = p[20] % PRISMANTA_ACCENT_COUNT;
    lib_preferences(a, p[19], p[23]);
    a->update_mode = p[22] < PRISMANTA_UPDATE_COUNT ? p[22] : (uint8_t)PRISMANTA_UPDATE_PROMPT;
    a->home = true;
    a->last_lut_index = pm_read_le16(p + 16);
    if (a->last_lut_index > total) a->last_lut_index = 0u;
    const uint16_t pos = pm_read_le16(p + 14);
    if (!a->auto_apply || pos > total || !lib_select(a, pos))
        (void)lib_select(a, 0u);
    if (a->lut_index > l->films && (lib_row(l, pos)[9] & PM_UNLISTED))
        l->groups[1] = 1u;
    a->previous = a->lut_index;
    l->other_active = extended && a->auto_apply ? pm_read_le16(p+28) : 0u;
    l->other_last = extended ? pm_read_le16(p+30) : 0u;
    return 0;
}

int prismanta_library_save(prismanta_app_t *a) {
    prismanta_library_t *l = pm_lib(a);
    if (!l)
        return 0;
    lib_store_tuning(l, a);
    uint8_t *p = l->layout;
    /* A USB write can replace the library while this menu still holds the
     * old index. Never overwrite Studio's newer slot on close or reload. */
    const uint32_t old = lib_u32(p + 4);
    const unsigned slot = (old + 1u) & 1u;
    const int size = l->read(lib_file(slot), l->work->scratch, PM_LAYOUT_BYTES);
    if (lib_valid(l->work->scratch, size, slot) > old) {
        l->error = 2u;
        return -1;
    }
    /* Compact the working catalog only at commit. Unpinned LUTs need a
     * persistent row only while selected or when they carry custom tuning. */
    uint8_t *out = l->work->scratch;
    lib_copy(out, p, 24u);
    lib_put(out + 14, 0u, 4u);
    const unsigned stamp = pm_stamp_pack(l->stamp);
    const bool extended = stamp || l->video.flags || l->video.frequency != 500u;
    const bool separate = (l->video.flags & PM_VIDEO_SEPARATE) != 0u;
    const unsigned header = extended ? 32u : 24u, stride = extended ? 18u : 12u;
    if (extended) {
        lib_put(out+24,l->video.flags,2u);
        out[25] = (uint8_t)stamp;
        lib_put(out+26,l->video.frequency,2u);
        lib_put(out+28,0u,4u);
    }
    uint16_t count = 0u;
    for (uint16_t i = 1; i <= a->lut_count; ++i) {
        const uint8_t *row = lib_row(l,i);
        const uint8_t *active = i == l->temporary_pos ? l->saved_row : row;
        if (i > l->films && active[9] == PM_UNLISTED && i != a->lut_index && i != a->last_lut_index &&
            !(separate && (row[16] || i == l->other_active || i == l->other_last))) continue;
        uint8_t *dest = out + header + (size_t)count * stride;
        lib_copy(dest, active, 12u);
        if (extended) {
            if (separate) lib_copy(dest+12,row+12,6u);
            else lib_grade(dest+12,active);
            if (l->movie) lib_swap_grade(dest);
        }
        lib_put(dest + 10, lib_row_photo(dest), 2u);
        if (i <= l->films)
            dest[9] = (uint8_t)((dest[9] & 0xfau) | ((active[9] & PM_UNLISTED) ? 0u : PM_FILM_FAVORITE));
        dest[8] &= 3u;
        ++count;
        if (i == a->lut_index) lib_put(out + (l->movie ? 28 : 14), count, 2u);
        if (i == a->last_lut_index) lib_put(out + (l->movie ? 30 : 16), count, 2u);
        if (separate && i == l->other_active) lib_put(out + (l->movie ? 14 : 28), count, 2u);
        if (separate && i == l->other_last) lib_put(out + (l->movie ? 16 : 30), count, 2u);
    }
    lib_put(out + 12, count - l->films, 2u);
    out[18] = a->trigger_mode;
    out[19] = (uint8_t)(lib_controls(a) | (extended ? 128u : 0u));
    out[20] = (uint8_t)(a->accent_mode | ((unsigned)l->frame.ratio << 2) | ((stamp >> 8) << 6));
    out[21] = (uint8_t)(a->lang_id | (a->efc_unlock ? 2u : 0u));
    out[22] = a->update_mode;
    out[23] = lib_display(a);
    const size_t len = header + stride * (size_t)count;
    const uint32_t sum = lib_sum(l->work->scratch + 12, len - 12u);
    if (lib_u32(p + 8) == (sum ^ old)) {
        if (l->error == 2u) l->error = 0u;
        return 0;
    }
    if (!l->write || old == UINT32_MAX) {
        l->error = 2u;
        return -1;
    }
    const uint32_t next = old + 1u;
    lib_put(l->work->scratch + 4, next, 4);
    lib_put(l->work->scratch + 8, sum ^ next, 4);
    if (l->write(lib_file(next), l->work->scratch, len) != (int)len) {
        l->error = 2u;
        return -1;
    }
    lib_copy(p, l->work->scratch, 12u);
    l->error = 0u;
    return 0;
}
