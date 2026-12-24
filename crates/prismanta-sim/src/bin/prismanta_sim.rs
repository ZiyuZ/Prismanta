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
                    view.update(cx, |app, _| app.snapshot_menu(&dir))?;
                    for name in [
                        "simulator-ready.png",
                        "simulator-small.png",
                        "simulator.png",
                        "simulator-films.png",
                        "simulator-films-next.png",
                        "simulator-films-middle.png",
                        "simulator-films-last.png",
                        "simulator-settings.png",
                        "simulator-settings-en.png",
                        "simulator-off.png",
                        "simulator-category.png",
                        "simulator-luts.png",
                        "simulator-lut-active.png",
                        "simulator-dials.png",
                        "simulator-tune-scroll.png",
                        "simulator-quick.png",
                        "simulator-library.png",
                    ] {
                        if matches!(
                            name,
                            "simulator-ready.png" | "simulator-small.png" | "simulator.png"
                        ) {
                            view.update(cx, |app, cx| {
                                app.snapshot_startup(
                                    name == "simulator-ready.png",
                                    name == "simulator-small.png",
                                    cx,
                                )
                            });
                        }
                        use prismanta_sim::SimKey::*;
                        let keys: &[prismanta_sim::SimKey] = match name {
                            "simulator-films.png" => &[Set],
                            "simulator-films-next.png" => &[RearNext; 5],
                            "simulator-films-middle.png" => &[RearNext; 9],
                            "simulator-films-last.png" => &[RearNext; 6],
                            "simulator-settings.png" => &[Back, Left, Set],
                            "simulator-off.png" => &[Back, Right, Set, RearPrev],
                            "simulator-category.png" => &[FrontNext],
                            "simulator-luts.png" => &[Back, Right, Set],
                            "simulator-lut-active.png" => &[RearNext],
                            "simulator-dials.png" => &[Fn1, FrontNext, RearNext],
                            "simulator-tune-scroll.png" => &[Down, Down, Down],
                            "simulator-quick.png" => &[Back, Manage],
                            "simulator-library.png" => &[FrontNext],
                            _ => &[],
                        };
                        view.update(cx, |app, cx| {
                            if name == "simulator-settings-en.png" {
                                app.set_lang(prismanta_sim::SimLang::English, cx);
                            } else if name == "simulator-off.png" {
                                app.set_lang(prismanta_sim::SimLang::Chinese, cx);
                            }
                            for &key in keys {
                                app.send_key(key, cx);
                            }
                        });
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
