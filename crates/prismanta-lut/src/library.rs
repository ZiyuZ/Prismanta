//! Card format shared with firmware/core/include/prismanta_library.h.
//! Data is little endian. Only the two rotating settings files change on camera.
use crate::{FilmTuneParams, GrainLevel, NlutPack, NlutRecord, catalog};
use std::{
    collections::HashMap,
    fs,
    io::{self, Error, ErrorKind, Read, Write},
    path::Path,
};

pub const SLOT_COUNT: usize = catalog::ORIGINAL + catalog::STOCKS.len();
pub const FILM_ORDER: [usize; SLOT_COUNT] = catalog::order();
pub const MAX_ITEMS: usize = 4096;
pub const DIRECTORY: &str = "PRISM";
pub const INDEX: &str = "INDEX.PMI";
pub const SWATCHES: &str = "SWATCH.PMI";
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
    /// Non-zero for a film and its alternate scans (category zero).
    pub family: u8,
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
            family: 0,
            grain,
            record,
        }
    }
    pub fn lut(record: NlutRecord) -> Self {
        let mut item = Self::new(record, false, catalog::CUSTOM, 0);
        // Imports can have the same title as a built-in. Match the actual table.
        if let Some(&index) = catalog::LUTS
            .iter()
            .find(|&&i| embedded_luts()[i].id == item.id)
        {
            item.category = catalog::lut_category(index);
        }
        item
    }
    fn wb(&self) -> (i8, i8) {
        if self.film && self.family > 0 {
            catalog::film_wb(usize::from(self.family) - 1)
        } else {
            (0, 0)
        }
    }
    pub fn slot(&self) -> Slot {
        let (warm, tint) = self.wb();
        Slot {
            id: self.id,
            params: FilmTuneParams {
                strength: 100.,
                grain: GrainLevel::from_index(self.grain as usize),
                wb_warm: warm.into(),
                wb_tint: tint.into(),
                ..Default::default()
            },
            ..Default::default()
        }
    }
}

fn builtin_films() -> impl Iterator<Item = Resource> {
    const GRAIN: [u8; catalog::ORIGINAL] = [
        1, 1, 1, 0, 0, 1, 2, 1, 2, 1, 0, 0, 1, 1, 2, 0, 1, 1, 1, 3, 2, 0, 0, 0,
    ];
    NlutPack::builtin_films()
        .records
        .into_iter()
        .enumerate()
        .map(|(i, record)| Resource::new(record, true, catalog::film_category(i), GRAIN[i]))
}

pub fn is_diagnostic(name: &str) -> bool {
    matches!(name, "Identity (test)" | "Tint test Cr+" | "Tint test Cb+")
}

fn pack_records() -> &'static [NlutRecord] {
    static PACK: std::sync::OnceLock<NlutPack> = std::sync::OnceLock::new();
    &PACK.get_or_init(NlutPack::builtin_luts).records
}

/// The full embedded pack may also be present on a card as standalone LUTs.
/// Match by content ID so imports with similar names stay independent.
pub fn embedded_luts() -> &'static [Resource] {
    static PACK: std::sync::OnceLock<Vec<Resource>> = std::sync::OnceLock::new();
    PACK.get_or_init(|| {
        pack_records()
            .iter()
            .cloned()
            .enumerate()
            .map(|(i, record)| Resource::new(record, false, catalog::lut_category(i), 0))
            .collect()
    })
}

pub fn builtin_resources() -> Vec<Resource> {
    let pack = pack_records();
    let mut items: Vec<_> = builtin_films().collect();
    for &(index, category, _, name, _, _) in catalog::STOCKS {
        let record = pack[index].clone();
        debug_assert_eq!(record.name, name);
        items.push(Resource::new(
            record,
            true,
            catalog::film_category(items.len()),
            u8::from(matches!(category, 1 | 4)),
        ));
    }
    items.extend(catalog::LUTS.iter().map(|&i| embedded_luts()[i].clone()));
    for i in 0..SLOT_COUNT {
        let family = (i + 1) as u8;
        items[i].family = family;
        for &index in catalog::scans(i) {
            let mut scan = Resource::new(pack[index].clone(), true, 0, 0);
            scan.family = family;
            items.push(scan);
        }
    }
    items
}

