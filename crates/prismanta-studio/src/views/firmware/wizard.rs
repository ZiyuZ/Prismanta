use super::panel;
use crate::{
    PrismantaStudio,
    i18n::{UiLang, t},
    palette::StudioPalette,
};
use gpui_kit::component::{
    Disableable,
    button::{Button, ButtonVariants},
    h_flex, v_flex,
};
use gpui_kit::prelude::FluentBuilder;
use gpui_kit::*;
use prismanta_flash::usb_watch::{Progress, ProgressState};

mod fn4;
pub(crate) mod storage;

fn stepper<const N: usize>(current: usize, p: StudioPalette, labels: [&'static str; N]) -> Div {
    let mut bar = h_flex().w_full().items_center();
    for (index, caption) in labels.into_iter().enumerate() {
        let active = current == index;
        let earlier = index < current;
        let line = |visible: bool, passed: bool| {
            div().flex_1().h(px(2.)).when(visible, |el| {
                el.bg(if passed { p.accent } else { p.border_hi })
            })
        };
        let circle = div()
            .size(px(32.))
            .rounded_full()
            .flex()
            .items_center()
            .justify_center()
            .border_1()
            .border_color(if active {
                p.fg
            } else if earlier {
                p.accent
            } else {
                p.border_hi
            })
            .bg(if active {
                p.fg
            } else if earlier {
                p.accent_soft
            } else {
                p.surface
            })
            .text_color(if active {
                p.bg
            } else if earlier {
                p.accent
            } else {
                p.muted
            })
            .text_sm()
            .font_weight(FontWeight::SEMIBOLD)
            .child((index + 1).to_string());
        let item = v_flex()
            .id(("wizard-step", index))
            .flex_1()
            .min_w_0()
            .items_center()
            .gap_2()
            .text_color(if active { p.fg } else { p.muted })
            .child(
                h_flex()
                    .items_center()
                    .w_full()
                    .gap_2()
                    .child(line(index > 0, earlier || active))
                    .child(circle)
                    .child(line(index + 1 < N, earlier)),
            )
            .child(
                div()
                    .text_sm()
                    .font_weight(if active {
                        FontWeight::SEMIBOLD
                    } else {
                        FontWeight::MEDIUM
                    })
                    .child(caption),
            );
        bar = bar.child(item);
    }
    bar
}

fn monitor_message(
    event: &prismanta_flash::usb_watch::Observation,
    lang: UiLang,
) -> (String, bool) {
    use prismanta_flash::usb_watch::Observation::*;
    let error = matches!(event, Error(_) | Multiple);
    let message: String = match event {
        Absent => t(lang, "未检测到相机", "No camera detected").into(),
        Storage => t(lang, "存储模式", "Storage mode").into(),
        Multiple => t(lang, "请只连接一台相机", "Connect only one camera").into(),
        ServiceConnected => t(lang, "工程模式", "Service mode").into(),
        Checking => t(
            lang,
            "工程模式 · 正在读取状态",
            "Service mode · Reading status",
        )
        .into(),
        Verified { .. } => t(lang, "检测完成", "Check complete").into(),
        Error(reason) if prismanta_flash::usb_watch::is_usb_timeout(reason) => {
            t(lang, "读取超时", "Read timed out").into()
        }
        Error(_) => t(lang, "读取失败", "Read failed").into(),
    };
    (message, error)
}

#[cfg(test)]
mod tests {
    use super::{Progress, ProgressState, UiLang, monitor_message, progress_text};

    #[test]
    fn last_verified_progress_keeps_remaining_count_visible() {
        let progress = Progress {
            done: 20,
            total: 44,
            state: ProgressState::Checked,
        };
        assert_eq!(
            progress_text(Some(progress), UiLang::Zh),
            "上次确认 20/44 · 剩余 24"
        );
        assert_eq!(
            progress_text(Some(progress), UiLang::En),
            "Last verified 20/44 · 24 left"
        );
        let paused = Progress {
            state: ProgressState::Paused,
            ..progress
        };
        let interrupted = Progress {
            state: ProgressState::Interrupted,
            ..progress
        };
        assert_ne!(
            progress_text(Some(paused), UiLang::Zh),
            progress_text(Some(interrupted), UiLang::Zh)
        );
    }

    #[test]
    fn usb_status_tracks_language_and_distinguishes_failures() {
        use prismanta_flash::usb_watch::Observation;
        let status = Observation::Verified {
            done: 0,
            total: 44,
            installed: false,
        };
        assert_eq!(
            monitor_message(&status, UiLang::Zh),
            ("检测完成".into(), false)
        );
        assert_eq!(
            monitor_message(&status, UiLang::En),
            ("Check complete".into(), false)
        );
        assert_eq!(
            monitor_message(&Observation::Absent, UiLang::Zh),
            ("未检测到相机".into(), false)
        );
        assert!(monitor_message(&Observation::Multiple, UiLang::Zh).1);
        assert_eq!(
            monitor_message(&Observation::Error("STALL".into()), UiLang::En),
            ("Read failed".into(), true)
        );
        assert_eq!(
            monitor_message(
                &Observation::Error("USB timeout (3000 ms)".into()),
                UiLang::Zh
            ),
            ("读取超时".into(), true)
        );
    }
}

fn progress_text(history: Option<Progress>, lang: UiLang) -> String {
    let Some(Progress { done, total, state }) = history else {
        return t(
            lang,
            "已连接工程模式，准备激活 RAM",
            "Service mode connected. Ready to activate RAM.",
        )
        .into();
    };
    let status = match state {
        ProgressState::Installed => t(lang, "RAM 已激活", "RAM activated"),
        ProgressState::Interrupted => t(lang, "通信中断", "Interrupted"),
        ProgressState::Paused => t(lang, "安装暂停", "Paused"),
        ProgressState::Checked => t(lang, "上次确认", "Last verified"),
    };
    let remaining = total.saturating_sub(done);
    if remaining == 0 {
        return format!("{status} · {done}/{total}");
    }
    match lang {
        UiLang::Zh => format!("{status} {done}/{total} · 剩余 {remaining}"),
        UiLang::En => format!("{status} {done}/{total} · {remaining} left"),
    }
}

fn connection_page(
    studio: &PrismantaStudio,
    p: StudioPalette,
    cx: &mut Context<PrismantaStudio>,
) -> impl IntoElement {
    let lang = studio.state.lang;
    let watching = studio.usb_watch_stop.is_some();
    let busy = studio.state.ram_activating;
    let monitor = studio
        .usb_observation
        .as_ref()
        .map(|event| monitor_message(event, lang));
    let usb = if studio.usb_watch_stopping {
        t(lang, "正在停止…", "Stopping…").into()
    } else if busy {
        t(lang, "正在处理…", "Working…").into()
    } else if watching
        && matches!(
            studio.usb_observation,
            None | Some(prismanta_flash::usb_watch::Observation::Absent)
        )
    {
        let seconds = prismanta_flash::usb_watch::CONNECTION_WAIT.as_secs();
        match lang {
            UiLang::Zh => format!("等待相机连接，最多 {seconds} 秒"),
            UiLang::En => format!("Waiting for camera · up to {seconds}s"),
        }
    } else if let Some((message, _)) = &monitor {
        message.clone()
    } else if studio.previous_read_timeout {
        t(lang, "上次读取超时", "Last read timed out").into()
    } else {
        t(lang, "请重新检测连接", "Check the USB connection again.").into()
    };

    let failed = studio.previous_read_timeout || monitor.is_some_and(|(_, error)| error);
    v_flex()
        .w_full()
        .gap_4()
        .items_center()
        .child(div().text_base().font_weight(FontWeight::SEMIBOLD).child(t(
            lang,
            "关机后按住 Fn4 + WB + DISP 开机，再连接 USB 线。",
            "Turn the camera off. Hold Fn4 + WB + DISP while turning it on, then connect USB.",
        )))
        .child(
            div()
                .text_sm()
                .text_color(if failed { rgb(0xdb5252) } else { p.fg })
                .child(usb),
        )
        .child(
            Button::new("fw-usb-watch")
                .outline()
                .disabled(busy || studio.usb_watch_stopping)
                .label(if studio.usb_watch_stopping {
                    t(lang, "正在停止…", "Stopping…")
                } else if watching {
                    t(lang, "取消检测", "Cancel check")
                } else {
                    t(lang, "检测连接", "Check USB")
                })
                .on_click(cx.listener(|this, _, _, cx| this.toggle_usb_watch(cx))),
        )
}

fn progress_page(
    studio: &PrismantaStudio,
    p: StudioPalette,
    cx: &mut Context<PrismantaStudio>,
) -> impl IntoElement {
    let lang = studio.state.lang;
    let busy = studio.state.ram_activating;
    let history = studio.usb_progress;
    let paused = history.is_some_and(|item| {
        item.state == ProgressState::Paused && item.done > 0 && item.done < item.total
    });
    let error = studio
        .usb_observation
        .as_ref()
        .map(|e| monitor_message(e, lang))
        .filter(|(_, err)| *err)
        .map(|(msg, _)| msg)
        .or_else(|| {
            studio
                .previous_read_timeout
                .then(|| t(lang, "上次读取超时", "Last read timed out").to_string())
        });
    v_flex()
        .w_full()
        .gap_4()
        .child(
            h_flex()
                .items_center()
                .justify_between()
                .gap_3()
                .child(
                    div()
                        .text_base()
                        .font_weight(FontWeight::MEDIUM)
                        .child(progress_text(history, lang)),
                )
                .when_some(error, |el, reason| {
                    el.child(div().text_sm().text_color(rgb(0xdb5252)).child(reason))
                }),
        )
        .child(
            div()
                .h(px(6.))
                .w_full()
                .rounded_full()
                .bg(p.surface_2)
                .when_some(history.filter(|item| item.total > 0), |el, item| {
                    el.child(
                        div()
                            .w(relative(
                                (item.done as f32 / item.total as f32).clamp(0., 1.),
                            ))
                            .h_full()
                            .rounded_full()
                            .bg(if item.state == ProgressState::Installed {
                                p.green
                            } else {
                                p.accent
                            }),
                    )
                }),
        )
        .when(paused, |el| {
            el.child(
                div()
                    .text_sm()
                    .text_color(p.muted)
                    .child(t(lang,
                            "关机后按住 Fn4(AF/AE LOCK)+WB+DISP 开机并连接 USB，然后点击「激活 RAM」继续。",
                            "Power OFF, hold Fn4(AF/AE LOCK)+WB+DISP to boot, reconnect USB, then click Activate RAM.",
                        )),
            )
        })
        .when(!history.is_some_and(|p|p.state==ProgressState::Installed), |el| el.child(
            h_flex().justify_end().child(
                Button::new("fw-ram-activate")
                    .primary()
                    .disabled(busy || studio.usb_watch_stop.is_some())
                    .label(if busy {
                        t(lang, "正在激活…", "Activating…")
                    } else {
                        t(lang, "激活 RAM", "Activate RAM")
                    })
                    .on_click(cx.listener(|this, _, _, cx| this.perform_activate_ram_usb(cx))),
            ),
        ))
}
