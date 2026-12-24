use gpui_kit::component::{
    ActiveTheme, Disableable, Icon, IconName, Sizable,
    button::{Button, ButtonVariants},
    h_flex, v_flex,
};
use gpui_kit::prelude::FluentBuilder;
use gpui_kit::*;

use crate::PrismantaStudio;
use crate::i18n::t;
use crate::palette::StudioPalette;
use crate::preview::HOME_ITEMS;
use crate::state::{OsdLanguage, StudioScreen};
use crate::views::render_sync_feedback_banner;

pub fn render_home_view(
    studio: &PrismantaStudio,
    viewport: Size<Pixels>,
    cx: &mut Context<PrismantaStudio>,
) -> impl IntoElement {
    let p = StudioPalette::for_mode(cx.theme().mode.is_dark());
    let lang = studio.state.lang;
    let usb = studio.card_firmware.is_some() || studio.storage.volume().is_some();
    let connected = usb || (studio.state.sd_card.is_some() && studio.auto_volume.is_none());
    let status = match &studio.state.sd_card {
        _ if usb => t(lang, "USB 存储", "USB storage").to_string(),
        Some(card) if connected => card.label.clone(),
        _ if studio.sd_scan.is_some() => t(lang, "正在扫描…", "Scanning…").to_string(),
        _ => t(lang, "未连接", "Offline").to_string(),
    };
    let prefs = studio.state.prefs;
    let language = match prefs.osd_language {
        OsdLanguage::Chinese => "简体中文",
        OsdLanguage::English => "English",
    };
    let switch = |yes| {
        if yes {
            t(lang, "开", "On")
        } else {
            t(lang, "关", "Off")
        }
    };
    let quick = studio
        .state
        .luts
        .iter()
        .enumerate()
        .filter(|(_, e)| e.in_camera && e.visible());
    let total = studio.state.luts.iter().filter(|e| e.visible()).count();
    let count = quick.clone().count();

    let columns = if viewport.width < px(1100.) {
        3
    } else {
        HOME_ITEMS
    };
    let size = ((f32::from(viewport.height) - 360.) * 0.27).clamp(70., 116.);
    let films = studio
        .state
        .slots
        .iter()
        .take(columns)
        .enumerate()
        .map(|(idx, slot)| {
            let film = &studio.state.film_presets[slot.preset_index];
            tile(p)
                .id(("home-film", idx))
                .on_click(cx.listener(move |this, _, window, cx| {
                    this.select_slot(idx, window, cx);
                    this.navigate_to(StudioScreen::Films, cx);
                }))
                .child(
                    div()
                        .flex_1()
                        .flex()
                        .items_center()
                        .justify_center()
                        .child(super::films::film_canister_icon(film, size)),
                )
                .child(caption(film.name.to_string()))
        });
    let luts = quick.take(columns).enumerate().map(|(pos, (idx, entry))| {
        tile(p)
            .id(("home-lut", idx))
            .on_click(cx.listener(move |this, _, window, cx| {
                this.select_lut(idx, window, cx);
                this.navigate_to(StudioScreen::Luts, cx);
            }))
            .child(
                div()
                    .relative()
                    .w_full()
                    .flex_1()
                    .min_h_0()
                    .bg(p.surface_2)
                    .rounded(px(8.))
                    .overflow_hidden()
                    .when_some(studio.home_previews.images.get(pos), |el, image| {
                        el.child(
                            img(image.clone())
                                .absolute()
                                .size_full()
                                .rounded(px(8.))
                                .object_fit(ObjectFit::Cover),
                        )
                    }),
            )
            .child(caption(entry.name.clone()))
    });
    let library = v_flex()
        .flex_1()
        .min_w_0()
        .gap_4()
        .child(
            section(
                "home-films",
                StudioScreen::Films,
                t(lang, "胶片模拟", "Film simulations"),
                studio.state.slots.len().to_string(),
                p,
                cx,
            )
            .flex_1()
            .min_h(px(size + 100.))
            .child(strip(columns).children(films)),
        )
        .child(
            section(
                "home-luts",
                StudioScreen::Luts,
                t(lang, "快捷 LUT", "Quick LUTs"),
                format!("{count} / {total}"),
                p,
                cx,
            )
            .flex_1()
            .min_h(px(172.))
            .when(count > 0, |el| el.child(strip(columns).children(luts)))
            .when(count == 0, |el| {
                el.child(
                    h_flex().flex_1().justify_center().items_center().child(
                        Button::new("home-add-lut")
                            .outline()
                            .label(t(lang, "选择快捷 LUT", "Choose quick LUTs"))
                            .on_click(cx.listener(|this, _, _, cx| {
                                this.navigate_to(StudioScreen::Luts, cx)
                            })),
                    ),
                )
            }),
        )
        .child(
            section(
                "home-prefs",
                StudioScreen::Firmware,
                t(lang, "机身偏好", "Camera preferences"),
                String::new(),
                p,
                cx,
            )
            .child(
                h_flex().w_full().items_center().pt_1().pb_1().children(
                    [
                        (
                            t(lang, "唤起按键", "Shortcut"),
                            crate::state::shortcut_label(prefs.fn_shortcut, lang),
                        ),
                        (t(lang, "菜单语言", "Menu language"), language.to_string()),
                        (
                            t(lang, "半按快门退出", "Half-press to exit"),
                            switch(prefs.half_shutter_exit).into(),
                        ),
                    ]
                    .into_iter()
                    .enumerate()
                    .map(|(idx, (label, value))| {
                        v_flex()
                            .flex_1()
                            .gap_1()
                            .when(idx != 0, |el| el.border_l_1().border_color(p.border).pl_5())
                            .child(div().text_sm().text_color(p.muted).child(label))
                            .child(
                                div()
                                    .text_base()
                                    .font_weight(FontWeight::MEDIUM)
                                    .child(value),
                            )
                    }),
                ),
            ),
        );
    let dark = cx.theme().mode.is_dark();
    let surface = linear_gradient(
        160.,
        linear_color_stop(if dark { rgb(0x383b41) } else { rgb(0xf9f9f8) }, 0.),
        linear_color_stop(if dark { rgb(0x202126) } else { rgb(0xe7e8ea) }, 1.),
    );
    let device = v_flex()
        .w(relative(0.37))
        .min_w(px(326.))
        .flex_none()
        .rounded(px(14.))
        .bg(p.surface)
        .border_1()
        .border_color(p.border)
        .overflow_hidden()
        .child(
            v_flex()
                .flex_1()
                .min_h(px(247.))
                .w_full()
                .rounded_tl(px(13.))
                .rounded_tr(px(13.))
                .bg(surface)
                .p_5()
                .gap_3()
                .child(
                    h_flex()
                        .items_center()
                        .gap_2()
                        .text_sm()
                        .text_color(if connected {
                            p.green
                        } else if dark {
                            rgb(0xc0c1c6)
                        } else {
                            p.muted
                        })
                        .child(div().size(px(7.)).rounded_full().bg(if connected {
                            p.green
                        } else {
                            p.dim
                        }))
                        .child(status),
                )
                .child(
                    div()
                        .text_2xl()
                        .font_weight(FontWeight::SEMIBOLD)
                        .child(studio.state.camera_display_name()),
                )
                .child(
                    div().w_full().flex_1().relative().min_h_0().child(
                        img(ImageSource::Render(studio.g100d_hero.clone()))
                            .absolute()
                            .size_full()
                            .object_fit(ObjectFit::Contain),
                    ),
                ),
        )
        .child(
            v_flex()
                .w_full()
                .p_5()
                .gap_4()
                .child(
                    v_flex()
                        .w_full()
                        .gap_3()
                        .child(info(
                            t(lang, "原厂固件", "Stock firmware"),
                            studio.state.firmware_version,
                            p,
                        ))
                        .child(info(
                            t(lang, "启动模式", "Boot mode"),
                            studio.state.boot_mode.label(lang),
                            p,
                        ))
                        .when_some(studio.local_firmware.as_ref(), |el, v| {
                            el.child(info(
                                t(lang, "本地固件", "Local firmware"),
                                format!("Prismanta v{v}"),
                                p,
                            ))
                        })
                        .when_some(studio.card_firmware.as_ref(), |el, card| {
                            use prismanta_flash::install::CardFirmware;
                            let value = match card {
                                CardFirmware::Version(v) if studio.update_pending => {
                                    format!("v{v} · {}", t(lang, "待加载", "Pending reload"))
                                }
                                CardFirmware::Version(v) => format!("Prismanta v{v}"),
                                CardFirmware::Unversioned => {
                                    t(lang, "版本未知", "Unknown version").into()
                                }
                                CardFirmware::ActivationRequired => {
                                    t(lang, "待激活", "Activation required").into()
                                }
                                CardFirmware::Missing => {
                                    t(lang, "未找到固件", "No firmware").into()
                                }
                                CardFirmware::Unreadable => {
                                    t(lang, "无法读取", "Unreadable").into()
                                }
                            };
                            el.child(info(t(lang, "机内 SD 卡", "Camera SD card"), value, p))
                        })
                        .when_some(studio.last_boot.as_ref(), |el, boot| {
                            el.child(
                                div()
                                    .text_sm()
                                    .text_color(p.muted)
                                    .child(super::firmware::boot_label(lang, boot)),
                            )
                        }),
                )
                .child(
                    v_flex()
                        .w_full()
                        .gap_2()
                        .child(
                            Button::new("home-usb-sync")
                                .w_full()
                                .primary()
                                .disabled(studio.syncing_card || studio.storage.active())
                                .label(t(lang, "同步资源", "Sync library"))
                                .on_click(
                                    cx.listener(|this, _, _, cx| this.sync_usb_resources(cx)),
                                ),
                        )
                        .child(
                            h_flex()
                                .w_full()
                                .gap_2()
                                .child(
                                    Button::new("home-rescan-sd")
                                        .flex_1()
                                        .ghost()
                                        .disabled(
                                            studio.sd_scan.is_some() || studio.storage.active(),
                                        )
                                        .label(t(lang, "重新扫描", "Rescan"))
                                        .on_click(cx.listener(|this, _, _, cx| {
                                            this.start_sd_scan(true, cx)
                                        })),
                                )
                                .child(
                                    Button::new("home-pick-sd")
                                        .flex_1()
                                        .ghost()
                                        .disabled(studio.storage.active())
                                        .label(t(lang, "选择 SD 卡", "Select SD card"))
                                        .on_click(cx.listener(|this, _, _, cx| {
                                            this.choose_sd_card_dialog(cx)
                                        })),
                                ),
                        ),
                ),
        );
    let feedback = render_sync_feedback_banner(studio, cx);
    div()
        .id("home-scroll")
        .size_full()
        .overflow_y_scroll()
        .bg(p.bg)
        .child(
            v_flex()
                .w_full()
                .min_h_full()
                .p_5()
                .gap_4()
                .when(!studio.storage.active(), |el| el.children(feedback))
                .when(studio.storage.active(), |el| {
                    el.child(super::firmware::sync_panel(studio, cx))
                })
                .child(
                    h_flex()
                        .w_full()
                        .flex_1()
                        .min_h(px(540.))
                        .items_stretch()
                        .gap_4()
                        .child(device)
                        .child(library),
                ),
        )
}

