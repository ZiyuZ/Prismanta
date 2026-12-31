/* Shooting menus. The shelf contains positions, never copies of LUT tables. */
static bool pm_picker(const prismanta_app_t *a) {
    return !a->home && a->tab_index <= PRISMANTA_TAB_LUTS;
}

static uint8_t pm_group_count(const prismanta_app_t *a) {
    const prismanta_library_t *l = pm_lib(a);
    return l && l->heading_count ? l->heading_count : 1u;
}
static int pm_group_columns(const prismanta_app_t *a) {
    return pm_clamp_i32(pm_group_count(a), 1, 5);
}
static uint8_t pm_group_for_lut(uint8_t type) {
    /* Index categories from studio/film/looks.go. Keep Quick and All first. */
    switch (type) {
    case 13u: return 2u; /* Everyday */
    case 17u: return 3u; /* Portrait */
    case 18u: return 4u; /* Landscape */
    case 15u: return 5u; /* Night */
    case 14u: return 6u; /* Cinematic */
    case 12u: return 8u; /* Monochrome */
    case 11u: return 9u; /* Custom */
    default: return 7u; /* Creative, including uncategorized effects */
    }
}

static int pm_heading_index(const prismanta_library_t *l) {
    if (l) for (unsigned i = 0; i < l->heading_count; ++i)
        if (l->headings[i] == l->filter) return (int)i;
    return 0;
}
static int pm_group_id(const prismanta_app_t *a, int group) {
    const prismanta_library_t *l = pm_lib(a);
    if (!l || !l->heading_count) return 0;
    const int id = l->headings[group];
    if (a->tab_index == PRISMANTA_TAB_FILMS && id) return id - 1;
    return id + (int)PM_FILM_GROUPS;
}
static const char *pm_group_label(const prismanta_app_t *a, int id) {
    static const char *const zh[] = {
        "全部","负片","反转片","电影","黑白","即时成像","数码风格","特殊胶片",
        "收藏","全部","日常","人像","风景","夜景","电影感","创意","黑白","自定义"
    };
    static const char *const en[] = {
        "All","Negative","Slide","Cinema","Mono","Instant","Digital","Special",
        "Favorites","All","Everyday","Portrait","Landscape","Night","Cinematic","Creative","Mono","Custom"
    };
    return pm_tr(a->lang_id, zh[id], en[id]);
}
static int32_t pm_group_start(const prismanta_app_t *a) {
    return pm_group_count(a) > 5u ? pm_clamp_i32(pm_heading_index(pm_lib(a)) - 2, 0, pm_group_count(a) - 5) : 0;
}

/* The heading strip and the shelf must agree on group membership. */
static unsigned pm_row_groups(prismanta_library_t *l, uint16_t pos) {
    const uint8_t *row = lib_row(l, pos);
    const uint8_t type = lib_item(l, pm_read_le16(row + 10))[5];
    /* Keep removed favorites in place until SET commits the menu. */
    const unsigned groups = !(row[9] & PM_UNLISTED) || pm_favorite(row) ? 3u : 2u;
    if (pos <= l->films)
        return groups | (type < PM_FILM_GROUPS ? 2u << type : 0u);
    if (type == 255u) return 0u;
    return groups | (1u << pm_group_for_lut(type));
}

static void pm_headings(prismanta_app_t *a) {
    prismanta_library_t *l = pm_lib(a);
    const bool films = a->tab_index == PRISMANTA_TAB_FILMS;
    const uint16_t end = films ? l->films : a->lut_count;
    unsigned mask = 2u;
    for (uint16_t i = films ? 1u : (uint16_t)(l->films + 1u); i <= end; ++i)
        mask |= pm_row_groups(l, i);
    l->heading_count = 0;
    for (uint8_t i = 0; i < PM_MENU_GROUPS; ++i)
        if (mask & (1u << i)) l->headings[l->heading_count++] = i;
}
static void pm_filter(prismanta_app_t *a, uint8_t group) {
    prismanta_library_t *l = pm_lib(a);
    if (!l) return;
    const bool films = a->tab_index == PRISMANTA_TAB_FILMS;
    /* Favorites disappears when empty. Fall back to All. */
    if (group < l->headings[0]) group = l->headings[0];
    l->groups[a->tab_index] = l->filter = group;
    l->visible = l->cursor = 0;
    const uint16_t end = films ? l->films : a->lut_count;
    for (uint16_t i = films ? 1u : (uint16_t)(l->films + 1u); i <= end; ++i) {
        if (!(pm_row_groups(l, i) & (1u << group))) continue;
        l->view[l->visible++] = i;
        if (a->lut_index == i) l->cursor = l->visible;
    }
    l->prefetch = 0u;
}

