use super::panel;
use crate::state::shortcut_label;
use crate::{
    PrismantaStudio,
    i18n::{UiLang, t},
    palette::StudioPalette,
};
use gpui_kit::component::{Icon, IconName, h_flex, v_flex};
use gpui_kit::prelude::FluentBuilder;
use gpui_kit::*;
use prismanta_flash::usb_service::ActivationProgress;
use prismanta_flash::usb_watch::{CONNECTION_WAIT, Observation, ProgressState};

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
            .when(earlier, |el| {
                el.child(Icon::new(IconName::Check).size(px(16.)))
            })
            .when(!earlier, |el| el.child((index + 1).to_string()));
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

// The last write still needs readback. Only an Installed result can finish setup.
fn pending_percent(done: usize, total: usize) -> Option<usize> {
    (total > 0).then(|| (done.saturating_mul(100) / total).min(99))
}

#[cfg(test)]
mod tests {
    use super::{UiLang, pending_percent};

    #[test]
    fn progress_never_promises_success_before_verification() {
        assert_eq!(pending_percent(20, 44), Some(45));
        assert_eq!(pending_percent(44, 44), Some(99));
        assert_eq!(pending_percent(0, 0), None);
    }

    #[test]
    fn connection_failures_offer_retries_without_reporting_success() {
        use super::{Observation::*, connection_error};
        for event in [Absent, Storage, Multiple, Error("USB".into())] {
            assert!(
                connection_error(&event, UiLang::Zh)
                    .unwrap()
                    .contains("重试")
            );
            assert!(
                connection_error(&event, UiLang::En)
                    .unwrap()
                    .contains("try again")
            );
        }
        assert!(connection_error(&ServiceConnected, UiLang::Zh).is_none());
    }
}

fn connection_error(event: &Observation, lang: UiLang) -> Option<&'static str> {
    Some(match event {
        Observation::Absent => t(
            lang,
            "未检测到相机。请检查 USB 连接后重试。",
            "No camera detected. Check the USB connection and try again.",
        ),
        Observation::Storage => t(
            lang,
            "相机当前处于存储模式。请安全弹出相机磁盘，按上述步骤重新开机后重试。",
            "Storage mode detected. Eject the drive, repeat the steps above and try again.",
        ),
        Observation::Multiple => t(
            lang,
            "检测到多台相机。请断开其他相机后重试。",
            "Connect only one camera and try again.",
        ),
        Observation::ServiceUnavailable => t(
            lang,
            "已绑定 WinUSB，但无法打开工程接口。请关闭其他相机软件后重试。",
            "WinUSB is installed. Close other camera apps and try again.",
        ),
        Observation::DriverRestart => t(
            lang,
            "Windows 要求重启电脑。请重启后重新进入工程模式。",
            "Windows requires a PC restart. Restart the PC and enter service mode again.",
        ),
        Observation::Error(_) => t(
            lang,
            "暂时无法识别相机。请检查 USB 连接后重试。",
            "Studio could not identify the camera. Check the USB connection and try again.",
        ),
        _ => return None,
    })
}

