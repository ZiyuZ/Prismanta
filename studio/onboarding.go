package main

import (
	"strconv"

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
					action(installIcon, t("安装 Prismanta", "Install Prismanta"), a.openInstaller, true)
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
					ui.Text("v" + release.Studio).Style(muted)
					divider()
					command(panelIcon, t("进入 Studio", "Open Studio"), a.enterStudio)
				})
			})
		})
	})
}

func (a *studio) installSteps(l lang, st step) {
	t := l.t
	w := a.setup
	labels := []string{t("连接相机", "Connect"), t("写入固件", "Install"), t("功能键设置", "Fn button setup"), t("工程模式", "Service mode"), t("完成安装", "Finish")}
	if w.reader {
		labels[0] = t("选择存储卡", "Select card")
	}
	index := map[step]int{review: 1, manageCard: 1, eject: 1, shortcut: 2, service: 3, driver: 3, complete: 4}[st]
	heading := t("安装 Prismanta 固件", "Install Prismanta firmware")
	if w.reactivating {
		heading = t("重新激活 Prismanta", "Reactivate Prismanta")
		labels = []string{labels[3], t("激活完成", "Finish")}
		index = option(st == complete)
		if w.plan != nil && !w.reader {
			labels = append([]string{t("安全弹出", "Eject")}, labels...)
			index += option(st != eject)
		}
	} else if w.archive != "" {
		heading = t("移除 Prismanta 固件", "Remove Prismanta firmware")
		labels = []string{labels[0], t("移除固件", "Remove"), t("移除完成", "Finish")}
		index = min(index, 2)
	} else if st == manageCard || w.cardAction != idle || w.sameVersion() || st == review && release.Newer(w.plan.Installed, w.plan.Version) {
		heading = t("管理 Prismanta 固件", "Manage Prismanta firmware")
		labels = []string{labels[0], t("选择操作", "Choose action"), t("完成", "Finish")}
		index = min(index, 2)
	} else if w.plan != nil && w.plan.Update && !w.activated && (st == review || st == eject || st == complete) {
		heading = t("更新 Prismanta 固件", "Update Prismanta firmware")
		labels = []string{labels[0], t("更新固件", "Update"), labels[4]}
		index = min(index, 2)
	}
	ui.Column().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
		ui.Text(heading).Style(s.FontSize(26), s.FontWeight(s.Bold))
		model := "LUMIX DC-G100D"
		if st == review && w.firstInstall() {
			model += "  ·  V1.5 / MC3231"
		}
		ui.Text(model).Style(s.FontSize(15), muted)
	})
	ui.Row().Style(s.Height(64)).Children(func() {
		for i, label := range labels {
			ui.Column().Style(grow, s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					line := func(show, done bool) {
						ui.Box().Style(grow, s.Height(2), s.When(show, s.Background(s.Palette.Border), s.When(done, s.Background(s.Palette.Accent))))
					}
					line(i > 0, i <= index)
					ui.Box().Style(s.Width(32), s.Height(32), s.Radius(16), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Surface),
						s.BorderWidth(1), s.BorderColor(s.Palette.Border), muted,
						s.When(i == index, s.Background(s.Palette.Text), s.BorderColor(s.Palette.Text), s.TextColor(s.Palette.Background)),
						s.When(i < index, s.TextColor(s.Palette.Accent), s.BorderColor(s.Palette.Accent))).Children(func() {
						if i < index {
							ui.Icon(glyph("M3 8L6.5 11.5L13 4.5"))
						} else {
							ui.Text(strconv.Itoa(i+1)).Style(s.FontSize(15), s.FontWeight(s.Bold))
						}
					})
					line(i < len(labels)-1, i < index)
				})
				ui.Text(label).Style(s.FontSize(15), muted, s.When(i == index, s.TextColor(s.Palette.Text), s.FontWeight(s.Bold)))
			})
		}
	})
}

