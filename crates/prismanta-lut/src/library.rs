//! Card format shared with firmware/core/include/prismanta_library.h.
//! Data is little endian. Only the two rotating settings files change on camera.
use crate::{FilmTuneParams, GrainLevel, NlutPack, NlutRecord};
use std::{
    collections::HashMap,
    fs,
    io::{self, Error, ErrorKind, Read, Write},
    path::Path,
};

pub const SLOT_COUNT: usize = 21;
pub const FIRST_QUICK: u16 = SLOT_COUNT as u16 + 1;
// Preserve the familiar opening four, followed by the rest of the catalog.
pub const FILM_ORDER: [usize; SLOT_COUNT] = [
    0, 2, 13, 18, 1, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 14, 15, 16, 17, 19, 20,
];
pub const MAX_ITEMS: usize = 4096;
pub const DIRECTORY: &str = "PRISM";
pub const INDEX: &str = "INDEX.PMI";
const SETTINGS: [&str; 2] = ["USER0.DAT", "USER1.DAT"];
const HEADER: usize = 24;
const ROW: usize = 12;

fn invalid(msg: &str) -> Error {
    Error::new(ErrorKind::InvalidData, msg)
}
fn word(b: &[u8]) -> u32 {
    u32::from_le_bytes(b[..4].try_into().unwrap())
}
fn checksum(bytes: &[u8]) -> u32 {
    bytes.iter().fold(2166136261, |h, &b| {
        (h ^ u32::from(b)).wrapping_mul(16777619)
    })
}
fn read(path: &Path, max: usize) -> io::Result<Vec<u8>> {
    let mut buf = Vec::new();
    fs::File::open(path)?
        .take(max as u64 + 1)
        .read_to_end(&mut buf)?;
    if buf.len() > max {
        return Err(invalid("资源文件超出格式上限"));
    }
    Ok(buf)
}
fn replace(path: &Path, data: &[u8]) -> io::Result<()> {
    // An unplug can leave a temporary file behind. Never reuse or remove it.
    static SEQUENCE: std::sync::atomic::AtomicU32 = std::sync::atomic::AtomicU32::new(0);
    let mut retries = 0;
    let (temp, mut f) = loop {
        let n = SEQUENCE.fetch_add(1, std::sync::atomic::Ordering::Relaxed);
        let temp = path.with_extension(format!("{}-{n}.TMP", std::process::id()));
        match fs::File::create_new(&temp) {
            Ok(file) => break (temp, file),
            Err(e) if e.kind() == ErrorKind::AlreadyExists && retries < 16 => retries += 1,
            Err(e) => return Err(e),
        }
    };
    let result = (|| {
        f.write_all(data)?;
        f.sync_all()?;
        drop(f);
        fs::rename(&temp, path)
    })();
    if result.is_err() {
        let _ = fs::remove_file(&temp);
    }
    result
}

#[derive(Clone, Debug)]
pub struct Resource {
    pub id: u32,
    pub film: bool,
    pub category: u8,
    pub grain: u8,
    pub record: NlutRecord,
}
impl Resource {
    pub fn new(record: NlutRecord, film: bool, category: u8, grain: u8) -> Self {
        let data = NlutPack::encode(std::slice::from_ref(&record));
        let id = checksum(&data) ^ if film { 0x80000000 } else { 0 };
        Self {
            id,
            film,
            category,
            grain,
            record,
        }
    }
    pub fn lut(record: NlutRecord) -> Self {
        let category = record.group;
        Self::new(record, false, category, 0)
    }
    pub fn slot(&self) -> Slot {
        Slot {
            id: self.id,
            params: FilmTuneParams {
                strength: 100.,
                grain: GrainLevel::from_index(self.grain as usize),
                ..Default::default()
            },
            ..Default::default()
        }
    }
}

