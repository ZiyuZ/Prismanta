use super::{connection_page, fn4, panel, progress_page, stepper};
use crate::{
    PrismantaStudio,
    i18n::{UiLang, t},
    palette::StudioPalette,
    state::{FirmwareWrite, OsdLanguage, StudioScreen, SyncPlan, WriteProgress},
};
use gpui_kit::component::{
    ActiveTheme, Disableable, Icon, IconName, Sizable,
    button::{Button, ButtonVariants},
    h_flex, v_flex,
};
use gpui_kit::prelude::FluentBuilder;
use gpui_kit::*;
use prismanta_flash::camera_volume::{self, CameraVolume};
use prismanta_flash::{
    install::{CardFirmware, LoaderImage},
    usb_watch::{Observation, ProgressState, UsbLog},
};
use prismanta_lut::library::{CardVersion, InstallSelection, LibraryProgress};
use std::{io, sync::Arc, time::Duration};

fn battery() -> Div {
    let white = rgb(0xffffff);
    h_flex()
        .items_center()
        .child(
            h_flex()
                .items_center()
                .p(px(2.))
                .gap(px(2.))
                .border_2()
                .border_color(white)
                .children((0..3).map(|_| div().w(px(6.)).h(px(9.)).bg(white))),
        )
        .child(div().w(px(3.)).h(px(7.)).bg(white))
}

fn camera_display(lang: UiLang) -> Div {
    let line = |label: &'static str, background: u32, foreground: u32| {
        div()
            .w_full()
            .h(px(39.))
            .flex()
            .items_center()
            .justify_center()
            .bg(rgb(background))
            .text_color(rgb(foreground))
            .text_size(px(18.))
            .font_weight(FontWeight::MEDIUM)
            .child(label)
    };
    let header = h_flex()
        .absolute()
        .top(px(12.))
        .left(px(16.))
        .right(px(16.))
        .items_center()
        .justify_between()
        .child(
            div()
                .text_size(px(18.))
                .font_weight(FontWeight::SEMIBOLD)
                .text_color(rgb(0x39aaff))
                .child(t(lang, "USB模式", "USB Mode")),
        )
        .child(battery());
    let dialog = v_flex()
        .w(px(275.))
        .border_1()
        .border_color(rgb(0xa0a0a0))
        .child(line(
            t(lang, "请选择USB模式", "Please select USB mode"),
            0x343434,
            0xffffff,
        ))
        .child(line("PC (Storage)", 0xffdf00, 0x050505))
        .child(line("PC (Webcam)", 0x222222, 0xffffff));
    div()
        .relative()
        .w(px(390.))
        .h(px(260.))
        .flex_none()
        .bg(rgb(0x000000))
        .rounded(px(5.))
        .overflow_hidden()
        .flex()
        .items_center()
        .justify_center()
        .child(header)
        .child(dialog)
}

fn connect(lang: UiLang, p: StudioPalette, problem: bool) -> Div {
    let instructions = v_flex()
        .flex_1()
        .min_w_0()
        .gap_3()
        .child(
            div()
                .text_size(px(20.))
                .font_weight(FontWeight::SEMIBOLD)
                .child(t(lang, "连接相机并开机", "Connect and power on")),
        )
        .child(div().text_sm().text_color(p.muted).child(t(
            lang,
            "使用 USB 线连接相机和电脑，然后开启相机。",
            "Connect the camera to your computer via USB and turn it on.",
        )))
        .child(div().text_sm().child(t(
            lang,
            "在相机上选择 PC (Storage)，按 MENU/SET 确认。",
            "Choose PC (Storage) on the camera and press MENU/SET.",
        )))
        .child(
            h_flex()
                .mt_2()
                .gap_2()
                .items_center()
                .text_sm()
                .text_color(p.muted)
                .child(div().size(px(7.)).rounded_full().bg(p.accent))
                .child(if problem {
                    t(lang, "无法读取相机存储", "Storage unavailable")
                } else {
                    t(lang, "等待相机连接", "Waiting for camera")
                }),
        );
    h_flex()
        .w_full()
        .items_center()
        .gap_8()
        .child(camera_display(lang))
        .child(instructions)
}

pub(crate) enum StoragePhase<V = CameraVolume> {
    Idle,
    Waiting,
    Failed(Option<V>),
    Ready(V, Arc<SyncPlan>),
    Conflict(V, Box<CardVersion>),
    Writing(V, WriteProgress),
    Done(V),
    Ejecting,
    EjectBlocked(V),
    Ejected,
    LoadUpdate,
    Fn4,
    Connection,
    Progress,
    #[cfg(feature = "snapshots")]
    Preview(bool),
    #[cfg(feature = "snapshots")]
    PreviewWrite(WriteProgress),
}

impl<V> StoragePhase<V> {
    pub(crate) fn active(&self) -> bool {
        !matches!(self, Self::Idle)
    }

    fn step(&self) -> usize {
        match self {
            Self::Idle | Self::Waiting | Self::Failed(None) => 0,
            Self::Ready(..)
            | Self::Writing(..)
            | Self::Conflict(..)
            | Self::Failed(Some(_))
            | Self::Done(_)
            | Self::Ejecting
            | Self::EjectBlocked(_) => 1,
            Self::Fn4 | Self::Ejected | Self::LoadUpdate => 2,
            Self::Connection => 3,
            Self::Progress => 4,
            #[cfg(feature = "snapshots")]
            Self::Preview(_) | Self::PreviewWrite(_) => 1,
        }
    }

    fn has_loader(&self, loader: Option<&LoaderImage>) -> bool {
        #[cfg(feature = "snapshots")]
        if matches!(self, Self::Preview(false)) {
            return true;
        }
        loader.is_some()
    }

    fn ready(&self) -> bool {
        match self {
            Self::Ready(..) => true,
            #[cfg(feature = "snapshots")]
            Self::Preview(false) => true,
            _ => false,
        }
    }

    pub(crate) fn volume(&self) -> Option<&V> {
        match self {
            Self::Idle
            | Self::Waiting
            | Self::Ejecting
            | Self::Ejected
            | Self::LoadUpdate
            | Self::Fn4
            | Self::Connection
            | Self::Progress => None,
            #[cfg(feature = "snapshots")]
            Self::Preview(_) | Self::PreviewWrite(_) => None,
            Self::Failed(v) => v.as_ref(),
            Self::Ready(v, _)
            | Self::Conflict(v, _)
            | Self::Writing(v, _)
            | Self::Done(v)
            | Self::EjectBlocked(v) => Some(v),
        }
    }

    fn after_write(
        volume: V,
        installing: bool,
        result: io::Result<()>,
    ) -> (Self, Option<io::Error>) {
        match result {
            Err(error) => (Self::Failed(Some(volume)), Some(error)),
            Ok(()) if installing => (Self::Ejecting, None),
            Ok(()) => (Self::Done(volume), None),
        }
    }

