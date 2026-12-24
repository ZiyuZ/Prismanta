/* Shooting menus. The shelf contains positions, never copies of LUT tables. */
static bool pm_picker(const prismanta_app_t *a) {
    return !a->home && a->tab_index <= PRISMANTA_TAB_LUTS;
}

static uint8_t pm_group_count(const prismanta_app_t *a) {
    return pm_lib(a) && pm_lib(a)->heading_count ? pm_lib(a)->heading_count : 1u;
}
static int pm_group_columns(const prismanta_app_t *a) {
    return pm_clamp_i32(pm_group_count(a), 1, 5);
}
static uint8_t pm_group_for_lut(uint8_t type) {
    return type == 11u ? 4u : type == 12u ? 3u : 2u;
}
static int pm_heading_index(const prismanta_library_t *l) {
    if (l) for (unsigned i = 0; i < l->heading_count; ++i)
        if (l->headings[i] == l->filter) return (int)i;
    return 0;
}
static const char *pm_group_label(const prismanta_app_t *a, int group) {
    static const char *const zh[] = {"全部","负片","反转片","电影","黑白","拍立得","创意","快捷","全部","创意","色彩转换","自定义"};
    static const char *const en[] = {"All","Negative","Slide","Cinema","Mono","Instant","Creative","Quick","All","Creative","Conversion","Custom"};
    const prismanta_library_t *l = pm_lib(a);
    const int id = l && l->heading_count ? l->headings[group] + (a->tab_index == PRISMANTA_TAB_FILMS ? 0 : 7) : 0;
    return pm_tr(a->lang_id, zh[id], en[id]);
}
static int32_t pm_group_start(const prismanta_app_t *a) {
    return pm_group_count(a) > 5u ? pm_clamp_i32(pm_heading_index(pm_lib(a)) - 2, 0, pm_group_count(a) - 5) : 0;
}

static bool pm_listed(const uint8_t *s) {
    return ((s[9] & PM_UNLISTED) != 0u) == ((s[9] & PM_TOGGLE) != 0u);
}

static void pm_headings(prismanta_app_t *a) {
    prismanta_library_t *l = pm_lib(a);
    const bool films = a->tab_index == PRISMANTA_TAB_FILMS;
    const uint16_t end = films ? l->films : a->lut_count;
    unsigned mask = films ? 1u : 2u;
    for (uint16_t i = films ? 1u : (uint16_t)(l->films + 1u); i <= end; ++i) {
        const uint8_t *row = lib_row(l, i);
        const uint8_t type = lib_item(l, pm_read_le16(row + 10))[5];
        if (type == 255u) continue;
        if (!films && pm_listed(row)) mask |= 1u;
        const unsigned id = films ? type : pm_group_for_lut(type);
        if (id < 7u) mask |= 1u << id;
    }
    l->heading_count = 0;
    for (uint8_t i = 0; i < 7u; ++i)
        if (mask & (1u << i)) l->headings[l->heading_count++] = i;
}
static void pm_filter(prismanta_app_t *a, uint8_t group) {
    prismanta_library_t *l = pm_lib(a);
    if (!l) return;
    const bool films = a->tab_index == PRISMANTA_TAB_FILMS;
    l->filter = group;
    l->visible = l->cursor = 0;
    const uint16_t end = films ? l->films : a->lut_count;
    for (uint16_t i = films ? 1u : (uint16_t)(l->films + 1u); i <= end; ++i) {
        const uint8_t *s = lib_row(l, i);
        const uint8_t *item = lib_item(l, pm_read_le16(s + 10));
        if (films) {
            if (group && item[5] != group) continue;
        } else {
            if (item[5] == 255u || (!group && !pm_listed(s)) ||
                (group > 1u && pm_group_for_lut(item[5]) != group)) continue;
        }
        l->view[l->visible++] = i;
        if (a->lut_index == i) l->cursor = l->visible;
    }
    l->prefetch = 0u;
}

static void pm_choose(prismanta_app_t *a, uint16_t row) {
    if (row > pm_visible(a)) return;
    if (pm_select_option(a, pm_position(a, row)) && pm_lib(a)) {
        prismanta_library_t *l = pm_lib(a);
        l->cursor = row;
        if (row) l->remembered[a->tab_index][l->filter] = l->view[row - 1u];
        if (pm_lib(a)->error == 1u) pm_lib(a)->error = 0u;
    }
}

