#ifndef PRISMANTA_G100D_RELOAD_H
#define PRISMANTA_G100D_RELOAD_H

#include <stdint.h>

/* Stable FARPOOL tail layout (must match g100d.ld and entry.S).
 * [0x0537B000..0x0537E000): fixed UI task stack (12 KiB, inside TCB bounds)
 * [0x0537E000..0x0537F000): reload control and copied stub (above stack top)
 * Neither region is in the file image. New images clear .far data only
 * (up to __far_data_end = 0x0537A580), so stack and reload region survive.
 * The reloader runs on the same fixed UI stack, reset to its top.
 */
#define G100D_UI_STACK_BASE     0x0537B000u
#define G100D_UI_STACK_TOP      (G100D_UI_STACK_BASE + 0x00003000u)
#define G100D_RELOAD_BASE       0x0537E000u
#define G100D_RELOAD_REGION_END (G100D_RELOAD_BASE + 0x00001000u)
#define G100D_RELOAD_STACK_TOP  G100D_UI_STACK_TOP
#define G100D_RELOAD_CONTROL    (G100D_RELOAD_BASE + 0x00000000u)
#define G100D_RELOAD_STUB_ADDR  (G100D_RELOAD_BASE + 0x00000100u)
#define G100D_RELOAD_STUB_MAX   0x00000300u

#define G100D_RELOAD_CALLS_MAGIC   0x524C4F44u /* 'DOLR' little-endian tag */
#define G100D_RELOAD_CONTROL_MAGIC 0x524C4452u
#define G100D_LOADER_CALLS_PRIMARY 0x50524D31u /* 'PRM1' Loader v1 armed FW.BIN */
#define G100D_LOADER_CALLS_BACKUP  0x50524D32u /* 'PRM2' Loader v1 armed FW.BAK */

typedef struct {
    uint32_t src;
    uint32_t len;
    uint32_t task_id;
    uint32_t magic;
} g100d_reload_control_t;

#endif
