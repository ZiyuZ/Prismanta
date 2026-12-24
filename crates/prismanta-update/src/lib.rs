//! Release discovery and portable installation.
mod archive;
#[cfg(test)]
mod tests;
mod windows;
use anyhow::{Context, Result, ensure};
pub use archive::bundle;
use prismanta_flash::install::{CardFirmware, LoaderImage};
use semver::Version;
use serde::Deserialize;
use sha2::{Digest, Sha256};
use std::{
    fs,
    path::{Path, PathBuf},
    time::Duration,
};
pub use windows::{acknowledge_restart, install_studio};

const REPO: &str = "ZiyuZ/Prismanta";
const CACHE: &str = ".prismanta-firmware";
const MIB: u64 = 1024 * 1024;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Product {
    Studio,
    Firmware,
}

impl Product {
    pub fn prefix(self) -> &'static str {
        match self {
            Self::Studio => "studio-v",
            Self::Firmware => "firmware-g100d-v",
        }
    }
    pub fn archive(self, version: &Version) -> String {
        match self {
            Self::Studio => format!("Prismanta-Studio-{version}-windows-x64.zip"),
            Self::Firmware => format!("Prismanta-G100D-{version}.zip"),
        }
    }
    fn limit(self) -> u64 {
        match self {
            Self::Studio => 192 * MIB,
            Self::Firmware => 2 * MIB,
        }
    }
}

#[derive(Clone, Debug)]
pub struct Release {
    pub version: Version,
    product: Product,
    digest: [u8; 32],
    size: u64,
}
#[derive(Default, Debug)]
pub struct Updates {
    pub studio: Option<Release>,
    pub firmware: Option<Release>,
}
#[derive(Deserialize)]
struct Listing {
    tag_name: String,
    draft: bool,
    prerelease: bool,
    assets: Vec<Asset>,
}
#[derive(Deserialize)]
struct Asset {
    name: String,
    size: u64,
    digest: Option<String>,
    state: String,
}

fn firmware_version(s: &str) -> Option<Version> {
    let v = Version::parse(s).ok()?;
    (v.pre.is_empty()
        && v.build.is_empty()
        && v.major <= 99999
        && v.minor <= 99999
        && v.patch <= 99999)
        .then_some(v)
}

pub fn newer_than_card(local: Option<&str>, card: Option<&CardFirmware>) -> bool {
    if let Some(CardFirmware::Version(current)) = card {
        return local
            .and_then(firmware_version)
            .zip(firmware_version(current))
            .is_some_and(|(a, b)| a > b);
    }
    false
}

pub fn would_downgrade(selected: Option<&str>, card: Option<&CardFirmware>) -> bool {
    if let Some(CardFirmware::Version(installed)) = card {
        return firmware_version(installed).is_some_and(|v| {
            selected
                .and_then(firmware_version)
                .is_none_or(|next| next < v)
        });
    }
    false
}

impl Updates {
    fn consider(&mut self, listing: Listing, current: &Version) {
        if listing.draft || (listing.prerelease && current.pre.is_empty()) {
            return;
        }
        for product in [Product::Studio, Product::Firmware] {
            let Some(s) = listing.tag_name.strip_prefix(product.prefix()) else {
                continue;
            };
            let Some(version) = (match product {
                Product::Studio => Version::parse(s).ok(),
                Product::Firmware => firmware_version(s),
            }) else {
                continue;
            };
            if !version.build.is_empty() || (!version.pre.is_empty() && current.pre.is_empty()) {
                continue;
            }
            let dest = match product {
                Product::Studio if version <= *current => continue,
                Product::Studio => &mut self.studio,
                Product::Firmware => &mut self.firmware,
            };
            if dest.as_ref().is_some_and(|old| old.version >= version) {
                continue;
            }
            let name = product.archive(&version);
            let Some(asset) = listing
                .assets
                .iter()
                .find(|a| a.name == name && a.state == "uploaded")
            else {
                continue;
            };
            if asset.size == 0 || asset.size > product.limit() {
                continue;
            }
            let Some(digest) = asset
                .digest
                .as_deref()
                .and_then(|d| d.strip_prefix("sha256:"))
                .and_then(|d| hex::decode(d).ok())
                .and_then(|d| d.try_into().ok())
            else {
                continue;
            };
            *dest = Some(Release {
                product,
                version,
                digest,
                size: asset.size,
            });
        }
    }
}

fn get(url: &str, max: u64) -> Result<Vec<u8>> {
    let timeout = if max > 10 * MIB { 180 } else { 15 };
    let agent = ureq::Agent::config_builder()
        .https_only(true)
        .max_redirects(4)
        .timeout_global(Some(Duration::from_secs(timeout)))
        .build()
        .new_agent();
    let mut response = agent
        .get(url)
        .header("User-Agent", "Prismanta-Studio")
        .call()?;
    read_body(response.body_mut(), max)
}

