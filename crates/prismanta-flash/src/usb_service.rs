//! Native pure-Rust USB transport and safe RAM activator for Lumix DC-G100D (`04DA:2370`).
//!
//! Uses `nusb` (WinUSB on Windows, IOKit on macOS, usbfs on Linux) with zero
//! Flash writes and strict preflight/read-back gates before installing the
//! 2-halfword mount hook at `0x04C4_CB16`.

use std::collections::VecDeque;
use std::sync::Arc;
use std::task::{Context, Poll, Wake, Waker};
use std::thread;
use std::time::{Duration, Instant};

use nusb::transfer::{Control, ControlType, Direction, EndpointType, Recipient, RequestBuffer};
use nusb::{Device, Interface};

use crate::FlashError;
use crate::ram_boot::{
    CAVE_BLK, EXPECT_HOOK_ORIG, HOOK_BLK, HOOK_RAM, RamPlan, VERSION_WORDS, bytes_at,
};

pub const SERVICE_VID: u16 = 0x04DA;
pub const SERVICE_PID: u16 = 0x2370;

pub const DEFAULT_TIMEOUT: Duration = Duration::from_millis(3000);
pub const DEFAULT_WRITE_DELAY: Duration = Duration::from_millis(75);

/// Commands used by read-only preflight: cave block, hook block, two version anchors.
pub const PREFLIGHT_COMMANDS: usize = 4;
/// One 1 KiB cave read-back after writing a Stage-1 batch.
pub const BATCH_READBACK_COMMANDS: usize = 1;
/// Two halfword writes for the mount hook.
pub const HOOK_WRITE_COMMANDS: usize = 2;
/// One 1 KiB hook-block read-back.
pub const HOOK_READBACK_COMMANDS: usize = 1;

/// Conservative per-service-session command budget.
///
/// The observed failure log showed 37 answered commands before the next one
/// timed out; external modern-Lumix research reports dispatch death around
/// 40-46 commands per power session. A fresh 32-bit install uses 30 commands
/// (4 preflight + 22 word writes + 1 cave read-back + 2 hook writes + 1 hook
/// read-back), leaving a small margin below this budget.
pub const SESSION_COMMAND_BUDGET: usize = 32;

/// Plan-assisted write operations for a contiguous halfword prefix.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
enum PlannedWrite {
    Halfword(u32, u16),
    Word(u32, u32),
}

fn planned_writes(todo: &[(u32, u16)]) -> Vec<PlannedWrite> {
    let mut ops = Vec::with_capacity(todo.len());
    let mut i = 0;
    while i < todo.len() {
        let (addr, low) = todo[i];
        if addr % 4 == 0 && i + 1 < todo.len() && todo[i + 1].0 == addr + 2 {
            let value = u32::from(low) | (u32::from(todo[i + 1].1) << 16);
            ops.push(PlannedWrite::Word(addr, value));
            i += 2;
        } else {
            ops.push(PlannedWrite::Halfword(addr, low));
            i += 1;
        }
    }
    ops
}

/// Number of commands needed to write the first `halfwords` entries of `todo`,
/// pairing aligned neighbouring halfwords into single 32-bit stores.
pub fn stage1_write_commands(todo: &[(u32, u16)], halfwords: usize) -> usize {
    planned_writes(&todo[..halfwords.min(todo.len())]).len()
}

/// Budget-aware planner using verified 32-bit writes for aligned halfword pairs.
///
/// Completing Stage-1 without also fitting the hook writes would leave a
/// `44/44 but not installed` state and force an extra restart for two
/// halfwords, so a non-final batch stops at least one halfword short.
pub fn plan_stage1_writes(todo: &[(u32, u16)], hook_stock: bool, budget: usize) -> usize {
    if todo.is_empty() || !hook_stock {
        return 0;
    }
    let fixed = PREFLIGHT_COMMANDS + BATCH_READBACK_COMMANDS;
    let hook_cost = HOOK_WRITE_COMMANDS + HOOK_READBACK_COMMANDS;
    let full_len = todo.len();
    let full_cost = fixed + stage1_write_commands(todo, full_len) + hook_cost;
    if full_cost <= budget {
        return full_len;
    }
    for candidate in (1..full_len).rev() {
        let cost = fixed + stage1_write_commands(todo, candidate);
        if cost <= budget {
            return candidate;
        }
    }
    0
}

