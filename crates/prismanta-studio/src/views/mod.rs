pub mod films;
pub mod firmware;
pub mod home;
pub mod luts;
pub mod welcome;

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

#[derive(Clone)]
struct SplitCompareDrag;

impl Render for SplitCompareDrag {
    fn render(&mut self, _: &mut Window, _: &mut Context<Self>) -> impl IntoElement {
        Empty
    }
}

fn photo_bounds(stage: Bounds<Pixels>, w: u32, h: u32) -> Bounds<Pixels> {
    let scale =
        (f32::from(stage.size.width) / w as f32).min(f32::from(stage.size.height) / h as f32);
    let extent = size(px(w as f32 * scale), px(h as f32 * scale));
    Bounds::new(
        stage.center() - point(extent.width / 2., extent.height / 2.),
        extent,
    )
}

fn pointer_ratio(bounds: Bounds<Pixels>, x: Pixels) -> f32 {
    (f32::from(x - bounds.left()) / f32::from(bounds.size.width).max(1.)).clamp(0., 1.)
}

#[cfg(test)]
mod tests {
    use super::{Bounds, photo_bounds, point, pointer_ratio, px, size};
    #[test]
    fn comparison_tracks_the_photo_after_resize_and_letterboxing() {
        for (w, h) in [(960., 270.), (360., 540.), (499.5, 277.25)] {
            let stage = Bounds::new(point(px(217.5), px(91.)), size(px(w), px(h)));
            for (pw, ph) in [(720, 480), (320, 480), (720, 240)] {
                let photo = photo_bounds(stage, pw, ph);
                assert!((photo.center().x - stage.center().x).abs() < px(0.01));
                assert!((photo.center().y - stage.center().y).abs() < px(0.01));
                assert_eq!(pointer_ratio(photo, photo.left() - px(20.)), 0.);
                assert_eq!(pointer_ratio(photo, photo.right() + px(20.)), 1.);
                for ratio in [0., 0.11, 0.5, 0.72, 1.] {
                    let x = photo.left() + photo.size.width * ratio;
                    assert!((pointer_ratio(photo, x) - ratio).abs() < 0.00001);
                }
            }
        }
    }
}

fn move_split(studio: &mut PrismantaStudio, x: Pixels, cx: &mut Context<PrismantaStudio>) {
    let bounds = studio.preview_stage_bounds.get();
    if bounds.size.width <= px(0.) {
        return;
    }
    let ratio = pointer_ratio(bounds, x);
    if ratio != studio.state.split_ratio {
        studio.state.split_ratio = ratio;
        cx.notify();
    }
}

fn paint_divider(window: &mut Window, bounds: Bounds<Pixels>, x: Pixels) {
    let white = rgba(0xFFFFFFEE);
    let dark = rgba(0x101018C0);
    let y = bounds.center().y;
    window.paint_quad(fill(
        Bounds::new(
            point(x - px(1.), bounds.top()),
            size(px(2.), bounds.size.height),
        ),
        white,
    ));
    window.paint_quad(
        fill(
            Bounds::new(point(x - px(12.), y - px(12.)), size(px(24.), px(24.))),
            white,
        )
        .corner_radii(px(12.)),
    );
    window.paint_quad(
        fill(
            Bounds::new(point(x - px(11.), y - px(11.)), size(px(22.), px(22.))),
            dark,
        )
        .corner_radii(px(11.)),
    );
    for offset in [-3., 1.] {
        window.paint_quad(
            fill(
                Bounds::new(point(x + px(offset), y - px(5.)), size(px(2.), px(10.))),
                white,
            )
            .corner_radii(px(1.)),
        );
    }
}

