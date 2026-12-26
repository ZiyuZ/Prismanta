use std::path::PathBuf;

use prismanta_flash::{CameraCfg, CameraModel, SdCardInfo};
use prismanta_lut::catalog;
use prismanta_lut::library::{self, CardVersion, Layout, Resource, Slot};
use prismanta_lut::{FilmTuneParams, GrainLevel, Lut3D, LutInputBase, NlutPack, NlutRecord};
use std::{
    collections::{HashMap, HashSet},
    io,
    path::Path,
};

use crate::i18n::{UiLang, t};
use crate::prefs_store::SavedSlot;

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum StudioScreen {
    Welcome,
    Home,
    Films,
    Luts,
    Firmware,
    Install,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum FilmCategory {
    All,
    Negative,
    Slide,
    Cinema,
    Monochrome,
    Instant,
    Digital,
    Special,
}

impl FilmCategory {
    pub const ALL: [Self; 8] = [
        Self::All,
        Self::Negative,
        Self::Slide,
        Self::Cinema,
        Self::Monochrome,
        Self::Instant,
        Self::Digital,
        Self::Special,
    ];

    pub fn label(self, lang: UiLang) -> &'static str {
        match self {
            Self::All => t(lang, "全部", "All"),
            Self::Negative => t(lang, "负片", "Negative"),
            Self::Slide => t(lang, "反转片", "Slide"),
            Self::Cinema => t(lang, "电影", "Cinema"),
            Self::Monochrome => t(lang, "黑白", "Mono"),
            Self::Instant => t(lang, "即时成像", "Instant"),
            Self::Digital => t(lang, "数码风格", "Digital"),
            Self::Special => t(lang, "特殊胶片", "Special"),
        }
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum LutGroupFilter {
    All,
    Synced,
    Category(u8),
}
impl LutGroupFilter {
    pub const ALL: [Self; 8] = [
        Self::All,
        Self::Synced,
        Self::Category(catalog::DAILY),
        Self::Category(catalog::CINEMATIC),
        Self::Category(catalog::NIGHT),
        Self::Category(catalog::CREATIVE),
        Self::Category(catalog::CONVERSION),
        Self::Category(catalog::CUSTOM),
    ];
    pub fn label(self, lang: UiLang) -> &'static str {
        match self {
            Self::All => t(lang, "全部", "All"),
            Self::Synced => t(lang, "快捷", "Quick"),
            Self::Category(group) => lut_group_name(group, lang),
        }
    }
    pub fn matches(self, entry: &LutEntry) -> bool {
        match self {
            Self::All => true,
            Self::Synced => entry.in_camera,
            Self::Category(group) => entry.group == group,
        }
    }
}

pub fn lut_group_name(group: u8, lang: UiLang) -> &'static str {
    match group {
        catalog::DAILY => t(lang, "日常", "Everyday"),
        catalog::CINEMATIC => t(lang, "电影感", "Cinematic"),
        catalog::NIGHT => t(lang, "夜景", "Night"),
        catalog::CREATIVE => t(lang, "创意", "Creative"),
        catalog::CONVERSION => t(lang, "色彩转换", "Conversion"),
        _ => t(lang, "自定义", "Custom"),
    }
}

pub use prismanta_sim::SimLang as OsdLanguage;

pub use prismanta_flash::trigger::{Trigger as FnShortcut, TriggerKey};

pub fn shortcut_label(shortcut: FnShortcut, lang: UiLang) -> String {
    let action = if shortcut.hold {
        t(lang, "长按", "Hold")
    } else {
        t(lang, "短按", "Press")
    };
    format!("{action} {}", shortcut.key.label())
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum BootMode {
    Ram,
    Flash,
}

impl BootMode {
    pub fn label(self, lang: UiLang) -> &'static str {
        match self {
            Self::Ram => t(lang, "RAM 临时模式", "RAM Mode"),
            Self::Flash => t(lang, "Flash 持久模式", "Flash Mode"),
        }
    }
}

#[derive(Debug, Clone)]
pub struct FilmPreset {
    pub id: &'static str,
    pub brand: &'static str,
    pub name: &'static str,
    pub iso: &'static str,
    pub desc_zh: &'static str,
    pub desc_en: &'static str,
    pub category: FilmCategory,
    pub canister: [std::cell::OnceCell<std::sync::Arc<gpui_kit::RenderImage>>; 3],
    pub nlut: NlutRecord,
    pub default_params: FilmTuneParams,
}

impl FilmPreset {
    pub fn desc(&self, lang: UiLang) -> &'static str {
        t(lang, self.desc_zh, self.desc_en)
    }
}

#[derive(Debug, Clone)]
pub struct CameraSlot {
    pub number: usize,
    pub preset_index: usize,
    pub variant: u8,
    pub params: FilmTuneParams,
    pub modified: bool,
}

#[derive(Debug, Clone)]
pub enum LutSource {
    Cube(std::sync::Arc<Lut3D>),
    Nlut(NlutRecord),
}

#[derive(Debug, Clone)]
pub struct LutEntry {
    pub id: String,
    pub name: String,
    pub group: u8,
    pub source: LutSource,
    pub input_base: LutInputBase,
    pub strength: f32,
    pub in_camera: bool,
    pub grain: GrainLevel,
    pub photo: prismanta_lut::PhotoTune,
}

mod import;
pub(crate) use import::load_luts;

impl LutEntry {
    pub fn visible(&self) -> bool {
        !matches!(&self.source, LutSource::Nlut(r) if !matches!(r.group, catalog::CUSTOM | prismanta_lut::LOG_CUSTOM) && library::is_diagnostic(&r.name))
    }

    /// The camera may have tuned WB and contrast independently for this LUT.
    pub(crate) fn camera_slot(&self, resource: &Resource, saved: &[Slot]) -> Slot {
        let mut slot = saved
            .iter()
            .find(|s| s.id == resource.id)
            .copied()
            .unwrap_or_else(|| resource.slot());
        slot.unlisted = !self.in_camera;
        slot.params.strength = self.strength;
        slot.params.grain = self.grain;
        slot.params.photo = self.photo;
        slot.modified |= self.strength != 100.
            || self.grain != GrainLevel::Off
            || self.photo != Default::default();
        slot
    }
}

#[derive(Debug, Clone, Copy)]
pub struct CameraPrefs {
    pub osd_language: OsdLanguage,
    pub update_mode: library::UpdateMode,
    pub fn_shortcut: FnShortcut,
    pub auto_apply_last: bool,
    pub half_shutter_exit: bool,
    pub backup_before_sync: bool,
}

#[derive(Clone, Copy, Default)]
pub(crate) struct ResetOptions {
    pub selection: library::InstallSelection,
    pub preferences: bool,
}

#[derive(Debug, Clone)]
pub struct StudioState {
    pub lang: UiLang,
    pub screen: StudioScreen,
    pub skip_welcome_next: bool,
    pub target_model: CameraModel,
    pub sd_card: Option<SdCardInfo>,
    card_layout: Layout,
    card_version: CardVersion,
    card_root: Option<PathBuf>,
    pub ram_activating: bool,
    pub sync_feedback: Option<String>,
    pub sync_feedback_is_error: bool,
    pub firmware_version: &'static str,
    pub boot_mode: BootMode,

    // Film order and per-film tuning
    pub film_presets: Vec<FilmPreset>,
    pub install_selection: library::InstallSelection,
    card_luts: Option<HashSet<u32>>,
    pub slots: Vec<CameraSlot>,
    removed_slots: Vec<CameraSlot>,
    pub selected_slot_idx: usize,
    pub film_category: FilmCategory,
    pub slot_tweak_open: bool,
    pub lut_tweak_open: bool,
    pub slots_dirty: bool,

    // The quick list is a subset of the full LUT library.
    pub luts: Vec<LutEntry>,
    pub selected_lut_idx: usize,
    pub lut_group_filter: LutGroupFilter,
    pub lut_search_query: String,
    pub lut_import_error: Option<String>,
    pub luts_dirty: bool,

    // Shared reference photo & split compare state
    pub active_photo_idx: usize,
    pub split_compare: bool,
    pub preview_zoom: bool,
    pub split_ratio: f32,

    // Camera Preferences
    pub prefs: CameraPrefs,
    trigger_dirty: bool,
    language_dirty: bool,
    update_mode_dirty: bool,
}

struct FilmMeta {
    id: &'static str,
    brand: &'static str,
    name: &'static str,
    iso: &'static str,
    desc_zh: &'static str,
    desc_en: &'static str,
    grain: GrainLevel,
}

