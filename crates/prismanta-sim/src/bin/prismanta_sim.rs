#![cfg_attr(target_os = "windows", windows_subsystem = "windows")]
use gpui_kit::{
    component::{Theme, ThemeMode},
    *,
};
use prismanta_sim::ui::{configure_crisp_ui_font, open_simulator};
use std::{path::PathBuf, time::Duration};
fn main() {
    let mut args = std::env::args().skip(1);
    let mut dll_arg: Option<PathBuf> = None;
    let mut lut_arg: Option<PathBuf> = None;
    let mut check_ui = false;
    #[cfg(feature = "snapshots")]
    let mut snapshot = false;

    while let Some(arg) = args.next() {
        match arg.as_str() {
            "--dll" => dll_arg = args.next().map(PathBuf::from),
            "--lut" | "--card" => lut_arg = args.next().map(PathBuf::from),
            "--check-ui" => check_ui = true,
            #[cfg(feature = "snapshots")]
            "--snap" => {
                check_ui = true;
                snapshot = true;
            }
            _ => {}
        }
    }

    let fixture = if check_ui && lut_arg.is_none() {
        let path = prismanta_sim::card::seed(&format!("sim-check-{}", std::process::id()))
            .expect("simulation card");
        lut_arg = Some(path.clone());
        Some(path)
    } else {
        None
    };
    application().with_assets(assets::Assets).run(move |cx| {
        init(cx);
        Theme::change(ThemeMode::Dark, None, cx);

        let target = size(px(1200.0), px(680.0));
        configure_crisp_ui_font(cx);
        let opened = open_simulator(false, check_ui, dll_arg.clone(), lut_arg.clone(), cx);
        if !check_ui {
            opened.detach_and_log_err(cx);
            return;
        }

        // Exercise the real UI thread and its default stack, outside the test harness.
        cx.spawn(async move |cx| {
            let result: Result<()> = async {
                let (handle, view) = opened.await?;
                handle.update(cx, |_, window, _| window.resize(target))?;
                for _ in 0..80 {
                    cx.background_executor()
                        .timer(Duration::from_millis(16))
                        .await;
                    let size = handle.update(cx, |_, window, _| window.viewport_size())?;
                    if (size.width - target.width).abs() <= px(1.)
                        && (size.height - target.height).abs() <= px(1.)
                    {
                        break;
                    }
                }
                handle.update(cx, |_, window, cx| {
                    window.refresh();
                    window.draw(cx).clear(cx);
                })?;
                view.read_with(cx, |app, _| app.check_frame())?;
                #[cfg(feature = "snapshots")]
                if snapshot {
                    let dir = std::env::current_exe()?.with_file_name("screenshots");
                    std::fs::create_dir_all(&dir)?;
                    for name in [
                        "simulator.png",
                        "simulator-off.png",
                        "simulator-dials.png",
                        "simulator-manage.png",
                        "simulator-library.png",
                    ] {
                        if name == "simulator-off.png" {
                            view.update(cx, |app, cx| app.send_key(prismanta_sim::SimKey::Set, cx));
                        }
                        if name == "simulator-dials.png" {
                            use prismanta_sim::SimKey::Set;
                            view.update(cx, |app, cx| app.send_key(Set, cx));
                            // Front twice to Tune, rear to Temperature, SET to edit.
                            handle.update(cx, |_, window, cx| {
                                let position = point(px(400.), px(300.));
                                window.simulate_mouse_move(position, cx);
                                for shift in [true, true, false] {
                                    window.dispatch_event(
                                        ScrollEvent {
                                            position,
                                            modifiers: Modifiers {
                                                shift,
                                                ..Default::default()
                                            },
                                            delta: ScrollDelta::Lines(if shift {
                                                point(-3., 0.)
                                            } else {
                                                point(0., -3.)
                                            }),
                                            ..Default::default()
                                        }
                                        .to_platform_input(),
                                        cx,
                                    );
                                }
                            })?;
                            view.update(cx, |app, cx| {
                                app.send_key(Set, cx);
                                app.send_key(prismanta_sim::SimKey::RearNext, cx);
                            });
                        }
                        if name == "simulator-manage.png" {
                            use prismanta_sim::SimKey::*;
                            view.update(cx, |app, cx| {
                                for key in [Set, FrontPrev, FrontPrev, Manage] {
                                    app.send_key(key, cx);
                                }
                            });
                        }
                        if name == "simulator-library.png" {
                            view.update(cx, |app, cx| app.send_key(prismanta_sim::SimKey::Set, cx));
                        }
                        let image = handle.update(cx, |_, window, cx| {
                            window.refresh();
                            window.draw(cx).clear(cx);
                            window.render_to_image()
                        })??;
                        let path = dir.join(name);
                        image.save(&path)?;
                        println!("{}", path.display());
                    }
                }
                Ok(())
            }
            .await;
            if let Some(path) = fixture {
                let _ = std::fs::remove_dir_all(path);
            }
            if let Err(err) = result {
                eprintln!("Simulator UI check failed: {err:#}");
                std::process::exit(1);
            }
            cx.update(|cx| cx.quit());
        })
        .detach();
    });
}
