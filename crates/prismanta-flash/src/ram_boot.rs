//! Compact G100D V1.5 RAM bootstrap layout and Thumb-2 branch encoders.
//!
//! Eliminates the diagnostic `STATE_INIT` / `STATE_RAM` writes from the legacy
//! 62-halfword loader while keeping every functional safety step (SD volume
//! registration, D-cache clean+invalidate before/after read, minimum length
//! check, `"G100"` magic check, I-cache invalidate, and Thumb entry hand-off).
//!
//! The resulting contiguous Stage-1 blob is 88 bytes (44 halfwords) at
//! `0x0527_5914..0x0527_596C`, fitting inside the 148-byte `0xFF` code cave
//! (`0x0527_5914..0x0527_59A8`) within a single 1 KiB block read.

use crate::FlashError;

pub const BASE: u32 = 0x04A8_0000;

pub const HOOK_OFF: u32 = 0x001C_CB16;
pub const ORIG_TARGET_OFF: u32 = 0x001C_BEF4;
pub const READFILE_OFF: u32 = 0x003A_560A;
pub const DCACHE_CINV_OFF: u32 = 0x004A_4050;
pub const ICACHE_INV_OFF: u32 = 0x004A_4278;

pub const HOOK_RAM: u32 = BASE + HOOK_OFF;
pub const CAVE_OFF: u32 = 0x007F_5914;
pub const CAVE_RAM: u32 = BASE + CAVE_OFF;

pub const LDR_BASE_RAM: u32 = 0x0538_0000;
pub const LDR_WINDOW: u32 = 0x0007_0000;

pub const CAVE_BLK: u32 = CAVE_RAM & !0xFF;
pub const HOOK_BLK: u32 = HOOK_RAM & !0xFF;

pub const EXPECT_HOOK_ORIG: [u8; 4] = [0xFF, 0xF7, 0xED, 0xF9];
pub const PATH_BYTES: &[u8; 16] = b"A:\\PRISM\\FW.BIN\0";
pub const LOADER_MAGIC_U32: u32 = 0x3030_3147; // "G100"

/// Read-only preflight anchors for stock Lumix DC-G100D firmware V1.5.
pub const VERSION_WORDS: [(u32, u16); 2] = [(0x04B1_81E2, 0x0150), (0x04B6_0000, 0x0150)];

pub const STAGE1_LEN: usize = 88;
pub const STAGE1_HALFWORDS: usize = STAGE1_LEN / 2;

/// Encodes a Thumb-2 `B.W` (`link = false`) or `BL` (`link = true`) instruction.
pub fn encode_t2_branch(src: u32, dst: u32, link: bool) -> Result<[u8; 4], FlashError> {
    let delta = (dst as i64) - ((src as i64) + 4);
    if (delta & 1) != 0 || !(-(1 << 24)..(1 << 24)).contains(&delta) {
        return Err(FlashError::SafetyAbort(format!(
            "Thumb-2 分支超出范围: {src:#010x} -> {dst:#010x}"
        )));
    }
    let s = ((delta >> 24) & 1) as u16;
    let i1 = ((delta >> 23) & 1) as u16;
    let i2 = ((delta >> 22) & 1) as u16;
    let imm10 = ((delta >> 12) & 0x3FF) as u16;
    let imm11 = ((delta >> 1) & 0x7FF) as u16;
    let j1 = (!(i1 ^ s)) & 1;
    let j2 = (!(i2 ^ s)) & 1;
    let hw1 = 0xF000 | (s << 10) | imm10;
    let hw2 = (if link { 0xD000 } else { 0x9000 }) | (j1 << 13) | (j2 << 11) | imm11;
    let mut out = [0u8; 4];
    out[0..2].copy_from_slice(&hw1.to_le_bytes());
    out[2..4].copy_from_slice(&hw2.to_le_bytes());
    Ok(out)
}

/// Encodes a Thumb-2 `BLX <label>` instruction targeting an ARM-aligned address.
pub fn encode_t2_blx(src: u32, dst_arm: u32) -> Result<[u8; 4], FlashError> {
    if (dst_arm & 3) != 0 {
        return Err(FlashError::SafetyAbort(format!(
            "Thumb-2 BLX 目标未按 4 字节对齐: {dst_arm:#010x}"
        )));
    }
    let pc_aligned = ((src + 4) & !3) as i64;
    let delta = (dst_arm as i64) - pc_aligned;
    if (delta & 3) != 0 || !(-(1 << 24)..(1 << 24)).contains(&delta) {
        return Err(FlashError::SafetyAbort(format!(
            "Thumb-2 BLX 超出范围: {src:#010x} -> {dst_arm:#010x}"
        )));
    }
    let s = ((delta >> 24) & 1) as u16;
    let i1 = ((delta >> 23) & 1) as u16;
    let i2 = ((delta >> 22) & 1) as u16;
    let imm10h = ((delta >> 12) & 0x3FF) as u16;
    let imm10l = ((delta >> 2) & 0x3FF) as u16;
    let j1 = (!(i1 ^ s)) & 1;
    let j2 = (!(i2 ^ s)) & 1;
    let hw1 = 0xF000 | (s << 10) | imm10h;
    let hw2 = 0xC000 | (j1 << 13) | (j2 << 11) | (imm10l << 1);
    let mut out = [0u8; 4];
    out[0..2].copy_from_slice(&hw1.to_le_bytes());
    out[2..4].copy_from_slice(&hw2.to_le_bytes());
    Ok(out)
}

