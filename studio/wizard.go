package main

import (
	"fmt"

	"github.com/ZiyuZ/Prismanta/studio/camera"
	"github.com/ZiyuZ/Prismanta/studio/film"
	"github.com/ZiyuZ/Prismanta/studio/release"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *studio) wizard(l lang, st step) {
	ui.Row().DragWindow().Style(row, s.Height(44), s.Padding(0, 0, 0, 14)).Children(func() {
		ui.Image(a.logo).Style(s.Width(24), s.Height(24))
		ui.Text("Prismanta Studio").Style(s.FontWeight(s.Bold))
		if a.dryRun {
			ui.Badge(l.t("演练模式", "Dry run"))
		}
		ui.Box().Style(grow)
		ui.Row().Style(s.Height(s.Fill)).Children(func() { a.windowPreferences(l); a.captionButtons(l) })
	})
	rule()
	if st == welcome {
		a.welcomePage(l)
		return
	}
	ui.Column().Style(grow, s.Background(s.Palette.Background), s.Padding(12, 32), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(932), s.Gap(18)).Children(func() {
			a.wizardPanel(l, a.setup.page(st))
		})
	})
	if !a.dryRun && (st == connect || st == service) {
		a.monitor(st)
	}
}

var wizardPanelStyle = s.Of(row, s.MinHeight(334), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(9), s.Padding(20), s.Gap(30))

func (a *studio) wizardPanel(l lang, page wizardPage) {
	w := a.setup
	a.installSteps(l, page)
	ui.DynamicOn(w.task.Get, func(task installOperation) {
		warning := task == removing || task == rollingBack ||
			page.step == restoreReview || page.step == cameraUpdate
		ui.Row().Style(wizardPanelStyle, s.When(warning, dangerFrame)).Children(func() {
			if task != idle {
				w.taskPanel(l, task)
				return
			}
			if page.step == manageCard && page.canManage {
				a.cardPanel(l, page)
				return
			}
			textOnly := page.step == eject || page.step == cardWritten || page.step == manageCard
			if !textOnly {
				ui.Column().Style(s.Width(404), s.Align(s.Center)).Children(func() {
					a.wizardDiagram(l, page)
				})
			}
			ui.Column().Style(grow, installEnter(13), s.Gap(12), s.FontSize(16),
				s.When(textOnly, s.Align(s.Center), s.TextAlign(s.Center)),
				s.When(page.step == chooseAction, s.Gap(8))).Children(func() {
				a.installContent(l, page)
			})
		})
		if task == idle {
			a.installFooter(l, page)
		} else {
			ui.Box().Style(s.Height(40))
		}
	})
}

func (w *installation) taskPanel(l lang, task installOperation) {
	t := l.t
	label, detail := "", t("请保持 USB 连接，勿关闭相机。", "Keep the camera on and connected via USB.")
	checking := t("正在检查相机…", "Checking camera…")
	if w.reader {
		checking = t("正在检查存储卡…", "Checking SD card…")
		detail = t("请勿移除存储卡。", "Do not remove the SD card.")
	}
	switch task {
	case toggling:
		label = t("正在保存启动设置", "Saving startup settings")
	case rollingBack:
		label = t("正在恢复备份固件", "Restoring firmware backup")
	case removing:
		label = t("正在移除存储卡固件", "Removing card firmware")
	case cleaning:
		label = t("正在清理更新文件", "Removing update files")
	case deploying:
		label = t("正在写入固件和资源", "Writing firmware and library")
		if w.plan != nil && w.plan.Existing && w.configuration.Peek() == 0 && w.plan.LUTUpdates() == 0 {
			label = t("正在写入固件", "Writing firmware")
		}
	case stagingLoader:
		label = t("正在写入持久化安装包", "Writing persistent package")
	case stagingOfficial:
		label = t("正在将松下官方固件写入存储卡", "Writing Panasonic firmware to card")
	case stagingRestore:
		label = t("正在写入原厂恢复包", "Writing stock restore package")
	case activating:
		label = t("正在激活 Prismanta", "Activating Prismanta")
	case preparingBody:
		label = t("正在准备机身安装环境", "Preparing camera for installation")
		checking = t("正在检查机身状态…", "Checking camera status…")
	case ejecting:
		label = t("正在安全弹出存储卡", "Ejecting storage")
	case binding:
		label = t("正在安装 WinUSB 驱动", "Installing WinUSB driver")
		detail = t("请在 Windows 提示中确认安装。", "Approve the installation in the Windows prompt.")
	}
	ui.Column().Style(grow, installEnter(8), s.Align(s.Center), s.Gap(18)).Children(func() {
		ui.Text(label).Style(s.FontSize(22), s.FontWeight(s.Bold))
		ui.Column().Style(s.Width(396), s.Gap(9)).Children(func() {
			ui.ProgressBar(func() float64 {
				p := w.transferred.Get()
				if task == ejecting || p.Total == 0 || p.Done == p.Total {
					return -1
				}
				return float64(p.Done) / float64(p.Total)
			}).Style(s.Width(s.Fill), s.Height(7))
			if task == ejecting {
				ui.Text(func() string {
					p := w.transferred.Get()
					if p.Done == 0 {
						return t("正在等待 Windows 释放存储卡…", "Waiting for Windows to release the card…")
					}
					return fmt.Sprintf(t("存储卡仍在使用中，正在重试（第 %d/%d 次）", "Card in use. Retrying (attempt %d of %d)"), p.Done+1, p.Total)
				}).Style(muted, s.AlignSelf(s.Center))
			} else if task == activating || task == deploying || task == stagingLoader || task == stagingRestore || task == stagingOfficial || task == preparingBody {
				ui.Text(func() string {
					p := w.transferred.Get()
					switch {
					case p.Total == 0:
						return checking
					case (task == deploying || task == stagingLoader || task == stagingRestore) && p.Done == p.Total:
						return t("正在校验写入内容…", "Verifying written files…")
					case p.Done == p.Total:
						return t("正在校验…", "Verifying…")
					default:
						return fmt.Sprintf(t("正在写入  %d%%", "Writing  %d%%"), 100*p.Done/p.Total)
					}
				}).Style(muted, s.AlignSelf(s.Center))
			}
		})
		ui.Text(detail).Style(muted, s.FontSize(15))
	})
}