fn read_body(body: &mut ureq::Body, max: u64) -> Result<Vec<u8>> {
    // ureq rejects the next read at the limit, even if it would return EOF.
    // Leave room for that probe, while keeping our size cap inclusive.
    let bytes = body
        .with_config()
        .limit(max.saturating_add(1))
        .read_to_vec()?;
    ensure!(bytes.len() as u64 <= max, "Response exceeds {max} bytes");
    Ok(bytes)
}

/// Use public release metadata only. Never transmit camera data or credentials.
pub fn check(current: &str) -> Result<Updates> {
    let current = Version::parse(current)?;
    let mut result = Updates::default();
    for page in 1..=10 {
        let url = format!("https://api.github.com/repos/{REPO}/releases?per_page=100&page={page}");
        let list: Vec<Listing> = serde_json::from_slice(&get(&url, 10 * MIB)?)?;
        let done = list.len() < 100;
        for listing in list {
            result.consider(listing, &current);
        }
        if done {
            return Ok(result);
        }
    }
    anyhow::bail!("Incomplete release listing")
}

impl Release {
    fn download(&self, dir: &Path) -> Result<Vec<u8>> {
        let name = self.product.archive(&self.version);
        // Construct the URL ourselves. Never follow a link supplied in release notes.
        let url = format!(
            "https://github.com/{REPO}/releases/download/{}{}/{name}",
            self.product.prefix(),
            self.version
        );
        let data = get(&url, self.size)?;
        self.verify_download(&data, dir)?;
        Ok(data)
    }
    fn verify_download(&self, data: &[u8], dir: &Path) -> Result<()> {
        ensure!(
            data.len() as u64 == self.size && Sha256::digest(data)[..] == self.digest,
            "Wrong release digest"
        );
        archive::verify(data, self.product, Some(&self.version), dir)
    }
}

fn location() -> Result<PathBuf> {
    Ok(std::env::current_exe()?
        .parent()
        .context("Application folder")?
        .to_owned())
}

fn cached(dir: &Path) -> Result<LoaderImage> {
    use std::io::Read;
    let mut bytes = Vec::new();
    fs::File::open(dir.join(CACHE))?
        .take(Product::Firmware.limit() + 33)
        .read_to_end(&mut bytes)?;
    let stage = tempfile::tempdir_in(dir)?;
    // Recheck the cached download on every use, including offline launches.
    ensure!(bytes.len() > 32 && Sha256::digest(&bytes[32..])[..] == bytes[..32]);
    archive::verify(&bytes[32..], Product::Firmware, None, stage.path())?;
    Ok(LoaderImage::read(
        &stage.path().join(prismanta_flash::LOADER_FILENAME),
    )?)
}

fn version(image: &LoaderImage) -> Option<Version> {
    image.version().and_then(firmware_version)
}

/// An older Studio bundle must never downgrade a separately downloaded loader.
pub fn preferred_loader() -> Result<LoaderImage> {
    let bundled = LoaderImage::bundled()
        .ok()
        .filter(LoaderImage::supports_library);
    if let Ok(image) = cached(&location()?)
        && version(&image) > bundled.as_ref().and_then(version)
    {
        return Ok(image);
    }
    bundled.context("No compatible firmware")
}

/// Download to the application directory only. Publishing to a camera is a separate action.
pub fn cache_firmware(release: &Release) -> Result<String> {
    use std::io::Write;
    ensure!(release.product == Product::Firmware);
    if let Some(v) = preferred_loader().ok().as_ref().and_then(version)
        && v >= release.version
    {
        return Ok(v.to_string());
    }
    let dir = location()?;
    let stage = tempfile::tempdir_in(&dir)?;
    let bytes = release.download(stage.path())?;
    let mut file = tempfile::NamedTempFile::new_in(&dir)?;
    file.write_all(&release.digest)?;
    file.write_all(&bytes)?;
    file.as_file().sync_all()?;
    file.persist(dir.join(CACHE))?;
    Ok(release.version.to_string())
}

/// For the packaging tool. Pin the latest published compatible firmware at build time.
pub fn latest_firmware(studio: &str, dir: &Path) -> Result<Version> {
    let fw = check(studio)?
        .firmware
        .context("Publish a G100D release first")?;
    let temp = tempfile::tempdir_in(dir)?;
    fw.download(temp.path())?;
    for file in ["G100DLDR.BIN", "G100DLDR.BIN.version"] {
        fs::copy(temp.path().join(file), dir.join(file))?;
    }
    Ok(fw.version)
}
