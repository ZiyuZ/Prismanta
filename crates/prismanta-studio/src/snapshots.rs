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
    if page == "linked" {
        pages.insert(1, ("films-off", StudioScreen::Films));
    }
    if page == "firmware-progress" {
        pages.push(("firmware-progress", StudioScreen::Install));
    }
    if page == "usb-setup" {
        pages.push(("usb-setup", StudioScreen::Install));
    }
    if page == "fn4" {
        pages.extend([("wizard-fn4", StudioScreen::Install)]);
    }
    if page == "wizard" {
        pages.extend([
            ("firmware", StudioScreen::Firmware),
            ("wizard-connect", StudioScreen::Install),
            ("wizard-write", StudioScreen::Install),
            ("wizard-eject", StudioScreen::Install),
            ("wizard-fn4", StudioScreen::Install),
            ("wizard-connection", StudioScreen::Install),
            ("firmware-progress", StudioScreen::Install),
            ("firmware-timeout", StudioScreen::Install),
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
            "Usage: just snap [all|welcome|home|films|luts|firmware|wizard-connect|firmware-progress|wizard|usb-setup|fn4|linked|slots] [light|dark] [zh|en] [WIDTHxHEIGHT]"
        );
        std::process::exit(2);
    };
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
                    if name == "films-off" {
                        handle.update(cx, |_, window, cx| {
                            view.update(cx, |studio, cx| {
                                let blank = studio
                                    .state
                                    .slots
                                    .iter()
                                    .position(|s| s.film_id.is_none())
                                    .expect("snapshot defaults include an empty film slot");
                                studio.select_slot(blank, window, cx);
                            });
                        })?;
                    }
                    view.update(cx, |studio, cx| {
                        use crate::views::firmware::StoragePhase;
                        studio.navigate_to(screen, cx);
                        studio.previous_read_timeout = name == "firmware-timeout";
                        studio.storage = match name {
                            "wizard-write" => StoragePhase::Preview(false),
                            "wizard-eject" => StoragePhase::Preview(true),
                            "wizard-fn4" => StoragePhase::Fn4,
                            "wizard-connection" => StoragePhase::Connection,
                            "firmware-progress" | "firmware-timeout" => StoragePhase::Progress,
                            _ if screen == StudioScreen::Install => StoragePhase::Waiting,
                            _ => StoragePhase::Idle,
                        };
                        if name == "firmware-progress" {
                            use prismanta_flash::usb_watch::{Progress, ProgressState};
                            studio.usb_progress = Some(Progress {
                                done: 20,
                                total: 44,
                                state: ProgressState::Checked,
                            });
                        }
                        if options.slots {
                            studio.state.assign_film_to_selected_slot("kodachrome-64");
                            studio.state.selected_slot_mut().modified = true;
                            studio.state.selected_slot_mut().params.strength = 72.;
                        }
                        if options.linked && screen == StudioScreen::Luts {
                            studio.select_reference_photo(1, cx);
                        }
                        cx.notify();
                    });
                    handle.update(cx, |_, window, cx| {
                        window.refresh();
                        window.draw(cx).clear(cx);
                    })?;
                    // Let the longest welcome transition and asynchronous assets settle.
                    cx.background_executor()
                        .timer(Duration::from_millis(360))
                        .await;
                    for _ in 0..200 {
                        if !view.read_with(cx, |studio, _| studio.preview_running) {
                            break;
                        }
                        cx.background_executor()
                            .timer(Duration::from_millis(25))
                            .await;
                    }
                    if view.read_with(cx, |studio, _| studio.preview_running) {
                        return Err(std::io::Error::new(
                            std::io::ErrorKind::TimedOut,
                            "preview timed out",
                        )
                        .into());
                    }
                    if options.slots {
                        handle.update(cx, |_, window, cx| check_drag(&view, window, cx))??;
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
fn check_drag(view: &Entity<PrismantaStudio>, window: &mut Window, cx: &mut App) -> Result<()> {
    let scroll = view.read(cx).slot_scroll.clone();
    let row = |index| {
        scroll
            .bounds_for_item(index)
            .ok_or_else(|| std::io::Error::other("Missing camera slot"))
    };
    let first = row(0)?;
    let target = row(2)?;
    let start = first.center();
    let end = target.center();
    window.simulate_mouse_move(start, cx);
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
    let state = &view.read(cx).state;
    if state.selected_slot_idx != 2
        || state.selected_slot().film_id != Some("kodachrome-64")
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
