use super::{MIB, Product, Version, firmware_version};
use anyhow::{Context, Result, ensure};
use prismanta_flash::install::LoaderImage;
use std::{
    fs,
    io::{self, Cursor, Read, Write},
    path::Path,
};
use zip::{ZipArchive, ZipWriter, write::SimpleFileOptions};

pub(crate) const APP: &str = "prismanta-studio.exe";
pub(crate) const FILES: &[&str] = &[
    "prismanta-sim.exe",
    "prismanta_sim.dll",
    APP,
    "G100DLDR.BIN",
    "G100DLDR.BIN.version",
    "NOVA-LICENSE.txt",
    "Barlow-OFL.txt",
    "NotoSansSC-OFL.txt",
    "README.md",
    "README.zh-CN.md",
    "manifest.json",
];
const MANIFEST: &str = "manifest.json";

fn files(product: Product) -> &'static [&'static str] {
    match product {
        Product::Studio => FILES,
        Product::Firmware => &FILES[3..],
    }
}

#[derive(serde::Serialize, serde::Deserialize)]
struct Manifest {
    tag: String,
    camera: String,
    stock: String,
    layout: String,
    firmware: String,
}
fn manifest(product: Product, version: &Version, fw: &Version) -> Manifest {
    Manifest {
        tag: format!("{}{version}", product.prefix()),
        camera: "DC-G100D".into(),
        stock: "1.5/MC3231".into(),
        layout: "PMS2".into(),
        firmware: fw.to_string(),
    }
}

fn validate_loader(dir: &Path) -> Result<Version> {
    let path = dir.join("G100DLDR.BIN");
    let image = LoaderImage::read(&path)?;
    let v = image
        .version()
        .and_then(firmware_version)
        .context("Missing G100D version")?;
    let bytes = fs::read(path)?;
    let label = format!("Prismanta v{v}\0PRISM:LIB3\0");
    ensure!(
        image.supports_library() && bytes.windows(label.len()).any(|w| w == label.as_bytes()),
        "Incompatible firmware"
    );
    use sha2::{Digest, Sha256};
    let stamp = fs::read_to_string(dir.join("G100DLDR.BIN.version"))?;
    ensure!(
        stamp
            .trim()
            .eq_ignore_ascii_case(&format!("{v} {}", hex::encode(Sha256::digest(bytes)))),
        "Firmware stamp mismatch"
    );
    Ok(v)
}

/// Build from a strict allowlist. Never include local preferences, keys or diagnostic binaries.
pub fn bundle(product: Product, version: &Version, dir: &Path, out: &Path) -> Result<()> {
    let fw = validate_loader(dir)?;
    ensure!(
        product != Product::Firmware || fw == *version,
        "Firmware tag mismatch"
    );
    let mut zip = ZipWriter::new(Cursor::new(Vec::new()));
    for name in files(product) {
        zip.start_file(
            *name,
            SimpleFileOptions::default().compression_method(zip::CompressionMethod::Deflated),
        )?;
        if *name == MANIFEST {
            zip.write_all(&serde_json::to_vec_pretty(&manifest(
                product, version, &fw,
            ))?)?;
        } else {
            io::copy(
                &mut fs::File::open(dir.join(name)).with_context(|| name.to_string())?,
                &mut zip,
            )?;
        }
    }
    let data = zip.finish()?.into_inner();
    let check = tempfile::tempdir_in(out)?;
    verify(&data, product, Some(version), check.path())?;
    let name = product.archive(version);
    fs::write(out.join(&name), &data)?;
    use sha2::{Digest, Sha256};
    fs::write(
        out.join(format!("{name}.sha256")),
        format!("{}  {name}\n", hex::encode(Sha256::digest(&data))),
    )?;
    Ok(())
}

pub(crate) fn verify(
    data: &[u8],
    product: Product,
    expected: Option<&Version>,
    dir: &Path,
) -> Result<()> {
    ensure!(data.len() as u64 <= product.limit());
    let mut zip = ZipArchive::new(Cursor::new(data))?;
    ensure!(
        zip.len() == files(product).len(),
        "Unexpected archive entries"
    );
    let mut budget = product.limit() * 3;
    for name in files(product) {
        let file = zip.by_name(name)?;
        let size = file.size();
        ensure!(file.is_file() && !file.is_symlink() && size > 0 && size <= budget);
        if !name.ends_with(".exe") && !name.ends_with(".dll") {
            ensure!(size <= MIB);
        }
        budget -= size;
        // Only create known, flat file names in a new directory.
        let mut output = fs::File::create_new(dir.join(name))?;
        ensure!(io::copy(&mut file.take(size + 1), &mut output)? == size);
        output.sync_all()?;
        if name.ends_with(".exe") || name.ends_with(".dll") {
            let mut magic = [0; 2];
            fs::File::open(dir.join(name))?.read_exact(&mut magic)?;
            ensure!(&magic == b"MZ", "Invalid Windows executable");
        }
    }
    let info: Manifest = serde_json::from_slice(&fs::read(dir.join(MANIFEST))?)?;
    let fw = validate_loader(dir)?;
    let required = manifest(product, expected.unwrap_or(&fw), &fw);
    ensure!(
        info.tag == required.tag
            && info.firmware == required.firmware
            && info.stock == required.stock
            && info.layout == required.layout
            && info.camera == required.camera
            && (product != Product::Firmware || expected.is_none_or(|v| v == &fw)),
        "Wrong product, camera, version or layout"
    );
    Ok(())
}
