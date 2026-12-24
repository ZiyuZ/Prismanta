use std::ops::Range;

use gpui_kit::component::{
    ActiveTheme, Icon, IconName, Sizable,
    button::{Button, ButtonVariants},
    h_flex,
    input::Input,
    tooltip::Tooltip,
    v_flex,
};
use gpui_kit::prelude::FluentBuilder;
use gpui_kit::*;
use prismanta_lut::LutInputBase;

use super::{editor_preview, films::tweak_slider_col, render_sync_feedback_banner};
use crate::PrismantaStudio;
use crate::i18n::t;
use crate::palette::StudioPalette;
use crate::state::{LutGroupFilter, LutSource, input_base_label, lut_group_name};

#[derive(Clone)]
struct LutDrag {
    from: usize,
    name: String,
}
impl Render for LutDrag {
    fn render(&mut self, _: &mut Window, cx: &mut Context<Self>) -> impl IntoElement {
        let p = StudioPalette::for_mode(cx.theme().mode.is_dark());
        div()
            .w(px(206.))
            .px_3()
            .py_2()
            .rounded(px(7.))
            .shadow_md()
            .bg(p.surface)
            .border_1()
            .border_color(p.accent)
            .text_sm()
            .text_color(p.fg)
            .truncate()
            .child(self.name.clone())
    }
}

fn drag_grip(p: StudioPalette) -> Div {
    v_flex().flex_none().gap(px(3.)).children((0..3).map(|_| {
        h_flex()
            .gap(px(3.))
            .children((0..2).map(|_| div().size(px(2.)).rounded_full().bg(p.dim)))
    }))
}

fn toggle(studio: &mut PrismantaStudio, idx: usize, cx: &mut Context<PrismantaStudio>) {
    if let Some(entry) = studio.state.luts.get_mut(idx) {
        entry.in_camera = !entry.in_camera;
        studio.state.luts_dirty = true;
        studio.queue_simulator_update(cx);
        cx.notify();
    }
}