/// Builds the contiguous 88-byte (44-halfword) G100D V1.5 Stage-1 RAM loader.
///
/// The prologue pushes four registers (r4, r5, r6, lr) so the stack stays
/// 8-byte aligned at every stock AAPCS call; the original 3-register push
/// left SP 4 mod 8 in `readfile`, D-cache and I-cache helpers.
///
/// Layout (relative to `CAVE_RAM = 0x0527_5914`):
/// - `0x00..0x3E`: Thumb-2 code (62 bytes)
/// - `0x3E..0x40`: alignment `nop`
/// - `0x40..0x48`: literal pool (`LDR_BASE_RAM`, `"G100"`)
/// - `0x48..0x58`: `"A:\\PRISM\\FW.BIN\0"` (16 bytes)
pub fn build_compact_stage1() -> Result<[u8; STAGE1_LEN], FlashError> {
    let mut buf = [0u8; STAGE1_LEN];
    let mut off = 0usize;

    let mut push = |bytes: &[u8]| {
        buf[off..off + bytes.len()].copy_from_slice(bytes);
        off += bytes.len();
    };

    // 0x00: push {r4, r5, r6, lr} (16 bytes keeps SP 8-byte aligned for stock calls)
    push(&[0x70, 0xB5]);
    // 0x02: bl ORIG_TARGET_OFF (register SD volume)
    let bl_orig = encode_t2_branch(CAVE_OFF + 0x02, ORIG_TARGET_OFF, true)?;
    push(&bl_orig);
    // 0x06: ldr r4, [pc, #imm] -> pool_ldr_base (0x40)
    push(&[0x00, 0x4C]);
    // 0x08: mov.w r5, #0x70000
    push(&[0x4F, 0xF4, 0xE0, 0x25]);
    // 0x0C: mov r0, r4; mov r1, r5
    push(&[0x20, 0x46, 0x29, 0x46]);
    // 0x10: blx DCACHE_CINV_OFF
    let blx_dc1 = encode_t2_blx(CAVE_OFF + 0x10, DCACHE_CINV_OFF)?;
    push(&blx_dc1);
    // 0x14: adr r0, path (0x48)
    push(&[0x00, 0xA0]);
    // 0x16: mov r1, r4; mov r2, r5
    push(&[0x21, 0x46, 0x2A, 0x46]);
    // 0x1A: bl READFILE_OFF
    let bl_read = encode_t2_branch(CAVE_OFF + 0x1A, READFILE_OFF, true)?;
    push(&bl_read);
    // 0x1E: cmp r0, #8
    push(&[0x08, 0x28]);
    // 0x20: blt exit (0x3C)
    push(&[0x00, 0xDB]);
    // 0x22: mov r0, r4; mov r1, r5
    push(&[0x20, 0x46, 0x29, 0x46]);
    // 0x26: blx DCACHE_CINV_OFF
    let blx_dc2 = encode_t2_blx(CAVE_OFF + 0x26, DCACHE_CINV_OFF)?;
    push(&blx_dc2);
    // 0x2A: ldr r0, [r4]
    push(&[0x20, 0x68]);
    // 0x2C: ldr r1, [pc, #imm] -> pool_magic (0x44)
    push(&[0x00, 0x49]);
    // 0x2E: cmp r0, r1
    push(&[0x88, 0x42]);
    // 0x30: bne exit (0x3C)
    push(&[0x00, 0xD1]);
    // 0x32: blx ICACHE_INV_OFF
    let blx_ic = encode_t2_blx(CAVE_OFF + 0x32, ICACHE_INV_OFF)?;
    push(&blx_ic);
    // 0x36: movs r0, #1
    push(&[0x01, 0x20]);
    // 0x38: adds r1, r4, #5
    push(&[0x61, 0x1D]);
    // 0x3A: blx r1
    push(&[0x88, 0x47]);
    // 0x3C: exit: pop {r4, r5, r6, pc}
    push(&[0x70, 0xBD]);
    // 0x3E: alignment nop
    push(&[0x00, 0xBF]);
    // 0x40: literal pool
    push(&LDR_BASE_RAM.to_le_bytes());
    push(&LOADER_MAGIC_U32.to_le_bytes());
    // 0x48: path string
    push(PATH_BYTES);

    debug_assert_eq!(off, STAGE1_LEN);

    // Patch PC-relative immediates from exact byte offsets.
    let exit_off = 0x3Cu32;
    let pool_ldr_base = 0x40u32;
    let pool_magic = 0x44u32;
    let path_off = 0x48u32;

    buf[0x06] = ((pool_ldr_base - ((0x06 + 4) & !3)) / 4) as u8;
    buf[0x14] = ((path_off - ((0x14 + 4) & !3)) / 4) as u8;
    buf[0x20] = ((exit_off - (0x20 + 4)) / 2) as u8;
    buf[0x2C] = ((pool_magic - ((0x2C + 4) & !3)) / 4) as u8;
    buf[0x30] = ((exit_off - (0x30 + 4)) / 2) as u8;

    Ok(buf)
}