    fn finish_eject(&mut self, volume: V, result: io::Result<()>, update: bool) {
        if matches!(self, Self::Ejecting) {
            *self = if result.is_ok() && update {
                Self::LoadUpdate
            } else if result.is_ok() {
                Self::Ejected
            } else {
                Self::EjectBlocked(volume)
            };
        }
    }

    fn eject_blocked(&self) -> bool {
        #[cfg(feature = "snapshots")]
        if matches!(self, Self::Preview(true)) {
            return true;
        }
        matches!(self, Self::EjectBlocked(_))
    }

    /// Manual removal can advance verified setup, but cannot prove a safe eject.
    fn disconnect(&mut self, update: bool) -> bool {
        if matches!(self, Self::Failed(_)) {
            *self = Self::Failed(None);
            true
        } else if matches!(self, Self::EjectBlocked(_)) {
            *self = if update { Self::LoadUpdate } else { Self::Fn4 };
            false
        } else if matches!(self, Self::Done(_)) {
            *self = Self::Idle;
            false
        } else {
            *self = Self::Waiting;
            false
        }
    }
}

fn storage_error(lang: UiLang, err: &io::Error) -> String {
    match err.kind() {
        io::ErrorKind::InvalidInput => t(lang, "请仅连接一台相机", "Connect only one camera"),
        io::ErrorKind::Unsupported => {
            t(lang, "目前仅支持 Windows", "Currently available on Windows")
        }
        io::ErrorKind::NotConnected | io::ErrorKind::NotFound => t(
            lang,
            "暂时无法访问机内 SD 卡。请确认 SD 卡未更换，重新连接相机并选择 PC (Storage)。",
            "Studio cannot access the SD card. Confirm that the original card is in the camera, reconnect and select PC (Storage).",
        ),
        io::ErrorKind::PermissionDenied => t(
            lang,
            "无法写入，请检查 SD 卡的写保护设置",
            "Check camera storage write protection.",
        ),
        io::ErrorKind::StorageFull => t(lang, "机内 SD 卡空间不足", "Camera storage is full."),
        io::ErrorKind::InvalidData if lang == UiLang::Zh => return err.to_string(),
        io::ErrorKind::InvalidData
            if err.to_string() == prismanta_flash::install::INVALID_TARGET_MESSAGE =>
        {
            "Install Prismanta firmware before syncing this library."
        }
        io::ErrorKind::InvalidData => t(
            lang,
            "请重新读取机内配置",
            "Library changed or invalid. Rescan the camera.",
        ),
        _ => t(
            lang,
            "无法完成读写，请检查连接后重试",
            "Check the connection and try again.",
        ),
    }
    .into()
}

impl PrismantaStudio {
    fn would_downgrade(&self) -> bool {
        prismanta_update::would_downgrade(
            self.loader.as_ref().and_then(|image| image.version()),
            self.card_firmware.as_ref(),
        )
    }

    fn first_install(&self) -> bool {
        self.state.screen == StudioScreen::Install
            && !self.updating_firmware()
            && !matches!(self.card_firmware, Some(CardFirmware::ActivationRequired))
    }

    fn updating_firmware(&self) -> bool {
        self.state.screen == StudioScreen::Install
            && self
                .card_firmware
                .as_ref()
                .is_some_and(CardFirmware::is_update)
            && !matches!(
                self.storage,
                StoragePhase::Fn4 | StoragePhase::Connection | StoragePhase::Progress
            )
    }

    pub(crate) fn close_storage(&mut self) {
        self.storage_watch = None;
        self.storage = StoragePhase::Idle;
        self.reader_volume = None;
        self.loader = None;
        self.state.clear_sync_feedback();
    }

    pub(crate) fn sync_usb_resources(&mut self, cx: &mut Context<Self>) {
        if self.storage.active() || self.syncing_card {
            return;
        }
        self.watch_storage(cx);
    }

    pub(crate) fn watch_storage(&mut self, cx: &mut Context<Self>) {
        #[cfg(feature = "snapshots")]
        if self.is_snapshot {
            return;
        }
        if self.syncing_card {
            return;
        }
        self.storage = StoragePhase::Waiting;
        self.reader_volume = None;
        self.last_boot = None;
        self.card_firmware = None;
        self.sd_scan = None;
        self.state.sd_card = None;
        self.auto_volume = None;
        self.loader = None;
        self.state.clear_sync_feedback();
        self.monitor_storage(None, cx);
        cx.notify();
    }

    fn choose_update_card(&mut self, cx: &mut Context<Self>) {
        if !matches!(self.storage, StoragePhase::Waiting) || self.syncing_card {
            return;
        }
        let rx = cx.prompt_for_paths(PathPromptOptions {
            files: false,
            directories: true,
            multiple: false,
            prompt: Some(
                t(
                    self.state.lang,
                    "选择读卡器中 SD 卡的根目录",
                    "Choose the SD card root in the reader",
                )
                .into(),
            ),
        });
        cx.spawn(async move |view,cx|{
            let Ok(Ok(Some(paths)))=rx.await else{return};
            let Some(path)=paths.into_iter().next() else{return};
            let selected=cx.background_executor().spawn(async move {CameraVolume::from_reader(&path)}).await;
            let _=view.update(cx,|this,cx|{
                if !matches!(this.storage,StoragePhase::Waiting) || this.syncing_card || this.state.screen!=StudioScreen::Install{return}
                this.storage_watch=None;
                match selected {
                    Ok(volume)=>{
                        this.state.clear_sync_feedback();
                        this.reader_volume=Some(volume);
                        this.monitor_storage(None,cx);
                    }
                    Err(_)=>{
                        this.storage=StoragePhase::Failed(None);
                        this.state.set_sync_feedback(t(this.state.lang,
                            "请选择已激活新版固件的 SD 卡根目录。首次安装或从旧版升级请通过 USB 连接相机。",
                            "Choose the root of a card activated with the new firmware. Use camera USB for first setup or migration.").into(),true);
                    }
                }
                cx.notify();
            });
        }).detach();
    }

