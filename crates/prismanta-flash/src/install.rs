//! Confirm an immutable loader image, then publish it last on the selected volume.
use super::{
    CFG_BACKUP_FILENAME, CFG_FILENAME, LOADER_BACKUP_FILENAME, LOADER_FILENAME, LOADER_MAGIC,
    merged_cfg, ram_boot::LDR_WINDOW,
};
use sha2::{Digest, Sha256};
use std::{
    fs,
    io::{self, Read, Write},
    path::Path,
};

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
        fs::File::open(root.join("PRISM.RUN"))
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

    /// Only describes the file on the card. No inference about running code.
    pub fn inspect(root: &Path) -> Self {
        match LoaderImage::read_bytes(&root.join(LOADER_FILENAME)) {
            Ok(bytes) => embedded_version(&bytes)
                .map(|v| Self::Version(v.to_owned()))
                .unwrap_or(Self::Unversioned),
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
    pub fn supports_pms2(&self) -> bool {
        const MARKER: &[u8] = b"\0PRISM:PMS2F\0";
        self.bytes.windows(MARKER.len()).any(|w| w == MARKER)
    }

    pub fn check_library_target(root: &Path, installing: Option<&Self>) -> io::Result<()> {
        let compatible = match installing {
            Some(image) => image.supports_pms2(),
            None => match Self::read(&root.join(LOADER_FILENAME)) {
                Ok(image) => image.supports_pms2(),
                Err(e) if e.kind() == io::ErrorKind::NotFound => return Ok(()),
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
        let config = merged_cfg(root, cfg).map_err(|err| match err {
            super::FlashError::Io { source, .. } => source,
            e => io::Error::other(e),
        })?;
        for (name, bak, data) in [
            (CFG_FILENAME, CFG_BACKUP_FILENAME, config.as_slice()),
            (
                LOADER_FILENAME,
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
            publish(root, name, data, &verify_target)?;
        }
        verify_target()?;
        if fs::read(root.join(LOADER_FILENAME))? != self.bytes
            || fs::read(root.join(CFG_FILENAME))? != config
        {
            return Err(io::Error::new(
                io::ErrorKind::InvalidData,
                "固件或配置回读校验失败",
            ));
        }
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
    let tmp = root.join(format!(".{name}.{}.tmp", std::process::id()));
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
        let dest = root.join(LOADER_FILENAME);
        assert_eq!(CardFirmware::inspect(&root), CardFirmware::Missing);
        fs::write(&dest, b"G100testPrismanta v1.2.3\0")?;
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
        fs::write(root.join("PRISM.RUN"), "starting\n")?;
        assert!(!CardFirmware::inspect(&root).is_update());
        fs::write(root.join("PRISM.RUN"), "ok\n")?;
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
