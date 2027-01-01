#include "g100d_events.h"
#include "prismanta_library.h"

#define KEYS 0xffffu
#define MAX_MISSED_SWAPS 60u
enum { IDLE, WAIT_HOLD, SHARE_LOCK, OPEN_MENU };
_Static_assert(ATOMIC_INT_LOCK_FREE == 2, "Camera input needs lock-free word operations");

void g100d_events_enable(g100d_events_t *events, bool enabled) {
    if (!enabled) {
        g100d_hold_display(events, false);
        atomic_store(&events->ready, 0u);
        atomic_store(&events->capture, 0u);
        atomic_store(&events->suspended, 0u);
        atomic_store(&events->compare, 0u);
        atomic_store(&events->tail, atomic_load(&events->head));
        atomic_store(&events->reset_scan, 1u);
        atomic_store(&events->gesture, IDLE);
        events->input.held = 0u;
        events->input.wait_release = 1u;
    } else {
        atomic_store(&events->missed, 0u);
        atomic_store(&events->ready, 1u);
    }
}

void g100d_hold_display(g100d_events_t *events, bool hold) {
    atomic_store(&events->display_budget, hold ? MAX_MISSED_SWAPS : 0u);
}

bool g100d_keep_front(g100d_events_t *events, uint16_t current, uint32_t *index) {
    if (!index || current > 1u || !atomic_load(&events->ready)) return false;
    unsigned remaining = atomic_load(&events->display_budget);
    while (remaining) {
        if (atomic_compare_exchange_weak(&events->display_budget, &remaining, remaining - 1u)) {
            *index = current;
            return true;
        }
    }
    return false;
}

static void post(g100d_events_t *q, uint32_t keys, uint32_t dial,
                 uint16_t x, uint16_t y, uint16_t phase) {
    if (atomic_exchange(&q->writing, 1u)) {
        atomic_store(&q->overflow, 1u);
        return;
    }
    const unsigned head = atomic_load(&q->head);
    const unsigned next = (head + 1u) % G100D_EVENT_COUNT;
    if (next == atomic_load(&q->tail)) {
        atomic_store(&q->overflow, 1u);
    } else {
        g100d_event_t *item = &q->items[head];
        item->keys = keys;
        item->dial = dial;
        item->x = x;
        item->y = y;
        item->phase = phase;
        atomic_store(&q->head, next);
    }
    atomic_store(&q->writing, 0u);
}

static bool scan_ready(g100d_events_t *q) {
    if (!atomic_load(&q->ready)) return false;
    if (atomic_fetch_add(&q->missed, 1u) >= G100D_MAX_MISSED_SCANS) {
        g100d_hold_display(q, false);
        atomic_store(&q->capture, 0u);
        atomic_store(&q->compare, 0u);
        atomic_store(&q->gesture, IDLE);
        atomic_store(&q->overflow, 1u);
        return false;
    }
    return !atomic_load(&q->overflow);
}

static void post_keys(g100d_events_t *q, uint32_t held, uint32_t dial) {
    if (held != q->last_keys || dial != q->last_dial) {
        post(q, held, dial, 0u, 0u, KEYS);
        q->last_keys = held;
        q->last_dial = dial;
    }
}

/* MC3231 dispatch at 04D1FD30 reads press, release and repeat separately.
 * The last of these also drives Fn assignment at 04D1F754. Never synthesize
 * repeat or carry a tap over to another scan. */