    fn monitor_storage(
        &mut self,
        mut reload: Option<(CameraVolume, Box<CardVersion>)>,
        cx: &mut Context<Self>,
    ) {
        let reader = self.reader_volume.clone();
        self.storage_watch = Some(cx.spawn(async move |view, cx| {
            loop {
                let selected=reader.clone();
                let scan = cx.background_executor().spawn(async move {
                    if let Some(v)=selected {
                        v.verify_writable()?;
                        Ok(Some(v))
                    }else{camera_volume::detect()}
                }).await;
                let Ok(next) = view.update(cx, |this, cx| {
                    if !this.storage.active() || this.syncing_card || this.storage.step() > 1 {
                        return None;
                    }
                    // A veto must never restart the installation or retarget a retry.
                    if this.storage.eject_blocked() && !matches!(scan, Ok(None)) {
                        return Some(None);
                    }
                    let lang = this.state.lang;
                    let error = match scan {
                        Ok(Some(v)) if v.read_only => t(lang, "机内 SD 卡为只读状态", "Camera storage is read-only").to_string(),
                        Ok(Some(v)) if this.storage.volume() == Some(&v) => return Some(None),
                        Ok(Some(v)) => {
                            // Remove the previous confirmation before a potentially slow card read.
                            this.storage = StoragePhase::Waiting;
                            this.card_firmware = None;
                            this.state.clear_sync_feedback();
                            cx.notify();
                            this.loader = None;
                            return Some(Some((v, this.state.clone(), this.state.screen == StudioScreen::Install)));
                        }
                        Ok(None) => {
                            let was_connected = this.storage.volume().is_some();
                            let update = this.updating_firmware();
                            let keep_error = this.storage.disconnect(update);
                            if matches!(this.storage, StoragePhase::Waiting) {
                                this.card_firmware = None;
                            }
                            if !keep_error && this.state.sync_feedback.is_some() {
                                this.state.clear_sync_feedback();
                                cx.notify();
                            } else if was_connected {
                                cx.notify();
                            }
                            if matches!(this.storage, StoragePhase::Idle | StoragePhase::Fn4 | StoragePhase::LoadUpdate) {
                                return None;
                            }
                            return Some(None);
                        }
                        Err(_) if reader.is_some()=>t(lang,"无法访问所选 SD 卡，请重新选择。","Cannot access the selected SD card. Select it again.").to_owned(),
                        Err(e) => storage_error(lang, &e),
                    };
                    if this.storage.volume().is_some() || this.state.sync_feedback.as_ref() != Some(&error) {
                        this.storage = StoragePhase::Waiting;
                        this.state.set_sync_feedback(error, true);
                        cx.notify();
                    }
                    Some(None)
                }) else { break };
                let Some(job) = next else { break };
                let choice = reload.take();
                if let Some((volume, mut state, installing)) = job {
                    let failed = volume.clone();
                    let result = cx.background_executor().spawn(async move {
                        let version = choice.filter(|(v, _)| v == &volume).map(|(_, version)| version);
                        let mut plan = state.prepare_usb(volume.io_root(), version.as_deref())?;
                        let loader = if installing {
                            prismanta_update::preferred_loader().ok().filter(LoaderImage::supports_library).map(Arc::new)
                        } else {None};
                        if !installing {
                            LoaderImage::check_library_target(volume.io_root(), None)?;
                        }
                        let card_firmware = installing.then(|| CardFirmware::inspect(volume.io_root()));
                        if volume.is_reader() && !card_firmware.as_ref().is_some_and(CardFirmware::is_update) {
                            return Err(io::ErrorKind::InvalidData.into());
                        }
                        if let (Ok(plan), Some(firmware)) = (&mut plan, &card_firmware)
                            && (firmware.is_update() || matches!(firmware,CardFirmware::ActivationRequired))
                        {
                            plan.prepare_update(volume.io_root(), &state)?;
                        }
                        volume.verify_writable()?;
                        Ok::<_, io::Error>((volume, state, plan, loader, card_firmware))
                    }).await;
                    let keep = view.update(cx, |this, cx| {
                        if !this.storage.active() || this.syncing_card {
                            return false;
                        }
                        match result {
                            Ok((volume, state, Ok(plan), loader, card_firmware)) => {
                                this.loader = loader;
                                this.card_firmware = card_firmware;
                                let retain_editor = !installing && state.has_edits();
                                this.state.adopt_card(state);
                                if !retain_editor {
                                    this.card_loaded(cx);
                                }
                                this.storage = StoragePhase::Ready(volume, Arc::new(plan));
                            }
                            Ok((volume, _, Err(version), _, _)) => {
                                this.storage = StoragePhase::Conflict(volume, Box::new(version));
                                this.state.set_sync_feedback(t(this.state.lang,
                                    "机内配置与桌面修改冲突。重新读取将放弃本地槽位和偏好修改。",
                                    "Camera settings differ. Reloading discards local slot and preference changes.").into(), true);
                            }
                            Err(e) => {
                                this.state.set_sync_feedback(storage_error(this.state.lang, &e), true);
                                this.storage = StoragePhase::Failed(Some(failed));
                            }
                        }
                        cx.notify();
                        true
                    });
                    if !matches!(keep, Ok(true)) { break; }
                }
                cx.background_executor().timer(Duration::from_millis(1250)).await;
            }
        }));
    }

    fn select_loader(&mut self, cx: &mut Context<Self>) {
        let StoragePhase::Ready(_, current) = &self.storage else {
            return;
        };
        let current = current.clone();
        let rx = cx.prompt_for_paths(PathPromptOptions {
            files: true,
            directories: false,
            multiple: false,
            prompt: Some(t(self.state.lang, "选择 G100DLDR.BIN", "Select G100DLDR.BIN").into()),
        });
        cx.spawn(async move |view, cx| {
            let Ok(Ok(Some(paths))) = rx.await else {
                return;
            };
            let Some(path) = paths.into_iter().next() else {
                return;
            };
            let loader = cx
                .background_executor()
                .spawn(async move { LoaderImage::read(&path) })
                .await;
            let _ = view.update(cx, |this, cx| {
                if matches!(&this.storage,StoragePhase::Ready(_,plan) if Arc::ptr_eq(plan,&current))
                {
                    match loader {
                        Ok(image) if image.supports_library() && image.version().is_some() => {
                            this.loader = Some(Arc::new(image));
                            this.state.clear_sync_feedback();
                        }
                        _ => this.state.set_sync_feedback(
                            t(
                                this.state.lang,
                                "无法读取有效的 G100D 固件，请重新选择",
                                "Choose a valid G100D firmware file.",
                            )
                            .into(),
                            true,
                        ),
                    }
                    cx.notify();
                }
            });
        })
        .detach();
    }

