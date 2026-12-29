#include "g100d_ui.h"

#define MANAGE_MS 520u
#define REPEAT_DELAY 320u
#define REPEAT_PERIOD 90u
#define ARROWS (G100D_KEY_LEFT | G100D_KEY_RIGHT | G100D_KEY_UP | G100D_KEY_DOWN)

void g100d_ui_close(g100d_input_t *input, prismanta_app_t *app) {
    /* Display loss or queue overflow is not a confirmation. SET and S1
     * have already committed and closed before reaching this cleanup. */
    if (app->menu_open) prismanta_app_cancel_menu(app);
    input->pending_set = 0u;
    input->touch_down = 0u;
    input->wait_release = (uint8_t)(input->held != 0u);
}

static bool send(g100d_input_t *input, prismanta_app_t *app, prismanta_key_t key) {
    if (key == PRISMANTA_KEY_NONE) return false;
    prismanta_app_on_key(app, key);
    if (!app->menu_open) g100d_ui_close(input, app);
    return true;
}

bool g100d_input_keys(g100d_input_t *input, prismanta_app_t *app, uint32_t held, uint32_t now) {
    uint32_t edges = held & ~input->held;
    uint32_t released = input->held & ~held;
    input->held = held;
    if (input->wait_release) {
        if (!held) input->wait_release = 0u;
        return false;
    }
    if (!app->menu_open) return false;
    if ((edges & G100D_KEY_S1) && app->half_shutter_exit) {
        return send(input, app, PRISMANTA_KEY_HALF_PRESS);
    }
    edges &= ~G100D_KEY_S1;
    if (edges & G100D_KEY_DEL) {
        input->pending_set = 0u;
        return send(input, app, PRISMANTA_KEY_BACK);
    }
    /* SET commits on release, so holding it never toggles the current film first. */
    if (edges & G100D_KEY_CENTER) {
        input->pending_set = 1u;
        input->since_ms = now;
    }
    /* SET + rear adjusts the selected setting. Elsewhere it acts like the
     * front dial. Releasing SET after a turn must never commit. */
    if ((held & G100D_KEY_CENTER) && (edges & (G100D_KEY_DIAL_L | G100D_KEY_DIAL_R))) {
        input->pending_set = 0u;
        if (!app->home && app->tab_index == PRISMANTA_TAB_PREFS)
            return send(input, app, (edges & G100D_KEY_DIAL_L) ?
                        PRISMANTA_KEY_ADJUST_PREV : PRISMANTA_KEY_ADJUST_NEXT);
        return send(input, app, (edges & G100D_KEY_DIAL_L) ?
                    PRISMANTA_KEY_FRONT_PREV : PRISMANTA_KEY_FRONT_NEXT);
    }
    if (input->pending_set) {
        const bool manage = !app->home && app->lut_cursor && !app->peek_mode && app->tab_index == PRISMANTA_TAB_LUTS;
        if (manage && now - input->since_ms >= MANAGE_MS) {
            input->pending_set = 0u;
            return send(input, app, PRISMANTA_KEY_MANAGE);
        }
        if (released & G100D_KEY_CENTER) {
            input->pending_set = 0u;
            return send(input, app, PRISMANTA_KEY_SET);
        }
        return false;
    }
    if (edges & ARROWS) input->repeat_ms = now + REPEAT_DELAY;
    else if (!edges && (held & ARROWS) && (int32_t)(now - input->repeat_ms) >= 0) {
        input->repeat_ms = now + REPEAT_PERIOD;
        edges = held & ARROWS;
    }
    return send(input, app, g100d_translate_keys(edges));
}

bool g100d_input_dial(g100d_input_t *input, prismanta_app_t *app, uint32_t dial) {
    (void)input;
    if (!app->menu_open || dial == 0u) return false;
    if ((dial & G100D_FRONT_DIAL_PREV) != 0u) {
        prismanta_app_on_key(app, PRISMANTA_KEY_FRONT_PREV);
        return true;
    }
    if ((dial & G100D_FRONT_DIAL_NEXT) != 0u) {
        prismanta_app_on_key(app, PRISMANTA_KEY_FRONT_NEXT);
        return true;
    }
    return false;
}

bool g100d_input_touch(g100d_input_t *input, prismanta_app_t *app, uint16_t x, uint16_t y, uint16_t phase) {
    if (!app->menu_open) return false;
    if (phase == 0u || phase == 2u) {
        if (!input->touch_down) return false;
        input->touch_down = 0u;
        prismanta_app_on_touch(app, 0, 0, PRISMANTA_TOUCH_UP);
        return true;
    }
    if ((phase != 1u && phase != 3u) || x >= 640u || y >= 480u) return false;
    int32_t px = (int32_t)x * 3 / 2;
    int32_t py = (int32_t)y * 4 / 3;
    input->pending_set = 0u;
    prismanta_app_on_touch(app, px, py, input->touch_down ? PRISMANTA_TOUCH_MOVE : PRISMANTA_TOUCH_DOWN);
    input->touch_down = 1u;
    if (!app->menu_open) g100d_ui_close(input, app);
    return true;
}
