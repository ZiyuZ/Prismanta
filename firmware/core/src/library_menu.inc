/* The browser uses zero-based offsets into view[]. Normal positions are
 * one-based, films followed by the quick LUTs. Zero is Original. */
static uint8_t lib_group(const uint8_t *item) {
    switch (item[5]) {
    case 2:
    case 3:
    case 4:
        return 1;
    case 5:
        return 2;
    case 6:
        return 3;
    case 9:
        return 4;
    case 8:
        return 5;
    case 11:
        return 7;
    default:
        return 6;
    }
}
static void lib_filter(prismanta_library_t *l, uint8_t group) {
    l->filter = group;
    l->cursor = 0;
    l->visible = 0;
    for (uint16_t i = 0; i < l->items; ++i) {
        const uint8_t *r = lib_item(l, i);
        if (!r[4] && (!group || lib_group(r) == group))
            l->view[l->visible++] = i;
    }
}
static void lib_open(prismanta_app_t *a, uint16_t pos) {
    prismanta_library_t *l = pm_lib(a);
    lib_store_tuning(a);
    l->target = pos;
    l->cursor = 0;
    l->error = 0;
    if (!pos) {
        l->mode = PM_PICK;
        lib_filter(l, 0u);
    } else {
        l->mode = PM_ACTIONS;
        l->visible = 4u;
    }
}
static uint16_t lib_page_start(const prismanta_library_t *l) { return (uint16_t)((l->cursor / 5u) * 5u); }
static void lib_assign(uint8_t *s, const uint8_t *r) {
    for (unsigned i = 0; i < 12u; ++i)
        s[i] = 0u;
    if (r) {
        lib_copy(s, r, 4u);
        s[4] = 100u;
        s[8] = r[6];
    }
}
static void lib_confirm(prismanta_app_t *a) {
    prismanta_library_t *l = pm_lib(a);
    uint16_t pos = l->target;
    if (l->cursor >= l->visible)
        return;
    if (l->mode == PM_ACTIONS) {
        if (l->cursor == 0u) {
            l->mode = PM_PICK;
            lib_filter(l, 0);
            return;
        }
        if (l->cursor == 1u) {
            l->mode = PM_MOVE;
            l->visible = pm_quick(a);
            l->cursor = (uint16_t)(pos - 1u - PM_FILM_SLOTS);
            return;
        }
        if (l->cursor == 2u) {
            uint8_t *s = lib_row(l, pos);
            const uint8_t fav = s[9] & 1u;
            lib_assign(s, lib_find(l, lib_u32(s)));
            s[9] = fav;
        } else {
            for (uint16_t i = pos; i < a->lut_count; ++i)
                lib_copy(lib_row(l, i), lib_row(l, (uint16_t)(i + 1u)), 12u);
            --a->lut_count;
            if (a->lut_cursor > pm_quick(a))
                a->lut_cursor = pm_quick(a);
            if (a->last_lut_index == pos)
                a->last_lut_index = 0u;
            else if (a->last_lut_index > pos)
                --a->last_lut_index;
            if (a->lut_index == pos)
                pos = 0u;
            else
                pos = (a->lut_index > pos) ? (uint16_t)(a->lut_index - 1u) : a->lut_index;
        }
    } else if (l->mode == PM_MOVE) {
        const uint16_t dest = (uint16_t)(l->cursor + 1u + PM_FILM_SLOTS);
        uint8_t tmp[12];
        lib_copy(tmp, lib_row(l, pos), 12u);
        const int step = dest > pos ? 1 : -1;
        for (int i = pos; i != dest; i += step)
            lib_copy(lib_row(l, (uint16_t)i), lib_row(l, (uint16_t)(i + step)), 12u);
        lib_copy(lib_row(l, dest), tmp, 12u);
        pos = dest;
    } else {
        const uint8_t *r = lib_item(l, l->view[l->cursor]);
        for (uint16_t i = PM_FILM_SLOTS + 1u; i <= a->lut_count; ++i) {
            if (lib_u32(lib_row(l, i)) == lib_u32(r)) {
                l->mode = PM_NORMAL;
                pm_apply_lut_index(a, i);
                return;
            }
        }
        if (pm_quick(a) >= PM_LIB_ITEMS) return;
        pos = ++a->lut_count;
        lib_assign(lib_row(l, pos), r);
        if (!lib_fetch(l, pos, 0)) {
            --a->lut_count;
            l->error = 1u;
            return;
        }
    }
    l->mode = PM_NORMAL;
    l->dirty = 1u;
    if (!lib_select(a, pos))
        (void)lib_select(a, 0u);
    pm_notify_hal_lut(a);
    (void)prismanta_library_save(a);
}
/* Hardware and touch arrows both jump to the first card of a page. */
static void lib_page(prismanta_library_t *l, bool next) {
    if (l->mode == PM_ACTIONS || l->visible <= 5u) return;
    const unsigned pages = (l->visible + 4u) / 5u;
    const unsigned page = l->cursor / 5u;
    l->cursor = (uint16_t)(((page + (next ? 1u : pages - 1u)) % pages) * 5u);
}
static void lib_key(prismanta_app_t *a, prismanta_key_t key) {
    prismanta_library_t *l = pm_lib(a);
    const int groups = 8;
    int dir = 0;
    switch (key) {
    case PRISMANTA_KEY_BACK:
    case PRISMANTA_KEY_MANAGE:
        l->mode = PM_NORMAL;
        return;
    case PRISMANTA_KEY_SET:
        lib_confirm(a);
        return;
    case PRISMANTA_KEY_FN1:
    case PRISMANTA_KEY_FN2:
        lib_page(l, key == PRISMANTA_KEY_FN2);
        return;
    case PRISMANTA_KEY_FRONT_PREV:
    case PRISMANTA_KEY_UP:
        dir = -1;
        break;
    case PRISMANTA_KEY_FRONT_NEXT:
    case PRISMANTA_KEY_DOWN:
        dir = 1;
        break;
    case PRISMANTA_KEY_LEFT:
    case PRISMANTA_KEY_REAR_PREV:
    case PRISMANTA_KEY_DIAL_PREV:
        dir = -1;
        break;
    case PRISMANTA_KEY_RIGHT:
    case PRISMANTA_KEY_REAR_NEXT:
    case PRISMANTA_KEY_DIAL_NEXT:
        dir = 1;
        break;
    default:
        return;
    }
    const int front = key == PRISMANTA_KEY_FRONT_PREV || key == PRISMANTA_KEY_FRONT_NEXT ||
                      key == PRISMANTA_KEY_UP || key == PRISMANTA_KEY_DOWN;
    if (front && l->mode == PM_PICK) {
        lib_filter(l, (uint8_t)(((int)l->filter + dir + groups) % groups));
    } else if (l->visible) {
        l->cursor = (uint16_t)(((int)l->cursor + dir + (int)l->visible) % (int)l->visible);
    }
}
static void lib_touch(prismanta_app_t *a, int32_t x, int32_t y) {
    prismanta_library_t *l = pm_lib(a);
    if (y < DECK_Y || x < CONTENT_X || x >= CONTENT_X + CONTENT_W) {
        l->mode = PM_NORMAL;
        return;
    }
    if (y < CONTENT_Y) {
        int group = (x - CONTENT_X) / (CONTENT_W / 8);
        if (l->mode == PM_PICK && group < 8)
            lib_filter(l, (uint8_t)group);
        return;
    }
    if (y >= CONTENT_Y + CONTENT_H)
        return;
    if (l->mode == PM_ACTIONS)
        l->cursor = (uint16_t)((x - CONTENT_X) / (CONTENT_W / 4));
    else if (x < CONTENT_X + 30 || x >= CONTENT_X + CONTENT_W - 30) {
        lib_page(l, x >= CONTENT_X + CONTENT_W - 30);
        return;
    } else {
        const int i = (x - CONTENT_X - 30) / ((CONTENT_W - 60) / 5);
        if (i >= 5 || (int)lib_page_start(l) + i >= l->visible)
            return;
        l->cursor = (uint16_t)((int)lib_page_start(l) + i);
    }
    lib_confirm(a);
}
static void lib_draw(const prismanta_app_t *a, const pm_theme_t *th, pm_layer_t *fb) {
    const prismanta_library_t *l = pm_lib(a);
    const uint8_t lang = a->lang_id;
    const char *const categories[] = {pm_tr(lang, "全部", "All"),      pm_tr(lang, "负片", "Negative"),
                                      pm_tr(lang, "反转片", "Slide"),  pm_tr(lang, "电影", "Cinema"),
                                      pm_tr(lang, "黑白", "B&W"),      pm_tr(lang, "富士", "Fuji"),
                                      pm_tr(lang, "创意", "Creative"), pm_tr(lang, "自定义", "Custom")};
    if (l->mode == PM_PICK) {
        const int n = 8;
        for (int i = 0; i < n; ++i)
            pm_draw_pill(fb, th, CONTENT_X + i * (CONTENT_W / n), TAB_BAR_Y, CONTENT_W / n - 5, 30,
                         categories[i], i == l->filter);
    } else {
        pm_draw_text(fb, CONTENT_X + 10, TAB_BAR_Y + 10,
                     l->mode == PM_MOVE ? pm_tr(lang, "移动到", "Move to")
                                        : pm_tr(lang, "快捷列表", "Quick LUTs"),
                     1, 245, 245, 247, 255);
    }
    if (l->mode == PM_ACTIONS) {
        const char *const actions[] = {pm_tr(lang, "添加 LUT", "Add LUT"),
                                       pm_tr(lang, "移动", "Move"), pm_tr(lang, "恢复默认", "Reset"),
                                       pm_tr(lang, "移除", "Remove")};
        for (int i = 0; i < 4; ++i)
            pm_draw_pill(fb, th, CONTENT_X + i * (CONTENT_W / 4), CONTENT_Y + 34, CONTENT_W / 4 - 8, 66,
                         actions[i], i == l->cursor);
        return;
    }
    if (!l->visible) {
        pm_draw_text_center(fb, CONTENT_X, CONTENT_Y, CONTENT_W, CONTENT_H, pm_tr(lang, "空", "Empty"), 0,
                            160, 160, 170, 255);
        return;
    }
    if (l->visible > 5u) {
        pm_icon_chevron_l(fb, CONTENT_X + 8, CONTENT_Y + 64, th->r, th->g, th->b, 255);
        pm_icon_chevron_r(fb, CONTENT_X + CONTENT_W - 15, CONTENT_Y + 64, th->r, th->g, th->b, 255);
    }
    const int w = (CONTENT_W - 60) / 5;
    for (int i = 0; i < 5; ++i) {
        const uint16_t k = (uint16_t)(lib_page_start(l) + i);
        if (k >= l->visible)
            break;
        const int x = CONTENT_X + 30 + i * w;
        char name[24];
        name[0] = 0;
        name[20] = 0;
        if (l->mode == PM_PICK) {
            const uint8_t *r = lib_item(l, l->view[k]);
            lib_copy((uint8_t *)name, r + 8, 20u);
        } else
            pm_lut_name_at(a, pm_lut_pos(a, (uint16_t)(k + 1u)), name,
                           sizeof(name));
        pm_fill_rounded_rect(fb, x, CONTENT_Y + 2, w - 6, 137, 8, 32, 34, 40, k == l->cursor ? 244u : 176u);
        if (k == l->cursor)
            pm_stroke_rounded_rect(fb, x, CONTENT_Y + 2, w - 6, 137, 8, th->r, th->g, th->b, 255);
        char num[8];
        (void)pm_u32_to_str((uint32_t)k + 1u, num, sizeof(num));
        pm_draw_text(fb, x + 10, CONTENT_Y + 10, num, 0, 152, 156, 168, 255);
        pm_card_title(fb, x + 5, CONTENT_Y + 46, w - 16, name, 0);
    }
}
