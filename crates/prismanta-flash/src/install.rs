//! Confirm an immutable loader image, then publish it last on the selected volume.
use super::{
    BOOT_RECORD, CARD_DIRECTORY, CARD_LOADER_PATH, CFG_BACKUP_FILENAME, CFG_FILENAME,
    LOADER_BACKUP_FILENAME, LOADER_FILENAME, LOADER_MAGIC, merged_cfg, ram_boot::LDR_WINDOW,
};
use sha2::{Digest, Sha256};
use std::{
    fs,
    io::{self, Read, Write},
    path::Path,
};

pub const UPDATE_REQUEST: &str = "PRISM/UPD.REQ";
const UPDATE_HEADER: &str = "prism-update-v1";

/// A healthy boot replaces the request with "done". Never infer that a
/// specific firmware is running just because the marker has disappeared.
pub fn update_pending(root: &Path) -> io::Result<bool> {
    let mut data = [0u8; 256];
    let mut file = match fs::File::open(root.join(UPDATE_REQUEST)) {
        Ok(file) => file,
        Err(e) if e.kind() == io::ErrorKind::NotFound => return Ok(false),
        Err(e) => return Err(e),
    };
    let n = file.read(&mut data)?;
    let first = data[..n].split(|&b| b == b'\n').next().unwrap_or_default();
    Ok(first.strip_suffix(b"\r").unwrap_or(first) == UPDATE_HEADER.as_bytes())
}

pub struct LoaderImage {
    bytes: Vec<u8>,
    version: Option<String>,
}

pub const INVALID_TARGET_MESSAGE: &str = "无法确认机内固件支持当前资源库，请先安装 Prismanta 固件";

fn valid_version(version: &str) -> bool {
    let mut fields = version.split('.');
    (0..3).all(|_| {
        fields.next().is_some_and(|field| {
            (1..=5).contains(&field.len()) && field.bytes().all(|b| b.is_ascii_digit())
        })
    }) && fields.next().is_none()
}