const BUILTIN_FILM_META: [FilmMeta; catalog::ORIGINAL] = [
    FilmMeta {
        id: "classic-neg",
        brand: "FUJIFILM",
        name: "Classic Neg",
        iso: "400",
        desc_zh: "青绿暗部 · 暖调高光",
        desc_en: "Cool teal shadows · warm highlights",
        grain: GrainLevel::Low,
    },
    FilmMeta {
        id: "classic-chrome",
        brand: "FUJIFILM",
        name: "Classic Chrome",
        iso: "200",
        desc_zh: "低饱和度 · 纪实摄影",
        desc_en: "Low saturation · documentary",
        grain: GrainLevel::Low,
    },
    FilmMeta {
        id: "portra-400",
        brand: "KODAK",
        name: "Portra 400",
        iso: "400",
        desc_zh: "肤色偏暖 · 色调过渡柔和",
        desc_en: "Warm skin tones · soft roll-off",
        grain: GrainLevel::Low,
    },
    FilmMeta {
        id: "portra-160",
        brand: "KODAK",
        name: "Portra 160",
        iso: "160",
        desc_zh: "柔和色调 · 人像摄影",
        desc_en: "Soft tones · portraits",
        grain: GrainLevel::Off,
    },
    FilmMeta {
        id: "ektar-100",
        brand: "KODAK",
        name: "Ektar 100",
        iso: "100",
        desc_zh: "高饱和度 · 彩色负片",
        desc_en: "High saturation · colour negative",
        grain: GrainLevel::Off,
    },
    FilmMeta {
        id: "gold-200",
        brand: "KODAK",
        name: "Gold 200",
        iso: "200",
        desc_zh: "暖黄色调 · 日光拍摄",
        desc_en: "Warm yellow tones · daylight",
        grain: GrainLevel::Low,
    },
    FilmMeta {
        id: "ultramax-400",
        brand: "KODAK",
        name: "UltraMax 400",
        iso: "400",
        desc_zh: "蓝色饱和度较高",
        desc_en: "Saturated blues",
        grain: GrainLevel::Standard,
    },
    FilmMeta {
        id: "pro-400h",
        brand: "FUJIFILM",
        name: "Pro 400H",
        iso: "400",
        desc_zh: "浅色调 · 柔和反差",
        desc_en: "Light tones · soft contrast",
        grain: GrainLevel::Low,
    },
    FilmMeta {
        id: "superia-400",
        brand: "FUJIFILM",
        name: "Superia 400",
        iso: "400",
        desc_zh: "暗部偏青绿 · 街头摄影",
        desc_en: "Green shadows · street photography",
        grain: GrainLevel::Standard,
    },
    FilmMeta {
        id: "vista-200",
        brand: "AGFA",
        name: "Vista 200",
        iso: "200",
        desc_zh: "红色偏暖 · 饱和度较高",
        desc_en: "Warm reds · higher saturation",
        grain: GrainLevel::Low,
    },
    FilmMeta {
        id: "velvia-50",
        brand: "FUJIFILM",
        name: "Velvia 50",
        iso: "50",
        desc_zh: "高反差 · 高饱和度",
        desc_en: "High contrast · high saturation",
        grain: GrainLevel::Off,
    },
    FilmMeta {
        id: "provia-100f",
        brand: "FUJIFILM",
        name: "Provia 100F",
        iso: "100",
        desc_zh: "中性色调 · 彩色正片",
        desc_en: "Neutral tones · colour slide",
        grain: GrainLevel::Off,
    },
    FilmMeta {
        id: "kodachrome-64",
        brand: "KODAK",
        name: "Kodachrome 64",
        iso: "64",
        desc_zh: "红色较深 · 彩色正片",
        desc_en: "Deep reds · colour slide",
        grain: GrainLevel::Low,
    },
    FilmMeta {
        id: "kodak-2383",
        brand: "KODAK",
        name: "Vision 2383",
        iso: "500",
        desc_zh: "青橙色调 · 电影正片",
        desc_en: "Teal and orange · cinema print",
        grain: GrainLevel::Low,
    },
    FilmMeta {
        id: "cinestill-800t",
        brand: "CINESTILL",
        name: "CineStill 800T",
        iso: "800",
        desc_zh: "冷色调 · 夜景拍摄",
        desc_en: "Cool tones · night scenes",
        grain: GrainLevel::Standard,
    },
    FilmMeta {
        id: "cinestill-50d",
        brand: "CINESTILL",
        name: "CineStill 50D",
        iso: "50",
        desc_zh: "柔和色调 · 日光型电影负片",
        desc_en: "Soft tones · daylight cinema negative",
        grain: GrainLevel::Off,
    },
    FilmMeta {
        id: "vision3-250d",
        brand: "KODAK",
        name: "Vision3 250D",
        iso: "250",
        desc_zh: "高光过渡柔和 · 日光拍摄",
        desc_en: "Soft highlight roll-off · daylight",
        grain: GrainLevel::Low,
    },
    FilmMeta {
        id: "eterna-250d",
        brand: "FUJIFILM",
        name: "Eterna 250D",
        iso: "250",
        desc_zh: "低饱和度 · 暗部过渡柔和",
        desc_en: "Low saturation · soft shadows",
        grain: GrainLevel::Low,
    },
    FilmMeta {
        id: "acros-100",
        brand: "FUJIFILM",
        name: "Acros 100",
        iso: "100",
        desc_zh: "黑白 · 暗部较深",
        desc_en: "Monochrome · deep shadows",
        grain: GrainLevel::Low,
    },
    FilmMeta {
        id: "tri-x-400",
        brand: "KODAK",
        name: "Tri-X 400",
        iso: "400",
        desc_zh: "黑白 · 高反差",
        desc_en: "Monochrome · high contrast",
        grain: GrainLevel::High,
    },
    FilmMeta {
        id: "hp5-plus",
        brand: "ILFORD",
        name: "HP5 Plus 400",
        iso: "400",
        desc_zh: "黑白 · 柔和反差",
        desc_en: "Monochrome · soft contrast",
        grain: GrainLevel::Standard,
    },
    FilmMeta {
        id: "gr-positive",
        brand: "RICOH",
        name: "GR Positive",
        iso: "",
        desc_zh: "GR 正片 · 色彩饱和度较高",
        desc_en: "GR positive film · higher saturation",
        grain: GrainLevel::Off,
    },
    FilmMeta {
        id: "gr-negative",
        brand: "RICOH",
        name: "GR Negative",
        iso: "",
        desc_zh: "GR 负片 · 柔和反差",
        desc_en: "GR negative film · soft contrast",
        grain: GrainLevel::Off,
    },
    FilmMeta {
        id: "gr-hi-contrast-bw",
        brand: "RICOH",
        name: "GR Hi-Contrast B&W",
        iso: "",
        desc_zh: "GR 黑白 · 高反差",
        desc_en: "GR monochrome · high contrast",
        grain: GrainLevel::Off,
    },
];

impl StudioState {
    #[cfg(test)]
    pub fn new() -> Self {
        Self::with_language(UiLang::Zh)
    }

    pub fn with_language(lang: UiLang) -> Self {
        let film_pack = NlutPack::builtin_films();
        let mut film_presets: Vec<FilmPreset> = BUILTIN_FILM_META
            .iter()
            .zip(film_pack.records.into_iter())
            .enumerate()
            .map(|(index, (meta, nlut))| FilmPreset {
                id: meta.id,
                brand: meta.brand,
                name: meta.name,
                iso: meta.iso,
                desc_zh: meta.desc_zh,
                desc_en: meta.desc_en,
                category: FilmCategory::ALL[catalog::film_category(index) as usize],
                canister: Default::default(),
                nlut,
                default_params: FilmTuneParams {
                    strength: 100.0,
                    wb_warm: 0.0,
                    wb_tint: 0.0,
                    contrast: 0.0,
                    grain: meta.grain,
                    ..Default::default()
                },
            })
            .collect();

        let pack = NlutPack::builtin_luts().records;
        for &(i, group, brand, name, iso, _) in catalog::STOCKS {
            let category = FilmCategory::ALL[catalog::film_category(film_presets.len()) as usize];
            film_presets.push(FilmPreset {
                id: name,
                brand,
                name,
                iso,
                category,
                desc_zh: category.label(UiLang::Zh),
                desc_en: category.label(UiLang::En),
                canister: Default::default(),
                nlut: pack[i].clone(),
                default_params: FilmTuneParams {
                    strength: 100.,
                    grain: if matches!(group, 1 | 4) {
                        GrainLevel::Low
                    } else {
                        GrainLevel::Off
                    },
                    ..Default::default()
                },
            });
        }
        for (index, film) in film_presets.iter_mut().enumerate() {
            let (warm, tint) = catalog::film_wb(index);
            film.default_params.wb_warm = warm.into();
            film.default_params.wb_tint = tint.into();
        }
        let slots = library::FILM_ORDER
            .iter()
            .enumerate()
            .map(|(i, &index)| {
                let film = &film_presets[index];
                CameraSlot {
                    number: i + 1,
                    preset_index: index,
                    variant: 0,
                    params: film.default_params,
                    modified: false,
                }
            })
            .collect();

        let mut luts = Vec::new();
        for (position, &idx) in catalog::LUTS.iter().enumerate() {
            let rec = pack[idx].clone();
            let default_enabled = position < catalog::FEATURED_LUTS;
            let group = catalog::lut_category(idx);
            let name = rec.name.clone();
            luts.push(LutEntry {
                id: format!("nlut-{idx}"),
                name,
                group,
                source: LutSource::Nlut(rec),
                input_base: LutInputBase::Standard,
                strength: 100.0,
                grain: GrainLevel::Off,
                photo: Default::default(),
                in_camera: default_enabled,
            });
        }

        let initial_lut_idx = luts
            .iter()
            .position(|l| l.name == "Teal & Orange")
            .unwrap_or(0);

        Self {
            lang,
            screen: StudioScreen::Welcome,
            skip_welcome_next: true,
            target_model: CameraModel::LumixG100D,
            sd_card: None,
            card_layout: Layout {
                active: 1,
                last: 1,
                ..Default::default()
            },
            card_root: None,
            card_version: CardVersion::default(),
            ram_activating: false,
            sync_feedback: None,
            sync_feedback_is_error: false,
            firmware_version: "V1.5",
            boot_mode: BootMode::Ram,
            film_presets,
            install_selection: Default::default(),
            card_luts: None,
            slots,
            removed_slots: Vec::new(),
            selected_slot_idx: 0,
            film_category: FilmCategory::All,
            slot_tweak_open: false,
            lut_tweak_open: false,
            slots_dirty: false,
            trigger_dirty: false,
            language_dirty: false,
            update_mode_dirty: false,
            luts,
            selected_lut_idx: initial_lut_idx,
            lut_group_filter: LutGroupFilter::All,
            lut_search_query: String::new(),
            lut_import_error: None,
            luts_dirty: false,
            active_photo_idx: 0,
            split_compare: true,
            preview_zoom: false,
            split_ratio: 0.5,
            prefs: CameraPrefs {
                osd_language: lang.into(),
                update_mode: Default::default(),
                fn_shortcut: FnShortcut::default(),
                auto_apply_last: true,
                half_shutter_exit: true,
                backup_before_sync: true,
            },
        }
    }

    pub fn set_ui_language(&mut self, lang: UiLang) {
        self.lang = lang;
        if self.card_version.layout.is_none() && !self.language_dirty {
            self.prefs.osd_language = lang.into();
        }
    }

    pub(crate) fn set_camera_language(&mut self, language: OsdLanguage) {
        self.prefs.osd_language = language;
        self.language_dirty = self
            .card_version
            .layout
            .as_ref()
            .is_none_or(|layout| layout.language != language as u8);
    }

    pub(crate) fn first_install_language(&self) -> OsdLanguage {
        if self.language_dirty {
            self.prefs.osd_language
        } else {
            self.lang.into()
        }
    }

    pub fn synced_lut_count(&self) -> usize {
        self.luts.iter().filter(|l| l.in_camera).count()
    }

