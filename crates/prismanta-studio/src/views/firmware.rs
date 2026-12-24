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
use crate::state::{FnShortcut, OsdLanguage, StudioScreen};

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
        .child(
            h_flex()
                .w_full()
                .items_center()
                .justify_between()
                .child(section(t(lang, "固件", "Firmware"), p))
                .child(
                    Button::new("install-wizard")
                        .primary()
                        .small()
                        .disabled(studio.syncing_card)
                        .label(lang.install_firmware())
                        .on_click(cx.listener(|this, _, _, cx| {
                            this.navigate_to(StudioScreen::Install, cx)
                        })),
                ),
        )
        .child(section(t(lang, "机身偏好", "Camera preferences"), p))
        .child(camera_preferences(studio, p, cx));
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
        .text_sm()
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
                                    this.state.prefs.osd_language = language;
                                    this.state.slots_dirty = true;
                                    cx.notify();
                                }),
                            )
                        }),
                    ),
                ),
        )
        .child(
            row(p)
                .child(
                    v_flex()
                        .flex_1()
                        .min_w_0()
                        .gap(px(2.))
                        .child(label(t(lang, "唤起按键", "Menu shortcut"), p))
                        .when(prefs.fn_shortcut == FnShortcut::ClickFn4, |el| {
                            el.child(div().text_size(px(13.)).text_color(p.muted).child(t(
                                lang,
                                "进入工程模式前，将 Fn4 设为 AF/AE LOCK。",
                                "Assign AF/AE LOCK to Fn4 before entering service mode.",
                            )))
                        }),
                )
                .child(
                    segments(p).children(
                        FnShortcut::ALL
                            .into_iter()
                            .zip(["sc-fn4", "sc-fn1", "sc-menu", "sc-disp"])
                            .map(|(key, id)| {
                                seg_btn(
                                    id,
                                    key.label(lang),
                                    prefs.fn_shortcut == key,
                                    p,
                                    cx.listener(move |this, _, _, cx| {
                                        this.state.prefs.fn_shortcut = key;
                                        this.state.slots_dirty = true;
                                        cx.notify();
                                    }),
                                )
                            }),
                    ),
                ),
        )
        .child(switch_pref_row(
            "pref-auto-apply",
            t(lang, "开机保持上次胶片", "Restore last film on boot"),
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
            t(lang, "写卡前自动备份", "Back up before writing to SD"),
            prefs.backup_before_sync,
            false,
            p,
            cx.listener(|this, checked, _, cx| {
                this.state.prefs.backup_before_sync = *checked;
                cx.notify();
            }),
        ))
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
        .text_xs()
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
