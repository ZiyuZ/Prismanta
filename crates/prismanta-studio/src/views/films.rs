use gpui_kit::component::{
    ActiveTheme, Icon, IconName, Sizable,
    button::{Button, ButtonVariants},
    h_flex,
    slider::Slider,
    tooltip::Tooltip,
    v_flex,
};
use gpui_kit::prelude::FluentBuilder;
use gpui_kit::*;
use prismanta_lut::GrainLevel;

use crate::PrismantaStudio;
use crate::i18n::t;

use crate::palette::StudioPalette;
use crate::state::{FilmCategory, grain_label};
use crate::views::{editor_preview, render_sync_feedback_banner};

#[derive(Clone)]
struct SlotDrag {
    from: usize,
    name: &'static str,
}

impl Render for SlotDrag {
    fn render(&mut self, _: &mut Window, cx: &mut Context<Self>) -> impl IntoElement {
        let p = StudioPalette::for_mode(cx.theme().mode.is_dark());
        h_flex()
            .w(px(206.))
            .h(px(40.))
            .px_3()
            .gap_2()
            .items_center()
            .rounded(px(7.))
            .shadow_md()
            .bg(p.surface)
            .border_1()
            .border_color(p.accent)
            .font_family(cx.theme().font_family.clone())
            .text_size(px(13.))
            .text_color(p.fg)
            .child(
                div()
                    .text_color(p.accent)
                    .child(format!("{:02}", self.from + 1)),
            )
            .child(div().flex_1().min_w_0().truncate().child(self.name))
    }
}

// Keep scrolling while the pointer is held at the edge, even without new mouse events.
fn scroll_during_drag(scroll: ScrollHandle, window: &Window) {
    window.on_next_frame(move |window, cx| {
        if !cx.has_active_drag() {
            return;
        }
        let bounds = scroll.bounds();
        let pos = window.mouse_position();
        if bounds.contains(&pos) {
            let edge = px(32.);
            let up = (bounds.top() + edge - pos.y).max(px(0.));
            let down = (pos.y - bounds.bottom() + edge).max(px(0.));
            let offset = scroll.offset();
            let y = (offset.y + (up - down) * 0.25).clamp(-scroll.max_offset().y, px(0.));
            if y != offset.y {
                scroll.set_offset(point(offset.x, y));
                window.refresh();
            }
        }
        scroll_during_drag(scroll, window);
    });
}

fn slot_row(
    studio: &PrismantaStudio,
    idx: usize,
    p: StudioPalette,
    cx: &mut Context<PrismantaStudio>,
) -> impl IntoElement + use<> {
    let slot = &studio.state.slots[idx];
    let selected = studio.state.selected_slot_idx == idx;
    let film = slot.film_id.and_then(|id| studio.state.find_film(id));
    let filled = film.is_some();
    let lang = studio.state.lang;
    let name = film.map_or("", |f| f.name);
    let scroll = studio.slot_scroll.clone();
    h_flex()
        .id(("film-slot-row", idx))
        .w_full()
        .min_w_0()
        .h(px(49.))
        .flex_none()
        .items_center()
        .px_2()
        .gap(px(7.))
        .rounded(px(7.))
        .border_1()
        .border_color(rgba(0))
        .cursor_pointer()
        .when(selected, |el| el.bg(p.accent_soft).border_color(p.accent))
        .when(!selected, |el| el.hover(move |s| s.bg(p.hover)))
        .on_click(cx.listener(move |this, _, window, cx| this.select_slot(idx, window, cx)))
        .when(filled, |el| {
            el.cursor_grab()
                .tooltip(move |window, cx| Tooltip::new(name).build(window, cx))
                .on_drag(SlotDrag { from: idx, name }, move |drag, _, window, cx| {
                    scroll_during_drag(scroll.clone(), window);
                    cx.new(|_| drag.clone())
                })
        })
        .drag_over::<SlotDrag>(move |style, drag, _, _| {
            if drag.from == idx {
                style
            } else {
                style.bg(p.accent_soft).border_color(p.accent)
            }
        })
        .on_drop(cx.listener(move |this, drag: &SlotDrag, window, cx| {
            let moving_selected = this.state.selected_slot_idx == drag.from;
            if this.state.move_slot(drag.from, idx) {
                this.save_prefs(cx);
                this.slot_scroll.scroll_to_item(idx);
                if moving_selected {
                    // Only the slot number changed. Keep the current graded frame.
                    cx.notify();
                } else {
                    this.select_slot(idx, window, cx);
                }
            }
        }))
        .child(
            div()
                .w(px(19.))
                .flex_none()
                .text_size(px(13.))
                .font_weight(FontWeight::MEDIUM)
                .text_color(if selected { p.accent } else { p.dim })
                .child(format!("{:02}", slot.number)),
        )
        .child(
            div()
                .w(px(28.))
                .h(px(31.))
                .flex_none()
                .when(!filled, |el| {
                    el.rounded(px(5.)).border_1().border_color(p.border)
                })
                .when_some(film, |el, f| el.child(film_canister_icon(f, 31.))),
        )
        .child(
            v_flex()
                .flex_1()
                .min_w_0()
                .child(
                    div()
                        .w_full()
                        .min_w_0()
                        .truncate()
                        .text_size(px(13.))
                        .line_height(px(18.))
                        .font_weight(if selected && filled {
                            FontWeight::SEMIBOLD
                        } else {
                            FontWeight::NORMAL
                        })
                        .text_color(if filled { p.fg } else { p.dim })
                        .child(name),
                )
                .when(slot.modified, |el| {
                    el.child(
                        div()
                            .truncate()
                            .text_size(px(11.))
                            .line_height(px(15.))
                            .text_color(p.accent)
                            .child(t(lang, "已微调", "Tuned")),
                    )
                }),
        )
        .when(filled, |el| {
            el.child(
                div()
                    .flex_none()
                    .grid()
                    .grid_cols(2)
                    .gap(px(2.))
                    .w(px(7.))
                    .h(px(12.))
                    .children((0..6).map(|_| {
                        div().size(px(2.5)).rounded_full().bg(if selected {
                            p.accent
                        } else {
                            p.dim
                        })
                    })),
            )
        })
}

