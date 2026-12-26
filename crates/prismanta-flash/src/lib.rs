//! Safe camera USB transport, SD card scanning, PRISM directory sync,
//! firmware hash verification, and temporary RAM activation workflows.

pub mod camera_volume;
pub mod install;
pub mod ram_boot;
pub mod trigger;
#[cfg(windows)]
pub mod usb_driver;
pub mod usb_service;
pub mod usb_watch;

use std::fmt;
use std::fs;
use std::io;
use std::path::{Path, PathBuf};

/// Local build and distribution name. Files on the card live under PRISM/.
pub const LOADER_FILENAME: &str = "G100DLDR.BIN";
pub const CARD_DIRECTORY: &str = "PRISM";
pub const CARD_LOADER_PATH: &str = "PRISM/FW.BIN";
pub const BOOT_RECORD: &str = "PRISM/BOOT.RUN";
pub const LOADER_BACKUP_FILENAME: &str = "PRISM/FW.BAK";
const LOADER_MAGIC: &[u8; 4] = b"G100";
pub const LUTS_FILENAME: &str = "PRISM/PRISMLUT.BIN";
pub const LUTS_BACKUP_FILENAME: &str = "PRISM/PRISMLUT.BAK";
pub const CFG_FILENAME: &str = "PRISM/BOOT.CFG";
pub const CFG_BACKUP_FILENAME: &str = "PRISM/BOOT.BAK";

/// Settings available when an installed camera has no library layout.
#[derive(Default)]
pub struct BootPreferences {
    pub trigger: trigger::Trigger,
    pub osd_english: Option<bool>,
}

