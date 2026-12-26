use image::ExtendedColorType;
use image::codecs::ico::{IcoEncoder, IcoFrame};
use resvg::{tiny_skia, usvg};
use std::{env, fs, path::PathBuf};

fn main() -> Result<(), Box<dyn std::error::Error>> {
    if env!("CARGO_PKG_NAME") == "prismanta-sim" {
        println!("cargo:rerun-if-changed=../../third_party/nova");
        println!("cargo:rerun-if-changed=../../firmware/core/include/prismanta_photo.h");
        println!("cargo:rerun-if-changed=src/photo.c");
        cc::Build::new()
            .file("src/photo.c")
            .file("../../third_party/nova/canister.c")
            .define("PM_STUDIO_LABEL_AA", None)
            .std("c11")
            .opt_level(2)
            .compile("prismanta_canister");
    }
    println!("cargo:rerun-if-changed=../../docs/assets/Prismanta-symbol.svg");
    println!("cargo:rerun-if-changed=../desktop/app.rc");
    println!("cargo:rerun-if-changed=Cargo.toml");
    let out = PathBuf::from(env::var_os("OUT_DIR").unwrap());
    if env!("CARGO_PKG_NAME") == "prismanta-studio" {
        println!("cargo:rerun-if-env-changed=PRISMANTA_USB_HELPER");
        println!("cargo:rustc-check-cfg=cfg(usb_helper)");
        if let Some(path) = env::var_os("PRISMANTA_USB_HELPER") {
            println!("cargo:rerun-if-changed={}", path.to_string_lossy());
            println!("cargo:rustc-cfg=usb_helper");
        }
        // Rasterize the detailed camera illustration once, before its first frame.
        let path = "assets/g100d-fn4.svg";
        println!("cargo:rerun-if-changed={path}");
        let camera = usvg::Tree::from_data(&fs::read(path)?, &usvg::Options::default())?;
        let size = camera.size().to_int_size();
        let mut pixmap = tiny_skia::Pixmap::new(size.width(), size.height()).unwrap();
        resvg::render(
            &camera,
            tiny_skia::Transform::identity(),
            &mut pixmap.as_mut(),
        );
        fs::write(out.join("g100d-fn4.png"), pixmap.encode_png()?)?;
    }
    let symbol = include_str!("../../docs/assets/Prismanta-symbol.svg");
    let badge = if env!("CARGO_PKG_NAME") == "prismanta-sim" {
        r##"<circle cx="940" cy="940" r="234" fill="#2063df" stroke="white" stroke-width="46"/>
        <path d="M868 819 L1065 940 L868 1061 Z" fill="white" stroke="white"
              stroke-width="20" stroke-linejoin="round"/>"##
    } else {
        ""
    };
    // Keep the original full-colour mark legible on both light and dark desktops.
    let svg = format!(
        r##"<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1200 1200" width="1200" height="1200">
      <defs><linearGradient id="tile" x2="0.25" y2="1">
        <stop stop-color="#ffffff"/><stop offset="1" stop-color="#d8eaff"/>
      </linearGradient></defs>
      <rect x="12" y="12" width="1176" height="1176" rx="282"
            fill="url(#tile)" stroke="#91afcd" stroke-width="12"/>
      <g transform="translate(0 126)">{symbol}</g>
      {badge}
    </svg>"##
    );
    let tree = usvg::Tree::from_str(&svg, &usvg::Options::default())?;
    let windows = env::var("CARGO_CFG_TARGET_OS")? == "windows";
    let mut frames = Vec::new();
    for side in [16, 20, 24, 32, 40, 48, 64, 96, 128, 256] {
        if !windows && side != 96 {
            continue;
        }
        let mut pixmap = tiny_skia::Pixmap::new(side, side).unwrap();
        let scale = side as f32 / tree.size().width();
        resvg::render(
            &tree,
            tiny_skia::Transform::from_scale(scale, scale),
            &mut pixmap.as_mut(),
        );
        let png = pixmap.encode_png()?;
        if side == 96 {
            fs::write(out.join("app.png"), &png)?;
        }
        frames.push(IcoFrame::with_encoded(
            png,
            side,
            side,
            ExtendedColorType::Rgba8,
        )?);
    }
    if windows {
        IcoEncoder::new(fs::File::create(out.join("app.ico"))?).encode_images(&frames)?;
        let version = env!("CARGO_PKG_VERSION");
        let name = env!("CARGO_PKG_NAME");
        let product = match name {
            "prismanta-sim" => "Prismanta Camera Simulator",
            "prismanta-studio" => "Prismanta Studio",
            _ => unreachable!(),
        };
        let rc = include_str!("app.rc")
            .replace("@PRODUCT@", product)
            .replace("@NAME@", name)
            .replace(
                "@ICON@",
                &out.join("app.ico").to_string_lossy().replace('\\', "/"),
            )
            .replace("@VERSION@", version)
            .replace(
                "@NUMERIC@",
                &format!(
                    "{},{},{},0",
                    env!("CARGO_PKG_VERSION_MAJOR"),
                    env!("CARGO_PKG_VERSION_MINOR"),
                    env!("CARGO_PKG_VERSION_PATCH")
                ),
            );
        let path = out.join("app.rc");
        fs::write(&path, rc)?;
        embed_resource::compile(path, embed_resource::NONE).manifest_required()?;
    }
    Ok(())
}
