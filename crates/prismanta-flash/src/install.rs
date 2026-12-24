//! Confirm an immutable loader image, then publish it last on the selected volume.
use super::{
    CFG_BACKUP_FILENAME, CFG_FILENAME, LOADER_BACKUP_FILENAME, LOADER_FILENAME, LOADER_MAGIC,
    merged_cfg, ram_boot::LDR_WINDOW,
};
use std::{
    fs,
    io::{self, Read, Write},
    path::Path,
};

pub struct LoaderImage(Vec<u8>);

impl LoaderImage {
    pub fn read(path: &Path) -> io::Result<Self> {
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
        Ok(Self(bytes))
    }

    pub fn size(&self) -> usize {
        self.0.len()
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
            (LOADER_FILENAME, LOADER_BACKUP_FILENAME, self.0.as_slice()),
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
        if fs::read(root.join(LOADER_FILENAME))? != self.0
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
        let image = LoaderImage::read(&source)?;
        fs::write(&source, b"G100next")?;
        let dest = root.join(LOADER_FILENAME);
        fs::write(&dest, b"old")?;
        fs::write(root.join(CFG_FILENAME), b"lang=1\ncustom=9\n")?;
        let write = |verify: &dyn Fn() -> io::Result<()>| {
            image.install_verified(&root, "lang=0\n", true, verify)
        };
        assert!(write(&|| Err(io::ErrorKind::NotConnected.into())).is_err());
        assert_eq!(fs::read(&dest)?, b"old");
        write(&|| Ok(()))?;
        assert_eq!(fs::read(&dest)?, b"G100test");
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
