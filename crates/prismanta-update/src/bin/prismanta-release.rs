//! Build and verify release ZIPs from an explicit set of files.
use anyhow::{Context, Result, ensure};
use prismanta_update::{Product, bundle, latest_firmware};
use semver::Version;
use std::{env, fs, path::PathBuf};

fn main() -> Result<()> {
    let args: Vec<_> = env::args().skip(1).collect();
    if args == ["check"] {
        let result = prismanta_update::check("0.0.0-alpha.1")?;
        println!(
            "Studio: {:?}, G100D: {:?}",
            result.studio.map(|r| r.version),
            result.firmware.map(|r| r.version)
        );
        return Ok(());
    }
    let [mode, tag, input, output] = args.as_slice() else {
        anyhow::bail!("Expected rehearsal|release TAG INPUT OUTPUT")
    };
    let dir = PathBuf::from(input);
    let out = PathBuf::from(output);
    fs::create_dir_all(&out)?;
    let product = if tag.starts_with(Product::Studio.prefix()) {
        Product::Studio
    } else {
        Product::Firmware
    };
    let version = Version::parse(tag.strip_prefix(product.prefix()).context("Unknown tag")?)?;
    ensure!(
        version.build.is_empty(),
        "Build metadata is not a release version"
    );
    ensure!(matches!(mode.as_str(), "release" | "rehearsal"));
    if mode == "release" && product == Product::Studio {
        let fw = latest_firmware(&version.to_string(), &dir)?;
        println!("Bundling G100D v{fw}");
    }
    bundle(product, &version, &dir, &out)?;
    println!("Verified {}", product.archive(&version));
    Ok(())
}
