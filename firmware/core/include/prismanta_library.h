#ifndef PRISMANTA_LIBRARY_H
#define PRISMANTA_LIBRARY_H
#include "prismanta_core.h"

/* Mirrors prismanta-lut/src/library.rs. All reads are relative to PRISM/. */
#define PM_LIB_ITEMS 4096u
#define PM_FILM_SLOTS 21u
#define PM_INDEX_BYTES (12u + 28u * PM_LIB_ITEMS)
#define PM_LAYOUT_BYTES (24u + 12u * (PM_FILM_SLOTS + PM_LIB_ITEMS))
#define PM_RESOURCE_BYTES (PRISMANTA_NLUT_HEADER_LEN + PRISMANTA_NLUT_REC_SIZE)
#define PM_CACHE_SIZE 5u

typedef int (*pm_library_read_t)(const char *leaf, void *dst, size_t cap);
typedef int (*pm_library_write_t)(const char *leaf, const void *src, size_t len);

typedef struct prismanta_library {
    _Alignas(64) uint8_t index[PM_INDEX_BYTES];
    _Alignas(64) uint8_t layout[PM_LAYOUT_BYTES];
    _Alignas(64) uint8_t scratch[PM_LAYOUT_BYTES];
    _Alignas(64) uint8_t cache[PM_CACHE_SIZE][PM_RESOURCE_BYTES];
    uint32_t cached[PM_CACHE_SIZE];
    uint16_t view[PM_LIB_ITEMS];
    uint16_t items, visible, cursor;
    uint8_t current, hand, pinned, filter, dirty, error, prefetch;
    uint8_t groups[2]; /* Last film and LUT categories for this session. */
    pm_library_read_t read;
    pm_library_write_t write;
} prismanta_library_t;

int prismanta_library_mount(prismanta_app_t *app, prismanta_library_t *lib, pm_library_read_t read,
                            pm_library_write_t write);
int prismanta_library_save(prismanta_app_t *app);
void prismanta_library_idle(prismanta_app_t *app);
/* Returns the source for default settings, caller storage for a graded table,
 * or NULL when the effect is off or storage is too small. */
const uint8_t *prismanta_output_table(const prismanta_app_t *app, uint8_t *dst, size_t capacity);
const uint8_t *prismanta_active_table(const prismanta_app_t *app);
#endif
