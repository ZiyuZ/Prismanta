package main

import (
	"strconv"

	"github.com/ZiyuZ/Prismanta/studio/camera"
	"github.com/ZiyuZ/Prismanta/studio/release"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *studio) welcomePage(l lang) {
	t := l.t
	ui.Column().Style(grow, s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Background)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(980), s.Padding(0, 44), s.Gap(38)).Children(func() {
			ui.Row().Style(row, s.Gap(55), reveal).Children(func() {
				ui.Image(a.camera).Style(grow, s.Height(356))
				ui.Column().Style(s.Width(394), s.Gap(10)).Children(func() {
					ui.Text("Prismanta Studio").Style(s.FontSize(38), s.FontWeight(s.Bold))
					ui.Text(t("LUMIX G100D 胶片模拟与 LUT 固件", "Film simulations and LUTs for LUMIX G100D")).Style(muted, s.FontSize(17))
					ui.Box().Style(s.Height(10))
					action := func(icon *ui.SVG, label string, run func(), primary bool) {
						ui.ButtonBase().Label(label).Style(flatButton, s.Direction(s.Horizontal), s.Height(54), s.Radius(6), s.Padding(0, 16), s.Gap(14),
							s.When(primary, s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)), s.FocusVisible(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)), s.Pressed(s.Background(s.Palette.SurfacePressed), s.TextColor(s.Palette.Text)))).OnClick(run).Children(func() {
							ui.Icon(icon).Style(s.Width(21), s.Height(21))
							ui.Text(label).Style(grow, s.FontSize(17), s.When(primary, s.FontWeight(s.Bold)))
							ui.Icon(arrowIcon)
						})
					}
					action(installIcon, t("安装与管理", "Install & Manage"), a.openInstaller, true)
					action(filmIcon, t("胶片模拟", "Film simulations"), func() { a.page.Set(1); a.enterStudio() }, false)
					action(cubeIcon, t("LUT 库", "LUT library"), func() { a.page.Set(2); a.enterStudio() }, false)
				})
			})
			ui.Column().Style(s.Gap(16)).Children(func() {
				rule()
				ui.Row().Style(row).Children(func() {
					if a.path != "" {
						a.invertedSetting(t("下次跳过欢迎页", "Skip welcome next time"), &a.settings.ShowWelcome)
					} else {
						ui.Text(t("本次不保存偏好", "Temporary preferences")).Style(muted)
					}
					ui.Box().Style(grow)
					ui.Text("v" + release.Version).Style(muted)
					divider()
					command(panelIcon, t("进入 Studio", "Open Studio"), a.enterStudio)
				})
			})
		})
	})
}

func (a *studio) installSteps(l lang, page wizardPage) {
	model := "LUMIX DC-G100D  ·  V1.5 / MC3231"
	heading, labels, index := page.steps(l, a.setup.reader)
	ui.Column().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
		ui.Text(heading).Style(s.FontSize(26), s.FontWeight(s.Bold))
		ui.Text(model).Style(s.FontSize(15), muted)
		if page.step == chooseAction {
			command(nil, l.t("如何查看或升级原厂固件？", "Check or update Panasonic firmware"), func() { a.beginIntent(intentOfficial) }).Style(s.TextColor(s.Palette.Accent))
		}
	})
	if len(labels) == 0 {
		return
	}
	ui.Row().Style(s.Height(64)).Children(func() {
		for i, label := range labels {
			ui.Column().Style(grow, s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
					line := func(show, done bool) {
						ui.Box().Style(grow, s.Height(2), s.When(show, s.Background(s.Palette.Border), s.When(done, s.Background(s.Palette.Accent))))
					}
					line(i > 0, i <= index)
					ui.Box().Style(s.Width(30), s.Height(30), s.Radius(15), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Surface),
						s.BorderWidth(1), s.BorderColor(s.Palette.Border), muted,
						s.When(i == index, s.Background(s.Palette.Text), s.BorderColor(s.Palette.Text), s.TextColor(s.Palette.Background)),
						s.When(i < index, s.TextColor(s.Palette.Accent), s.BorderColor(s.Palette.Accent))).Children(func() {
						if i < index {
							ui.Icon(glyph("M3 8L6.5 11.5L13 4.5"))
						} else {
							ui.Text(strconv.Itoa(i+1)).Style(s.FontSize(14), s.FontWeight(s.Bold))
						}
					})
					line(i < len(labels)-1, i < index)
				})
				ui.Text(label).Style(s.FontSize(14), muted, s.When(i == index, s.TextColor(s.Palette.Text), s.FontWeight(s.Bold)))
			})
		}
	})
}

