#ifndef PRISMANTA_LIBRARY_H
#define PRISMANTA_LIBRARY_H
#include "prismanta_core.h"
#include "prismanta_stamp.h"
#include "prismanta_frame.h"

/* Mirrors studio/camera/format.go. All reads are relative to PRISM/. */
#define PM_LIB_ITEMS 1024u
#define PM_FILM_GROUPS 8u
#define PM_MENU_GROUPS 10u

#define PM_INDEX_BYTES (12u + 28u * PM_LIB_ITEMS)
/* Extended layouts add an 8-byte video header and six bytes of per-look tuning. */
#define PM_LAYOUT_BYTES (32u + 18u * PM_LIB_ITEMS)
#define PM_RESOURCE_BYTES (PRISMANTA_NLUT_HEADER_LEN + PRISMANTA_NLUT_REC_SIZE)
/* Current table and four neighbors. This is not the Quick list capacity. */
#define PM_CACHE_SIZE 5u
typedef struct {
    _Alignas(64) uint8_t bytes[12u + 10u * PM_LIB_ITEMS];
} pm_swatch_table_t;

typedef int (*pm_library_read_t)(const char *leaf, void *dst, size_t cap);
typedef int (*pm_library_write_t)(const char *leaf, const void *src, size_t len);

typedef union {
    _Alignas(64) uint8_t scratch[PM_LAYOUT_BYTES];
    /* The LCD borrows this workspace between card operations. Its size
     * must not depend on how many catalog records the card can hold. */
    uint8_t pixels[PRISMANTA_READY_WIDTH * PRISMANTA_READY_HEIGHT * 4u];
    struct {
        uint16_t head[PM_LIB_ITEMS], next[PM_LIB_ITEMS];
        uint8_t seen[PM_LIB_ITEMS];
    } lookup;
} pm_workspace_t;

typedef struct prismanta_library {
    _Alignas(64) uint8_t index[PM_INDEX_BYTES];
    _Alignas(64) uint8_t layout[PM_LAYOUT_BYTES];
    pm_workspace_t *work;
    pm_video_t video, editing;
    pm_stamp_t stamp, editing_stamp;
    pm_frame_t frame, editing_frame;
    uint8_t picture_row, picture_focus;
    uint16_t other_active, other_last;
    bool movie;
    uint8_t video_notice;
    uint16_t notice_ms;
    _Alignas(64) uint8_t cache[PM_CACHE_SIZE][PM_RESOURCE_BYTES];
    uint32_t cached[PM_CACHE_SIZE];
    uint16_t view[PM_LIB_ITEMS];
    uint16_t items, films, visible, cursor;
    const pm_swatch_table_t *swatches;
    uint8_t current, hand, pinned, filter, error, prefetch;
    uint8_t groups[2]; /* Last film and LUT categories for this session. */
    uint16_t remembered[2][PM_MENU_GROUPS]; /* Last chosen position in each category. */
    uint8_t headings[PM_MENU_GROUPS], heading_count, tune_pin, original_variant;
    uint8_t batching;
    uint16_t temporary_pos;
    uint8_t saved_row[12]; /* Original card values while a temporary edit is active. */
    int32_t pending_steps;
    pm_library_read_t read;
    pm_library_write_t write;
} prismanta_library_t;

int prismanta_library_mount(prismanta_app_t *app, prismanta_library_t *lib, pm_workspace_t *work, pm_library_read_t read,
                            pm_library_write_t write, pm_swatch_table_t *swatches);
void prismanta_video_mode(prismanta_app_t *app, bool movie);
void prismanta_video_notice(prismanta_app_t *app, unsigned result);
int prismanta_library_save(prismanta_app_t *app);
/* Combine adjacent picker turns already queued for a single display frame. */
void prismanta_library_input_batch(prismanta_app_t *app, bool begin);
void prismanta_library_idle(prismanta_app_t *app);
/* Returns the source for default settings, caller storage for a graded table,
 * or NULL when the effect is off or storage is too small. */
const uint8_t *prismanta_output_table(const prismanta_app_t *app, uint8_t *dst, size_t capacity);
const uint8_t *prismanta_active_table(const prismanta_app_t *app);
#endif