fn builtin_films() -> impl Iterator<Item = Resource> {
    // Category and grain are independent of the upstream NLUT process group.
    const FILMS: [(u8, u8); SLOT_COUNT] = [
        (1, 1),
        (2, 1),
        (1, 1),
        (1, 0),
        (1, 0),
        (1, 1),
        (1, 2),
        (1, 1),
        (1, 2),
        (1, 1),
        (2, 0),
        (2, 0),
        (2, 1),
        (3, 1),
        (3, 2),
        (3, 0),
        (3, 1),
        (3, 1),
        (4, 1),
        (4, 3),
        (4, 2),
    ];
    NlutPack::builtin_films()
        .records
        .into_iter()
        .zip(FILMS)
        .map(|(record, (group, grain))| Resource::new(record, true, group, grain))
}

pub fn is_diagnostic(name: &str) -> bool {
    matches!(name, "Identity (test)" | "Tint test Cr+" | "Tint test Cb+")
}

pub fn builtin_resources() -> Vec<Resource> {
    builtin_films()
        .chain(
            NlutPack::builtin_luts()
                .records
                .into_iter()
                .map(Resource::lut),
        )
        .collect()
}

#[derive(Clone, Copy, Debug, Default, PartialEq)]
pub struct Slot {
    pub id: u32,
    pub params: FilmTuneParams,
    /// Keep the active grade and per-LUT tuning outside the Quick shelf.
    pub unlisted: bool,
    pub modified: bool,
}

#[derive(Clone, Debug, PartialEq)]
pub struct Layout {
    pub revision: u32,
    pub films: [Slot; SLOT_COUNT],
    pub quick: Vec<Slot>,
    pub active: u16,
    pub last: u16,
    pub trigger: u8,
    pub auto_apply: bool,
    pub half_exit: bool,
    pub accent: u8,
    pub language: u8,
}
impl Default for Layout {
    fn default() -> Self {
        Self {
            revision: 0,
            films: [Slot::default(); SLOT_COUNT],
            quick: vec![],
            active: 0,
            last: 0,
            trigger: 0,
            auto_apply: true,
            half_exit: true,
            accent: 0,
            language: 0,
        }
    }
}
impl Layout {
    pub fn initial(items: &[Resource]) -> Self {
        let mut l = Self::default();
        for (i, id) in FILM_ORDER.into_iter().enumerate() {
            l.films[i] = items[id].slot();
        }
        l.active = 1;
        l.last = 1;
        l.quick = items
            .iter()
            .filter(|r| {
                !r.film
                    && matches!(
                        r.record.name.as_str(),
                        "Classic Neg"
                            | "Kodak Portra 400"
                            | "Kodak 2383 CL-map"
                            | "Fuji Velvia 50"
                            | "CineStill 800T"
                    )
            })
            .map(Resource::slot)
            .collect();
        l
    }
    pub fn quick_count(&self) -> usize {
        self.quick.iter().filter(|s| !s.unlisted).count()
    }

    fn valid_film_order(&self) -> bool {
        self.films.iter().enumerate().all(|(i, slot)| {
            slot.id != 0 && !slot.unlisted && !self.films[..i].iter().any(|s| s.id == slot.id)
        })
    }