func (a *studio) actionChoice(icon *ui.SVG, label, sub string, intent wizardIntent) {
	install := intent == intentInstallRAM || intent == intentInstallPersistent
	danger := intent == intentRestoreStock
	ui.ButtonBase().Label(label).Style(
		s.When(!install, flatButton), s.When(install, colorChange, s.Align(s.Center), s.NoShrink(true)),
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(50), s.Radius(6), s.Padding(0, 14), s.Gap(12),
		s.When(intent == intentInstallRAM, s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText)),
		s.When(intent == intentInstallPersistent,
			s.Background(s.LightDark(s.Hex("#f9e3b8"), s.Hex("#584324"))),
			s.TextColor(s.LightDark(s.Hex("#70430b"), s.Hex("#ffda98")))),
		s.When(install, s.Hover(s.Opacity(.88)), s.FocusVisible(s.Opacity(.88)), s.Pressed(s.Opacity(.76))),
		s.When(danger, s.TextColor(dangerText)),
	).OnClick(func() { a.beginIntent(intent) }).Children(func() {
		ui.Icon(icon).Style(s.Width(19), s.Height(19))
		ui.Column().Style(grow, s.Gap(2)).Children(func() {
			ui.Text(label).Style(s.FontSize(15), s.FontWeight(s.Bold))
			ui.Text(sub).Style(s.FontSize(12), s.When(!install, muted), s.When(install, s.Opacity(.9)))
		})
		ui.Icon(arrowIcon).Style(s.When(!install && !danger, muted))
	})
}