static bool pm_choose(prismanta_app_t *a, uint16_t row) {
    if (row > pm_visible(a) || !pm_select_option(a, pm_position(a, row))) return false;
    prismanta_library_t *l = pm_lib(a);
    if (l) {
        l->cursor = row;
        if (row) l->remembered[a->tab_index][l->filter] = l->view[row - 1u];
        if (l->error == 1u) l->error = 0u;
    }
    return true;
}

static void pm_change_group(prismanta_app_t *a, int dir, int requested) {
    prismanta_library_t *l = pm_lib(a);
    if (!l) return;
    const int n = pm_group_count(a);
    const int index = dir ? (pm_heading_index(l) + dir + n) % n : requested;
    if (index < 0 || index >= n) return;
    if (l->cursor) l->remembered[a->tab_index][l->filter] = l->view[l->cursor - 1u];
    const uint8_t old = l->filter;
    const uint8_t group = l->headings[index];
    /* Resolve the displayed heading before a pin change can shift its column. */
    pm_headings(a);
    pm_filter(a, group);
    const uint16_t remembered = l->remembered[a->tab_index][l->filter];
    uint16_t target = l->cursor ? l->cursor : 1u;
    for (uint16_t i = 0; remembered && i < l->visible; ++i) {
        if (l->view[i] != remembered) continue;
        target = (uint16_t)(i + 1u);
        break;
    }
    if (l->visible && target != l->cursor && !pm_choose(a, target)) pm_filter(a, old);
}

static void pm_draw_groups(const prismanta_app_t *a, pm_layer_t *fb) {
    static const pm_symbol_t icons[] = {
        ICON_ALL, ICON_NEGATIVE, ICON_SLIDE, ICON_CINEMA, ICON_MONO, ICON_INSTANT, ICON_DIGITAL, ICON_SPARK,
        ICON_QUICK, ICON_ALL, ICON_SUN, ICON_PORTRAIT, ICON_LANDSCAPE, ICON_SHADOW, ICON_CINEMA, ICON_SPARK, ICON_MONO, ICON_CUSTOM
    };
    const int n = pm_group_columns(a), start = pm_group_start(a);
    const int w = CONTENT_W / n;
    const int focus = pm_heading_index(pm_lib(a)) - start;
    for (int i = 0; i < n; ++i) {
        const int width = pm_clamp_i32(w-28, 0, 240);
        const int id = pm_group_id(a,i+start);
        pm_q_tab(fb, CONTENT_X+i*w+(w-width)/2, width, icons[id],
                 pm_group_label(a,id), i == focus, a->focus == PM_FOCUS_TOP);
    }
    if (start) pm_chevron(fb, CONTENT_X+7, TAB_BAR_Y+TAB_BAR_H/2, -1, false);
    if (start + n < pm_group_count(a))
        pm_chevron(fb, CONTENT_X+CONTENT_W-7, TAB_BAR_Y+TAB_BAR_H/2, 1, false);
    if (a->focus == PM_FOCUS_TOP) pm_q_pointer(fb, CONTENT_X+focus*w+w/2);
}

#define HOME_W (CONTENT_W / 4)
#define HOME_H TAB_BAR_H
#define HOME_Y TAB_BAR_Y
static uint8_t pm_home_tab(int i) {
    return i == 2 ? PRISMANTA_TAB_PICTURE : (uint8_t)i;
}
static void pm_draw_home(const prismanta_app_t *a, pm_layer_t *fb) {
    const char *labels[] = {pm_tr(a->lang_id, "胶片模拟", "Film"), "LUT",
                            pm_tr(a->lang_id, "画面", "Picture"), pm_tr(a->lang_id, "设置", "Settings")};
    for (int i = 0; i < 4; ++i) {
        const bool active = a->tab_index == pm_home_tab(i);
        const int x = CONTENT_X + i*HOME_W;
        const int cx = x+(HOME_W-pm_heading_width(fb,labels[i],0)-50)/2+18;
        const int cy = HOME_Y+HOME_H/2;
        const uint8_t c = 245u;
        if (active) {
            pm_selection(fb,x+2,HOME_Y,HOME_W-4,HOME_H,true);
            pm_q_pointer(fb, x+HOME_W/2);
        }
        pm_home_symbol(fb,i,cx-18,cy-18,c);
        pm_heading(fb,cx+32,cy,labels[i],0,c,c,c,255);
    }
}