    fn encode(&self, revision: u32) -> Vec<u8> {
        let mut data = vec![0; HEADER];
        data[..4].copy_from_slice(b"PMS2");
        data[4..8].copy_from_slice(&revision.to_le_bytes());
        data[12..14].copy_from_slice(&(self.quick.len() as u16).to_le_bytes());
        data[14..16].copy_from_slice(&self.active.to_le_bytes());
        data[16..18].copy_from_slice(&self.last.to_le_bytes());
        data[18] = self.trigger;
        data[19] = self.auto_apply as u8 | ((self.half_exit as u8) << 1);
        data[20] = self.accent;
        data[21] = self.language;
        for s in self.films.iter().chain(&self.quick) {
            let p = s.params;
            data.extend_from_slice(&s.id.to_le_bytes());
            data.extend_from_slice(&[
                p.strength.round().clamp(0., 100.) as u8,
                p.wb_warm.round().clamp(-12., 12.) as i8 as u8,
                p.wb_tint.round().clamp(-12., 12.) as i8 as u8,
                p.contrast.round().clamp(-20., 20.) as i8 as u8,
                p.grain.index() as u8,
                ((s.unlisted as u8) << 2) | ((s.modified as u8) << 1),
                0,
                0,
            ]);
        }
        let sum = checksum(&data[12..]) ^ revision;
        data[8..12].copy_from_slice(&sum.to_le_bytes());
        data
    }
    fn parse(data: &[u8]) -> Option<Self> {
        if data.len() < HEADER || &data[..4] != b"PMS2" {
            return None;
        }
        let revision = word(&data[4..]);
        let short = |n| u16::from_le_bytes([data[n], data[n + 1]]);
        let count = short(12) as usize;
        if revision == 0
            || count > MAX_ITEMS
            || data.len() != HEADER + (SLOT_COUNT + count) * ROW
            || word(&data[8..]) != checksum(&data[12..]) ^ revision
        {
            return None;
        }
        let mut out = Self {
            revision,
            active: short(14),
            last: short(16),
            trigger: data[18],
            auto_apply: data[19] & 1 != 0,
            half_exit: data[19] & 2 != 0,
            accent: data[20],
            language: data[21],
            ..Default::default()
        };
        for (i, b) in data[HEADER..].chunks_exact(ROW).enumerate() {
            let s = Slot {
                id: word(b),
                params: FilmTuneParams {
                    strength: b[4] as f32,
                    wb_warm: b[5] as i8 as f32,
                    wb_tint: b[6] as i8 as f32,
                    contrast: b[7] as i8 as f32,
                    grain: GrainLevel::from_index(b[8] as usize),
                },
                unlisted: b[9] & 4 != 0,
                modified: b[9] & 2 != 0,
            };
            if i < SLOT_COUNT {
                out.films[i] = s;
            } else {
                out.quick.push(s);
            }
        }
        out.valid_film_order().then_some(out)
    }
    pub fn read(root: &Path) -> io::Result<Option<Self>> {
        let mut best = None;
        let mut present = false;
        for (i, file) in SETTINGS.iter().enumerate() {
            let path = root.join(DIRECTORY).join(file);
            if !path.try_exists()? {
                continue;
            }
            present = true;
            let data = match read(&path, HEADER + (SLOT_COUNT + MAX_ITEMS) * ROW) {
                Ok(b) => b,
                Err(e) if e.kind() == ErrorKind::InvalidData => continue,
                Err(e) => return Err(e),
            };
            if let Some(l) = Self::parse(&data)
                && l.revision as usize % 2 == i
                && best.as_ref().is_none_or(|b: &Self| b.revision < l.revision)
            {
                best = Some(l);
            }
        }
        if present && best.is_none() {
            return Err(invalid(
                "卡上没有可用的胶片和 LUT 配置，请先备份 PRISM 文件夹并检查配置格式",
            ));
        }
        Ok(best)
    }
}

pub fn load_resources(root: &Path) -> io::Result<Vec<Resource>> {
    load_catalog(root, &[])
}

/// Resolve known content IDs locally. A card scan only needs the index, settings
/// and user-supplied tables. The next full sync can restore a missing built-in.
pub fn load_catalog(root: &Path, known: &[Resource]) -> io::Result<Vec<Resource>> {
    let idx = read(&root.join(DIRECTORY).join(INDEX), 12 + MAX_ITEMS * 28)?;
    decode_catalog(root, known, &idx)
}

