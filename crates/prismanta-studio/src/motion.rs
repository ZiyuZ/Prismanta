use std::time::Duration;

use gpui_kit::*;

/// Subtle fade + slight vertical settle for page transitions and expanding panels.
pub fn fade_rise<E: Styled + AnimationExt + 'static>(
    el: E,
    id: impl Into<ElementId>,
    duration_ms: u64,
    rise_px: f32,
) -> AnimationElement<E> {
    el.with_animation(
        id,
        Animation::new(Duration::from_millis(duration_ms)).with_easing(ease_out_quint()),
        move |el, delta| {
            let y = rise_px * (1.0 - delta);
            el.opacity(delta).mt(px(y))
        },
    )
}