fn connection_page(studio: &PrismantaStudio, p: StudioPalette) -> Div {
    let lang = studio.state.lang;
    if let Some(
        event @ (Observation::DriverRequired
        | Observation::DriverInstalling
        | Observation::DriverCancelled
        | Observation::DriverCleanupFailed
        | Observation::DriverFailed(_)),
    ) = &studio.usb_observation
    {
        let fallback = t(
            lang,
            "请先重试。若仍无法安装，可用 Zadig 为 04DA:2370 绑定 WinUSB。请勿更改存储设备 04DA:2372。",
            "Try again first. If setup still fails, use Zadig to bind WinUSB to 04DA:2370 only. Leave the storage device 04DA:2372 unchanged.",
        );
        let (title, detail) = match event {
            Observation::DriverInstalling => (
                t(lang, "正在安装 USB 驱动", "Installing USB driver"),
                t(
                    lang,
                    "请保持连接。安装后 Studio 将自动检查工程接口。",
                    "Keep USB connected. Studio will check the service interface after installation.",
                ),
            ),
            Observation::DriverCancelled => (
                t(lang, "已取消驱动安装", "Driver installation cancelled"),
                t(
                    lang,
                    "相机固件尚未激活。选择「重试」可重新检测。",
                    "The firmware has not been activated. Select Try again to check the connection.",
                ),
            ),
            Observation::DriverCleanupFailed => (
                t(
                    lang,
                    "临时证书清理失败",
                    "Temporary certificate removal failed",
                ),
                t(
                    lang,
                    "请按驱动说明检查本机证书库，再重新检测。",
                    "Check the local certificate stores as described in the USB guide before retrying.",
                ),
            ),
            Observation::DriverFailed(_) => (
                t(lang, "未能完成 USB 驱动安装", "USB driver setup failed"),
                fallback,
            ),
            _ if crate::USB_HELPER.is_empty() => (
                t(
                    lang,
                    "此版本未包含驱动助手",
                    "Driver helper unavailable in this build",
                ),
                t(
                    lang,
                    "请使用完整的 Studio 发布包，或用 Zadig 为 04DA:2370 绑定 WinUSB。请勿更改 04DA:2372。",
                    "Use the full Studio release or bind WinUSB to 04DA:2370 with Zadig. Leave 04DA:2372 unchanged.",
                ),
            ),
            _ => (
                t(lang, "工程模式需要 WinUSB", "Service mode requires WinUSB"),
                if option_env!("PRISMANTA_SIGNED_CAT") == Some("1") {
                    t(
                        lang,
                        "请在 Windows 提示时允许安装。仅更改工程接口，不影响存储模式。",
                        "Approve the Windows prompt. Only the service interface will change. Storage mode is unaffected.",
                    )
                } else {
                    t(
                        lang,
                        "请在 Windows 提示时授权。助手会临时信任本机生成的签名证书，为工程接口绑定系统自带的 WinUSB，随后移除证书。存储模式不受影响。",
                        "Approve the Windows prompt. The helper temporarily trusts a locally generated signing certificate, binds Windows’ built-in WinUSB to the service interface, then removes the certificate. Storage mode is unaffected.",
                    )
                },
            ),
        };
        return h_flex()
            .w_full()
            .items_center()
            .gap_7()
            .child(fn4::camera(fn4::Diagram::Service))
            .child(
                v_flex()
                    .flex_1()
                    .min_w_0()
                    .gap_3()
                    .text_sm()
                    .child(
                        div()
                            .text_lg()
                            .font_weight(FontWeight::SEMIBOLD)
                            .child(title),
                    )
                    .child(div().child(detail)),
            );
    }
    let checking = studio.usb_watch_stop.is_some();
    let recovery = if studio.state.sync_feedback_is_error {
        studio.state.sync_feedback.as_deref()
    } else {
        studio
            .usb_progress
            .and_then(|progress| match progress.state {
                ProgressState::Interrupted => Some(t(
                    lang,
                    "相机可能未及时响应 USB 请求",
                    "The camera may not have responded in time",
                )),
                ProgressState::Paused => Some(t(
                    lang,
                    "安装已部分完成，请重新连接相机",
                    "Part of the installation is complete. Reconnect the camera to continue",
                )),
                _ => None,
            })
    };
    let heading = t(
        lang,
        "按住 Fn4 + WB + DISP 开机",
        "Hold Fn4 + WB + DISP at startup",
    );
    let action = if recovery.is_some() {
        t(
            lang,
            "请拔下 USB 线并关闭相机。同时按住图示的三个按键开机，松开按键后重新连接 USB 线。",
            "Unplug USB and turn the camera off. Hold all three buttons as you turn it on, then release them and reconnect USB.",
        )
    } else if matches!(
        studio.card_firmware,
        Some(prismanta_flash::install::CardFirmware::ActivationRequired)
    ) {
        t(
            lang,
            "请关闭相机，待指示灯熄灭后取出电池再装回。同时按住图示的三个按键开机，松开按键后连接 USB 线。",
            "Turn the camera off. Once the indicator goes out, remove and reinsert the battery. Hold all three buttons as you turn it on, release them and connect USB.",
        )
    } else {
        t(
            lang,
            "请关闭相机，同时按住图示的三个按键开机。开机后松开按键，连接 USB 线。",
            "Turn the camera off. Hold all three buttons while turning it on. Release them and connect USB.",
        )
    };
    let hint = t(
        lang,
        "工程模式下仍可能显示拍摄画面，Studio 将自动识别。",
        "The usual shooting screen may appear in service mode. Studio will check over USB.",
    );
    let mut instructions = v_flex()
        .flex_1()
        .min_w_0()
        .gap_3()
        .text_sm()
        .when_some(
            recovery.filter(|_| !checking && studio.usb_observation.is_none()),
            |el, reason| {
                let message = match lang {
                    UiLang::Zh => format!("{reason}。部分情况下，需要进入工程模式 2–3 次才能完成安装。"),
                    UiLang::En => format!("{reason}. You may need to enter service mode two or three times to finish setup."),
                };
                el.child(div().text_color(p.fg).child(message))
            },
        )
        .child(
            div()
                .text_lg()
                .font_weight(FontWeight::SEMIBOLD)
                .child(heading),
        )
        .child(div().child(action))
        .child(div().text_color(p.muted).child(hint));
    if checking {
        let seconds = CONNECTION_WAIT.as_secs();
        let message = match lang {
            UiLang::Zh => format!("正在检测工程模式，最多等待 {seconds} 秒…"),
            UiLang::En => format!("Checking for service mode for up to {seconds}s…"),
        };
        instructions = instructions.child(div().text_color(p.accent).child(message));
    } else if let Some(error) = studio
        .usb_observation
        .as_ref()
        .and_then(|event| connection_error(event, lang))
    {
        instructions = instructions.child(div().text_color(p.fg).child(error));
    }
    h_flex()
        .w_full()
        .items_center()
        .gap_7()
        .child(fn4::camera(fn4::Diagram::Service))
        .child(instructions)
}