static void pm_change_group(prismanta_app_t *a, int dir, int requested) {
    prismanta_library_t *l = pm_lib(a);
    if (!l) return;
    pm_headings(a);
    const int n = pm_group_count(a);
    const int index = dir ? (pm_heading_index(l) + dir + n) % n : requested;
    if (index < 0 || index >= n) return;
    if (l->cursor) l->remembered[a->tab_index][l->filter] = l->view[l->cursor - 1u];
    const uint8_t old = l->filter;
    const uint8_t group = l->headings[index];
    pm_filter(a, group);
    const uint16_t remembered = l->remembered[a->tab_index][group];
    uint16_t target = l->cursor ? l->cursor : 1u;
    for (uint16_t i = 0; i < l->visible; ++i)
        if (l->view[i] == remembered) target = (uint16_t)(i + 1u);
    if (l->visible && target != l->cursor) {
        pm_choose(a, target);
        if (l->error == 1u) pm_filter(a, old);
    }
    l->groups[a->tab_index] = l->filter;
}

static void pm_draw_groups(const prismanta_app_t *a, const pm_theme_t *th, pm_layer_t *fb) {
    const int n = pm_group_columns(a);
    const int start = pm_group_start(a);
    const int w = CONTENT_W / n;
    const int selected = pm_heading_index(pm_lib(a));
    if (start) pm_icon_chevron_l(fb, CONTENT_X, TAB_BAR_Y + 13, th->r, th->g, th->b, 255);
    if (start + n < pm_group_count(a))
        pm_icon_chevron_r(fb, CONTENT_X + CONTENT_W - 7, TAB_BAR_Y + 13, th->r, th->g, th->b, 255);
    for (int i = 0; i < n; ++i) {
        const int x = CONTENT_X + i * w;
        const bool active = i + start == selected;
        pm_heading_center(fb, x, TAB_BAR_Y, w, TAB_BAR_H - 4, pm_group_label(a, i + start), 0,
                          active ? 255 : 182, active ? 255 : 185, active ? 255 : 194, 255);
        if (active) pm_fill_rect(fb, x + w / 2 - 49, TAB_BAR_Y + TAB_BAR_H - 3, 98, 3,
                                 th->r, th->g, th->b, 255);
    }
}

#define HOME_W (CONTENT_W / 3)
#define HOME_Y (DECK_Y + 18)
#define HOME_H (DECK_H - 36)
static uint8_t pm_home_tab(int i) {
    return i == 2 ? PRISMANTA_TAB_PREFS : (uint8_t)i;
}
static void pm_draw_home(const prismanta_app_t *a, const pm_theme_t *th, pm_layer_t *fb) {
    const char *labels[] = {pm_tr(a->lang_id, "胶片模拟", "Film Simulation"), "LUT",
                            pm_tr(a->lang_id, "设置", "Settings")};
    for (int i = 0; i < 3; ++i) {
        const bool active = a->tab_index == pm_home_tab(i);
        const int x = CONTENT_X + i * HOME_W;
        const int cx = x + HOME_W / 2, cy = HOME_Y + 62;
        const uint8_t r = active ? th->r : 212u, g = active ? th->g : 215u, b = active ? th->b : 222u;
        pm_fill_rounded_rect(fb, x + 6, HOME_Y, HOME_W - 12, HOME_H, 10, 34, 36, 42, active ? 245 : 170);
        if (active) pm_stroke_rect(fb, x + 6, HOME_Y, HOME_W - 12, HOME_H, 3, r, g, b, 255);
        if (!i) {
            /* Perforated strip with a single frame. */
            pm_stroke_rect(fb, cx - 39, cy - 29, 78, 58, 4, r, g, b, 255);
            pm_stroke_rect(fb, cx - 26, cy - 16, 52, 32, 3, r, g, b, 255);
            for (int j = -2; j <= 2; ++j) {
                pm_fill_rect(fb, cx + 14*j - 4, cy - 23, 8, 4, r, g, b, 255);
                pm_fill_rect(fb, cx + 14*j - 4, cy + 19, 8, 4, r, g, b, 255);
            }
        } else if (i == 1) {
            static const uint8_t swatch[3][3] = {{227,104,90},{103,192,152},{99,152,228}};
            for (int j = 0; j < 9; ++j) {
                const uint8_t *rgb = swatch[j % 3];
                const uint8_t alpha = (uint8_t)(255 - j / 3 * 53);
                pm_fill_rounded_rect(fb, cx + (j % 3) * 24 - 34, cy + (j / 3) * 24 - 34,
                                     20, 20, 4, rgb[0], rgb[1], rgb[2], alpha);
            }
        } else {
            for (int j = -1; j <= 1; ++j) {
                pm_fill_rect(fb, cx - 36, cy + 24*j - 2, 72, 4, r, g, b, 255);
                pm_fill_rounded_rect(fb, cx + (j ? -18 : 15) - 8, cy + 24*j - 8,
                                     16, 16, 8, r, g, b, 255);
            }
        }
        pm_heading_center(fb, x, HOME_Y + 103, HOME_W, 44, labels[i], 0, r, g, b, 255);
    }
}