func (a *studio) installContent(l lang, page wizardPage) {
	t, w, st := l.t, a.setup, page.step
	heading := func(label string) { ui.Text(label).Style(s.FontSize(22), s.FontWeight(s.Bold)) }
	hint := func(label string) { ui.Text(label).Style(muted, s.FontSize(15)) }
	switch st {
	case chooseAction:
		a.actionChoice(filmIcon,
			t("试用（RAM）", "Try Prismanta (RAM)"),
			t("不改写机身系统。取出电池或相机进入深度休眠后，需重新激活。", "No system changes. Reactivate after deep sleep or battery removal."),
			intentInstallRAM)
		a.actionChoice(glyph("M13 8a5 5 0 1 1-1.5-3.5M13 2.5v3h-3"),
			t("重新激活（RAM）", "Reactivate (RAM)"),
			t("用原来的存储卡继续试用，无需重装", "Resume your RAM trial with the same SD card"),
			intentReactivate)
		rule()
		a.actionChoice(installIcon,
			t("安装（持久化）", "Install (Persistent)"),
			t("断电后仍能加载", "Loads automatically even after power loss"),
			intentInstallPersistent)
		a.actionChoice(resetIcon,
			t("恢复原厂系统（卸载）", "Restore stock firmware (Uninstall)"),
			t("仅限持久化安装。RAM 试用无需恢复。", "Only for persistent installs. Skip this for RAM trials."),
			intentRestoreStock)
		rule()
		a.actionChoice(settingsIcon,
			t("更新与管理存储卡", "Update & manage SD card"),
			t("更新固件、停用/启用、回退备份或移除卡文件", "Update firmware, disable, roll back or remove"),
			intentManageCard)

	case officialVersion:
		heading(t("查看机身固件版本", "Check the body firmware version"))
		ui.Text(t("打开相机，按 MENU/SET → 设置（扳手）→ 版本显示，查看机身版本号。", "On the camera, open MENU/SET → Setup (wrench) → Version Disp. to check the body firmware version."))
		ui.Text(t("低于 V1.5：可升级至松下原厂 V1.5。", "Below V1.5 — Update to Panasonic V1.5."))
		ui.Text(t("已是 V1.5：返回即可试用或安装 Prismanta。", "V1.5 — Go back to try or install Prismanta."))
		ui.Text(t("高于 V1.5 或其他机型：请勿继续。", "Above V1.5 or a different model — Do not proceed.")).Style(s.TextColor(dangerText))
		hint(t("仅限 DC-G100D。请备份存储卡并充满电。", "DC-G100D only. Back up the card and fully charge the battery."))
	case officialReview:
		heading(t("确认写入存储卡", "Confirm SD card"))
		ui.Text(w.plan.Target.Drive + "   G100DV15.bin").Style(s.FontWeight(s.Bold))
		ui.Text(t("将已校验的松下官方 V1.5 固件复制到存储卡。", "Copy the verified Panasonic V1.5 firmware to the SD card."))
		hint(t("请核对盘符，并确认机型为 DC-G100D、机身版本低于 V1.5。", "Check the drive and confirm your DC-G100D is running firmware below V1.5."))
	case connect:
		if w.intent.allowsReader() {
			heading(t("连接相机或存储卡", "Connect camera or SD card"))
		} else {
			heading(t("通过 USB 连接相机", "Connect via USB"))
		}
		ui.Text(t("打开相机并连接 USB 数据线，选择 PC (Storage) 并按 MENU/SET 确认。", "Turn on the camera, connect USB, select PC (Storage) and press MENU/SET.")).Style(s.FontWeight(s.Bold))
		switch w.intent {
		case intentOfficial:
			hint(t("请使用在这台相机上格式化过的卡，也可点击「使用读卡器」选择卡根目录。", "Use a card formatted in this camera. Alternatively, choose Use card reader and select the card root."))
		case intentManageCard:
			hint(t("已安装 Prismanta 的存储卡也可通过「使用读卡器」管理。请选择存储卡根目录。", "For a card with Prismanta installed, you can also choose Use card reader and select the root of the card."))
		case intentRestoreStock:
			hint(t("请使用相机格式化过的存储卡。恢复后请用同一张卡连接相机清理恢复文件。", "Use a camera-formatted card. Reconnect the camera with the same card after recovery to remove the restore file."))
		default:
			hint(t("安装时 Studio 需通过 USB 与工程模式下的相机通信。", "Studio needs a USB data connection to the camera in service mode during installation."))
		}
		a.connectionStatus(l, st)
		ui.Dynamic(func() {
			if image := w.image.Get(); image != nil && page.route != restoreStockRoute {
				hint("Prismanta v" + release.Firmware(image))
			}
		})

	case restoreReview:
		heading(t("仅限持久化安装", "Persistent installs only"))
		ui.Text(t("只用过「试用（RAM）」？机身系统没有改动，无需恢复。请返回，关机后取出电池即可结束试用。",
			"RAM trial only? Your camera firmware is unchanged. No restore is needed. Go back, turn off the camera and remove the battery to end the trial.")).Style(s.FontWeight(s.Bold))
		hint(t("如需清理存储卡，返回「更新与管理存储卡」→「更多操作」→「移除固件」，或手动删除卡上的 PRISM 文件夹。",
			"To clean up the card, go back to Update & manage SD card → More actions → Remove firmware, or delete the PRISM folder on the card manually."))
		ui.Text(t("继续恢复将写入松下原厂固件 V1.5，并归档卡上的 Prismanta 资源和设置。", "Restoring writes Panasonic firmware V1.5 to the camera and archives Prismanta files on the card."))
		ui.Text(t("请先将电池充满电。恢复期间请勿断电或取出电池。", "Fully charge the battery first. Do not power off or remove the battery during recovery.")).Style(s.TextColor(dangerText), s.FontWeight(s.Bold))

	case prepareResources:
		heading(t("准备原厂固件", "Prepare stock firmware"))
		if w.intent == intentOfficial {
			hint(t("正在准备松下官方 V1.5 固件。校验完成后，请按提示连接相机或读卡器。", "Once the Panasonic V1.5 firmware is verified, follow the prompts to connect your camera or card reader."))
		} else {
			ui.Text(t("正在从松下官方获取 G100D V1.5 原厂固件并在本机生成安装文件。仅首次需要，完成后将自动继续。", "Downloading official Panasonic G100D V1.5 firmware and preparing local files. Only needed once; setup continues automatically.")).Style(s.FontSize(15))
		}
		ui.DynamicOn(w.resourcePhase.Get, func(phase string) {
			if phase == "error" {
				ui.Text(t("自动下载或校验未完成。", "Download or verification could not be completed.")).Style(s.TextColor(dangerText), s.FontWeight(s.Bold))
				if detail := w.resourceErr.Peek(); detail != "" {
					hint(detail)
				}
				if !a.dryRun {
					hint(t("支持断点续传，可直接重试；或点击下方打开松下官网下载 G100DV15.zip 后选择本地文件。", "Downloads resume automatically on retry, or open Panasonic’s page below to download G100DV15.zip manually."))
				}
				return
			}
			ui.ProgressBar(func() float64 {
				p := w.transferred.Get()
				if p.Total <= 0 {
					return -1
				}
				return float64(p.Done) / float64(p.Total)
			}).Style(s.Width(s.Fill), s.Height(7))
			ui.Text(func() string {
				p := w.transferred.Get()
				if phase == "building" {
					if w.intent == intentOfficial {
						return t("正在校验原厂固件…", "Verifying Panasonic firmware…")
					}
					if p.Total > 0 {
						return fmt.Sprintf(t("正在校验并生成安装文件  %d%%", "Verifying and preparing files  %d%%"), 100*p.Done/p.Total)
					}
					return t("正在校验并生成安装文件…", "Verifying and preparing files…")
				}
				if p.Total > 0 {
					return fmt.Sprintf(t("正在下载原厂固件  %.1f / %.1f MB (%d%%)", "Downloading stock firmware  %.1f / %.1f MB (%d%%)"),
						float64(p.Done)/1024, float64(p.Total)/1024, 100*p.Done/p.Total)
				}
				return t("正在连接松下官方服务器…", "Connecting to Panasonic server…")
			}).Style(muted, s.FontSize(14))
		})

	case cameraUpdate:
		if page.route == officialRoute {
			heading(t("在相机上升级至 V1.5", "Update to V1.5 on the camera"))
			if w.reader {
				ui.Text(t("1. 在电脑上安全弹出存储卡。相机关机时装卡，开机后按回放键（▶）。", "1. Safely eject the card. Insert it with the camera off, turn on the camera and press Playback (▶)."))
			} else {
				ui.Text(t("1. 拔下 USB 线，关机再开机，按回放键（▶）。", "1. Disconnect USB, restart the camera and press Playback (▶)."))
			}
		} else if w.restoring {
			heading(t("在相机上完成恢复", "Complete recovery on the camera"))
			if w.restoreStageKey {
				ui.Text(t("1. 保持相机开机（请勿关机），拔下 USB 线，按下背面回放键（▶）。", "1. Keep the camera powered on (do not switch off), disconnect USB, and press Playback (▶).")).Style(s.FontWeight(s.Bold))
			} else {
				ui.Text(t("1. 拔下 USB 线，关机后再开机，按下背面回放键（▶）。", "1. Disconnect USB, power the camera off and back on, then press Playback (▶).")).Style(s.FontWeight(s.Bold))
			}
		} else {
			heading(t("在相机上完成机身安装", "Complete installation on the camera"))
			ui.Text(t("1. 保持相机开机（请勿关机），拔下 USB 线，按下背面回放键（▶）。", "1. Keep the camera powered on (do not switch off), disconnect USB, and press Playback (▶).")).Style(s.FontWeight(s.Bold))
		}
		ui.Text(t("2. 屏幕出现「版本升级」后，按左键选择「是」，按 MENU/SET 确认。", "2. When “Firmware Update” appears, press Left to select Yes, then press MENU/SET."))
		if page.route == officialRoute {
			ui.Text(t("3. 等待升级完成并重启，在「设置 → 版本显示」确认机身为 V1.5。", "3. Wait for the update and restart. Check for body version V1.5 in Setup → Version Disp."))
		} else {
			ui.Text(t("3. 等待进度条走完并自动重启（约 1～2 分钟）。", "3. Wait for the progress bar to finish and the camera to restart (about 1–2 minutes)."))
		}
		rule()
		ui.Row().Style(row, s.Gap(7), s.TextColor(dangerText)).Children(func() {
			ui.Icon(warningIcon).Style(s.Width(18), s.Height(18))
			ui.Text(t("请勿断电", "Keep the camera powered on")).Style(s.FontWeight(s.Bold))
		})
		ui.Text(t("请勿关机、取出电池或存储卡，否则相机可能无法启动。",
			"Turning off the camera or removing the battery or SD card may prevent the camera from starting.")).Style(s.FontSize(15))

	case cleanupCard:
		heading(t("清理存储卡", "Clean up the SD card"))
		if page.route == officialRoute {
			if w.reader {
				ui.Text(t("关机后取出原卡，用同一读卡器连接至原盘符。", "Turn off the camera and reconnect the same card using the same reader and drive letter."))
			} else {
				ui.Text(t("保留原卡，重新连接 USB 并选择 PC (Storage)。", "Leave the same card in the camera, reconnect USB and select PC (Storage)."))
			}
			hint(t("只删除已校验的 G100DV15.bin，保留照片和设置。", "Only the verified G100DV15.bin will be removed. Photos and settings stay on the card."))
			return
		}
		ui.Text(t("保留刚才使用的存储卡，重新连接相机并选择 PC (Storage)。清理 G100DV15.bin 可避免再次弹出升级提示。", "Leave the original card in the camera and reconnect in PC (Storage) mode. Remove G100DV15.bin to avoid another update prompt."))
		hint(t("仅删除本次恢复文件，保留照片和已归档的资源与设置。", "Only the verified restore file is removed. Photos and archived settings are kept."))

	case review:
		d := w.plan
		heading(t("选择安装配置", "Configure installation"))
		ui.Row().Style(row, s.Height(30)).Children(func() {
			ui.Text(d.Target.Drive + "   Prismanta v" + d.Version).Style(grow)
			if !a.dryRun {
				ui.Show(func() bool { return w.configuration.Get() == 0 }, func() { a.firmwareFileButton(l) })
			}
		})
		if d.Existing {
			ui.Segmented(w.configuration, t("保留现有配置", "Keep current settings"), t("恢复最新默认配置", "Restore latest defaults")).FillEqually().Label(t("配置", "Configuration"))
			ui.DynamicOn(w.configuration.Get, func(choice int) {
				if choice == 1 {
					hint(t("恢复本版精选胶片、LUT 和默认机身偏好。保留照片和源文件。", "Restore featured films, LUTs and default camera preferences. Photos and source files are kept."))
					return
				}
				if n := d.LUTUpdates(); n > 0 {
					hint(l.lutUpdateNotice(n))
					return
				}
				language := t("中文", "Chinese")
				if d.Preferences.English {
					language = t("英文", "English")
				}
				hint(fmt.Sprintf(t("保留存储卡上现有的胶片、LUT 和偏好（菜单为%s）。", "Keep existing films, LUTs and preferences on the card (menu in %s)."), language))
			})
			ui.Switch(w.backup, t("写入时备份原固件和启动配置", "Back up firmware and boot settings on write"))
		} else {
			a.installLibrary(l, hint)
		}
		if page.route == installPersistentRoute {
			hint(t("下一步将准备原厂固件资源并写入安装文件。请确保相机电池充满电。", "Next: prepare stock firmware resources and write installation files. Make sure the battery is fully charged."))
		} else {
			hint(t("仅写入存储卡并通过工程模式临时激活，不改动机身系统。", "Writes to the SD card and activates temporarily in service mode without modifying the camera body."))
		}

	case manageCard:
		heading(t("存储卡尚未安装 Prismanta", "Prismanta not installed"))
		hint(t("请将存储卡装回相机，通过 USB 连接电脑，返回选择「试用（RAM）」或「安装（持久化）」。", "Insert the card in the camera, connect via USB and go back to choose Try Prismanta (RAM) or Install (Persistent)."))

	case eject:
		heading(t("请安全弹出相机", "Safely eject your camera"))
		switch w.ejectErr {
		case camera.ErrEjectBusy:
			ui.Text(fmt.Sprintf(t("尝试 %d 次后，Windows 仍提示存储卡正在使用中。", "Windows reports the card is still in use after %d attempts."), w.transferred.Peek().Total))
		case camera.ErrTarget:
			ui.Text(t("无法确认仍是原来的相机和存储卡，已停止自动弹出。", "Cannot verify the original camera and card. Automatic ejection stopped."))
		case nil:
		default:
			ui.Text(t("Windows 未能弹出设备。", "Windows could not eject the device. ") + w.ejectErr.Error())
		}
		hint(t("请关闭正在使用存储卡的窗口后重试，或在 Windows 中手动弹出相机。", "Close any windows using the SD card and try again, or eject the camera manually in Windows."))

	case shortcut:
		if w.plan != nil && !w.plan.Update {
			ui.Text(t("存储卡已安全弹出，可保持 USB 连接。", "Storage ejected. USB can stay connected.")).Style(s.TextColor(s.Palette.Accent), s.FontWeight(s.Bold))
		}
		heading(t("将 Fn4 设为 AF/AE LOCK", "Assign AF/AE LOCK to Fn4"))
		ui.Text(t("在拍摄界面按下 Fn4，若左下角显示 AEL，表示设置正确。", "In shooting mode, press Fn4. AEL at the lower left confirms the assignment."))
		hint(t("未显示 AEL 时，长按 Fn4 约 2 秒。若无响应，进入「自定义」→「操作」→「Fn 按钮设置」→「用拍摄模式设置」，将 Fn4 设为 AF/AE LOCK。", "If AEL is missing, hold Fn4 for two seconds. If nothing happens, use Custom → Operation → Fn Button Set → Setting in REC mode to assign AF/AE LOCK."))

	case service:
		heading(t("进入工程模式", "Enter service mode"))
		if w.reactivating {
			ui.Text(t("确认相机已插入装有 Prismanta 的存储卡。关闭相机并连接 USB 数据线。", "Make sure the SD card with Prismanta is inserted. Turn off the camera and connect USB."))
			hint(t("重新激活不会更改卡上的固件和设置。", "Reactivation leaves the firmware and settings on the card unchanged."))
		} else {
			ui.Text(t("保持 USB 连接，关闭相机，保留满电电池。", "Keep USB connected. Turn the camera off and leave the battery in place."))
		}
		ui.Text(t("按住 Fn4 + WB + DISP 开机，随后松开按键。", "Hold Fn4 + WB + DISP while switching on, then release the buttons.")).Style(s.FontWeight(s.Bold))
		if w.persistent {
			hint(t("检测到工程模式后将自动准备机身。完成后请勿关机或取出电池。", "Studio prepares the camera automatically once service mode is detected. Do not turn off the camera afterward."))
		} else {
			hint(t("相机可能显示正常拍摄画面。检测到工程模式后将自动激活。", "The normal shooting screen may appear. Activation starts automatically when Studio detects service mode."))
		}
		a.connectionStatus(l, st)

	case driver:
		heading(t("安装 WinUSB 驱动", "Install WinUSB"))
		ui.Text(t("工程模式需要 Windows 自带的 WinUSB。仅驱动安装程序需要管理员权限。未使用正式签名时，安装程序会临时信任本机生成的证书，完成后将其移除。", "Service mode requires Windows WinUSB. Only driver setup requires administrator access. For locally signed packages, setup temporarily trusts a generated certificate and removes it after installation."))
		hint(t("若安装失败，可用 Zadig 为 04DA:2370 绑定 WinUSB。请勿选择存储模式 2372。", "If setup fails, use Zadig for 04DA:2370 only. Do not select storage mode 2372."))

	case cardWritten:
		heading(t("现在安全弹出相机吗？", "Eject the camera now?"))
		if w.configuration.Peek() == 1 {
			ui.Text(t("固件已写入，配置已恢复默认。", "Firmware written and defaults restored."))
		} else {
			ui.Text(t("固件已写入存储卡。", "Firmware written to the SD card."))
			if w.updatedLUTs > 0 {
				hint(l.lutUpdateResult(w.updatedLUTs))
			}
		}
		hint(t("选择「继续调整」可保持连接，调整完再从 Studio 标题栏弹出相机。", "Choose Continue editing to stay connected. Eject the camera from the Studio title bar when done."))
	case complete:
		if page.route == officialRoute {
			heading(t("返回向导安装 Prismanta", "Ready to install Prismanta"))
			if w.cleaned {
				ui.Text(t("升级文件已清理。", "Update file removed."))
			} else {
				ui.Text(t("安装前请先从卡根目录移除 G100DV15.bin。", "Remove G100DV15.bin from the card root before installation."))
			}
			hint(t("请先安全弹出存储卡。试用和安装均需用 USB 数据线连接相机。", "Safely eject the card first. Both setup options require a USB data cable."))
			return
		}
		if page.route == restoreStockRoute {
			heading(t("已恢复原厂系统", "Stock firmware restored"))
			if w.cleaned {
				ui.Text(t("机身固件版本 1.5。存储卡上的恢复文件已清理。", "Camera firmware version 1.5. Restore files removed from the SD card."))
			} else {
				ui.Text(t("确认机身固件已恢复至 1.5 后，请删除存储卡根目录的恢复包 G100DV15.bin，以免再次提示升级。", "After confirming the camera is back on version 1.5, remove the restore package G100DV15.bin from the SD card root to avoid another update prompt."))
			}
			if w.archive != "" {
				hint(t("资源和设置已保存在卡上的 ", "Library and settings saved on the card in ") + w.archive)
			}
		} else if page.route == installPersistentRoute {
			heading(t("Prismanta 安装完成", "Prismanta installed"))
			if w.bodyAlreadyPersistent {
				ui.Text(t("机身已安装持久化加载器，无需重复更新。关机后再开机即可自动加载。", "The persistent loader is already installed on this camera. Restart the camera to load Prismanta."))
			} else {
				ui.Text(t("机身固件版本仍为 1.5。装入这张存储卡，开机后即可使用 Prismanta。", "The camera firmware version remains 1.5. Restart with this card inserted to use Prismanta."))
			}
			hint(t("首次启动后固件会自动清理存储卡根目录的安装文件，不插存储卡时正常使用原厂系统。", "The firmware automatically removes the staged installer file on first startup. Without an SD card, the camera boots stock firmware."))
		} else if page.route == removeRoute {
			heading(t("已从存储卡移除固件", "Firmware removed from the SD card"))
			if w.reader {
				ui.Text(t("请安全弹出存储卡。", "Safely eject the SD card."))
			} else {
				ui.Text(t("存储卡已安全弹出，请拔下 USB 线。", "Storage ejected. Disconnect the USB cable."))
			}
			ui.Text(t("如之前使用 RAM 模式，请关机并重新装入电池以清除临时激活。", "If using RAM mode, power off and reinsert the battery to clear temporary activation.")).Style(s.FontWeight(s.Bold))
			hint(t("资源和设置已保存在卡上的 ", "Library and settings saved on the card in ") + w.archive)
			hint(t("此操作未更改机身固件。如需彻底卸载持久化，请选择「恢复原厂系统」。", "Camera firmware is unchanged. To remove a persistent loader, use Restore stock firmware."))
		} else if w.activated {
			heading(t("激活完成", "Activation complete"))
			ui.Text(t("关机后再开机，无需按住任何按键。", "Turn the camera off and on without holding any buttons.")).Style(s.FontWeight(s.Bold))
			if w.plan == nil {
				ui.Text(t("加载完成后，使用原来的快捷键打开菜单。", "Once Prismanta loads, use your usual shortcut to open the menu."))
				return
			}
			p := ui.Untrack(a.prefs.value)
			if w.plan.Existing && w.configuration.Peek() == 0 {
				p = w.plan.Preferences
			}
			if p.BootNotice != 2 {
				ui.Row().Style(row, s.AlignSelf(s.Start), s.Gap(7), s.Background(s.Hex("#101010")), s.BorderWidth(1), s.BorderColor(s.Hex("#868686")), s.Padding(6, 10)).Children(func() {
					ui.Icon(glyph("M2 8L6 12L14 4")).Style(s.TextColor(s.Hex("#ffde00")))
					ui.Text(lang(p.English).t("Prismanta 已加载", "Prismanta loaded")).Style(s.TextColor(s.Hex("#ffffff")))
				})
			}
			ui.Text(l.shortcut(p) + t(" 打开菜单。", " to open the menu."))
			hint(t("如需开机自动加载，请在向导中选择「安装（持久化）」。", "For automatic loading at startup, choose Install (Persistent)."))
		} else if w.restartRequired(page) {
			switch {
			case w.cardAction == rollingBack:
				heading(t("已回退至备份版本 ", "Restored backup ") + "v" + w.plan.Backup)
			case w.cardAction == toggling && page.disabled:
				heading(t("已暂时停用 Prismanta", "Prismanta disabled"))
			case w.cardAction == toggling:
				heading(t("已重新启用 Prismanta", "Prismanta enabled"))
			case !w.reader:
				heading(t("相机已安全弹出", "Camera safely ejected"))
			case w.configuration.Peek() == 1:
				heading(t("已写入固件并恢复默认配置", "Firmware written and defaults restored"))
			default:
				heading(t("固件已写入", "Firmware written"))
			}
			if w.reader {
				ui.Text(t("请安全弹出存储卡，装回相机后重新开机。", "Safely eject the SD card, put it back in the camera and restart the camera."))
			} else {
				ui.Text(t("请拔下 USB 线，关机后再开机。", "Disconnect USB and restart the camera."))
			}
			if page.disabled {
				hint(t("这张卡上的 Prismanta 将保持停用。可在「更新与管理存储卡」中重新启用。", "Prismanta stays disabled on this card. Use Update & manage SD card to enable it again."))
			}
		} else {
			if w.reader {
				heading(t("固件已写入", "Firmware written"))
			} else {
				heading(t("相机已安全弹出", "Camera safely ejected"))
			}
			if w.reader {
				ui.Text(t("安全弹出存储卡，装回已关机的相机后再开机。", "Safely eject the card, insert it while the camera is off, then switch it on."))
			} else if w.plan != nil && w.plan.Preferences.UpdateMode == film.Auto {
				ui.Text(t("请拔下 USB 线，回到取景画面后稍等片刻。若未自动加载，请打开 Prismanta 菜单。", "Disconnect USB and wait a moment in live view. If the firmware doesn't load automatically, open the Prismanta menu."))
			} else if w.plan != nil && w.plan.Preferences.UpdateMode == film.OnMenu {
				ui.Text(t("请拔下 USB 线，打开 Prismanta 菜单即可加载新固件。", "Disconnect USB and open the Prismanta menu to load the new firmware."))
			} else {
				ui.Text(t("请拔下 USB 线，在机身 Prismanta 菜单中选择「设置 → 系统 → 重新加载固件」。", "Disconnect USB and choose Settings → System → Reload firmware in the Prismanta menu."))
			}
		}
		if w.updatedLUTs > 0 {
			hint(l.lutUpdateResult(w.updatedLUTs))
		}
	}
}

