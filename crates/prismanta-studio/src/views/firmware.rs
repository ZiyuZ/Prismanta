use gpui_kit::component::{
    ActiveTheme, Disableable, Sizable,
    button::{Button, ButtonVariants},
    h_flex,
    switch::Switch,
    v_flex,
};
use gpui_kit::prelude::FluentBuilder;
use gpui_kit::*;

use crate::PrismantaStudio;
use crate::i18n::t;
mod wizard;
pub(crate) use wizard::storage::{StoragePhase, render as render_install, sync_panel};

use crate::palette::StudioPalette;
use crate::state::{FnShortcut, OsdLanguage, ResetOptions, TriggerKey};
use prismanta_flash::install::{CardFirmware, LastBoot};

pub(crate) fn boot_label(lang: crate::i18n::UiLang, boot: &LastBoot) -> String {
    let detail = match boot {
        LastBoot::Loaded(Some(version)) => format!("{} v{version}", t(lang, "已加载", "Loaded")),
        LastBoot::Loaded(None) => t(lang, "已加载，版本未知", "Loaded, version unknown").into(),
        LastBoot::Safe => t(lang, "安全启动，未加载", "Safe start, not loaded").into(),
        LastBoot::Skipped => t(
            lang,
            "上次异常后跳过加载",
            "Skipped after an interrupted start",
        )
        .into(),
        LastBoot::Incomplete => t(lang, "未完成加载", "Startup incomplete").into(),
        LastBoot::Failed => t(lang, "加载失败", "Failed to load").into(),
    };
    format!("{} · {detail}", t(lang, "最近一次启动", "Last startup"))
}

impl PrismantaStudio {
    pub(crate) fn watch_firmware_versions(&mut self, cx: &mut Context<Self>) {
        #[cfg(feature = "snapshots")]
        if self.is_snapshot {
            return;
        }
        self.local_firmware = None;
        self.firmware_watch = Some(cx.spawn(async move |view, cx| {
            let local = cx
                .background_executor()
                .spawn(async {
                    prismanta_update::preferred_loader()
                        .ok()
                        .and_then(|image| image.version().map(str::to_owned))
                })
                .await;
            if view
                .update(cx, |studio, cx| {
                    studio.local_firmware = local;
                    cx.notify();
                })
                .is_err()
            {
                return;
            }
            // Inspect the file once per attachment, not on every render or poll.
            let mut previous = None;
            loop {
                // The sync panel owns device discovery while a transfer is pending.
                match view.update(cx, |studio, _| {
                    studio.storage.active() || studio.syncing_card
                }) {
                    Err(_) => return,
                    Ok(true) => {
                        previous = None;
                        cx.background_executor()
                            .timer(std::time::Duration::from_millis(1250))
                            .await;
                        continue;
                    }
                    Ok(false) => {}
                }
                let (volume, change) = cx
                    .background_executor()
                    .spawn(async move {
                        let volume = prismanta_flash::camera_volume::detect().ok().flatten();
                        let change = (volume != previous).then(|| {
                            volume.as_ref().map(|v| {
                                (
                                    CardFirmware::inspect(v.io_root()),
                                    (
                                        LastBoot::read(v.io_root()),
                                        prismanta_flash::install::update_pending(v.io_root())
                                            .unwrap_or(false),
                                    ),
                                )
                            })
                        });
                        (volume, change)
                    })
                    .await;
                previous = volume;
                if let Some(version) = change
                    && view
                        .update(cx, |studio, cx| {
                            if studio.storage.active() || studio.syncing_card {
                                return;
                            }
                            let (firmware, boot) = version.unzip();
                            studio.card_firmware = firmware;
                            (studio.last_boot, studio.update_pending) = boot.unwrap_or_default();
                            // A late USB attachment needs the same background library
                            // read as startup. Never override an explicit folder or edits.
                            if previous.is_none() {
                                if studio.auto_volume.take().is_some() {
                                    studio.state.sd_card = None;
                                }
                            } else if studio.sd_scan.is_none()
                                && previous != studio.auto_volume
                                && (studio.auto_volume.is_some() || studio.state.sd_card.is_none())
                                && !studio.state.has_edits()
                            {
                                studio.start_sd_scan(false, cx);
                            }
                            cx.notify();
                        })
                        .is_err()
                {
                    return;
                }
                cx.background_executor()
                    .timer(std::time::Duration::from_millis(1250))
                    .await;
            }
        }));
    }
}