impl BootPreferences {
    pub fn read(root: &Path) -> io::Result<Self> {
        use io::Read;
        let file = match fs::File::open(root.join(CFG_FILENAME)) {
            Ok(file) => file,
            Err(e) if e.kind() == io::ErrorKind::NotFound => return Ok(Self::default()),
            Err(e) => return Err(e),
        };
        // Match the G100D boot buffer and the last valid assignment.
        let mut bytes = Vec::new();
        file.take(512).read_to_end(&mut bytes)?;
        let mut prefs = Self::default();
        for (key, value) in String::from_utf8_lossy(&bytes)
            .lines()
            .filter_map(|s| s.split_once('='))
        {
            if key.trim().eq_ignore_ascii_case("trigger") {
                if let Some(trigger) = trigger::Trigger::parse(value) {
                    prefs.trigger = trigger;
                }
            } else if key.trim().eq_ignore_ascii_case("lang") {
                prefs.osd_english = match value.trim().to_ascii_lowercase().as_str() {
                    "1" | "en" | "en-us" => Some(true),
                    "0" | "zh" | "zh-cn" | "cn" => Some(false),
                    _ => continue,
                };
            }
        }
        Ok(prefs)
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum CameraModel {
    LumixG100D,
    LumixGx85,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct SdCardInfo {
    pub root: PathBuf,
    pub label: String,
    pub has_loader: bool,
    pub has_luts: bool,
    pub has_cfg: bool,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct CameraCfg<'a> {
    pub osd_english: bool,
    pub trigger_key: &'a str,
    pub auto_apply: bool,
    pub half_shutter_exit: bool,
}

impl<'a> CameraCfg<'a> {
    pub fn to_cfg_text(&self) -> String {
        format!(
            "lang={}\ntrigger={}\nauto_apply={}\nhalf_shutter_exit={}\n",
            u8::from(self.osd_english),
            self.trigger_key,
            u8::from(self.auto_apply),
            u8::from(self.half_shutter_exit),
        )
    }
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct SyncReport {
    pub sd_root: PathBuf,
    pub luts_written: usize,
    pub bytes_written: usize,
    pub backed_up: Vec<String>,
}

#[derive(Debug)]
pub enum FlashError {
    InvalidTarget(PathBuf),
    InvalidLoader(PathBuf),
    Io { path: PathBuf, source: io::Error },
    Usb(String),
    SafetyAbort(String),
}

impl fmt::Display for FlashError {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            Self::InvalidTarget(path) => write!(f, "目标目录无效: {}", path.display()),
            Self::InvalidLoader(path) => {
                write!(f, "所选文件不是有效的 G100D 引导器: {}", path.display())
            }
            Self::Io { path, source } => write!(f, "读写 {} 失败: {source}", path.display()),
            Self::Usb(msg) => write!(f, "{msg}"),
            Self::SafetyAbort(msg) => write!(f, "{msg}"),
        }
    }
}

impl std::error::Error for FlashError {
    fn source(&self) -> Option<&(dyn std::error::Error + 'static)> {
        match self {
            Self::Io { source, .. } => Some(source),
            Self::InvalidTarget(_)
            | Self::InvalidLoader(_)
            | Self::Usb(_)
            | Self::SafetyAbort(_) => None,
        }
    }
}

fn dir_label(path: &Path) -> String {
    if let Some(name) = path.file_name().and_then(|s| s.to_str())
        && !name.is_empty()
    {
        return name.to_string();
    }
    let display = path.display().to_string();
    display.trim_end_matches(['\\', '/']).to_string()
}

/// Inspects an arbitrary directory or drive root as a potential camera SD card.
/// Returns `None` if `path` does not exist or is not a directory.
pub fn inspect_sd_dir(path: &Path) -> Option<SdCardInfo> {
    if !path.is_dir() {
        return None;
    }
    Some(SdCardInfo {
        root: path.to_path_buf(),
        label: dir_label(path),
        has_loader: path.join(CARD_LOADER_PATH).is_file(),
        has_luts: path.join("PRISM/INDEX.PMI").is_file() || path.join(LUTS_FILENAME).is_file(),
        has_cfg: path.join("PRISM/USER0.DAT").is_file()
            || path.join("PRISM/USER1.DAT").is_file()
            || path.join(CFG_FILENAME).is_file(),
    })
}

fn looks_like_camera_sd(info: &SdCardInfo) -> bool {
    info.has_loader || info.has_luts || info.has_cfg || info.root.join("DCIM").is_dir()
}

/// Scans mounted drives for directories that look like a camera SD card
/// (camera media or a Prismanta installation present).
pub fn scan_sd_cards() -> Vec<SdCardInfo> {
    let mut found = Vec::new();

    #[cfg(target_os = "windows")]
    {
        for letter in 'D'..='Z' {
            let root = PathBuf::from(format!("{letter}:\\"));
            if let Some(info) = inspect_sd_dir(&root)
                && looks_like_camera_sd(&info)
            {
                found.push(info);
            }
        }
    }

    #[cfg(target_os = "macos")]
    {
        if let Ok(entries) = fs::read_dir("/Volumes") {
            for entry in entries.flatten() {
                if let Some(info) = inspect_sd_dir(&entry.path())
                    && looks_like_camera_sd(&info)
                {
                    found.push(info);
                }
            }
        }
    }

    #[cfg(not(any(target_os = "windows", target_os = "macos")))]
    {
        for base in ["/media", "/run/media"] {
            let Ok(entries) = fs::read_dir(base) else {
                continue;
            };
            for entry in entries.flatten() {
                let p = entry.path();
                if let Some(info) = inspect_sd_dir(&p) {
                    if looks_like_camera_sd(&info) {
                        found.push(info);
                    } else if let Ok(sub_entries) = fs::read_dir(&p) {
                        for sub in sub_entries.flatten() {
                            if let Some(sub_info) = inspect_sd_dir(&sub.path())
                                && looks_like_camera_sd(&sub_info)
                            {
                                found.push(sub_info);
                            }
                        }
                    }
                }
            }
        }
    }

    found
}

fn backup_if_exists(
    sd_root: &Path,
    filename: &str,
    backup_filename: &str,
    backed_up: &mut Vec<String>,
) -> Result<(), FlashError> {
    let src = sd_root.join(filename);
    if !src.is_file() {
        return Ok(());
    }
    let dst = sd_root.join(backup_filename);
    fs::copy(&src, &dst).map_err(|source| FlashError::Io { path: dst, source })?;
    backed_up.push(backup_filename.to_string());
    Ok(())
}

// The camera reads a bounded prefix. Keep its current settings first, then
// preserve other options, comments and their original line endings.
fn merged_cfg(sd_root: &Path, updates: &str) -> Result<Vec<u8>, FlashError> {
    let path = sd_root.join(CFG_FILENAME);
    let old = match fs::read(&path) {
        Ok(bytes) => bytes,
        Err(err) if err.kind() == io::ErrorKind::NotFound => Vec::new(),
        Err(source) => return Err(FlashError::Io { path, source }),
    };
    let keys: Vec<_> = updates
        .lines()
        .filter_map(|line| line.split_once('=').map(|(k, _)| k.trim().as_bytes()))
        .collect();
    let mut out = updates.as_bytes().to_vec();
    for line in old.split_inclusive(|b| *b == b'\n') {
        if let Some(eq) = line.iter().position(|b| *b == b'=') {
            let key = line[..eq].trim_ascii();
            if keys.iter().any(|k| k.eq_ignore_ascii_case(key)) {
                continue;
            }
        }
        if !out.is_empty() && !out.ends_with(b"\n") {
            out.push(b'\n');
        }
        out.extend_from_slice(line);
    }
    Ok(out)
}

fn nlut_record_count(nlut_bytes: &[u8]) -> usize {
    if nlut_bytes.len() >= 8 && &nlut_bytes[0..4] == b"NLUT" {
        u16::from_le_bytes([nlut_bytes[4], nlut_bytes[5]]) as usize
    } else {
        0
    }
}

fn ensure_card_directory(root: &Path) -> Result<(), FlashError> {
    let path = root.join(CARD_DIRECTORY);
    fs::create_dir_all(&path).map_err(|source| FlashError::Io { path, source })
}

/// Writes Prismanta color and preference files without replacing NOVA data.
pub fn sync_luts_and_cfg(
    sd_root: &Path,
    nlut_bytes: &[u8],
    cfg_text: &str,
    backup: bool,
) -> Result<SyncReport, FlashError> {
    if !sd_root.is_dir() {
        return Err(FlashError::InvalidTarget(sd_root.to_path_buf()));
    }

    ensure_card_directory(sd_root)?;
    let cfg = merged_cfg(sd_root, cfg_text)?;
    let mut backed_up = Vec::new();
    if backup {
        backup_if_exists(sd_root, LUTS_FILENAME, LUTS_BACKUP_FILENAME, &mut backed_up)?;
        backup_if_exists(sd_root, CFG_FILENAME, CFG_BACKUP_FILENAME, &mut backed_up)?;
    }

    let luts_path = sd_root.join(LUTS_FILENAME);
    fs::write(&luts_path, nlut_bytes).map_err(|source| FlashError::Io {
        path: luts_path,
        source,
    })?;

    let cfg_path = sd_root.join(CFG_FILENAME);
    fs::write(&cfg_path, &cfg).map_err(|source| FlashError::Io {
        path: cfg_path,
        source,
    })?;

    Ok(SyncReport {
        sd_root: sd_root.to_path_buf(),
        luts_written: nlut_record_count(nlut_bytes),
        bytes_written: nlut_bytes.len() + cfg.len(),
        backed_up,
    })
}

/// Validates that `path` is a readable G100D loader binary starting with magic `b"G100"`.
pub fn validate_loader_file(path: &Path) -> Result<Vec<u8>, FlashError> {
    let bytes = fs::read(path).map_err(|source| FlashError::Io {
        path: path.to_path_buf(),
        source,
    })?;
    if bytes.len() < LOADER_MAGIC.len() || &bytes[0..LOADER_MAGIC.len()] != LOADER_MAGIC {
        return Err(FlashError::InvalidLoader(path.to_path_buf()));
    }
    Ok(bytes)
}

/// Writes an encoded NLUT byte buffer to an arbitrary destination file.
pub fn write_nlut_pack(path: &Path, nlut_bytes: &[u8]) -> Result<usize, FlashError> {
    fs::write(path, nlut_bytes).map_err(|source| FlashError::Io {
        path: path.to_path_buf(),
        source,
    })?;
    Ok(nlut_bytes.len())
}

/// Prepare loader, optional LUT pack and boot preferences inside PRISM/.
pub fn prepare_ram_card(
    sd_root: &Path,
    loader_src: Option<&Path>,
    nlut_bytes: Option<&[u8]>,
    cfg_text: &str,
    backup: bool,
) -> Result<String, FlashError> {
    if !sd_root.is_dir() {
        return Err(FlashError::InvalidTarget(sd_root.to_path_buf()));
    }

    let loader = match loader_src {
        Some(src) => {
            let image = install::LoaderImage::read(src).map_err(|source| FlashError::Io {
                path: src.to_owned(),
                source,
            })?;
            if !image.supports_library() || image.version().is_none() {
                return Err(FlashError::InvalidLoader(src.to_owned()));
            }
            Some(image)
        }
        None => None,
    };

    ensure_card_directory(sd_root)?;
    let cfg = merged_cfg(sd_root, cfg_text)?;
    let mut backed_up = Vec::new();
    if backup {
        if nlut_bytes.is_some() {
            backup_if_exists(sd_root, LUTS_FILENAME, LUTS_BACKUP_FILENAME, &mut backed_up)?;
        }
        if loader.is_none() {
            backup_if_exists(sd_root, CFG_FILENAME, CFG_BACKUP_FILENAME, &mut backed_up)?;
        }
    }

    let wrote_loader = loader.is_some();
    let mut wrote_luts_count = None;
    if let Some(bytes) = nlut_bytes {
        let luts_path = sd_root.join(LUTS_FILENAME);
        fs::write(&luts_path, bytes).map_err(|source| FlashError::Io {
            path: luts_path,
            source,
        })?;
        wrote_luts_count = Some(nlut_record_count(bytes));
    }

    if let Some(image) = loader {
        image
            .install_verified(sd_root, cfg_text, backup, || Ok(()))
            .map_err(|source| FlashError::Io {
                path: sd_root.join(CARD_LOADER_PATH),
                source,
            })?;
    } else {
        let cfg_path = sd_root.join(CFG_FILENAME);
        fs::write(&cfg_path, cfg).map_err(|source| FlashError::Io {
            path: cfg_path,
            source,
        })?;
    }

    let has_loader = sd_root.join(CARD_LOADER_PATH).is_file();
    let label = dir_label(sd_root);
    match (wrote_loader, wrote_luts_count, has_loader) {
        (true, Some(count), _) => Ok(format!("已写入 {label}：引导器、{count} 个 LUT 与配置")),
        (true, None, _) => Ok(format!("已写入 {label}：引导器与配置")),
        (false, Some(count), true) => Ok(format!(
            "已写入 {label}：{count} 个 LUT 与配置，已检测到 {CARD_LOADER_PATH}"
        )),
        (false, Some(count), false) => Ok(format!(
            "已写入 {label}：{count} 个 LUT 与配置，未检测到 {CARD_LOADER_PATH}（请选择固件文件或手动放入 SD 卡的 PRISM 目录并命名为 FW.BIN）"
        )),
        (false, None, true) => Ok(format!(
            "已写入 {label}/{CFG_FILENAME}，已检测到 {CARD_LOADER_PATH}"
        )),
        (false, None, false) => Ok(format!(
            "已写入 {label}/{CFG_FILENAME}，未检测到 {CARD_LOADER_PATH}（请手动放入 SD 卡的 PRISM 目录并命名为 FW.BIN）"
        )),
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::time::{SystemTime, UNIX_EPOCH};

    fn make_temp_dir(tag: &str) -> PathBuf {
        let nanos = SystemTime::now()
            .duration_since(UNIX_EPOCH)
            .expect("clock")
            .as_nanos();
        let dir = std::env::temp_dir().join(format!("prismanta-flash-{tag}-{nanos}"));
        fs::create_dir_all(&dir).expect("create temp dir");
        dir
    }

    #[test]
    fn camera_cfg_formats_expected_keys() {
        let cfg = CameraCfg {
            osd_english: true,
            trigger_key: "fn4_click",
            auto_apply: true,
            half_shutter_exit: false,
        };
        assert_eq!(
            cfg.to_cfg_text(),
            "lang=1\ntrigger=fn4_click\nauto_apply=1\nhalf_shutter_exit=0\n"
        );
    }

    #[test]
    fn sync_backs_up_and_writes_files() {
        let dir = make_temp_dir("sync");
        ensure_card_directory(&dir).unwrap();
        fs::write(dir.join(LUTS_FILENAME), b"old-lut").expect("seed luts");
        let original = b"# NOVA\r\nopen_combo=2\r\nlang=1\r\ntrigger=fn4_click\r\n";
        fs::write(dir.join(CFG_FILENAME), original).expect("seed cfg");

        let mut payload = Vec::from(*b"NLUT");
        payload.extend_from_slice(&3u16.to_le_bytes());
        payload.extend_from_slice(&2212u16.to_le_bytes());
        payload.extend_from_slice(&[0u8; 16]);

        let updates = "lang=0\ntrigger=menu_hold\n";
        let expected = "lang=0\ntrigger=menu_hold\n# NOVA\r\nopen_combo=2\r\n";
        let report = sync_luts_and_cfg(&dir, &payload, updates, true).expect("sync ok");
        assert_eq!(report.luts_written, 3);
        assert_eq!(report.bytes_written, payload.len() + expected.len());
        assert_eq!(
            report.backed_up,
            vec![LUTS_BACKUP_FILENAME, CFG_BACKUP_FILENAME]
        );

        assert_eq!(
            fs::read(dir.join(LUTS_BACKUP_FILENAME)).unwrap(),
            b"old-lut"
        );
        assert_eq!(fs::read(dir.join(CFG_BACKUP_FILENAME)).unwrap(), original);
        assert_eq!(fs::read(dir.join(LUTS_FILENAME)).unwrap(), payload);
        assert_eq!(
            fs::read_to_string(dir.join(CFG_FILENAME)).unwrap(),
            expected
        );
        assert_eq!(merged_cfg(&dir, updates).unwrap(), expected.as_bytes());

        let info = inspect_sd_dir(&dir).expect("inspect ok");
        assert!(info.has_luts);
        assert!(info.has_cfg);
        assert!(!info.has_loader);

        let _ = fs::remove_dir_all(&dir);
    }

    #[test]
    fn reader_install_uses_verified_deployment() {
        let root = make_temp_dir("reader-update");
        let file = root.join("source.bin");
        fs::write(&file, b"G100testPrismanta v0.1.8\0PRISM:LIB3\0").unwrap();
        prepare_ram_card(&root, Some(&file), None, "lang=1\n", false).unwrap();
        assert!(install::update_pending(&root).unwrap());
        assert_eq!(
            BootPreferences::read(&root).unwrap().osd_english,
            Some(true)
        );
        fs::remove_dir_all(root).unwrap();
    }

    #[test]
    fn prepare_ram_card_reports_loader_presence() {
        let dir = make_temp_dir("ram");
        let msg_missing = prepare_ram_card(&dir, None, None, "lang=0\n", false).expect("ok");
        assert!(msg_missing.contains(CARD_LOADER_PATH));
        assert!(msg_missing.contains("未检测到"));

        fs::write(dir.join(CARD_LOADER_PATH), b"loader").expect("seed loader");
        let msg_present = prepare_ram_card(&dir, None, None, "lang=1\n", true).expect("ok");
        assert!(msg_present.contains("已检测到"));
        assert!(dir.join(CFG_BACKUP_FILENAME).is_file());

        let _ = fs::remove_dir_all(&dir);
    }
}
