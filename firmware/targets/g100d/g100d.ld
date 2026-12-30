/* g100d.ld - Prismanta standalone linker script for Panasonic DC-G100D (MC3231, fw V1.5).
 *
 * Pure volatile RAM execution layout:
 *   FARPOOL : 0x05340000 .. 0x0537FFFF (256 KiB) - large static buffers (.far)
 *   LDR     : 0x05380000 .. 0x053EFFFF (448 KiB) - G100DLDR.BIN image + .bss tail
 *
 * Only .text/.rodata/.data are emitted into G100DLDR.BIN. The stage-2 entry
 * clears .bss and .far data objects; the fixed UI stack and reload region above
 * __far_data_end survive warm reloads.
 */

ENTRY(_start)

MEMORY {
    FARPOOL (rw) : ORIGIN = 0x05340000, LENGTH = 0x40000
    LDR (rwx)    : ORIGIN = 0x05380000, LENGTH = 0x70000
}

SECTIONS {
    .text 0x05380000 : {
        KEEP(*(.text.head))
        *(.text*)
        *(.rodata*)
        . = ALIGN(4);
    } > LDR

    .data : {
        . = ALIGN(4);
        *(.data*)
        . = ALIGN(4);
    } > LDR

    __img_end = .;
    ASSERT(__img_end <= 0x053E50C0, "G100D image overlaps .bss region at 0x053E50C0")

    .osd (NOLOAD) : {
        . = ALIGN(64);
        __osd_start = .;
        *(.osd)
        . = ALIGN(64);
        __osd_end = .;
    } > LDR
    ASSERT(__osd_end <= 0x053E50C0, "OSD workspace overlaps G100D .bss")

    .bss 0x053E50C0 (NOLOAD) : {
        . = ALIGN(64);
        __bss_start = .;
        *(.bss*)
        *(COMMON)
        . = ALIGN(64);
        __bss_end = .;
    } > LDR
    ASSERT(__bss_end <= 0x053F0000, "G100D .bss exceeds 0x053F0000 hard limit")
    /* stage_image rejects reads that reach capacity. Include the PMFT footer. */
    ASSERT(__bss_start - __osd_start >= 192 * 1024, "G100D reload staging below 192 KiB")
    ASSERT(__img_end - ORIGIN(LDR) + 16 < __bss_start - __osd_start, "G100D image exceeds reload staging")

    .far 0x05340000 (NOLOAD) : {
        . = ALIGN(64);
        __far_start = .;
        *(.far)
        . = ALIGN(64);
        __far_data_end = .;
    } > FARPOOL
    ASSERT(__far_data_end <= 0x0537B000, "G100D .far overflows fixed UI stack region")

    /* Fixed UI stack: the task survives self-reload and keeps one TCB stack ABI. */
    .uistack 0x0537B000 (NOLOAD) : {
        __ui_stack_start = .;
        KEEP(*(.far.stack))
        . = ALIGN(64);
        __ui_stack_end = .;
    } > FARPOOL
    ASSERT(__ui_stack_start == 0x0537B000, "G100D UI stack base moved")
    ASSERT(__ui_stack_end == 0x0537E000, "G100D UI stack size changed or overflowed reload region")

    /* 0x0537E000..0x0537F000 is reserved for reload control and copied stub
     * (the reloader resets SP to __ui_stack_end and grows down into .uistack). */
    __far_end = __ui_stack_end;
    ASSERT(__far_end <= 0x0537E000, "G100D reload region overlaps .uistack")

    /DISCARD/ : {
        *(.ARM.exidx*)
        *(.ARM.extab*)
        *(.comment*)
        *(.note*)
    }
}