fn completed_page(studio: &PrismantaStudio, p: StudioPalette, update: bool) -> Div {
    let lang = studio.state.lang;
    let camera_lang = studio.state.installed_language();
    let notice = t(camera_lang, "Prismanta 已加载", "Prismanta loaded");
    let installed = studio.state.installed_shortcut();
    let shortcut = shortcut_label(installed, lang);
    let headline = if update {
        t(lang, "固件更新已写入", "Firmware update written")
    } else {
        t(lang, "Prismanta 安装完成", "Prismanta installed")
    };
    let load_help = if studio.reader_volume.is_some() {
        t(lang,"请在 Windows 中安全弹出 SD 卡，再将卡插回已开机的相机。相机挂载卡时会尝试加载新固件。",
            "Safely eject the SD card in Windows, then reinsert it with the camera on. The camera will try to load the update when the card mounts.").to_owned()
    } else {
        use prismanta_lut::library::UpdateMode;
        let action = match studio.state.prefs.update_mode {
            UpdateMode::Prompt => t(
                lang,
                "看到更新提示后，请进入「设置」选择「重新加载固件」。",
                "When prompted, choose Settings → Reload firmware.",
            ),
            UpdateMode::Auto => t(
                lang,
                "机身设为「自动」时将尝试自动重载。",
                "With Auto enabled on the camera, reloading starts automatically.",
            ),
            UpdateMode::Off => t(
                lang,
                "自动检查已关闭，请进入「设置」选择「重新加载固件」。",
                "Update checks are off. Choose Settings → Reload firmware.",
            ),
        };
        match lang {
            UiLang::Zh => format!("拔下 USB 线，{shortcut}打开菜单。{action}无需关机。"),
            UiLang::En => {
                format!("Unplug USB. {shortcut} to open the menu. {action} Leave the camera on.")
            }
        }
    };
    let instruction = match lang {
        UiLang::Zh => format!("{shortcut} 打开菜单。"),
        UiLang::En => format!("{shortcut} to open the menu."),
    };
    let (prefix, restart, suffix) = match lang {
        UiLang::Zh => ("请拔下 USB 线，", "关机后再开机", "。无需按键或取出电池。"),
        UiLang::En => (
            "Unplug USB and ",
            "switch the camera off and back on",
            ". Leave the battery in place. No buttons need to be held during startup.",
        ),
    };
    let restart_text = StyledText::new(format!("{prefix}{restart}{suffix}")).with_highlights([(
        prefix.len()..prefix.len() + restart.len(),
        HighlightStyle {
            font_weight: Some(FontWeight::BOLD),
            ..Default::default()
        },
    )]);
    h_flex()
        .w_full()
        .items_center()
        .gap_7()
        .child(fn4::camera(fn4::Diagram::Loaded {
            notice,
            key: installed.key,
        }))
        .child(
            v_flex()
                .flex_1()
                .min_w_0()
                .gap_3()
                .text_sm()
                .child(
                    Icon::new(IconName::CircleCheck)
                        .size(px(32.))
                        .text_color(p.green),
                )
                .child(
                    div()
                        .text_lg()
                        .font_weight(FontWeight::SEMIBOLD)
                        .child(headline),
                )
                .when(update, |el| {
                    let version = studio
                        .loader
                        .as_ref()
                        .and_then(|v| v.version())
                        .map(|v| format!(" v{v}"))
                        .unwrap_or_default();
                    let message = match lang {
                        UiLang::Zh => format!("Prismanta{version} 已写入并通过校验。"),
                        UiLang::En => format!("Prismanta{version} was written and verified."),
                    };
                    el.child(div().text_color(p.muted).child(message)).child(load_help)
                        .child(div().text_color(p.muted).child(t(lang,"请在机身「设置」顶部确认版本。若未加载，请关机后再开机。","Check the version in camera Settings. If it did not load, switch the camera off and back on.")))
                })
                .when(!update,|el|el.child(restart_text)
                .child(
                    v_flex()
                        .gap_1()
                        .child(
                            h_flex()
                                .items_center()
                                .gap_2()
                                .child(t(lang, "等待屏幕显示", "Wait for"))
                                .child(fn4::loaded_badge(notice)),
                        )
                        .child(instruction),
                )
                .child(div().text_color(p.muted).child(t(
                    lang,
                    "可在相机「设置」或 Studio「偏好」中修改菜单快捷键。",
                    "Change the menu shortcut in camera Settings or Studio Preferences.",
                )))),
        )
}

