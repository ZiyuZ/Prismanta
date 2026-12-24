use crate::{
    i18n::{UiLang, t},
    palette::StudioPalette,
    state::TriggerKey,
};
use gpui_kit::component::{Icon, IconName, h_flex, v_flex};
use gpui_kit::prelude::FluentBuilder;
use gpui_kit::*;

// Keep the callout and mini menu aligned with the SVG's 202 × 146 view box.
pub(super) enum Diagram {
    Assignment,
    Service,
    Loaded {
        notice: &'static str,
        key: TriggerKey,
    },
}

pub(super) fn camera(diagram: Diagram) -> Div {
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
    // Rear dial right (WB) and lower-right button (DISP), in camera SVG units.
    let pointer = |label: &'static str, x: f32, y: f32| {
        h_flex()
            .absolute()
            .left(unit(94.))
            .top(unit(y) - px(11.))
            .h(px(22.))
            .w(unit(x - 94.) + px(10.))
            .items_center()
            .child(
                h_flex()
                    .w(px(48.))
                    .h_full()
                    .items_center()
                    .justify_center()
                    .bg(yellow)
                    .rounded(px(4.))
                    .text_color(black)
                    .font_weight(FontWeight::BOLD)
                    .text_size(px(13.))
                    .child(label),
            )
            .child(div().flex_1().h(px(2.)).bg(yellow))
            .child(
                h_flex()
                    .size(px(20.))
                    .rounded_full()
                    .border_2()
                    .border_color(yellow)
                    .items_center()
                    .justify_center()
                    .child(div().size(px(8.)).rounded_full().bg(yellow)),
            )
    };
    let key = match diagram {
        Diagram::Loaded { key, .. } => key,
        Diagram::Assignment | Diagram::Service => TriggerKey::Fn4,
    };
    // Button centres in the same view box as the WB and DISP callouts.
    let (x, y) = match key {
        TriggerKey::Fn1 => (162.6, 57.2),
        TriggerKey::Fn2 => (157.6, 126.4),
        TriggerKey::Fn3 => (51.4, 55.),
        TriggerKey::Fn4 => (36.5, 49.6),
        TriggerKey::Menu => (165.5, 111.),
        TriggerKey::Disp => (173.4, 126.4),
    };
    let rear = y > 100.;
    let body = div()
        .relative()
        .flex_none()
        .w(unit(202.))
        .h(unit(146.))
        .rounded(px(6.))
        .overflow_hidden()
        .bg(black)
        .child(img("g100d-fn4.png").size_full())
        .when(!rear, |el| {
            el.child(
                v_flex()
                    .absolute()
                    .left(unit(x) - px(23.))
                    .top(px(10.))
                    .w(px(46.))
                    .items_center()
                    .child(
                        h_flex()
                            .w_full()
                            .h(px(25.))
                            .justify_center()
                            .items_center()
                            .rounded(px(4.))
                            .bg(yellow)
                            .text_color(black)
                            .font_weight(FontWeight::BOLD)
                            .text_size(px(15.))
                            .child(key.label()),
                    )
                    .child(div().w(px(2.)).h(unit(y - 10.) - px(35.)).bg(yellow)),
            )
        })
        .child(
            h_flex()
                .absolute()
                .left(unit(x - 10.))
                .top(unit(y - 10.))
                .size(unit(20.))
                .justify_center()
                .items_center()
                .rounded_full()
                .border_2()
                .border_color(yellow)
                .child(div().w(unit(8.)).h(unit(5.)).rounded_full().bg(yellow)),
        );
    match diagram {
        Diagram::Loaded { notice, .. } => body.child(
            h_flex()
                .absolute()
                .left(unit(47.))
                .top(unit(86.5))
                .w(unit(89.))
                .h(unit(41.5))
                .bg(black)
                .justify_center()
                .items_center()
                .child(
                    h_flex()
                        .items_center()
                        .gap_1()
                        .px_2()
                        .py_1()
                        .border_1()
                        .border_color(rgb(0x949699))
                        .bg(rgb(0x101113))
                        .text_color(rgb(0xffffff))
                        .text_size(px(12.))
                        .child(Icon::new(IconName::Check).size(px(14.)).text_color(yellow))
                        .child(notice),
                ),
        ),
        Diagram::Service => body
            .child(pointer("WB", 172.6, 111.))
            .child(pointer("DISP", 173.4, 126.4)),
        Diagram::Assignment => body.child(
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
        ),
    }
}

pub(super) fn page(lang: UiLang, p: StudioPalette, ejected: bool) -> Div {
    let instructions = v_flex()
        .flex_1()
        .min_w_0()
        .gap_3()
        .text_sm()
        .when(ejected, |el| {
            el.child(div().text_color(p.green).child(t(
                lang,
                "相机磁盘已安全弹出，请拔下 USB 线。",
                "Camera drive safely ejected. Unplug the USB cable.",
            )))
        })
        .child(div().text_lg().font_weight(FontWeight::SEMIBOLD).child(t(
            lang,
            "确认 Fn4 已设为 AF/AE LOCK",
            "Check the Fn4 assignment",
        )))
        .child(div().child(t(
            lang,
            "在拍摄界面按下 Fn4。若屏幕左下角显示 AEL，表示设置正确，请选择「下一步」。",
            "Press Fn4 in shooting mode. If AEL appears at the bottom left of the screen, Fn4 is already set. Click Next.",
        )))
        .child(div().child(t(
            lang,
            "若未显示 AEL，请长按机顶左侧的 Fn4 约 2 秒。",
            "If AEL does not appear, hold Fn4 on the top left for about 2 seconds.",
        )))
        .child(div().child(t(
            lang,
            "若长按后未显示设置菜单，请进入「自定义」→「操作」→「Fn按钮设置」→「用拍摄模式设置」，选择 Fn4。",
            "If the settings menu does not appear, go to Custom → Operation → Fn Button Set → Setting in REC mode → Fn4.",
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
        .child(camera(Diagram::Assignment))
        .child(instructions)
}
