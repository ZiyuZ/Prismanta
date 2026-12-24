use gpui_kit::component::{ActiveTheme, Icon, IconName, Sizable, h_flex, switch::Switch, v_flex};
use gpui_kit::*;

use crate::PrismantaStudio;
use crate::i18n::t;
use crate::motion;
use crate::palette::StudioPalette;
use crate::state::StudioScreen;

pub fn render_welcome_view(
    studio: &PrismantaStudio,
    cx: &mut Context<PrismantaStudio>,
) -> impl IntoElement {
    let p = StudioPalette::for_mode(cx.theme().mode.is_dark());
    let lang = studio.state.lang;
    let skip_next = studio.state.skip_welcome_next;

    div()
        .id("welcome-scroll")
        .size_full()
        .min_w_0()
        .overflow_y_scroll()
        .bg(p.bg)
        .child(
            v_flex()
                .w_full()
                .min_w_0()
                .min_h_full()
                .items_center()
                .justify_center()
                .px_8()
                .py_10()
                .gap_8()
                .child(
                    v_flex()
                        .w_full()
                        .max_w(px(860.0))
                        .min_w_0()
                        .items_center()
                        .gap_2()
                        .child(
                            div()
                                .text_2xl()
                                .font_weight(FontWeight::SEMIBOLD)
                                .text_color(p.fg)
                                .child(t(
                                    lang,
                                    "欢迎使用 Prismanta Studio",
                                    "Welcome to Prismanta Studio",
                                )),
                        ),
                )
                .child(
                    // CSS Grid with GridTemplateMinSize::Zero prevents horizontal overflow on any width
                    div()
                        .w_full()
                        .max_w(px(860.0))
                        .min_w_0()
                        .grid()
                        .grid_cols(3)
                        .gap_4()
                        .child(motion::fade_rise(
                            welcome_card(
                                "welcome-install",
                                IconName::Settings,
                                lang.install_firmware(),
                                p,
                                cx.listener(|this, _, _, cx| {
                                    this.save_prefs(cx);
                                    this.navigate_to(StudioScreen::Install, cx);
                                }),
                            ),
                            "welcome-card-1",
                            180,
                            8.0,
                        ))
                        .child(motion::fade_rise(
                            welcome_card(
                                "welcome-films",
                                IconName::Palette,
                                t(lang, "胶片模拟", "Film simulation"),
                                p,
                                cx.listener(|this, _, _, cx| {
                                    this.save_prefs(cx);
                                    this.navigate_to(StudioScreen::Films, cx);
                                }),
                            ),
                            "welcome-card-2",
                            240,
                            10.0,
                        ))
                        .child(motion::fade_rise(
                            welcome_card(
                                "welcome-home",
                                IconName::LayoutDashboard,
                                t(lang, "设备主页", "Device overview"),
                                p,
                                cx.listener(|this, _, _, cx| {
                                    this.save_prefs(cx);
                                    this.navigate_to(StudioScreen::Home, cx);
                                }),
                            ),
                            "welcome-card-3",
                            300,
                            12.0,
                        )),
                )
                .child(
                    h_flex()
                        .w_full()
                        .max_w(px(860.0))
                        .min_w_0()
                        .pt_4()
                        .border_t_1()
                        .border_color(p.border)
                        .items_center()
                        .justify_between()
                        .gap_4()
                        .child(
                            h_flex()
                                .items_center()
                                .gap_3()
                                .child(
                                    Switch::new("skip-welcome-switch")
                                        .small()
                                        .checked(skip_next)
                                        .on_click(cx.listener(|this, checked: &bool, _, cx| {
                                            this.state.skip_welcome_next = *checked;
                                            this.save_prefs(cx);
                                            cx.notify();
                                        })),
                                )
                                .child(div().text_xs().text_color(p.muted).child(t(
                                    lang,
                                    "下次跳过欢迎页",
                                    "Skip welcome next time",
                                ))),
                        )
                        .child(
                            div()
                                .text_xs()
                                .text_color(p.dim)
                                .child("LUMIX DC-G100D · V1.5"),
                        ),
                ),
        )
}

fn welcome_card(
    id: &'static str,
    icon: IconName,
    title: &'static str,
    p: StudioPalette,
    on_click: impl Fn(&ClickEvent, &mut Window, &mut App) + 'static,
) -> Stateful<Div> {
    v_flex()
        .id(id)
        .w_full()
        .min_w_0()
        .min_h(px(140.0))
        .p_5()
        .rounded(px(10.0))
        .bg(p.surface)
        .border_1()
        .border_color(p.border)
        .cursor_pointer()
        .justify_between()
        .gap_4()
        .hover(move |s| s.bg(p.surface_2).border_color(p.accent))
        .on_click(on_click)
        .child(Icon::new(icon).size(px(24.)).text_color(p.accent))
        .child(
            h_flex()
                .items_center()
                .justify_between()
                .child(
                    div()
                        .text_base()
                        .font_weight(FontWeight::SEMIBOLD)
                        .text_color(p.fg)
                        .child(title),
                )
                .child(Icon::new(IconName::ArrowRight).small().text_color(p.muted)),
        )
}