fn progress_page(studio: &PrismantaStudio, p: StudioPalette) -> Div {
    let lang = studio.state.lang;
    let busy = studio.state.ram_activating;
    let history = studio.usb_progress;
    if history.is_some_and(|item| item.state == ProgressState::Installed) {
        return completed_page(studio, p, false);
    }
    let (title, percent, hint) = if busy {
        let (label, value) = match studio.activation_progress {
            Some(ActivationProgress::Writing { done, total }) => (
                t(lang, "正在安装 Prismanta", "Installing Prismanta"),
                pending_percent(done, total),
            ),
            Some(ActivationProgress::Verifying) => (
                t(lang, "正在校验安装结果…", "Verifying installation…"),
                None,
            ),
            None => (t(lang, "正在检查相机…", "Checking camera…"), None),
        };
        (
            label,
            value,
            t(
                lang,
                "请保持相机开机，勿断开 USB 连接。",
                "Keep the camera on and connected.",
            ),
        )
    } else if studio.state.sync_feedback_is_error {
        (
            studio.state.sync_feedback.as_deref().unwrap_or(t(
                lang,
                "安装未完成",
                "Installation incomplete",
            )),
            None,
            t(
                lang,
                "请确认仅连接了一台 DC-G100D，然后重新检测工程模式。",
                "Connect only one DC-G100D, then check service mode again.",
            ),
        )
    } else if let Some(progress) = history {
        (
            t(lang, "相机已重新进入工程模式", "Service mode reconnected"),
            pending_percent(progress.done, progress.total),
            t(
                lang,
                "请选择「继续安装」。安装期间请保持 USB 连接。",
                "Click Resume setup and keep USB connected.",
            ),
        )
    } else {
        (
            t(lang, "已检测到工程模式", "Service mode detected"),
            None,
            t(
                lang,
                "请选择「完成安装」以激活 Prismanta。安装期间请保持 USB 连接。",
                "Click Finish installation to activate Prismanta. Keep USB connected.",
            ),
        )
    };
    v_flex()
        .w_full()
        .min_h(px(226.))
        .justify_center()
        .items_center()
        .gap_4()
        .child(
            div()
                .text_lg()
                .font_weight(FontWeight::SEMIBOLD)
                .child(match percent {
                    Some(value) => format!("{title}  ·  {value}%"),
                    None => title.to_string(),
                }),
        )
        .when_some(percent, |el, value| {
            el.child(
                div()
                    .w_full()
                    .max_w(px(420.))
                    .h(px(6.))
                    .rounded_full()
                    .bg(p.surface_2)
                    .child(
                        div()
                            .w(relative(value as f32 / 100.))
                            .h_full()
                            .rounded_full()
                            .bg(p.accent),
                    ),
            )
        })
        .child(div().text_sm().text_color(p.muted).child(hint))
}