fn decode_catalog(root: &Path, known: &[Resource], idx: &[u8]) -> io::Result<Vec<Resource>> {
    let by_id: HashMap<_, _> = known.iter().map(|r| (r.id, r)).collect();
    let dir = root.join(DIRECTORY);
    if idx.len() < 12
        || &idx[..4] != b"PMI1"
        || idx.len() != 12 + word(&idx[4..]) as usize * 28
        || word(&idx[8..]) != checksum(&idx[12..])
    {
        return Err(invalid("资源索引无效"));
    }
    let mut result = Vec::new();
    let mut seen = std::collections::HashSet::new();
    for row in idx[12..].chunks_exact(28) {
        let id = word(row);
        if id == 0 || row[4] > 1 || !seen.insert(id) {
            return Err(invalid("资源索引无效"));
        }
        if let Some(&resource) = by_id.get(&id) {
            if resource.film != (row[4] != 0) {
                return Err(invalid("资源类型不匹配"));
            }
            result.push(resource.clone());
            continue;
        }
        let data = read(&dir.join(format!("{id:08X}.LUT")), 2220)?;
        if data.len() != 2220 || data[4..6] != [1, 0] {
            return Err(invalid("单项色表长度异常"));
        }
        let rec = NlutPack::parse(&data)
            .map_err(|_| invalid("色表文件无效"))?
            .records
            .remove(0);
        let item = Resource::new(rec, row[4] != 0, row[5], row[6]);
        if item.id != id {
            return Err(invalid("色表与索引不一致"));
        }
        result.push(item);
    }
    Ok(result)
}

/// The revision alone cannot distinguish two cards or an interrupted index update.
#[derive(Clone, Debug, Default, PartialEq)]
pub struct CardVersion {
    pub layout: Option<Layout>,
    index: Option<Vec<u8>>,
}

impl CardVersion {
    pub fn read(root: &Path) -> io::Result<Self> {
        let dir = root.join(DIRECTORY);
        if !root.try_exists()? {
            return Err(ErrorKind::NotConnected.into());
        }
        if dir.try_exists()? {
            let meta = fs::symlink_metadata(&dir)?;
            #[cfg(windows)]
            let linked = {
                use std::os::windows::fs::MetadataExt;
                meta.file_attributes() & 0x400 != 0 // FILE_ATTRIBUTE_REPARSE_POINT
            };
            #[cfg(not(windows))]
            let linked = meta.is_symlink();
            if linked || !meta.is_dir() {
                return Err(invalid("资源库目录无效"));
            }
        }
        let layout = Layout::read(root)?;
        let path = dir.join(INDEX);
        let index = if path.try_exists()? {
            Some(read(&path, 12 + MAX_ITEMS * 28)?)
        } else if layout.is_some() {
            return Err(invalid("相机资源索引缺失"));
        } else {
            None
        };
        Ok(Self { layout, index })
    }

    pub fn catalog(&self, root: &Path, known: &[Resource]) -> io::Result<Vec<Resource>> {
        match &self.index {
            Some(bytes) => decode_catalog(root, known, bytes),
            None => Ok(Vec::new()),
        }
    }

    pub fn saved(items: &[Resource], layout: Layout) -> Self {
        let index = encode_resources(items, |_, _| Ok(())).expect("no file I/O");
        // Compare with the actual on-card precision, including rounded sliders.
        let layout = Layout::parse(&layout.encode(layout.revision));
        Self {
            layout,
            index: Some(index),
        }
    }
}

/// Optimistic revision check prevents a stale desktop view from replacing edits made on camera.
pub fn save(root: &Path, items: &[Resource], layout: &Layout) -> io::Result<u32> {
    let version = CardVersion::read(root)?;
    save_checked(root, items, layout, &version, || Ok(()), |_| {})
}