void g100d_scan_keys(g100d_events_t *q, uint32_t p[6], bool live,
                     const volatile uint8_t fn[4], bool lock_hold) {
    static const uint32_t keys[PRISMANTA_TRIGGER_KEYS] = {
        G100D_KEY_FN1, G100D_REC_FN2, G100D_REC_FN3, G100D_KEY_FN4,
        G100D_KEY_CENTER, G100D_KEY_DISP
    };
    const uint32_t held = (p[0] | p[1]) & ~p[3];
    const uint32_t prev = q->physical;
    q->physical = held;
    const bool down = (held & G100D_KEY_S1) != 0u;
    atomic_store(&q->shutter_down, down);
    if (down && atomic_load(&q->capture) && atomic_load(&q->hide_on_press))
        atomic_store(&q->suspended, 1u);
    if (atomic_load(&q->suspended)) {
        atomic_store(&q->compare, 0u);
        q->blocked = 0u;
        q->last_keys = q->last_dial = 0u;
        return; /* Pass the entire shutter gesture through to the camera. */
    }
    const uint32_t dial = p[5] & (G100D_FRONT_DIAL_PREV | G100D_FRONT_DIAL_NEXT);
    if (!scan_ready(q) || !live) {
        atomic_store(&q->gesture, IDLE);
        atomic_store(&q->capture, 0u);
        atomic_store(&q->compare, 0u);
        q->blocked = q->released_key = 0u;
        return;
    }
    if (atomic_exchange(&q->reset_scan, 0u)) {
        q->blocked = q->released_key = 0u;
        q->last_keys = q->last_dial = 0u;
    }

    const uint32_t now = atomic_load(&q->clock_ms);
    const unsigned mode = atomic_load(&q->mode);
    const uint8_t i = prismanta_trigger_index((uint8_t)mode);
    const uint32_t key = keys[i];
    const bool capture = atomic_load(&q->capture) != 0u;
    unsigned state = atomic_load(&q->gesture);
    const bool chord = (held & ~key) || dial;
    bool tap = false, shared_release = false;

    if (state == WAIT_HOLD || state == SHARE_LOCK) {
        if (chord || !((held | p[3]) & key)) {
            (void)atomic_compare_exchange_strong(&q->gesture, &state, IDLE);
        } else if (p[3] & key) {
            const uint32_t elapsed = now - atomic_load(&q->since_ms);
            const bool short_press = elapsed < G100D_OPEN_MS;
            const bool open = state == WAIT_HOLD ? !short_press : short_press;
            /* Only the winner can give the key to the camera or open the UI. */
            if (atomic_compare_exchange_strong(&q->gesture, &state, open ? OPEN_MENU : IDLE)) {
                tap = state == WAIT_HOLD && short_press;
                shared_release = state == SHARE_LOCK && short_press;
            }
        }
    } else if (!prev && !chord && (p[1] & key) && !(p[3] & key)) {
        if (q->released_key == key && now - q->released_ms < G100D_DEBOUNCE_MS) {
            q->blocked = key;
        } else if (!capture && state == IDLE && mode < PRISMANTA_TRIGGER_COUNT) {
            const bool hold = mode == prismanta_trigger_pairs[i][1];
            const bool shared = !hold && i < 4u && fn[i] == G100D_FN_AF_AE_LOCK && !lock_hold;
            if (!shared) q->blocked = key;
            atomic_store(&q->since_ms, now);
            atomic_store(&q->gesture, hold ? WAIT_HOLD : shared ? SHARE_LOCK : OPEN_MENU);
        }
    }
    /* A shutter or Back press ends comparison until Fn3 is released. */
    if (capture && !q->blocked && (held & (G100D_KEY_S1 | G100D_KEY_DEL)))
        q->blocked = held & G100D_FN3_MASK;
    const uint32_t blocked = q->blocked;
    if (shared_release || (blocked && !(blocked & held))) {
        q->released_ms = now;
        q->released_key = shared_release ? key : blocked;
        q->blocked = 0u;
    }
    /* Gate the ISP at scan time, before the UI task can run. Never reuse
     * the opening press. S1 restores the look even with half-press exit off. */
    const uint32_t menu = held & ~blocked;
    atomic_store(&q->compare, capture && (menu & G100D_FN3_MASK));
    post_keys(q, menu, dial);
    const uint32_t mask = capture ? UINT32_MAX : blocked;
    for (unsigned j = 0; j < 4u; ++j) p[j] &= ~mask;
    if (capture) p[5] &= ~dial;
    if (tap) {
        p[1] |= key;
        p[3] |= key;
    }
}

bool g100d_post_touch(g100d_events_t *q, const uint16_t *packet) {
    if (atomic_load(&q->suspended) || !packet || !atomic_load(&q->capture)) return false;
    if (packet[4] <= 3u) post(q, 0u, 0u, packet[0], packet[1], packet[4]);
    return true;
}

bool g100d_dispatch(g100d_events_t *q, prismanta_app_t *app, uint32_t now, bool live) {
    atomic_store(&q->clock_ms, now);
    atomic_store(&q->missed, 0u);
    if (!atomic_load(&q->ready)) return false;
    const bool overflow = atomic_exchange(&q->overflow, 0u) != 0u;
    if (atomic_load(&q->suspended)) {
        atomic_store(&q->tail, atomic_load(&q->head));
        if (!overflow && app->menu_open && (!live || atomic_load(&q->shutter_down))) return false;
        q->input.held = 0u;
        q->input.pending_set = q->input.touch_down = q->input.wait_release = 0u;
        if (app->comparing) prismanta_app_on_key(app, PRISMANTA_KEY_FN3_UP);
        atomic_store(&q->suspended, 0u);
        app->collapsed = false;
        app->display_ms = (uint16_t)(1000u * app->hide_after);
    }
    if (overflow || !live) {
        const bool changed = overflow || app->menu_open;
        atomic_store(&q->gesture, IDLE);
        atomic_store(&q->reset_scan, 1u);
        atomic_store(&q->tail, atomic_load(&q->head));
        atomic_store(&q->capture, 0u);
        atomic_store(&q->compare, 0u);
        g100d_ui_close(&q->input, app);
        q->input.held = 0u;
        q->input.wait_release = 1u;
        return changed;
    }
    bool changed = false;
    const unsigned end = atomic_load(&q->head);
    unsigned tail = atomic_load(&q->tail);
    prismanta_library_input_batch(app, true);
    while (tail != end) {
        const g100d_event_t event = q->items[tail];
        tail = (tail + 1u) % G100D_EVENT_COUNT;
        atomic_store(&q->tail, tail);
        if (event.phase == KEYS) {
            changed |= g100d_input_keys(&q->input, app, event.keys, now);
            changed |= g100d_input_dial(&q->input, app, event.dial);
        } else {
            changed |= g100d_input_touch(&q->input, app, event.x, event.y, event.phase);
        }
    }
    changed |= g100d_input_keys(&q->input, app, q->input.held, now);
    unsigned state = atomic_load(&q->gesture);
    if (state == WAIT_HOLD && now - atomic_load(&q->since_ms) >= G100D_OPEN_MS)
        (void)atomic_compare_exchange_strong(&q->gesture, &state, OPEN_MENU);
    state = OPEN_MENU;
    if (!app->menu_open && atomic_compare_exchange_strong(&q->gesture, &state, IDLE)) {
        q->input.wait_release = (uint8_t)(q->input.held != 0u);
        prismanta_app_on_key(app, PRISMANTA_KEY_FN1);
        changed = true;
    }
    prismanta_library_input_batch(app, false);
    atomic_store(&q->mode, app->trigger_mode);
    atomic_store(&q->hide_on_press, app->half_shutter_exit == 2u);
    atomic_store(&q->capture, app->menu_open);
    return changed;
}