    fn confirm_storage(&mut self, confirmed: &Arc<SyncPlan>, cx: &mut Context<Self>) {
        let StoragePhase::Ready(volume, plan) = &self.storage else {
            return;
        };
        if self.syncing_card {
            return;
        }
        if !Arc::ptr_eq(confirmed, plan) {
            self.state.set_sync_feedback(
                t(
                    self.state.lang,
                    "配置已更改，请重新确认。",
                    "Settings changed. Confirm again.",
                )
                .into(),
                true,
            );
            cx.notify();
            return;
        }
        let install = match self.state.screen {
            StudioScreen::Install => {
                let Some(image) = self.loader.clone() else {
                    return;
                };
                if self.would_downgrade() {
                    return;
                }
                Some(FirmwareWrite {
                    image,
                    backup: self.state.prefs.backup_before_sync,
                })
            }
            StudioScreen::Home
            | StudioScreen::Films
            | StudioScreen::Luts
            | StudioScreen::Firmware => None,
            StudioScreen::Welcome => return,
        };
        let volume = volume.clone();
        let mut plan = plan.clone();
        let installing = install.is_some();
        let selection = if installing && self.first_install() {
            Arc::make_mut(&mut plan).prepare_first_install(&self.state);
            plan.can_choose_library(&self.state)
                .then(|| plan.items.clone())
        } else {
            None
        };
        let target = volume.clone();
        self.storage_watch = None;
        self.state.clear_sync_feedback();
        self.storage = StoragePhase::Writing(
            volume.clone(),
            WriteProgress::Library(LibraryProgress::Writing(0), plan.items.len()),
        );
        self.syncing_card = true;
        cx.notify();
        cx.spawn(async move |view, cx| {
            let (tx, rx) = async_channel::unbounded();
            let commit = cx.background_executor().spawn(async move {
                let result = plan.commit_reporting(
                    volume.io_root(),
                    install,
                    || volume.verify_writable(),
                    |p| {
                        let _ = tx.try_send(p);
                    },
                );
                drop(tx);
                result
            });
            while let Ok(mut progress) = rx.recv().await {
                while let Ok(newer) = rx.try_recv() {
                    progress = newer;
                }
                let _ = view.update(cx, |this, cx| {
                    if let StoragePhase::Writing(_, current) = &mut this.storage {
                        *current = progress;
                        cx.notify();
                    }
                });
            }
            let result = commit.await;
            let _ = view.update(cx, |this, cx| {
                this.syncing_card = false;
                let saved = result.and_then(|commit| {
                    if let Some(items) = &selection {
                        this.state.apply_install_selection(&commit.layout, items);
                    }
                    this.state
                        .accept_sync(&target.root, commit.layout, commit.version);
                    this.state.slots_dirty = false;
                    this.state.luts_dirty = false;
                    this.save_prefs(cx);
                    commit.firmware
                });
                let (phase, error) = StoragePhase::after_write(target.clone(), installing, saved);
                this.storage = phase;
                if matches!(this.storage, StoragePhase::Done(_)) {
                    this.auto_volume = Some(target.clone());
                }
                if matches!(this.storage, StoragePhase::Ejecting) {
                    if target.is_reader() {
                        this.storage = StoragePhase::LoadUpdate;
                        cx.notify();
                        return;
                    }
                    this.eject_camera(target, cx);
                    return;
                }
                if let Some(e) = error {
                    this.state
                        .set_sync_feedback(storage_error(this.state.lang, &e), true);
                }
                this.monitor_storage(None, cx);
                cx.notify();
            });
        })
        .detach();
    }

    fn eject_camera(&mut self, volume: CameraVolume, cx: &mut Context<Self>) {
        let just_written = matches!(self.storage, StoragePhase::Ejecting);
        self.storage_watch = None;
        self.storage = StoragePhase::Ejecting;
        self.syncing_card = true;
        self.state.clear_sync_feedback();
        cx.notify();
        cx.spawn(async move |view, cx| {
            // Give Windows time to release handles after the write. A manual
            // retry has already waited on the user and can start immediately.
            if just_written {
                cx.background_executor().timer(Duration::from_secs(1)).await;
            }
            let (volume, result) = cx
                .background_executor()
                .spawn(async move {
                    let result = volume.eject();
                    if let Err(error) = &result {
                        UsbLog::beside_executable().record(format_args!("Eject failed: {error}"));
                    }
                    (volume, result)
                })
                .await;
            let _ = view.update(cx, |this, cx| {
                this.syncing_card = false;
                let update = this.updating_firmware();
                this.storage.finish_eject(volume, result, update);
                if this.storage.eject_blocked() {
                    this.monitor_storage(None, cx);
                }
                cx.notify();
            });
        })
        .detach();
    }
}

#[cfg(test)]
mod tests {
    use super::{Arc, StoragePhase, SyncPlan};
    use prismanta_lut::library;

    #[test]
    fn language_notice_only_for_mismatched_menus() {
        use super::{OsdLanguage, UiLang, language_notice};
        assert_eq!(language_notice(UiLang::En, OsdLanguage::English), None);
        assert_eq!(language_notice(UiLang::Zh, OsdLanguage::Chinese), None);
        assert!(
            language_notice(UiLang::En, OsdLanguage::Chinese)
                .is_some_and(|s| s.contains("Simplified Chinese"))
        );
        assert!(
            language_notice(UiLang::Zh, OsdLanguage::English).is_some_and(|s| s.contains("英语"))
        );
    }

    #[test]
    fn unplug_invalidates_confirmation_and_success_but_keeps_write_errors() {
        let plan = Arc::new(SyncPlan {
            items: Arc::default(),
            layout: library::Layout::default(),
            version: library::CardVersion::default(),
        });
        for mut phase in [
            StoragePhase::Ready(7, plan),
            StoragePhase::Conflict(7, Box::default()),
        ] {
            assert_eq!(phase.volume(), Some(&7));
            assert!(!phase.disconnect(false));
            assert!(matches!(phase, StoragePhase::Waiting));
        }
        let mut failed = StoragePhase::Failed(Some(7));
        assert!(failed.disconnect(false) && failed.disconnect(false));
        assert_eq!(failed.volume(), None);
        assert!(matches!(failed, StoragePhase::Failed(None)));
        let mut verified = StoragePhase::EjectBlocked(7);
        assert!(!verified.disconnect(false));
        assert!(matches!(verified, StoragePhase::Fn4));
        assert_eq!(verified.volume(), None);
        let mut sync = StoragePhase::Done(7);
        assert!(!sync.disconnect(false));
        assert!(matches!(sync, StoragePhase::Idle));
    }

    #[test]
    fn installation_steps_follow_the_verified_write() {
        let steps = [
            StoragePhase::Waiting,
            StoragePhase::Writing(1, super::WriteProgress::Firmware),
            StoragePhase::Ejecting,
            StoragePhase::Ejected,
            StoragePhase::Connection,
            StoragePhase::Progress,
        ];
        assert_eq!(steps.map(|s| s.step()), [0, 1, 1, 2, 3, 4]);
        assert_eq!(StoragePhase::EjectBlocked(1).step(), 1);
    }

    #[test]
    fn empty_groups_are_hidden() {
        use super::{UiLang, resource_summary};
        assert_eq!(
            resource_summary(UiLang::Zh, 4, 0, 0),
            "4 款胶片  ·  机身偏好"
        );
        assert_eq!(resource_summary(UiLang::En, 0, 0, 0), "Preferences");
        assert_eq!(
            resource_summary(UiLang::En, 1, 2, 1),
            "1 film  ·  2 LUTs  ·  1 quick LUT  ·  Preferences"
        );
    }