    pub fn selected_slot(&self) -> &CameraSlot {
        &self.slots[self
            .selected_slot_idx
            .min(self.slots.len().saturating_sub(1))]
    }

    pub fn selected_slot_mut(&mut self) -> &mut CameraSlot {
        let idx = self
            .selected_slot_idx
            .min(self.slots.len().saturating_sub(1));
        &mut self.slots[idx]
    }

    pub fn reset_selected_slot_params(&mut self) {
        let defaults = self.film_presets[self.selected_slot().preset_index].default_params;
        let slot = self.selected_slot_mut();
        slot.params = defaults;
        slot.variant = 0;
        slot.modified = false;
        self.slots_dirty = true;
    }

    pub fn remove_film(&mut self, idx: usize) -> bool {
        if self.slots.len() <= 1 || idx >= self.slots.len() {
            return false;
        }
        self.removed_slots.push(self.slots.remove(idx));
        for (i, slot) in self.slots.iter_mut().enumerate().skip(idx) {
            slot.number = i + 1;
        }
        self.selected_slot_idx = if self.selected_slot_idx > idx {
            self.selected_slot_idx - 1
        } else {
            self.selected_slot_idx.min(self.slots.len() - 1)
        };
        for cursor in [&mut self.card_layout.active, &mut self.card_layout.last] {
            if *cursor as usize == idx + 1 {
                *cursor = 0;
            } else if *cursor as usize > idx + 1 {
                *cursor -= 1;
            }
        }
        self.slots_dirty = true;
        true
    }

    pub fn add_film(&mut self, preset: usize) -> Option<usize> {
        let index = self
            .removed_slots
            .iter()
            .position(|s| s.preset_index == preset)?;
        let mut slot = self.removed_slots.remove(index);
        let pos = self.slots.len();
        slot.number = pos + 1;
        self.slots.push(slot);
        for cursor in [&mut self.card_layout.active, &mut self.card_layout.last] {
            if *cursor as usize > pos {
                *cursor += 1;
            }
        }
        self.slots_dirty = true;
        Some(pos)
    }

    pub fn add_films(&mut self, category: FilmCategory) {
        for preset in library::FILM_ORDER {
            if category == FilmCategory::All || self.film_presets[preset].category == category {
                self.add_film(preset);
            }
        }
    }

    pub fn move_slot(&mut self, from: usize, to: usize) -> bool {
        if from == to || from >= self.slots.len() || to >= self.slots.len() {
            return false;
        }
        let mut preview = (self.selected_slot_idx + 1) as u16;
        for cursor in [
            &mut self.card_layout.active,
            &mut self.card_layout.last,
            &mut preview,
        ] {
            let index = *cursor as usize;
            if index == from + 1 {
                *cursor = (to + 1) as u16;
            } else if from < to && index > from + 1 && index <= to + 1 {
                *cursor -= 1;
            } else if to < from && index > to && index <= from {
                *cursor += 1;
            }
        }
        if from < to {
            self.slots[from..=to].rotate_left(1);
        } else {
            self.slots[to..=from].rotate_right(1);
        }
        for (i, slot) in self.slots.iter_mut().enumerate() {
            slot.number = i + 1;
        }
        self.selected_slot_idx = preview as usize - 1;
        self.slots_dirty = true;
        true
    }

    pub fn move_quick_lut(&mut self, from: usize, to: usize) -> bool {
        if from == to
            || ![from, to].iter().all(|i| {
                self.luts
                    .get(*i)
                    .is_some_and(|l| l.in_camera && l.visible())
            })
        {
            return false;
        }
        // Rotate only the entries in Quick. Unpinned LUTs keep their library
        // positions, and the preview follows its LUT even when another row moves.
        let mut current = from;
        for step in 1..=from.abs_diff(to) {
            let next = if from < to { from + step } else { from - step };
            if !self.luts[next].in_camera || !self.luts[next].visible() {
                continue;
            }
            self.luts.swap(current, next);
            if self.selected_lut_idx == current {
                self.selected_lut_idx = next;
            } else if self.selected_lut_idx == next {
                self.selected_lut_idx = current;
            }
            current = next;
        }
        self.luts_dirty = true;
        true
    }

    pub fn selected_lut(&self) -> Option<&LutEntry> {
        self.luts.get(self.selected_lut_idx)
    }

    pub fn selected_lut_mut(&mut self) -> Option<&mut LutEntry> {
        self.luts.get_mut(self.selected_lut_idx)
    }

    pub(crate) fn reset_selected_lut_params(&mut self) {
        let Some(entry) = self.selected_lut_mut() else {
            return;
        };
        if matches!(entry.source, LutSource::Cube(_)) {
            entry.input_base = LutInputBase::Standard;
        }
        entry.strength = 100.;
        entry.grain = GrainLevel::Off;
        entry.photo = Default::default();
        // The camera also stores adjustments that the Studio sliders don't expose.
        let resource = Self::resource(entry);
        if let Some(saved) = self
            .card_layout
            .quick
            .iter_mut()
            .find(|s| s.id == resource.id)
        {
            saved.params = resource.slot().params;
            saved.modified = false;
        }
        self.luts_dirty = true;
    }

    pub fn remove_selected_custom_lut(&mut self) -> bool {
        let idx = self.selected_lut_idx;
        let Some(entry) = self.luts.get(idx) else {
            return false;
        };
        if entry.group != catalog::CUSTOM {
            return false;
        }
        self.luts.remove(idx);
        if self.luts.is_empty() {
            self.selected_lut_idx = 0;
        } else if idx >= self.luts.len() {
            self.selected_lut_idx = self.luts.len() - 1;
        }
        self.luts_dirty = true;
        true
    }

    pub fn saved_slots(&self) -> Vec<SavedSlot> {
        self.slots
            .iter()
            .chain(&self.removed_slots)
            .enumerate()
            .map(|(i, s)| SavedSlot {
                film_id: self.film_presets[s.preset_index].id.to_string(),
                variant: s.variant,
                strength: s.params.strength,
                wb_warm: s.params.wb_warm,
                wb_tint: s.params.wb_tint,
                contrast: s.params.contrast,
                grain: s.params.grain.index() as u8,
                photo: s.params.photo.pack(),
                modified: s.modified,
                hidden: i >= self.slots.len(),
            })
            .collect()
    }

    pub fn restore_slots(&mut self, saved: &[SavedSlot]) {
        if saved.is_empty() || saved.len() > self.film_presets.len() {
            return;
        }
        // Apply the order atomically. Every film must appear exactly once.
        let mut seen = HashSet::new();
        let mut slots = Vec::with_capacity(saved.len());
        let mut removed = Vec::new();
        for entry in saved {
            let Some(index) = self.film_presets.iter().position(|p| p.id == entry.film_id) else {
                return;
            };
            if !seen.insert(index) {
                return;
            }
            let slot = CameraSlot {
                number: slots.len() + 1,
                preset_index: index,
                variant: entry.variant.min(catalog::scans(index).len() as u8),
                params: FilmTuneParams {
                    strength: entry.strength.clamp(0.0, 100.0),
                    wb_warm: entry.wb_warm.clamp(-12.0, 12.0),
                    wb_tint: entry.wb_tint.clamp(-12.0, 12.0),
                    contrast: entry.contrast.clamp(-20.0, 20.0),
                    grain: GrainLevel::from_index(entry.grain as usize),
                    photo: prismanta_lut::PhotoTune::unpack(entry.photo).unwrap_or_default(),
                },
                modified: entry.modified,
            };
            if entry.hidden {
                removed.push(slot);
            } else {
                slots.push(slot);
            }
        }
        // New catalog entries are available to add, never silently installed.
        for slot in self.slots.iter().chain(&self.removed_slots) {
            if !seen.contains(&slot.preset_index) {
                removed.push(CameraSlot {
                    number: 0,
                    ..slot.clone()
                });
            }
        }
        if !slots.is_empty() {
            self.selected_slot_idx = self.selected_slot_idx.min(slots.len() - 1);
            self.slots = slots;
            self.removed_slots = removed;
        }
    }

