use super::*;
use prismanta_lut::import::{self, ImportError, Imported};

pub(crate) struct ImportBatch {
    entries: Vec<(u32, LutEntry)>,
    error: Option<(String, ImportError)>,
}

// Run file IO, decoding and camera table conversion on the background executor.
pub(crate) fn load_luts(paths: Vec<PathBuf>) -> ImportBatch {
    let mut batch = ImportBatch {
        entries: Vec::new(),
        error: None,
    };
    for path in paths {
        let entries = match import::load(&path) {
            Ok(entries) => entries,
            Err(error) => {
                batch.error.get_or_insert_with(|| {
                    (
                        path.file_name()
                            .unwrap_or_default()
                            .to_string_lossy()
                            .into_owned(),
                        error,
                    )
                });
                continue;
            }
        };
        for item in entries {
            let (name, source, input_base) = match item {
                Imported::Cube(name, lut, base) => (name, LutSource::Cube(lut.into()), base),
                Imported::Nlut(r) => {
                    let base = if r.record.group == prismanta_lut::LOG_CUSTOM {
                        LutInputBase::VLogL
                    } else {
                        LutInputBase::Standard
                    };
                    let name = if r.record.name.is_empty() {
                        format!("LUT {:08X}", r.id)
                    } else {
                        r.record.name.clone()
                    };
                    (name, LutSource::Nlut(r.record), base)
                }
            };
            let mut entry = LutEntry {
                id: String::new(),
                name,
                source,
                input_base,
                group: catalog::CUSTOM,
                strength: 100.,
                grain: GrainLevel::Off,
                photo: Default::default(),
                in_camera: true,
            };
            let id = StudioState::resource(&entry).id;
            entry.id = format!("import-{id:08x}");
            batch.entries.push((id, entry));
        }
    }
    batch
}

impl StudioState {
    pub(crate) fn import_luts(&mut self, batch: ImportBatch) -> Option<usize> {
        let lang = self.lang;
        self.lut_import_error = batch.error.map(|(file, err)| {
            let message = match err {
                ImportError::Read => t(lang, "无法读取文件", "Cannot read file"),
                ImportError::NoCubes => t(
                    lang,
                    "压缩包中没有 .cube 文件",
                    "No .cube files in the archive",
                ),
                ImportError::TooLarge => t(
                    lang,
                    "文件过大，请分批导入",
                    "File too large. Import smaller batches.",
                ),
                ImportError::Invalid(name) => {
                    return format!(
                        "{} · {}",
                        t(lang, "LUT 格式无效", "Invalid LUT"),
                        if name.is_empty() { file } else { name }
                    );
                }
            };
            format!("{file} · {message}")
        });
        let mut known: HashSet<_> = self.luts.iter().map(|e| Self::resource(e).id).collect();
        let first = self.luts.len();
        self.luts.extend(
            batch
                .entries
                .into_iter()
                .filter_map(|(id, entry)| known.insert(id).then_some(entry)),
        );
        if self.luts.len() == first {
            self.lut_import_error
                .get_or_insert_with(|| t(lang, "没有可添加的新 LUT", "No new LUTs to add").into());
            None
        } else {
            Some(first)
        }
    }
}