pub fn render_films_view(
    studio: &PrismantaStudio,
    viewport: Size<Pixels>,
    cx: &mut Context<PrismantaStudio>,
) -> impl IntoElement {
    let p = StudioPalette::for_mode(cx.theme().mode.is_dark());
    let lang = studio.state.lang;
    let slot = studio.state.selected_slot().clone();
    let active_film = slot.film_id.and_then(|id| studio.state.find_film(id));
    let active_cat = studio.state.film_category;
    let tweak_open = studio.state.slot_tweak_open;

    let used_count = studio.state.used_slot_count();
    let slots_dirty = studio.state.slots_dirty;

    let slot_rows = (0..studio.state.slots.len())
        .map(|idx| slot_row(studio, idx, p, cx))
        .collect::<Vec<_>>();

    // 35mm Film Canister Grid
    let mut film_cards = Vec::new();
    for (preset_idx, preset) in studio.state.film_presets.iter().enumerate() {
        if active_cat != FilmCategory::All && preset.category != active_cat {
            continue;
        }
        let is_assigned = slot.film_id == Some(preset.id);
        let preset_id = preset.id;
        let brand = preset.brand;
        let iso = preset.iso;
        let name = preset.name;
        let desc = preset.desc(lang);

        film_cards.push(
            h_flex()
                .id(("film-preset-card", preset_idx))
                .tooltip(move |window, cx| {
                    Tooltip::new(format!("{name} · {brand} {iso}\n{desc}")).build(window, cx)
                })
                .w_full()
                .min_w_0()
                .p(px(10.0))
                .rounded(px(8.0))
                .border_1()
                .cursor_pointer()
                .items_center()
                .justify_between()
                .gap_3()
                .when(is_assigned, |el| {
                    el.bg(p.accent_soft).border_color(p.accent)
                })
                .when(!is_assigned, |el| {
                    el.bg(p.surface)
                        .border_color(p.border)
                        .hover(move |s| s.bg(p.surface_2).border_color(p.border_hi))
                })
                .on_click(cx.listener(move |this, _, window, cx| {
                    this.assign_film_to_slot(preset_id, window, cx);
                }))
                .child(
                    h_flex()
                        .items_center()
                        .gap_3()
                        .min_w_0()
                        .flex_1()
                        .child(film_canister_icon(preset, 56.0))
                        .child(
                            div()
                                .min_w_0()
                                .flex_1()
                                .truncate()
                                .text_sm()
                                .font_weight(FontWeight::SEMIBOLD)
                                .text_color(p.fg)
                                .child(name),
                        ),
                )
                .when(is_assigned, |el| {
                    el.child(
                        Icon::new(IconName::CircleCheck)
                            .xsmall()
                            .text_color(p.accent),
                    )
                }),
        );
    }

    let feedback_banner = render_sync_feedback_banner(studio, cx);
    h_flex()
        .size_full()
        .min_w_0()
        .bg(p.bg)
        .child(
            // Left Slot Rail
            v_flex()
                .w(px(232.0))
                .flex_none()
                .h_full()
                .bg(p.surface)
                .border_r_1()
                .border_color(p.border)
                .child(
                    h_flex()
                        .px_4()
                        .h(px(48.))
                        .flex_none()
                        .border_b_1()
                        .border_color(p.border)
                        .items_center()
                        .justify_between()
                        .child(
                            div()
                                .text_size(px(13.))
                                .font_weight(FontWeight::SEMIBOLD)
                                .text_color(p.fg)
                                .child(t(lang, "机身槽位", "Camera Slots")),
                        )
                        .child(
                            div()
                                .text_size(px(13.))
                                .text_color(p.dim)
                                .child(format!("{used_count}/12")),
                        ),
                )
                .child(
                    v_flex()
                        .id("film-slot-list")
                        .track_scroll(&studio.slot_scroll)
                        .flex_1()
                        .min_h_0()
                        .overflow_y_scroll()
                        .p_2()
                        .gap(px(3.0))
                        .children(slot_rows),
                ),
        )
        .child(
            // Right Main Workspace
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
                                        .text_sm()
                                        .font_weight(FontWeight::SEMIBOLD)
                                        .text_color(p.fg)
                                        .child(format!(
                                            "{} {:02}",
                                            t(lang, "槽位", "Slot"),
                                            slot.number
                                        )),
                                )
                                .child(div().text_size(px(13.)).text_color(p.dim).child("·"))
                                .child(
                                    div()
                                        .text_sm()
                                        .text_color(if active_film.is_some() {
                                            p.fg
                                        } else {
                                            p.muted
                                        })
                                        .min_w_0()
                                        .truncate()
                                        .child(active_film.as_ref().map(|f| f.name).unwrap_or(t(
                                            lang,
                                            "空槽位",
                                            "Empty",
                                        ))),
                                ),
                        )
                        .child(
                            h_flex()
                                .items_center()
                                .flex_none()
                                .gap_2()
                                .when(active_film.is_some(), |el| {
                                    el.child(
                                        Button::new("clear-slot-btn")
                                            .ghost()
                                            .small()
                                            .label(t(lang, "清空", "Clear"))
                                            .on_click(cx.listener(|this, _, window, cx| {
                                                this.state.clear_selected_slot();
                                                this.save_prefs(cx);
                                                this.sync_film_sliders(window, cx);
                                                this.request_preview(cx);
                                                cx.notify();
                                            })),
                                    )
                                })
                                .child(
                                    Button::new("sync-slots-sd")
                                        .primary()
                                        .small()
                                        .label(if slots_dirty {
                                            t(lang, "写入 SD 卡", "Write to SD")
                                        } else {
                                            t(lang, "同步到相机", "Sync")
                                        })
                                        .on_click(cx.listener(|this, _, _, cx| {
                                            this.perform_sd_sync(cx);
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
                        .children(feedback_banner)
                        .child(editor_preview(studio, viewport, active_film.is_some(), cx))
                        .when(tweak_open && active_film.is_some(), |el| {
                            el.child(
                                v_flex()
                                    .w_full()
                                    .flex_none()
                                    .rounded(px(8.))
                                    .bg(p.surface)
                                    .px_3()
                                    .py_2()
                                    .gap_1()
                                    .child(
                                        div()
                                            .w_full()
                                            .min_w_0()
                                            .grid()
                                            .grid_cols(4)
                                            .gap_4()
                                            .child(tweak_slider_col(
                                                t(lang, "强度", "Strength"),
                                                format!("{}%", slot.params.strength.round() as i32),
                                                &studio.film_strength_slider,
                                                p,
                                            ))
                                            .child(tweak_slider_col(
                                                t(lang, "对比", "Contrast"),
                                                format!(
                                                    "{:+}",
                                                    slot.params.contrast.round() as i32
                                                ),
                                                &studio.film_contrast_slider,
                                                p,
                                            ))
                                            .child(tweak_slider_col(
                                                t(lang, "色温", "Warmth"),
                                                format!("{:+}", slot.params.wb_warm.round() as i32),
                                                &studio.film_warm_slider,
                                                p,
                                            ))
                                            .child(tweak_slider_col(
                                                t(lang, "色调", "Tint"),
                                                format!("{:+}", slot.params.wb_tint.round() as i32),
                                                &studio.film_tint_slider,
                                                p,
                                            )),
                                    )
                                    .child(
                                        h_flex()
                                            .items_center()
                                            .justify_between()
                                            .pt_1()
                                            .child(
                                                h_flex()
                                                    .items_center()
                                                    .gap_3()
                                                    .child(
                                                        div()
                                                            .text_size(px(13.))
                                                            .text_color(p.muted)
                                                            .child(t(lang, "颗粒", "Grain")),
                                                    )
                                                    .child(
                                                        h_flex()
                                                            .p(px(2.0))
                                                            .rounded(px(6.0))
                                                            .bg(p.surface_2)
                                                            .border_1()
                                                            .border_color(p.border)
                                                            .gap(px(2.0))
                                                            .children(GrainLevel::ALL.iter().map(
                                                                |&g| {
                                                                    let active =
                                                                        slot.params.grain == g;
                                                                    div()
.id(("grain-lvl", g.index()))
.px_3()
.py(px(3.0))
.rounded(px(4.0))
.cursor_pointer()
.text_size(px(13.))
.when(active, |el| {
el.bg(p.surface)
.text_color(p.fg)
.font_weight(FontWeight::MEDIUM)
})
.when(!active, |el| {
el.text_color(p.muted)
.hover(move |s| s.text_color(p.fg))
})
.on_click(cx.listener(move |this, _, _, cx| {
let s = this.state.selected_slot_mut();
s.params.grain = g;
s.modified = true;
this.state.slots_dirty = true;
this.save_prefs(cx);
this.request_preview(cx);
cx.notify();
}))
.child(grain_label(g, lang))
                                                                },
                                                            )),
                                                    ),
                                            )
                                            .when(slot.modified, |el| {
                                                el.child(
                                                    Button::new("reset-slot-tweak")
                                                        .ghost()
                                                        .xsmall()
                                                        .icon(Icon::new(IconName::RotateCw))
                                                        .label(t(lang, "重置", "Reset"))
                                                        .on_click(cx.listener(
                                                            |this, _, window, cx| {
                                                                this.state
                                                                    .reset_selected_slot_params();
                                                                this.save_prefs(cx);
                                                                this.sync_film_sliders(window, cx);
                                                                this.request_preview(cx);
                                                                cx.notify();
                                                            },
                                                        )),
                                                )
                                            }),
                                    ),
                            )
                        })
                        .child(
                            h_flex()
                                .items_center()
                                .h(px(32.))
                                .flex_none()
                                .gap_4()
                                .children(FilmCategory::ALL.iter().enumerate().map(
                                    |(cat_idx, &cat)| {
                                        let active = cat == active_cat;
                                        div()
                                            .id(("film-cat", cat_idx))
                                            .cursor_pointer()
                                            .text_size(px(13.))
                                            .font_weight(FontWeight::MEDIUM)
                                            .text_color(if active { p.accent } else { p.muted })
                                            .hover(move |s| s.text_color(p.fg))
                                            .on_click(cx.listener(move |this, _, _, cx| {
                                                this.state.film_category = cat;
                                                cx.notify();
                                            }))
                                            .child(cat.label(lang))
                                    },
                                )),
                        )
                        .child(
                            div()
                                .id(("film-grid", active_cat as usize))
                                .flex_1()
                                .min_h_0()
                                .w_full()
                                .overflow_y_scroll()
                                .child(
                                    div()
                                        .w_full()
                                        .min_w_0()
                                        .grid()
                                        .grid_cols(if viewport.width < px(1100.0) { 2 } else { 3 })
                                        .gap_3()
                                        .children(film_cards),
                                ),
                        ),
                ),
        )
}
pub(super) fn film_canister_icon(
    film: &crate::state::FilmPreset,
    height: f32,
) -> impl IntoElement + use<> {
    use prismanta_sim::{CANISTER_HEIGHT, CANISTER_WIDTH, render_canister_icon};
    let small = height <= 32.;
    let icon = film.canister[usize::from(small)].get_or_init(|| {
        let img = render_canister_icon(&film.nlut.name, small).expect("known built-in film");
        crate::preview::bgra_to_render_image(img.width(), img.height(), img.into_raw())
    });
    img(icon.clone())
        .w(px(height * CANISTER_WIDTH as f32 / CANISTER_HEIGHT as f32))
        .h(px(height))
        .object_fit(ObjectFit::Contain)
        .flex_none()
}

pub(super) fn tweak_slider_col(
    label: &'static str,
    val_text: String,
    slider: &Entity<gpui_kit::component::slider::SliderState>,
    p: StudioPalette,
) -> impl IntoElement {
    v_flex()
        .w_full()
        .min_w_0()
        .gap_2()
        .child(
            h_flex()
                .items_center()
                .justify_between()
                .child(div().text_size(px(13.)).text_color(p.muted).child(label))
                .child(
                    div()
                        .text_size(px(13.))
                        .font_weight(FontWeight::MEDIUM)
                        .text_color(p.fg)
                        .child(val_text),
                ),
        )
        .child(Slider::new(slider))
}
