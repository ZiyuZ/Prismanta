#ifndef PRISMANTA_HAL_H
#define PRISMANTA_HAL_H

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

/* Unified logical input keys across camera models and PC simulator. */
typedef enum {
    PRISMANTA_KEY_NONE = 0,
    PRISMANTA_KEY_UP = 1,
    PRISMANTA_KEY_DOWN = 2,
    PRISMANTA_KEY_LEFT = 3,
    PRISMANTA_KEY_RIGHT = 4,
    PRISMANTA_KEY_SET = 5,
    PRISMANTA_KEY_DISP = 6,
    PRISMANTA_KEY_BACK = 7,
    PRISMANTA_KEY_PLAY = 8,
    PRISMANTA_KEY_FN1 = 9,
    PRISMANTA_KEY_FN2 = 10,
} prismanta_key_t;

typedef enum {
    PRISMANTA_TOUCH_NONE = 0,
    PRISMANTA_TOUCH_DOWN = 1,
    PRISMANTA_TOUCH_UP = 2,
    PRISMANTA_TOUCH_MOVE = 3,
} prismanta_touch_phase_t;

typedef struct {
    uint16_t width;
    uint16_t height;
    uint8_t *rgba; /* Caller-owned fixed buffer: width * height * 4 bytes */
} prismanta_fb_t;

/*
 * Platform abstraction table implemented by each camera target
 * (targets/g100d, targets/gx85) and by the host simulator (targets/sim_dll).
 * firmware/core/ must only interact with hardware through this interface.
 */
typedef struct {
    uint32_t (*ticks_ms)(void);
    int (*file_read)(const char *path, void *dst, size_t max_len, size_t *out_len);
    int (*file_write_atomic)(const char *path, const void *src, size_t len);
    int (*lut3d_apply_9x9x9)(const uint8_t *packed_lut, size_t len);
    void (*log_msg)(const char *msg);
} prismanta_hal_t;

#ifdef __cplusplus
}
#endif

#endif /* PRISMANTA_HAL_H */