    pub fn camera_display_name(&self) -> &'static str {
        match self.target_model {
            CameraModel::LumixG100D => "LUMIX DC-G100D",
            CameraModel::LumixGx85 => "LUMIX GX85",
        }
    }

    pub fn set_sync_feedback(&mut self, msg: String, is_error: bool) {
        self.sync_feedback = Some(msg);
        self.sync_feedback_is_error = is_error;
    }

    pub fn clear_sync_feedback(&mut self) {
        self.sync_feedback = None;
        self.sync_feedback_is_error = false;
    }

    pub(crate) fn installed_shortcut(&self) -> FnShortcut {
        FnShortcut::from_wire(self.card_layout.trigger).unwrap_or_default()
    }

    pub(crate) fn installed_language(&self) -> UiLang {
        OsdLanguage::from_wire(self.card_layout.language).into()
    }

    fn enabled_records(&self) -> impl Iterator<Item = NlutRecord> + '_ {
        self.luts.iter().filter(|l| l.in_camera).map(|entry| {
            let resource = Self::resource(entry);
            let slot = entry.camera_slot(&resource, self.saved_lut_slots());
            // Standalone NLUT exports bake the standard-input rendering.
            // Spatial JPEG effects are not representable in a 3D table.
            NlutRecord {
                name: entry.name.clone(),
                group: if resource.record.group == prismanta_lut::LOG_CUSTOM {
                    catalog::CUSTOM
                } else {
                    resource.record.group
                },
                ..resource.record.with_tuning(slot.params)
            }
        })
    }

    pub fn pack_enabled_luts(&self) -> (usize, Vec<u8>) {
        let records: Vec<_> = self.enabled_records().collect();
        (records.len(), NlutPack::encode(&records))
    }

    pub(crate) fn saved_lut_slots(&self) -> &[Slot] {
        &self.card_layout.quick
    }

    pub(crate) fn resource(entry: &LutEntry) -> Resource {
        let rec = match &entry.source {
            LutSource::Nlut(rec) => rec.clone(),
            LutSource::Cube(lut) => {
                let group = if entry.input_base == LutInputBase::VLogL {
                    prismanta_lut::LOG_CUSTOM
                } else {
                    entry.group
                };
                lut.to_nlut_record(&entry.name, group)
            }
        };
        Resource::lut(rec)
    }

    pub fn card_contents(&self) -> (Vec<Resource>, Layout) {
        let mut items = library::builtin_resources();
        items.retain(|r| r.film);
        let mut ids: HashSet<_> = items.iter().map(|r| r.id).collect();
        let mut layout = self.card_layout.clone();
        layout.films = self
            .slots
            .iter()
            .map(|slot| Slot {
                id: items[slot.preset_index].id,
                variant: slot.variant,
                params: slot.params,
                unlisted: false,
                modified: slot.modified,
            })
            .collect();
        let old = std::mem::take(&mut layout.quick);
        let mut seen = HashSet::new();
        for entry in &self.luts {
            let r = Self::resource(entry);
            // A camera selection need not be pinned to Quick. Keep its row and
            // per-resource tuning, remapping active/last by ID below.
            let tuned = entry.strength != 100.
                || entry.grain != GrainLevel::Off
                || entry.photo != Default::default();
            if (entry.in_camera || old.iter().any(|s| s.id == r.id) || tuned) && seen.insert(r.id) {
                layout.quick.push(entry.camera_slot(&r, &old));
            }
            if (entry.in_camera
                || tuned
                || old.iter().any(|s| s.id == r.id)
                || entry.group == catalog::CUSTOM
                || self
                    .card_luts
                    .as_ref()
                    .is_none_or(|set| set.contains(&r.id)))
                && ids.insert(r.id)
            {
                items.push(r);
            }
        }
        let first_quick = layout.first_quick();
        for cursor in [&mut layout.active, &mut layout.last] {
            let i = *cursor as usize;
            if i >= first_quick as usize {
                *cursor = old
                    .get(i - first_quick as usize)
                    .and_then(|s| layout.quick.iter().position(|q| q.id == s.id))
                    .map_or(0, |j| j as u16 + first_quick);
            }
        }
        layout.update_mode = self.prefs.update_mode;
        layout.language = self.prefs.osd_language as u8;
        layout.trigger = self.prefs.fn_shortcut.wire_id();
        layout.auto_apply = self.prefs.auto_apply_last;
        layout.half_exit = self.prefs.half_shutter_exit;
        library::retain_selected_films(&mut items, &layout);
        (items, layout)
    }

    pub fn card_snapshot(&self, root: &Path) -> (Vec<Resource>, Layout) {
        let (items, mut layout) = self.card_contents();
        if self.card_root.as_deref() != Some(root) {
            layout.revision = 0;
        }
        (items, layout)
    }

    /// Stage the first-install preset as a local edit. Keep the original CardVersion
    /// and revision so a concurrent change on the camera still causes a conflict.
    pub(crate) fn reset_camera(&mut self, options: ResetOptions) {
        let mut layout = self.card_layout.clone();
        let items = options.selection.resources(&mut layout);
        self.apply_install_selection(&layout, &items);
        self.card_layout = layout;
        self.selected_lut_idx = 0;
        self.film_category = FilmCategory::All;
        self.lut_group_filter = LutGroupFilter::All;
        self.lut_search_query.clear();
        self.lut_import_error = None;
        if options.preferences {
            self.set_trigger(FnShortcut::default());
            self.set_camera_language(self.lang.into());
            self.set_update_mode(library::UpdateMode::default());
            self.prefs.auto_apply_last = true;
            self.prefs.half_shutter_exit = true;
            self.card_layout.accent = 0;
        }
        self.slots_dirty = true;
        self.luts_dirty = true;
    }

    pub(crate) fn apply_install_selection(&mut self, layout: &Layout, items: &[Resource]) {
        let ids: HashMap<_, _> = library::builtin_resources()
            .iter()
            .take(library::SLOT_COUNT)
            .enumerate()
            .map(|(i, r)| (r.id, i))
            .collect();
        self.slots = layout
            .films
            .iter()
            .enumerate()
            .map(|(i, s)| CameraSlot {
                number: i + 1,
                preset_index: ids[&s.id],
                variant: s.variant,
                params: s.params,
                modified: s.modified,
            })
            .collect();
        self.removed_slots = self
            .film_presets
            .iter()
            .enumerate()
            .filter(|(i, _)| !self.slots.iter().any(|s| s.preset_index == *i))
            .map(|(i, p)| CameraSlot {
                number: 0,
                preset_index: i,
                variant: 0,
                params: p.default_params,
                modified: false,
            })
            .collect();
        self.selected_slot_idx = 0;
        let mut installed: HashSet<_> = items.iter().filter(|r| !r.film).map(|r| r.id).collect();
        let pack = library::embedded_luts();
        let mut order = HashMap::new();
        for entry in &mut self.luts {
            let id = Self::resource(entry).id;
            if let Some(index) = catalog::LUTS.iter().position(|&i| pack[i].id == id) {
                order.insert(entry.id.clone(), index);
            } else {
                // Imported NLUTs can use a group other than 'Custom'.
                installed.insert(id);
            }
            entry.in_camera = layout.quick.iter().any(|s| s.id == id && !s.unlisted);
            entry.strength = 100.;
            entry.grain = GrainLevel::Off;
            entry.photo = Default::default();
        }
        self.luts
            .sort_by_key(|entry| order.get(&entry.id).copied().unwrap_or(usize::MAX));
        self.card_luts = Some(installed);
    }

    pub fn accept_sync(&mut self, root: &Path, layout: Layout, version: CardVersion) {
        if self.screen == StudioScreen::Install {
            self.prefs.osd_language = OsdLanguage::from_wire(layout.language);
        }
        self.update_mode_dirty = self.prefs.update_mode != layout.update_mode;
        self.language_dirty = self.prefs.osd_language as u8 != layout.language;
        if self.screen == StudioScreen::Install && !self.trigger_dirty {
            self.prefs.fn_shortcut = FnShortcut::from_wire(layout.trigger).unwrap_or_default();
        }
        self.trigger_dirty = self.prefs.fn_shortcut.wire_id() != layout.trigger;
        self.card_version = version;
        self.card_layout = layout;
        self.card_root = Some(root.to_owned());
    }

    #[cfg(test)]
    pub fn save_card(&mut self, root: &Path) -> io::Result<usize> {
        let (items, mut layout) = self.card_snapshot(root);
        layout.revision = library::save(root, &items, &layout)?;
        let version = CardVersion::saved(&items, layout.clone());
        self.accept_sync(root, layout, version);
        self.slots_dirty = false;
        self.luts_dirty = false;
        Ok(items.len())
    }

    pub fn has_edits(&self) -> bool {
        self.slots_dirty
            || self.luts_dirty
            || self.trigger_dirty
            || self.language_dirty
            || self.update_mode_dirty
    }

    pub(crate) fn set_update_mode(&mut self, mode: library::UpdateMode) {
        self.prefs.update_mode = mode;
        self.update_mode_dirty = self
            .card_version
            .layout
            .as_ref()
            .is_none_or(|l| l.update_mode != mode);
    }

    pub(crate) fn set_trigger(&mut self, shortcut: FnShortcut) {
        self.prefs.fn_shortcut = shortcut;
        self.trigger_dirty = self
            .card_version
            .layout
            .as_ref()
            .is_none_or(|layout| layout.trigger != shortcut.wire_id());
    }

    /// Only transfer library fields. Navigation and appearance can change during a read.
    pub fn adopt_card(&mut self, other: Self) {
        self.card_root = other.card_root;
        self.card_version = other.card_version;
        self.card_layout = other.card_layout;
        self.slots = other.slots;
        self.removed_slots = other.removed_slots;
        self.luts = other.luts;
        self.card_luts = other.card_luts;
        self.selected_slot_idx = other.selected_slot_idx;
        self.selected_lut_idx = other.selected_lut_idx;
        self.slots_dirty = other.slots_dirty;
        self.trigger_dirty = other.trigger_dirty;
        self.language_dirty = other.language_dirty;
        self.update_mode_dirty = other.update_mode_dirty;
        self.luts_dirty = other.luts_dirty;
        self.prefs = CameraPrefs {
            backup_before_sync: self.prefs.backup_before_sync,
            ..other.prefs
        };
        if self.card_version.layout.is_none() && !self.language_dirty {
            self.prefs.osd_language = self.lang.into();
        }
    }

    pub fn read_card(&mut self, root: &Path) -> io::Result<bool> {
        let version = CardVersion::read(root)?;
        self.apply_card(root, version)
    }

    fn apply_card(&mut self, root: &Path, version: CardVersion) -> io::Result<bool> {
        let mut builtins = library::builtin_resources();
        let embedded = library::embedded_luts();
        let mut allowed: HashSet<_> = builtins.iter().map(|r| r.id).collect();
        // Preserve every saved shortcut, active LUT and tuning, including former
        // film LUTs. Don't republish the unused duplicate pack on the next sync.
        if let Some(layout) = &version.layout {
            allowed.extend(layout.quick.iter().map(|s| s.id));
        }
        let unused: HashSet<_> = embedded
            .iter()
            .filter(|r| !allowed.contains(&r.id))
            .map(|r| r.id)
            .collect();
        builtins.extend(embedded.iter().filter(|r| unused.contains(&r.id)).cloned());
        let mut items = version.catalog(root, &builtins)?;
        items.retain(|r| !unused.contains(&r.id));
        if version.layout.is_none() {
            // A first sync may have stopped between publishing the index and
            // writing USER1.DAT. Retain any imported LUTs on that card.
            self.import_card_luts(items);
            self.card_layout.revision = 0;
            self.card_root = Some(root.to_owned());
            self.card_version = version;
            return Ok(false);
        }
        let layout = version.layout.as_ref().unwrap();
        let trigger = FnShortcut::from_wire(layout.trigger).ok_or_else(|| {
            io::Error::new(io::ErrorKind::InvalidData, "无法识别机身唤起按键配置")
        })?;
        let films: HashMap<_, _> = builtins
            .iter()
            .take(library::SLOT_COUNT)
            .enumerate()
            .map(|(index, r)| (r.id, index))
            .collect();
        let quick: HashMap<_, _> = layout
            .quick
            .iter()
            .enumerate()
            .map(|(i, s)| (s.id, (i, s)))
            .collect();
        let available: HashSet<_> = items.iter().map(|r| (r.id, r.film)).collect();
        if quick.len() != layout.quick.len()
            || items
                .iter()
                .any(|r| r.film && r.category != 0 && !films.contains_key(&r.id))
            || layout.films.iter().any(|s| {
                !films.contains_key(&s.id)
                    || !available.contains(&(s.id, true))
                    || usize::from(s.variant) > catalog::scans(films[&s.id]).len()
            })
            || quick.keys().any(|id| !available.contains(&(*id, false)))
        {
            return Err(io::Error::new(
                io::ErrorKind::InvalidData,
                "槽位与卡上资源库不匹配",
            ));
        }
        let layout = layout.clone();
        self.removed_slots = self
            .slots
            .drain(..)
            .chain(self.removed_slots.drain(..))
            .filter(|slot| {
                !layout
                    .films
                    .iter()
                    .any(|s| films[&s.id] == slot.preset_index)
            })
            .collect();
        self.slots = layout
            .films
            .iter()
            .enumerate()
            .map(|(i, s)| CameraSlot {
                number: i + 1,
                preset_index: films[&s.id],
                variant: s.variant,
                params: s.params,
                modified: s.modified,
            })
            .collect();
        self.card_luts = Some(items.iter().filter(|r| !r.film).map(|r| r.id).collect());
        self.import_card_luts(items);
        let mut order = HashMap::new();
        for entry in &mut self.luts {
            let id = Self::resource(entry).id;
            entry.in_camera = quick.get(&id).is_some_and(|(_, s)| !s.unlisted);
            entry.photo = quick
                .get(&id)
                .map_or(Default::default(), |(_, s)| s.params.photo);
            entry.grain = quick
                .get(&id)
                .map_or(GrainLevel::Off, |(_, s)| s.params.grain);
            entry.strength = 100.;
            if let Some(&(i, s)) = quick.get(&id) {
                entry.strength = s.params.strength;
                order.insert(entry.id.clone(), i);
            }
        }
        self.luts
            .sort_by_key(|e| order.get(&e.id).copied().unwrap_or(usize::MAX));
        self.selected_slot_idx = if (1..layout.first_quick()).contains(&layout.active) {
            layout.active as usize - 1
        } else {
            0
        };
        self.selected_lut_idx = layout
            .active
            .checked_sub(layout.first_quick())
            .and_then(|i| layout.quick.get(i as usize))
            .and_then(|slot| {
                self.luts
                    .iter()
                    .position(|e| Self::resource(e).id == slot.id)
            })
            .unwrap_or(0);
        self.prefs.osd_language = OsdLanguage::from_wire(layout.language);
        self.prefs.fn_shortcut = trigger;
        self.prefs.update_mode = layout.update_mode;
        self.prefs.auto_apply_last = layout.auto_apply;
        self.prefs.half_shutter_exit = layout.half_exit;
        self.accept_sync(root, layout, version);
        self.slots_dirty = false;
        self.luts_dirty = false;
        Ok(true)
    }

    // All built-in effects are already in the Studio list. Only imports remain.
    fn import_card_luts(&mut self, items: Vec<Resource>) {
        let mut known: HashSet<_> = self.luts.iter().map(|e| Self::resource(e).id).collect();
        for r in items.into_iter().filter(|r| !r.film) {
            if known.insert(r.id) {
                self.luts.push(LutEntry {
                    id: format!("card-{:08x}", r.id),
                    name: r.record.name.clone(),
                    group: catalog::CUSTOM,
                    input_base: if r.record.group == prismanta_lut::LOG_CUSTOM {
                        LutInputBase::VLogL
                    } else {
                        LutInputBase::Standard
                    },
                    source: LutSource::Nlut(r.record),
                    strength: 100.,
                    grain: GrainLevel::Off,
                    photo: Default::default(),
                    in_camera: false,
                });
            }
        }
    }

    /// Run on a worker. A different card with the same revision must not inherit
    /// unsaved edits. Reloading is an explicit action bound to the conflicting version.
    pub(crate) fn prepare_usb(
        &mut self,
        root: &Path,
        reload: Option<&CardVersion>,
    ) -> io::Result<Result<SyncPlan, CardVersion>> {
        let version = CardVersion::read(root)?;
        // Preferences chosen before the first connection can be applied on top
        // of the actual camera slots. Once loaded, retain normal conflict checks.
        if (self.trigger_dirty || self.language_dirty || self.update_mode_dirty)
            && !self.slots_dirty
            && !self.luts_dirty
            && self.card_root.is_none()
            && reload.is_none()
        {
            let shortcut = self.trigger_dirty.then_some(self.prefs.fn_shortcut);
            let language = self.language_dirty.then_some(self.prefs.osd_language);
            let mode = self.update_mode_dirty.then_some(self.prefs.update_mode);
            self.apply_card(root, version.clone())?;
            if let Some(mode) = mode {
                self.set_update_mode(mode);
            }
            if let Some(shortcut) = shortcut {
                self.set_trigger(shortcut);
            }
            if let Some(language) = language {
                self.set_camera_language(language);
            }
        } else if self.has_edits() && version.layout.is_some() && reload != Some(&version) {
            if self.card_version != version {
                return Ok(Err(version));
            }
        } else {
            self.apply_card(root, version.clone())?;
        }
        let (items, mut layout) = self.card_contents();
        layout.revision = version.layout.as_ref().map_or(0, |l| l.revision);
        Ok(Ok(SyncPlan {
            items: std::sync::Arc::new(items),
            layout,
            version,
        }))
    }
}

