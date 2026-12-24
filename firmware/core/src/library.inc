/* Storage for card-backed menus. Raw NLUT previews still use the memory-pack path. */
enum { PM_NORMAL, PM_ACTIONS, PM_PICK, PM_MOVE };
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
    return l->layout + 24u + ((size_t)pos - 1u) * 12u;
}
static const uint8_t *lib_item(const prismanta_library_t *l, uint16_t i) {
    return l->index + 12u + (size_t)i * 28u;
}
static const uint8_t *lib_find(const prismanta_library_t *l, uint32_t id) {
    if (id != 0u) {
        for (uint16_t i = 0; i < l->items; ++i) {
            const uint8_t *r = lib_item(l, i);
            if (lib_u32(r) == id)
                return r;
        }
    }
    return NULL;
}
static uint16_t pm_films(const prismanta_app_t *a) { return pm_lib(a) ? PM_FILM_SLOTS : a->lut_count; }
static uint16_t pm_quick(const prismanta_app_t *a) {
    return pm_lib(a) ? (uint16_t)(a->lut_count - PM_FILM_SLOTS) : a->lut_count;
}
static uint16_t pm_lut_pos(const prismanta_app_t *a, uint16_t row) {
    return pm_lib(a) && row ? (uint16_t)(PM_FILM_SLOTS + row) : row;
}
static const char *lib_file(unsigned n) { return (n & 1u) ? "USER1.DAT" : "USER0.DAT"; }
static uint32_t lib_valid(const uint8_t *p, int len, unsigned file) {
    if (len < 24) return 0u;
    if (lib_u32(p) != 0x32534D50u) return 0u;
    const uint32_t rev = lib_u32(p + 4);
    const uint32_t q = pm_read_le16(p + 12);
    if ((rev & 1u) != file || q > PM_LIB_ITEMS || (uint32_t)len != 24u + (q + PM_FILM_SLOTS) * 12u)
        return 0u;
    if (lib_u32(p + 8) != (rev ^ lib_sum(p + 12, (size_t)len - 12u)))
        return 0u;
    /* Validate both candidates before picking the newer revision. */
    for (unsigned i = 0; i < PM_FILM_SLOTS; ++i) {
        const uint8_t *row = p + 24u + i * 12u;
        const uint32_t id = lib_u32(row);
        if (!id || (row[9] & 1u)) return 0u;
        for (unsigned j = 0; j < i; ++j)
            if (lib_u32(p + 24u + j * 12u) == id) return 0u;
    }
    return rev;
}

