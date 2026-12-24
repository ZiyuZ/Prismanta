#ifndef G100D_EVENTS_H
#define G100D_EVENTS_H
#include "g100d_ui.h"
#include <stdatomic.h>

#define G100D_EVENT_COUNT 32u
#define G100D_MAX_MISSED_SCANS 150u
typedef struct {
    uint32_t keys;
    uint32_t dial;
    uint16_t x, y, phase;
} g100d_event_t;

/* The UI task is the only reader. Producers never wait for the UI or SD. */
typedef struct {
    g100d_event_t items[G100D_EVENT_COUNT];
    atomic_uint head, tail, writing, overflow;
    atomic_uint ready, capture, missed;
    atomic_uint display_budget;
    uint32_t last_keys;
    uint32_t last_dial;
    g100d_input_t input;
} g100d_events_t;

bool g100d_post_keys(g100d_events_t *events, uint32_t held, uint32_t dial);
bool g100d_post_touch(g100d_events_t *events, const uint16_t *packet);
void g100d_events_enable(g100d_events_t *events, bool enabled);
bool g100d_dispatch(g100d_events_t *events, prismanta_app_t *app, uint32_t now);
/* The worker renews this only while it owns a valid LCD pair. */
void g100d_hold_display(g100d_events_t *events, bool hold);
bool g100d_keep_front(g100d_events_t *events, uint16_t current, uint32_t *index);
#endif
