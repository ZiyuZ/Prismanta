use crate::{PrismantaStudio, i18n::t, state::StudioScreen};
use gpui_kit::*;
use prismanta_update as release;
use std::time::Duration;

pub(crate) const VERSION: &str = env!("CARGO_PKG_VERSION");

#[derive(Default)]
pub(crate) struct Updates {
    pub studio: Option<release::Release>,
    pub checking: bool,
    pub installing: bool,
    pub status: Option<(&'static str, &'static str)>,
}

impl PrismantaStudio {
    pub(crate) fn watch_updates(&mut self, cx: &mut Context<Self>) {
        self.check_updates(false, cx);
        cx.spawn(async move |view, cx| {
            loop {
                cx.background_executor()
                    .timer(Duration::from_secs(6 * 3600))
                    .await;
                if view
                    .update(cx, |this, cx| this.check_updates(false, cx))
                    .is_err()
                {
                    break;
                }
            }
        })
        .detach();
    }

    pub(crate) fn check_updates(&mut self, manual: bool, cx: &mut Context<Self>) {
        if self.updates.checking
            || self.updates.installing
            || self.state.screen == StudioScreen::Install
            || self.syncing_card
            || self.storage.active()
        {
            return;
        }
        self.updates.checking = true;
        self.updates.status = None;
        cx.notify();
        cx.spawn(async move |view, cx| {
            let result = cx
                .background_executor()
                .spawn(async {
                    let listing = release::check(VERSION)?;
                    let cached = listing
                        .firmware
                        .as_ref()
                        .map(release::cache_firmware)
                        .transpose();
                    Ok::<_, Box<dyn std::error::Error + Send + Sync>>((listing.studio, cached))
                })
                .await;
            let _ = view.update(cx, |this, cx| {
                this.updates.checking = false;
                this.updates.status = match result {
                    Ok((studio, fw)) => {
                        this.updates.studio = studio;
                        let latest = (manual && this.updates.studio.is_none())
                            .then_some(("已是最新版本", "Up to date"));
                        match fw {
                            Ok(Some(v)) => {
                                let changed = this.local_firmware.as_deref() != Some(&v);
                                this.local_firmware = Some(v);
                                if changed && manual {
                                    Some(("已下载新固件", "Firmware downloaded"))
                                } else {
                                    latest
                                }
                            }
                            Ok(None) => latest,
                            Err(_) => Some((
                                "固件下载或校验失败，保留本地版本",
                                "Firmware check failed. Local version kept.",
                            )),
                        }
                    }
                    Err(_) => Some((
                        "无法检查更新，请稍后重试",
                        "Unable to check for updates. Try again later.",
                    )),
                };
                cx.notify();
            });
        })
        .detach();
    }

    pub(crate) fn can_restart(&self) -> bool {
        !self.syncing_card
            && !self.storage.active()
            && !self.state.ram_activating
            && !self.state.has_edits()
            && !self.updates.installing
            && !self.updates.checking
            && self.state.screen == StudioScreen::Firmware
    }

    pub(crate) fn update_studio(&mut self, cx: &mut Context<Self>) {
        if !self.can_restart() {
            return;
        }
        let Some(release) = self.updates.studio.clone() else {
            return;
        };
        if cfg!(debug_assertions) {
            self.updates.status = Some((
                "开发版不支持自动替换",
                "Self-update requires a release build",
            ));
            cx.notify();
            return;
        }
        self.save_prefs(cx);
        self.updates.installing = true;
        self.firmware_watch = None;
        self.sd_scan = None;
        cx.notify();
        cx.spawn(async move |view, cx| {
            let result = cx
                .background_executor()
                .spawn(async move { release::install_studio(&release, VERSION) })
                .await;
            let _ = view.update(cx, |this, cx| {
                if result.is_ok() {
                    cx.quit();
                    return;
                }
                this.updates.installing = false;
                this.updates.status = Some((
                    "更新失败，请关闭模拟器并检查目录写入权限后重试",
                    "Update failed. Close Simulator and check folder permissions.",
                ));
                this.watch_firmware_versions(cx);
                cx.notify();
            });
        })
        .detach();
    }

    pub(crate) fn firmware_action(&self) -> &'static str {
        let lang = self.state.lang;
        if release::newer_than_card(self.local_firmware.as_deref(), self.card_firmware.as_ref()) {
            t(lang, "更新固件", "Update firmware")
        } else if self.card_firmware.as_ref().is_some_and(|v| v.is_update()) {
            t(lang, "固件管理", "Firmware")
        } else {
            t(lang, "安装固件", "Install firmware")
        }
    }
}
