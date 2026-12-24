use std::time::Duration;

use gpui_kit::component::{
    ActiveTheme, Disableable, Icon, IconName, Sizable, Theme, ThemeMode, TitleBar,
    button::{Button, ButtonVariants},
    h_flex,
    tooltip::Tooltip,
};
use gpui_kit::prelude::FluentBuilder;
use gpui_kit::*;

use crate::PrismantaStudio;
use crate::i18n::t;
use crate::palette::StudioPalette;
use crate::state::StudioScreen;

pub fn render_titlebar(
    studio: &PrismantaStudio,
    cx: &mut Context<PrismantaStudio>,
) -> impl IntoElement {
    let is_dark = cx.theme().mode.is_dark();
    let p = StudioPalette::for_mode(is_dark);
    let lang = studio.state.lang;
    let screen = studio.state.screen;
    let slots_dirty = studio.state.slots_dirty;
    let luts_dirty = studio.state.luts_dirty;

    let show_navigation = !matches!(screen, StudioScreen::Welcome | StudioScreen::Install);
    let inspecting_firmware = studio.firmware_watch.is_some() || studio.card_firmware.is_some();
    let versions = crate::views::firmware::version_label(
        lang,
        studio.local_firmware.as_deref(),
        studio.card_firmware.as_ref(),
    );
    let (status_text, connected) = if studio.storage.volume().is_some()
        || (inspecting_firmware && studio.card_firmware.is_some())
    {
        (t(lang, "USB 存储", "USB storage"), true)
    } else if studio.state.sd_card.is_some()
        && (!inspecting_firmware || studio.auto_volume.is_none())
    {
        (t(lang, "已选目录", "Folder selected"), true)
    } else if studio.sd_scan.is_some() || studio.storage.active() {
        (t(lang, "正在扫描…", "Scanning…"), false)
    } else {
        (t(lang, "未连接", "Offline"), false)
    };
    let tooltip_text = if let Some(card) = &studio.state.sd_card
        && !inspecting_firmware
    {
        card.root.display().to_string()
    } else {
        t(lang, "查看设备主页", "View devices").to_string()
    };

    let tooltip_text = match studio.last_boot.as_ref() {
        Some(boot) => format!(
            "{tooltip_text}\n{}",
            crate::views::firmware::boot_label(lang, boot)
        ),
        None => tooltip_text,
    };

    TitleBar::new().h(px(42.0)).bg(p.surface).child(
        h_flex()
            .w_full()
            .h_full()
            .min_w_0()
            .items_center()
            .justify_between()
            .pr_2()
            .child(
                // Left: Real Prismanta symbol + fixed-weight nav tabs (no width shift on selection)
                h_flex()
                    .h_full()
                    .min_w_0()
                    .items_center()
                    .gap_6()
                    .child(
                        h_flex()
                            .items_center()
                            .gap_2()
                            .id("studio-brand")
                            .when(show_navigation, |el| {
                                el.cursor_pointer()
                                    .tooltip(move |window, cx| {
                                        Tooltip::new(t(lang, "欢迎页", "Welcome")).build(window, cx)
                                    })
                                    .on_mouse_down(MouseButton::Left, |_, _, cx| {
                                        cx.stop_propagation()
                                    })
                                    .on_click(cx.listener(|this, _, _, cx| {
                                        this.navigate_to(StudioScreen::Welcome, cx)
                                    }))
                            })
                            .child(img("icons/studio.png").size(px(24.0)))
                            .child(
                                div()
                                    .text_sm()
                                    .font_weight(FontWeight::SEMIBOLD)
                                    .text_color(p.fg)
                                    .child("Prismanta"),
                            ),
                    )
                    .when(show_navigation, |el| {
                        el.child(
                            h_flex()
                                .h_full()
                                .items_center()
                                .gap_5()
                                .on_mouse_down(MouseButton::Left, |_, _, cx| cx.stop_propagation())
                                .child(nav_item(
                                    "nav-home",
                                    t(lang, "设备主页", "Device").to_string(),
                                    screen == StudioScreen::Home,
                                    false,
                                    p,
                                    cx.listener(|this, _, _, cx| {
                                        this.navigate_to(StudioScreen::Home, cx);
                                    }),
                                ))
                                .child(nav_item(
                                    "nav-films",
                                    t(lang, "胶片模拟", "Films").into(),
                                    screen == StudioScreen::Films,
                                    slots_dirty,
                                    p,
                                    cx.listener(|this, _, _, cx| {
                                        this.navigate_to(StudioScreen::Films, cx);
                                    }),
                                ))
                                .child(nav_item(
                                    "nav-luts",
                                    t(lang, "LUT 库", "LUTs").into(),
                                    screen == StudioScreen::Luts,
                                    luts_dirty,
                                    p,
                                    cx.listener(|this, _, _, cx| {
                                        this.navigate_to(StudioScreen::Luts, cx);
                                    }),
                                ))
                                .child(nav_item(
                                    "nav-firmware",
                                    t(lang, "偏好", "Preferences").to_string(),
                                    matches!(screen, StudioScreen::Firmware),
                                    studio.updates.studio.is_some(),
                                    p,
                                    cx.listener(|this, _, _, cx| {
                                        this.navigate_to(StudioScreen::Firmware, cx);
                                    }),
                                )),
                        )
                    }),
            )
            .child(
                // Keep device actions outside the wizard's own navigation.
                h_flex()
                    .items_center()
                    .gap_2()
                    .flex_none()
                    .on_mouse_down(MouseButton::Left, |_, _, cx| cx.stop_propagation())
                    .when(show_navigation, |el| {
                        el.child(
                            div()
                                .id("camera-status-indicator")
                                .h(px(26.0))
                                .px_2()
                                .rounded(px(6.0))
                                .cursor_pointer()
                                .hover(move |s| s.bg(p.hover))
                                .flex()
                                .items_center()
                                .gap(px(6.0))
                                .text_size(px(13.))
                                .text_color(if connected { p.fg } else { p.muted })
                                .tooltip(move |window, cx| {
                                    Tooltip::new(tooltip_text.clone()).build(window, cx)
                                })
                                .on_click(cx.listener(move |this, _, _, cx| {
                                    this.navigate_to(StudioScreen::Home, cx);
                                }))
                                .child(div().size(px(6.0)).rounded_full().bg(if connected {
                                    p.green
                                } else {
                                    p.dim
                                }))
                                .child(status_text),
                        )
                        .when(studio.state.has_edits(), |el| {
                            el.child(
                                Button::new("apply-to-camera")
                                    .primary()
                                    .small()
                                    .disabled(studio.syncing_card || studio.storage.active())
                                    .label(t(lang, "应用到相机", "Apply to camera"))
                                    .tooltip(t(lang, "有尚未应用的修改", "Pending changes"))
                                    .on_click(
                                        cx.listener(|this, _, _, cx| this.perform_sd_sync(cx)),
                                    ),
                            )
                        })
                        .child(
                            Button::new("install-wizard")
                                .outline()
                                .small()
                                .disabled(studio.syncing_card || studio.storage.active())
                                .label(studio.firmware_action())
                                .tooltip(if versions.is_empty() {
                                    lang.install_firmware().to_string()
                                } else {
                                    versions
                                })
                                .on_click(cx.listener(|this, _, _, cx| {
                                    this.navigate_to(StudioScreen::Install, cx)
                                })),
                        )
                    })
                    .child(
                        Button::new("lang-toggle")
                            .ghost()
                            .xsmall()
                            .label(lang.toggle_label())
                            .tooltip(lang.toggle_tooltip())
                            .on_click(cx.listener(|this, _, window, cx| {
                                this.state.set_ui_language(this.state.lang.toggle());
                                this.queue_simulator_update(cx);
                                let placeholder =
                                    t(this.state.lang, "搜索 LUT...", "Search LUTs...");
                                this.lut_search_input
                                    .update(cx, |s, cx| s.set_placeholder(placeholder, window, cx));
                                this.save_prefs(cx);
                                cx.notify();
                            })),
                    )
                    .child(
                        Button::new("theme-toggle")
                            .ghost()
                            .small()
                            .icon(Icon::new(if is_dark {
                                IconName::Sun
                            } else {
                                IconName::Moon
                            }))
                            .tooltip(if is_dark {
                                t(lang, "浅色模式", "Light Mode")
                            } else {
                                t(lang, "深色模式", "Dark Mode")
                            })
                            .on_click(cx.listener(|this, _, window, cx| {
                                let next = if cx.theme().mode.is_dark() {
                                    ThemeMode::Light
                                } else {
                                    ThemeMode::Dark
                                };
                                Theme::change(next, Some(window), cx);
                                crate::configure_crisp_ui_font(cx);
                                this.save_prefs(cx);
                                cx.notify();
                            })),
                    ),
            ),
    )
}