pub(crate) fn version_label(
    lang: crate::i18n::UiLang,
    local: Option<&str>,
    card: Option<&CardFirmware>,
) -> String {
    let mut parts = Vec::new();
    if let Some(v) = local {
        parts.push(format!("{} v{v}", t(lang, "本地", "Local")));
    }
    if let Some(card) = card {
        parts.push(match card {
            CardFirmware::Version(v) => format!("{} v{v}", t(lang, "机内 SD 卡", "Camera SD card")),
            CardFirmware::Unversioned => t(
                lang,
                "机内 SD 卡中的固件版本未知",
                "Unknown firmware version on SD card",
            )
            .into(),
            CardFirmware::ActivationRequired => t(
                lang,
                "需要重新激活，请完成全部安装步骤",
                "Complete all installation steps to activate the firmware",
            )
            .into(),
            CardFirmware::Missing => t(
                lang,
                "机内 SD 卡中未找到固件",
                "No firmware on camera SD card",
            )
            .into(),
            CardFirmware::Unreadable => t(
                lang,
                "无法读取机内 SD 卡中的固件",
                "Cannot read firmware on camera SD card",
            )
            .into(),
        });
    }
    parts.join("  ·  ")
}

#[cfg(test)]
mod tests {
    use super::{CardFirmware, version_label};
    use crate::i18n::UiLang;

    #[test]
    fn firmware_labels_keep_card_and_local_versions_separate() {
        let local = Some("1.2.0");
        assert_eq!(version_label(UiLang::Zh, local, None), "本地 v1.2.0");
        let older = CardFirmware::Version("1.1.0".into());
        assert_eq!(
            version_label(UiLang::Zh, local, Some(&older)),
            "本地 v1.2.0  ·  机内 SD 卡 v1.1.0"
        );
        assert_eq!(
            version_label(UiLang::Zh, None, Some(&CardFirmware::Unversioned)),
            "机内 SD 卡中的固件版本未知"
        );
        assert!(!version_label(UiLang::En, None, Some(&CardFirmware::Missing)).contains("v1."));
    }
}

pub fn render_firmware_view(
    studio: &PrismantaStudio,
    cx: &mut Context<PrismantaStudio>,
) -> impl IntoElement {
    let p = StudioPalette::for_mode(cx.theme().mode.is_dark());
    let state = &studio.state;
    let lang = state.lang;
    let body = v_flex()
        .w_full()
        .max_w(px(960.))
        .min_w_0()
        .gap_3()
        .child(section(t(lang, "机身偏好", "Camera preferences"), p))
        .child(camera_preferences(studio, p, cx))
        .child(update_panel(studio, p, cx));
    div()
        .id("firmware-scroll")
        .size_full()
        .overflow_y_scroll()
        .bg(p.bg)
        .child(
            div()
                .w_full()
                .flex()
                .justify_center()
                .px_6()
                .py_4()
                .child(body),
        )
}

fn update_panel(
    studio: &PrismantaStudio,
    p: StudioPalette,
    cx: &mut Context<PrismantaStudio>,
) -> Div {
    let lang = studio.state.lang;
    let updates = &studio.updates;
    let mut version = format!("Studio {}", crate::updates::VERSION);
    if let Some(fw) = &studio.local_firmware {
        version.push_str(&format!(
            "    ·    {} {fw}",
            t(lang, "本地固件", "Local firmware")
        ));
    }
    let status = if updates.studio.is_some() && studio.state.has_edits() {
        Some((
            "重启前请先将修改应用到相机",
            "Sync pending changes before restarting",
        ))
    } else {
        updates.status
    };
    let text = v_flex()
        .gap_1()
        .child(div().text_sm().text_color(p.fg).child(version))
        .when_some(studio.last_boot.as_ref(), |el, boot| {
            el.child(
                div()
                    .text_sm()
                    .text_color(p.muted)
                    .child(boot_label(lang, boot)),
            )
        })
        .when_some(status, |el, (zh, en)| {
            el.child(div().text_sm().text_color(p.muted).child(t(lang, zh, en)))
        });
    let action = if let Some(release) = &updates.studio {
        Button::new("studio-update")
            .primary()
            .small()
            .disabled(!studio.can_restart())
            .label(format!(
                "{} {}",
                t(lang, "更新并重启至", "Update and restart to"),
                release.version
            ))
            .on_click(cx.listener(|this, _, _, cx| this.update_studio(cx)))
    } else {
        Button::new("check-updates")
            .outline()
            .small()
            .disabled(updates.checking || studio.syncing_card || studio.storage.active())
            .label(if updates.checking {
                t(lang, "正在检查…", "Checking…")
            } else {
                t(lang, "检查更新", "Check for updates")
            })
            .on_click(cx.listener(|this, _, _, cx| this.check_updates(true, cx)))
    };
    panel(p).child(
        h_flex()
            .px_4()
            .py_3()
            .gap_3()
            .items_center()
            .justify_between()
            .child(text)
            .child(action),
    )
}