    #[test]
    fn only_verified_installations_eject_and_a_veto_keeps_the_verified_target() {
        let (sync, _) = StoragePhase::after_write(7, false, Ok(()));
        assert!(matches!(sync, StoragePhase::Done(7)));
        let (failed, error) =
            StoragePhase::after_write(7, true, Err(std::io::ErrorKind::InvalidData.into()));
        assert!(error.is_some() && matches!(failed, StoragePhase::Failed(Some(7))));
        let (mut state, _) = StoragePhase::after_write(7, true, Ok(()));
        assert!(matches!(state, StoragePhase::Ejecting));
        state.finish_eject(7, Err(std::io::ErrorKind::PermissionDenied.into()), false);
        assert!(state.eject_blocked());
        assert_eq!(state.volume(), Some(&7));
        state.finish_eject(8, Ok(()), false);
        assert_eq!(state.volume(), Some(&7));
        state = StoragePhase::Ejecting;
        state.finish_eject(7, Ok(()), false);
        assert!(matches!(state, StoragePhase::Ejected));
    }

    #[test]
    fn update_ends_at_load_step_after_eject_or_manual_removal() {
        let (mut phase, _) = StoragePhase::after_write(7, true, Ok(()));
        phase.finish_eject(7, Ok(()), true);
        assert!(matches!(phase, StoragePhase::LoadUpdate));
        let mut phase = StoragePhase::Ejecting;
        phase.finish_eject(7, Err(std::io::ErrorKind::PermissionDenied.into()), true);
        assert!(phase.eject_blocked());
        assert!(!phase.disconnect(true));
        assert!(matches!(phase, StoragePhase::LoadUpdate));
        let (mut failed, _) =
            StoragePhase::after_write(7, true, Err(std::io::ErrorKind::NotConnected.into()));
        assert!(failed.disconnect(true));
        assert!(matches!(failed, StoragePhase::Failed(None)));
    }
}

pub(crate) fn library_options(
    lang: UiLang,
    current: InstallSelection,
    set: impl Fn(&mut PrismantaStudio, InstallSelection) + Copy + 'static,
    cx: &mut Context<PrismantaStudio>,
) -> Div {
    use prismanta_lut::{
        catalog,
        library::{LutSelection, SLOT_COUNT},
    };
    let mut films = h_flex()
        .items_center()
        .gap_2()
        .child(div().w(px(86.)).child(t(lang, "胶片模拟", "Films")));
    for (index, all) in [false, true].into_iter().enumerate() {
        let label = if all {
            t(lang, "全部", "All")
        } else {
            t(lang, "精选", "Featured")
        };
        let count = if all {
            SLOT_COUNT
        } else {
            catalog::FEATURED.len()
        };
        films = films.child(
            Button::new(("install-films", index))
                .small()
                .outline()
                .when(current.all_films == all, |b| b.primary())
                .label(format!("{label}  {count}"))
                .on_click(cx.listener(move |this, _, _, cx| {
                    set(
                        this,
                        InstallSelection {
                            all_films: all,
                            ..current
                        },
                    );
                    cx.notify();
                })),
        );
    }
    let mut luts = h_flex()
        .items_center()
        .gap_2()
        .child(div().w(px(86.)).child(t(lang, "内置 LUT", "Built-in LUTs")));
    for (index, choice) in [
        LutSelection::Featured,
        LutSelection::All,
        LutSelection::None,
    ]
    .into_iter()
    .enumerate()
    {
        let label = match choice {
            LutSelection::Featured => format!(
                "{}  {}",
                t(lang, "精选", "Featured"),
                catalog::FEATURED_LUTS
            ),
            LutSelection::All => format!("{}  {}", t(lang, "全部", "All"), catalog::LUTS.len()),
            LutSelection::None => t(lang, "不安装", "None").into(),
        };
        luts = luts.child(
            Button::new(("install-luts", index))
                .small()
                .outline()
                .when(current.luts == choice, |b| b.primary())
                .label(label)
                .on_click(cx.listener(move |this, _, _, cx| {
                    set(
                        this,
                        InstallSelection {
                            luts: choice,
                            ..current
                        },
                    );
                    cx.notify();
                })),
        );
    }
    v_flex().gap_2().text_sm().child(films).child(luts)
}

fn resource_summary(lang: UiLang, films: usize, luts: usize, quick: usize) -> String {
    let mut groups = Vec::new();
    for (count, zh, en) in [
        (films, "款胶片", "film"),
        (luts, "条 LUT", "LUT"),
        (quick, "个快捷 LUT", "quick LUT"),
    ] {
        if count > 0 {
            groups.push(match lang {
                UiLang::Zh => format!("{count} {zh}"),
                UiLang::En => format!("{count} {en}{}", if count == 1 { "" } else { "s" }),
            });
        }
    }
    groups.push(t(lang, "机身偏好", "Preferences").into());
    groups.join("  ·  ")
}

fn language_notice(lang: UiLang, camera: OsdLanguage) -> Option<&'static str> {
    match (lang, camera) {
        (UiLang::Zh, OsdLanguage::English) => Some("机身菜单将使用英语。"),
        (UiLang::En, OsdLanguage::Chinese) => {
            Some("The camera menu will be in Simplified Chinese.")
        }
        _ => None,
    }
}

