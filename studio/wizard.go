package main

import (
	"fmt"

	"github.com/ZiyuZ/Prismanta/studio/film"
	"github.com/ZiyuZ/Prismanta/studio/release"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *studio) wizard(l lang, st step) {
	ui.Row().DragWindow().Style(row, s.Height(44), s.Padding(0, 0, 0, 14)).Children(func() {
		ui.Image(a.logo).Style(s.Width(24), s.Height(24))
		ui.Text("Prismanta Studio").Style(s.FontWeight(s.Bold))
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
			a.installSteps(l, st)
			w := a.setup
			ui.DynamicOn(w.task.Get, func(task installOperation) {
				ui.Row().Style(row, s.MinHeight(334), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(9), s.Padding(20), s.Gap(30)).Children(func() {
					if task != idle {
						w.taskPanel(l, task)
						return
					}
					ui.Column().Style(installEnter(-6), s.Width(404), s.Align(s.Center)).Children(func() {
						switch st {
						case connect:
							usbDiagram(l)
						case shortcut, service, driver:
							cameraDiagram(st != shortcut)
						default:
							ui.Image(a.camera).Style(s.Width(404), s.Height(292))
						}
					})
					ui.Column().Style(grow, installEnter(13), s.Gap(13), s.FontSize(16), s.When(st == review && w.firstInstall(), s.Gap(8))).Children(func() {
						a.installContent(l, st)
					})
				})
				if task == idle {
					a.installFooter(l, st)
				} else {
					ui.Box().Style(s.Height(40))
				}
			})
		})
	})
	if st == connect || st == service {
		a.monitor(st)
	}
}