func (w *installation) bootSummary(l lang) string {
	d, t := w.plan, l.t
	switch d.LastBoot {
	case "ok", "ok_bak":
		label := t("主程序已启动", "Main program")
		if d.LastBoot == "ok_bak" {
			label = t("已从备份启动", "Backup")
		}
		if d.BootVersion != "" {
			label += "  v" + d.BootVersion
		}
		return label
	case "safe", "skipped":
		return t("已跳过启动", "Startup skipped")
	case "starting", "starting_bak":
		return t("上次启动未完成", "Startup incomplete")
	case "failed", "ui_fail":
		return t("上次启动失败", "Startup failed")
	case "verify_fail":
		return t("启动检查未通过", "Startup check failed")
	case "disabled":
		return t("已停用", "Disabled")
	case "updated":
		return t("等待启动", "Awaiting startup")
	}
	return t("暂无记录", "No record")
}

func (a *studio) connectionStatus(l lang, st step) {
	w := a.setup
	t := l.t
	if a.dryRun && st == connect {
		ui.Text(t("已连接 LUMIX DC-G100D", "LUMIX DC-G100D connected")).Style(s.TextColor(s.Palette.Accent))
		return
	}
	ui.DynamicOn(w.status.Get, func(state string) {
		if state == "no-image" {
			ui.Text(t("未找到可用的 G100DLDR.BIN。请完整解压 ZIP 后启动 Studio，或手动选择固件。", "G100DLDR.BIN is missing or invalid. Extract the entire ZIP before starting Studio, or choose the firmware file.")).Style(muted)
			return
		}
		if state == "timeout" || state == "error" || state == "busy" {
			if state == "timeout" {
				ui.Text(t("尚未检测到相机。请检查 USB 连接后重试。", "No camera detected. Check the USB cable and retry.")).Style(muted)
			} else if state == "busy" {
				ui.Text(t("无法打开相机接口。请关闭占用相机的程序后重试。", "Cannot open the camera interface. Close other apps using the camera and retry.")).Style(muted)
			}
			ui.Button(t("重新检测", "Retry detection")).OnClick(func() { w.status.Set(""); a.monitor(st) })
			return
		}
		line := t("正在检测相机…", "Looking for your camera…")
		switch state {
		case "multiple":
			line = t("请仅连接一台相机。", "Connect one camera only.")
		case "interrupted":
			line = t("请重新进入工程模式。", "Restart the camera in service mode.")
		case "storage":
			line = t("请切换到工程模式。", "Switch to service mode.")
			if w.reactivating {
				line = t("请先在 Windows 中安全弹出相机，再进入工程模式。", "Safely eject the camera in Windows before entering service mode.")
			}
		case "remove":
			line = t("正在等待相机关机…", "Waiting for the camera to switch off…")
		}
		ui.Row().Style(row).Children(func() { ui.Spinner(); ui.Text(line).Style(muted) })
	})
}

