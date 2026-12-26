mod i18n;
mod motion;
mod palette;
mod prefs_store;
mod preview;
mod simulator;
#[cfg(feature = "snapshots")]
pub mod snapshots;
mod state;
mod titlebar;
mod updates;
mod views;

use std::borrow::Cow;
use std::cell::Cell;
use std::rc::Rc;
use std::sync::Arc;

use gpui_kit::component::{
    ActiveTheme, Theme, ThemeMode, TitleBar,
    input::{InputEvent, InputState},
    slider::{SliderEvent, SliderState},
    v_flex,
};
use gpui_kit::*;
use prismanta_flash::{
    LUTS_FILENAME, SdCardInfo, inspect_sd_dir,
    install::LoaderImage,
    usb_service::RamStepResult,
    usb_watch::{Observation, Progress, ProgressState, UsbLog, UsbWatch},
    write_nlut_pack,
};
use prismanta_lut::{FilmTuneParams, GrainLevel, Lut3D, LutInputBase, NlutPack};

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
enum AfterSdPick {
    None,
    SyncLuts,
}

use palette::StudioPalette;
use prefs_store::{StudioPrefs, load_prefs, save_prefs};
use preview::{ReferencePhoto, builtin_reference_photos, load_g100d_hero_image};
use state::{LutEntry, LutSource, StudioScreen, StudioState};
use views::firmware::StoragePhase;

const STUDIO_ICON: &[u8] = include_bytes!(concat!(env!("OUT_DIR"), "/app.png"));
#[cfg(usb_helper)]
const USB_HELPER: &[u8] = include_bytes!(env!("PRISMANTA_USB_HELPER"));
#[cfg(not(usb_helper))]
const USB_HELPER: &[u8] = &[];

fn activation_phase(
    result: Option<&Result<RamStepResult, prismanta_flash::FlashError>>,
) -> StoragePhase {
    match result {
        // Require a fresh, user-initiated service check before another session.
        None
        | Some(Ok(RamStepResult::NeedReboot { .. }) | Err(prismanta_flash::FlashError::Usb(_))) => {
            StoragePhase::Connection
        }
        // Show the final result or a safety stop on the installation page.
        Some(Ok(RamStepResult::Installed { .. }) | Err(_)) => StoragePhase::Progress,
    }
}

fn activation_error(lang: i18n::UiLang, error: &prismanta_flash::FlashError) -> &'static str {
    use prismanta_flash::{FlashError, usb_watch::is_usb_timeout};
    match error {
        FlashError::Usb(reason) if is_usb_timeout(reason) => i18n::t(
            lang,
            "相机未能及时响应",
            "The camera did not respond in time",
        ),
        FlashError::Usb(_) => i18n::t(
            lang,
            "Studio 暂时无法与相机通信",
            "Studio could not reach the camera over USB",
        ),
        _ => i18n::t(
            lang,
            "相机未通过安全检查，安装已停止",
            "Installation stopped because the camera failed a safety check",
        ),
    }
}

#[cfg(test)]
mod tests {
    use super::STUDIO_ICON;

    #[cfg(usb_helper)]
    #[test]
    fn bundled_winusb_helper() {
        let helper = super::USB_HELPER;
        assert!(helper.starts_with(b"MZ"));
        let inf = include_bytes!("../../prismanta-flash/driver/prismanta.inf");
        assert!(helper.windows(inf.len()).any(|b| b == inf));
    }

    #[test]
    fn interrupted_installation_returns_to_service_instructions() {
        use super::{RamStepResult, StoragePhase, activation_phase};
        use prismanta_flash::FlashError;
        for interrupted in [None, Some("connection lost".into())] {
            let paused = Ok(RamStepResult::NeedReboot {
                done: 20,
                total: 44,
                remaining: 24,
                written_this_session: 20,
                interrupted,
            });
            assert!(matches!(
                activation_phase(Some(&paused)),
                StoragePhase::Connection
            ));
        }
        let timeout = Err(FlashError::Usb("USB timeout".into()));
        assert!(matches!(
            activation_phase(Some(&timeout)),
            StoragePhase::Connection
        ));
        assert!(matches!(activation_phase(None), StoragePhase::Connection));
        let stopped = Err(FlashError::SafetyAbort("stop".into()));
        let installed = Ok(RamStepResult::Installed { total: 44 });
        for result in [stopped, installed] {
            assert!(matches!(
                activation_phase(Some(&result)),
                StoragePhase::Progress
            ));
        }
    }

    #[test]
    fn activation_errors_keep_transport_details_in_the_log() {
        use super::{activation_error, i18n::UiLang};
        use prismanta_flash::FlashError;
        assert_eq!(
            activation_error(UiLang::Zh, &FlashError::Usb("USB timeout (3000 ms)".into())),
            "相机未能及时响应"
        );
        assert_eq!(
            activation_error(UiLang::En, &FlashError::Usb("04DA:2370".into())),
            "Studio could not reach the camera over USB"
        );
        assert!(
            activation_error(UiLang::Zh, &FlashError::SafetyAbort("stop".into()))
                .contains("已停止")
        );
    }

    #[test]
    fn every_preset_renders_a_distinct_canister() {
        use super::StudioState;
        let state = StudioState::new();
        for (small, dimensions) in [(false, (86, 98)), (true, (43, 49))] {
            let mut images = std::collections::HashSet::new();
            for film in &state.film_presets {
                let icon = prismanta_sim::render_canister_icon(&film.nlut.name, small).unwrap();
                assert_eq!(icon.dimensions(), dimensions);
                assert_eq!(icon.get_pixel(0, 0)[3], 0);
                assert!(icon.pixels().any(|px| (1..255).contains(&px[3])));
                assert!(
                    images.insert(icon.into_raw()),
                    "duplicate canister for {}",
                    film.id
                );
            }
            assert_eq!(images.len(), prismanta_lut::library::SLOT_COUNT);
        }
    }