fn class_len(cls: u8) -> usize {
    match cls {
        0x08 => 16,
        0x01 => 1030,
        0x02 => 32774,
        0x03 => 8198,
        0x04 => 4102,
        0x05 => 106,
        0x10 => 262,
        _ => 16,
    }
}

struct ThreadWaker(thread::Thread);

impl Wake for ThreadWaker {
    fn wake(self: Arc<Self>) {
        self.0.unpark();
    }

    fn wake_by_ref(self: &Arc<Self>) {
        self.0.unpark();
    }
}

fn block_on_timeout<F: std::future::Future>(
    fut: F,
    timeout: Duration,
) -> Result<F::Output, FlashError> {
    let mut fut = std::pin::pin!(fut);
    let waker = Waker::from(Arc::new(ThreadWaker(thread::current())));
    let mut cx = Context::from_waker(&waker);
    let deadline = Instant::now() + timeout;

    loop {
        if let Poll::Ready(val) = fut.as_mut().poll(&mut cx) {
            return Ok(val);
        }
        let now = Instant::now();
        if now >= deadline {
            return Err(FlashError::Usb(format!(
                "USB timeout ({} ms)",
                timeout.as_millis()
            )));
        }
        thread::park_timeout(deadline - now);
    }
}

/// Returns `true` if a camera in engineering service mode (`04DA:2370`) is currently visible.
pub fn detect_service_camera() -> bool {
    let Ok(devices) = nusb::list_devices() else {
        return false;
    };
    devices
        .into_iter()
        .any(|d| d.vendor_id() == SERVICE_VID && d.product_id() == SERVICE_PID)
}

/// Read-only inspection snapshot of the G100D V1.5 RAM bootstrap state.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct RamStatus {
    pub hook_bytes: [u8; 4],
    pub hook_stock: bool,
    pub installed: bool,
    pub total_halfwords: usize,
    pub done_halfwords: usize,
    pub todo: Vec<(u32, u16)>,
}

impl RamStatus {
    pub fn remaining(&self) -> usize {
        self.todo.len()
    }

    fn interrupted(&self, sent: usize, error: FlashError) -> RamStepResult {
        RamStepResult::NeedReboot {
            done: self.done_halfwords,
            total: self.total_halfwords,
            remaining: self.remaining(),
            written_this_session: sent,
            interrupted: Some(error.to_string()),
        }
    }
}

/// Transient UI feedback. Sent data is not proof of installation.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum ActivationProgress {
    Writing { done: usize, total: usize },
    Verifying,
}

/// Outcome of a single safe RAM activation session.
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum RamStepResult {
    /// All Stage-1 cave halfwords and the 2-halfword mount hook are verified in RAM.
    Installed { total: usize },
    /// Only read-back contributes to done. Sent writes may still be unverified.
    NeedReboot {
        done: usize,
        total: usize,
        remaining: usize,
        written_this_session: usize,
        interrupted: Option<String>,
    },
}

/// One open handle to the Lumix engineering service interface (`04DA:2370`).
pub struct UsbService {
    _device: Device,
    interface: Interface,
    ep_out: u8,
    ep_in: u8,
    ep_in_mps: usize,
    timeout: Duration,
    in_buf: std::cell::RefCell<VecDeque<u8>>,
    commands: std::cell::Cell<usize>,
    opened: Instant,
}

impl UsbService {
    /// Opens `04DA:2370`, claims the interface exposing bulk OUT/IN endpoints.
    pub fn open() -> Result<Self, FlashError> {
        Self::open_with_timeout(DEFAULT_TIMEOUT)
    }

