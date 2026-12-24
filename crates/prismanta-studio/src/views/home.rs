use gpui_kit::component::{
    ActiveTheme, Disableable, Sizable,
    button::{Button, ButtonVariants},
    h_flex, v_flex,
};
use gpui_kit::prelude::FluentBuilder;
use gpui_kit::*;

use crate::PrismantaStudio;
use crate::i18n::t;
use crate::palette::StudioPalette;
use crate::state::{OsdLanguage, StudioScreen};
use crate::views::render_sync_feedback_banner;

pub fn render_home_view(
    studio: &PrismantaStudio,
    cx: &mut Context<PrismantaStudio>,
) -> impl IntoElement {
    let p = StudioPalette::for_mode(cx.theme().mode.is_dark());
    let lang = studio.state.lang;
    let connected = studio.state.sd_card.is_some();
    let used_slots = studio.state.used_slot_count();
    let synced_luts = studio.state.synced_lut_count();
    let total_luts = studio.state.luts.len();
    let hero_image = studio.g100d_hero.clone();

    let mut slot_tiles = Vec::with_capacity(12);
    for idx in 0..12 {
        let slot = &studio.state.slots[idx];
        let film = slot.film_id.and_then(|id| studio.state.find_film(id));
        let number = slot.number;
        let is_filled = film.is_some();

        slot_tiles.push(
            v_flex()
                .id(("home-slot-tile", idx))
                .w_full()
                .min_w_0()
                .p(px(9.0))
                .rounded(px(7.0))
                .border_1()
                .cursor_pointer()
                .gap(px(5.0))
                .when(is_filled, |el| {
                    el.bg(p.surface_2)
                        .border_color(p.border_hi)
                        .hover(move |s| s.border_color(p.accent))
                })
                .when(!is_filled, |el| {
                    el.bg(p.bg)
                        .border_color(p.border)
                        .hover(move |s| s.border_color(p.border_hi))
                })
                .on_click(cx.listener(move |this, _, window, cx| {
                    this.select_slot(idx, window, cx);
                    this.navigate_to(StudioScreen::Films, cx);
                }))
                .child(
                    h_flex()
                        .w_full()
                        .h(px(29.0))
                        .items_center()
                        .justify_between()
                        .child(
                            div()
                                .text_size(px(13.))
                                .font_weight(if is_filled {
                                    FontWeight::MEDIUM
                                } else {
                                    FontWeight::NORMAL
                                })
                                .text_color(if is_filled { p.muted } else { p.dim })
                                .child(format!("{:02}", number)),
                        )
                        .when_some(film, |el, f| {
                            el.child(super::films::film_canister_icon(f, 29.0))
                        })
                        .when(slot.modified, |el| {
                            el.child(div().size(px(5.0)).rounded_full().bg(p.accent))
                        }),
                )
                .child(
                    div()
                        .w_full()
                        .min_w_0()
                        .text_size(px(13.))
                        .font_weight(if is_filled {
                            FontWeight::MEDIUM
                        } else {
                            FontWeight::NORMAL
                        })
                        .text_color(if is_filled { p.fg } else { p.dim })
                        .truncate()
                        .child(film.map_or("", |f| f.name)),
                ),
        );
    }

    let lang_label = match studio.state.prefs.osd_language {
        OsdLanguage::Chinese => "简体中文",
        OsdLanguage::English => "English",
    };
    let shortcut_label = studio.state.prefs.fn_shortcut.label(lang);
    let sd_badge_text = match &studio.state.sd_card {
        Some(card) => format!("● {}", card.label),
        None if studio.sd_scan.is_some() => t(lang, "正在扫描…", "Scanning…").to_string(),
        None => t(lang, "未选择存储位置", "No storage selected").to_string(),
    };
    let feedback_banner = render_sync_feedback_banner(studio, cx);

    div()
        .id("home-scroll")
        .size_full()
        .min_w_0()
        .overflow_y_scroll()
        .bg(p.bg)
        .child(
            div()
                .w_full()
                .min_w_0()
                .p_6()
                .flex()
                .justify_center()
                .child(
                    v_flex()
                        .w_full()
                        .max_w(px(1020.0))
                        .min_w_0()
                        .gap_5()
                        .when(!studio.storage.active(), |el| el.children(feedback_banner))
                        .when(studio.storage.active(), |el| {
                            el.child(super::firmware::sync_panel(studio, cx))
                        })
                        .child(
                            // Hardware Driver Hero Card with studio-lit LUMIX G100D product render
                            h_flex()
                                .w_full()
                                .min_w_0()
                                .p_5()
                                .rounded(px(12.0))
                                .bg(p.surface)
                                .border_1()
                                .border_color(p.border)
                                .items_center()
                                .gap_6()
                                .child(
                                    div()
                                        .w(px(260.0))
                                        .h(px(184.0))
                                        .flex_none()
                                        .flex()
                                        .items_center()
                                        .justify_center()
                                        .child(
                                            img(ImageSource::Render(hero_image))
                                                .size_full()
                                                .object_fit(ObjectFit::Contain),
                                        ),
                                )
                                .child(
                                    v_flex()
                                        .flex_1()
                                        .min_w_0()
                                        .gap_4()
                                        .child(
                                            h_flex()
                                                .w_full()
                                                .min_w_0()
                                                .items_center()
                                                .justify_between()
                                                .gap_3()
                                                .child(
                                                    div()
                                                        .text_xl()
                                                        .font_weight(FontWeight::SEMIBOLD)
                                                        .text_color(p.fg)
                                                        .child(studio.state.camera_display_name()),
                                                )
                                                .child(
                                                    div()
                                                        .flex_none()
                                                        .px(px(10.0))
                                                        .py(px(4.0))
                                                        .rounded(px(6.0))
                                                        .bg(if connected {
                                                            p.green_soft
                                                        } else {
                                                            p.surface_2
                                                        })
                                                        .text_size(px(13.))
                                                        .font_weight(FontWeight::MEDIUM)
                                                        .text_color(if connected {
                                                            p.green
                                                        } else {
                                                            p.muted
                                                        })
                                                        .child(sd_badge_text),
                                                ),
                                        )
                                        .child(
                                            div()
                                                .w_full()
                                                .min_w_0()
                                                .grid()
                                                .grid_cols(4)
                                                .gap_2()
                                                .child(telemetry_box(
                                                    t(lang, "固件版本", "Firmware"),
                                                    studio.state.firmware_version.to_string(),
                                                    p,
                                                ))
                                                .child(telemetry_box(
                                                    t(lang, "启动模式", "Boot Mode"),
                                                    studio.state.boot_mode.label(lang).to_string(),
                                                    p,
                                                ))
                                                .child(telemetry_box(
                                                    t(lang, "胶片槽位", "Film Slots"),
                                                    format!("{used_slots} / 12"),
                                                    p,
                                                ))
                                                .child(telemetry_box(
                                                    t(lang, "快捷 LUT", "Quick LUTs"),
                                                    format!("{synced_luts} / {total_luts}"),
                                                    p,
                                                )),
                                        )
                                        .when_some(studio.state.sd_card.as_ref(), |el, card| {
                                            el.child(
                                                h_flex()
                                                    .items_center()
                                                    .flex_wrap()
                                                    .gap_2()
                                                    .child(sd_file_pill(
                                                        "G100DLDR.BIN",
                                                        card.has_loader,
                                                        p,
                                                    ))
                                                    .child(sd_file_pill(
                                                        t(lang, "资源库", "Library"),
                                                        card.has_luts,
                                                        p,
                                                    ))
                                                    .child(sd_file_pill(
                                                        t(lang, "槽位", "Slots"),
                                                        card.has_cfg,
                                                        p,
                                                    )),
                                            )
                                        })
                                        .child(
                                            h_flex()
                                                .items_center()
                                                .gap_2()
                                                .flex_wrap()
                                                .child(
                                                    Button::new("home-usb-sync")
                                                        .primary()
                                                        .small()
                                                        .disabled(
                                                            studio.syncing_card
                                                                || studio.storage.active(),
                                                        )
                                                        .label(t(lang, "同步资源", "Sync library"))
                                                        .on_click(cx.listener(|this, _, _, cx| {
                                                            this.sync_usb_resources(cx)
                                                        })),
                                                )
                                                .child(
                                                    Button::new("home-rescan-sd")
                                                        .ghost()
                                                        .small()
                                                        .disabled(
                                                            studio.sd_scan.is_some()
                                                                || studio.storage.active(),
                                                        )
                                                        .label(t(lang, "重新扫描", "Rescan"))
                                                        .on_click(cx.listener(|this, _, _, cx| {
                                                            this.start_sd_scan(true, cx);
                                                        })),
                                                )
                                                .child(
                                                    Button::new("home-pick-sd")
                                                        .disabled(studio.storage.active())
                                                        .outline()
                                                        .small()
                                                        .label(t(lang, "选择 SD 卡", "Select SD"))
                                                        .on_click(cx.listener(|this, _, _, cx| {
                                                            this.choose_sd_card_dialog(cx);
                                                        })),
                                                ),
                                        ),
                                ),
                        )
                        .child(
                            h_flex()
                                .w_full()
                                .min_w_0()
                                .items_start()
                                .gap_4()
                                .child(
                                    v_flex()
                                        .flex_1()
                                        .min_w_0()
                                        .p_5()
                                        .rounded(px(10.0))
                                        .bg(p.surface)
                                        .border_1()
                                        .border_color(p.border)
                                        .gap_3()
                                        .child(
                                            h_flex()
                                                .items_center()
                                                .justify_between()
                                                .child(
                                                    div()
                                                        .text_sm()
                                                        .font_weight(FontWeight::SEMIBOLD)
                                                        .text_color(p.fg)
                                                        .child(t(lang, "胶片槽位", "Film Slots")),
                                                )
                                                .child(
                                                    Button::new("home-edit-all-slots")
                                                        .ghost()
                                                        .xsmall()
                                                        .label(t(lang, "管理 →", "Edit →"))
                                                        .on_click(cx.listener(|this, _, _, cx| {
                                                            this.navigate_to(
                                                                StudioScreen::Films,
                                                                cx,
                                                            );
                                                        })),
                                                ),
                                        )
                                        .child(
                                            div()
                                                .w_full()
                                                .min_w_0()
                                                .grid()
                                                .grid_cols(4)
                                                .gap_2()
                                                .children(slot_tiles),
                                        ),
                                )
                                .child(
                                    v_flex()
                                        .w(px(300.0))
                                        .flex_none()
                                        .p_5()
                                        .rounded(px(10.0))
                                        .bg(p.surface)
                                        .border_1()
                                        .border_color(p.border)
                                        .gap_3()
                                        .child(
                                            h_flex()
                                                .items_center()
                                                .justify_between()
                                                .child(
                                                    div()
                                                        .text_sm()
                                                        .font_weight(FontWeight::SEMIBOLD)
                                                        .text_color(p.fg)
                                                        .child(t(lang, "机身偏好", "Camera Prefs")),
                                                )
                                                .child(
                                                    Button::new("home-more-prefs")
                                                        .ghost()
                                                        .xsmall()
                                                        .label(t(lang, "修改 →", "Edit →"))
                                                        .on_click(cx.listener(|this, _, _, cx| {
                                                            this.navigate_to(
                                                                StudioScreen::Firmware,
                                                                cx,
                                                            );
                                                        })),
                                                ),
                                        )
                                        .child(quick_info_row(
                                            t(lang, "菜单语言", "OSD Language"),
                                            lang_label,
                                            p.fg,
                                            p,
                                        ))
                                        .child(quick_info_row(
                                            t(lang, "唤起按键", "Trigger"),
                                            shortcut_label,
                                            p.fg,
                                            p,
                                        ))
                                        .child(quick_info_row(
                                            t(lang, "半按快门退出", "Half-Shutter Exit"),
                                            if studio.state.prefs.half_shutter_exit {
                                                t(lang, "开", "On")
                                            } else {
                                                t(lang, "关", "Off")
                                            },
                                            if studio.state.prefs.half_shutter_exit {
                                                p.green
                                            } else {
                                                p.muted
                                            },
                                            p,
                                        ))
                                        .child(quick_info_row(
                                            t(lang, "自动备份", "Auto Backup"),
                                            if studio.state.prefs.backup_before_sync {
                                                t(lang, "开", "On")
                                            } else {
                                                t(lang, "关", "Off")
                                            },
                                            if studio.state.prefs.backup_before_sync {
                                                p.green
                                            } else {
                                                p.muted
                                            },
                                            p,
                                        )),
                                ),
                        ),
                ),
        )
}