fn section(label: &'static str, p: StudioPalette) -> impl IntoElement {
    div()
        .text_base()
        .font_weight(FontWeight::SEMIBOLD)
        .text_color(p.fg)
        .child(label)
}

fn panel(p: StudioPalette) -> Div {
    v_flex()
        .w_full()
        .min_w_0()
        .rounded(px(9.))
        .bg(p.surface)
        .border_1()
        .border_color(p.border)
}

fn row(p: StudioPalette) -> Div {
    h_flex()
        .w_full()
        .min_w_0()
        .min_h(px(44.))
        .px_4()
        .py(px(6.))
        .gap_3()
        .items_center()
        .justify_between()
        .border_b_1()
        .border_color(p.border)
}

fn label(text: &'static str, p: StudioPalette) -> Div {
    div()
        .text_base()
        .font_weight(FontWeight::MEDIUM)
        .text_color(p.fg)
        .child(text)
}

fn segments(p: StudioPalette) -> Div {
    h_flex()
        .flex_none()
        .p(px(2.))
        .rounded(px(6.))
        .bg(p.surface_2)
        .border_1()
        .border_color(p.border)
        .gap(px(2.))
}

impl PrismantaStudio {
    fn select_trigger(&mut self, shortcut: FnShortcut, cx: &mut Context<Self>) {
        if self.syncing_card || self.state.prefs.fn_shortcut == shortcut {
            return;
        }
        self.state.set_trigger(shortcut);
        if let StoragePhase::Ready(_, plan) = &mut self.storage {
            plan.update_trigger(shortcut);
        }
        self.save_prefs(cx);
        cx.notify();
    }
}

fn trigger_controls(
    studio: &PrismantaStudio,
    p: StudioPalette,
    cx: &mut Context<PrismantaStudio>,
) -> Div {
    let lang = studio.state.lang;
    let shortcut = studio.state.prefs.fn_shortcut;
    let keys = segments(p).children(
        TriggerKey::ALL
            .into_iter()
            .zip(["sc-fn1", "sc-fn2", "sc-fn3", "sc-fn4", "sc-menu", "sc-disp"])
            .map(|(key, id)| {
                seg_btn(
                    id,
                    key.label(),
                    shortcut.key == key,
                    p,
                    cx.listener(move |this, _, _, cx| {
                        this.select_trigger(
                            FnShortcut {
                                key,
                                ..this.state.prefs.fn_shortcut
                            },
                            cx,
                        );
                    }),
                )
            }),
    );
    let press = segments(p).children(
        [
            ("sc-short", t(lang, "短按", "Short press"), false),
            ("sc-long", t(lang, "长按", "Long press"), true),
        ]
        .into_iter()
        .map(|(id, text, hold)| {
            seg_btn(
                id,
                text,
                shortcut.hold == hold,
                p,
                cx.listener(move |this, _, _, cx| {
                    this.select_trigger(
                        FnShortcut {
                            hold,
                            ..this.state.prefs.fn_shortcut
                        },
                        cx,
                    );
                }),
            )
        }),
    );
    v_flex()
        .w_full()
        .child(
            row(p)
                .child(label(t(lang, "唤起按键", "Trigger key"), p))
                .child(keys),
        )
        .child(
            row(p)
                .child(label(t(lang, "按键方式", "Press type"), p))
                .child(press),
        )
}