func (a *studio) firmwareFileButton(l lang) {
	command(folderIcon, l.t("选择固件文件", "Choose firmware"), a.pickFirmware)
}

func (a *studio) installFooter(l lang, st step) {
	w, t := a.setup, l.t
	ui.Row().Style(row, s.Height(40), reveal).Children(func() {
		if st == manageCard {
			command(glyph("M10.5 3L5.5 8L10.5 13"), t("返回", "Back"), func() { a.flow.Set(review) })
			divider()
			command(trashIcon, t("移除固件…", "Remove firmware…"), a.confirmRemoval).Style(s.TextColor(dangerText))
		} else if st != complete {
			command(glyph("M10.5 3L5.5 8L10.5 13"), t("返回 Studio", "Back to Studio"), a.enterStudio)
		}
		if st == review && (w.plan.Installed != "" || w.plan.CanRollback || w.plan.Corrupted) {
			ui.Show(func() bool { return w.configuration.Get() == 0 }, func() {
				divider()
				command(settingsIcon, t("存储卡管理", "Manage SD card"), func() { a.flow.Set(manageCard) })
			})
		}
		ui.Box().Style(grow)
		primary := func(label string, run func()) {
			ui.PrimaryButton(label).Style(s.Height(38), s.Padding(0, 18), s.FontSize(15)).OnClick(run)
		}
		reactivate := t("重新激活", "Reactivate")
		switch st {
		case connect:
			a.firmwareFileButton(l)
			command(nil, t("通过读卡器更新", "Use card reader"), a.chooseReader)
			ui.Button(reactivate).OnClick(a.reactivate)
		case manageCard:
			if w.plan.CanRollback {
				ui.Button(t("回退至备份…", "Restore backup…")).OnClick(func() { a.confirmCardAction(rollingBack) })
			}
			if w.plan.CanPause {
				label := t("暂时停用…", "Disable…")
				if w.plan.Disabled {
					label = t("重新启用…", "Enable…")
				}
				primary(label, func() { a.confirmCardAction(toggling) })
			}
		case review:
			d := w.plan
			same, newerOnCard := w.sameVersion(), release.Newer(d.Installed, d.Version)
			canReactivate := !w.reader && d.Installed != "" && d.Existing && !d.Disabled && !d.NeedsRecovery()
			ui.DynamicOn(w.configuration.Get, func(choice int) {
				if choice == 1 {
					primary(t("写入固件并恢复默认配置", "Write firmware and restore defaults"), a.deploy)
					return
				}
				if same {
					rewrite := t("重新写入固件", "Rewrite firmware")
					if !canReactivate {
						primary(rewrite, a.deploy)
						return
					}
					command(nil, rewrite, a.deploy)
					if d.Pending && d.Update {
						command(nil, reactivate, a.reactivate)
						primary(t("安全弹出", "Eject"), a.ejectCamera)
					} else {
						primary(reactivate, a.reactivate)
					}
					return
				}
				if newerOnCard {
					if canReactivate {
						primary(reactivate, a.reactivate)
					}
					return
				}
				if canReactivate {
					command(nil, reactivate, a.reactivate)
				}
				if d.Existing {
					primary(t("写入固件", "Write firmware"), a.deploy)
				} else {
					primary(t("写入固件和资源", "Write firmware and library"), a.deploy)
				}
			})
		case eject:
			command(nil, t("已手动弹出", "Ejected manually"), a.afterEject)
			primary(t("重试弹出", "Retry eject"), a.ejectCamera)
		case shortcut:
			primary(t("已确认，开始激活", "Confirm and activate"), a.startService)
		case driver:
			command(nil, t("重新检测", "Detect again"), a.startService)
			primary(t("安装驱动", "Install driver"), a.bindDriver)
		case complete:
			if w.archive == "" && !w.cardDisabled() {
				command(nil, t("重启后未加载？重新激活", "Reactivate after restart"), a.reactivate)
			}
			primary(t("完成", "Done"), a.enterStudio)
		}
	})
}