fn nav_item(
    id: &'static str,
    label: String,
    active: bool,
    dirty: bool,
    p: StudioPalette,
    on_click: impl Fn(&ClickEvent, &mut Window, &mut App) + 'static,
) -> impl IntoElement {
    h_flex()
        .id(id)
        .h_full()
        .px(px(2.0))
        .relative()
        .cursor_pointer()
        .items_center()
        .gap(px(5.0))
        .text_size(px(14.))
        // Keep font weight constant so selecting a tab never shifts sibling layout!
        .font_weight(FontWeight::MEDIUM)
        .text_color(if active { p.fg } else { p.muted })
        .hover(move |s| s.text_color(p.fg))
        .on_click(on_click)
        .child(label)
        .when(dirty, |el| {
            el.child(div().size(px(6.0)).rounded_full().bg(p.accent))
        })
        .when(active, |el| {
            el.child(
                div()
                    .absolute()
                    .left_0()
                    .right_0()
                    .bottom_0()
                    .h(px(2.0))
                    .bg(p.accent)
                    .with_animation(
                        ElementId::Name(format!("nav-ind-{id}").into()),
                        Animation::new(Duration::from_millis(180)).with_easing(ease_out_quint()),
                        |bar, delta| bar.opacity(delta),
                    ),
            )
        })
}