func cameraDiagram(st step) {
	all := st != shortcut
	diagram := ui.MustParseSVG(embedded("studio/assets/g100d-fn4.svg"))
	ui.Box().Style(s.Width(404), s.Height(292), s.Background(s.Hex("#151618")), s.Radius(8)).Children(func() {
		ui.Image(diagram).Style(s.Width(404), s.Height(292))
		yellow := lcdYellow
		if !all {
			ui.Column().Style(s.Position(s.Absolute), s.Left(94), s.Top(170), s.Width(180), s.Background(s.Hex("#08090a")), s.TextColor(s.Hex("#efefef"))).Children(func() {
				for i, entry := range []string{"LVF/MON", "AFL/AEL", "Q.MENU"} {
					ui.Row().Style(s.Height(27), s.Align(s.Center), s.Padding(0, 9), s.FontWeight(s.Bold), s.When(i == 1, s.Background(yellow), s.TextColor(s.Hex("#111111")))).Children(func() {
						ui.Text([]string{"Fn3", "Fn4", "Fn2"}[i])
						ui.Box().Style(grow)
						ui.Text(entry)
					})
				}
			})
		}
		for i, p := range []struct {
			key        string
			x, y, from float32
		}{
			{"Fn4", 71, 100, 82}, {"WB", 344, 222, 264}, {"DISP", 346, 252, 264},
		} {
			if i > 0 && !all {
				break
			}
			ui.Box().Style(s.Position(s.Absolute), s.Left(p.x-9), s.Top(p.y-9), s.Width(18), s.Height(18), s.Radius(9), s.BorderWidth(2), s.BorderColor(yellow), s.Background(s.RGBA(255, 205, 20, .36)))
			x, start, width := p.from-58, p.from, p.x-p.from-9
			if i == 0 {
				x = p.x - 29
				ui.Box().Style(s.Position(s.Absolute), s.Left(p.x-1), s.Top(36), s.Width(2), s.Height(p.y-45), s.Background(yellow))
				width = 0
				p.y = 24
			}
			ui.Box().Style(s.Position(s.Absolute), s.Left(start), s.Top(p.y-1), s.Width(width), s.Height(2), s.Background(yellow))
			ui.Box().Style(s.Position(s.Absolute), s.Left(x), s.Top(p.y-12), s.Width(58), s.Height(24), s.Align(s.Center), s.Justify(s.Center), s.Background(yellow), s.Radius(3)).Children(func() {
				ui.Text(p.key).Style(s.TextColor(s.Hex("#181818")), s.FontSize(15), s.FontWeight(s.Bold))
			})
		}
	})
}

func (a *studio) installLibrary(l lang, hint func(string)) {
	t, w := l.t, a.setup
	options := []string{t("精选和收藏", "Featured + favorites"), t("全部", "All")}
	if w.initialPreset == customPreset {
		options = append(options, t("我的配置", "Custom"))
	}
	ui.Segmented(w.selection, options...).FillEqually().Label(t("资源组合", "Library"))
	ui.Text(func() string {
		shelf := a.installShelf()
		return summary(shelf, film.Included(shelf.LUTs), l)
	}).Style(muted)
	ui.Show(func() bool { return w.selection.Get() == allPreset }, func() {
		hint(t("部分照片格调需手动设置，或不受 G100D 支持。", "Some Photo Styles are manual or unavailable."))
	})
	if a.prefs.language.Peek() != option(bool(l)) {
		hint(t("机身菜单将使用英文，可返回「偏好」修改。", "The menu will use Chinese. Change it in Preferences."))
	}
}