/* Load on selection only. Never evict the displayed record on a failed read. */
static int lib_fetch(prismanta_library_t *l, uint16_t pos, int select) {
    const uint32_t id = lib_u32(lib_row(l, pos));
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
    uint8_t *p = l->scratch;
    if (l->read(path, p, PM_RESOURCE_BYTES) != (int)PM_RESOURCE_BYTES || lib_u32(p) != 0x54554C4Eu ||
        pm_read_le16(p + 4) != 1u || pm_read_le16(p + 6) != PRISMANTA_NLUT_REC_SIZE ||
        (lib_sum(p, PM_RESOURCE_BYTES) ^ (pos <= PM_FILM_SLOTS ? 0x80000000u : 0u)) != id)
        return 0;
    do {
        l->hand = (uint8_t)((l->hand + 1u) % PM_CACHE_SIZE);
    } while (l->hand == l->current);
    lib_copy(l->cache[l->hand], p, PM_RESOURCE_BYTES);
    l->cached[l->hand] = id;
    if (select)
        l->current = l->hand;
    return 1;
}
static void lib_store_tuning(prismanta_app_t *a) {
    prismanta_library_t *l = pm_lib(a);
    if (!l || !a->lut_index || a->lut_index > a->lut_count)
        return;
    uint8_t *s = lib_row(l, a->lut_index);
    if (!lib_u32(s))
        return;
    const uint8_t values[5] = {a->lut_strength, (uint8_t)a->wb_warm, (uint8_t)a->wb_tint,
                               (uint8_t)a->contrast, a->grain_level};
    for (unsigned j = 0; j < 5u; ++j) {
        if (s[j + 4u] != values[j]) {
            s[j + 4u] = values[j];
            s[9] |= 2u;
            l->dirty = 1u;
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
        a->grain_level = s[8];
        a->last_lut_index = pos;
    }
    a->lut_cursor = pos > PM_FILM_SLOTS ? (uint16_t)(pos - PM_FILM_SLOTS) : 0u;
    a->film_cursor = pos <= PM_FILM_SLOTS ? pos : 0u;
    a->lut_index = pos;
    l->prefetch = 0u;
    if (l->error == 1u)
        l->error = 0u;
    return 1;
}
void prismanta_library_idle(prismanta_app_t *a) {
    prismanta_library_t *l = pm_lib(a);
    if (!l || !a->lut_index || l->mode || l->prefetch >= 4u)
        return;
    static const int8_t offsets[] = {1, -1, 2, -2};
    const int32_t i = (int32_t)a->lut_index + offsets[l->prefetch++];
    if (i > 0 && i <= a->lut_count && (i <= (int32_t)PM_FILM_SLOTS) == (a->lut_index <= PM_FILM_SLOTS))
        (void)lib_fetch(l, (uint16_t)i, 0);
}

int prismanta_library_mount(prismanta_app_t *a, prismanta_library_t *l, pm_library_read_t read,
                            pm_library_write_t write) {
    if (!a || !l || !read)
        return -1;
    const int n = read("INDEX.PMI", l->index, sizeof(l->index));
    if (n < 12 || lib_u32(l->index) != 0x31494D50u)
        return -2;
    const uint32_t count = lib_u32(l->index + 4);
    if (!count || count > PM_LIB_ITEMS || (uint32_t)n != 12u + count * 28u ||
        lib_sum(l->index + 12, (size_t)n - 12u) != lib_u32(l->index + 8))
        return -2;
    l->items = (uint16_t)count;
    const int n0 = read(lib_file(0), l->layout, sizeof(l->layout));
    const int n1 = read(lib_file(1), l->scratch, sizeof(l->scratch));
    const uint32_t v0 = lib_valid(l->layout, n0, 0u), v1 = lib_valid(l->scratch, n1, 1u);
    if (!v0 && !v1)
        return -3;
    if (v1 > v0)
        lib_copy(l->layout, l->scratch, (size_t)n1);
    const uint8_t *p = l->layout;
    const uint16_t total = (uint16_t)(PM_FILM_SLOTS + pm_read_le16(p + 12));
    for (uint16_t i = 1; i <= total; ++i) {
        const uint8_t *s = lib_row(l, i);
        const uint8_t *r = lib_find(l, lib_u32(s));
        if (!r || (r[4] != 0u) != (i <= PM_FILM_SLOTS) || s[4] > 100u || (int8_t)s[5] < -12 ||
            (int8_t)s[5] > 12 || (int8_t)s[6] < -12 || (int8_t)s[6] > 12 || (int8_t)s[7] < -20 ||
            (int8_t)s[7] > 20 || s[8] >= PRISMANTA_GRAIN_COUNT)
            return -4;
    }
    l->read = read;
    l->write = write;
    l->mode = PM_NORMAL;
    l->dirty = 0u;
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
    a->accent_mode = p[20] % PRISMANTA_ACCENT_COUNT;
    a->auto_apply = p[19] & 1u;
    a->half_shutter_exit = (p[19] >> 1) & 1u;
    a->lut_cursor = total > PM_FILM_SLOTS ? 1u : 0u;
    a->last_lut_index = pm_read_le16(p + 16);
    if (a->last_lut_index > total) a->last_lut_index = 0u;
    const uint16_t pos = pm_read_le16(p + 14);
    if (!a->auto_apply || pos > total || !lib_select(a, pos))
        (void)lib_select(a, 0u);
    return 0;
}

int prismanta_library_save(prismanta_app_t *a) {
    prismanta_library_t *l = pm_lib(a);
    if (!l)
        return 0;
    lib_store_tuning(a);
    uint8_t *p = l->layout;
    lib_put(p + 12, pm_quick(a), 2);
    lib_put(p + 14, a->lut_index, 2);
    lib_put(p + 16, a->last_lut_index, 2);
    p[18] = a->trigger_mode;
    p[19] = (uint8_t)(a->auto_apply | (a->half_shutter_exit << 1));
    p[20] = a->accent_mode;
    p[21] = a->lang_id;
    const size_t len = 24u + 12u * (size_t)a->lut_count;
    const uint32_t sum = lib_sum(p + 12, len - 12u), old = lib_u32(p + 4);
    if (lib_u32(p + 8) == (sum ^ old)) {
        l->dirty = 0u;
        return 0;
    }
    if (!l->write || old == UINT32_MAX) {
        l->error = 2u;
        return -1;
    }
    const uint32_t next = old + 1u;
    lib_copy(l->scratch, p, len);
    lib_put(l->scratch + 4, next, 4);
    lib_put(l->scratch + 8, sum ^ next, 4);
    if (l->write(lib_file(next), l->scratch, len) != (int)len) {
        l->error = 2u;
        return -1;
    }
    lib_copy(p, l->scratch, 12u);
    l->dirty = 0u;
    l->error = 0u;
    return 0;
}
