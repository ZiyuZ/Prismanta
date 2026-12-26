//! Render only Studio's own GPUI scene. Never read desktop pixels, user
//! preferences, drives or USB devices when generating reference images.
use crate::{
    PrismantaStudio, StudioAssets, StudioPrefs, configure_crisp_ui_font, i18n::UiLang,
    state::StudioScreen,
};
use gpui_kit::component::{Theme, ThemeMode, TitleBar};
use gpui_kit::*;
use std::{env, path::PathBuf, time::Duration};

const PAGES: &[(&str, StudioScreen)] = &[
    ("welcome", StudioScreen::Welcome),
    ("home", StudioScreen::Home),
    ("films", StudioScreen::Films),
    ("luts", StudioScreen::Luts),
    ("firmware", StudioScreen::Firmware),
    ("reset", StudioScreen::Firmware),
    ("wizard-connect", StudioScreen::Install),
];

struct Options {
    linked: bool,
    slots: bool,
    pages: Vec<(&'static str, StudioScreen)>,
    mode: ThemeMode,
    lang: UiLang,
    width: u32,
    height: u32,
    directory: PathBuf,
}

fn dimensions(value: &str) -> Option<(u32, u32)> {
    let (w, h) = value.split_once('x')?;
    let (w, h) = (w.parse().ok()?, h.parse().ok()?);
    ((960..=3840).contains(&w) && (640..=2160).contains(&h)).then_some((w, h))
}

fn options() -> Option<Options> {
    let mut args = env::args().skip(1);
    let page = args.next().unwrap_or_else(|| "all".into());
    let theme = args.next().unwrap_or_else(|| "light".into());
    let language = args.next().unwrap_or_else(|| "zh".into());
    let resolution = args.next().unwrap_or_else(|| "1220x760".into());
    let (width, height) = dimensions(&resolution)?;
    let mut pages: Vec<_> = PAGES
        .iter()
        .copied()
        .filter(|(name, _)| {
            page == "all"
                || *name == page
                || (page == "slots" && *name == "films")
                || (page == "linked" && matches!(*name, "films" | "luts"))
        })
        .collect();
    if matches!(page.as_str(), "films-tune" | "films" | "all") {
        pages.push(("films-tune", StudioScreen::Films));
    }
    if page == "gr" {
        for id in ["gr-positive", "gr-negative", "gr-hi-contrast-bw"] {
            pages.push((id, StudioScreen::Films));
        }
    }
    if matches!(page.as_str(), "grain" | "all") {
        pages.extend([
            ("film-grain", StudioScreen::Films),
            ("lut-grain", StudioScreen::Luts),
        ]);
    }
    if page == "apply" {
        pages.extend([
            ("pending", StudioScreen::Films),
            ("apply", StudioScreen::Luts),
            ("recent-boot", StudioScreen::Firmware),
        ]);
    }
    if page == "firmware-progress" {
        pages.push(("firmware-progress", StudioScreen::Install));
    }
    if page == "lut-drag" {
        pages.push(("lut-drag", StudioScreen::Luts));
    }
    if page == "film-remove" {
        pages.push(("film-remove", StudioScreen::Films));
    }
    if matches!(page.as_str(), "home" | "all") {
        pages.push(("home-connected", StudioScreen::Home));
    }
    if page == "usb-setup" {
        pages.push(("usb-setup", StudioScreen::Install));
    }
    if page == "fn4" {
        pages.extend([("wizard-fn4", StudioScreen::Install)]);
    }
    if page == "driver" {
        pages.extend([
            ("wizard-driver", StudioScreen::Install),
            ("wizard-driver-error", StudioScreen::Install),
        ]);
    }
    if page == "wizard" {
        pages.extend([
            ("firmware", StudioScreen::Firmware),
            ("wizard-connect", StudioScreen::Install),
            ("wizard-write", StudioScreen::Install),
            ("wizard-update", StudioScreen::Install),
            ("wizard-reactivate", StudioScreen::Install),
            ("wizard-driver", StudioScreen::Install),
            ("wizard-driver-error", StudioScreen::Install),
            ("wizard-writing", StudioScreen::Install),
            ("wizard-restart", StudioScreen::Install),
            ("wizard-eject", StudioScreen::Install),
            ("wizard-eject-retry", StudioScreen::Install),
            ("wizard-fn4", StudioScreen::Install),
            ("wizard-connection", StudioScreen::Install),
            ("wizard-retry", StudioScreen::Install),
            ("wizard-confirm", StudioScreen::Install),
            ("firmware-progress", StudioScreen::Install),
            ("firmware-timeout", StudioScreen::Install),
            ("wizard-interrupted", StudioScreen::Install),
            ("wizard-complete", StudioScreen::Install),
        ]);
    }
    if pages.is_empty() || args.next().is_some() {
        return None;
    }
    let mode = match theme.as_str() {
        "light" => ThemeMode::Light,
        "dark" => ThemeMode::Dark,
        _ => return None,
    };
    let lang = match language.as_str() {
        "zh" => UiLang::Zh,
        "en" => UiLang::En,
        _ => return None,
    };
    let directory = env::current_exe()
        .ok()?
        .parent()?
        .join("screenshots")
        .join(format!("{theme}-{language}-{resolution}"));
    Some(Options {
        linked: page == "linked",
        slots: page == "slots",
        pages,
        mode,
        lang,
        width,
        height,
        directory,
    })
}

pub fn run() {
    let Some(options) = options() else {
        eprintln!(
            "Usage: just snap [all|welcome|home|films|film-remove|gr|luts|lut-drag|grain|apply|firmware|reset|wizard-connect|firmware-progress|wizard|usb-setup|fn4|linked|slots] [light|dark] [zh|en] [WIDTHxHEIGHT]"
        );
        std::process::exit(2);
    };
    let bundled = options
        .pages
        .iter()
        .any(|(_, s)| matches!(s, StudioScreen::Install | StudioScreen::Home))
        .then(prismanta_flash::install::LoaderImage::bundled)
        .and_then(Result::ok)
        .map(std::sync::Arc::new);
    let card_fixture = bundled
        .as_ref()
        .and_then(|image| image.version())
        .map(|v| prismanta_flash::install::CardFirmware::Version(v.to_owned()));
    application().with_assets(StudioAssets).run(move |cx| {
        init(cx);
        Theme::change(options.mode, None, cx);
        configure_crisp_ui_font(cx);
        let bounds = Bounds::centered(
            None,
            size(px(options.width as f32), px(options.height as f32)),
            cx,
        );
        let prefs = StudioPrefs {
            lang: options.lang,
            // Exercise a non-default rear button and long press in English.
            trigger: if options.lang == crate::i18n::UiLang::En {
                crate::state::FnShortcut {
                    key: crate::state::TriggerKey::Menu,
                    hold: true,
                }
            } else {
                Default::default()
            },
            ..Default::default()
        };
        let window = open_window(
            WindowOptions {
                focus: false,
                show: false,
                window_bounds: Some(WindowBounds::Windowed(bounds)),
                ..TitleBar::window_options()
            },
            cx,
            move |window, cx| {
                cx.new(|cx| {
                    let mut studio = PrismantaStudio::new(Some(prefs), window, cx);
                    studio.is_snapshot = true;
                    studio
                })
            },
        );
        cx.spawn(async move |cx| {
            let result: Result<()> = async {
                let (handle, view) = window.await?;
                // Windows applies initial placement only when a window is shown.
                // For a hidden window request the logical client size explicitly.
                let target = size(px(options.width as f32), px(options.height as f32));
                handle.update(cx, |_, window, _| window.resize(target))?;
                for _ in 0..80 {
                    cx.background_executor()
                        .timer(Duration::from_millis(16))
                        .await;
                    let viewport = handle.update(cx, |_, window, _| window.viewport_size())?;
                    if (viewport.width - target.width).abs() <= px(1.)
                        && (viewport.height - target.height).abs() <= px(1.)
                    {
                        break;
                    }
                }
                let (actual, scale) = handle.update(cx, |_, window, _| {
                    (window.viewport_size(), window.scale_factor())
                })?;
                if (actual.width - target.width).abs() > px(1.)
                    || (actual.height - target.height).abs() > px(1.)
                {
                    return Err(std::io::Error::other(format!(
                        "Requested {target:?}, got {actual:?}"
                    ))
                    .into());
                }
                println!("Viewport {actual:?}, scale {scale}");
                std::fs::create_dir_all(&options.directory)?;
                let linked = if options.linked {
                    let (sim, panel) = cx
                        .update(|cx| prismanta_sim::ui::open_simulator(true, true, None, None, cx))
                        .await?;
                    sim.update(cx, |_, window, _| window.resize(size(px(1200.), px(680.))))?;
                    view.update(cx, |studio, cx| studio.attach_simulator(sim, &panel, cx));
                    Some((sim, panel))
                } else {
                    None
                };
                for (name, screen) in options.pages {
                    view.update(cx, |studio, cx| {
                        use crate::views::firmware::StoragePhase;
                        studio.state.ram_activating = false;
                        studio.usb_watch_stop = None;
                        studio.navigate_to(screen, cx);
                        studio.reset_options = (name == "reset").then(Default::default);
                        studio.state.split_compare = !matches!(name, "film-remove" | "lut-drag");
                        if name == "films-tune" {
                            studio.state.selected_slot_idx = 1;
                            studio.state.selected_slot_mut().variant = 1;
                        }
                        studio.state.slot_tweak_open = matches!(name, "films-tune" | "film-grain");
                        studio.state.lut_tweak_open = name == "lut-grain";
                        studio.state.preview_zoom = matches!(name, "film-grain" | "lut-grain");
                        if studio.state.preview_zoom {
                            if screen == StudioScreen::Films {
                                studio.state.selected_slot_mut().params.grain =
                                    prismanta_lut::GrainLevel::High;
                            } else if let Some(entry) = studio.state.selected_lut_mut() {
                                entry.grain = prismanta_lut::GrainLevel::High;
                            }
                            studio.request_preview(cx);
                        }
                        studio.local_firmware = bundled
                            .as_ref()
                            .and_then(|image| image.version().map(str::to_owned));
                        studio.loader = bundled.clone();
                        studio.card_firmware = match name {
                            "home-connected" => card_fixture.clone(),
                            "wizard-reactivate" | "wizard-connection" => {
                                Some(prismanta_flash::install::CardFirmware::ActivationRequired)
                            }
                            "wizard-update" | "wizard-writing" | "wizard-restart" => Some(
                                prismanta_flash::install::CardFirmware::Version("0.1.3".into()),
                            ),
                            "wizard-write" => Some(prismanta_flash::install::CardFirmware::Missing),
                            _ => None,
                        };
                        studio.state.clear_sync_feedback();
                        studio.usb_progress = None;
                        studio.activation_progress = None;
                        if name == "wizard-connection" {
                            studio.usb_watch_stop = Some(std::sync::mpsc::channel().0);
                        }
                        if name == "firmware-timeout" {
                            studio.state.set_sync_feedback(
                                crate::activation_error(
                                    studio.state.lang,
                                    &prismanta_flash::FlashError::Usb(
                                        "USB timeout (3000 ms)".into(),
                                    ),
                                )
                                .to_string(),
                                true,
                            );
                        }
                        use prismanta_flash::usb_watch::Observation;
                        studio.usb_observation = match name {
                            "wizard-retry" => Some(Observation::Absent),
                            "wizard-driver" => Some(Observation::DriverRequired),
                            "wizard-driver-error" => Some(Observation::DriverFailed(5)),
                            _ => None,
                        };
                        studio.state.luts_dirty = matches!(name, "pending" | "apply");
                        studio.last_boot =
                            matches!(name, "recent-boot" | "home-connected").then(|| {
                                prismanta_flash::install::LastBoot::Loaded(
                                    studio.local_firmware.clone(),
                                )
                            });
                        studio.storage = match name {
                            "apply" => StoragePhase::Preview(false),
                            "wizard-write" | "wizard-reactivate" => StoragePhase::Preview(false),
                            "wizard-update" => {
                                studio.state.prefs.osd_language = options.lang.toggle().into();
                                StoragePhase::Preview(false)
                            }
                            "wizard-writing" => {
                                StoragePhase::PreviewWrite(crate::state::WriteProgress::Library(
                                    prismanta_lut::library::LibraryProgress::Verifying(134),
                                    studio.state.card_contents().0.len(),
                                ))
                            }
                            "wizard-restart" => StoragePhase::LoadUpdate,
                            "wizard-eject" => StoragePhase::Ejecting,
                            "wizard-eject-retry" => StoragePhase::Preview(true),
                            "wizard-fn4" => StoragePhase::Ejected,
                            "wizard-connection"
                            | "wizard-retry"
                            | "wizard-driver"
                            | "wizard-driver-error"
                            | "firmware-timeout"
                            | "wizard-interrupted" => StoragePhase::Connection,
                            "wizard-confirm" | "firmware-progress" | "wizard-complete" => {
                                StoragePhase::Progress
                            }
                            _ if screen == StudioScreen::Install => StoragePhase::Waiting,
                            _ => StoragePhase::Idle,
                        };
                        if name == "firmware-progress" {
                            studio.state.ram_activating = true;
                            studio.activation_progress =
                                Some(prismanta_flash::usb_service::ActivationProgress::Writing {
                                    done: 20,
                                    total: 44,
                                });
                        }
                        if name == "wizard-interrupted" {
                            use prismanta_flash::usb_watch::{Progress, ProgressState};
                            studio.usb_progress = Some(Progress {
                                done: 20,
                                total: 44,
                                state: ProgressState::Interrupted,
                            });
                        }
                        if matches!(name, "wizard-complete" | "wizard-restart") {
                            let mut layout = prismanta_lut::library::Layout {
                                language: crate::state::OsdLanguage::from(options.lang) as u8,
                                ..Default::default()
                            };
                            if name == "wizard-restart" {
                                layout.trigger = crate::state::FnShortcut {
                                    key: crate::state::TriggerKey::Fn2,
                                    hold: true,
                                }
                                .wire_id();
                            }
                            studio.state.accept_sync(
                                std::path::Path::new("snapshot"),
                                layout,
                                Default::default(),
                            );
                        }
                        if name == "wizard-complete" {
                            use prismanta_flash::usb_watch::{Progress, ProgressState};
                            studio.usb_progress = Some(Progress {
                                done: 44,
                                total: 44,
                                state: ProgressState::Installed,
                            });
                        }
                        if options.slots {
                            studio.state.selected_slot_mut().modified = true;
                            studio.state.selected_slot_mut().params.strength = 72.;
                        }
                        if options.linked && screen == StudioScreen::Luts {
                            studio.select_reference_photo(1, cx);
                        }
                        cx.notify();
                    });
                    handle.update(cx, |_, window, cx| {
                        if name.starts_with("gr-") {
                            view.update(cx, |studio, cx| {
                                let state = &studio.state;
                                let index = state
                                    .slots
                                    .iter()
                                    .position(|slot| {
                                        state.film_presets[slot.preset_index].id == name
                                    })
                                    .expect("GR film preset");
                                studio.select_slot(index, window, cx);
                                studio.slot_scroll.scroll_to_item(index);
                            });
                        }
                        window.refresh();
                        window.draw(cx).clear(cx);
                    })?;
                    // Let the longest welcome transition and asynchronous assets settle.
                    cx.background_executor()
                        .timer(Duration::from_millis(360))
                        .await;
                    for _ in 0..200 {
                        if !view.read_with(cx, |studio, _| {
                            studio.preview_running || studio.home_previews.loading()
                        }) {
                            break;
                        }
                        cx.background_executor()
                            .timer(Duration::from_millis(25))
                            .await;
                    }
                    if view.read_with(cx, |studio, _| {
                        studio.preview_running || studio.home_previews.loading()
                    }) {
                        return Err(std::io::Error::new(
                            std::io::ErrorKind::TimedOut,
                            "preview timed out",
                        )
                        .into());
                    }
                    if options.slots {
                        handle.update(cx, |_, window, cx| check_drag(&view, window, cx))??;
                    }
                    if name == "lut-drag" {
                        handle.update(cx, |_, window, cx| check_lut_drag(&view, window, cx))??;
                    }
                    if name == "film-remove" {
                        handle.update(cx, |_, window, cx| {
                            let row = view.read(cx).slot_scroll.bounds_for_item(1).unwrap();
                            let remove = point(row.right() - px(18.), row.center().y);
                            let before = view.read(cx).state.slots.len();
                            pointer_action(remove, remove, window, cx);
                            let state = &view.read(cx).state;
                            assert_eq!(state.slots.len(), before - 1);
                            assert_eq!(state.selected_slot_idx, 0);
                        })?;
                    }
                    let image = handle.update(cx, |_, window, cx| {
                        window.refresh();
                        window.draw(cx).clear(cx);

                        window.render_to_image()
                    })??;
                    let name = if options.slots { "slots" } else { name };
                    let path = options.directory.join(format!("{name}.png"));
                    image.save(&path)?;
                    println!("{} × {}  {}", image.width(), image.height(), path.display());
                    if let Some((sim, panel)) = &linked {
                        let image = sim.update(cx, |_, window, cx| {
                            window.refresh();
                            window.draw(cx).clear(cx);
                            window.render_to_image()
                        })??;
                        panel.read_with(cx, |app, _| app.check_frame())?;
                        image.save(options.directory.join(format!("{name}-sim.png")))?;
                    }
                }
                Ok(())
            }
            .await;
            if let Err(err) = result {
                eprintln!("Studio snapshot failed: {err:#}");
                std::process::exit(1);
            }
            cx.update(|cx| cx.quit());
        })
        .detach();
    });
}

// Exercise the same hit testing and GPUI drag threshold as a real pointer.
fn pointer_action(start: Point<Pixels>, end: Point<Pixels>, window: &mut Window, cx: &mut App) {
    window.simulate_mouse_move(start, cx);
    window.draw(cx).clear(cx);
    window.dispatch_event(
        MouseDownEvent {
            button: MouseButton::Left,
            position: start,
            ..Default::default()
        }
        .to_platform_input(),
        cx,
    );
    for position in [start + point(px(0.), px(10.)), end] {
        if start == end {
            break;
        }
        window.dispatch_event(
            MouseMoveEvent {
                position,
                pressed_button: Some(MouseButton::Left),
                ..Default::default()
            }
            .to_platform_input(),
            cx,
        );
        window.draw(cx).clear(cx);
    }
    window.dispatch_event(
        MouseUpEvent {
            button: MouseButton::Left,
            position: end,
            ..Default::default()
        }
        .to_platform_input(),
        cx,
    );
    window.refresh();
    window.draw(cx).clear(cx);
}

fn check_lut_drag(view: &Entity<PrismantaStudio>, window: &mut Window, cx: &mut App) -> Result<()> {
    let quick_ids = |cx: &App| {
        view.read(cx)
            .state
            .luts
            .iter()
            .filter(|e| e.visible() && e.in_camera)
            .map(|e| e.id.clone())
            .collect::<Vec<_>>()
    };
    let selected = view.read(cx).state.selected_lut().unwrap().id.clone();
    let mut expected = quick_ids(cx);
    let (bounds, height) = {
        let scroll = view.read(cx).enabled_scroll.0.borrow();
        (
            scroll.base_handle.bounds(),
            scroll.last_item_size.unwrap().contents.height / expected.len() as f32,
        )
    };
    let grip = bounds.origin + point(px(12.), height / 2.);
    pointer_action(grip, grip + point(px(0.), height * 2.), window, cx);
    expected[..3].rotate_left(1);
    if quick_ids(cx) != expected {
        return Err(std::io::Error::other("Quick LUT drag failed").into());
    }
    let remove = point(bounds.right() - px(18.), grip.y);
    pointer_action(remove, remove, window, cx);
    expected.remove(0);
    if quick_ids(cx) != expected || view.read(cx).state.selected_lut().unwrap().id != selected {
        return Err(std::io::Error::other("Quick LUT removal or preview selection failed").into());
    }
    Ok(())
}

fn check_drag(view: &Entity<PrismantaStudio>, window: &mut Window, cx: &mut App) -> Result<()> {
    let scroll = view.read(cx).slot_scroll.clone();
    let row = |index| {
        scroll
            .bounds_for_item(index)
            .ok_or_else(|| std::io::Error::other("Missing camera slot"))
    };
    let first = row(0)?;
    let target = row(2)?;
    pointer_action(first.center(), target.center(), window, cx);
    let state = &view.read(cx).state;
    if state.selected_slot_idx != 2
        || state.film_presets[state.selected_slot().preset_index].id != "classic-neg"
        || state.selected_slot().params.strength != 72.
        || !state.selected_slot().modified
        || row(2)?.size != target.size
        || row(0)?.size != first.size
    {
        return Err(std::io::Error::other("Slot drag or layout check failed").into());
    }
    println!("Moved slot 01 to 03, row size {:?}", target.size);
    Ok(())
}

#[cfg(test)]
mod tests {
    #[test]
    fn snapshot_sizes_match_studio_minimum() {
        assert_eq!(super::dimensions("960x640"), Some((960, 640)));
        assert_eq!(super::dimensions("1220x760"), Some((1220, 760)));
        for bad in [
            "0x0",
            "959x760",
            "960x639",
            "1220x",
            "3841x2160",
            "1220x760/dir",
        ] {
            assert!(super::dimensions(bad).is_none());
        }
    }
}