func (a *studio) firmwareFileButton(l lang) ui.Element {
	if developmentBuild && a.setup.plan != nil {
		w := a.setup
		ui.DynamicOn(a.firmware.Get, func(v string) {
			if v != "" && v != w.plan.Version && release.FirmwareBase(v) != v {
				command(nil, l.t("使用最新编译版", "Use latest build"), func() {
					if a.writing || w != a.setup || w.task.Peek() != idle {
						return
					}
					a.chooseSource(nil)
				})
			}
		})
	}
	return command(folderIcon, l.t("选择固件文件", "Choose firmware"), a.pickFirmware)
}

func (a *studio) installFooter(l lang, page wizardPage) {
	w, t, st := a.setup, l.t, page.step
	height := s.Height(38)
	button := s.Of(height, s.Padding(0, 18), s.FontSize(15))
	textButton := func(icon *ui.SVG, label string, run func()) {
		command(icon, label, run).Style(height)
	}
	primary := func(label string, run func()) {
		ui.PrimaryButton(label).Style(button).OnClick(run)
	}
	exit := a.enterStudio
	if a.dryRun {
		exit = a.openInstaller
	}
	ui.Row().Style(row, s.Height(40), reveal).Children(func() {
		switch st {
		case chooseAction:
			if !a.dryRun {
				textButton(backIcon, t("返回 Studio", "Back to Studio"), a.enterStudio)
			}
		case connect:
			if page.route == restoreStockRoute {
				textButton(backIcon, t("返回", "Back"), func() { a.flow.Set(restoreReview) })
			} else if page.route == officialRoute {
				textButton(backIcon, t("返回", "Back"), func() { a.beginIntent(intentOfficial) })
			} else {
				textButton(backIcon, t("返回", "Back"), a.openInstaller)
			}
		case officialReview:
			textButton(backIcon, t("返回", "Back"), func() { w.reader = false; w.plan = nil; w.status.Set(""); a.flow.Set(connect) })
		case restoreReview, officialVersion:
			textButton(backIcon, t("返回", "Back"), a.openInstaller)
		case review:
			textButton(backIcon, t("返回", "Back"), a.openInstaller)
		case manageCard:
			textButton(backIcon, t("返回", "Back"), a.openInstaller)
		case prepareResources:
			textButton(backIcon, t("返回", "Back"), a.cancelResourcePreparation)
		case service:
			if page.route == reactivateRoute {
				textButton(backIcon, t("返回", "Back"), a.openInstaller)
			} else if !a.dryRun {
				textButton(backIcon, t("返回 Studio", "Back to Studio"), a.enterStudio)
			} else {
				textButton(backIcon, t("返回首页", "Back to start"), a.openInstaller)
			}
		case cameraUpdate:
			if page.route == officialRoute {
				break
			}
			textButton(backIcon, t("返回", "Back"), func() {
				if w.restoring {
					a.flow.Set(restoreReview)
				} else {
					a.startService()
				}
			})
		default:
			if st != complete && st != cleanupCard && st != cardWritten {
				if a.dryRun {
					textButton(backIcon, t("返回首页", "Back to start"), a.openInstaller)
				} else {
					textButton(backIcon, t("返回 Studio", "Back to Studio"), a.enterStudio)
				}
			}
		}

		ui.Box().Style(grow)

		switch st {
		case chooseAction:
			// All actions are presented directly in the main panel.
		case connect:
			if a.dryRun {
				if w.intent.allowsReader() {
					textButton(nil, t("使用读卡器", "Use card reader"), func() { a.previewConnectCard(true) })
				}
				primary(t("下一步", "Next"), func() { a.previewConnectCard(false) })
				return
			}
			if page.route != restoreStockRoute && page.route != officialRoute {
				a.firmwareFileButton(l).Style(height)
			}
			if w.intent.allowsReader() {
				textButton(nil, t("使用读卡器", "Use card reader"), a.chooseReader)
			}
		case officialVersion:
			primary(t("低于 V1.5，下载官方 V1.5 固件", "Below V1.5 — Download Panasonic V1.5 firmware"), a.prepareOfficial)
		case officialReview:
			primary(t("将官方固件写入存储卡", "Write Panasonic firmware to card"), a.stageOfficial)
		case restoreReview:
			primary(t("下一步，连接相机", "Next: Connect camera"), func() {
				w.status.Set("")
				a.flow.Set(connect)
			})
		case prepareResources:
			if a.dryRun {
				ui.DynamicOn(w.resourcePhase.Get, func(phase string) {
					if phase == "error" {
						primary(t("重试下载", "Retry download"), a.previewPrepareResources)
					} else if phase == "downloading" {
						textButton(nil, t("模拟下载中断", "Simulate interruption"), func() {
							w.generation++
							w.resourceErr.Set(t("演练模式下已模拟网络中断。", "Simulated network interruption."))
							w.resourcePhase.Set("error")
						})
					}
				})
				return
			}
			textButton(nil, t("打开官方下载页", "Open Panasonic page"), func() { openExternalURL(camera.OfficialPageURL) })
			textButton(folderIcon, t("选择本地文件", "Choose local file"), a.pickOfficialFirmwareFile)
			ui.Show(func() bool { return w.resourcePhase.Get() == "error" }, func() {
				primary(t("重试下载", "Retry download"), a.startResourceDownload)
			})
		case cameraUpdate:
			if page.route == officialRoute {
				primary(t("已重启并确认机身为 V1.5", "Restarted and verified V1.5"), a.finishCameraUpdate)
			} else if w.restoring {
				if !w.restoreStageKey {
					textButton(nil, t("无法更新？", "Update rejected?"), a.restoreViaService)
				}
				primary(t("相机已重启，下一步", "Camera restarted, next"), a.finishCameraUpdate)
			} else {
				primary(t("相机已重启，完成", "Camera restarted, finish"), a.finishCameraUpdate)
			}
		case cleanupCard:
			textButton(nil, t("稍后清理", "Clean up later"), func() { a.flow.Set(complete) })
			if page.route == officialRoute {
				primary(t("清理升级文件", "Remove update file"), a.cleanOfficial)
				return
			}
			primary(t("清理恢复文件", "Remove restore files"), a.cleanupRestoreCard)
		case manageCard:
			if !page.canManage {
				primary(t("返回选择安装", "Back to install"), a.openInstaller)
				return
			}
			a.cardTools(l, page)
			if page.newer {
				primary(t("完成", "Done"), exit)
			}
		case review:
			if page.route == installPersistentRoute {
				primary(t("下一步，准备固件", "Next: Prepare firmware"), a.startPersistentInstall)
				return
			}
			ui.DynamicOn(w.configuration.Get, func(choice int) {
				if w.plan != nil && w.plan.Existing && choice == 1 {
					primary(t("写入固件并恢复默认配置", "Write firmware and restore defaults"), a.deploy)
					return
				}
				if w.plan != nil && w.plan.Existing {
					primary(t("写入固件并继续", "Write firmware & continue"), a.deploy)
				} else {
					primary(t("写入固件和资源", "Write firmware and library"), a.deploy)
				}
			})
		case eject:
			textButton(nil, t("已手动弹出", "Ejected manually"), a.afterEject)
			primary(t("重试弹出", "Retry eject"), a.ejectCamera)
		case shortcut:
			if w.persistent {
				primary(t("已确认，进入工程模式", "Confirm and continue"), a.startService)
			} else {
				primary(t("已确认，开始激活", "Confirm and activate"), a.startService)
			}
		case service:
			if a.dryRun {
				primary(t("已进入工程模式", "Service mode ready"), func() {
					if w.persistent || w.restoring {
						a.previewTask(preparingBody)
					} else {
						a.previewTask(activating)
					}
				})
			}
		case driver:
			textButton(nil, t("重新检测", "Detect again"), a.startService)
			primary(t("安装驱动", "Install driver"), a.bindDriver)
		case cardWritten:
			textButton(nil, t("继续调整", "Continue editing"), exit)
			primary(t("安全弹出", "Eject safely"), a.ejectCamera)
		case complete:
			if page.route == officialRoute {
				primary(t("返回安装与管理", "Back to Install & Manage"), a.openInstaller)
				return
			}
			if page.route == installRAMRoute && !page.disabled {
				textButton(nil, t("重启后未加载？重新激活", "Reactivate after restart"), a.reactivate)
			}
			if a.dryRun {
				textButton(nil, t("返回向导首页", "Back to wizard"), a.openInstaller)
			}
			primary(t("完成", "Done"), exit)
		}
	})
}