/// Shared presets for first install and explicit resets. Never apply during normal sync.
#[derive(Default, Clone, Copy, PartialEq, Eq, Debug)]
pub enum LutSelection {
    #[default]
    Featured,
    All,
    None,
}

#[derive(Default, Clone, Copy, PartialEq, Eq, Debug)]
pub struct InstallSelection {
    pub all_films: bool,
    pub luts: LutSelection,
}

impl InstallSelection {
    pub fn resources(self, layout: &mut Layout) -> Vec<Resource> {
        let mut items = builtin_resources();
        let initial = Layout::initial(&items);
        layout.films = initial.films;
        if !self.all_films {
            layout.films.truncate(catalog::FEATURED.len());
        }
        layout.active = 1;
        layout.last = 1;
        layout.quick = initial.quick;
        if self.luts == LutSelection::None {
            layout.quick.clear();
        }
        items.retain(|r| {
            r.film || self.luts == LutSelection::All || layout.quick.iter().any(|s| s.id == r.id)
        });
        retain_selected_films(&mut items, layout);
        items
    }
}

pub fn retain_selected_films(items: &mut Vec<Resource>, layout: &Layout) {
    let ids: std::collections::HashSet<_> = layout.films.iter().map(|s| s.id).collect();
    let families: std::collections::HashSet<_> = items
        .iter()
        .filter(|r| r.film && ids.contains(&r.id))
        .map(|r| r.family)
        .collect();
    items.retain(|r| !r.film || families.contains(&r.family));
}

pub fn film_record(index: usize, variant: u8, original: &NlutRecord) -> NlutRecord {
    match catalog::scans(index).get(usize::from(variant).wrapping_sub(1)) {
        Some(&id) => pack_records()[id].clone(),
        None => original.clone(),
    }
}

#[derive(Clone, Copy, Debug, Default, PartialEq)]
pub struct Slot {
    pub id: u32,
    pub params: FilmTuneParams,
    /// Keep the active grade and per-LUT tuning outside the Quick shelf.
    pub unlisted: bool,
    pub modified: bool,
    pub variant: u8,
}

#[repr(u8)]
#[derive(Clone, Copy, Default, Debug, PartialEq, Eq)]
pub enum UpdateMode {
    #[default]
    Prompt = 0,
    Off = 1,
    Auto = 2,
}

impl UpdateMode {
    fn decode(value: u8) -> Option<Self> {
        match value {
            0 => Some(Self::Prompt),
            1 => Some(Self::Off),
            2 => Some(Self::Auto),
            _ => None,
        }
    }
}