fn summary(
    studio: &PrismantaStudio,
    name: String,
    p: StudioPalette,
    cx: &mut Context<PrismantaStudio>,
) -> Div {
    let blocked = studio.storage.eject_blocked();
    let done = blocked || matches!(studio.storage, StoragePhase::Done(_));
    let installing = studio.state.screen == StudioScreen::Install;
    let loader = studio.loader.as_deref();
    let ready = studio.storage.ready();
    let state = &studio.state;
    let lang = state.lang;
    let notice = if installing && ready {
        let camera = match &studio.storage {
            StoragePhase::Ready(_, plan)
                if !studio.first_install() || plan.version.layout.is_some() =>
            {
                OsdLanguage::from_wire(plan.layout.language)
            }
            #[cfg(feature = "snapshots")]
            StoragePhase::Preview(_) if studio.updating_firmware() => state.prefs.osd_language,
            _ => state.first_install_language(),
        };
        language_notice(lang, camera)
    } else {
        None
    };
    let choose = installing
        && ready
        && studio.first_install()
        && !matches!(&studio.storage,StoragePhase::Ready(_,plan) if !plan.can_choose_library(state));
    let films = state.slots.len();
    let (lut_count, quick) = match &studio.storage {
        StoragePhase::Ready(_, plan) => (
            plan.items.iter().filter(|r| !r.film).count(),
            plan.layout.quick_count(),
        ),
        #[cfg(feature = "snapshots")]
        StoragePhase::Preview(_) => (state.luts.len(), state.synced_lut_count()),
        _ => (0, 0),
    };
    let text = if done {
        if installing {
            t(
                lang,
                "固件与资源已写入机内 SD 卡并通过校验",
                "Firmware and library verified on the SD card.",
            )
        } else {
            t(lang, "资源已同步并通过校验", "Library synced and verified.")
        }
        .to_string()
    } else if matches!(
        studio.storage,
        StoragePhase::Failed(_) | StoragePhase::Conflict(..)
    ) {
        String::new()
    } else if studio.syncing_card {
        t(
            lang,
            "正在写入并校验，请保持连接…",
            "Saving and verifying. Keep the camera connected…",
        )
        .to_string()
    } else {
        resource_summary(lang, films, lut_count, quick)
    };
    v_flex()
        .w_full()
        .min_h(px(if installing { 226. } else { 154. }))
        .items_center()
        .justify_center()
        .gap_4()
        .child(
            Icon::new(if blocked {
                IconName::TriangleAlert
            } else if done {
                IconName::CircleCheck
            } else {
                IconName::Settings
            })
            .size(px(32.))
            .text_color(if done && !blocked { p.green } else { p.accent }),
        )
        .child(
            div()
                .text_lg()
                .font_weight(FontWeight::SEMIBOLD)
                .child(if studio.reader_volume.is_some(){format!("{}  ·  {name}",t(lang,"读卡器","Card reader"))}else{format!("DC-G100D  ·  {name}")}),
        )
        .when(installing && ready, |el| {
            if studio.storage.has_loader(loader) {
                let product = t(lang, "Prismanta 固件", "Prismanta firmware");
                let label = if studio.would_downgrade() {
                    t(lang, "机内固件版本较新，请先检查更新", "Newer firmware on card. Check for updates first.").into()
                } else {
                    match loader.and_then(LoaderImage::version) {
                        Some(version) => format!("{product} v{version}"),
                        None => product.to_string(),
                    }
                };
                let card = studio.card_firmware.as_ref().filter(|v| !matches!(v, CardFirmware::Missing));
                el.child(div().text_base().child(label))
                    .when_some(card, |el, v| el.child(div().text_sm().text_color(p.muted)
                        .child(super::super::version_label(lang, None, Some(v)))))
            } else {
                el.child(
                    Button::new("pick-loader")
                        .outline()
                        .label(t(lang, "选择 G100DLDR.BIN", "Select G100DLDR.BIN"))
                        .on_click(cx.listener(|this, _, _, cx| this.select_loader(cx))),
                )
            }
        })
        .when(choose, |el| el.child(library_options(
            lang, state.install_selection, |this, selection| this.state.install_selection = selection, cx
        )))
        .when(!choose && !text.is_empty(), |el| {
            el.child(div().text_sm().text_color(p.muted).child(text))
        })
        .when_some(notice, |el, message| {
            el.child(
                h_flex()
                    .items_center()
                    .gap_1()
                    .text_sm()
                    .child(message)
                    .child(
                        Button::new("camera-language-preferences")
                            .link()
                            .small()
                            .label(t(lang, "前往偏好修改", "Change in Preferences"))
                            .on_click(cx.listener(|this, _, _, cx| {
                                this.navigate_to(StudioScreen::Firmware, cx);
                            })),
                    ),
            )
        })
        .when(blocked, |el| {
            el.child(div().text_sm().child(t(
                lang,
                "未能自动弹出相机磁盘。请关闭正在使用该磁盘的程序后重试，或在 Windows 中手动安全弹出。",
                "Studio could not eject the camera drive. Close applications using the drive and retry, or safely eject it in Windows.",
            )))
        })
        .when(done && !installing, |el| {
            el.child(div().text_sm().text_color(p.muted).child(t(
                lang,
                "拔下 USB 线前，请先在电脑上安全弹出相机磁盘。",
                "Safely eject the camera drive before unplugging USB.",
            )))
        })
}