#[derive(Clone)]
pub(crate) struct SyncPlan {
    pub items: std::sync::Arc<Vec<Resource>>,
    pub layout: Layout,
    pub version: CardVersion,
}

pub(crate) struct FirmwareWrite {
    pub image: std::sync::Arc<prismanta_flash::install::LoaderImage>,
    pub backup: bool,
}

pub(crate) struct UsbCommit {
    pub layout: Layout,
    pub version: CardVersion,
    pub firmware: io::Result<()>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub(crate) enum WriteProgress {
    Library(library::LibraryProgress, usize),
    Firmware,
}

impl SyncPlan {
    pub(crate) fn prepare_update(&mut self, root: &Path, state: &StudioState) -> io::Result<()> {
        if let Some(saved) = &self.version.layout {
            self.layout.trigger = saved.trigger;
        } else {
            let boot = prismanta_flash::BootPreferences::read(root)?;
            self.layout.trigger = boot.trigger.wire_id();
            if !state.language_dirty {
                self.layout.language = boot
                    .osd_english
                    .map(u8::from)
                    .unwrap_or(OsdLanguage::from(state.lang) as u8);
            }
        }
        Ok(())
    }

    pub(crate) fn can_choose_library(&self, state: &StudioState) -> bool {
        self.version == CardVersion::default() && !state.slots_dirty && !state.luts_dirty
    }

    /// The title bar can change languages while the confirmation page is open.
    pub(crate) fn prepare_first_install(&mut self, state: &StudioState) {
        if self.version.layout.is_some() {
            return;
        }
        if self.can_choose_library(state) {
            self.items = std::sync::Arc::new(state.install_selection.resources(&mut self.layout));
        }
        self.layout.trigger = FnShortcut::default().wire_id();
        self.layout.language = state.first_install_language() as u8;
    }

    fn camera_cfg(&self) -> CameraCfg<'static> {
        CameraCfg {
            osd_english: self.layout.language == OsdLanguage::English as u8,
            trigger_key: FnShortcut::from_wire(self.layout.trigger)
                .unwrap_or_default()
                .cfg_key(),
            auto_apply: self.layout.auto_apply,
            half_shutter_exit: self.layout.half_exit,
        }
    }

    /// Invalidate confirmations for the previous choice without copying LUTs.
    pub(crate) fn update_trigger(self: &mut std::sync::Arc<Self>, shortcut: FnShortcut) {
        std::sync::Arc::make_mut(self).layout.trigger = shortcut.wire_id();
    }

    /// Publish the loader only after the exact library preview is committed.
    /// Keep that revision for retries even if the final firmware write fails.
    #[cfg(test)]
    pub(crate) fn commit(
        &self,
        root: &Path,
        firmware: Option<FirmwareWrite>,
        verify: impl Fn() -> io::Result<()>,
    ) -> io::Result<UsbCommit> {
        self.commit_reporting(root, firmware, verify, |_| {})
    }

    pub(crate) fn commit_reporting(
        &self,
        root: &Path,
        firmware: Option<FirmwareWrite>,
        verify: impl Fn() -> io::Result<()>,
        mut report: impl FnMut(WriteProgress),
    ) -> io::Result<UsbCommit> {
        verify()?;
        prismanta_flash::install::LoaderImage::check_library_target(
            root,
            firmware.as_ref().map(|job| job.image.as_ref()),
        )?;
        let mut layout = self.layout.clone();
        let total = self.items.len();
        layout.revision = library::save_verified_with_progress(
            root,
            &self.items,
            &layout,
            &self.version,
            &verify,
            |progress| {
                use library::LibraryProgress::{Verifying, Writing};
                let (Writing(n) | Verifying(n)) = progress;
                if n == total || n % (total / 80).max(1) == 0 {
                    report(WriteProgress::Library(progress, total));
                }
            },
        )?;
        let version = CardVersion::saved(&self.items, layout.clone());
        let firmware = match firmware {
            Some(job) => {
                report(WriteProgress::Firmware);
                job.image.install_verified(
                    root,
                    &self.camera_cfg().to_cfg_text(),
                    job.backup,
                    verify,
                )
            }
            None => Ok(()),
        };
        Ok(UsbCommit {
            layout,
            version,
            firmware,
        })
    }
}

pub fn grain_label(g: GrainLevel, lang: UiLang) -> &'static str {
    match g {
        GrainLevel::Off => t(lang, "关闭", "Off"),
        GrainLevel::Low => t(lang, "低", "Low"),
        GrainLevel::Standard => t(lang, "标准", "Std"),
        GrainLevel::High => t(lang, "强", "High"),
    }
}