fn camera_preferences(
    studio: &PrismantaStudio,
    p: StudioPalette,
    cx: &mut Context<PrismantaStudio>,
) -> impl IntoElement {
    let lang = studio.state.lang;
    let prefs = studio.state.prefs;
    panel(p)
        .child(
            row(p)
                .child(label(t(lang, "机身菜单语言", "Menu language"), p))
                .child(
                    segments(p).children(
                        [
                            ("lang-zh", "简体中文", OsdLanguage::Chinese),
                            ("lang-en", "English", OsdLanguage::English),
                        ]
                        .into_iter()
                        .map(|(id, text, language)| {
                            seg_btn(
                                id,
                                text,
                                prefs.osd_language == language,
                                p,
                                cx.listener(move |this, _, _, cx| {
                                    this.state.set_camera_language(language);
                                    this.queue_simulator_update(cx);
                                    cx.notify();
                                }),
                            )
                        }),
                    ),
                ),
        )
        .child(trigger_controls(studio, p, cx))
        .child(
            row(p)
                .child(label(
                    t(
                        lang,
                        "打开菜单时检查固件更新",
                        "Check for firmware updates on menu open",
                    ),
                    p,
                ))
                .child(segments(p).children({
                    use prismanta_lut::library::UpdateMode::*;
                    [
                        ("check-prompt", t(lang, "提示", "Prompt"), Prompt),
                        ("check-auto", t(lang, "自动", "Auto"), Auto),
                        ("check-off", t(lang, "关", "Off"), Off),
                    ]
                    .into_iter()
                    .map(|(id, title, mode)| {
                        seg_btn(
                            id,
                            title,
                            prefs.update_mode == mode,
                            p,
                            cx.listener(move |this, _, _, cx| {
                                if this.syncing_card {
                                    return;
                                }
                                this.state.set_update_mode(mode);
                                if let StoragePhase::Ready(_, plan) = &mut this.storage {
                                    std::sync::Arc::make_mut(plan).layout.update_mode = mode;
                                }
                                this.queue_simulator_update(cx);
                                cx.notify();
                            }),
                        )
                    })
                })),
        )
        .child(switch_pref_row(
            "pref-auto-apply",
            t(
                lang,
                "开机时恢复上次使用的胶片或 LUT",
                "Restore the last film or LUT on startup",
            ),
            prefs.auto_apply_last,
            true,
            p,
            cx.listener(|this, checked, _, cx| {
                this.state.prefs.auto_apply_last = *checked;
                this.state.slots_dirty = true;
                cx.notify();
            }),
        ))
        .child(switch_pref_row(
            "pref-half-shutter",
            t(lang, "半按快门退出菜单", "Half-press shutter to close menu"),
            prefs.half_shutter_exit,
            true,
            p,
            cx.listener(|this, checked, _, cx| {
                this.state.prefs.half_shutter_exit = *checked;
                this.state.slots_dirty = true;
                cx.notify();
            }),
        ))
        .child(switch_pref_row(
            "pref-backup",
            t(lang, "写入 SD 卡前自动备份", "Back up before writing to SD"),
            prefs.backup_before_sync,
            true,
            p,
            cx.listener(|this, checked, _, cx| {
                this.state.prefs.backup_before_sync = *checked;
                cx.notify();
            }),
        ))
        .child(
            row(p)
                .border_b_0()
                .child(label(
                    t(lang, "胶片模拟与 LUT", "Film simulations and LUTs"),
                    p,
                ))
                .child(
                    Button::new("open-reset")
                        .small()
                        .outline()
                        .label(t(lang, "恢复默认设置…", "Restore defaults…"))
                        .disabled(studio.reset_busy())
                        .on_click(cx.listener(|this, _, _, cx| {
                            this.reset_options = Some(ResetOptions::default());
                            cx.notify();
                        })),
                ),
        )
}

impl PrismantaStudio {
    fn reset_busy(&self) -> bool {
        self.syncing_card
            || self.storage.active()
            || self.sd_scan.is_some()
            || self.updates.installing
    }