// The settings label in prismanta_core.c is part of the image itself.
// Ambiguous, malformed and unterminated labels must not identify a release.
fn embedded_version(bytes: &[u8]) -> Option<&str> {
    const LABEL: &[u8] = b"Prismanta v";
    let mut offsets = bytes
        .windows(LABEL.len())
        .enumerate()
        .filter_map(|(i, w)| (w == LABEL).then_some(i + LABEL.len()));
    let tail = &bytes[offsets.next()?..];
    let end = tail.iter().take(18).position(|byte| *byte == 0)?;
    let version = std::str::from_utf8(&tail[..end]).ok()?;
    (valid_version(version) && offsets.next().is_none()).then_some(version)
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum CardFirmware {
    Version(String),
    Unversioned,
    ActivationRequired,
    Missing,
    Unreadable,
}

/// The most recent boot record, independent of the loader currently on the card.
#[derive(Clone, Debug, PartialEq, Eq)]
pub enum LastBoot {
    Loaded(Option<String>),
    Safe,
    Skipped,
    Incomplete,
    Failed,
}

impl LastBoot {
    pub fn read(root: &Path) -> Option<Self> {
        let mut text = String::new();
        fs::File::open(root.join(BOOT_RECORD))
            .ok()?
            .take(64)
            .read_to_string(&mut text)
            .ok()?;
        match text.trim() {
            "safe" => Some(Self::Safe),
            "skipped" => Some(Self::Skipped),
            "starting" => Some(Self::Incomplete),
            "verify_fail" | "ui_fail" => Some(Self::Failed),
            "ok" => Some(Self::Loaded(None)),
            line => line
                .strip_prefix("ok ")
                .filter(|v| valid_version(v))
                .map(|v| Self::Loaded(Some(v.to_owned()))),
        }
    }
}

impl CardFirmware {
    /// Select a file update, never infer whether a RAM hook is still active.
    pub fn is_update(&self) -> bool {
        matches!(self, Self::Version(_))
    }

    /// A staged file alone cannot establish that the camera has ever started
    /// from this directory. The boot record is not proof of a running version.
    pub fn inspect(root: &Path) -> Self {
        match LoaderImage::read_bytes(&root.join(CARD_LOADER_PATH)) {
            Ok(_) if LastBoot::read(root).is_none() => Self::ActivationRequired,
            Ok(bytes) => embedded_version(&bytes)
                .map(|v| Self::Version(v.to_owned()))
                .unwrap_or(Self::Unversioned),
            Err(e)
                if e.kind() == io::ErrorKind::NotFound && root.join(LOADER_FILENAME).is_file() =>
            {
                Self::ActivationRequired
            }
            Err(e) if e.kind() == io::ErrorKind::NotFound => Self::Missing,
            Err(_) => Self::Unreadable,
        }
    }
}

// Optional display metadata for packaged builds. Never infer the camera's
// activation state or use the sidecar as authorization to install an image.
fn build_version(path: &Path, bytes: &[u8]) -> Option<String> {
    let mut manifest = String::new();
    fs::File::open(path.with_added_extension("version"))
        .ok()?
        .take(128)
        .read_to_string(&mut manifest)
        .ok()?;
    let (version, digest) = manifest.trim().split_once(' ')?;
    if !valid_version(version)
        || digest.len() != 64
        || !digest.bytes().all(|b| b.is_ascii_hexdigit())
    {
        return None;
    }
    for (i, byte) in Sha256::digest(bytes).iter().enumerate() {
        if u8::from_str_radix(&digest[i * 2..i * 2 + 2], 16).ok()? != *byte {
            return None;
        }
    }
    Some(version.to_owned())
}

impl LoaderImage {
    fn read_bytes(path: &Path) -> io::Result<Vec<u8>> {
        let mut bytes = Vec::new();
        fs::File::open(path)?
            .take(u64::from(LDR_WINDOW) + 1)
            .read_to_end(&mut bytes)?;
        // entry.S starts with the G100 header and a four-byte entry instruction.
        if !(8..=LDR_WINDOW as usize).contains(&bytes.len()) || !bytes.starts_with(LOADER_MAGIC) {
            return Err(io::Error::new(
                io::ErrorKind::InvalidData,
                "无效的 G100D 固件文件",
            ));
        }
        Ok(bytes)
    }

    pub fn bundled() -> io::Result<Self> {
        Self::read(&std::env::current_exe()?.with_file_name(LOADER_FILENAME))
    }

    pub fn read(path: &Path) -> io::Result<Self> {
        let bytes = Self::read_bytes(path)?;
        let version = embedded_version(&bytes)
            .map(str::to_owned)
            .or_else(|| build_version(path, &bytes));
        Ok(Self { bytes, version })
    }

    pub fn version(&self) -> Option<&str> {
        self.version.as_deref()
    }

    /// Verify the actual resource format marker independently of release metadata.
    pub fn supports_library(&self) -> bool {
        const MARKER: &[u8] = b"\0PRISM:LIB3\0";
        self.bytes.windows(MARKER.len()).any(|w| w == MARKER)
    }

    pub fn check_library_target(root: &Path, installing: Option<&Self>) -> io::Result<()> {
        let compatible = match installing {
            Some(image) => image.supports_library(),
            None => match Self::read(&root.join(CARD_LOADER_PATH)) {
                Ok(image) => image.supports_library(),
                Err(e) if e.kind() == io::ErrorKind::NotFound => {
                    !root.join(LOADER_FILENAME).is_file()
                }
                Err(e) => return Err(e),
            },
        };
        if compatible {
            Ok(())
        } else {
            Err(io::Error::new(
                io::ErrorKind::InvalidData,
                INVALID_TARGET_MESSAGE,
            ))
        }
    }

    pub fn size(&self) -> usize {
        self.bytes.len()
    }

    pub fn install_verified(
        &self,
        root: &Path,
        cfg: &str,
        backup: bool,
        verify_target: impl Fn() -> io::Result<()>,
    ) -> io::Result<()> {
        verify_target()?;
        let version = self
            .version()
            .filter(|s| valid_version(s))
            .ok_or_else(|| io::Error::new(io::ErrorKind::InvalidData, "缺少有效的固件版本号"))?;
        fs::create_dir_all(root.join(CARD_DIRECTORY))?;
        let config = merged_cfg(root, cfg).map_err(|err| match err {
            super::FlashError::Io { source, .. } => source,
            e => io::Error::other(e),
        })?;
        for (name, bak, data) in [
            (CFG_FILENAME, CFG_BACKUP_FILENAME, config.as_slice()),
            (
                CARD_LOADER_PATH,
                LOADER_BACKUP_FILENAME,
                self.bytes.as_slice(),
            ),
        ] {
            let file = root.join(name);
            match fs::read(&file) {
                Ok(old) if old == data => continue,
                Ok(old) if backup => publish(root, bak, &old, &verify_target)?,
                Ok(_) => (),
                Err(e) if e.kind() == io::ErrorKind::NotFound => (),
                Err(e) => return Err(e),
            }
            if name == CARD_LOADER_PATH && update_pending(root)? {
                // A stale request must never authorize a different image.
                verify_target()?;
                fs::remove_file(root.join(UPDATE_REQUEST))?;
            }
            publish(root, name, data, &verify_target)?;
        }
        verify_target()?;
        if fs::read(root.join(CARD_LOADER_PATH))? != self.bytes
            || fs::read(root.join(CFG_FILENAME))? != config
        {
            return Err(io::Error::new(
                io::ErrorKind::InvalidData,
                "固件或配置回读校验失败",
            ));
        }
        // Publish last, even on a retry where the image was already present.
        let request = format!(
            "{UPDATE_HEADER}\nversion={version}\nsize={}\ncrc32={:08X}\n",
            self.bytes.len(),
            crc32fast::hash(&self.bytes)
        );
        publish(root, UPDATE_REQUEST, request.as_bytes(), &verify_target)?;
        verify_target()
    }
}

fn publish(
    root: &Path,
    name: &str,
    bytes: &[u8],
    verify: &impl Fn() -> io::Result<()>,
) -> io::Result<()> {
    verify()?;
    let tmp = root
        .join(name)
        .with_added_extension(format!("{}.tmp", std::process::id()));
    let mut file = fs::File::create_new(&tmp)?;
    let result = (|| {
        file.write_all(bytes)?;
        file.sync_all()?;
        drop(file);
        verify()?;
        fs::rename(&tmp, root.join(name))
    })();
    if result.is_err() {
        let _ = fs::remove_file(tmp);
    }
    result
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn version_uses_the_exact_settings_label() {
        assert_eq!(
            embedded_version(b"G100..Prismanta v1.20.345\0next"),
            Some("1.20.345")
        );
        for bytes in [
            &b"Prismanta v1.2.3"[..],
            b"Prismanta v1.2.3\0Prismanta v1.2.4\0",
            b"Prismanta v1.2.3.4\0",
            b"Prismanta v1.x.3\0",
            b"Prismanta v1..3\0",
            b"Prismanta v1.2.333333\0",
        ] {
            assert_eq!(embedded_version(bytes), None);
        }
    }

    #[test]
    fn update_request_follows_verified_image_only() -> io::Result<()> {
        assert_eq!(crc32fast::hash(b"123456789"), 0xCBF43926);
        let root =
            std::env::current_exe()?.with_file_name(format!("marker-{}", std::process::id()));
        fs::create_dir_all(root.join(CARD_DIRECTORY))?;
        let image = LoaderImage {
            bytes: b"G100testPrismanta v0.1.8\0PRISM:LIB3\0".to_vec(),
            version: Some("0.1.8".into()),
        };
        let loader = root.join(CARD_LOADER_PATH);
        let marker = root.join(UPDATE_REQUEST);
        fs::create_dir(&loader)?;
        assert!(
            image
                .install_verified(&root, "lang=0\n", false, || Ok(()))
                .is_err()
        );
        assert!(!marker.exists());
        fs::remove_dir(&loader)?;
        let corrupt = || {
            if loader.is_file() {
                fs::write(&loader, b"short")?;
            }
            Ok(())
        };
        assert!(
            image
                .install_verified(&root, "lang=0\n", false, corrupt)
                .is_err()
        );
        assert!(!marker.exists());
        for old in [
            "done\n",
            "prism-update-v1-old\n",
            "prism-update-v1\nversion=0.1.7\n",
        ] {
            fs::write(&marker, old)?;
            assert_eq!(update_pending(&root)?, old.starts_with("prism-update-v1\n"));
            image.install_verified(&root, "lang=0\n", false, || Ok(()))?;
            assert!(update_pending(&root)?);
            assert_eq!(
                fs::read_to_string(&marker)?,
                format!(
                    "prism-update-v1\nversion=0.1.8\nsize={}\ncrc32={:08X}\n",
                    image.size(),
                    crc32fast::hash(&image.bytes)
                )
            );
        }
        fs::remove_dir_all(root)
    }

    #[test]
    fn card_paths_and_install_flow_agree() -> io::Result<()> {
        let path = format!("A:\\{}\0", CARD_LOADER_PATH.replace('/', "\\"));
        assert_eq!(super::super::ram_boot::PATH_BYTES, path.as_bytes());
        let root =
            std::env::current_exe()?.with_file_name(format!("card-install-{}", std::process::id()));
        fs::create_dir(&root)?;
        fs::write(root.join(LOADER_FILENAME), b"G100testPrismanta v0.1.7\0")?;
        assert_eq!(
            CardFirmware::inspect(&root),
            CardFirmware::ActivationRequired
        );
        assert!(LoaderImage::check_library_target(&root, None).is_err());
        let image = LoaderImage {
            bytes: b"G100testPrismanta v0.1.7\0PRISM:LIB3\0".to_vec(),
            version: Some("0.1.7".into()),
        };
        image.install_verified(&root, "lang=1\n", true, || Ok(()))?;
        assert!(!CardFirmware::inspect(&root).is_update());
        assert!(root.join(CARD_LOADER_PATH).is_file());
        assert!(root.join(CFG_FILENAME).is_file());
        assert!(!root.join("PRISM.CFG").exists());
        fs::write(root.join(BOOT_RECORD), b"ok 0.1.7\n")?;
        assert!(CardFirmware::inspect(&root).is_update());
        fs::remove_dir_all(root)
    }

    #[test]
    fn only_confirmed_loader_is_published_and_verified() -> io::Result<()> {
        let root = std::env::temp_dir().join(format!(
            "prismanta-install-{}-{}",
            std::process::id(),
            std::time::SystemTime::now()
                .duration_since(std::time::UNIX_EPOCH)
                .unwrap()
                .as_nanos()
        ));
        fs::create_dir(&root)?;
        let source = root.join("source.bin");
        assert!(LoaderImage::read(&source).is_err());
        for invalid in [&b"G100"[..], b"WRONGIMG", &vec![0; LDR_WINDOW as usize + 1]] {
            fs::write(&source, invalid)?;
            assert!(LoaderImage::read(&source).is_err());
        }
        fs::write(&source, b"G100test")?;
        assert!(LoaderImage::read(&source)?.version().is_none());
        let digest: String = Sha256::digest(b"G100test")
            .iter()
            .map(|byte| format!("{byte:02X}"))
            .collect();
        fs::write(
            source.with_added_extension("version"),
            format!("1.2.3 {digest}\n"),
        )?;
        let image = LoaderImage::read(&source)?;
        assert_eq!(image.version(), Some("1.2.3"));
        fs::write(&source, b"G100next")?;
        assert!(LoaderImage::read(&source)?.version().is_none());
        let dest = root.join(CARD_LOADER_PATH);
        assert_eq!(CardFirmware::inspect(&root), CardFirmware::Missing);
        fs::create_dir(root.join(CARD_DIRECTORY))?;
        fs::write(&dest, b"G100testPrismanta v1.2.3\0")?;
        assert_eq!(
            CardFirmware::inspect(&root),
            CardFirmware::ActivationRequired
        );
        fs::write(root.join(BOOT_RECORD), b"ok 1.2.3\n")?;
        assert_eq!(
            CardFirmware::inspect(&root),
            CardFirmware::Version("1.2.3".into())
        );
        assert_eq!(LoaderImage::read(&dest)?.version(), Some("1.2.3"));
        fs::write(&dest, b"old")?;
        assert_eq!(CardFirmware::inspect(&root), CardFirmware::Unreadable);
        fs::write(root.join(CFG_FILENAME), b"lang=1\ncustom=9\n")?;
        let write = |verify: &dyn Fn() -> io::Result<()>| {
            image.install_verified(&root, "lang=0\n", true, verify)
        };
        assert!(write(&|| Err(io::ErrorKind::NotConnected.into())).is_err());
        assert_eq!(fs::read(&dest)?, b"old");
        write(&|| Ok(()))?;
        assert_eq!(fs::read(&dest)?, b"G100test");
        assert_eq!(CardFirmware::inspect(&root), CardFirmware::Unversioned);
        assert!(!CardFirmware::inspect(&root).is_update());
        fs::write(root.join(BOOT_RECORD), "starting\n")?;
        assert!(!CardFirmware::inspect(&root).is_update());
        fs::write(root.join(BOOT_RECORD), "ok\n")?;
        assert_eq!(CardFirmware::inspect(&root), CardFirmware::Unversioned);
        assert!(!CardFirmware::inspect(&root).is_update());
        assert_eq!(fs::read(root.join(LOADER_BACKUP_FILENAME))?, b"old");
        assert_eq!(fs::read(root.join(CFG_FILENAME))?, b"lang=0\ncustom=9\n");
        // Change the just-verified file before the final readback.
        let checks = std::cell::Cell::new(0);
        assert!(
            write(&|| {
                checks.set(checks.get() + 1);
                if checks.get() == 2 {
                    fs::write(&dest, b"damaged")?;
                }
                Ok(())
            })
            .is_err()
        );
        fs::remove_dir_all(root)
    }
}