fn paint_comparison_labels(
    bounds: Bounds<Pixels>,
    divider: Pixels,
    labels: [&'static str; 2],
    window: &mut Window,
    cx: &mut App,
) {
    let margin = px(10.);
    let pad = px(9.);
    let height = px(23.);
    if bounds.size.height < height + margin * 2. {
        return;
    }
    for (side, label) in labels.into_iter().enumerate() {
        let mut run = window.text_style().to_run(label.len());
        run.font.weight = FontWeight::MEDIUM;
        run.color = rgb(0xffffff).into();
        let line = window
            .text_system()
            .shape_line(label.into(), px(12.), &[run], None);
        let width = line.width + pad * 2.;
        let (left, available) = if side == 0 {
            (bounds.left() + margin, divider - bounds.left())
        } else {
            (bounds.right() - margin - width, bounds.right() - divider)
        };
        if available < width + margin * 2. {
            continue;
        }
        let origin = point(left, bounds.top() + margin);
        window.paint_quad(
            fill(Bounds::new(origin, size(width, height)), rgba(0x111318b8))
                .corner_radii(height / 2.),
        );
        let _ = line.paint(
            origin + point(pad, px(0.)),
            height,
            TextAlign::Left,
            None,
            window,
            cx,
        );
    }
}

// The exact same rectangle drives hit testing, both textures and the divider.
// Only the clip changes on pointer moves. No CPU pixel work or new uploads.
fn comparison(
    studio: &PrismantaStudio,
    height: Pixels,
    enabled: bool,
    cx: &mut Context<PrismantaStudio>,
) -> impl IntoElement {
    let p = StudioPalette::for_mode(cx.theme().mode.is_dark());
    let photo = &studio.reference_photos[studio.state.active_photo_idx];
    let (width, rows) = (photo.width, photo.height);
    let original = photo.original.clone();
    let graded = studio.graded.clone();
    let split = enabled && studio.state.split_compare;
    let lang = studio.state.lang;
    let labels = [
        t(lang, "原图", "Original"),
        if studio.state.screen == crate::state::StudioScreen::Luts {
            t(lang, "应用 LUT 后", "With LUT")
        } else {
            t(lang, "胶片效果", "With film")
        },
    ];
    let ratio = studio.state.split_ratio;
    let zoom = studio.state.preview_zoom;
    let measured = studio.preview_stage_bounds.clone();
    div()
        .id("grade-stage")
        .relative()
        .w_full()
        .h(height)
        .flex_none()
        .rounded(px(7.))
        .overflow_hidden()
        .bg(p.stage)
        .when(split, |el| {
            el.cursor_col_resize()
                .on_mouse_down(
                    MouseButton::Left,
                    cx.listener(|this, event: &MouseDownEvent, _, cx| {
                        cx.stop_propagation();
                        move_split(this, event.position.x, cx);
                    }),
                )
                .on_drag(SplitCompareDrag, |drag, _, _, cx| {
                    cx.stop_propagation();
                    cx.new(|_| drag.clone())
                })
                .on_drag_move::<SplitCompareDrag>(cx.listener(
                    |this, event: &DragMoveEvent<SplitCompareDrag>, _, cx| {
                        move_split(this, event.event.position.x, cx);
                    },
                ))
        })
        .child(
            canvas(
                move |stage, _, _| {
                    let fit = photo_bounds(stage, width, rows);
                    let image = if zoom {
                        Bounds::new(
                            fit.origin - point(fit.size.width / 2., fit.size.height / 2.),
                            size(fit.size.width * 2., fit.size.height * 2.),
                        )
                    } else {
                        fit
                    };
                    let bounds = image.intersect(&stage);
                    measured.set(bounds);
                    (bounds, image)
                },
                move |_, (bounds, image), window, cx| {
                    let x = bounds.left() + bounds.size.width * ratio;
                    if split || graded.is_none() {
                        let _ = window.paint_image(
                            image,
                            image,
                            Default::default(),
                            original,
                            0,
                            false,
                        );
                    }
                    if let Some(graded) = graded {
                        let clip = split.then(|| ContentMask {
                            bounds: Bounds::new(
                                point(x, bounds.top()),
                                size(bounds.right() - x, bounds.size.height),
                            ),
                        });
                        window.with_content_mask(clip, |window| {
                            let _ = window.paint_image(
                                image,
                                image,
                                Default::default(),
                                graded,
                                0,
                                false,
                            );
                        });
                        if split {
                            paint_comparison_labels(bounds, x, labels, window, cx);
                        }
                    }
                    if split {
                        paint_divider(window, bounds, x);
                    }
                },
            )
            .size_full(),
        )
}

pub(super) fn editor_preview(
    studio: &PrismantaStudio,
    viewport: Size<Pixels>,
    enabled: bool,
    cx: &mut Context<PrismantaStudio>,
) -> impl IntoElement {
    let p = StudioPalette::for_mode(cx.theme().mode.is_dark());
    let lang = studio.state.lang;
    let active = studio.state.active_photo_idx;
    let film = studio.state.screen == crate::state::StudioScreen::Films;
    let open = if film {
        studio.state.slot_tweak_open
    } else {
        studio.state.lut_tweak_open
    };
    let split = enabled && studio.state.split_compare;
    let zoom = studio.state.preview_zoom;
    let height = px((f32::from(viewport.height) * 0.38).clamp(195., 410.));
    v_flex()
        .w_full()
        .flex_none()
        .gap_2()
        .child(comparison(studio, height, enabled, cx))
        .child(
            h_flex()
                .w_full()
                .items_center()
                .justify_between()
                .gap_2()
                .child(
                    h_flex()
                        .items_center()
                        .gap_2()
                        .child(photo_switcher_group("photo", active, lang, p, cx))
                        .child(
                            Button::new("open-photo")
                                .small()
                                .when(active < 3, |b| b.ghost())
                                .when(active >= 3, |b| b.primary())
                                .icon(Icon::new(IconName::FolderOpen))
                                .label(t(lang, "打开照片", "Open photo"))
                                .on_click(
                                    cx.listener(|this, _, _, cx| this.open_local_photo_dialog(cx)),
                                ),
                        ),
                )
                .child(
                    h_flex()
                        .items_center()
                        .gap_2()
                        .child(
                            Button::new("zoom-photo")
                                .small()
                                .when(zoom, |b| b.primary())
                                .when(!zoom, |b| b.outline())
                                .label("2×")
                                .tooltip(t(lang, "放大查看细节", "Zoom in for detail"))
                                .on_click(cx.listener(|this, _, _, cx| {
                                    this.state.preview_zoom = !this.state.preview_zoom;
                                    cx.notify();
                                })),
                        )
                        .child(
                            Button::new("open-simulator")
                                .small()
                                .outline()
                                .disabled(!film && !enabled)
                                .label(t(lang, "模拟器", "Simulator"))
                                .tooltip(t(lang, "在模拟器中预览", "Preview in simulator"))
                                .on_click(cx.listener(|this, _, _, cx| this.show_simulator(cx))),
                        )
                        .child(
                            Button::new("compare")
                                .small()
                                .disabled(!enabled)
                                .when(split, |b| b.primary())
                                .when(!split, |b| b.outline())
                                .label(t(lang, "左右对比", "Split"))
                                .tooltip(t(
                                    lang,
                                    "左侧原图，右侧效果",
                                    "Original on the left, edited on the right",
                                ))
                                .on_click(
                                    cx.listener(|this, _, _, cx| this.toggle_split_compare(cx)),
                                ),
                        )
                        .child(
                            Button::new("adjust")
                                .small()
                                .disabled(!enabled)
                                .when(open && enabled, |b| b.primary())
                                .when(!open || !enabled, |b| b.outline())
                                .label(t(lang, "微调", "Fine-tune"))
                                .on_click(cx.listener(move |this, _, _, cx| {
                                    let flag = if film {
                                        &mut this.state.slot_tweak_open
                                    } else {
                                        &mut this.state.lut_tweak_open
                                    };
                                    *flag = !*flag;
                                    cx.notify();
                                })),
                        ),
                ),
        )
}

fn grain_control(
    level: prismanta_lut::GrainLevel,
    studio: &PrismantaStudio,
    p: StudioPalette,
    cx: &mut Context<PrismantaStudio>,
) -> Div {
    use crate::state::{StudioScreen, grain_label};
    use gpui_kit::component::tooltip::Tooltip;
    let lang = studio.state.lang;
    h_flex()
        .items_center()
        .gap_2()
        .child(
            div()
                .id("grain-help")
                .text_sm()
                .text_color(p.muted)
                .tooltip(move |window, cx| {
                    Tooltip::new(t(
                        lang,
                        "仅影响机内 JPEG，预览不显示颗粒",
                        "Only affects in-camera JPEGs. Grain is not previewed.",
                    ))
                    .build(window, cx)
                })
                .child(t(lang, "颗粒（仅机内 JPEG）", "Grain (JPEG only)")),
        )
        .child(
            h_flex()
                .p(px(2.))
                .rounded(px(6.))
                .bg(p.surface_2)
                .border_1()
                .border_color(p.border)
                .gap(px(2.))
                .children(prismanta_lut::GrainLevel::ALL.into_iter().map(|g| {
                    div()
                        .id(("grain-lvl", g.index()))
                        .px_2()
                        .py(px(3.))
                        .rounded(px(4.))
                        .cursor_pointer()
                        .text_sm()
                        .when(level == g, |el| {
                            el.bg(p.surface)
                                .text_color(p.fg)
                                .font_weight(FontWeight::MEDIUM)
                        })
                        .when(level != g, |el| {
                            el.text_color(p.muted).hover(move |s| s.text_color(p.fg))
                        })
                        .on_click(cx.listener(move |this, _, _, cx| {
                            if level == g {
                                return;
                            }
                            match this.state.screen {
                                StudioScreen::Films => {
                                    let slot = this.state.selected_slot_mut();
                                    slot.params.grain = g;
                                    slot.modified = true;
                                    this.state.slots_dirty = true;
                                    this.save_prefs(cx);
                                }
                                StudioScreen::Luts => {
                                    let Some(lut) = this.state.selected_lut_mut() else {
                                        return;
                                    };
                                    lut.grain = g;
                                    this.state.luts_dirty = true;
                                }
                                _ => return,
                            }
                            this.queue_simulator_update(cx);
                            cx.notify();
                        }))
                        .child(grain_label(g, lang))
                })),
        )
}

pub fn photo_switcher_group(
    prefix: &'static str,
    active_idx: usize,
    lang: crate::i18n::UiLang,
    p: StudioPalette,
    cx: &mut Context<PrismantaStudio>,
) -> impl IntoElement {
    let labels = [
        t(lang, "建筑", "City"),
        t(lang, "人像", "Portrait"),
        t(lang, "风光", "Landscape"),
    ];
    h_flex()
        .p(px(2.0))
        .rounded(px(6.0))
        .bg(p.surface_2)
        .border_1()
        .border_color(p.border)
        .gap(px(2.0))
        .children(labels.into_iter().enumerate().map(|(i, lbl)| {
            let active = active_idx == i;
            div()
                .id((prefix, i))
                .px_3()
                .py(px(3.0))
                .rounded(px(4.0))
                .cursor_pointer()
                .text_sm()
                .font_weight(FontWeight::MEDIUM)
                .when(active, |el| el.bg(p.surface).text_color(p.fg))
                .when(!active, |el| {
                    el.text_color(p.muted).hover(move |s| s.text_color(p.fg))
                })
                .on_click(cx.listener(move |this, _, _, cx| {
                    this.select_reference_photo(i, cx);
                }))
                .child(lbl)
        }))
}

pub fn render_sync_feedback_banner(
    studio: &PrismantaStudio,
    cx: &mut Context<PrismantaStudio>,
) -> Option<AnyElement> {
    let message = studio.state.sync_feedback.clone()?;
    let is_error = studio.state.sync_feedback_is_error;
    let p = StudioPalette::for_mode(cx.theme().mode.is_dark());
    let (bg, fg) = if is_error {
        (rgba(0xEF444422), rgb(0xF87171))
    } else {
        (p.green_soft, p.green)
    };

    Some(
        h_flex()
            .w_full()
            .min_w_0()
            .px_4()
            .py_2()
            .rounded(px(8.0))
            .bg(bg)
            .border_1()
            .border_color(if is_error { rgba(0xEF444444) } else { p.border })
            .items_center()
            .justify_between()
            .gap_3()
            .child(
                div()
                    .min_w_0()
                    .flex_1()
                    .text_size(px(13.))
                    .text_color(fg)
                    .child(message),
            )
            .child(
                Button::new("dismiss-sync-feedback")
                    .ghost()
                    .xsmall()
                    .icon(Icon::new(IconName::Close))
                    .on_click(cx.listener(|this, _, _, cx| {
                        this.state.clear_sync_feedback();
                        cx.notify();
                    })),
            )
            .into_any_element(),
    )
}