    pub fn open_with_timeout(timeout: Duration) -> Result<Self, FlashError> {
        let mut devices = nusb::list_devices()
            .map_err(|e| FlashError::Usb(format!("枚举 USB 设备失败: {e}")))?
            .filter(|d| d.vendor_id() == SERVICE_VID && d.product_id() == SERVICE_PID);
        let info = devices.next()
            .ok_or_else(|| {
                FlashError::Usb(
                    "未找到 04DA:2370。请确认相机已进入工程服务模式、USB 线已连接且 04DA:2370 已绑定 WinUSB。"
                        .to_string(),
                )
            })?;

        if devices.next().is_some() {
            return Err(FlashError::SafetyAbort(
                "检测到多台工程设备，请只连接一台相机。".into(),
            ));
        }
        Self::open_info(info, timeout)
    }

    pub(crate) fn open_info(info: nusb::DeviceInfo, timeout: Duration) -> Result<Self, FlashError> {
        let device = info.open().map_err(|e| {
            FlashError::Usb(format!(
                "打开 04DA:2370 失败: {e}（Windows 请使用 Zadig 为 04DA:2370 绑定 WinUSB 驱动）"
            ))
        })?;

        #[cfg(not(target_os = "windows"))]
        {
            let _ = device.set_configuration(1);
        }

        let cfg = device
            .active_configuration()
            .map_err(|e| FlashError::Usb(format!("读取 USB 配置描述符失败: {e}")))?;

        let mut selected: Option<(u8, u8, u8, usize)> = None;
        'outer: for alt in cfg.interface_alt_settings() {
            let mut ep_out = None;
            let mut ep_in = None;
            for ep in alt.endpoints() {
                if ep.transfer_type() != EndpointType::Bulk {
                    continue;
                }
                match ep.direction() {
                    Direction::Out if ep_out.is_none() => ep_out = Some(ep.address()),
                    Direction::In if ep_in.is_none() => {
                        ep_in = Some((ep.address(), ep.max_packet_size().max(1)));
                    }
                    _ => {}
                }
            }
            if let (Some(out_addr), Some((in_addr, in_mps))) = (ep_out, ep_in) {
                selected = Some((alt.interface_number(), out_addr, in_addr, in_mps));
                break 'outer;
            }
        }

        let (iface_num, ep_out, ep_in, ep_in_mps) = selected.ok_or_else(|| {
            FlashError::Usb("04DA:2370 存在，但未找到工程接口的批量端点。".to_string())
        })?;

        let interface = device
            .claim_interface(iface_num)
            .map_err(|e| FlashError::Usb(format!("占用 USB 接口 #{iface_num} 失败: {e}")))?;

