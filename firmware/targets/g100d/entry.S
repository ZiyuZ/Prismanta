/* entry.S - Prismanta minimal Thumb-2 startup, cache helpers, and RAM hook trampolines
 * for Panasonic DC-G100D (MC3231, Cortex-A7, fw V1.5).
 */
    .syntax unified
    .thumb

    .section .text.head, "ax", %progbits
    .align 2

    .global _start
_start:
    /* Offset +0x00: 4-byte magic 'G100' verified by Stage-1 loader. */
    .word 0x30303147

    /* Offset +0x04: Thumb entry invoked as ((int (*)(uint32_t))0x05380005)(calls). */
    .thumb_func
    .global g100d_ldr_entry
g100d_ldr_entry:
    b.w prismanta_g100d_entry

    .text
    .align 2

    /* void g100d_icache_inv_all(void)
     * Inner-shareable I-cache & branch predictor invalidation across all Cortex-A7 cores.
     */
    .thumb_func
    .global g100d_icache_inv_all
g100d_icache_inv_all:
    movs r0, #0
    mcr p15, 0, r0, c7, c1, 0   /* ICIALLUIS */
    mcr p15, 0, r0, c7, c1, 6   /* BPIALLIS  */
    dsb sy
    isb sy
    bx lr

    /* void g100d_dcache_clean_range(const void *addr, uint32_t len)
     * Clean D-cache by MVA to PoC (DCCMVAC) over [addr, addr + len).
     * Derives minimum D-cache line size dynamically from CTR.DminLine.
     */
    .thumb_func
    .global g100d_dcache_clean_range
g100d_dcache_clean_range:
    cbz r1, 2f
    mrc p15, 0, r2, c0, c0, 1   /* Read CTR */
    ubfx r2, r2, #16, #4        /* DminLine = log2(words) */
    movs r3, #4
    lsl r3, r3, r2              /* line_bytes = 4 << DminLine */
    add r1, r0, r1              /* end = addr + len */
    sub r2, r3, #1              /* line_mask = line_bytes - 1 */
    bic r0, r0, r2              /* align start down */
1:
    mcr p15, 0, r0, c7, c10, 1  /* DCCMVAC */
    add r0, r0, r3
    cmp r0, r1
    blo 1b
    dsb sy
2:
    bx lr

    /* RAM hook trampoline: ISP 3D LUT apply @ 0x04C7239A (orig bl 0x04C7194C). */
    .thumb_func
    .global prismanta_lut_tramp
prismanta_lut_tramp:
    push {r4, lr}
    mov r4, r0
    bl prismanta_lut_hook_pre
    mov r0, r4
    ldr r12, orig_lut_apply
    blx r12
    pop {r4, pc}

    /* RAM hook trampoline: key scan @ 0x04D22D1A (orig bl 0x04D20AE8). */
    .thumb_func
    .global prismanta_key_tramp
prismanta_key_tramp:
    push {r4, lr}
    mov r4, r0
    bl prismanta_key_hook_pre
    mov r0, r4
    ldr r12, orig_key_scan
    blx r12
    pop {r4, pc}

    /* RAM hook trampoline: touch dispatch @ 0x04E8C636 & 0x04E8CCD0 (orig bl 0x04E8C104).
     * Swallows the touch event when prismanta_touch_hook_pre() returns non-zero.
     * Pushes 6 registers (24 bytes) to preserve 8-byte AAPCS stack alignment.
     */
    .thumb_func
    .global prismanta_touch_tramp
prismanta_touch_tramp:
    push {r3, r4, r5, r6, r7, lr}
    mov r4, r0
    mov r5, r1
    mov r6, r2
    mov r7, r3
    bl prismanta_touch_hook_pre
    cbz r0, 1f
    pop {r3, r4, r5, r6, r7, pc}
1:
    mov r0, r4
    mov r1, r5
    mov r2, r6
    mov r3, r7
    ldr r12, orig_touch_dispatch
    blx r12
    pop {r3, r4, r5, r6, r7, pc}

    /* LCD swap. Preserve the stock argument registers and return address
     * for a tail call whenever the UI task does not own the front plane. */
    .thumb_func
    .global prismanta_display_tramp
