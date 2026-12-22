//! Safe camera USB transport, firmware hash verification, and RAM/Flash install workflows.

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum CameraModel {
    LumixG100D,
    LumixGx85,
}