pub fn input_base_label(b: LutInputBase, lang: UiLang) -> &'static str {
    match b {
        LutInputBase::Standard => t(lang, "标准", "Standard"),
        LutInputBase::VLogL => "V-Log L",
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn studio_categories_match_the_camera_and_imports_stay_separate() {
        let mut state = StudioState::new();
        let (items, _) = state.card_contents();
        for (i, film) in state.film_presets.iter().enumerate() {
            assert_eq!(film.category as u8, items[i].category, "{}", film.name);
        }
        for lut in &state.luts {
            assert_eq!(
                lut.group,
                StudioState::resource(lut).category,
                "{}",
                lut.name
            );
            assert_eq!(
                LutGroupFilter::ALL[2..]
                    .iter()
                    .filter(|g| g.matches(lut))
                    .count(),
                1
            );
        }
        let file = std::env::current_exe()
            .unwrap()
            .with_file_name(format!("import-{}.nlut", std::process::id()));
        let mut custom = library::embedded_luts()[14].record.clone();
        custom.group = prismanta_lut::LOG_CUSTOM;
        std::fs::write(
            &file,
            NlutPack::encode(&[custom, library::embedded_luts()[25].record.clone()]),
        )
        .unwrap();
        let first = state
            .import_luts(load_luts(vec![file.clone(), file.clone()]))
            .unwrap();
        std::fs::remove_file(file).unwrap();
        assert_eq!(first, catalog::LUTS.len());
        assert_eq!(state.luts.len(), first + 1);
        let lut = &state.luts[first];
        assert_eq!(lut.group, catalog::CUSTOM);
        assert_eq!(lut.input_base, LutInputBase::VLogL);
        assert_eq!(
            StudioState::resource(lut).record.group,
            prismanta_lut::LOG_CUSTOM
        );
    }

    #[test]
    fn existing_card_keeps_favorites_and_imports_without_duplicating_the_pack() -> io::Result<()> {
        let root = std::env::current_exe()?
            .with_file_name(format!("studio-existing-{}", std::process::id()));
        std::fs::create_dir(&root)?;
        let mut items = library::builtin_resources();
        items.truncate(catalog::ORIGINAL);
        items.extend_from_slice(library::embedded_luts());
        let mut import = items[0].record.clone();
        import.group = 11;
        import.name = "My custom LUT".into();
        let custom = Resource::lut(import);
        let mut saved = library::embedded_luts()[313].slot();
        saved.params.strength = 65.;
        saved.modified = true;
        let layout = Layout {
            films: items[..catalog::ORIGINAL]
                .iter()
                .map(Resource::slot)
                .collect(),
            quick: vec![saved, custom.slot()],
            active: catalog::ORIGINAL as u16 + 1,
            ..Default::default()
        };
        items.push(custom);
        library::save(&root, &items, &layout)?;
        let mut state = StudioState::new();
        let plan = state.prepare_usb(&root, None)?.ok().unwrap();
        assert!(!plan.can_choose_library(&state));
        assert_eq!(plan.layout.films, layout.films);
        assert_eq!(plan.layout.quick, layout.quick);
        assert_eq!(plan.layout.active, layout.active);
        assert_eq!(
            plan.items.iter().filter(|r| !r.film).count(),
            catalog::LUTS.len() + 2
        );
        state.add_films(FilmCategory::All);
        assert_eq!(state.slots.len(), library::SLOT_COUNT);
        assert_eq!(
            state.card_contents().1.active,
            library::SLOT_COUNT as u16 + 1
        );
        std::fs::remove_dir_all(root)?;
        Ok(())
    }

    #[test]
    fn reset_stages_install_defaults_and_preserves_card_imports() -> io::Result<()> {
        let root =
            std::env::current_exe()?.with_file_name(format!("studio-reset-{}", std::process::id()));
        std::fs::create_dir(&root)?;
        let mut items = library::builtin_resources();
        let mut layout = Layout::initial(&items);
        for group in [11, 7] {
            let mut record = items[0].record.clone();
            record.group = group;
            record.name = format!("Import {group}");
            let custom = Resource::lut(record);
            layout.quick.push(custom.slot());
            items.push(custom);
        }
        layout.films[1].variant = 2;
        layout.films[1].params.strength = 55.;
        layout.films.reverse();
        layout.quick[0].params.wb_warm = 8.;
        layout.quick[0].params.contrast = 10.;
        layout.quick[0].modified = true;
        layout.quick.reverse();
        layout.active = layout.first_quick();
        layout.last = layout.active;
        layout.trigger = 4;
        layout.language = 1;
        layout.update_mode = library::UpdateMode::Auto;
        layout.half_exit = false;
        layout.auto_apply = false;
        layout.revision = library::save(&root, &items, &layout)?;

        let mut state = StudioState::new();
        assert!(state.read_card(&root)?);
        state.reset_camera(ResetOptions::default());
        assert!(state.has_edits());
        assert_eq!(Layout::read(&root)?, Some(layout.clone()));
        let plan = state.prepare_usb(&root, None)?.ok().unwrap();
        let mut expected = layout.clone();
        let featured = library::InstallSelection::default().resources(&mut expected);
        assert_eq!(plan.layout, expected);
        assert_eq!(plan.items.len(), featured.len() + 2);
        for import in items.iter().rev().take(2) {
            assert!(plan.items.iter().any(|r| r.id == import.id));
            assert!(!plan.layout.quick.iter().any(|s| s.id == import.id));
        }
        state.save_card(&root)?;
        let mut reopened = StudioState::new();
        assert!(reopened.read_card(&root)?);
        assert_eq!(reopened.card_contents().1.quick, expected.quick);
        assert_eq!(reopened.card_contents().0.len(), featured.len() + 2);

        // A camera edit after staging must still block both preview and commit.
        reopened.reset_camera(ResetOptions::default());
        let pending = reopened.prepare_usb(&root, None)?.ok().unwrap();
        let mut changed = pending.layout.clone();
        changed.active = 2;
        library::save(&root, &pending.items, &changed)?;
        assert!(reopened.prepare_usb(&root, None)?.is_err());
        assert!(pending.commit(&root, None, || Ok(())).is_err());
        assert_eq!(Layout::read(&root)?.unwrap().active, 2);
        std::fs::remove_dir_all(root)
    }

    #[test]
    fn reset_can_replace_preferences_and_reuse_any_install_selection() {
        for all_films in [false, true] {
            use library::LutSelection::{All, Featured, None};
            for luts in [Featured, All, None] {
                let mut state = StudioState::with_language(UiLang::En);
                state.set_trigger(FnShortcut {
                    key: TriggerKey::Fn2,
                    hold: true,
                });
                state.set_camera_language(OsdLanguage::Chinese);
                state.set_update_mode(library::UpdateMode::Off);
                state.prefs.half_shutter_exit = false;
                state.prefs.auto_apply_last = false;
                state.prefs.backup_before_sync = false;
                state.move_slot(0, 3);
                state.move_quick_lut(0, 2);
                let selection = library::InstallSelection { all_films, luts };
                state.reset_camera(ResetOptions {
                    selection,
                    preferences: true,
                });
                let (items, layout) = state.card_contents();
                let mut defaults = Layout {
                    language: OsdLanguage::English as u8,
                    ..Default::default()
                };
                let expected = selection.resources(&mut defaults);
                assert_eq!(layout, defaults);
                assert_eq!(
                    items.iter().map(|r| r.id).collect::<HashSet<_>>(),
                    expected.iter().map(|r| r.id).collect::<HashSet<_>>()
                );
                assert!(!state.prefs.backup_before_sync);
                assert_eq!(state.selected_slot_idx, 0);
                assert_eq!(state.selected_lut_idx, 0);
            }
        }
    }

    #[test]
    fn install_choices_survive_camera_read_and_update() -> io::Result<()> {
        use library::LutSelection::{All, Featured};
        for all_films in [false, true] {
            for (luts, count) in [
                (Featured, catalog::FEATURED_LUTS),
                (All, catalog::LUTS.len()),
                (library::LutSelection::None, 0),
            ] {
                let root = std::env::current_exe()?.with_file_name(format!(
                    "studio-selection-{}-{all_films}-{count}",
                    std::process::id()
                ));
                std::fs::create_dir(&root)?;
                let mut state = StudioState::new();
                let mut plan = state.prepare_usb(&root, None)?.ok().unwrap();
                state.install_selection = library::InstallSelection { all_films, luts };
                plan.prepare_first_install(&state);
                let films = if all_films {
                    library::SLOT_COUNT
                } else {
                    catalog::FEATURED.len()
                };
                assert_eq!(plan.layout.films.len(), films);
                assert_eq!(plan.items.iter().filter(|r| !r.film).count(), count);
                assert_eq!(plan.layout.quick.len(), count.min(catalog::FEATURED_LUTS));
                assert_eq!(
                    plan.items
                        .iter()
                        .filter(|r| r.film && r.category != 0)
                        .count(),
                    films
                );
                state.apply_install_selection(&plan.layout, &plan.items);
                assert_eq!(state.slots.len(), films);
                plan.layout.update_mode = library::UpdateMode::Off;
                plan.layout.films[1].variant = 1;
                plan.layout.films.swap(0, 1);
                library::save(&root, &plan.items, &plan.layout)?;
                let mut reopened = StudioState::new();
                let mut update = reopened.prepare_usb(&root, None)?.ok().unwrap();
                update.prepare_update(&root, &reopened)?;
                assert_eq!(update.layout.films, plan.layout.films);
                assert_eq!(update.layout.update_mode, library::UpdateMode::Off);
                assert_eq!(update.items.iter().filter(|r| !r.film).count(), count);
                assert_eq!(update.items.len(), plan.items.len());
                std::fs::remove_dir_all(root)?;
            }
        }
        Ok(())
    }

    #[test]
    fn saved_shelf_preserves_subset_and_ignores_duplicates() {
        let mut state = StudioState::new();
        let (_, layout) = state.card_contents();
        let defaults = Layout::initial(&library::builtin_resources());
        assert_eq!(layout.films, defaults.films);
        let mut order: Vec<_> = state
            .film_presets
            .iter()
            .map(|p| SavedSlot {
                film_id: p.id.to_string(),
                variant: 0,
                strength: 100.,
                wb_warm: 0.,
                wb_tint: 0.,
                contrast: -6.,
                grain: 0,
                photo: 0,
                modified: true,
                hidden: false,
            })
            .collect();
        state.restore_slots(&order[..order.len() - 3]);
        assert_eq!(state.slots.len(), order.len() - 3);
        assert_eq!(state.slots[0].params.contrast, -6.);
        assert_eq!(state.removed_slots.len(), 3);
        let restored = state.card_contents().1.films;
        order[0] = order[1].clone();
        state.restore_slots(&order);
        assert_eq!(state.card_contents().1.films, restored);
        order[0].film_id = state.film_presets[0].id.to_string();
        state.restore_slots(&order);
        assert_eq!(state.slots[0].params.contrast, -6.);
        assert!(state.slots[0].modified);
    }

    #[test]
    fn language_follows_studio_until_the_camera_language_is_chosen() {
        let mut state = StudioState::with_language(UiLang::En);
        assert_eq!(state.prefs.osd_language, OsdLanguage::English);
        state.set_ui_language(UiLang::Zh);
        assert_eq!(state.prefs.osd_language, OsdLanguage::Chinese);
        assert!(!state.has_edits());
        state.set_camera_language(OsdLanguage::Chinese);
        state.set_ui_language(UiLang::En);
        assert_eq!(state.prefs.osd_language, OsdLanguage::Chinese);
        assert!(state.has_edits());
    }

    #[test]
    fn wizard_installs_studio_language_and_fn4_and_preserves_camera_settings_on_update()
    -> io::Result<()> {
        use prismanta_flash::{CFG_FILENAME, install::LoaderImage};
        use std::{fs, sync::Arc};
        let root = std::env::current_exe()?
            .with_file_name(format!("studio-trigger-{}", std::process::id()));
        fs::create_dir(&root)?;
        fs::create_dir(root.join(library::DIRECTORY))?;
        let cfg = root.join(CFG_FILENAME);
        fs::write(
            &cfg,
            "custom=keep\ntrigger=fn2_hold\nlang=EN-US\nlang=invalid\n",
        )?;
        let mut state = StudioState::new();
        state.screen = StudioScreen::Install;
        state.prefs.fn_shortcut = FnShortcut {
            key: TriggerKey::Fn3,
            hold: true,
        };
        state.luts_dirty = true;
        let mut plan = state.prepare_usb(&root, None)?.ok().unwrap();
        plan.prepare_update(&root, &state)?;
        assert_eq!(plan.camera_cfg().trigger_key, "fn2_hold");
        assert!(plan.camera_cfg().osd_english);
        plan.prepare_first_install(&state);
        assert!(!plan.camera_cfg().osd_english);
        state.set_ui_language(UiLang::En);
        plan.prepare_first_install(&state);
        assert!(plan.camera_cfg().osd_english);
        assert_eq!(plan.layout.trigger, FnShortcut::default().wire_id());
        Arc::make_mut(&mut plan.items).truncate(library::SLOT_COUNT);
        plan.layout.quick.clear();
        let src = root.join("source.bin");
        fs::write(&src, b"G100testPrismanta v0.1.8\0PRISM:LIB3\0")?;
        let job = FirmwareWrite {
            image: Arc::new(LoaderImage::read(&src)?),
            backup: false,
        };
        let mut progress = Vec::new();
        let installed = plan.commit_reporting(&root, Some(job), || Ok(()), |p| progress.push(p))?;
        installed.firmware?;
        state.accept_sync(&root, installed.layout, installed.version);
        assert_eq!(state.installed_shortcut(), FnShortcut::default());
        assert_eq!(state.installed_language(), UiLang::En);
        assert_eq!(state.prefs.osd_language, OsdLanguage::English);
        assert_eq!(state.prefs.fn_shortcut, FnShortcut::default());
        use library::LibraryProgress::{Verifying, Writing};
        let expected = (1..=library::SLOT_COUNT)
            .map(Writing)
            .chain((0..=library::SLOT_COUNT).map(Verifying))
            .map(|p| WriteProgress::Library(p, library::SLOT_COUNT))
            .chain([WriteProgress::Firmware]);
        assert_eq!(progress, expected.collect::<Vec<_>>());
        let text = fs::read_to_string(&cfg)?;
        assert!(text.contains("trigger=fn4_click\n") && text.contains("custom=keep"));
        assert_eq!(text.matches("trigger").count(), 1);
        assert!(text.contains("lang=1\n"));
        let saved = Layout::read(&root)?.unwrap();
        assert_eq!(saved.language, 1);
        assert_eq!(saved.trigger, FnShortcut::default().wire_id());
        // An explicit pre-connection choice must leave the camera library intact.
        let mut desktop = StudioState::new();
        desktop.set_trigger(FnShortcut::from_wire(5).unwrap());
        let edit = desktop.prepare_usb(&root, None)?.ok().unwrap();
        assert_eq!(edit.layout.trigger, 5);
        assert_eq!(edit.layout.language, 1);
        assert_eq!(edit.layout.films, saved.films);
        let mut edit = Arc::new(edit);
        let old_confirmation = edit.clone();
        edit.update_trigger(FnShortcut::from_wire(10).unwrap());
        assert_eq!(edit.layout.trigger, 10);
        assert_eq!(old_confirmation.layout.trigger, 5);
        assert!(Arc::ptr_eq(&edit.items, &old_confirmation.items));
        // A camera-side edit wins over the older boot file and invalidates our plan.
        let mut camera = saved;
        camera.trigger = 11;
        camera.language = 0;
        library::save(&root, &plan.items, &camera)?;
        assert!(desktop.prepare_usb(&root, None)?.is_err());
        let mut reopened = StudioState::new();
        reopened.read_card(&root)?;
        assert_eq!(reopened.prefs.fn_shortcut.wire_id(), 11);
        reopened.screen = StudioScreen::Install;
        reopened.set_trigger(FnShortcut::from_wire(5).unwrap());
        let mut update = reopened.prepare_usb(&root, None)?.ok().unwrap();
        reopened.set_ui_language(UiLang::En);
        update.prepare_update(&root, &reopened)?;
        assert!(!update.camera_cfg().osd_english);
        assert_eq!(update.camera_cfg().trigger_key, "fn4_hold");
        reopened.accept_sync(&root, update.layout, update.version);
        assert_eq!(reopened.installed_shortcut().wire_id(), 11);
        assert_eq!(reopened.installed_language(), UiLang::Zh);
        assert_eq!(reopened.prefs.osd_language, OsdLanguage::Chinese);
        assert_eq!(reopened.prefs.fn_shortcut.wire_id(), 5);
        assert!(reopened.has_edits());
        let mut manual = StudioState::with_language(UiLang::Zh);
        manual.set_camera_language(OsdLanguage::English);
        let mut plan = manual.prepare_usb(&root, None)?.ok().unwrap();
        plan.prepare_update(&root, &manual)?;
        assert!(plan.camera_cfg().osd_english);
        assert_eq!(plan.layout.trigger, 11);
        assert_eq!(plan.layout.films, camera.films);
        fs::remove_dir_all(root)
    }

    #[test]
    fn resource_sync_and_conflicts_do_not_publish_firmware() -> io::Result<()> {
        use prismanta_flash::{CARD_LOADER_PATH, CFG_FILENAME, install::LoaderImage};
        use std::{fs, sync::Arc};
        let root = std::env::current_exe()?
            .with_file_name(format!("studio-install-{}", std::process::id()));
        fs::create_dir(&root)?;
        let src = root.join("source.bin");
        fs::write(&src, b"G100testPrismanta v0.1.8\0PRISM:LIB3\0")?;
        let image = Arc::new(LoaderImage::read(&src)?);
        let mut state = StudioState::new();
        let mut plan = state.prepare_usb(&root, None)?.ok().unwrap();
        Arc::make_mut(&mut plan.items).truncate(library::SLOT_COUNT);
        plan.layout.quick.clear();
        let loader = root.join(CARD_LOADER_PATH);
        let cfg = root.join(CFG_FILENAME);
        let install = || {
            Some(FirmwareWrite {
                image: image.clone(),
                backup: true,
            })
        };
        fs::create_dir(root.join(library::DIRECTORY))?;
        fs::write(&loader, b"G100test")?;
        assert!(plan.commit(&root, None, || Ok(())).is_err());
        assert!(!root.join("PRISM/INDEX.PMI").exists());
        fs::remove_file(&loader)?;
        let saved = plan.commit(&root, None, || Ok(()))?;
        saved.firmware?;
        assert!(!loader.exists() && !cfg.exists());
        assert!(plan.commit(&root, install(), || Ok(())).is_err());
        assert!(!loader.exists() && !cfg.exists());
        plan.version = saved.version;
        plan.layout = saved.layout;
        let saved = plan.commit(&root, install(), || Ok(()))?;
        saved.firmware?;
        assert_eq!(fs::read(loader)?, b"G100testPrismanta v0.1.8\0PRISM:LIB3\0");
        assert!(fs::read_to_string(cfg)?.contains("trigger=fn4_click\n"));
        assert_eq!(CardVersion::read(&root)?, saved.version);
        fs::remove_dir_all(root)
    }

    #[test]
    fn usb_conflict_never_discards_edits_or_reloads_a_different_version() {
        let root = std::env::current_exe()
            .unwrap()
            .with_file_name(format!("usb-conflict-{}", std::process::id()));
        std::fs::create_dir(&root).unwrap();
        let mut desktop = StudioState::new();
        let fresh = desktop.prepare_usb(&root, None).unwrap().ok().unwrap();
        assert!(!root.join("PRISM").exists());
        assert_eq!(fresh.layout.revision, 0);
        let items = &fresh.items[..library::SLOT_COUNT];
        let mut camera = fresh.layout;
        camera.quick.clear();
        camera.revision = library::save(&root, items, &camera).unwrap();
        desktop.read_card(&root).unwrap();
        desktop.move_slot(0, 9);
        let local = desktop.prepare_usb(&root, None).unwrap().ok().unwrap();
        assert_eq!(local.layout.active, 10);
        camera.films[0].params.strength = 32.;
        camera.revision = library::save(&root, items, &camera).unwrap();
        let conflict = desktop.prepare_usb(&root, None).unwrap().err().unwrap();
        assert!(desktop.has_edits());
        assert_eq!(desktop.slots[9].preset_index, library::FILM_ORDER[0]);
        camera.films[0].params.strength = 42.;
        camera.revision = library::save(&root, items, &camera).unwrap();
        let newer = desktop
            .prepare_usb(&root, Some(&conflict))
            .unwrap()
            .err()
            .unwrap();
        assert!(desktop.has_edits());
        let plan = desktop
            .prepare_usb(&root, Some(&newer))
            .unwrap()
            .ok()
            .unwrap();
        assert!(!desktop.has_edits());
        assert_eq!(plan.layout, camera);
        assert_eq!(CardVersion::read(&root).unwrap(), newer);
        std::fs::remove_dir_all(root).unwrap();
    }

    #[test]
    fn update_preference_merges_before_first_connection_and_detects_conflicts() -> io::Result<()> {
        use library::UpdateMode;
        let root =
            std::env::current_exe()?.with_file_name(format!("update-pref-{}", std::process::id()));
        std::fs::create_dir(&root)?;
        let mut camera = StudioState::new();
        camera.remove_film(2);
        camera.save_card(&root)?;
        let mut studio = StudioState::new();
        studio.set_update_mode(UpdateMode::Auto);
        assert!(studio.has_edits());
        let plan = studio.prepare_usb(&root, None)?.ok().unwrap();
        assert_eq!(plan.layout.films.len(), camera.slots.len());
        assert_eq!(plan.layout.update_mode, UpdateMode::Auto);
        let commit = plan.commit(&root, None, || Ok(()))?;
        studio.accept_sync(&root, commit.layout, commit.version);
        assert!(!studio.has_edits());
        assert_eq!(Layout::read(&root)?.unwrap().update_mode, UpdateMode::Auto);
        studio.set_update_mode(UpdateMode::Off);
        camera.read_card(&root)?;
        camera.set_update_mode(UpdateMode::Prompt);
        camera.save_card(&root)?;
        assert!(studio.prepare_usb(&root, None)?.is_err());
        assert!(studio.has_edits());
        assert_eq!(
            Layout::read(&root)?.unwrap().update_mode,
            UpdateMode::Prompt
        );
        assert!(!root.join(prismanta_flash::install::UPDATE_REQUEST).exists());
        std::fs::remove_dir_all(root)
    }

    #[test]
    fn camera_edits_survive_desktop_sync() {
        let root = std::env::current_exe()
            .unwrap()
            .with_file_name(format!("card-roundtrip-{}", std::process::id()));
        std::fs::create_dir(&root).unwrap();
        let mut state = StudioState::new();
        assert_eq!(
            state.save_card(&root).unwrap(),
            library::builtin_resources().len()
        );
        let mut l = Layout::read(&root).unwrap().unwrap();
        let items = library::load_resources(&root).unwrap();
        l.update_mode = library::UpdateMode::Auto;
        l.films.swap(11, 0);
        l.films[11].params.wb_warm = 9.;
        l.films[11].modified = true;
        l.quick.reverse();
        l.quick[0].params.strength = 43.;
        l.active = 12;
        l.revision = library::save(&root, &items, &l).unwrap();
        assert!(state.save_card(&root).is_err());
        assert!(state.read_card(&root).unwrap());
        assert_eq!(state.prefs.update_mode, library::UpdateMode::Auto);
        assert_eq!(state.luts[0].strength, 43.);
        assert!(state.move_slot(11, 1));
        assert!(state.move_quick_lut(0, 2));
        state.save_card(&root).unwrap();
        let updated = Layout::read(&root).unwrap().unwrap();
        assert_eq!(updated.update_mode, library::UpdateMode::Auto);
        assert_eq!(updated.active, 2);
        assert!(updated.films[1].modified);
        assert_eq!(updated.films[1].params.wb_warm, 9.);
        assert_eq!(updated.films[11], l.films[10]);
        assert_eq!(updated.quick[2].id, l.quick[0].id);
        let (saved, layout) = state.card_snapshot(&root);
        library::verify_saved(&root, &saved, &layout, updated.revision).unwrap();
        std::fs::write(root.join("PRISM/USER1.DAT"), b"short").unwrap();
        assert!(library::verify_saved(&root, &saved, &layout, updated.revision).is_err());
        assert_eq!(Layout::read(&root).unwrap().unwrap().revision, l.revision);
        std::fs::remove_dir_all(root).unwrap();
    }

    #[test]
    fn dragging_slots_keeps_camera_numbers_and_moves_tuning_with_the_film() {
        let mut state = StudioState::new();
        state.selected_slot_idx = 2;
        state.slots[2].params.contrast = -8.;
        state.slots[2].modified = true;
        let films = |state: &StudioState| {
            state
                .slots
                .iter()
                .map(|s| s.preset_index)
                .collect::<Vec<_>>()
        };
        let before = films(&state);
        assert!(state.move_slot(2, 0));
        assert_eq!(&films(&state)[..3], &[before[2], before[0], before[1]]);
        assert_eq!(state.selected_slot_idx, 0);
        assert_eq!(state.selected_slot().params.contrast, -8.);
        assert!(state.selected_slot().modified && state.slots_dirty);
        assert!(state.move_slot(0, 2));
        assert_eq!(films(&state), before);
        assert!(state.move_slot(2, 11));
        let mut expected = before;
        expected[2..=11].rotate_left(1);
        assert_eq!(films(&state), expected);
        assert_eq!(state.selected_slot().number, 12);
        assert_eq!(state.selected_slot().params.contrast, -8.);
        assert!(
            state
                .slots
                .iter()
                .enumerate()
                .all(|(i, s)| s.number == i + 1)
        );
        state.slots_dirty = false;
        for (from, to) in [(11, 11), (library::SLOT_COUNT, 1), (0, library::SLOT_COUNT)] {
            assert!(!state.move_slot(from, to));
        }
        assert!(!state.slots_dirty);
        assert_eq!(state.selected_slot_idx, 11);
        assert_eq!(films(&state), expected);
        assert!(state.move_slot(0, 12));
        assert_eq!(state.selected_slot_idx, 10);
        assert_eq!(state.selected_slot().params.contrast, -8.);
    }

    #[test]
    fn removing_films_keeps_lut_positions_and_at_least_one_stock() -> io::Result<()> {
        let mut state = StudioState::new();
        let root =
            std::env::current_exe()?.with_file_name(format!("film-menu-{}", std::process::id()));
        std::fs::create_dir(&root)?;
        let (items, mut layout) = state.card_contents();
        layout.active = layout.first_quick() + 1;
        layout.last = 2;
        let lut = layout.quick[1].id;
        state.accept_sync(&root, layout.clone(), CardVersion::saved(&items, layout));
        assert!(state.remove_film(1));
        let (_, shorter) = state.card_contents();
        assert_eq!(shorter.active, shorter.first_quick() + 1);
        assert_eq!(shorter.last, 0);
        state.save_card(&root)?;
        let mut loaded = StudioState::new();
        assert!(loaded.read_card(&root)?);
        assert_eq!(loaded.slots.len(), library::SLOT_COUNT - 1);
        assert_eq!(
            StudioState::resource(loaded.selected_lut().unwrap()).id,
            lut
        );
        while loaded.slots.len() > 1 {
            assert!(loaded.remove_film(0));
        }
        assert!(!loaded.remove_film(0));
        assert_eq!(loaded.selected_slot().number, 1);
        let (_, last) = loaded.card_contents();
        assert_eq!(last.active, 3);
        assert_eq!(last.quick[1].id, lut);
        assert_eq!(loaded.add_film(library::FILM_ORDER[1]), Some(1));
        assert_eq!(loaded.card_contents().1.active, 4);
        std::fs::remove_dir_all(root)
    }

    #[test]
    fn quick_lut_drag_preserves_preview_tuning_and_unpinned_positions() {
        let mut state = StudioState::new();
        let indices: Vec<_> = state
            .luts
            .iter()
            .enumerate()
            .filter(|(_, entry)| entry.visible())
            .take(5)
            .map(|(idx, _)| idx)
            .collect();
        let [a, b, c, d, e] = indices[..] else {
            panic!("Missing LUT fixtures")
        };
        for (idx, entry) in state.luts.iter_mut().enumerate() {
            entry.in_camera = [a, c, e].contains(&idx);
        }
        state.selected_lut_idx = c;
        state.luts[c].strength = 37.;
        let ids = [a, b, c, d, e].map(|i| state.luts[i].id.clone());
        let wire = [a, c, e].map(|i| StudioState::resource(&state.luts[i]).id);
        assert!(!state.move_quick_lut(b, e));
        assert!(!state.move_quick_lut(a, a));
        assert!(!state.move_quick_lut(a, state.luts.len()));
        assert!(!state.luts_dirty);
        assert!(state.move_quick_lut(a, e));
        assert_eq!(state.selected_lut_idx, a);
        assert_eq!(state.selected_lut().unwrap().strength, 37.);
        assert_eq!(state.luts[b].id, ids[1]);
        assert_eq!(state.luts[d].id, ids[3]);
        let (_, layout) = state.card_contents();
        let order: Vec<_> = layout
            .quick
            .iter()
            .filter(|s| !s.unlisted)
            .map(|s| s.id)
            .collect();
        assert_eq!(order, [wire[1], wire[2], wire[0]]);
        assert!(state.move_quick_lut(e, a));
        assert_eq!(state.selected_lut_idx, c);
        assert_eq!([a, b, c, d, e].map(|i| state.luts[i].id.clone()), ids);
        assert!(state.move_quick_lut(c, a));
        assert_eq!(state.selected_lut().unwrap().id, ids[2]);
        assert!(state.luts_dirty);
    }

    #[test]
    fn single_lut_reset_clears_camera_tuning_without_changing_quick_slots() {
        let mut state = StudioState::new();
        state.card_layout = state.card_contents().1;
        let defaults = state.card_layout.quick.clone();
        let index = state.selected_lut_idx;
        let slot = &mut state.card_layout.quick[index];
        slot.params.wb_tint = 7.;
        slot.params.contrast = 8.;
        slot.modified = true;
        state.luts[index].strength = 65.;
        state.luts[index].grain = GrainLevel::High;
        state.reset_selected_lut_params();
        assert_eq!(state.card_contents().1.quick, defaults);
        assert!(state.luts_dirty);
    }

    #[test]
    fn grain_only_lut_edits_preserve_quick_status() {
        let mut state = StudioState::new();
        for pinned in [false, true] {
            let entry = state
                .luts
                .iter_mut()
                .find(|l| l.visible() && l.in_camera == pinned)
                .unwrap();
            entry.grain = GrainLevel::High;
            let id = StudioState::resource(entry).id;
            let (_, layout) = state.card_contents();
            let slot = layout.quick.iter().find(|slot| slot.id == id).unwrap();
            assert_eq!(slot.params.grain, GrainLevel::High);
            assert_eq!(slot.unlisted, !pinned);
        }
    }
}