prismanta_display_tramp:
    push {r0-r4, lr}
    mov r0, r1
    bl prismanta_display_hold
    cbz r0, 1f
    pop {r0-r4, lr}
    movs r0, #1
    bx lr
1:
    pop {r0-r4, lr}
    ldr r12, orig_display_swap
    bx r12

    .align 2
orig_display_swap:
    .word 0x054F3253
orig_lut_apply:
    .word 0x04C7194D
orig_key_scan:
    .word 0x04D20AE9
orig_touch_dispatch:
    .word 0x04E8C105

    /* Keep the existing warm-restart entry points fixed. Both still-image
     * JPEG builders share this ABI and preserve the original return address. */
    .thumb_func
    .global prismanta_jpeg_tramp
prismanta_jpeg_tramp:
    b.w prismanta_jpeg_select

    /* RAM hook trampoline: decide_efc_or_eshtr @ 0x04C58776 / 0x04C59702 / 0x04C59A8C
     * (orig bl 0x04C579E4). The callee reads 5 caller stack arguments ([sp+0..0x10]),
     * so preserve SP/LR and use only caller-saved r12 (ip). */
    .thumb_func
    .global prismanta_efc_decide_tramp
prismanta_efc_decide_tramp:
    ldr r12, =g_efc_unlock
    ldr r12, [r12]
    cmp r12, #0
    beq 1f
    ldr r12, =0x06A47798
    ldrb r12, [r12]
    cmp r12, #1
    it eq
    moveq r3, #1
1:
    ldr r12, =0x04C579E5
    bx r12
    .pool

    /* Noreturn stack switch used for both self-reload and resuming the new
     * build's UI task on the same TCB. r0 = stack top, r1 = Thumb target. */
    .thumb_func
    .global g100d_reload_switch
g100d_reload_switch:
    mov sp, r0
    movs r0, #0
    bx r1

    /* Reload stub copied verbatim to 0x0537E100 before the image is replaced.
     * It must not reference any symbol inside the application image. */
    .section .text.reload_stub, "ax", %progbits
    .align 2
    /* C copies this range as bytes. A Thumb function symbol would add 1
     * to the source address. Only the call to the RAM copy needs bit 0. */
    .global g100d_reload_stub_start
    .type g100d_reload_stub_start, %object
g100d_reload_stub_start:
    push {r4-r6, lr}
    ldr r4, =0x0537E000        /* g100d_reload_control_t */
    ldr r5, [r4, #0]           /* src (staged in .osd) */
    ldr r6, [r4, #4]           /* len */
    ldr r1, =0x05380000        /* destination image base */
    mov r2, r6
    cbz r2, 2f
1:
    ldrb r3, [r5], #1
    strb r3, [r1], #1
    subs r2, r2, #1
    bne 1b
2:
    ldr r0, =0x05380000
    mov r1, r6
    ldr r3, =0x04F24050        /* stock dcache clean+invalidate (ARM) */
    blx r3
    movs r0, #0
    mcr p15, 0, r0, c7, c1, 0  /* ICIALLUIS */
    mcr p15, 0, r0, c7, c1, 6  /* BPIALLIS  */
    dsb sy
    isb sy
    ldr r0, =0x524C4F44        /* G100D_RELOAD_CALLS_MAGIC */
    ldr r1, =0x05380005        /* new Stage-2 entry (Thumb) */
    blx r1
3:
    ldr r0, =1000
    ldr r3, =0x04D7A7E5        /* stock dly_tsk (Thumb); park on failure */
    blx r3
    b 3b
    .align 2
    .pool
    .global g100d_reload_stub_end
g100d_reload_stub_end:
    .size g100d_reload_stub_start, . - g100d_reload_stub_start

    /* Stock shutter conversion. Replay the two displaced instructions and
     * resume just after the optional Synchro Scan branch. */
    .section .text.stock_lines, "ax", %progbits
    .align 2
    .thumb_func
    .global g100d_stock_lines
g100d_stock_lines:
    push {r4, r5, r6, lr}
    mov r4, r1
    ldr.w pc, =0x04c63b07
    .pool