    #[test]
    fn title_bar_icon_keeps_transparency_and_brand_colours() {
        let icon = image::load_from_memory(STUDIO_ICON).unwrap().into_rgba8();
        assert_eq!(icon.dimensions(), (96, 96));
        assert_eq!(icon.get_pixel(0, 0)[3], 0);
        assert!(icon.pixels().any(|p| p[2] > 30 && p[0] < 20 && p[3] == 255));
        assert!(
            icon.pixels()
                .any(|p| p[0] > 200 && p[1] < 120 && p[3] == 255)
        );
    }
}

/// The title bar uses a colour image. GPUI's SVG element paints a monochrome mask.
struct StudioAssets;

impl AssetSource for StudioAssets {
    fn load(&self, path: &str) -> Result<Option<Cow<'static, [u8]>>> {
        if path == "icons/studio.png" {
            return Ok(Some(Cow::Borrowed(STUDIO_ICON)));
        }
        if path == "g100d-fn4.png" {
            return Ok(Some(Cow::Borrowed(include_bytes!(concat!(
                env!("OUT_DIR"),
                "/g100d-fn4.png"
            )))));
        }
        assets::Assets.load(path)
    }

    fn list(&self, path: &str) -> Result<Vec<SharedString>> {
        assets::Assets.list(path)
    }
}

pub struct PrismantaStudio {
    pub state: StudioState,
    pub g100d_hero: Arc<RenderImage>,
    home_previews: preview::HomePreviews,
    pub reference_photos: Vec<ReferencePhoto>,
    graded: Option<Arc<RenderImage>>,
    preview_running: bool,
    preview_selection: u64,
    simulator: simulator::Link,
    pending_preview: Option<preview::PreviewJob>,
    slot_scroll: ScrollHandle,
    #[cfg(feature = "snapshots")]
    is_snapshot: bool,
    storage_watch: Option<Task<()>>,
    firmware_watch: Option<Task<()>>,
    updates: updates::Updates,
    update_pending: bool,
    last_boot: Option<prismanta_flash::install::LastBoot>,
    local_firmware: Option<String>,
    card_firmware: Option<prismanta_flash::install::CardFirmware>,
    storage: StoragePhase,
    reader_volume: Option<prismanta_flash::camera_volume::CameraVolume>,
    loader: Option<Arc<LoaderImage>>,
    lut_scroll: UniformListScrollHandle,
    enabled_scroll: UniformListScrollHandle,

    // Optional slot fine-tune sliders (Film Simulation)
    pub film_strength_slider: Entity<SliderState>,
    pub film_contrast_slider: Entity<SliderState>,
    pub film_warm_slider: Entity<SliderState>,
    pub film_tint_slider: Entity<SliderState>,

    // Dedicated LUT strength slider & instant search input
    pub lut_strength_slider: Entity<SliderState>,
    pub lut_search_input: Entity<InputState>,

    // Cached bounds of the active preview stage for pixel-locked split dragging
    pub preview_stage_bounds: Rc<Cell<Bounds<Pixels>>>,

    pub nav_anim_gen: u64,
    usb_watch_stop: Option<std::sync::mpsc::Sender<()>>,
    usb_watch_generation: u64,
    usb_observation: Option<Observation>,
    usb_progress: Option<Progress>,
    activation_progress: Option<prismanta_flash::usb_service::ActivationProgress>,
    wizard_return: StudioScreen,
    reset_options: Option<state::ResetOptions>,
    sd_scan: Option<Task<()>>,
    auto_volume: Option<prismanta_flash::camera_volume::CameraVolume>,
    refresh_card_sliders: bool,
    syncing_card: bool,
    _subscriptions: Vec<Subscription>,
}

