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

const RAIL_ROW: &str = "camera-order-row";

fn drag_grip(p: StudioPalette) -> Div {
    v_flex().flex_none().gap(px(3.)).children((0..3).map(|_| {
        h_flex()
            .gap(px(3.))
            .children((0..2).map(|_| div().size(px(2.)).rounded_full().bg(p.dim)))
    }))
}

fn trash_icon() -> Icon {
    Icon::default().data(br#"<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
        <path d="M3 6h18M9 6V3h6v3M5 6l1 14q0 1 1 1h10q1 0 1-1l1-14M10 10v7m4-7v7"/>
    </svg>"#)
}

fn rail_remove(button: Button, p: StudioPalette) -> Div {
    div()
        .flex_none()
        .invisible()
        .group_hover(RAIL_ROW, |style| style.visible())
        .child(
            button
                .ghost()
                .xsmall()
                .icon(trash_icon().text_color(p.muted)),
        )
}

fn drop_marker(
    style: StyleRefinement,
    from: usize,
    to: usize,
    p: StudioPalette,
) -> StyleRefinement {
    if from == to {
        return style;
    }
    let mark = style.border_0().border_color(p.accent).rounded_none();
    if from < to {
        mark.border_b_2()
    } else {
        mark.border_t_2()
    }
}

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

// Keep the photos together when a portrait or a short viewport leaves side margins.
fn paired_frames(stage: Bounds<Pixels>, width: u32, height: u32) -> [Bounds<Pixels>; 2] {
    let gap = px(8.).min(stage.size.width);
    let half = size((stage.size.width - gap) / 2., stage.size.height);
    let fit = photo_bounds(Bounds::new(stage.origin, half), width, height);
    let center = stage.center().x;
    [center - gap / 2. - fit.size.width, center + gap / 2.]
        .map(|x| Bounds::new(point(x, fit.top()), fit.size))
}

fn zoomed(frame: Bounds<Pixels>, zoom: bool) -> Bounds<Pixels> {
    if !zoom {
        return frame;
    }
    Bounds::new(
        frame.origin - point(frame.size.width / 2., frame.size.height / 2.),
        size(frame.size.width * 2., frame.size.height * 2.),
    )
}

#[cfg(test)]
mod tests {
    use super::{Bounds, paired_frames, photo_bounds, point, pointer_ratio, px, size, zoomed};

    #[test]
    fn paired_previews_fit_both_photos_and_zoom_around_the_same_point() {
        for (w, h) in [(960., 270.), (360., 540.), (499.5, 277.25)] {
            let stage = Bounds::new(point(px(217.5), px(91.)), size(px(w), px(h)));
            for (pw, ph) in [(720, 480), (320, 480), (720, 240)] {
                let [left, right] = paired_frames(stage, pw, ph);
                assert_eq!(left.size, right.size);
                assert!((right.left() - left.right() - px(8.)).abs() < px(0.01));
                for frame in [left, right] {
                    assert!(frame.left() >= stage.left() - px(0.01));
                    assert!(frame.right() <= stage.right() + px(0.01));
                    assert!(frame.size.height <= stage.size.height + px(0.01));
                    assert!(
                        (f32::from(frame.size.width) / f32::from(frame.size.height)
                            - pw as f32 / ph as f32)
                            .abs()
                            < 0.001
                    );
                    let crop = zoomed(frame, true);
                    assert!((frame.center().x - crop.center().x).abs() < px(0.01));
                    assert!((frame.center().y - crop.center().y).abs() < px(0.01));
                }
            }
        }
    }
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
    let paired = enabled && !split;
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
                    if paired {
                        let [left, right] = paired_frames(stage, width, rows);
                        return (left, right, zoomed(left, zoom), zoomed(right, zoom));
                    }
                    let image = zoomed(photo_bounds(stage, width, rows), zoom);
                    let visible = image.intersect(&stage);
                    measured.set(visible);
                    (visible, visible, image, image)
                },
                move |_, (left, right, before, after), window, cx| {
                    let x = left.left() + left.size.width * ratio;
                    window.with_content_mask(Some(ContentMask { bounds: left }), |window| {
                        let _ = window.paint_image(
                            before,
                            before,
                            Default::default(),
                            original,
                            0,
                            false,
                        );
                    });
                    if let Some(graded) = graded {
                        let clip = if split {
                            Bounds::new(
                                point(x, right.top()),
                                size(right.right() - x, right.size.height),
                            )
                        } else {
                            right
                        };
                        window.with_content_mask(Some(ContentMask { bounds: clip }), |window| {
                            let _ = window.paint_image(
                                after,
                                after,
                                Default::default(),
                                graded,
                                0,
                                false,
                            );
                        });
                        if paired {
                            let bounds = left.union(&right);
                            paint_comparison_labels(bounds, bounds.center().x, labels, window, cx);
                        } else if split {
                            paint_comparison_labels(left, x, labels, window, cx);
                        }
                    }
                    if split {
                        paint_divider(window, left, x);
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
                                .tooltip(if split {
                                    t(lang, "并排显示两张照片", "Show both photos side by side")
                                } else {
                                    t(lang, "拖动分隔线对比", "Compare with a draggable divider")
                                })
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

fn photo_control(
    photo: prismanta_lut::PhotoTune,
    studio: &PrismantaStudio,
    p: StudioPalette,
    cx: &mut Context<PrismantaStudio>,
) -> Div {
    use crate::state::StudioScreen;
    let lang = studio.state.lang;
    let fields = [
        (t(lang, "阴影", "Shadows"), photo.shadows),
        (t(lang, "高光", "Highlights"), photo.highlights),
        (
            t(lang, "黑柔 · JPEG", "Diffusion · JPEG"),
            photo.diffusion as i8,
        ),
        (
            t(lang, "光晕 · JPEG", "Halation · JPEG"),
            photo.halation as i8,
        ),
    ];
    div()
        .grid()
        .w_full()
        .grid_cols(4)
        .gap_4()
        .children(fields.into_iter().enumerate().map(|(i, (label, value))| {
            let step = |delta: i8, cx: &mut Context<PrismantaStudio>| {
                let next = (value + delta).clamp(if i < 2 { -3 } else { 0 }, 3);
                Button::new((
                    if delta < 0 {
                        "photo-prev"
                    } else {
                        "photo-next"
                    },
                    i,
                ))
                .ghost()
                .xsmall()
                .disabled(next == value)
                .icon(Icon::new(if delta < 0 {
                    IconName::ChevronLeft
                } else {
                    IconName::ChevronRight
                }))
                .on_click(cx.listener(move |this, _, _, cx| {
                    let mut updated = photo;
                    match i {
                        0 => updated.shadows = next,
                        1 => updated.highlights = next,
                        2 => updated.diffusion = next as u8,
                        _ => updated.halation = next as u8,
                    }
                    match this.state.screen {
                        StudioScreen::Films => {
                            let slot = this.state.selected_slot_mut();
                            slot.params.photo = updated;
                            slot.modified = true;
                            this.state.slots_dirty = true;
                            this.save_prefs(cx);
                        }
                        StudioScreen::Luts => {
                            let Some(lut) = this.state.selected_lut_mut() else {
                                return;
                            };
                            lut.photo = updated;
                            this.state.luts_dirty = true;
                        }
                        _ => return,
                    }
                    this.request_preview(cx);
                    cx.notify();
                }))
            };
            h_flex()
                .min_w_0()
                .items_center()
                .justify_between()
                .text_sm()
                .child(div().text_color(p.muted).child(label))
                .child(
                    h_flex()
                        .items_center()
                        .child(step(-1, cx))
                        .child(div().w(px(22.)).text_center().text_color(p.fg).child(
                            if value > 0 && i < 2 {
                                format!("+{value}")
                            } else {
                                value.to_string()
                            },
                        ))
                        .child(step(1, cx)),
                )
        }))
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
