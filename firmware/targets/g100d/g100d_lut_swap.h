#ifndef PRISMANTA_G100D_LUT_SWAP_H
#define PRISMANTA_G100D_LUT_SWAP_H

#include <stdatomic.h>
#include <stdint.h>

enum { G100D_SWAP_IDLE, G100D_SWAP_ARMED, G100D_SWAP_COMMITTING };

/* The UI has already cached the back buffer's resource ID. If we cancel
 * before VSync publishes that buffer, the ID no longer describes the front
 * buffer. A cache hit here would leave the previous LUT active indefinitely. */
static inline void g100d_cancel_lut_swap(atomic_uint *state, uint32_t *staged_id) {
    unsigned expected = G100D_SWAP_ARMED;
    if (atomic_compare_exchange_strong(state, &expected, G100D_SWAP_IDLE)) {
        *staged_id = 0u;
    } else {
        /* VSync may already own the swap. Let it finish before reusing the
         * back buffer and keep the cache entry for the newly active LUT. */
        while (atomic_load(state) == G100D_SWAP_COMMITTING) {
            atomic_signal_fence(memory_order_seq_cst);
        }
    }
}

#endif