impl PrismantaStudio {
    fn new(loaded_prefs: Option<StudioPrefs>, window: &mut Window, cx: &mut Context<Self>) -> Self {
        let mut state = StudioState::with_language(
            loaded_prefs
                .as_ref()
                .map_or_else(i18n::UiLang::system, |p| p.lang),
        );
        if let Some(prefs) = loaded_prefs {
            state.prefs.fn_shortcut = prefs.trigger;
            state.skip_welcome_next = prefs.skip_welcome_next;
            state.screen = if prefs.skip_welcome_next {
                StudioScreen::Home
            } else {
                StudioScreen::Welcome
            };
            if let Some(ref saved_slots) = prefs.slots {
                state.restore_slots(saved_slots);
            }
        }
        let g100d_hero = load_g100d_hero_image();
        let reference_photos = builtin_reference_photos();

        let slot_params = state.selected_slot().params;
        let lut_strength = state.selected_lut().map(|l| l.strength).unwrap_or(100.0);

        let film_strength_slider = cx.new(|_| {
            SliderState::new()
                .min(0.0)
                .max(100.0)
                .default_value(slot_params.strength)
                .step(1.0)
        });
        let film_contrast_slider = cx.new(|_| {
            SliderState::new()
                .min(-20.0)
                .max(20.0)
                .default_value(slot_params.contrast)
                .step(1.0)
        });
        let film_warm_slider = cx.new(|_| {
            SliderState::new()
                .min(-12.0)
                .max(12.0)
                .default_value(slot_params.wb_warm)
                .step(1.0)
        });
        let film_tint_slider = cx.new(|_| {
            SliderState::new()
                .min(-12.0)
                .max(12.0)
                .default_value(slot_params.wb_tint)
                .step(1.0)
        });
        let lut_strength_slider = cx.new(|_| {
            SliderState::new()
                .min(0.0)
                .max(100.0)
                .default_value(lut_strength)
                .step(1.0)
        });
        let lut_search_input = cx.new(|cx| {
            InputState::new(window, cx).placeholder(i18n::t(
                state.lang,
                "搜索 LUT...",
                "Search LUTs...",
            ))
        });

        let subscriptions = vec![
            cx.subscribe(&lut_search_input, |this, input, event: &InputEvent, cx| {
                if matches!(event, InputEvent::Change) {
                    this.lut_scroll.scroll_to_item(0, ScrollStrategy::Top);
                    this.state.lut_search_query = input.read(cx).value().to_string();
                    cx.notify();
                }
            }),
            cx.subscribe(&film_strength_slider, |this, _, event, cx| {
                this.tune(event, |p| &mut p.strength, cx);
            }),
            cx.subscribe(&film_contrast_slider, |this, _, event, cx| {
                this.tune(event, |p| &mut p.contrast, cx);
            }),
            cx.subscribe(&film_warm_slider, |this, _, event, cx| {
                this.tune(event, |p| &mut p.wb_warm, cx);
            }),
            cx.subscribe(&film_tint_slider, |this, _, event, cx| {
                this.tune(event, |p| &mut p.wb_tint, cx);
            }),
            cx.subscribe(&lut_strength_slider, |this, _, event: &SliderEvent, cx| {
                if let SliderEvent::Change(val) = event {
                    if let Some(l) = this.state.selected_lut_mut() {
                        if l.strength == val.start() {
                            return;
                        }
                        l.strength = val.start();
                        this.state.luts_dirty = true;
                    }
                    this.request_preview(cx);
                    cx.notify();
                }
            }),
        ];

        Self {
            state,
            g100d_hero,
            home_previews: Default::default(),
            reference_photos,
            graded: None,
            pending_preview: None,
            preview_running: false,
            preview_selection: 0,
            simulator: simulator::Link::default(),
            slot_scroll: ScrollHandle::new(),
            #[cfg(feature = "snapshots")]
            is_snapshot: false,
            storage_watch: None,
            firmware_watch: None,
            updates: updates::Updates::default(),
            update_pending: false,
            last_boot: None,
            local_firmware: None,
            card_firmware: None,
            loader: None,
            storage: StoragePhase::Idle,
            reader_volume: None,
            lut_scroll: UniformListScrollHandle::new(),
            enabled_scroll: UniformListScrollHandle::new(),
            film_strength_slider,
            film_contrast_slider,
            film_warm_slider,
            film_tint_slider,
            lut_strength_slider,
            lut_search_input,
            preview_stage_bounds: Rc::new(Cell::new(Bounds::default())),
            nav_anim_gen: 0,
            usb_watch_stop: None,
            usb_watch_generation: 0,
            usb_observation: None,
            usb_progress: None,
            activation_progress: None,
            wizard_return: StudioScreen::Firmware,
            reset_options: None,
            sd_scan: None,
            auto_volume: None,
            refresh_card_sliders: false,
            syncing_card: false,
            _subscriptions: subscriptions,
        }
    }

    pub fn save_prefs(&self, cx: &App) {
        #[cfg(feature = "snapshots")]
        if self.is_snapshot {
            return;
        }
        save_prefs(&StudioPrefs {
            skip_welcome_next: self.state.skip_welcome_next,
            lang: self.state.lang,
            dark_mode: cx.theme().mode.is_dark(),
            boot_mode: self.state.boot_mode,
            trigger: self.state.prefs.fn_shortcut,
            slots: Some(self.state.saved_slots()),
        });
    }

    pub fn navigate_to(&mut self, screen: StudioScreen, cx: &mut Context<Self>) {
        if self.updates.installing {
            return;
        }
        if self.state.screen != screen {
            let leaving_install = self.state.screen == StudioScreen::Install;
            if self.state.ram_activating
                || self.usb_observation == Some(Observation::DriverInstalling)
                || (self.syncing_card && (self.storage.active() || screen == StudioScreen::Install))
            {
                return;
            }
            if self.storage.active() || leaving_install {
                self.close_storage();
            }
            if leaving_install {
                self.stop_service_check();
            }
            if screen == StudioScreen::Install {
                self.wizard_return = self.state.screen;
                self.usb_progress = None;
                self.activation_progress = None;
                self.watch_storage(cx);
            }
            self.reset_options = None;
            self.state.screen = screen;
            if matches!(screen, StudioScreen::Welcome | StudioScreen::Install) {
                self.firmware_watch = None;
                self.last_boot = None;
                self.card_firmware = None;
            } else if self.firmware_watch.is_none() {
                self.watch_firmware_versions(cx);
            }
            if leaving_install && screen == StudioScreen::Home {
                self.start_sd_scan(false, cx);
            }
            self.nav_anim_gen = self.nav_anim_gen.wrapping_add(1);
            self.preview_stage_bounds.set(Bounds::default());
            self.clear_grade(cx);
            self.request_preview(cx);
            cx.notify();
        }
    }

    pub fn select_slot(&mut self, idx: usize, window: &mut Window, cx: &mut Context<Self>) {
        if idx >= self.state.slots.len() {
            return;
        }
        self.state.selected_slot_idx = idx;
        self.clear_grade(cx);
        self.sync_film_sliders(window, cx);
        self.request_preview(cx);
        cx.notify();
    }

    pub fn sync_film_sliders(&mut self, window: &mut Window, cx: &mut Context<Self>) {
        let p = self.state.selected_slot().params;
        self.film_strength_slider
            .update(cx, |s, cx| s.set_value(p.strength, window, cx));
        self.film_contrast_slider
            .update(cx, |s, cx| s.set_value(p.contrast, window, cx));
        self.film_warm_slider
            .update(cx, |s, cx| s.set_value(p.wb_warm, window, cx));
        self.film_tint_slider
            .update(cx, |s, cx| s.set_value(p.wb_tint, window, cx));
    }

    pub fn select_lut(&mut self, idx: usize, window: &mut Window, cx: &mut Context<Self>) {
        if idx >= self.state.luts.len() {
            return;
        }
        self.state.selected_lut_idx = idx;
        self.clear_grade(cx);
        if let Some(l) = self.state.selected_lut() {
            let strength = l.strength;
            self.lut_strength_slider
                .update(cx, |s, cx| s.set_value(strength, window, cx));
        }
        self.request_preview(cx);
        cx.notify();
    }