#[derive(Clone, Debug, PartialEq)]
pub struct Layout {
    pub revision: u32,
    pub films: Vec<Slot>,
    pub quick: Vec<Slot>,
    pub active: u16,
    pub last: u16,
    pub trigger: u8,
    pub auto_apply: bool,
    pub half_exit: bool,
    pub accent: u8,
    pub language: u8,
    pub update_mode: UpdateMode,
}
impl Default for Layout {
    fn default() -> Self {
        Self {
            revision: 0,
            films: vec![Slot::default(); SLOT_COUNT],
            quick: vec![],
            active: 0,
            last: 0,
            trigger: 0,
            auto_apply: true,
            half_exit: true,
            accent: 0,
            language: 0,
            update_mode: UpdateMode::Prompt,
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
            .filter(|r| !r.film)
            .take(catalog::FEATURED_LUTS)
            .map(Resource::slot)
            .collect();
        l
    }
    pub fn quick_count(&self) -> usize {
        self.quick.iter().filter(|s| !s.unlisted).count()
    }

    fn valid_film_order(&self) -> bool {
        let mut seen = std::collections::HashSet::new();
        !self.films.is_empty()
            && self
                .films
                .iter()
                .all(|slot| slot.id != 0 && !slot.unlisted && seen.insert(slot.id))
    }

    pub fn first_quick(&self) -> u16 {
        self.films.len() as u16 + 1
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
        data[22] = self.update_mode as u8;
        data[23] = 0;
        for s in self.films.iter().chain(&self.quick) {
            let p = s.params;
            data.extend_from_slice(&s.id.to_le_bytes());
            data.extend_from_slice(&[
                p.strength.round().clamp(0., 100.) as u8,
                p.wb_warm.round().clamp(-12., 12.) as i8 as u8,
                p.wb_tint.round().clamp(-12., 12.) as i8 as u8,
                p.contrast.round().clamp(-20., 20.) as i8 as u8,
                p.grain.index() as u8,
                (s.variant << 3) | ((s.unlisted as u8) << 2) | ((s.modified as u8) << 1),
            ]);
            data.extend_from_slice(&p.photo.pack().to_le_bytes());
        }
        let sum = checksum(&data[12..]) ^ revision;
        data[8..12].copy_from_slice(&sum.to_le_bytes());
        data
    }
    fn parse(data: &[u8]) -> Option<Self> {
        if data.len() < HEADER || &data[..4] != b"PMS2" || data[23] != 0 {
            return None;
        }
        let revision = word(&data[4..]);
        let short = |n| u16::from_le_bytes([data[n], data[n + 1]]);
        let count = short(12) as usize;
        // PMS2 stores the LUT count. The preceding rows are all film slots.
        let rows = (data.len() - HEADER) / ROW;
        if revision == 0
            || rows > MAX_ITEMS
            || count >= rows
            || data.len() != HEADER + rows * ROW
            || word(&data[8..]) != checksum(&data[12..]) ^ revision
        {
            return None;
        }
        let mut out = Self {
            revision,
            films: Vec::with_capacity(rows - count),
            active: short(14),
            last: short(16),
            trigger: data[18],
            auto_apply: data[19] & 1 != 0,
            half_exit: data[19] & 2 != 0,
            accent: data[20],
            language: data[21],
            update_mode: UpdateMode::decode(data[22])?,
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
                    photo: crate::PhotoTune::unpack(u16::from_le_bytes([b[10], b[11]]))?,
                },
                unlisted: b[9] & 4 != 0,
                modified: b[9] & 2 != 0,
                variant: b[9] >> 3,
            };
            if i < rows - count {
                out.films.push(s);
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
            let data = match read(&path, HEADER + MAX_ITEMS * ROW) {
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
        let mut item = Resource::new(rec, row[4] != 0, row[5], row[6] & 3);
        item.family = row[7];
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
        || layout.films.len() + layout.quick.len() > MAX_ITEMS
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
        return Err(invalid("胶片列表不能为空或包含重复胶片"));
    }
    for (i, s) in layout.films.iter().chain(&layout.quick).enumerate() {
        if ids.get(&s.id) != Some(&(i < layout.films.len())) {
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
    let colors = encode_swatches(items, &idx);
    let palette = dir.join(SWATCHES);
    if expected.index.as_ref() != Some(&idx)
        || read(&palette, colors.len()).as_deref().ok() != Some(colors.as_slice())
    {
        replace(&palette, &colors)?;
    }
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
    check(SWATCHES, &encode_swatches(items, &index))?;
    check(SETTINGS[revision as usize % 2], &layout.encode(revision))?;
    if Layout::read(root)?.is_none_or(|saved| saved.revision != revision) {
        return Err(invalid("机内配置版本已变化"));
    }
    Ok(())
}

/// An isolated virtual SD card for Studio's live preview.
pub fn preview_card(items: &[Resource], layout: &Layout) -> io::Result<HashMap<String, Vec<u8>>> {
    if items.len() > MAX_ITEMS || layout.films.len() + layout.quick.len() > MAX_ITEMS {
        return Err(invalid("资源库已满"));
    }
    if !layout.valid_film_order()
        || layout
            .films
            .iter()
            .any(|slot| !items.iter().any(|r| r.film && r.id == slot.id))
    {
        return Err(invalid("胶片列表为空、包含重复胶片或缺少对应资源"));
    }
    let mut files = HashMap::new();
    let idx = encode_resources(items, |name, data| {
        files.insert(name, data);
        Ok(())
    })?;
    files.insert(SWATCHES.to_owned(), encode_swatches(items, &idx));
    files.insert(INDEX.to_owned(), idx);
    files.insert(SETTINGS[1].to_owned(), layout.encode(1));
    Ok(files)
}

/// Optional camera artwork, in catalog order. Each entry contains five
/// little-endian RGB565 samples. The index checksum prevents stale previews
/// if a card is disconnected during sync. Film entries reserve blank rows.
fn encode_swatches(items: &[Resource], index: &[u8]) -> Vec<u8> {
    let mut data = vec![0; 12 + 10 * items.len()];
    data[..4].copy_from_slice(b"PMW1");
    data[4..8].copy_from_slice(&index[8..12]);
    // Fixed reference colors shared with the in-memory NLUT renderer.
    let samples = [
        [39, 46, 65],
        [76, 145, 174],
        [123, 151, 96],
        [212, 140, 95],
        [235, 224, 202],
    ];
    for (row, item) in data[12..].chunks_exact_mut(10).zip(items) {
        if item.film {
            continue;
        }
        for (dst, rgb) in row.chunks_exact_mut(2).zip(samples) {
            let [r, g, b] = item.record.sample_rgb(rgb).map(|v| v as u16);
            let pixel = ((r >> 3) << 11) | ((g >> 2) << 5) | (b >> 3);
            dst.copy_from_slice(&pixel.to_le_bytes());
        }
    }
    let hash = checksum(&data[12..]);
    data[8..12].copy_from_slice(&hash.to_le_bytes());
    data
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
        let category = if !item.film
            && item.record.group != crate::LOG_CUSTOM
            && item.record.group != catalog::CUSTOM
            && is_diagnostic(&item.record.name)
        {
            255
        } else {
            item.category
        };
        let (warm, tint) = item.wb();
        let defaults = item.grain | ((warm as u8 & 7) << 2) | ((tint as u8 & 7) << 5);
        idx.extend_from_slice(&[item.film as u8, category, defaults, item.family]);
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
    fn pms2_update_mode_and_reserved_byte() {
        let mut layout = Layout::initial(&builtin_resources());
        assert_eq!(
            Layout::parse(&layout.encode(1)).unwrap().update_mode,
            UpdateMode::Prompt
        );
        for (mode, id) in [
            (UpdateMode::Prompt, 0),
            (UpdateMode::Off, 1),
            (UpdateMode::Auto, 2),
        ] {
            layout.update_mode = mode;
            let bytes = layout.encode(9);
            assert_eq!(&bytes[22..24], &[id, 0]);
            assert_eq!(word(&bytes[8..]), checksum(&bytes[12..]) ^ 9);
            let parsed = Layout::parse(&bytes).unwrap();
            assert_eq!(parsed.update_mode, mode);
            assert_eq!(parsed.films, layout.films);
            assert_eq!(parsed.quick, layout.quick);
        }
        for offset in [22, 23] {
            let mut bytes = layout.encode(3);
            bytes[offset] = 255;
            let sum = checksum(&bytes[12..]) ^ 3;
            bytes[8..12].copy_from_slice(&sum.to_le_bytes());
            assert!(Layout::parse(&bytes).is_none());
        }
    }

    #[test]
    fn menu_categories_do_not_change_identity_or_capture_user_imports() {
        let items = builtin_resources();
        let mut counts = [0; 8];
        for r in items.iter().take(SLOT_COUNT) {
            counts[r.category as usize] += 1;
        }
        assert_eq!(counts[0], 0);
        assert!(counts[1..].iter().all(|&n| n > 0));
        let mut groups = Vec::new();
        for r in items.iter().filter(|r| !r.film) {
            let again = Resource::lut(r.record.clone());
            assert_eq!((again.id, again.category), (r.id, r.category));
            groups.push(r.category);
            let mut imported = r.record.clone();
            imported.table_ycbcr6[0] ^= 1;
            assert_eq!(Resource::lut(imported).category, catalog::CUSTOM);
        }
        groups.sort();
        assert_eq!(groups, [12, 12, 13, 13, 14, 14, 14, 15, 15, 16, 16]);
    }

    #[test]
    fn pack_has_no_unaccounted_looks() {
        let resources = builtin_resources();
        for (i, record) in pack_records().iter().enumerate() {
            // Three test patterns and four metering aids are not shooting looks.
            if matches!(i,0..=2|10..=13) {
                continue;
            }
            assert_eq!(
                resources
                    .iter()
                    .filter(|r| r.record.name == record.name)
                    .count(),
                1,
                "{}",
                record.name
            );
        }
    }

    #[test]
    fn photo_defaults_and_tuning_round_trip_with_scans_and_luts() {
        let items = builtin_resources();
        let mut layout = Layout::initial(&items);
        let slot = &mut layout.films[0];
        assert_eq!(slot.params.photo, crate::PhotoTune::default());
        assert_eq!(slot.params.wb_warm, f32::from(catalog::film_wb(0).0));
        slot.params.photo = crate::PhotoTune {
            shadows: -3,
            highlights: 2,
            diffusion: 3,
            halation: 1,
        };
        layout.quick[0].params.photo = slot.params.photo;
        let restored = Layout::parse(&layout.encode(7)).unwrap();
        assert_eq!(layout.films, restored.films);
        assert_eq!(layout.quick, restored.quick);
    }

    #[test]
    fn scans_belong_to_one_stock_and_survive_a_layout_round_trip() {
        let items = builtin_resources();
        let mut layout = Layout::initial(&items);
        let mut ids = std::collections::HashSet::new();
        for r in &items {
            assert!(ids.insert(r.id), "{}", r.record.name);
        }
        for (i, stock) in items[..SLOT_COUNT].iter().enumerate() {
            assert_eq!(
                items.iter().filter(|r| r.family == stock.family).count(),
                1 + catalog::scans(i).len()
            );
            assert!(catalog::scans(i).len() <= 31);
        }
        layout.films[1].variant = 3;
        assert_eq!(
            Layout::parse(&layout.encode(1)).unwrap().films,
            layout.films
        );
    }

    #[test]
    fn gr_films_share_digital_category_and_keep_a_neutral_high_contrast_curve() {
        let items = builtin_resources();
        let find = |name: &str| {
            items
                .iter()
                .find(|r| r.film && r.record.name == name)
                .unwrap()
        };
        let positive = find("GR Positive");
        let negative = find("GR Negative");
        let mono = find("GR Hi-Contrast B&W");
        assert_eq!(
            (positive.category, negative.category, mono.category),
            (6, 6, 6)
        );
        let sample = [188, 92, 48];
        assert_ne!(
            positive.record.sample_rgb(sample),
            negative.record.sample_rgb(sample)
        );
        let gray = mono.record.sample_rgb(sample);
        assert_eq!(gray, [gray[0]; 3]);
        assert!(mono.record.sample_rgb([64; 3])[0] < 40.);
        assert!(mono.record.sample_rgb([192; 3])[0] > 215.);
    }

    #[test]
    fn film_order_accepts_a_subset_but_requires_valid_unique_stocks() {
        let items = builtin_resources();
        let layout = Layout::initial(&items);
        let mut subset = layout.clone();
        subset.films.truncate(1);

        assert_eq!(subset.films.len(), 1);
        assert!(preview_card(&items, &subset).is_ok());
        subset.films.clear();
        assert!(preview_card(&items, &subset).is_err());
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
