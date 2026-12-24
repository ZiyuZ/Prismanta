use super::{connection_page, fn4, panel, progress_page, stepper};
use crate::{
    PrismantaStudio,
    i18n::{UiLang, t},
    palette::StudioPalette,
    state::{FirmwareWrite, StudioScreen, SyncPlan},
};
use gpui_kit::component::{
    ActiveTheme, Disableable, Icon, IconName, Sizable,
    button::{Button, ButtonVariants},
    h_flex, v_flex,
};
use gpui_kit::prelude::FluentBuilder;
use gpui_kit::*;
use prismanta_flash::camera_volume::{self, CameraVolume};
use prismanta_flash::{LOADER_FILENAME, install::LoaderImage, usb_watch::ProgressState};
use prismanta_lut::library::CardVersion;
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
            "用 USB 线连接相机和电脑，打开相机电源。",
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
    Writing(V),
    Done(V),
    Fn4,
    Connection,
    Progress,
    #[cfg(feature = "snapshots")]
    Preview(bool),
}

impl<V> StoragePhase<V> {
    pub(crate) fn active(&self) -> bool {
        !matches!(self, Self::Idle)
    }

    fn step(&self) -> usize {
        match self {
            Self::Idle | Self::Waiting | Self::Failed(None) => 0,
            Self::Ready(..) | Self::Writing(_) | Self::Conflict(..) | Self::Failed(Some(_)) => 1,
            Self::Done(_) => 2,
            Self::Fn4 => 3,
            Self::Connection => 4,
            Self::Progress => 5,
            #[cfg(feature = "snapshots")]
            Self::Preview(done) => {
                if *done {
                    2
                } else {
                    1
                }
            }
        }
    }

    fn ready_size(&self, loader: Option<&LoaderImage>) -> Option<usize> {
        #[cfg(feature = "snapshots")]
        if matches!(self, Self::Preview(false)) {
            return Some(67928);
        }
        loader.map(LoaderImage::size)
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
            Self::Idle | Self::Waiting | Self::Fn4 | Self::Connection | Self::Progress => None,
            #[cfg(feature = "snapshots")]
            Self::Preview(_) => None,
            Self::Failed(v) => v.as_ref(),
            Self::Ready(v, _) | Self::Conflict(v, _) | Self::Writing(v) | Self::Done(v) => Some(v),
        }
    }

    /// A failed write remains visible until a new scan. All confirmations
    /// and completion screens expire as soon as the device disappears.
    fn disconnect(&mut self, installing: bool) -> bool {
        if matches!(self, Self::Failed(_)) {
            *self = Self::Failed(None);
            true
        } else if matches!(self, Self::Done(_)) {
            // After verified sync the user is expected to eject the volume.
            // Camera settings are now available without a USB connection.
            *self = if installing { Self::Fn4 } else { Self::Idle };
            false
        } else {
            *self = Self::Waiting;
            false
        }
    }
}

