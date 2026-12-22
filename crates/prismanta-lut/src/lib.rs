//! LUT parsing (.cube), 9x9x9 camera table conversion, and NOVALUTS.BIN packing.

pub const CAMERA_LUT_GRID_SIZE: usize = 9;
pub const CAMERA_LUT_ENTRY_COUNT: usize =
    CAMERA_LUT_GRID_SIZE * CAMERA_LUT_GRID_SIZE * CAMERA_LUT_GRID_SIZE;
