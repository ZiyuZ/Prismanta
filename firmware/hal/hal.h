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
    PRISMANTA_KEY_FRONT_PREV = 11,
    PRISMANTA_KEY_FRONT_NEXT = 12,
    PRISMANTA_KEY_REAR_PREV = 13,
    PRISMANTA_KEY_REAR_NEXT = 14,
    /* Targets reporting only one direction pair use the focused level. */
    PRISMANTA_KEY_DIAL_PREV = 15,
    PRISMANTA_KEY_DIAL_NEXT = 16,
    PRISMANTA_KEY_MANAGE = 17, /* long SET */
    PRISMANTA_KEY_FN3 = 18,
    PRISMANTA_KEY_FN4 = 19,
    PRISMANTA_KEY_HALF_PRESS = 20, /* exit only, never a menu trigger */
    PRISMANTA_KEY_ADJUST_PREV = 21, /* fine adjustment without moving the cursor */
    PRISMANTA_KEY_ADJUST_NEXT = 22,
    PRISMANTA_KEY_FN3_UP = 23,
} prismanta_key_t;

typedef enum {
    PRISMANTA_TOUCH_NONE = 0,
    PRISMANTA_TOUCH_DOWN = 1,
    PRISMANTA_TOUCH_UP = 2,
    PRISMANTA_TOUCH_MOVE = 3,
} prismanta_touch_phase_t;

/* NLUT record +23 after 'P','S'. Keep in sync with Studio's base style
 * codes. These are resource identifiers, independent of a body's menu IDs. */
enum {
    PRISMANTA_STYLE_STD = 1,
    PRISMANTA_STYLE_NAT = 2,
    PRISMANTA_STYLE_VLOG = 3,
    PRISMANTA_STYLE_CNEV2 = 4,
    PRISMANTA_STYLE_VIVD = 5,
    PRISMANTA_STYLE_LMONOD = 6,
    PRISMANTA_STYLE_PORT = 7,
    PRISMANTA_STYLE_LAND = 8,
    PRISMANTA_STYLE_LMONO = 9,
    PRISMANTA_STYLE_CNED2 = 10,
    PRISMANTA_STYLE_LCLASN = 11,
    PRISMANTA_STYLE_709L = 12,
    PRISMANTA_STYLE_FLAT = 13,
    PRISMANTA_STYLE_LEICAMONO = 14,
    PRISMANTA_STYLE_MONO = 15,
    PRISMANTA_STYLE_CNED = 16,
    PRISMANTA_STYLE_CNEV = 17,
    PRISMANTA_STYLE_CUST = 18,
    PRISMANTA_STYLE_SCNY = 19,
};

typedef struct {
    uint16_t width;
    uint16_t height;
    uint8_t *rgba; /* Caller-owned fixed buffer: width * height * 4 bytes */
} prismanta_fb_t;

/* Video options use tenths of a Hz. Zero flags leave the body untouched. */
enum { PM_VIDEO_SEPARATE = 1, PM_VIDEO_EXTEND = 2, PM_VIDEO_GATE = 4, PM_VIDEO_SCAN = 8 };
enum { PM_VIDEO_OK, PM_VIDEO_BUSY, PM_VIDEO_FORMAT, PM_VIDEO_FAILED };
typedef struct {
    uint16_t frequency;
    uint8_t flags;
} pm_video_t;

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
    /* Map a base tag (0 untagged, 255 unknown) to the body style byte,
     * or -1 for notification only. get/set access RAM, never Flash. */
    int (*photo_style_map)(uint8_t tag);
    void (*photo_style_get)(uint8_t *s, uint8_t *c);
    void (*photo_style_set)(uint8_t s, uint8_t c);
    /* Recognize native log input, including a custom slot based on Log. */
    bool (*photo_style_is_log)(uint8_t s, uint8_t c);
    unsigned (*video_apply)(pm_video_t options);
    void (*efc_apply)(bool enabled);
} prismanta_hal_t;

#ifdef __cplusplus
}
#endif

#endif /* PRISMANTA_HAL_H */
