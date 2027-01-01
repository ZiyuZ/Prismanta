package main

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (l lang) lutUpdateNotice(n int) string {
	if n == 1 {
		return l.t("保留配置时将更新 1 款内置 LUT。", "Keeping settings also updates 1 built-in LUT.")
	}
	return fmt.Sprintf(l.t("保留配置时将更新 %d 款内置 LUT。", "Keeping settings also updates %d built-in LUTs."), n)
}

func (l lang) lutUpdateResult(n int) string {
	if n == 1 {
		return l.t("已更新 1 款内置 LUT，设置已保留。", "Updated 1 built-in LUT. Settings kept.")
	}
	return fmt.Sprintf(l.t("已更新 %d 款内置 LUT，设置已保留。", "Updated %d built-in LUTs. Settings kept."), n)
}

// Keep card state independent of the firmware selected for writing.
func (a *studio) cardPanel(l lang, page wizardPage) {
	t, w := l.t, a.setup
	d := w.plan
	ui.Column().Style(grow, s.Gap(16), s.Padding(0, 12)).Children(func() {
		ui.Row().Style(row).Children(func() {
			ui.Text(t("存储卡", "SD card") + "  " + d.Target.Drive).Style(title)
			ui.Box().Style(grow)
			if w.reader {
				ui.Badge(t("读卡器", "Card reader"))
			} else {
				ui.Badge("USB")
			}
		})
		rule()
		field := func(label, value string) {
			ui.Row().Style(row, s.FontSize(15)).Children(func() {
				ui.Text(label).Style(muted, grow)
				ui.Text(value).Style(s.FontWeight(s.Bold))
			})
		}
		program := "v" + d.Installed
		if d.Corrupted {
			program = t("已损坏", "Damaged")
		} else if d.Installed == "" {
			program = t("缺失", "Missing")
		}
		field(t("卡上固件", "Card firmware"), program)
		backup := t("暂无备份", "None")
		if d.Backup != "" {
			backup = "v" + d.Backup
		}
		field(t("备份固件", "Backup firmware"), backup)
		field(t("上次启动", "Last boot"), w.bootSummary(l))
		if d.CanPause || page.disabled {
			state := t("已启用", "Enabled")
			if page.disabled {
				state = t("已停用", "Disabled")
			}
			field(t("自动加载", "Load at startup"), state)
		}
		if d.StagedPackage {
			field(t("更新包", "Update package"), "G100DV15.bin")
		}
	})
	ui.Box().Style(s.Width(1), s.Height(240), s.Background(s.Palette.Border))
	ui.Column().Style(grow, s.Gap(14), s.Padding(0, 12)).Children(func() {
		label, keep, reset := t("可更新至 v", "Update to v"), t("保留配置并更新", "Update and keep settings"), t("清除配置并更新…", "Update and reset settings…")
		switch {
		case page.newer:
			ui.Text(t("卡上固件版本较新", "Newer firmware on card")).Style(title)
			ui.Text(t("当前选择的固件版本为 v", "Selected firmware: v") + d.Version).Style(muted)
			ui.Text(t("无法写入较旧版本。请在下方选择新版固件，或在偏好中检查更新。", "Downgrades are unavailable. Choose a newer firmware file below or check for updates in Preferences."))
			return
		case page.route == repairRoute:
			label, keep, reset = t("修复至 v", "Repair with v"), t("保留配置并修复", "Repair and keep settings"), t("清除配置并修复…", "Repair and reset settings…")
		case page.same:
			label, keep, reset = t("重写固件 v", "Rewrite v"), t("保留配置并重写", "Rewrite and keep settings"), t("清除配置并重写…", "Rewrite and reset settings…")
		}
		ui.Text(label+d.Version).Style(s.FontSize(22), s.FontWeight(s.Bold))
		ui.Switch(w.backup, t("写入前备份固件和启动配置", "Back up firmware and boot settings"))
		if n := d.LUTUpdates(); n > 0 {
			ui.Text(l.lutUpdateNotice(n)).Style(muted)
		} else {
			ui.Box().Style(s.Height(2))
		}
		button := s.Of(s.Height(46), s.Width(s.Fill), s.FontSize(16), s.FontWeight(s.Bold))
		ui.PrimaryButton(keep).Style(button).OnClick(func() { w.configuration.Set(0); a.deploy() })
		ui.Button(reset).Style(button, s.TextColor(dangerText), s.BorderColor(s.LightDark(s.Hex("#d59b9d"), s.Hex("#865456")))).OnClick(func() {
			a.confirmDestructive(t("清除配置并恢复默认值？", "Reset settings to defaults?"),
				d.Target.Drive+"   Prismanta v"+d.Version+"\n\n"+
					t("将重置存储卡和 Studio 的胶片、LUT 和机身偏好。额外添加的 LUT 和未同步的调整将从 Studio 移除。照片和源文件不受影响。",
						"This resets films, LUTs and camera preferences on the card and in Studio. Added LUTs and unsynced edits will be removed from Studio. Photos and source files are kept."),
				action{t("清除配置并写入", "Reset and write"), func() { w.configuration.Set(1); a.deploy() }})
		})
	})
}

func (a *studio) cardTools(l lang, page wizardPage) {
	t, d := l.t, a.setup.plan
	if !a.dryRun {
		a.firmwareFileButton(l).Style(s.Height(38))
	}
	open := ui.NewSignal(false)
	button := command(settingsIcon, t("更多操作", "More actions"), func() { open.Set(!open.Peek()) }).Style(s.Height(38))
	ui.Popover(button, open, func(panel ui.Element) {
		panel.Style(s.Width(226), s.Padding(6), s.Gap(3))
		item := func(icon *ui.SVG, label string, run func()) ui.Element {
			return command(icon, label, func() { open.Set(false); run() }).Style(s.Width(s.Fill), s.Height(36), s.Justify(s.Start))
		}
		if d.CanPause {
			label := t("暂时停用…", "Disable…")
			if page.disabled {
				label = t("重新启用…", "Enable…")
			}
			item(nil, label, func() { a.confirmCardAction(toggling) })
		}
		if d.CanRollback {
			item(nil, t("回退至备份…", "Restore backup…"), func() { a.confirmCardAction(rollingBack) })
		}
		if d.StagedPackage {
			item(nil, t("清理更新包", "Remove package"), a.cleanStagedOnCard)
		}
		if d.CanPause || d.CanRollback || d.StagedPackage {
			rule()
		}
		item(trashIcon, t("移除固件…", "Remove firmware…"), a.confirmRemoval).Style(s.TextColor(dangerText))
	}, ui.Placement{Side: ui.SideTop, Align: s.End, Offset: 5, SwallowOutside: true})
}
