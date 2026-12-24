#include "g100d_events.h"
#include "prismanta_library.h"

#define KEYS 0xffffu
#define MAX_MISSED_SWAPS 60u
_Static_assert(ATOMIC_INT_LOCK_FREE == 2, "Camera input needs lock-free word operations");

void g100d_events_enable(g100d_events_t *events, bool enabled) {
    if (!enabled) {
        g100d_hold_display(events, false);
        atomic_store(&events->ready, 0u);
        atomic_store(&events->capture, 0u);
        atomic_store(&events->tail, atomic_load(&events->head));
        events->last_keys = 0u;
        events->last_dial = 0u;
        events->input.suppressed_key = 0u;
        events->input.opening_key = 0u;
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

bool g100d_post_keys(g100d_events_t *q, uint32_t held, uint32_t dial) {
    if (!atomic_load(&q->ready)) return false;
    if (atomic_fetch_add(&q->missed, 1u) >= G100D_MAX_MISSED_SCANS) {
        g100d_hold_display(q, false);
        atomic_store(&q->capture, 0u);
        atomic_store(&q->overflow, 1u);
        return false;
    }
    if (held != q->last_keys || dial != q->last_dial) {
        post(q, held, dial, 0u, 0u, KEYS);
        q->last_keys = held;
        q->last_dial = dial;
    }
    return atomic_load(&q->capture) != 0u;
}

bool g100d_post_touch(g100d_events_t *q, const uint16_t *packet) {
    if (!packet || !atomic_load(&q->capture)) return false;
    if (packet[4] <= 3u) post(q, 0u, 0u, packet[0], packet[1], packet[4]);
    return true;
}

bool g100d_dispatch(g100d_events_t *q, prismanta_app_t *app, uint32_t now) {
    atomic_store(&q->missed, 0u);
    if (!atomic_load(&q->ready)) return false;
    if (atomic_exchange(&q->overflow, 0u)) {
        atomic_store(&q->tail, atomic_load(&q->head));
        atomic_store(&q->capture, 0u);
        g100d_ui_close(&q->input, app);
        q->input.held = 0u;
        q->input.wait_release = 1u;
        return true;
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
    prismanta_library_input_batch(app, false);
    atomic_store(&q->capture, app->menu_open);
    return changed;
}