fn controls(studio: &PrismantaStudio, cx: &mut Context<PrismantaStudio>) -> Div {
    let lang = studio.state.lang;
    let install = studio.state.screen == StudioScreen::Install;
    let busy = studio.syncing_card
        || studio.usb_observation == Some(Observation::DriverInstalling)
        || studio.state.ram_activating
        || matches!(studio.storage, StoragePhase::Ejecting);
    let installed = studio
        .usb_progress
        .is_some_and(|p| p.state == ProgressState::Installed);
    if install && matches!(studio.storage, StoragePhase::LoadUpdate) {
        return h_flex()
            .w_full()
            .justify_between()
            .child(
                Button::new("repair-activation")
                    .ghost()
                    .small()
                    .label(t(
                        lang,
                        "重新激活（仅限重启后未加载）",
                        "Reactivate if firmware fails to load after restart",
                    ))
                    .on_click(cx.listener(|this, _, _, cx| {
                        if matches!(this.storage, StoragePhase::LoadUpdate) {
                            this.storage = StoragePhase::Fn4;
                            cx.notify();
                        }
                    })),
            )
            .child(
                Button::new("update-finish")
                    .primary()
                    .label(t(lang, "完成", "Finish"))
                    .on_click(
                        cx.listener(|this, _, _, cx| this.navigate_to(StudioScreen::Home, cx)),
                    ),
            );
    }
    if install && matches!(studio.storage, StoragePhase::Progress) && installed {
        return h_flex().w_full().justify_end().child(
            Button::new("install-finish")
                .primary()
                .label(t(lang, "完成", "Finish"))
                .on_click(cx.listener(|this, _, _, cx| this.navigate_to(StudioScreen::Home, cx))),
        );
    }
    let mut controls = h_flex().items_center().w_full().justify_between().child(
        Button::new("storage-exit")
            .ghost()
            .small()
            .disabled(busy)
            .when(install, |button| {
                button.icon(Icon::new(IconName::ChevronLeft))
            })
            .label(if install {
                t(lang, "退出向导", "Exit setup")
            } else if matches!(studio.storage, StoragePhase::Done(_)) {
                t(lang, "完成", "Done")
            } else {
                t(lang, "取消", "Cancel")
            })
            .on_click(cx.listener(move |this, _, _, cx| {
                if install {
                    this.navigate_to(this.wizard_return, cx);
                } else if !this.syncing_card {
                    let done = matches!(this.storage, StoragePhase::Done(_));
                    this.close_storage();
                    if !done || this.state.screen == StudioScreen::Home {
                        this.start_sd_scan(false, cx);
                    }
                    cx.notify();
                }
            })),
    );
    if install
        && matches!(studio.storage, StoragePhase::Waiting)
        && !studio.state.sync_feedback_is_error
        && studio.reader_volume.is_none()
    {
        controls = controls.child(
            Button::new("reader-update")
                .outline()
                .small()
                .label(t(lang, "通过读卡器更新", "Update via card reader"))
                .on_click(cx.listener(|this, _, _, cx| this.choose_update_card(cx))),
        );
    } else if let Some(stage) = write_progress(&studio.storage) {
        controls = controls.child(
            Button::new("storage-busy")
                .primary()
                .loading(true)
                .disabled(true)
                .label(match stage {
                    WriteProgress::Library(LibraryProgress::Verifying(_), _) => {
                        t(lang, "正在校验", "Verifying")
                    }
                    _ => t(lang, "正在写入", "Writing"),
                }),
        );
    } else if let StoragePhase::Conflict(volume, version) = &studio.storage {
        let choice = (volume.clone(), version.clone());
        controls = controls.child(
            Button::new("storage-reload")
                .outline()
                .label(t(lang, "放弃修改并读取相机", "Discard edits and reload"))
                .on_click(cx.listener(move |this, _, _, cx| {
                    if let StoragePhase::Conflict(v, version) = &this.storage
                        && v == &choice.0
                        && version == &choice.1
                    {
                        this.storage = StoragePhase::Waiting;
                        this.state.clear_sync_feedback();
                        this.monitor_storage(Some(choice.clone()), cx);
                        cx.notify();
                    }
                })),
        );
    } else if studio.storage.eject_blocked() {
        controls = controls.child(
            Button::new("retry-eject")
                .primary()
                .disabled(busy)
                .label(t(lang, "重试弹出", "Retry eject"))
                .on_click(cx.listener(|this, _, _, cx| {
                    if let StoragePhase::EjectBlocked(volume) = &this.storage
                        && !this.syncing_card
                    {
                        this.eject_camera(volume.clone(), cx);
                    }
                })),
        );
    } else if matches!(studio.storage, StoragePhase::Failed(_))
        || (matches!(studio.storage, StoragePhase::Waiting) && studio.state.sync_feedback_is_error)
    {
        controls = controls.child(
            Button::new("storage-retry")
                .outline()
                .label(t(lang, "重新识别", "Rescan"))
                .on_click(cx.listener(|this, _, _, cx| this.watch_storage(cx))),
        );
    } else if matches!(studio.storage, StoragePhase::Fn4 | StoragePhase::Ejected) {
        controls = controls.child(
            Button::new("fn4-confirm")
                .primary()
                .label(t(lang, "下一步", "Next"))
                .on_click(cx.listener(|this, _, _, cx| {
                    if matches!(this.storage, StoragePhase::Fn4 | StoragePhase::Ejected) {
                        this.storage = StoragePhase::Connection;
                        this.start_service_check(cx);
                        cx.notify();
                    }
                })),
        );
    } else if matches!(
        studio.storage,
        StoragePhase::Connection | StoragePhase::Progress
    ) {
        let checking = studio.usb_watch_stop.is_some();
        let back = Button::new("install-back")
            .outline()
            .disabled(busy)
            .label(t(lang, "上一步", "Back"))
            .on_click(cx.listener(|this, _, _, cx| {
                if this.state.ram_activating
                    || this.usb_observation == Some(Observation::DriverInstalling)
                {
                    return;
                }
                match this.storage {
                    StoragePhase::Connection => this.storage = StoragePhase::Fn4,
                    StoragePhase::Progress => this.storage = StoragePhase::Connection,
                    _ => return,
                }
                this.stop_service_check();
                this.state.clear_sync_feedback();
                cx.notify();
            }));
        let mut actions = h_flex().gap_2().items_center();
        if matches!(studio.storage, StoragePhase::Progress) && studio.state.sync_feedback_is_error {
            actions = actions.child(
                Button::new("retry-service")
                    .primary()
                    .label(t(lang, "重新检测工程模式", "Check service mode again"))
                    .on_click(cx.listener(|this, _, _, cx| {
                        if matches!(this.storage, StoragePhase::Progress)
                            && this.state.sync_feedback_is_error
                            && !this.state.ram_activating
                        {
                            this.storage = StoragePhase::Connection;
                            this.start_service_check(cx);
                        }
                    })),
            );
        } else if matches!(studio.storage, StoragePhase::Progress) {
            let resume = studio.usb_progress.is_some();
            actions = actions.child(back);
            actions = actions.child(
                Button::new("fw-ram-activate")
                    .primary()
                    .disabled(busy || checking)
                    .loading(busy)
                    .label(if busy {
                        t(lang, "正在安装…", "Installing…")
                    } else if resume {
                        t(lang, "继续安装", "Resume setup")
                    } else {
                        t(lang, "完成安装", "Finish installation")
                    })
                    .on_click(cx.listener(|this, _, _, cx| this.perform_activate_ram_usb(cx))),
            );
        } else if studio.usb_observation == Some(Observation::DriverRequired)
            && !crate::USB_HELPER.is_empty()
        {
            actions = actions
                .child(back)
                .child(
                    Button::new("driver-recheck")
                        .outline()
                        .label(t(lang, "重新检测", "Check again"))
                        .on_click(cx.listener(|this, _, _, cx| this.start_service_check(cx))),
                )
                .child(
                    Button::new("install-winusb")
                        .primary()
                        .label(t(lang, "安装 USB 驱动", "Install USB driver"))
                        .on_click(cx.listener(|this, _, _, cx| this.check_service(true, cx))),
                );
        } else if !checking {
            actions = actions.child(back).child(
                Button::new("check-service")
                    .primary()
                    .label(if studio.usb_observation.is_some() {
                        t(lang, "重试", "Try again")
                    } else if studio.usb_progress.is_some() || studio.state.sync_feedback_is_error {
                        t(lang, "我已重新连接", "I’ve reconnected")
                    } else {
                        t(lang, "重新检测", "Check again")
                    })
                    .on_click(cx.listener(|this, _, _, cx| this.start_service_check(cx))),
            );
        } else {
            actions = actions.child(back);
        }
        controls = controls.child(actions);
    } else if studio.storage.ready() {
        let confirmed = match &studio.storage {
            StoragePhase::Ready(_, plan) => Some(plan.clone()),
            _ => None,
        };
        controls = controls.child(
            Button::new("storage-confirm")
                .primary()
                .disabled(
                    install
                        && (!studio.storage.has_loader(studio.loader.as_deref())
                            || studio.would_downgrade()),
                )
                .label(if studio.updating_firmware() {
                    t(lang, "更新固件和资源", "Update firmware and library")
                } else if install {
                    t(lang, "写入固件和资源", "Write firmware and library")
                } else {
                    t(lang, "确认应用", "Apply changes")
                })
                .when_some(confirmed, |button, plan| {
                    button.on_click(
                        cx.listener(move |this, _, _, cx| this.confirm_storage(&plan, cx)),
                    )
                }),
        );
    }
    controls.h(px(32.))
}