/// Complete, whitelisted RAM write plan for G100D V1.5.
#[derive(Debug, Clone)]
pub struct RamPlan {
    pub cave_bytes: [u8; STAGE1_LEN],
    pub cave_halfwords: Vec<(u32, u16)>,
    pub hook_patch_bytes: [u8; 4],
    pub hook_halfwords: [(u32, u16); 2],
}

impl RamPlan {
    /// Builds and self-verifies the pinned G100D V1.5 RAM plan.
    pub fn g100d_v1_5() -> Result<Self, FlashError> {
        let stock_hook = encode_t2_branch(HOOK_OFF, ORIG_TARGET_OFF, true)?;
        if stock_hook != EXPECT_HOOK_ORIG {
            return Err(FlashError::SafetyAbort(
                "内置原厂钩子编码自检失败，已中止。".to_string(),
            ));
        }

        let cave_bytes = build_compact_stage1()?;
        let mut cave_halfwords = Vec::with_capacity(STAGE1_HALFWORDS);
        for i in (0..STAGE1_LEN).step_by(2) {
            let val = u16::from_le_bytes([cave_bytes[i], cave_bytes[i + 1]]);
            cave_halfwords.push((CAVE_RAM + i as u32, val));
        }

        let hook_patch_bytes = encode_t2_branch(HOOK_OFF, CAVE_OFF, true)?;
        let hook_halfwords = [
            (
                HOOK_RAM,
                u16::from_le_bytes([hook_patch_bytes[0], hook_patch_bytes[1]]),
            ),
            (
                HOOK_RAM + 2,
                u16::from_le_bytes([hook_patch_bytes[2], hook_patch_bytes[3]]),
            ),
        ];

        Ok(Self {
            cave_bytes,
            cave_halfwords,
            hook_patch_bytes,
            hook_halfwords,
        })
    }

    /// Refuses any write outside the pinned Stage-1 cave or 2-halfword mount hook.
    pub fn ensure_whitelisted(&self, addr: u32) -> Result<(), FlashError> {
        if self.cave_halfwords.iter().any(|(a, _)| *a == addr)
            || self.hook_halfwords.iter().any(|(a, _)| *a == addr)
        {
            return Ok(());
        }
        Err(FlashError::SafetyAbort(format!(
            "地址 {addr:#010x} 不在 G100D RAM 安全白名单内，已拒绝写入。"
        )))
    }
}

/// Extracts `len` bytes starting at `addr` from a block starting at `block_base`.
pub fn bytes_at(block: &[u8], block_base: u32, addr: u32, len: usize) -> Result<&[u8], FlashError> {
    let off = addr.checked_sub(block_base).ok_or_else(|| {
        FlashError::SafetyAbort(format!(
            "地址 {addr:#010x} 小于读取块基址 {block_base:#010x}"
        ))
    })? as usize;
    let end = off
        .checked_add(len)
        .ok_or_else(|| FlashError::SafetyAbort(format!("读取范围溢出: {addr:#010x}+{len}")))?;
    block.get(off..end).ok_or_else(|| {
        FlashError::SafetyAbort(format!(
            "范围 {addr:#010x}+{len} 超出读取块 {block_base:#010x} ({} 字节)",
            block.len()
        ))
    })
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn compact_loader_keeps_aapcs_stack_alignment() {
        let blob = build_compact_stage1().unwrap();
        assert_eq!(blob.len(), 88);
        // push {r4, r5, r6, lr}: 4 registers = 16 bytes, SP stays 8-byte aligned.
        assert_eq!(u16::from_le_bytes([blob[0], blob[1]]), 0xB570);
        // pop {r4, r5, r6, pc}
        assert_eq!(u16::from_le_bytes([blob[0x3C], blob[0x3D]]), 0xBD70);
        // Literal pool and path remain inside the verified 148-byte cave.
        assert_eq!(CAVE_RAM + blob.len() as u32, 0x0527_596C);
    }
}