// Both lists hold only indices. In particular, selecting a large .cube must
// never clone the table or allocate hundreds of switches on every frame.
fn library(
    studio: &PrismantaStudio,
    indices: Vec<usize>,
    rail: bool,
    cols: usize,
    cx: &mut Context<PrismantaStudio>,
) -> AnyElement {
    let lang = studio.state.lang;
    let p = StudioPalette::for_mode(cx.theme().mode.is_dark());
    if indices.is_empty() {
        return div()
            .flex_1()
            .p_4()
            .text_sm()
            .text_color(p.muted)
            .child(if rail {
                t(lang, "暂无快捷 LUT", "No quick LUTs")
            } else {
                t(lang, "无匹配 LUT", "No matching LUTs")
            })
            .into_any_element();
    }
    let (id, scroll) = if rail {
        ("enabled-list", &studio.enabled_scroll)
    } else {
        ("lut-grid", &studio.lut_scroll)
    };
    uniform_list(
        id,
        indices.len().div_ceil(cols),
        cx.processor(move |this, range: Range<usize>, _, cx| {
            range
                .map(|row| {
                    let start = row * cols;
                    let end = (start + cols).min(indices.len());
                    div()
                        .w_full()
                        .h(px(if rail { 46. } else { 52. }))
                        .pb(px(6.))
                        .grid()
                        .grid_cols(cols as u16)
                        .gap_2()
                        .children(indices[start..end].iter().map(|&idx| {
                            let entry = &this.state.luts[idx];
                            let active = idx == this.state.selected_lut_idx;
                            let enabled = entry.in_camera;
                            let group = lut_group_name(entry.group, lang);
                            h_flex()
                                .id((id, idx))
                                .tooltip({
                                    let tip = if rail {
                                        format!(
                                            "{} · {}",
                                            entry.name,
                                            t(lang, "拖动排序", "Drag to reorder")
                                        )
                                    } else {
                                        group.to_string()
                                    };
                                    move |window, cx| Tooltip::new(tip.clone()).build(window, cx)
                                })
                                .h_full()
                                .min_w_0()
                                .gap_2()
                                .items_center()
                                .px_3()
                                .rounded(px(7.))
                                .border_1()
                                .cursor_pointer()
                                .when(active, |el| el.bg(p.accent_soft).border_color(p.accent))
                                .when(!active, |el| {
                                    el.bg(p.surface)
                                        .border_color(if rail { rgba(0) } else { p.border })
                                        .hover(move |st| {
                                            st.bg(p.surface_2).border_color(p.border_hi)
                                        })
                                })
                                .on_click(cx.listener(move |this, _, window, cx| {
                                    this.select_lut(idx, window, cx)
                                }))
                                .when(rail, |el| {
                                    let scroll = this.enabled_scroll.0.borrow().base_handle.clone();
                                    el.px_2()
                                        .gap_2()
                                        .cursor_grab()
                                        .child(drag_grip(p))
                                        .on_drag(
                                            LutDrag {
                                                from: idx,
                                                name: entry.name.clone(),
                                            },
                                            move |drag, _, window, cx| {
                                                super::films::scroll_during_drag(
                                                    scroll.clone(),
                                                    window,
                                                );
                                                cx.new(|_| drag.clone())
                                            },
                                        )
                                        .drag_over::<LutDrag>(move |style, drag, _, _| {
                                            if drag.from == idx {
                                                return style;
                                            }
                                            let mark = style
                                                .border_0()
                                                .border_color(p.accent)
                                                .rounded_none();
                                            if drag.from < idx {
                                                mark.border_b_2()
                                            } else {
                                                mark.border_t_2()
                                            }
                                        })
                                        .on_drop(cx.listener(move |this, drag: &LutDrag, _, cx| {
                                            if this.state.move_quick_lut(drag.from, idx) {
                                                this.queue_simulator_update(cx);
                                                cx.notify();
                                            }
                                        }))
                                })
                                .child(
                                    div()
                                        .min_w_0()
                                        .flex_1()
                                        .truncate()
                                        .text_sm()
                                        .font_weight(FontWeight::MEDIUM)
                                        .text_color(p.fg)
                                        .child(entry.name.clone()),
                                )
                                .child(
                                    Button::new((
                                        if rail { "lut-unpin" } else { "lut-enable" },
                                        idx,
                                    ))
                                    .ghost()
                                    .xsmall()
                                    .icon(
                                        Icon::new(if rail {
                                            IconName::Close
                                        } else if enabled {
                                            IconName::CircleCheck
                                        } else {
                                            IconName::Plus
                                        })
                                        .text_color(
                                            if enabled && !rail { p.accent } else { p.dim },
                                        ),
                                    )
                                    .tooltip(if enabled {
                                        t(lang, "移出快捷", "Unpin")
                                    } else {
                                        t(lang, "加入快捷", "Pin")
                                    })
                                    .on_click(cx.listener(
                                        move |this, _, _, cx| {
                                            cx.stop_propagation();
                                            toggle(this, idx, cx);
                                        },
                                    )),
                                )
                        }))
                })
                .collect::<Vec<_>>()
        }),
    )
    .track_scroll(scroll)
    .w_full()
    .flex_1()
    .min_h_0()
    .into_any_element()
}