fn write_progress<V>(phase: &StoragePhase<V>) -> Option<WriteProgress> {
    match phase {
        StoragePhase::Writing(_, stage) => Some(*stage),
        #[cfg(feature = "snapshots")]
        StoragePhase::PreviewWrite(stage) => Some(*stage),
        _ => None,
    }
}

fn write_pane(stage: WriteProgress, lang: UiLang, p: StudioPalette) -> Div {
    use gpui_kit::component::progress::Progress;
    let bar = Progress::new("storage-progress");
    let (label, bar) = match stage {
        WriteProgress::Library(file, total) => {
            let (verb, done) = match file {
                LibraryProgress::Writing(n) => (t(lang, "正在同步资源", "Syncing library"), n),
                LibraryProgress::Verifying(n) => (t(lang, "正在回读校验", "Verifying library"), n),
            };
            (
                format!("{verb}  {done} / {total}"),
                bar.value(done as f32 * 100. / total.max(1) as f32),
            )
        }
        WriteProgress::Firmware => (
            t(lang, "正在写入并校验固件", "Writing and verifying firmware").to_owned(),
            bar.loading(true),
        ),
    };
    v_flex()
        .w_full()
        .min_h(px(226.))
        .items_center()
        .justify_center()
        .gap_4()
        .child(
            div()
                .text_lg()
                .font_weight(FontWeight::SEMIBOLD)
                .child(label),
        )
        .child(div().w(px(320.)).child(bar))
        .child(div().text_sm().text_color(p.muted).child(t(
            lang,
            "请保持相机开机，勿断开 USB 连接。",
            "Keep the camera on and connected.",
        )))
}

fn storage_pane(
    studio: &PrismantaStudio,
    p: StudioPalette,
    cx: &mut Context<PrismantaStudio>,
) -> Div {
    let lang = studio.state.lang;
    let problem = studio.state.sync_feedback_is_error;
    if let Some(stage) = write_progress(&studio.storage) {
        return write_pane(stage, lang, p);
    }
    let pane = match &studio.storage {
        #[cfg(feature = "snapshots")]
        StoragePhase::Preview(_) => summary(studio, "LUMIX".into(), p, cx),
        phase if phase.volume().is_some() => {
            summary(studio, phase.volume().unwrap().display_name(), p, cx)
        }
        _ if studio.state.screen != StudioScreen::Install => div().text_sm().child(t(
            lang,
            "请连接相机并选择 PC (Storage)",
            "Connect the camera and select PC (Storage).",
        )),
        _ => connect(lang, p, problem),
    };
    v_flex().w_full().gap_3().child(pane).when(problem, |el| {
        el.child(
            div()
                .text_sm()
                .text_color(rgb(0xdb5252))
                .child(studio.state.sync_feedback.clone().unwrap_or_default()),
        )
    })
}

pub(crate) fn sync_panel(studio: &PrismantaStudio, cx: &mut Context<PrismantaStudio>) -> Div {
    let p = StudioPalette::for_mode(cx.theme().mode.is_dark());
    panel(p)
        .p_4()
        .gap_2()
        .child(storage_pane(studio, p, cx))
        .child(controls(studio, cx))
}

pub(crate) fn render(
    studio: &PrismantaStudio,
    cx: &mut Context<PrismantaStudio>,
) -> impl IntoElement {
    let p = StudioPalette::for_mode(cx.theme().mode.is_dark());
    let lang = studio.state.lang;
    let labels = [
        if studio.reader_volume.is_some() {
            t(lang, "选择 SD 卡", "Select card")
        } else {
            t(lang, "连接相机", "Connect")
        },
        t(lang, "写入固件", "Write firmware"),
        t(lang, "确认 Fn4", "Check Fn4"),
        t(lang, "工程模式", "Service mode"),
        t(lang, "完成安装", "Finish setup"),
    ];
    let step = studio.storage.step();
    let updating = studio.updating_firmware();
    let pane = match studio.storage {
        StoragePhase::LoadUpdate => super::completed_page(studio, p, true).into_any_element(),
        StoragePhase::Ejecting => v_flex()
            .min_h(px(226.))
            .items_center()
            .justify_center()
            .gap_4()
            .child(
                Icon::new(IconName::CircleCheck)
                    .size(px(32.))
                    .text_color(p.green),
            )
            .child(div().text_lg().font_weight(FontWeight::SEMIBOLD).child(t(
                lang,
                "固件与资源已通过校验",
                "Firmware and library verified",
            )))
            .child(div().text_sm().text_color(p.muted).child(t(
                lang,
                "正在安全弹出相机磁盘，请保持连接…",
                "Ejecting the camera drive. Keep USB connected…",
            )))
            .into_any_element(),
        StoragePhase::Fn4 | StoragePhase::Ejected => {
            fn4::page(lang, p, matches!(studio.storage, StoragePhase::Ejected)).into_any_element()
        }
        StoragePhase::Connection => connection_page(studio, p).into_any_element(),
        StoragePhase::Progress => progress_page(studio, p).into_any_element(),
        _ => storage_pane(studio, p, cx).into_any_element(),
    };
    let content = v_flex()
        .w_full()
        .max_w(px(820.))
        .items_center()
        .gap_5()
        .child(
            v_flex()
                .gap_1()
                .items_center()
                .child(
                    div()
                        .text_2xl()
                        .font_weight(FontWeight::SEMIBOLD)
                        .child(if updating {
                            t(lang, "更新 Prismanta 固件", "Update Prismanta firmware")
                        } else {
                            lang.install_firmware()
                        }),
                )
                .child(
                    div()
                        .text_sm()
                        .text_color(p.muted)
                        .child(studio.state.camera_display_name()),
                ),
        )
        .child(if updating || step == 0 {
            stepper(
                step,
                p,
                [
                    labels[0],
                    labels[1],
                    if updating {
                        t(lang, "加载固件", "Load firmware")
                    } else {
                        labels[4]
                    },
                ],
            )
        } else {
            let current = if matches!(studio.storage, StoragePhase::Progress)
                && studio
                    .usb_progress
                    .is_some_and(|item| item.state == ProgressState::Installed)
            {
                labels.len()
            } else {
                step
            };
            stepper(current, p, labels)
        })
        .child(panel(p).p_5().gap_3().child(pane))
        .child(controls(studio, cx));
    div()
        .id("usb-storage-scroll")
        .size_full()
        .bg(p.bg)
        .overflow_y_scroll()
        .child(
            v_flex()
                .w_full()
                .min_h_full()
                .items_center()
                .justify_center()
                .px_8()
                .py_5()
                .child(content),
        )
}