fn telemetry_box(label: &'static str, value: String, p: StudioPalette) -> impl IntoElement {
    v_flex()
        .w_full()
        .min_w_0()
        .px_3()
        .py_2()
        .rounded(px(7.0))
        .bg(p.surface_2)
        .border_1()
        .border_color(p.border)
        .gap(px(2.0))
        .child(div().text_size(px(13.)).text_color(p.muted).child(label))
        .child(
            div()
                .text_size(px(13.))
                .font_weight(FontWeight::SEMIBOLD)
                .text_color(p.fg)
                .child(value),
        )
}

fn sd_file_pill(name: &'static str, present: bool, p: StudioPalette) -> impl IntoElement {
    h_flex()
        .px(px(8.0))
        .py(px(3.0))
        .rounded(px(5.0))
        .bg(p.surface_2)
        .border_1()
        .border_color(p.border)
        .items_center()
        .gap(px(6.0))
        .child(
            div()
                .size(px(6.0))
                .rounded_full()
                .bg(if present { p.green } else { p.dim }),
        )
        .child(
            div()
                .text_size(px(13.))
                .font_weight(FontWeight::MEDIUM)
                .text_color(if present { p.fg } else { p.muted })
                .child(name),
        )
}

fn quick_info_row(
    label: &'static str,
    value: &'static str,
    val_color: Rgba,
    p: StudioPalette,
) -> impl IntoElement {
    h_flex()
        .w_full()
        .min_w_0()
        .px_3()
        .py(px(9.0))
        .rounded(px(7.0))
        .bg(p.surface_2)
        .border_1()
        .border_color(p.border)
        .items_center()
        .justify_between()
        .gap_2()
        .child(div().text_size(px(13.)).text_color(p.muted).child(label))
        .child(
            div()
                .text_size(px(13.))
                .font_weight(FontWeight::MEDIUM)
                .text_color(val_color)
                .child(value),
        )
}