    pub fn select_reference_photo(&mut self, idx: usize, cx: &mut Context<Self>) {
        if idx < self.reference_photos.len() && self.state.active_photo_idx != idx {
            self.state.active_photo_idx = idx;
            self.clear_grade(cx);
            self.request_preview(cx);
            cx.notify();
        }
    }

    pub fn toggle_split_compare(&mut self, cx: &mut Context<Self>) {
        self.state.split_compare = !self.state.split_compare;
        cx.notify();
    }

    fn tune(
        &mut self,
        event: &SliderEvent,
        field: fn(&mut FilmTuneParams) -> &mut f32,
        cx: &mut Context<Self>,
    ) {
        let SliderEvent::Change(value) = event else {
            self.save_prefs(cx);
            return;
        };
        let slot = self.state.selected_slot_mut();
        let target = field(&mut slot.params);
        if *target == value.start() {
            return;
        }
        *target = value.start();
        slot.modified = true;
        self.state.slots_dirty = true;
        self.request_preview(cx);
        cx.notify();
    }

    fn current_grade(&self) -> Option<preview::Grade> {
        use preview::Grade;
        match self.state.screen {
            StudioScreen::Films => {
                let slot = self.state.selected_slot();
                let preset = &self.state.film_presets[slot.preset_index];
                Some(Grade::Film(
                    prismanta_lut::library::film_record(
                        slot.preset_index,
                        slot.variant,
                        &preset.nlut,
                    ),
                    slot.params,
                ))
            }
            StudioScreen::Luts => self
                .state
                .selected_lut()
                .map(|entry| Grade::Lut(entry.clone(), self.state.saved_lut_slots().into())),
            _ => None,
        }
    }

    fn clear_grade(&mut self, cx: &mut Context<Self>) {
        self.preview_selection = self.preview_selection.wrapping_add(1);
        if let Some(image) = self.graded.take() {
            cx.drop_image(image, None);
        }
    }

    // One in flight and one replaceable request. A drag never builds a queue
    // of obsolete frames, and a late result cannot overwrite a new selection.
    fn request_preview(&mut self, cx: &mut Context<Self>) {
        self.queue_simulator_update(cx);
        self.pending_preview = self.current_grade().map(|grade| preview::PreviewJob {
            photo: self.reference_photos[self.state.active_photo_idx].clone(),
            grade,
        });
        if self.pending_preview.is_none() {
            self.clear_grade(cx);
            return;
        }
        if self.preview_running {
            return;
        }
        self.preview_running = true;
        cx.spawn(async move |this, cx| {
            loop {
                let Ok((Some(job), selection)) = this.update(cx, |this, _| {
                    (this.pending_preview.take(), this.preview_selection)
                }) else {
                    break;
                };
                let image = cx
                    .background_executor()
                    .spawn(async move { job.render() })
                    .await;
                let again = this.update(cx, |this, cx| {
                    // Show intermediate frames while the same slider moves.
                    // Selection changes invalidate even a finished old frame.
                    if selection == this.preview_selection {
                        if let Some(old) = this.graded.replace(image) {
                            cx.drop_image(old, None);
                        }
                        cx.notify();
                    }
                    this.pending_preview.is_some()
                });
                if !matches!(again, Ok(true)) {
                    break;
                }
            }
            let _ = this.update(cx, |this, _| this.preview_running = false);
        })
        .detach();
    }

    fn start_sd_scan(&mut self, report: bool, cx: &mut Context<Self>) {
        #[cfg(feature = "snapshots")]
        if self.is_snapshot {
            return;
        }
        if self.syncing_card {
            return;
        }
        // A slow drive must not delay the first frame or override a manual selection.
        let mut candidate = self.state.clone();
        self.sd_scan = Some(cx.spawn(async move |this, cx| {
            let (volume, card, loaded) = cx
                .background_executor()
                .spawn(async move {
                    #[cfg(windows)]
                    let volume = prismanta_flash::camera_volume::detect();
                    #[cfg(not(windows))]
                    let volume: std::io::Result<
                        Option<prismanta_flash::camera_volume::CameraVolume>,
                    > = Ok(None);
                    #[cfg(windows)]
                    let card = volume
                        .as_ref()
                        .ok()
                        .and_then(|v| v.as_ref())
                        .and_then(|v| inspect_sd_dir(&v.root));
                    #[cfg(not(windows))]
                    let card = prismanta_flash::scan_sd_cards().into_iter().next();
                    let loaded = card
                        .as_ref()
                        .filter(|_| !candidate.has_edits())
                        .map(|card| candidate.read_card(&card.root).map(|_| candidate));
                    (volume, card, loaded)
                })
                .await;
            let _ = this.update(cx, |this, cx| {
                this.sd_scan = None;
                if this.storage.active() || this.syncing_card {
                    return;
                }
                if report {
                    this.report_sd_scan(card.as_ref());
                }
                if let Err(e) = &volume
                    && report
                {
                    this.state.set_sync_feedback(
                        if e.kind() == std::io::ErrorKind::InvalidInput {
                            i18n::t(
                                this.state.lang,
                                "请仅连接一台相机",
                                "Connect only one camera",
                            )
                            .into()
                        } else {
                            e.to_string()
                        },
                        true,
                    );
                }
                if !this.state.has_edits()
                    && let Some(result) = loaded
                {
                    match result {
                        Ok(candidate) => {
                            this.state.adopt_card(candidate);
                            this.card_loaded(cx);
                        }
                        Err(e) => this.state.set_sync_feedback(e.to_string(), true),
                    }
                }
                this.auto_volume = volume.ok().flatten();
                this.state.sd_card = card;
                cx.notify();
            });
        }));
        cx.notify();
    }

    fn report_sd_scan(&mut self, card: Option<&SdCardInfo>) {
        let lang = self.state.lang;
        match card {
            Some(c) => {
                let msg = format!(
                    "{} {}",
                    i18n::t(lang, "已检测到 SD 卡:", "SD card detected:"),
                    c.root.display()
                );
                self.state.set_sync_feedback(msg, false);
            }
            None => {
                self.state.set_sync_feedback(
                    i18n::t(
                        lang,
                        "未检测到相机 SD 卡，请手动选择目录",
                        "No camera SD card found; choose a folder manually",
                    )
                    .to_string(),
                    false,
                );
            }
        }
    }

