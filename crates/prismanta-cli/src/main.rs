use std::path::PathBuf;

use prismanta_flash::CameraModel;
use prismanta_flash::usb_service::{RamStepResult, UsbService};
use prismanta_flash::usb_watch::UsbLog;
use prismanta_sim::{SimEngine, SimKey, SimLang};

fn main() {
    let mut args = std::env::args().skip(1);
    let Some(cmd) = args.next() else {
        println!(
            "prismanta-cli (target: {:?}, sim: {}x{}, lut grid: {}^3)",
            CameraModel::LumixG100D,
            prismanta_sim::SIM_WIDTH,
            prismanta_sim::SIM_HEIGHT,
            prismanta_lut::CAMERA_LUT_GRID_SIZE,
        );
        println!("Usage:");
        println!("  prismanta-cli sim-smoke --dll <path> [--lut <path>] --out <dir>");
        println!("  prismanta-cli ram-status");
        println!("  prismanta-cli ram-watch [--once]  (read only)");
        println!("  prismanta-cli usb-watch [--once]  (passive enumeration only)");
        println!("  prismanta-cli ram-activate        (resumable RAM install)");
        return;
    };

    match cmd.as_str() {
        "sim-smoke" => {
            let mut dll: Option<PathBuf> = None;
            let mut lut: Option<PathBuf> = None;
            let mut out_dir = PathBuf::from("smoke_out");

            while let Some(arg) = args.next() {
                match arg.as_str() {
                    "--dll" => dll = args.next().map(PathBuf::from),
                    "--lut" => lut = args.next().map(PathBuf::from),
                    "--out" => {
                        if let Some(p) = args.next() {
                            out_dir = PathBuf::from(p);
                        }
                    }
                    _ => {}
                }
            }

            let Some(dll_path) = dll else {
                eprintln!("error: --dll <path> is required");
                std::process::exit(1);
            };

            let mut eng = match SimEngine::load(&dll_path, lut.as_deref()) {
                Ok(e) => e,
                Err(e) => {
                    eprintln!("error: {e}");
                    std::process::exit(1);
                }
            };

            eng.set_lang(SimLang::Chinese);
            if let Err(e) = eng.save_screenshot_png(100, &out_dir.join("01_home_zh.png")) {
                eprintln!("error: {e}");
                std::process::exit(1);
            }
            eng.send_key(SimKey::Set);
            if let Err(e) = eng.save_screenshot_png(100, &out_dir.join("02_enter_zh.png")) {
                eprintln!("error: {e}");
                std::process::exit(1);
            }
            eng.set_lang(SimLang::English);
            if let Err(e) = eng.save_screenshot_png(100, &out_dir.join("03_enter_en.png")) {
                eprintln!("error: {e}");
                std::process::exit(1);
            }
            println!("Saved 3 smoke captures to {}", out_dir.display());
        }
        "ram-watch" | "usb-watch" => {
            use prismanta_flash::usb_watch::{INTERVAL, UsbWatch};
            let once = match (args.next().as_deref(), args.next()) {
                (None, None) => false,
                (Some("--once"), None) => true,
                _ => {
                    eprintln!("Usage: prismanta-cli {cmd} [--once]");
                    std::process::exit(2);
                }
            };
            let start = std::time::Instant::now();
            let mut watch = if cmd == "usb-watch" {
                UsbWatch::passive()
            } else {
                UsbWatch::default()
            };
            loop {
                watch.poll(|event| println!("+{} ms {event:?}", start.elapsed().as_millis()));
                if once {
                    break;
                }
                std::thread::sleep(INTERVAL);
            }
        }
        "ram-status" => {
            let service = match UsbService::open() {
                Ok(s) => s,
                Err(e) => {
                    eprintln!("error: {e}");
                    std::process::exit(1);
                }
            };
            match service.inspect_ram_state() {
                Ok(status) => {
                    if status.installed {
                        println!(
                            "installed: {}/{} halfwords verified, mount hook patched",
                            status.done_halfwords, status.total_halfwords
                        );
                    } else {
                        println!(
                            "pending: {}/{} halfwords written ({} remaining), hook_stock={}",
                            status.done_halfwords,
                            status.total_halfwords,
                            status.remaining(),
                            status.hook_stock
                        );
                    }
                }
                Err(e) => {
                    eprintln!("error: {e}");
                    std::process::exit(1);
                }
            }
        }
        "ram-activate" => {
            if args.next().is_some() {
                eprintln!("Usage: prismanta-cli ram-activate");
                std::process::exit(2);
            }

            let service = match UsbService::open() {
                Ok(s) => s,
                Err(e) => {
                    eprintln!("error: {e}");
                    std::process::exit(1);
                }
            };
            let result = service.activate_ram_session();
            println!("service commands used: {}", service.command_count());
            let mut log = UsbLog::beside_executable();
            log.record(format_args!(
                "Session {{ commands: {} }}",
                service.command_count()
            ));
            log.record(format_args!("{result:?}"));
            match result {
                Ok(RamStepResult::Installed { total }) => {
                    println!(
                        "installed: {total}/{total} halfwords + mount hook verified. Unplug USB and power-switch the camera back ON."
                    );
                }
                Ok(RamStepResult::NeedReboot {
                    done,
                    total,
                    remaining,
                    written_this_session,
                    interrupted,
                }) => {
                    if let Some(reason) = interrupted {
                        println!(
                            "interrupted: {done}/{total} verified, {written_this_session} sent without read-back: {reason}"
                        );
                        std::process::exit(1);
                    } else {
                        println!(
                            "paused: {done}/{total} halfwords verified ({remaining} remaining). A fresh install needs two service sessions; power the camera OFF, then ON while holding Fn4+WB+DISP, reconnect USB, and run ram-activate again."
                        );
                    }
                }
                Err(e) => {
                    eprintln!("error: {e}");
                    std::process::exit(1);
                }
            }
        }
        _ => {
            eprintln!("Unknown command: {cmd}");
            std::process::exit(1);
        }
    }
}
