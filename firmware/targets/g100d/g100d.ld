/* g100d.ld - Prismanta standalone linker script for Panasonic DC-G100D (MC3231, fw V1.5).
 *
 * Pure volatile RAM execution layout:
 *   FARPOOL : 0x05340000 .. 0x0537FFFF (256 KiB) - large static buffers (.far)
 *   LDR     : 0x05380000 .. 0x053EFFFF (448 KiB) - G100DLDR.BIN image + .bss tail
 *
 * Only .text/.rodata/.data are emitted into G100DLDR.BIN. The startup
 * code clears .bss and .far. The compositor overwrites .osd before use.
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

    .far (NOLOAD) : {
        . = ALIGN(64);
        __far_start = .;
        *(.far*)
        . = ALIGN(64);
        __far_end = .;
    } > FARPOOL
    ASSERT(__far_end <= 0x05380000, "G100D .far exceeds FARPOOL limit 0x05380000")

    /DISCARD/ : {
        *(.ARM.exidx*)
        *(.ARM.extab*)
        *(.comment*)
        *(.note*)
    }
}
