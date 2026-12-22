//! Safe Rust wrapper around the camera simulator C ABI DLL (960x640 RGBA framebuffer).

pub const SIM_WIDTH: usize = 960;
pub const SIM_HEIGHT: usize = 640;
pub const SIM_RGBA_BYTES: usize = SIM_WIDTH * SIM_HEIGHT * 4;

#[repr(i32)]
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum SimKey {
    Up = 1,
    Down = 2,
    Left = 3,
    Right = 4,
    Set = 5,
    Disp = 6,
    Back = 7,
    Play = 8,
}

#[repr(i32)]
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum TouchPhase {
    Down = 1,
    Up = 2,
    Move = 3,
}
