use gpui_kit::*;

/// Calm, hardware-companion neutral palette (Darkroom charcoal & Paper light).
#[derive(Debug, Clone, Copy)]
pub struct StudioPalette {
    pub bg: Rgba,
    pub surface: Rgba,
    pub surface_2: Rgba,
    pub stage: Rgba,
    pub border: Rgba,
    pub border_hi: Rgba,
    pub fg: Rgba,
    pub muted: Rgba,
    pub dim: Rgba,
    pub accent: Rgba,
    pub accent_soft: Rgba,
    pub green: Rgba,
    pub green_soft: Rgba,
    pub hover: Rgba,
}

impl StudioPalette {
    pub fn for_mode(is_dark: bool) -> Self {
        if is_dark {
            Self {
                bg: rgb(0x131315),
                surface: rgb(0x1A1A1D),
                surface_2: rgb(0x222226),
                stage: rgb(0x0D0D0F),
                border: rgba(0xFFFFFF14),
                border_hi: rgba(0xFFFFFF26),
                fg: rgb(0xF0F0F2),
                muted: rgb(0x8E8E98),
                dim: rgb(0x60606A),
                accent: rgb(0xE5A94C),
                accent_soft: rgba(0xE5A94C22),
                green: rgb(0x4ADE80),
                green_soft: rgba(0x4ADE8020),
                hover: rgba(0xFFFFFF0C),
            }
        } else {
            Self {
                bg: rgb(0xF5F5F4),
                surface: rgb(0xFFFFFF),
                surface_2: rgb(0xEFEFEC),
                stage: rgb(0xE7E7E3),
                border: rgba(0x00000014),
                border_hi: rgba(0x00000028),
                fg: rgb(0x18181B),
                muted: rgb(0x6C6C75),
                dim: rgb(0x9C9CA6),
                accent: rgb(0xB97517),
                accent_soft: rgba(0xB975171A),
                green: rgb(0x16A34A),
                green_soft: rgba(0x16A34A1A),
                hover: rgba(0x0000000A),
            }
        }
    }
}