/// Commit the exact preview, checking both the mounted device and the original
/// metadata before writing assets, again before publishing, and after readback.
pub fn save_verified(
    root: &Path,
    items: &[Resource],
    layout: &Layout,
    expected: &CardVersion,
    verify_target: impl Fn() -> io::Result<()>,
) -> io::Result<u32> {
    save_verified_with_progress(root, items, layout, expected, verify_target, |_| {})
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum LibraryProgress {
    Writing(usize),
    Verifying(usize),
}

pub fn save_verified_with_progress(
    root: &Path,
    items: &[Resource],
    layout: &Layout,
    expected: &CardVersion,
    verify_target: impl Fn() -> io::Result<()>,
    mut report: impl FnMut(LibraryProgress),
) -> io::Result<u32> {
    let revision = save_checked(root, items, layout, expected, &verify_target, |n| {
        report(LibraryProgress::Writing(n))
    })?;
    report(LibraryProgress::Verifying(0));
    verify_files(root, items, layout, revision, |n| {
        report(LibraryProgress::Verifying(n))
    })?;
    verify_target()?;
    Ok(revision)
}

fn save_checked(
    root: &Path,
    items: &[Resource],
    layout: &Layout,
    expected: &CardVersion,
    verify_target: impl Fn() -> io::Result<()>,
    mut report: impl FnMut(usize),
) -> io::Result<u32> {
    verify_target()?;
    if !root.is_dir()
        || items.is_empty()
        || items.len() > MAX_ITEMS
        || layout.quick.len() > MAX_ITEMS
    {
        return Err(invalid("无效的资源库大小或卡目录"));
    }
    let dir = root.join(DIRECTORY);
    let check = || -> io::Result<()> {
        if expected.layout.as_ref().map_or(0, |l| l.revision) != layout.revision
            || &CardVersion::read(root)? != expected
        {
            return Err(invalid("卡上槽位已更新，请重新读取后再写入"));
        }
        Ok(())
    };
    check()?;
    let revision = layout
        .revision
        .checked_add(1)
        .ok_or_else(|| invalid("槽位版本已满"))?;
    let mut ids = HashMap::new();
    for r in items {
        if r.id == 0 || ids.insert(r.id, r.film).is_some() {
            return Err(invalid("资源 ID 重复"));
        }
    }
    if !layout.valid_film_order() {
        return Err(invalid("胶片列表必须包含全部胶片且不能重复"));
    }
    for (i, s) in layout.films.iter().chain(&layout.quick).enumerate() {
        if ids.get(&s.id) != Some(&(i < SLOT_COUNT)) {
            return Err(invalid("槽位引用的资源不存在"));
        }
    }
    fs::create_dir_all(&dir)?;
    let mut done = 0;
    let idx = encode_resources(items, |name, data| {
        let path = dir.join(name);
        if !path.try_exists()? || fs::metadata(&path)?.len() != 2220 || read(&path, 2220)? != data {
            replace(&path, &data)?;
        }
        done += 1;
        report(done);
        Ok(())
    })?;
    verify_target()?;
    check()?;
    let path = dir.join(INDEX);
    if expected.index.as_ref() != Some(&idx) {
        replace(&path, &idx)?;
    }
    if Layout::read(root)? != expected.layout {
        return Err(invalid("机内配置版本已变化"));
    }
    replace(
        &dir.join(SETTINGS[revision as usize % 2]),
        &layout.encode(revision),
    )?;
    Ok(revision)
}

/// Verify the on-disk files against the snapshot that the user confirmed.
pub fn verify_saved(
    root: &Path,
    items: &[Resource],
    layout: &Layout,
    revision: u32,
) -> io::Result<()> {
    verify_files(root, items, layout, revision, |_| {})
}

fn verify_files(
    root: &Path,
    items: &[Resource],
    layout: &Layout,
    revision: u32,
    mut report: impl FnMut(usize),
) -> io::Result<()> {
    let directory = root.join(DIRECTORY);
    let check = |name: &str, data: &[u8]| -> io::Result<()> {
        if read(&directory.join(name), data.len())? != data {
            return Err(invalid("资源库回读不一致"));
        }
        Ok(())
    };
    let mut done = 0;
    let index = encode_resources(items, |name, bytes| {
        check(&name, &bytes)?;
        done += 1;
        report(done);
        Ok(())
    })?;
    check(INDEX, &index)?;
    check(SETTINGS[revision as usize % 2], &layout.encode(revision))?;
    if Layout::read(root)?.is_none_or(|saved| saved.revision != revision) {
        return Err(invalid("机内配置版本已变化"));
    }
    Ok(())
}

/// An isolated virtual SD card for Studio's live preview.
pub fn preview_card(items: &[Resource], layout: &Layout) -> io::Result<HashMap<String, Vec<u8>>> {
    if items.len() > MAX_ITEMS || layout.quick.len() > MAX_ITEMS {
        return Err(invalid("资源库已满"));
    }
    if !layout.valid_film_order() {
        return Err(invalid("胶片列表必须包含全部胶片且不能重复"));
    }
    let mut files = HashMap::new();
    let idx = encode_resources(items, |name, data| {
        files.insert(name, data);
        Ok(())
    })?;
    files.insert(INDEX.to_owned(), idx);
    files.insert(SETTINGS[1].to_owned(), layout.encode(1));
    Ok(files)
}

fn encode_resources(
    items: &[Resource],
    mut put: impl FnMut(String, Vec<u8>) -> io::Result<()>,
) -> io::Result<Vec<u8>> {
    let mut idx = vec![0; 12];
    idx[..4].copy_from_slice(b"PMI1");
    idx[4..8].copy_from_slice(&(items.len() as u32).to_le_bytes());
    for item in items {
        let data = NlutPack::encode(std::slice::from_ref(&item.record));
        idx.extend_from_slice(&item.id.to_le_bytes());
        let category = if !item.film && item.category != 11 && is_diagnostic(&item.record.name) {
            255
        } else {
            item.category
        };
        idx.extend_from_slice(&[item.film as u8, category, item.grain, 0]);
        idx.extend_from_slice(&data[8..28]);
        put(format!("{:08X}.LUT", item.id), data)?;
    }
    let hash = checksum(&idx[12..]);
    idx[8..12].copy_from_slice(&hash.to_le_bytes());
    Ok(idx)
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::cell::Cell;

    #[test]
    fn film_order_requires_the_whole_catalog_once() {
        let items = builtin_resources();
        let layout = Layout::initial(&items);
        assert!(Layout::parse(&layout.encode(1)).is_some());
        for replacement in [
            Slot::default(),
            layout.films[1],
            Slot {
                unlisted: true,
                ..layout.films[0]
            },
        ] {
            let mut invalid = layout.clone();
            invalid.films[0] = replacement;
            assert!(Layout::parse(&invalid.encode(1)).is_none());
            assert!(preview_card(&items, &invalid).is_err());
        }
    }

    #[test]
    fn usb_sync_requires_the_same_target_through_readback() {
        let root = std::env::current_exe()
            .unwrap()
            .with_file_name(format!("usb-stages-{}", std::process::id()));
        fs::create_dir(&root).unwrap();
        let items = &builtin_resources()[..SLOT_COUNT];
        let mut layout = Layout::initial(items);
        let original = CardVersion::read(&root).unwrap();
        for fail_at in 1..=3 {
            let checks = Cell::new(0);
            let result = save_verified(&root, items, &layout, &original, || {
                checks.set(checks.get() + 1);
                if checks.get() == fail_at {
                    Err(ErrorKind::NotConnected.into())
                } else {
                    Ok(())
                }
            });
            assert_eq!(result.unwrap_err().kind(), ErrorKind::NotConnected);
            assert_eq!(checks.get(), fail_at);
            if fail_at == 1 {
                assert!(!root.join(DIRECTORY).exists());
            }
            if fail_at < 3 {
                assert_eq!(CardVersion::read(&root).unwrap(), original);
            }
        }
        // Loss after readback is not success, even if the files made it to disk.
        layout.revision = 1;
        let saved = CardVersion::read(&root).unwrap();
        assert_eq!(saved, CardVersion::saved(items, layout.clone()));
        let mut replacement = layout.clone();
        replacement.films.swap(0, 1);
        fs::write(root.join("PRISM/USER1.DAT"), replacement.encode(1)).unwrap();
        assert!(save_verified(&root, items, &layout, &saved, || Ok(())).is_err());
        assert_eq!(Layout::read(&root).unwrap().unwrap(), replacement);
        fs::write(root.join("PRISM/USER1.DAT"), layout.encode(1)).unwrap();
        fs::write(root.join("PRISM/INDEX.PMI"), b"changed").unwrap();
        assert!(save_verified(&root, items, &layout, &saved, || Ok(())).is_err());
        assert_eq!(fs::read(root.join("PRISM/INDEX.PMI")).unwrap(), b"changed");
        fs::remove_dir_all(root).unwrap();
    }
}