    pub fn choose_sd_card_dialog(&mut self, cx: &mut Context<Self>) {
        self.choose_sd_card_and_then(AfterSdPick::None, cx);
    }

    fn choose_sd_card_and_then(&mut self, after: AfterSdPick, cx: &mut Context<Self>) {
        if self.syncing_card {
            return;
        }
        let prompt = i18n::t(
            self.state.lang,
            "选择 SD 卡根目录或同步文件夹",
            "Choose SD card root or sync folder",
        );
        let rx = cx.prompt_for_paths(PathPromptOptions {
            files: false,
            directories: true,
            multiple: false,
            prompt: Some(prompt.into()),
        });
        cx.spawn(async move |this, cx| {
            let Ok(Ok(Some(paths))) = rx.await else {
                return;
            };
            let Some(path) = paths.into_iter().next() else {
                return;
            };
            let inspected = cx
                .background_executor()
                .spawn(async move { inspect_sd_dir(&path) })
                .await;
            let _ = this.update(cx, |this, cx| {
                if this.storage.active() || this.syncing_card {
                    return;
                }
                if let Some(card) = inspected {
                    this.auto_volume = None;
                    this.sd_scan = None;
                    this.state.sd_card = Some(card.clone());
                    match after {
                        AfterSdPick::None => {
                            let msg = format!(
                                "{} {}",
                                i18n::t(this.state.lang, "已选择:", "Selected:"),
                                card.root.display()
                            );
                            this.state.set_sync_feedback(msg, false);
                            this.load_card_settings(&card, cx);
                        }
                        AfterSdPick::SyncLuts => {
                            this.run_sd_sync(&card, cx);
                        }
                    }
                } else {
                    this.state.set_sync_feedback(
                        i18n::t(this.state.lang, "所选目录无效", "Invalid directory").to_string(),
                        true,
                    );
                }
                cx.notify();
            });
        })
        .detach();
    }

    pub fn perform_sd_sync(&mut self, cx: &mut Context<Self>) {
        if cfg!(windows)
            && (self.card_firmware.is_some()
                || self.auto_volume.is_some()
                || self.state.sd_card.is_none())
        {
            self.sync_usb_resources(cx);
        } else if let Some(card) = self.state.sd_card.clone() {
            self.run_sd_sync(&card, cx);
            cx.notify();
        } else {
            self.choose_sd_card_and_then(AfterSdPick::SyncLuts, cx);
        }
    }

    fn card_loaded(&mut self, cx: &mut Context<Self>) {
        self.clear_grade(cx);
        self.refresh_card_sliders = true;
        self.request_preview(cx);
        self.state.slot_tweak_open = false;
        self.state.lut_tweak_open = false;
    }

    fn load_card_settings(&mut self, card: &SdCardInfo, cx: &mut Context<Self>) {
        if self.state.has_edits() {
            return;
        }
        let root = card.root.clone();
        let mut candidate = self.state.clone();
        self.sd_scan = Some(cx.spawn(async move |this, cx| {
            let loaded = cx
                .background_executor()
                .spawn(async move { candidate.read_card(&root).map(|_| candidate) })
                .await;
            let _ = this.update(cx, |this, cx| {
                this.sd_scan = None;
                if this.state.has_edits() || this.syncing_card || this.storage.active() {
                    return;
                }
                match loaded {
                    Ok(candidate) => {
                        this.state.adopt_card(candidate);
                        this.card_loaded(cx);
                    }
                    Err(e) => this.state.set_sync_feedback(e.to_string(), true),
                }
                cx.notify();
            });
        }));
    }

    fn run_sd_sync(&mut self, card: &SdCardInfo, cx: &mut Context<Self>) {
        if self.syncing_card {
            return;
        }
        if self.storage.active() || self.auto_volume.is_some() {
            return;
        }
        self.sd_scan = None;
        self.syncing_card = true;
        let root = card.root.clone();
        let (items, layout) = self.state.card_snapshot(&root);
        let count = items.len();
        let films = self.state.slots.len();
        let luts = layout.quick_count();
        let pending = (self.state.slots_dirty, self.state.luts_dirty);
        self.state.slots_dirty = false;
        self.state.luts_dirty = false;
        self.state.set_sync_feedback(
            i18n::t(self.state.lang, "正在同步资源库…", "Syncing library…").into(),
            false,
        );
        cx.spawn(async move |this, cx| {
            let result = cx
                .background_executor()
                .spawn(async move {
                    let result =
                        prismanta_flash::install::LoaderImage::check_library_target(&root, None)
                            .and_then(|()| prismanta_lut::library::save(&root, &items, &layout))
                            .map(|rev| {
                                let mut saved = layout.clone();
                                saved.revision = rev;
                                (
                                    rev,
                                    prismanta_lut::library::CardVersion::saved(&items, saved),
                                    inspect_sd_dir(&root),
                                )
                            });
                    (root, layout, result)
                })
                .await;
            let (root, mut layout, result) = result;
            let _ = this.update(cx, |this, cx| {
                this.syncing_card = false;
                if this
                    .state
                    .sd_card
                    .as_ref()
                    .is_none_or(|card| card.root != root)
                {
                    return;
                }
                match result {
                    Ok((rev, version, card)) => {
                        layout.revision = rev;
                        this.state.accept_sync(&root, layout, version);
                        this.state.sd_card = card;
                        let msg = match this.state.lang {
                            i18n::UiLang::Zh => format!(
                                "已同步 {count} 项资源 · {films} 款胶片 · {luts} 个快捷 LUT"
                            ),
                            i18n::UiLang::En => format!(
                                "Synced {count} resources · {films} films · {luts} quick LUTs"
                            ),
                        };
                        this.state.set_sync_feedback(msg, false);
                    }
                    Err(e) => {
                        this.state.slots_dirty |= pending.0;
                        this.state.luts_dirty |= pending.1;
                        this.state.set_sync_feedback(e.to_string(), true);
                    }
                }
                cx.notify();
            });
        })
        .detach();
    }