        Ok(Self {
            _device: device,
            interface,
            ep_out,
            ep_in,
            ep_in_mps,
            timeout,
            in_buf: std::cell::RefCell::new(VecDeque::new()),
            commands: std::cell::Cell::new(0),
            opened: Instant::now(),
        })
    }

    fn setup(&self, index: u16) -> Result<(), FlashError> {
        self.interface
            .control_out_blocking(
                Control {
                    control_type: ControlType::Vendor,
                    recipient: Recipient::Device,
                    request: 0x00,
                    value: 0x0000,
                    index,
                },
                &[],
                self.timeout,
            )
            .map(|_| ())
            .map_err(|e| FlashError::Usb(format!("USB 控制传输 (index={index}) 失败: {e}")))
    }

    fn build_frame(cls: u8, op: u8, operands: &[u8]) -> Result<Vec<u8>, FlashError> {
        let length = class_len(cls);
        if 4 + operands.len() > length.saturating_sub(2) {
            return Err(FlashError::SafetyAbort(format!(
                "USB 命令帧过长: cls={cls:#04x}, op={op:#04x}, operands={}",
                operands.len()
            )));
        }
        let mut frame = vec![0u8; length];
        frame[0] = cls;
        frame[1] = 0x00;
        frame[2] = 0xFF;
        frame[3] = op;
        frame[4..4 + operands.len()].copy_from_slice(operands);
        let checksum: u8 = frame[1..length - 2]
            .iter()
            .fold(0u8, |acc, &b| acc.wrapping_add(b));
        frame[length - 2] = checksum;
        Ok(frame)
    }

    fn read_n(
        &self,
        n: usize,
        per_read_timeout: Duration,
        max_empties: usize,
    ) -> Result<Vec<u8>, FlashError> {
        let mut out = Vec::with_capacity(n);
        let mut empties = 0usize;
        let mut last_error = None;
        let deadline =
            Instant::now() + Duration::from_secs(6) + Duration::from_millis((n as u64) / 20);

        while out.len() < n && Instant::now() < deadline {
            {
                let mut pending = self.in_buf.borrow_mut();
                while out.len() < n {
                    let Some(byte) = pending.pop_front() else {
                        break;
                    };
                    out.push(byte);
                }
            }
            if out.len() >= n {
                break;
            }

            let want = n - out.len();
            let req_len = want.div_ceil(self.ep_in_mps) * self.ep_in_mps;
            let completion = block_on_timeout(
                self.interface
                    .bulk_in(self.ep_in, RequestBuffer::new(req_len)),
                per_read_timeout,
            );
            match completion {
                Ok(c) if c.status.is_ok() && !c.data.is_empty() => {
                    let mut pending = self.in_buf.borrow_mut();
                    for b in c.data {
                        if out.len() < n {
                            out.push(b);
                        } else {
                            pending.push_back(b);
                        }
                    }
                    empties = 0;
                }
                Ok(c) if c.status.is_err() => {
                    return Err(FlashError::Usb(format!(
                        "Bulk IN {}/{} B: {}",
                        out.len(),
                        n,
                        c.status.unwrap_err()
                    )));
                }
                other => {
                    last_error = other.err();
                    empties += 1;
                    if empties >= max_empties {
                        break;
                    }
                }
            }
        }
        // The single-byte header is polled by exchange until its own deadline.
        if n != 1 && out.len() != n {
            let cause = last_error
                .map(|e| e.to_string())
                .unwrap_or_else(|| "short response".into());
            return Err(FlashError::Usb(format!(
                "Bulk IN {}/{} B: {cause}",
                out.len(),
                n
            )));
        }
        Ok(out)
    }

    fn cmd(&self, cls: u8, op: u8, operands: &[u8]) -> Result<(u8, Vec<u8>), FlashError> {
        let index = self.commands.get() + 1;
        self.commands.set(index);
        let start = Instant::now();
        self.exchange(cls, op, operands).map_err(|e| match e {
            FlashError::Usb(detail) => FlashError::Usb(format!(
                "#{index} +{} ms, op={op:#04x} ({} ms): {detail}",
                self.opened.elapsed().as_millis(),
                start.elapsed().as_millis()
            )),
            other => other,
        })
    }

    fn exchange(&self, cls: u8, op: u8, operands: &[u8]) -> Result<(u8, Vec<u8>), FlashError> {
        self.in_buf.borrow_mut().clear();
        self.setup(0)?;
        let frame = Self::build_frame(cls, op, operands)?;
        let out_res = block_on_timeout(
            self.interface.bulk_out(self.ep_out, frame),
            Duration::from_secs(5),
        )?;
        out_res
            .into_result()
            .map_err(|e| FlashError::Usb(format!("USB 批量发送 (op={op:#04x}) 失败: {e}")))?;

        let mut first = Vec::new();
        let deadline = Instant::now() + Duration::from_secs(6);
        while first.is_empty() && Instant::now() < deadline {
            self.setup(1)?;
            first = self.read_n(1, Duration::from_millis(800), 1)?;
        }
        if first.is_empty() {
            return Err(FlashError::Usb(format!(
                "Bulk IN timeout: 操作 {op:#04x} 等待响应头超时"
            )));
        }

        let rcls = first[0];
        self.setup(1)?;
        let payload = self.read_n(class_len(rcls), self.timeout, 4)?;
        Ok((rcls, payload))
    }

    /// Reads exactly 1 KiB from `addr` using opcode `0x5C`.
    pub fn read_block(&self, addr: u32) -> Result<[u8; 1024], FlashError> {
        let mut ops = [0u8; 8];
        ops[0..4].copy_from_slice(&addr.to_le_bytes());
        ops[4..8].copy_from_slice(&(addr + 1024).to_le_bytes());
        let (_rcls, reply) = self.cmd(0x01, 0x5C, &ops)?;
        if reply.len() < 1028 {
            return Err(FlashError::Usb(format!(
                "0x5C 应答过短: {} 字节，预期至少 1028。",
                reply.len()
            )));
        }
        let mut block = [0u8; 1024];
        block.copy_from_slice(&reply[4..1028]);
        Ok(block)
    }

    /// Reads one little-endian halfword from `addr` using opcode `0x9B`.
    pub fn read16(&self, addr: u32) -> Result<u16, FlashError> {
        let (_rcls, reply) = self.cmd(0x08, 0x9B, &addr.to_le_bytes())?;
        if reply.len() < 6 {
            return Err(FlashError::Usb(format!(
                "0x9B 应答过短: {} 字节。",
                reply.len()
            )));
        }
        Ok(u16::from_le_bytes([reply[4], reply[5]]))
    }

    /// G100D V1.5 addressed read through opcode `0x48` (16-bit or 32-bit).
    ///
    /// Request fields: `[write=0, width32, addr, value=0]`. A successful reply
    /// uses opcode `0x49` and returns `[width, value]` at payload[4..].
    pub fn read_addressed(&self, width32: bool, addr: u32) -> Result<u32, FlashError> {
        let mut ops = [0u8; 10];
        ops[0] = 0;
        ops[1] = u8::from(width32);
        ops[2..6].copy_from_slice(&addr.to_le_bytes());
        let (rcls, reply) = self.cmd(0x08, 0x48, &ops)?;
        if rcls != 0x08 || reply.len() < 16 || reply[3] != 0x49 {
            return Err(FlashError::SafetyAbort(format!(
                "0x48 未返回预期的 0x49 应答: rcls={rcls:#04x}, reply={reply:02x?}"
            )));
        }
        if reply[4] != ops[1] {
            return Err(FlashError::SafetyAbort(format!(
                "0x48 应答宽度不符: {}，预期 {}",
                reply[4], ops[1]
            )));
        }
        Ok(u32::from_le_bytes([reply[5], reply[6], reply[7], reply[8]]))
    }

    /// G100D V1.5 addressed store through opcode `0x4A` (16-bit or 32-bit).
    ///
    /// Request fields: `[write=1, width32, addr, value]`. Expects the standard
    /// `0x01` ACK with status byte `0x00`; a refusal is an error.
    pub fn write_addressed(&self, width32: bool, addr: u32, value: u32) -> Result<(), FlashError> {
        let mut ops = [0u8; 10];
        ops[0] = 1;
        ops[1] = u8::from(width32);
        ops[2..6].copy_from_slice(&addr.to_le_bytes());
        ops[6..10].copy_from_slice(&value.to_le_bytes());
        let (rcls, reply) = self.cmd(0x08, 0x4A, &ops)?;
        if rcls != 0x08 || reply.len() < 16 || reply[3] != 0x01 {
            return Err(FlashError::SafetyAbort(format!(
                "0x4A 未返回预期 ACK: rcls={rcls:#04x}, reply={reply:02x?}"
            )));
        }
        if reply[4] != 0x00 {
            return Err(FlashError::SafetyAbort(format!(
                "0x4A 被拒绝: status={:#04x}",
                reply[4]
            )));
        }
        Ok(())
    }

    /// Writes one little-endian halfword to `addr` using opcode `0x9C`.
    /// Callers must validate `addr` against `RamPlan::ensure_whitelisted`.
    fn write16_checked(&self, plan: &RamPlan, addr: u32, value: u16) -> Result<(), FlashError> {
        plan.ensure_whitelisted(addr)?;
        let mut ops = [0u8; 6];
        ops[0..4].copy_from_slice(&addr.to_le_bytes());
        ops[4..6].copy_from_slice(&value.to_le_bytes());
        let _ = self.cmd(0x08, 0x9C, &ops)?;
        Ok(())
    }

    /// Writes one aligned 32-bit word covering two whitelisted halfwords via `0x4A`.
    fn write32_checked(&self, plan: &RamPlan, addr: u32, value: u32) -> Result<(), FlashError> {
        if addr % 4 != 0 {
            return Err(FlashError::SafetyAbort(format!(
                "32 位写入地址未按 4 字节对齐: {addr:#010x}"
            )));
        }
        plan.ensure_whitelisted(addr)?;
        plan.ensure_whitelisted(addr + 2)?;
        self.write_addressed(true, addr, value)
    }

    fn verify_v1_5_anchors(&self) -> Result<(), FlashError> {
        for (addr, expected) in VERSION_WORDS {
            let got = self.read16(addr)?;
            if got != expected {
                return Err(FlashError::SafetyAbort(format!(
                    "固件版本锚点 {addr:#010x} 为 {got:#06x}，预期 {expected:#06x}；仅支持原厂 DC-G100D V1.5，未写入任何字节。"
                )));
            }
        }
        Ok(())
    }

    fn analyze_memory(
        plan: &RamPlan,
        cblk: &[u8; 1024],
        hook: &[u8],
    ) -> Result<RamStatus, FlashError> {
        if hook.len() != 4 {
            return Err(FlashError::SafetyAbort("挂载钩子长度异常。".to_string()));
        }
        let mut hook_bytes = [0u8; 4];
        hook_bytes.copy_from_slice(hook);

        let hook_stock = if hook_bytes == EXPECT_HOOK_ORIG {
            true
        } else if hook_bytes == plan.hook_patch_bytes {
            false
        } else {
            return Err(FlashError::SafetyAbort(format!(
                "挂载点 {HOOK_RAM:#010x} 既不是原厂 V1.5 指令也不是 Prismanta 补丁 ({hook_bytes:02x?})；未写入任何字节，请断电后重试。"
            )));
        };

        let mut todo = Vec::new();
        for &(addr, want) in &plan.cave_halfwords {
            let raw = bytes_at(cblk, CAVE_BLK, addr, 2)?;
            let actual = u16::from_le_bytes([raw[0], raw[1]]);
            if hook_stock {
                if actual != 0xFFFF && actual != want {
                    return Err(FlashError::SafetyAbort(format!(
                        "代码洞 {addr:#010x} 出现非空未知数据 {actual:#06x}（预期 0xFFFF 或 {want:#06x}）；未写入任何字节。"
                    )));
                }
                if actual != want {
                    todo.push((addr, want));
                }
            } else if actual != want {
                return Err(FlashError::SafetyAbort(format!(
                    "检测到已安装钩子，但代码洞 {addr:#010x} 内容不匹配 ({actual:#06x} != {want:#06x})；未写入任何字节。"
                )));
            }
        }

        let total_halfwords = plan.cave_halfwords.len();
        let done_halfwords = total_halfwords - todo.len();
        let installed = !hook_stock && todo.is_empty();

        Ok(RamStatus {
            hook_bytes,
            hook_stock,
            installed,
            total_halfwords,
            done_halfwords,
            todo,
        })
    }

    fn inspect_with_plan(&self, plan: &RamPlan) -> Result<(RamStatus, [u8; 1024]), FlashError> {
        let cblk = self.read_block(CAVE_BLK)?;
        let hblk = self.read_block(HOOK_BLK)?;
        self.verify_v1_5_anchors()?;
        let hook = bytes_at(&hblk, HOOK_BLK, HOOK_RAM, 4)?;
        let status = Self::analyze_memory(plan, &cblk, hook)?;
        Ok((status, cblk))
    }

    /// Read-only preflight inspection. Consumes 4 service commands.
    pub fn inspect_ram_state(&self) -> Result<RamStatus, FlashError> {
        let plan = RamPlan::g100d_v1_5()?;
        let (status, _cblk) = self.inspect_with_plan(&plan)?;
        Ok(status)
    }

    /// Number of service commands sent through this open handle.
    pub fn command_count(&self) -> usize {
        self.commands.get()
    }

    /// Performs one budget-aware safe RAM activation session.
    ///
    /// Uses verified 32-bit stores for aligned Stage-1 halfword pairs, so a
    /// fresh 44-halfword install (30 commands) or a resumed 20/44 install
    /// (20 commands) completes in a single service session without an
    /// intermediate reboot.
    pub fn activate_ram_session(&self) -> Result<RamStepResult, FlashError> {
        self.activate_ram_session_with_budget(SESSION_COMMAND_BUDGET, DEFAULT_WRITE_DELAY)
    }

    pub fn activate_ram_session_with_budget(
        &self,
        budget: usize,
        write_delay: Duration,
    ) -> Result<RamStepResult, FlashError> {
        self.activate_with_progress(budget, write_delay, &mut |_| {})
    }

    pub fn activate_ram_session_with_progress(
        &self,
        mut report: impl FnMut(ActivationProgress),
    ) -> Result<RamStepResult, FlashError> {
        self.activate_with_progress(SESSION_COMMAND_BUDGET, DEFAULT_WRITE_DELAY, &mut report)
    }

    fn activate_with_progress(
        &self,
        budget: usize,
        write_delay: Duration,
        report: &mut dyn FnMut(ActivationProgress),
    ) -> Result<RamStepResult, FlashError> {
        let plan = RamPlan::g100d_v1_5()?;
        let (status, _cblk) = self.inspect_with_plan(&plan)?;
        let total = status.total_halfwords;

        if status.installed {
            return Ok(RamStepResult::Installed { total });
        }
        if !status.hook_stock {
            return Err(FlashError::SafetyAbort(
                "检测到无法识别的挂载钩子状态，未执行写入。".to_string(),
            ));
        }

        if status.todo.is_empty() {
            let needed = PREFLIGHT_COMMANDS + HOOK_WRITE_COMMANDS + HOOK_READBACK_COMMANDS;
            if needed > budget {
                return Err(FlashError::SafetyAbort(
                    "服务会话命令预算不足，未写入挂载钩子。".to_string(),
                ));
            }
            report(ActivationProgress::Verifying);
            return self.write_hook_and_verify(&plan, total, write_delay);
        }

        let batch_len = plan_stage1_writes(&status.todo, status.hook_stock, budget);
        if batch_len == 0 {
            return Err(FlashError::SafetyAbort(
                "服务会话命令预算不足，未写入任何字节。".to_string(),
            ));
        }
        self.write_stage1_batch(&plan, &status, batch_len, write_delay, report)
    }

    fn write_stage1_batch(
        &self,
        plan: &RamPlan,
        status: &RamStatus,
        batch_len: usize,
        write_delay: Duration,
        report: &mut dyn FnMut(ActivationProgress),
    ) -> Result<RamStepResult, FlashError> {
        let total = status.total_halfwords;
        let mut written = 0usize;
        for op in planned_writes(&status.todo[..batch_len]) {
            // Aligned halfword pairs use one 32-bit store; an odd prefix or
            // trailing halfword stays a single 16-bit store.
            let result = match op {
                PlannedWrite::Halfword(addr, want) => {
                    self.write16_checked(plan, addr, want).map(|()| 1usize)
                }
                PlannedWrite::Word(addr, value) => {
                    self.write32_checked(plan, addr, value).map(|()| 2usize)
                }
            };
            match result {
                Ok(count) => {
                    written += count;
                    report(ActivationProgress::Writing {
                        done: status.done_halfwords + written,
                        total,
                    });
                }
                Err(err) => {
                    if written == 0 {
                        return Err(err);
                    }
                    return Ok(status.interrupted(written, err));
                }
            }
            if !write_delay.is_zero() {
                thread::sleep(write_delay);
            }
        }

        report(ActivationProgress::Verifying);
        let post_cblk = match self.read_block(CAVE_BLK) {
            Ok(blk) => blk,
            Err(err) => return Ok(status.interrupted(written, err)),
        };
        let post = Self::analyze_memory(plan, &post_cblk, &status.hook_bytes)?;
        if post.remaining() > 0 {
            return Ok(RamStepResult::NeedReboot {
                done: post.done_halfwords,
                total,
                remaining: post.remaining(),
                written_this_session: written,
                interrupted: None,
            });
        }

        // All Stage-1 cave halfwords are written AND read-back verified.
        // Only now install the 2-halfword mount hook at 0x04C4_CB16.
        self.write_hook_and_verify(plan, total, write_delay)
    }

    fn write_hook_and_verify(
        &self,
        plan: &RamPlan,
        total: usize,
        write_delay: Duration,
    ) -> Result<RamStepResult, FlashError> {
        for &(addr, val) in &plan.hook_halfwords {
            self.write16_checked(plan, addr, val)?;
            if !write_delay.is_zero() {
                thread::sleep(write_delay);
            }
        }

        let post_hblk = self.read_block(HOOK_BLK)?;
        let readback = bytes_at(&post_hblk, HOOK_BLK, HOOK_RAM, 4)?;
        if readback != plan.hook_patch_bytes {
            return Err(FlashError::SafetyAbort(format!(
                "挂载钩子回读不符: {readback:02x?}，预期 {:02x?}。",
                plan.hook_patch_bytes
            )));
        }

        Ok(RamStepResult::Installed { total })
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn word_writes_finish_fresh_install_in_one_session() {
        let todo = RamPlan::g100d_v1_5().unwrap().cave_halfwords;
        assert_eq!(todo.len(), 44);
        let writes = plan_stage1_writes(&todo, true, SESSION_COMMAND_BUDGET);
        assert_eq!(writes, 44);
        let commands = PREFLIGHT_COMMANDS
            + stage1_write_commands(&todo, writes)
            + BATCH_READBACK_COMMANDS
            + HOOK_WRITE_COMMANDS
            + HOOK_READBACK_COMMANDS;
        assert_eq!(commands, 30);
        assert!(commands <= SESSION_COMMAND_BUDGET);
    }

    #[test]
    fn word_writes_finish_current_remainder_in_one_session() {
        let todo = RamPlan::g100d_v1_5().unwrap().cave_halfwords;
        let remaining = &todo[20..];
        assert_eq!(remaining.len(), 24);
        let writes = plan_stage1_writes(remaining, true, SESSION_COMMAND_BUDGET);
        assert_eq!(writes, 24);
        let commands = PREFLIGHT_COMMANDS
            + stage1_write_commands(remaining, writes)
            + BATCH_READBACK_COMMANDS
            + HOOK_WRITE_COMMANDS
            + HOOK_READBACK_COMMANDS;
        assert_eq!(commands, 20);
        assert!(commands <= SESSION_COMMAND_BUDGET);
    }

    #[test]
    fn planner_leaves_stage1_incomplete_when_hook_does_not_fit() {
        let todo = RamPlan::g100d_v1_5().unwrap().cave_halfwords;
        // Full install needs 4+22+1+2+1 = 30 commands; a 29 budget cannot
        // finish Stage-1 and the hook in one session.
        assert_eq!(plan_stage1_writes(&todo, true, 29), 43);
        assert_eq!(plan_stage1_writes(&todo, false, SESSION_COMMAND_BUDGET), 0);
        assert_eq!(plan_stage1_writes(&[], true, SESSION_COMMAND_BUDGET), 0);
    }

    #[test]
    fn word_planner_handles_odd_prefix_without_misalignment() {
        let todo = RamPlan::g100d_v1_5().unwrap().cave_halfwords;
        let remaining = &todo[21..];
        // First remaining halfword is 2 mod 4, so it stays a halfword store.
        let plan = planned_writes(&remaining[..4]);
        assert_eq!(
            plan,
            vec![
                PlannedWrite::Halfword(remaining[0].0, remaining[0].1),
                PlannedWrite::Word(
                    remaining[1].0,
                    u32::from(remaining[1].1) | (u32::from(remaining[2].1) << 16)
                ),
                PlannedWrite::Halfword(remaining[3].0, remaining[3].1),
            ]
        );
        assert!(plan_stage1_writes(remaining, true, SESSION_COMMAND_BUDGET) > 0);
    }

    #[test]
    fn lost_readback_does_not_inflate_progress() {
        let before = RamStatus {
            hook_bytes: EXPECT_HOOK_ORIG,
            hook_stock: true,
            installed: false,
            total_halfwords: 6,
            done_halfwords: 2,
            todo: vec![(0, 0); 4],
        };
        for sent in [1, 4] {
            assert_eq!(
                before.interrupted(sent, FlashError::Usb("STALL".into())),
                RamStepResult::NeedReboot {
                    done: 2,
                    total: 6,
                    remaining: 4,
                    written_this_session: sent,
                    interrupted: Some("STALL".into()),
                }
            );
        }
    }
}