pub fn render_luts_view(
    studio: &PrismantaStudio,
    viewport: Size<Pixels>,
    cx: &mut Context<PrismantaStudio>,
) -> impl IntoElement {
    let p = StudioPalette::for_mode(cx.theme().mode.is_dark());
    let lang = studio.state.lang;
    let selected_idx = studio.state.selected_lut_idx;
    let selected = studio.state.selected_lut();
    let active_group = studio.state.lut_group_filter;
    let query = studio.state.lut_search_query.trim().to_lowercase();
    let mut enabled = Vec::new();
    let mut matching = Vec::new();
    for (idx, entry) in studio.state.luts.iter().enumerate() {
        if !entry.visible() {
            continue;
        }
        if entry.in_camera {
            enabled.push(idx);
        }
        if active_group.matches(entry)
            && (query.is_empty()
                || entry.name.to_lowercase().contains(&query)
                || lut_group_name(entry.group, lang)
                    .to_lowercase()
                    .contains(&query))
        {
            matching.push(idx);
        }
    }
    let cols = if viewport.width < px(1100.) { 2 } else { 3 };
    let count = enabled.len();
    let error = studio.state.lut_import_error.clone();
    h_flex()
        .size_full()
        .min_w_0()
        .bg(p.bg)
        .child(
            v_flex()
                .w(px(220.))
                .h_full()
                .flex_none()
                .bg(p.surface)
                .border_r_1()
                .border_color(p.border)
                .child(
                    h_flex()
                        .px_4()
                        .h(px(48.))
                        .flex_none()
                        .items_center()
                        .justify_between()
                        .border_b_1()
                        .border_color(p.border)
                        .child(
                            div()
                                .text_sm()
                                .font_weight(FontWeight::MEDIUM)
                                .text_color(p.fg)
                                .child(t(lang, "快捷 LUT", "Quick LUTs")),
                        )
                        .child(
                            div()
                                .text_size(px(13.))
                                .text_color(p.dim)
                                .child(count.to_string()),
                        ),
                )
                .child(
                    v_flex()
                        .flex_1()
                        .min_h_0()
                        .p_2()
                        .child(library(studio, enabled, true, 1, cx)),
                ),
        )
        .child(
            // Right: Full-width LUT Preview + Controls
            v_flex()
                .flex_1()
                .min_w_0()
                .h_full()
                .child(
                    h_flex()
                        .px_4()
                        .h(px(48.))
                        .flex_none()
                        .bg(p.surface)
                        .border_b_1()
                        .border_color(p.border)
                        .items_center()
                        .justify_between()
                        .gap_3()
                        .child(
                            h_flex()
                                .items_center()
                                .min_w_0()
                                .gap_2()
                                .child(
                                    div()
                                        .min_w_0()
                                        .truncate()
                                        .text_sm()
                                        .font_weight(FontWeight::SEMIBOLD)
                                        .text_color(p.fg)
                                        .child(
                                            selected
                                                .as_ref()
                                                .map(|l| l.name.clone())
                                                .unwrap_or_else(|| {
                                                    t(lang, "未选择", "None").to_string()
                                                }),
                                        ),
                                )
                                .when_some(selected.as_ref(), |el, l| {
                                    el.child(div().text_size(px(13.)).text_color(p.dim).child("·"))
                                        .child(
                                            div()
                                                .text_size(px(13.))
                                                .text_color(p.muted)
                                                .child(lut_group_name(l.group, lang)),
                                        )
                                }),
                        )
                        .child(
                            h_flex()
                                .items_center()
                                .flex_none()
                                .gap_2()
                                .when_some(selected, |el, entry| {
                                    let active = entry.in_camera;
                                    el.child(
                                        Button::new("toggle-lut")
                                            .small()
                                            .ghost()
                                            .label(if active {
                                                t(lang, "移出快捷", "Unpin")
                                            } else {
                                                t(lang, "加入快捷", "Pin")
                                            })
                                            .on_click(cx.listener(move |this, _, _, cx| {
                                                toggle(this, selected_idx, cx)
                                            })),
                                    )
                                })
                                .when(selected.as_ref().is_some_and(|l| l.group == 11), |el| {
                                    el.child(
                                        Button::new("remove-custom-lut")
                                            .ghost()
                                            .small()
                                            .icon(Icon::new(IconName::Delete))
                                            .label(t(lang, "移除", "Remove"))
                                            .on_click(cx.listener(|this, _, window, cx| {
                                                this.remove_selected_custom_lut(window, cx);
                                            })),
                                    )
                                })
                                .child(
                                    Button::new("export-lut-pack")
                                        .outline()
                                        .small()
                                        .label(t(lang, "导出", "Export"))
                                        .on_click(cx.listener(|this, _, _, cx| {
                                            this.open_export_lut_pack_dialog(cx);
                                        })),
                                ),
                        ),
                )
                .child(
                    v_flex()
                        .w_full()
                        .flex_1()
                        .min_h_0()
                        .min_w_0()
                        .px_4()
                        .pt_3()
                        .gap_2()
                        .children(render_sync_feedback_banner(studio, cx))
                        .child(editor_preview(studio, viewport, selected.is_some(), cx))
                        .when_some(
                            selected.filter(|_| studio.state.lut_tweak_open),
                            |el, entry| {
                                el.child(
                                    h_flex()
                                        .w_full()
                                        .flex_none()
                                        .rounded(px(8.))
                                        .bg(p.surface)
                                        .px_3()
                                        .py_2()
                                        .gap_2()
                                        .flex_wrap()
                                        .items_center()
                                        .child(div().flex_1().min_w(px(160.)).child(
                                            tweak_slider_col(
                                                t(lang, "强度", "Strength"),
                                                format!("{:.0}%", entry.strength),
                                                &studio.lut_strength_slider,
                                                p,
                                            ),
                                        ))
                                        .when(matches!(entry.source, LutSource::Cube(_)), |el| {
                                            el.children(
                                                [LutInputBase::Standard, LutInputBase::VLogL]
                                                    .into_iter()
                                                    .enumerate()
                                                    .map(|(idx, base)| {
                                                        Button::new(("input-base", idx))
                                                            .xsmall()
                                                            .label(input_base_label(base, lang))
                                                            .when(entry.input_base == base, |b| {
                                                                b.primary()
                                                            })
                                                            .when(entry.input_base != base, |b| {
                                                                b.outline()
                                                            })
                                                            .on_click(cx.listener(
                                                                move |this, _, _, cx| {
                                                                    if let Some(l) = this
                                                                        .state
                                                                        .selected_lut_mut()
                                                                    {
                                                                        l.input_base = base;
                                                                        this.state.luts_dirty =
                                                                            true;
                                                                    }
                                                                    this.request_preview(cx);
                                                                    cx.notify();
                                                                },
                                                            ))
                                                    }),
                                            )
                                        })
                                        .child(super::grain_control(entry.grain, studio, p, cx))
                                        .child(
                                            Button::new("reset-lut")
                                                .ghost()
                                                .xsmall()
                                                .icon(Icon::new(IconName::RotateCw))
                                                .label(t(lang, "重置", "Reset"))
                                                .on_click(cx.listener(
                                                    move |this, _, window, cx| {
                                                        if let Some(l) =
                                                            this.state.selected_lut_mut()
                                                        {
                                                            l.strength = 100.;
                                                            l.grain =
                                                                prismanta_lut::GrainLevel::Off;
                                                            l.input_base = LutInputBase::Standard;
                                                            this.state.luts_dirty = true;
                                                        }
                                                        this.select_lut(selected_idx, window, cx);
                                                    },
                                                )),
                                        ),
                                )
                            },
                        )
                        .child(
                            h_flex()
                                .w_full()
                                .min_h(px(32.))
                                .flex_none()
                                .items_center()
                                .gap_3()
                                .child(
                                    div()
                                        .flex_1()
                                        .min_w_0()
                                        .flex()
                                        .flex_wrap()
                                        .gap_x_3()
                                        .gap_y_1()
                                        .children(LutGroupFilter::ALL.iter().enumerate().map(
                                            |(idx, &group)| {
                                                let active = group == active_group;
                                                div()
                                                    .id(("lut-group", idx))
                                                    .cursor_pointer()
                                                    .text_size(px(13.))
                                                    .font_weight(FontWeight::MEDIUM)
                                                    .text_color(if active {
                                                        p.accent
                                                    } else {
                                                        p.muted
                                                    })
                                                    .hover(move |s| s.text_color(p.fg))
                                                    .on_click(cx.listener(move |this, _, _, cx| {
                                                        this.state.lut_group_filter = group;
                                                        this.lut_scroll
                                                            .scroll_to_item(0, ScrollStrategy::Top);
                                                        cx.notify();
                                                    }))
                                                    .child(group.label(lang))
                                            },
                                        )),
                                )
                                .child(
                                    div().w(px(150.)).child(
                                        Input::new(&studio.lut_search_input)
                                            .small()
                                            .cleanable(true)
                                            .prefix(
                                                Icon::new(IconName::Search)
                                                    .xsmall()
                                                    .text_color(p.dim),
                                            ),
                                    ),
                                )
                                .child(
                                    Button::new("import-lut")
                                        .outline()
                                        .small()
                                        .icon(Icon::new(IconName::Plus))
                                        .label(t(lang, "导入", "Import"))
                                        .on_click(cx.listener(|this, _, window, cx| {
                                            this.open_import_cube_dialog(window, cx)
                                        })),
                                ),
                        )
                        .when_some(error, |el, msg| {
                            el.child(
                                div()
                                    .truncate()
                                    .text_size(px(13.))
                                    .text_color(rgb(0xF87171))
                                    .child(msg),
                            )
                        })
                        .child(library(studio, matching, false, cols, cx)),
                ),
        )
}