    fn stop_service_check(&mut self) {
        self.usb_watch_stop = None;
        self.usb_watch_generation = self.usb_watch_generation.wrapping_add(1);
        self.usb_observation = None;
    }

    fn start_service_check(&mut self, cx: &mut Context<Self>) {
        self.check_service(false, cx);
    }

    fn check_service(&mut self, install: bool, cx: &mut Context<Self>) {
        #[cfg(feature = "snapshots")]
        if self.is_snapshot {
            return;
        }
        if self.state.ram_activating
            || self.usb_watch_stop.is_some()
            || !matches!(self.storage, StoragePhase::Connection)
            || (install
                && (USB_HELPER.is_empty()
                    || self.usb_observation != Some(Observation::DriverRequired)))
        {
            return;
        }
        self.stop_service_check();
        let generation = self.usb_watch_generation;
        let (stop, requests) = std::sync::mpsc::channel();
        self.usb_watch_stop = Some(stop);
        if install {
            self.usb_observation = Some(Observation::DriverInstalling);
        }
        self.state.clear_sync_feedback();
        cx.notify();
        let (tx, rx) = async_channel::bounded(1);
        std::thread::spawn(move || {
            let mut log = UsbLog::beside_executable();
            #[cfg(windows)]
            let last = if install {
                prismanta_flash::usb_driver::install(USB_HELPER, requests)
            } else {
                prismanta_flash::usb_driver::wait_for_service(requests, false)
            };
            #[cfg(not(windows))]
            let last = {
                let mut last = Observation::Absent;
                UsbWatch::passive().check_once(requests, |event| last = event);
                last
            };
            log.record(format_args!("{last:?}"));
            let _ = tx.try_send(last);
        });
        cx.spawn(async move |this, cx| {
            let event = rx
                .recv()
                .await
                .unwrap_or_else(|_| Observation::Error("USB".into()));
            let _ = this.update(cx, |this, cx| {
                if generation != this.usb_watch_generation {
                    return;
                }
                this.usb_watch_stop = None;
                if matches!(this.storage, StoragePhase::Connection) {
                    if event == Observation::ServiceConnected {
                        this.storage = StoragePhase::Progress;
                    }
                    this.usb_observation = Some(event);
                    cx.notify();
                }
            });
        })
        .detach();
    }

    pub fn perform_activate_ram_usb(&mut self, cx: &mut Context<Self>) {
        if self.state.screen != StudioScreen::Install
            || !matches!(self.storage, StoragePhase::Progress)
            || !matches!(self.usb_observation, Some(Observation::ServiceConnected))
            || self.state.sync_feedback_is_error
            || self.state.ram_activating
            || self.usb_watch_stop.is_some()
            || self
                .usb_progress
                .is_some_and(|p| p.state == ProgressState::Installed)
        {
            return;
        }
        self.usb_observation = None;
        self.state.ram_activating = true;
        self.activation_progress = None;
        self.state.clear_sync_feedback();
        cx.notify();

        let (progress_tx, progress_rx) = async_channel::unbounded();
        let (tx, rx) = async_channel::bounded(1);
        std::thread::spawn(move || {
            let mut log = UsbLog::beside_executable();
            let mut watch = UsbWatch::passive();
            watch.poll(|event| log.record(format_args!("{event:?}")));
            #[cfg(windows)]
            let service = prismanta_flash::usb_driver::open_for_activation();
            #[cfg(not(windows))]
            let service = prismanta_flash::usb_service::UsbService::open();
            let res = service.and_then(|svc| {
                let res = svc.activate_ram_session_with_progress(|event| {
                    let _ = progress_tx.try_send(event);
                });
                log.record(format_args!(
                    "Session {{ commands: {} }}",
                    svc.command_count()
                ));
                res
            });
            log.record(format_args!("{res:?}"));
            watch.poll(|event| log.record(format_args!("{event:?}")));
            let _ = tx.try_send(res);
        });

        cx.spawn(async move |this, cx| {
            while let Ok(event) = progress_rx.recv().await {
                if this
                    .update(cx, |this, cx| {
                        this.activation_progress = Some(event);
                        cx.notify();
                    })
                    .is_err()
                {
                    return;
                }
            }
            let res = rx.recv().await;
            let _ = this.update(cx, |this, cx| {
                this.state.ram_activating = false;
                this.activation_progress = None;
                this.storage = activation_phase(res.as_ref().ok());
                let lang = this.state.lang;
                match res {
                    Ok(Ok(RamStepResult::Installed { total })) => {
                        this.usb_progress = Some(Progress {
                            done: total,
                            total,
                            state: ProgressState::Installed,
                        });
                    }
                    Ok(Ok(RamStepResult::NeedReboot {
                        done,
                        total,
                        interrupted,
                        ..
                    })) => {
                        let state = if interrupted.is_some() {
                            ProgressState::Interrupted
                        } else {
                            ProgressState::Paused
                        };
                        this.usb_progress = Some(Progress { done, total, state });
                    }
                    Ok(Err(err)) => {
                        this.state
                            .set_sync_feedback(activation_error(lang, &err).to_string(), true);
                    }
                    Err(_) => {
                        this.state.set_sync_feedback(
                            i18n::t(
                                lang,
                                "Studio 未能确认安装结果",
                                "Studio could not confirm the installation",
                            )
                            .to_string(),
                            true,
                        );
                    }
                }
                cx.notify();
            });
        })
        .detach();
    }

    pub fn remove_selected_custom_lut(&mut self, window: &mut Window, cx: &mut Context<Self>) {
        if self.state.remove_selected_custom_lut() {
            if let Some(l) = self.state.selected_lut() {
                let strength = l.strength;
                self.lut_strength_slider
                    .update(cx, |s, cx| s.set_value(strength, window, cx));
            }
            self.clear_grade(cx);
            self.request_preview(cx);
            cx.notify();
        }
    }