    fn stage_reset(&mut self, window: &mut Window, cx: &mut Context<Self>) {
        if self.reset_busy() {
            return;
        }
        let Some(options) = self.reset_options.take() else {
            return;
        };
        self.state.reset_camera(options);
        self.state.clear_sync_feedback();
        self.save_prefs(cx);
        self.lut_search_input
            .update(cx, |input, cx| input.set_value("", window, cx));
        self.slot_scroll.scroll_to_item(0);
        self.enabled_scroll.scroll_to_item(0, ScrollStrategy::Top);
        self.lut_scroll.scroll_to_item(0, ScrollStrategy::Top);
        self.card_loaded(cx);
        cx.notify();
    }
}

pub(crate) fn reset_panel(
    studio: &PrismantaStudio,
    options: ResetOptions,
    cx: &mut Context<PrismantaStudio>,
) -> Div {
    let lang = studio.state.lang;
    let p = StudioPalette::for_mode(cx.theme().mode.is_dark());
    panel(p)
        .p_5()
        .gap_4()
        .child(section(t(lang, "恢复默认设置", "Restore defaults"), p))
        .child(div().text_sm().text_color(p.muted).child(t(
            lang,
            "重置胶片顺序、快捷 LUT 和微调参数，保留已导入的 LUT。",
            "Reset film order, quick LUTs and adjustments. Keep imported LUTs.",
        )))
        .child(wizard::storage::library_options(
            lang,
            options.selection,
            |this, selection| {
                if let Some(reset) = &mut this.reset_options {
                    reset.selection = selection;
                }
            },
            cx,
        ))
        .child(
            h_flex()
                .items_center()
                .justify_between()
                .child(label(
                    t(lang, "同时重置机身偏好", "Also reset camera preferences"),
                    p,
                ))
                .child(
                    Switch::new("reset-prefs")
                        .small()
                        .checked(options.preferences)
                        .on_click(cx.listener(|this, checked, _, cx| {
                            if let Some(reset) = &mut this.reset_options {
                                reset.preferences = *checked;
                            }
                            cx.notify();
                        })),
                ),
        )
        .when(options.preferences, |el| {
            el.child(div().text_sm().text_color(p.muted).child(t(
                lang,
                "菜单语言将与 Studio 一致，快捷键恢复为短按 Fn4。",
                "The menu will use Studio’s language. A short press of Fn4 will open it.",
            )))
        })
        .child(div().text_sm().text_color(p.muted).child(t(
            lang,
            "选择「应用到相机」后才会写入机身。",
            "Changes are written only when you select Apply to camera.",
        )))
        .child(
            h_flex()
                .justify_end()
                .gap_2()
                .child(
                    Button::new("cancel-reset")
                        .outline()
                        .label(t(lang, "取消", "Cancel"))
                        .on_click(cx.listener(|this, _, _, cx| {
                            this.reset_options = None;
                            cx.notify();
                        })),
                )
                .child(
                    Button::new("confirm-reset")
                        .primary()
                        .disabled(studio.reset_busy())
                        .label(t(lang, "重置", "Reset"))
                        .on_click(cx.listener(|this, _, window, cx| this.stage_reset(window, cx))),
                ),
        )
}

fn seg_btn(
    id: &'static str,
    label: &'static str,
    active: bool,
    p: StudioPalette,
    on_click: impl Fn(&ClickEvent, &mut Window, &mut App) + 'static,
) -> impl IntoElement {
    div()
        .id(id)
        .px_3()
        .py(px(4.0))
        .rounded(px(4.0))
        .cursor_pointer()
        .text_sm()
        .font_weight(FontWeight::MEDIUM)
        .when(active, |el| el.bg(p.surface).text_color(p.fg))
        .when(!active, |el| {
            el.text_color(p.muted).hover(move |s| s.text_color(p.fg))
        })
        .on_click(on_click)
        .child(label)
}

fn switch_pref_row(
    id: &'static str,
    text: &'static str,
    checked: bool,
    with_bottom_border: bool,
    p: StudioPalette,
    on_click: impl Fn(&bool, &mut Window, &mut App) + 'static,
) -> impl IntoElement {
    row(p)
        .when(!with_bottom_border, |el| el.border_b_0())
        .child(label(text, p))
        .child(Switch::new(id).small().checked(checked).on_click(on_click))
}