fn section(
    id: &'static str,
    screen: StudioScreen,
    title: &'static str,
    count: String,
    p: StudioPalette,
    cx: &Context<PrismantaStudio>,
) -> Div {
    v_flex()
        .min_w_0()
        .px_5()
        .py_4()
        .gap_3()
        .rounded(px(14.))
        .bg(p.surface)
        .border_1()
        .border_color(p.border)
        .child(
            h_flex()
                .id(id)
                .w_full()
                .items_center()
                .gap_2()
                .cursor_pointer()
                .hover(move |s| s.text_color(p.accent))
                .on_click(cx.listener(move |this, _, _, cx| this.navigate_to(screen, cx)))
                .child(
                    div()
                        .text_lg()
                        .font_weight(FontWeight::SEMIBOLD)
                        .child(title),
                )
                .child(div().flex_1().text_sm().text_color(p.muted).child(count))
                .child(Icon::new(IconName::ArrowRight).small().text_color(p.muted)),
        )
}

fn tile(p: StudioPalette) -> Div {
    v_flex()
        .h_full()
        .min_w_0()
        .gap_2()
        .items_center()
        .cursor_pointer()
        .hover(move |s| s.text_color(p.accent))
}

fn strip(columns: usize) -> Div {
    div()
        .w_full()
        .flex_1()
        .min_h_0()
        .grid()
        .grid_cols(columns as u16)
        .grid_rows(1)
        .gap_3()
}

fn caption(text: String) -> Div {
    div()
        .w_full()
        .text_center()
        .text_sm()
        .truncate()
        .child(text)
}

fn info(label: &'static str, value: impl IntoElement, p: StudioPalette) -> Div {
    h_flex()
        .w_full()
        .items_center()
        .justify_between()
        .gap_2()
        .text_sm()
        .child(div().text_color(p.muted).child(label))
        .child(div().font_weight(FontWeight::MEDIUM).child(value))
}