    pub fn open_export_lut_pack_dialog(&mut self, cx: &mut Context<Self>) {
        let default_dir = self
            .state
            .sd_card
            .as_ref()
            .map(|c| c.root.clone())
            .or_else(|| {
                std::env::var_os("USERPROFILE")
                    .or_else(|| std::env::var_os("HOME"))
                    .map(std::path::PathBuf::from)
            })
            .unwrap_or_else(|| std::path::PathBuf::from("."));
        let rx = cx.prompt_for_new_path(&default_dir, Some(LUTS_FILENAME));
        let (count, nlut_bytes) = self.state.pack_enabled_luts();
        cx.spawn(async move |this, cx| {
            let Ok(Ok(Some(path))) = rx.await else {
                return;
            };
            let result = write_nlut_pack(&path, &nlut_bytes);
            let _ = this.update(cx, |this, cx| {
                let lang = this.state.lang;
                match result {
                    Ok(bytes) => {
                        let kb = (bytes / 1024).max(1);
                        let filename = path
                            .file_name()
                            .and_then(|s| s.to_str())
                            .unwrap_or(LUTS_FILENAME);
                        let msg = match lang {
                            i18n::UiLang::Zh => {
                                format!("已将 {count} 个 LUT（{kb} KB）导出至 {filename}")
                            }
                            i18n::UiLang::En => {
                                format!("Exported {count} LUTs ({kb} KB) to {filename}")
                            }
                        };
                        this.state.set_sync_feedback(msg, false);
                    }
                    Err(err) => {
                        this.state.set_sync_feedback(err.to_string(), true);
                    }
                }
                cx.notify();
            });
        })
        .detach();
    }

    pub fn open_local_photo_dialog(&mut self, cx: &mut Context<Self>) {
        let prompt = i18n::t(
            self.state.lang,
            "选择参考照片 (JPG / PNG / WebP)",
            "Choose reference photo (JPG / PNG / WebP)",
        );
        let rx = cx.prompt_for_paths(PathPromptOptions {
            files: true,
            directories: false,
            multiple: false,
            prompt: Some(prompt.into()),
        });
        cx.spawn(async move |this, cx| {
            let Ok(Ok(Some(paths))) = rx.await else {
                return;
            };
            let Some(path) = paths.into_iter().next() else {
                return;
            };
            let loaded = cx
                .background_executor()
                .spawn(async move { ReferencePhoto::load_from_path(&path) })
                .await;
            let _ = this.update(cx, |this, cx| {
                if let Ok(photo) = loaded {
                    this.clear_grade(cx);
                    if this.reference_photos.len() > 3 {
                        let previous = this.reference_photos.pop().unwrap();
                        cx.drop_image(previous.original, None);
                    }
                    this.reference_photos.push(photo);
                    this.state.active_photo_idx = this.reference_photos.len() - 1;
                    this.request_preview(cx);
                    cx.notify();
                }
            });
        })
        .detach();
    }

    pub fn open_import_cube_dialog(&mut self, _window: &mut Window, cx: &mut Context<Self>) {
        let prompt = i18n::t(
            self.state.lang,
            "导入 LUT (.cube / .nlut / NOVALUTS.BIN)",
            "Import LUT (.cube / .nlut / NOVALUTS.BIN)",
        );
        let rx = cx.prompt_for_paths(PathPromptOptions {
            files: true,
            directories: false,
            multiple: true,
            prompt: Some(prompt.into()),
        });
        cx.spawn(async move |this, cx| {
            let Ok(Ok(Some(paths))) = rx.await else {
                return;
            };
            let mut imported = Vec::new();
            let mut first_err: Option<String> = None;
            for path in paths {
                let file_stem = path
                    .file_stem()
                    .and_then(|s| s.to_str())
                    .unwrap_or("Custom LUT")
                    .to_string();
                let ext = path
                    .extension()
                    .and_then(|s| s.to_str())
                    .unwrap_or("")
                    .to_ascii_lowercase();

                if ext == "bin" || ext == "nlut" {
                    match std::fs::read(&path) {
                        Ok(bytes) => match NlutPack::parse(&bytes) {
                            Ok(pack) => {
                                for (idx, rec) in pack.records.into_iter().enumerate() {
                                    let name = if rec.name.is_empty() {
                                        format!("{file_stem} #{idx}")
                                    } else {
                                        rec.name.clone()
                                    };
                                    let log = rec.group == prismanta_lut::LOG_CUSTOM;
                                    let grp = if log { 11 } else { rec.group };
                                    imported.push(LutEntry {
                                        id: format!("nlut-{file_stem}-{idx}"),
                                        name,
                                        group: grp,
                                        source: LutSource::Nlut(rec),
                                        input_base: if log {
                                            LutInputBase::VLogL
                                        } else {
                                            LutInputBase::Standard
                                        },
                                        strength: 100.0,
                                        grain: GrainLevel::Off,
                                        photo: Default::default(),
                                        in_camera: true,
                                    });
                                }
                            }
                            Err(e) => {
                                if first_err.is_none() {
                                    first_err = Some(format!("{file_stem}: {e}"));
                                }
                            }
                        },
                        Err(e) => {
                            if first_err.is_none() {
                                first_err = Some(format!("读取失败: {e}"));
                            }
                        }
                    }
                    continue;
                }

                match std::fs::read_to_string(&path) {
                    Ok(content) => match Lut3D::parse_cube(&content) {
                        Ok(lut) => {
                            let name = if lut.title.is_empty() || lut.title.starts_with("Custom ") {
                                file_stem.clone()
                            } else {
                                lut.title.clone()
                            };
                            imported.push(LutEntry {
                                id: format!("cube-{file_stem}"),
                                name,
                                group: 11,
                                source: LutSource::Cube(Arc::new(lut)),
                                input_base: LutInputBase::Standard,
                                strength: 100.0,
                                grain: GrainLevel::Off,
                                photo: Default::default(),
                                in_camera: true,
                            });
                        }
                        Err(e) => {
                            if first_err.is_none() {
                                first_err = Some(format!("{file_stem}: {e}"));
                            }
                        }
                    },
                    Err(e) => {
                        if first_err.is_none() {
                            first_err = Some(format!("读取失败: {e}"));
                        }
                    }
                }
            }

            let _ = this.update_in(cx, |this, window, cx| {
                this.state.lut_import_error = first_err;
                if !imported.is_empty() {
                    // A replacement .cube can have the same filename and strength.
                    this.home_previews.invalidate(cx);
                    let new_idx = this.state.luts.len();
                    this.state.luts.extend(imported);
                    this.state.luts_dirty = true;
                    this.state.lut_group_filter = state::LutGroupFilter::All;
                    this.lut_search_input
                        .update(cx, |s, cx| s.set_value("", window, cx));
                    this.select_lut(new_idx, window, cx);
                    let cols = if window.viewport_size().width < px(1100.) {
                        2
                    } else {
                        3
                    };
                    this.lut_scroll
                        .scroll_to_item(new_idx / cols, ScrollStrategy::Center);
                }
                cx.notify();
            });
        })
        .detach();
    }
}

