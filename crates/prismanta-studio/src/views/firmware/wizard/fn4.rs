use crate::{
    i18n::{UiLang, t},
    palette::StudioPalette,
};
use gpui_kit::component::{h_flex, v_flex};
use gpui_kit::*;

// Keep the callout and mini menu aligned with the SVG's 202 × 146 view box.
fn camera() -> Div {
    let unit = |n: f32| px(n * 1.8);
    let yellow = rgb(0xffdf00);
    let black = rgb(0x08090b);
    let row = |button: &'static str, assignment: &'static str, selected: bool| {
        h_flex()
            .w_full()
            .h(px(24.))
            .px_2()
            .items_center()
            .justify_between()
            .bg(if selected { yellow } else { black })
            .text_color(if selected { black } else { rgb(0xc5c8cf) })
            .text_size(px(13.))
            .font_weight(FontWeight::SEMIBOLD)
            .child(button)
            .child(assignment)
    };
    div()
        .relative()
        .flex_none()
        .w(unit(202.))
        .h(unit(146.))
        .rounded(px(6.))
        .overflow_hidden()
        .bg(black)
        .child(img("g100d-fn4.png").size_full())
        .child(
            h_flex()
                .absolute()
                .left(unit(36.5) - px(23.))
                .top(px(10.))
                .w(px(46.))
                .h(px(25.))
                .justify_center()
                .items_center()
                .rounded(px(4.))
                .bg(yellow)
                .text_color(black)
                .font_weight(FontWeight::BOLD)
                .text_size(px(15.))
                .child("Fn4"),
        )
        .child(
            v_flex()
                .absolute()
                .left(unit(47.))
                .top(unit(86.5))
                .w(unit(89.))
                .h(unit(41.5))
                .justify_center()
                .bg(black)
                .child(row("Fn3", "LVF/MON", false))
                .child(row("Fn4", "AFL/AEL", true))
                .child(row("Fn2", "Q.MENU", false)),
        )
}

pub(super) fn page(lang: UiLang, p: StudioPalette) -> Div {
    let instructions = v_flex()
        .flex_1()
        .min_w_0()
        .gap_3()
        .text_sm()
        .child(div().text_lg().font_weight(FontWeight::SEMIBOLD).child(t(
            lang,
            "确认 Fn4 已设为 AF/AE LOCK",
            "Check the Fn4 assignment",
        )))
        .child(div().text_color(p.muted).child(t(
            lang,
            "如果 Fn4 旁已显示 AFL/AEL，直接点「下一步」。",
            "If Fn4 already shows AFL/AEL, click Next.",
        )))
        .child(div().child(t(
            lang,
            "在拍摄模式下，长按机顶左侧的 Fn4 约 2 秒。",
            "In shooting mode, hold Fn4 on the top left for about 2 seconds.",
        )))
        .child(div().child(t(
            lang,
            "若长按未打开设置，请进入「自定义」→「操作」→「Fn按钮设置」→「用拍摄模式设置」，选择 Fn4。",
            "If settings don’t open, go to Custom → Operation → Fn Button Set → Setting in REC mode → Fn4.",
        )))
        .child(div().child(t(
            lang,
            "选择「AF/AE LOCK」，按 MENU/SET 确认。",
            "Select AF/AE LOCK and press MENU/SET.",
        )));
    h_flex()
        .w_full()
        .items_center()
        .gap_7()
        .child(camera())
        .child(instructions)
}