func (w *installation) taskPanel(l lang, task installOperation) {
	t := l.t
	label, detail := "", t("请保持 USB 连接，勿关闭相机。", "Keep the camera on and connected via USB.")
	checking := t("正在检查相机…", "Checking camera…")
	if w.reader && task != activating && task != binding {
		checking = t("正在检查存储卡…", "Checking SD card…")
		detail = t("请勿移除存储卡。", "Do not remove the SD card.")
	}
	switch task {
	case toggling:
		label = t("正在保存启动设置", "Saving startup settings")
	case rollingBack:
		label = t("正在恢复备份固件", "Restoring firmware backup")
	case removing:
		label = t("正在移除固件", "Removing firmware")
	case deploying:
		label = t("正在写入固件和资源", "Writing firmware and library")
		if w.plan.Existing && w.configuration.Peek() == 0 {
			label = t("正在写入固件", "Writing firmware")
		}
	case activating:
		label = t("正在激活 Prismanta", "Activating Prismanta")
	case ejecting:
		label = t("正在安全弹出相机", "Ejecting camera")
	case binding:
		label = t("正在安装 WinUSB", "Installing WinUSB")
		detail = t("请在 Windows 提示中确认安装。", "Approve the installation in the Windows prompt.")
	}
	ui.Column().Style(grow, installEnter(8), s.Align(s.Center), s.Gap(18)).Children(func() {
		ui.Text(label).Style(s.FontSize(22), s.FontWeight(s.Bold))
		ui.Column().Style(s.Width(396), s.Gap(9)).Children(func() {
			ui.ProgressBar(func() float64 {
				p := w.transferred.Get()
				if p.Total == 0 || p.Done == p.Total {
					return -1
				}
				return float64(p.Done) / float64(p.Total)
			}).Style(s.Width(s.Fill), s.Height(7))
			if task == activating || task == deploying {
				ui.Text(func() string {
					p := w.transferred.Get()
					switch {
					case p.Total == 0:
						return checking
					case task == deploying && p.Done == p.Total:
						return t("正在完成写入…", "Finishing write…")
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

func (a *studio) installContent(l lang, st step) {
	t, w := l.t, a.setup
	heading := func(label string) { ui.Text(label).Style(s.FontSize(22), s.FontWeight(s.Bold)) }
	hint := func(label string) { ui.Text(label).Style(muted, s.FontSize(15)) }
	switch st {
	case connect:
		heading(t("通过 USB 连接相机", "Connect via USB"))
		ui.Text(t("打开相机并连接 USB 数据线。", "Turn on your camera and connect the USB cable."))
		ui.Text(t("选择 PC (Storage)，按 MENU/SET 确认。", "Select PC (Storage) and press MENU/SET.")).Style(s.FontWeight(s.Bold))
		hint(t("首次安装时，请在写入完成后按提示进入工程模式。", "For a first installation, follow the prompts to enter service mode after writing the firmware."))
		a.connectionStatus(l, st)
		ui.Dynamic(func() {
			if image := w.image.Get(); image != nil {
				hint("Prismanta v" + release.Firmware(image))
			}
		})
	case review:
		d := w.plan
		same, newerOnCard := w.sameVersion(), release.Newer(d.Installed, d.Version)
		version := d.Target.Drive + "   Prismanta v" + d.Version
		switch {
		case same:
			heading(fmt.Sprintf(t("卡上已安装 v%s", "v%s is installed on the card"), d.Installed))
			version = t("存储卡   ", "SD card   ") + d.Target.Drive
		case newerOnCard:
			heading(t("卡上固件版本较新", "Newer firmware on card"))
			version = d.Target.Drive + "   Prismanta v" + d.Installed
		case d.Update:
			heading(t("确认更新内容", "Confirm update"))
			version = d.Target.Drive + "   v" + d.Installed + "  →  v" + d.Version
		case d.Existing && d.Installed == "":
			heading(t("修复存储卡固件", "Repair card firmware"))
		default:
			heading(t("确认安装内容", "Confirm installation"))
		}
		ui.Row().Style(row, s.Height(30)).Children(func() {
			ui.Text(version).Style(grow)
			if !w.reader || newerOnCard {
				ui.Show(func() bool { return w.configuration.Get() == 0 }, func() { a.firmwareFileButton(l) })
			}
		})
		if w.firstInstall() {
			modes := ui.Segmented(ui.NewSignal(0), t("RAM 体验模式", "RAM trial"), t("持久化模式", "Persistent")).FillEqually()
			modes.Label(t("安装模式", "Installation mode"))
			modes.Choice(1).Disabled(true)
			hint(t("仅在内存中临时激活。深度休眠或断电后可能需要重新激活，卡上的资源和设置会保留。", "Deep sleep or power loss may end temporary activation. Your library and settings stay on the SD card."))
			a.installLibrary(l, hint)
			return
		}
		if d.Existing {
			if !newerOnCard {
				ui.Segmented(w.configuration, t("保留现有配置", "Keep current settings"), t("恢复最新默认配置", "Restore latest defaults")).FillEqually().Label(t("配置", "Configuration"))
				ui.DynamicOn(w.configuration.Get, func(choice int) {
					if choice == 1 {
						hint(t("相机和 Studio 将恢复本版精选胶片、LUT 和默认机身偏好。菜单为中文，快捷键为短按 Fn4。", "Restore featured films, LUTs and camera preferences in Studio and on the camera. The menu will use English. Press Fn4 to open it."))
						hint(t("移除自选 LUT 和未同步的调整，保留照片和源文件。", "Added LUTs and unsynced edits will be removed. Photos and source files are kept."))
						return
					}
					language := t("中文", "Chinese")
					if d.Preferences.English {
						language = t("英文", "English")
					}
					hint(fmt.Sprintf(t("保留机身的胶片、LUT 和偏好，菜单仍为%s。", "Keep camera films, LUTs and preferences. The menu stays in %s."), language))
					if d.Disabled || d.NeedsRecovery() {
						hint(w.bootSummary(l) + t("。请查看「存储卡管理」。", ". Open Manage SD card for details."))
					} else if same {
						w.pendingHint(l, hint)
					} else if d.Pending {
						hint(t("卡上的固件仍待机身加载。", "The camera has yet to load the firmware on the card."))
					}
				})
				ui.Switch(w.backup, t("写入时备份原固件和启动配置", "Back up firmware and boot settings on write"))
			}
		} else {
			a.installLibrary(l, hint)
		}
		if !d.Update {
			hint(t("仅适用于 DC-G100D V1.5 / MC3231。临时激活可能随断电失效。", "DC-G100D V1.5 / MC3231 only. Activation may be lost after power-off."))
		}
		if newerOnCard {
			hint(t("无法写入较旧版本。请选择新版固件，或返回「偏好」检查更新。", "You can’t install an older version. Choose a newer firmware file or check for updates in Preferences."))
		}
	case manageCard:
		d := w.plan
		heading(t("存储卡管理", "Manage SD card"))
		field := func(name, value string) {
			ui.Row().Style(row).Children(func() {
				ui.Text(name).Style(muted, grow)
				ui.Text(value)
			})
		}
		program := d.Target.Drive + "   v" + d.Installed
		if d.Installed == "" {
			status := t("缺失", "Missing")
			if d.Corrupted {
				status = t("已损坏", "Damaged")
			}
			program = d.Target.Drive + "   " + status
		}
		field(t("主程序", "Main program"), program)
		backup := t("无可用备份", "No usable backup")
		if d.Backup != "" {
			backup = "v" + d.Backup
		}
		field(t("备份", "Backup"), backup)
		field(t("启动记录", "Boot record"), w.bootSummary(l))
		rule()
		switch {
		case !d.CanPause:
			hint(t("当前卡上版本不支持暂时停用。请先写入支持此功能的固件。", "This version does not support disabling startup. Write a supported version first."))
		case d.Disabled:
			hint(t("这张卡已停用。重新启用后，设置将在下次启动时生效。", "This card is disabled. Enabling it takes effect at the next startup."))
		case d.NeedsRecovery() && d.CanRollback:
			hint(t("可回退至备份，保留胶片、LUT 和机身偏好。", "Restore the backup without changing films, LUTs or camera preferences."))
		default:
			hint(t("仅管理这张卡上的 Prismanta，不更改机身固件。", "Changes affect only this SD card. Camera firmware is unchanged."))
		}
	case eject:
		heading(t("请安全弹出相机", "Safely eject your camera"))
		hint(t("请关闭占用存储卡的窗口，重试或使用 Windows 安全弹出。", "Close any windows using the card and retry or eject through Windows."))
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
			ui.Text(t("确认相机中已插入装有 Prismanta 的存储卡。关闭相机，连接 USB 数据线。", "Make sure the SD card with Prismanta is in the camera. Turn the camera off and connect USB."))
			hint(t("重新激活不会更改卡上的固件和设置。", "Reactivation leaves the firmware and settings on the card unchanged."))
		} else {
			ui.Text(t("保持 USB 连接，关闭相机，保留电池。", "Keep USB connected. Turn the camera off and leave the battery in place."))
		}
		ui.Text(t("按住 Fn4 + WB + DISP 开机，随后松开按键。", "Hold Fn4 + WB + DISP while switching on, then release the buttons.")).Style(s.FontWeight(s.Bold))
		hint(t("相机可能显示正常拍摄画面。检测到工程模式后将自动激活。", "The normal shooting screen may appear. Activation starts automatically when Studio detects service mode."))
		a.connectionStatus(l, st)
	case driver:
		heading(t("安装 WinUSB 驱动", "Install WinUSB"))
		ui.Text(t("工程模式需要 Windows 自带的 WinUSB。仅驱动安装程序需要管理员权限。未使用正式签名时，安装程序会临时信任本机生成的证书，完成后将其移除。", "Service mode requires Windows WinUSB. Only driver setup requires administrator access. For locally signed packages, setup temporarily trusts a generated certificate and removes it after installation."))
		hint(t("若安装失败，可用 Zadig 为 04DA:2370 绑定 WinUSB。请勿选择存储模式 2372。", "If setup fails, use Zadig for 04DA:2370 only. Do not select storage mode 2372."))
	case complete:
		if w.archive != "" {
			heading(t("已从存储卡移除固件", "Firmware removed from the SD card"))
			if w.reader {
				ui.Text(t("请安全弹出存储卡。", "Safely eject the SD card."))
			} else {
				ui.Text(t("存储卡已安全弹出，请拔下 USB 线。", "Storage ejected. Disconnect the USB cable."))
			}
			ui.Text(t("关闭相机，待指示灯熄灭后取出电池再装回，以清除临时激活。", "Turn off the camera. Once the indicator goes out, remove and reinsert the battery to clear temporary activation.")).Style(s.FontWeight(s.Bold))
			hint(t("资源和设置已保存在卡上的 ", "Library and settings saved on the card in ") + w.archive)
			hint(t("此操作未更改机身固件。", "Camera firmware is unchanged."))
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
			hint(t("可在机身设置或 Studio 偏好中更改快捷键。", "Change the shortcut on the camera or in Studio preferences."))
		} else if w.cardAction != idle || w.cardDisabled() || w.plan != nil && w.plan.NeedsRecovery() {
			switch {
			case w.cardAction == rollingBack:
				heading(t("已回退至备份版本 ", "Restored backup ") + "v" + w.plan.Backup)
			case w.cardAction == toggling && w.cardDisabled():
				heading(t("已暂时停用 Prismanta", "Prismanta disabled"))
			case w.cardAction == toggling:
				heading(t("已重新启用 Prismanta", "Prismanta enabled"))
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
			if w.cardDisabled() {
				hint(t("这张卡上的 Prismanta 将保持停用。可在「存储卡管理」中重新启用。", "Prismanta stays disabled on this card. Use Manage SD card to enable it again."))
			}
		} else {
			if w.configuration.Peek() == 1 {
				heading(t("已写入固件并恢复默认配置", "Firmware written and defaults restored"))
			} else if w.sameVersion() && w.plan.Pending {
				heading(t("等待机身加载固件", "Ready to load on the camera"))
			} else {
				heading(t("固件已写入", "Firmware written"))
			}
			if w.reader {
				ui.Text(t("安全弹出存储卡，插回已开机的相机以加载新固件。", "Safely eject the card and insert it into the powered-on camera to load the firmware."))
			} else if w.plan != nil && w.plan.Preferences.UpdateMode == film.Off {
				ui.Text(t("拔下 USB 线，在机身 Prismanta 设置中选择「重载固件」。", "Disconnect USB and choose Reload firmware in Prismanta settings on the camera."))
			} else {
				ui.Text(t("拔下 USB 线并打开 Prismanta 菜单。根据机身设置，固件将提示或自动重载。", "Disconnect USB and open the Prismanta menu. Reload will be prompted or automatic according to camera settings."))
			}
		}
	}
}

func (w *installation) bootSummary(l lang) string {
	d, t := w.plan, l.t
	switch d.LastBoot {
	case "ok", "ok_bak":
		label := t("主程序已启动", "Main program started")
		if d.LastBoot == "ok_bak" {
			label = t("已从备份启动", "Started from backup")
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
	ui.DynamicOn(w.status.Get, func(state string) {
		if state == "no-image" {
			ui.Text(t("未找到本机固件。请选择固件文件，或直接重新激活。", "No local firmware found. Choose a firmware file or reactivate Prismanta.")).Style(muted)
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
func usbDiagram(l lang) {
	t := l.t
	ui.Column().Style(s.Width(404), s.Height(270), s.Padding(14), s.Radius(6), s.Background(s.Hex("#09090a")), s.TextColor(s.Hex("#ffffff"))).Children(func() {
		ui.Row().Style(row).Children(func() {
			ui.Text(t("USB模式", "USB Mode")).Style(grow, s.TextColor(s.Hex("#409dff")), s.FontSize(18))
			ui.Icon(glyph("M1 5H13V11H1Z M15 7V9 M4 7V9 M7 7V9 M10 7V9")).Style(s.Width(30), s.Height(30))
		})
		ui.Box().Style(grow)
		ui.Column().Style(s.Width(292), s.AlignSelf(s.Center), s.Background(s.Hex("#28282a")), s.BorderWidth(1), s.BorderColor(s.Hex("#87878a"))).Children(func() {
			for i, name := range []string{t("请选择USB模式", "Select USB mode"), "PC (Storage)", "PC (Webcam)"} {
				ui.Row().Style(s.Height(42), s.Align(s.Center), s.Justify(s.Center), s.When(i == 1, s.Background(s.Hex("#ffde00")), s.TextColor(s.Hex("#111111")))).Children(func() { ui.Text(name).Style(s.FontSize(18)) })
			}
		})
		ui.Box().Style(grow)
	})
}
func cameraDiagram(all bool) {
	diagram := ui.MustParseSVG(embedded("studio/assets/g100d-fn4.svg"))
	ui.Box().Style(s.Width(404), s.Height(292), s.Background(s.Hex("#151618")), s.Radius(8)).Children(func() {
		ui.Image(diagram).Style(s.Width(404), s.Height(292))
		yellow := s.Hex("#ffde00")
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

func (w *installation) pendingHint(l lang, hint func(string)) {
	d, t := w.plan, l.t
	switch {
	case d.Pending && w.reader:
		hint(t("固件待机身加载。请安全弹出存储卡，插回已开机的相机。", "To load the pending update, safely eject the SD card and insert it into the powered-on camera."))
	case !d.Update:
		hint(t("固件待首次加载。请确认 Fn4 已设为 AF/AE LOCK，再选择「重新激活」。", "Before the first startup, assign AF/AE LOCK to Fn4 and choose Reactivate."))
	case d.Pending && d.Preferences.UpdateMode == film.Off:
		hint(t("固件待机身加载。选择「安全弹出」，断开 USB 后在 Prismanta 设置中选择「重载固件」。", "Choose Eject, disconnect USB, then select Reload firmware in Prismanta settings."))
	case d.Pending:
		hint(t("固件待机身加载。选择「安全弹出」，断开 USB 后打开 Prismanta 菜单。", "To load the pending update, choose Eject, disconnect USB and open the Prismanta menu."))
	}
	if !w.reader && d.Update {
		hint(t("若开机后未加载 Prismanta，可直接重新激活。", "If Prismanta doesn't load at startup, choose Reactivate."))
	}
}

func (a *studio) installLibrary(l lang, hint func(string)) {
	t, w := l.t, a.setup
	options := []string{t("精选", "Featured"), t("全部", "All")}
	if developmentBuild {
		options = append(options, t("格调测试", "Style test"))
	}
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
	if developmentBuild {
		ui.Show(func() bool { return w.selection.Get() == styleTestPreset }, func() {
			hint(t("测试 V-Log L 时，请在机身上手动选择该格调。", "Select V-Log L on the camera to test it."))
		})
	}
	if a.prefs.language.Peek() != option(bool(l)) {
		hint(t("机身菜单将使用英文，可返回「偏好」修改。", "The menu will use Chinese. Change it in Preferences."))
	}
}