impl Render for PrismantaStudio {
    fn render(&mut self, window: &mut Window, cx: &mut Context<Self>) -> impl IntoElement {
        let p = StudioPalette::for_mode(cx.theme().mode.is_dark());
        if std::mem::take(&mut self.refresh_card_sliders) {
            self.sync_film_sliders(window, cx);
            if let Some(value) = self.state.selected_lut().map(|e| e.strength) {
                self.lut_strength_slider
                    .update(cx, |s, cx| s.set_value(value, window, cx));
            }
        }
        let anim_gen = self.nav_anim_gen;

        let page = if self.updates.installing {
            div()
                .size_full()
                .flex()
                .items_center()
                .justify_center()
                .child(i18n::t(
                    self.state.lang,
                    "正在更新 Studio，完成后将自动重启…",
                    "Updating Studio. Restarting when ready…",
                ))
                .into_any_element()
        } else {
            match self.state.screen {
                StudioScreen::Install => {
                    views::firmware::render_install(self, cx).into_any_element()
                }
                StudioScreen::Welcome => {
                    views::welcome::render_welcome_view(self, cx).into_any_element()
                }
                StudioScreen::Home => {
                    self.refresh_home_previews(cx);
                    views::home::render_home_view(self, window.viewport_size(), cx)
                        .into_any_element()
                }
                StudioScreen::Films => {
                    views::films::render_films_view(self, window.viewport_size(), cx)
                        .into_any_element()
                }
                StudioScreen::Luts => {
                    views::luts::render_luts_view(self, window.viewport_size(), cx)
                        .into_any_element()
                }
                StudioScreen::Firmware => {
                    views::firmware::render_firmware_view(self, cx).into_any_element()
                }
            }
        };

        let font_family = cx.theme().font_family.clone();
        let dialog = if let Some(options) = self.reset_options {
            Some(views::firmware::reset_panel(self, options, cx))
        } else if self.storage.active()
            && matches!(
                self.state.screen,
                StudioScreen::Films | StudioScreen::Luts | StudioScreen::Firmware
            )
        {
            Some(views::firmware::sync_panel(self, cx))
        } else {
            None
        };
        let overlay = dialog.map(|panel| {
            div()
                .absolute()
                .size_full()
                .occlude()
                .bg(rgba(0x00000060))
                .flex()
                .items_center()
                .justify_center()
                .child(div().w(px(520.)).max_w_full().child(panel))
        });

        v_flex()
            .relative()
            .size_full()
            .min_w_0()
            .min_h_0()
            .overflow_hidden()
            .bg(p.bg)
            .text_color(p.fg)
            .font_family(font_family)
            .child(titlebar::render_titlebar(self, cx))
            .child(motion::fade_rise(
                div()
                    .flex_1()
                    .min_w_0()
                    .min_h_0()
                    .w_full()
                    .overflow_hidden()
                    .child(page),
                ("studio-screen-fade", anim_gen),
                200,
                6.0,
            ))
            .children(overlay)
    }
}

use prismanta_sim::ui::configure_crisp_ui_font;

pub fn run() {
    application().with_assets(StudioAssets).run(|cx| {
        init(cx);
        let loaded_prefs = load_prefs();
        let initial_mode = if loaded_prefs.as_ref().map(|p| p.dark_mode).unwrap_or(true) {
            ThemeMode::Dark
        } else {
            ThemeMode::Light
        };
        Theme::change(initial_mode, None, cx);
        configure_crisp_ui_font(cx);

        let bounds = Bounds::centered(None, size(px(1220.0), px(760.0)), cx);
        let options = WindowOptions {
            window_bounds: Some(WindowBounds::Windowed(bounds)),
            window_min_size: Some(size(px(960.0), px(640.0))),
            ..TitleBar::window_options()
        };

        open_window(options, cx, move |window, cx| {
            window.set_window_title("Prismanta Studio");
            cx.new(|cx| {
                let mut studio = PrismantaStudio::new(loaded_prefs, window, cx);
                let view = cx.weak_entity();
                window.on_window_should_close(cx, move |_, cx| {
                    view.upgrade()
                        .is_none_or(|entity| !entity.read(cx).updates.installing)
                });
                window.on_next_frame(|_, _| prismanta_update::acknowledge_restart());
                studio.watch_updates(cx);
                if std::env::args_os().skip(1).any(|arg| arg == "--firmware") {
                    studio.navigate_to(StudioScreen::Firmware, cx);
                } else {
                    studio.start_sd_scan(false, cx);
                    if studio.state.screen != StudioScreen::Welcome {
                        studio.watch_firmware_versions(cx);
                    }
                }
                studio
            })
        })
        .detach_and_log_err(cx);
    });
}