fn storage_error(lang: UiLang, err: &io::Error) -> String {
    match err.kind() {
        io::ErrorKind::InvalidInput => t(lang, "请只连接一台相机", "Connect only one camera"),
        io::ErrorKind::Unsupported => {
            t(lang, "目前仅支持 Windows", "Currently available on Windows")
        }
        io::ErrorKind::NotConnected | io::ErrorKind::NotFound => t(
            lang,
            "相机已断开或存储已变化，请重新连接",
            "Storage changed or disconnected. Reconnect the camera.",
        ),
        io::ErrorKind::PermissionDenied => t(
            lang,
            "无法写入，请检查相机存储的写保护",
            "Check camera storage write protection.",
        ),
        io::ErrorKind::StorageFull => t(lang, "相机存储空间不足", "Camera storage is full."),
        io::ErrorKind::InvalidData if lang == UiLang::Zh => return err.to_string(),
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
    pub(crate) fn close_storage(&mut self) {
        self.storage_watch = None;
        self.storage = StoragePhase::Idle;
        self.loader = None;
        self.state.clear_sync_feedback();
    }

    pub(crate) fn sync_usb_resources(&mut self, cx: &mut Context<Self>) {
        if self.storage.active() || self.syncing_card {
            return;
        }
        self.navigate_to(StudioScreen::Home, cx);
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
        self.sd_scan = None;
        self.state.sd_card = None;
        self.auto_volume = None;
        self.loader = None;
        self.state.clear_sync_feedback();
        self.monitor_storage(None, cx);
        cx.notify();
    }

    fn monitor_storage(
        &mut self,
        mut reload: Option<(CameraVolume, Box<CardVersion>)>,
        cx: &mut Context<Self>,
    ) {
        self.storage_watch = Some(cx.spawn(async move |view, cx| {
            loop {
                let scan = cx.background_executor().spawn(async { camera_volume::detect() }).await;
                let Ok(next) = view.update(cx, |this, cx| {
                    if !this.storage.active() || this.syncing_card || this.storage.step() > 2 {
                        return None;
                    }
                    let lang = this.state.lang;
                    let error = match scan {
                        Ok(Some(v)) if v.read_only => t(lang, "相机存储为只读", "Camera storage is read-only").to_string(),
                        Ok(Some(v)) if this.storage.volume() == Some(&v) => return Some(None),
                        Ok(Some(v)) => {
                            // Remove the previous confirmation before a potentially slow card read.
                            this.storage = StoragePhase::Waiting;
                            this.state.clear_sync_feedback();
                            cx.notify();
                            this.loader = None;
                            return Some(Some((v, this.state.clone(), this.state.screen == StudioScreen::Install)));
                        }
                        Ok(None) => {
                            let was_connected = this.storage.volume().is_some();
                            if !this.storage.disconnect(this.state.screen == StudioScreen::Install) && this.state.sync_feedback.is_some() {
                                this.state.clear_sync_feedback();
                                cx.notify();
                            } else if was_connected {
                                cx.notify();
                            }
                            if matches!(this.storage, StoragePhase::Idle | StoragePhase::Fn4) {
                                return None;
                            }
                            return Some(None);
                        }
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
                        let plan = state.prepare_usb(volume.io_root(), version.as_deref())?;
                        let loader = if installing {
                            std::env::current_exe().ok().and_then(|path| LoaderImage::read(&path.with_file_name(LOADER_FILENAME)).ok()).map(Arc::new)
                        } else {None};
                        volume.verify_writable()?;
                        Ok::<_, io::Error>((volume, state, plan, loader))
                    }).await;
                    let keep = view.update(cx, |this, cx| {
                        if !this.storage.active() || this.syncing_card {
                            return false;
                        }
                        match result {
                            Ok((volume, state, Ok(plan), loader)) => {
                                this.loader = loader;
                                this.state.adopt_card(state);
                                this.card_loaded(cx);
                                this.storage = StoragePhase::Ready(volume, Arc::new(plan));
                            }
                            Ok((volume, _, Err(version), _)) => {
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
                        Ok(image) => {
                            this.loader = Some(Arc::new(image));
                            this.state.clear_sync_feedback();
                        }
                        Err(_) => this.state.set_sync_feedback(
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
        if self.syncing_card || !Arc::ptr_eq(confirmed, plan) {
            return;
        }
        let install = match self.state.screen {
            StudioScreen::Install => {
                let Some(image) = self.loader.clone() else {
                    return;
                };
                Some(FirmwareWrite {
                    image,
                    cfg: self.state.camera_cfg().to_cfg_text(),
                    backup: self.state.prefs.backup_before_sync,
                })
            }
            StudioScreen::Home => None,
            _ => return,
        };
        let volume = volume.clone();
        let plan = plan.clone();
        let failed = volume.clone();
        self.storage_watch = None;
        self.storage = StoragePhase::Writing(volume.clone());
        self.syncing_card = true;
        cx.notify();
        cx.spawn(async move |view, cx| {
            let result = cx
                .background_executor()
                .spawn(async move {
                    plan.commit(volume.io_root(), install, || volume.verify_writable())
                        .map(|commit| (volume, commit))
                })
                .await;
            let _ = view.update(cx, |this, cx| {
                this.syncing_card = false;
                let saved = result.and_then(|(volume, commit)| {
                    this.state
                        .accept_sync(&volume.root, commit.layout, commit.version);
                    this.state.slots_dirty = false;
                    this.state.luts_dirty = false;
                    commit.firmware.map(|_| volume)
                });
                match saved {
                    Ok(volume) => this.storage = StoragePhase::Done(volume),
                    Err(e) => {
                        this.storage = StoragePhase::Failed(Some(failed));
                        this.state
                            .set_sync_feedback(storage_error(this.state.lang, &e), true);
                    }
                }
                this.monitor_storage(None, cx);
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
    fn unplug_invalidates_confirmation_and_success_but_keeps_write_errors() {
        let plan = Arc::new(SyncPlan {
            items: Vec::new(),
            layout: library::Layout::default(),
            version: library::CardVersion::default(),
        });
        for mut phase in [
            StoragePhase::Ready(7, plan),
            StoragePhase::Conflict(7, Box::default()),
        ] {
            assert_eq!(phase.volume(), Some(&7));
            assert!(!phase.disconnect(true));
            assert!(matches!(phase, StoragePhase::Waiting));
        }
        let mut failed = StoragePhase::Failed(Some(7));
        assert!(failed.disconnect(true) && failed.disconnect(true));
        assert_eq!(failed.volume(), None);
        assert!(matches!(failed, StoragePhase::Failed(None)));
        let mut verified = StoragePhase::Done(7);
        assert!(!verified.disconnect(true));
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
            StoragePhase::Writing(1),
            StoragePhase::Done(1),
            StoragePhase::Fn4,
            StoragePhase::Connection,
            StoragePhase::Progress,
        ];
        assert_eq!(steps.map(|s| s.step()), [0, 1, 2, 3, 4, 5]);
    }
}

fn summary(
    studio: &PrismantaStudio,
    name: String,
    p: StudioPalette,
    cx: &mut Context<PrismantaStudio>,
) -> Div {
    let done = studio.storage.step() == 2;
    let installing = studio.state.screen == StudioScreen::Install;
    let size = studio.storage.ready_size(studio.loader.as_deref());
    let ready = studio.storage.ready();
    let state = &studio.state;
    let lang = state.lang;
    let films = state.used_slot_count();
    let (lut_count, quick) = match &studio.storage {
        StoragePhase::Ready(_, plan) => (
            plan.items.iter().filter(|r| !r.film).count(),
            plan.layout.quick.len(),
        ),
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
        match lang {
            UiLang::Zh => format!(
                "{films} 个胶片槽位  ·  {lut_count} 条 LUT  ·  {quick} 个快捷 LUT  ·  机身偏好"
            ),
            UiLang::En => format!(
                "{films} film slots  ·  {lut_count} LUTs  ·  {quick} quick LUTs  ·  Preferences"
            ),
        }
    };
    v_flex()
        .w_full()
        .min_h(px(226.))
        .items_center()
        .justify_center()
        .gap_4()
        .child(
            Icon::new(if done {
                IconName::CircleCheck
            } else {
                IconName::Settings
            })
            .size(px(32.))
            .text_color(if done { p.green } else { p.accent }),
        )
        .child(
            div()
                .text_lg()
                .font_weight(FontWeight::SEMIBOLD)
                .child(format!("DC-G100D  ·  {name}")),
        )
        .when(installing && ready, |el| {
            if let Some(size) = size {
                el.child(div().text_base().child(format!(
                    "{LOADER_FILENAME}  ·  {:.1} KiB",
                    size as f32 / 1024.
                )))
            } else {
                el.child(
                    Button::new("pick-loader")
                        .outline()
                        .label(t(lang, "选择 G100DLDR.BIN", "Select G100DLDR.BIN"))
                        .on_click(cx.listener(|this, _, _, cx| this.select_loader(cx))),
                )
            }
        })
        .when(!text.is_empty(), |el| {
            el.child(div().text_sm().text_color(p.muted).child(text))
        })
        .when(done, |el| {
            el.child(div().text_sm().text_color(p.muted).child(t(
                lang,
                "请在电脑上安全弹出相机磁盘，再拔下 USB 线。",
                "Safely eject the camera drive, then unplug USB.",
            )))
        })
}

fn controls(studio: &PrismantaStudio, cx: &mut Context<PrismantaStudio>) -> Div {
    let lang = studio.state.lang;
    let install = studio.state.screen == StudioScreen::Install;
    let busy = studio.syncing_card || studio.state.ram_activating;
    let installed = studio
        .usb_progress
        .is_some_and(|p| p.state == ProgressState::Installed);
    let mut controls = h_flex().items_center().w_full().justify_between().child(
        Button::new("storage-exit")
            .ghost()
            .small()
            .disabled(busy)
            .icon(Icon::new(IconName::ChevronLeft))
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
                    this.close_storage();
                    this.start_sd_scan(false, cx);
                    cx.notify();
                }
            })),
    );
    if let StoragePhase::Conflict(volume, version) = &studio.storage {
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
    } else if matches!(studio.storage, StoragePhase::Failed(_))
        || (matches!(studio.storage, StoragePhase::Waiting) && studio.state.sync_feedback_is_error)
    {
        controls = controls.child(
            Button::new("storage-retry")
                .outline()
                .label(t(lang, "重新识别", "Rescan"))
                .on_click(cx.listener(|this, _, _, cx| this.watch_storage(cx))),
        );
    } else if matches!(studio.storage, StoragePhase::Fn4) {
        controls = controls.child(
            Button::new("fn4-confirm")
                .primary()
                .label(t(lang, "下一步", "Next"))
                .on_click(cx.listener(|this, _, _, cx| {
                    if matches!(this.storage, StoragePhase::Fn4) {
                        this.storage = StoragePhase::Connection;
                        this.toggle_usb_watch(cx);
                    }
                })),
        );
    } else if matches!(studio.storage, StoragePhase::Progress) && installed {
        controls = controls.child(
            Button::new("install-finish")
                .primary()
                .label(t(lang, "完成", "Finish"))
                .on_click(cx.listener(|this, _, _, cx| this.navigate_to(StudioScreen::Home, cx))),
        );
    } else if matches!(
        studio.storage,
        StoragePhase::Connection | StoragePhase::Progress
    ) {
        controls = controls.child(
            Button::new("install-back")
                .outline()
                .disabled(busy || studio.usb_watch_stop.is_some())
                .label(t(lang, "上一步", "Back"))
                .on_click(cx.listener(|this, _, _, cx| {
                    if this.state.ram_activating || this.usb_watch_stop.is_some() {
                        return;
                    }
                    match this.storage {
                        StoragePhase::Connection => this.storage = StoragePhase::Fn4,
                        StoragePhase::Progress => {
                            this.storage = StoragePhase::Connection;
                            this.toggle_usb_watch(cx);
                        }
                        _ => return,
                    }
                    cx.notify();
                })),
        );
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
                        && studio
                            .storage
                            .ready_size(studio.loader.as_deref())
                            .is_none(),
                )
                .label(if install {
                    t(lang, "写入固件和资源", "Write firmware and library")
                } else {
                    t(lang, "确认同步", "Confirm sync")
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

fn storage_pane(
    studio: &PrismantaStudio,
    p: StudioPalette,
    cx: &mut Context<PrismantaStudio>,
) -> Div {
    let lang = studio.state.lang;
    let problem = studio.state.sync_feedback_is_error;
    let pane = match &studio.storage {
        #[cfg(feature = "snapshots")]
        StoragePhase::Preview(_) => summary(studio, "LUMIX".into(), p, cx),
        phase if phase.volume().is_some() => {
            summary(studio, phase.volume().unwrap().display_name(), p, cx)
        }
        _ if studio.state.screen == StudioScreen::Home => div().text_sm().child(t(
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
        t(lang, "连接相机", "Connect"),
        t(lang, "写入固件", "Write firmware"),
        t(lang, "安全弹出", "Eject"),
        t(lang, "确认 Fn4", "Check Fn4"),
        t(lang, "工程模式", "Service mode"),
        t(lang, "激活 RAM", "Activate RAM"),
    ];
    let step = studio.storage.step();
    let pane = match studio.storage {
        StoragePhase::Fn4 => fn4::page(lang, p).into_any_element(),
        StoragePhase::Connection => connection_page(studio, p, cx).into_any_element(),
        StoragePhase::Progress => progress_page(studio, p, cx).into_any_element(),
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
                        .child(lang.install_firmware()),
                )
                .child(
                    div()
                        .text_sm()
                        .text_color(p.muted)
                        .child(studio.state.camera_display_name()),
                ),
        )
        .child(stepper(step, p, labels))
        .child(panel(p).p_5().gap_3().child(pane).when(step == 5, |el| {
            el.children(crate::views::render_sync_feedback_banner(studio, cx))
        }))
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
