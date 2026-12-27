package main

import (
	"os"

	"github.com/ZiyuZ/Prismanta/studio/release"
	"github.com/egoist/mygo/ui"
)

func (a *studio) checkUpdates(manual bool) {
	if a.checking.Peek() {
		return
	}
	a.checking.Set(true)
	fw, c := a.firmware.Peek(), ui.Current()
	go func() {
		u, err := release.Check(fw)
		c.Post(func() {
			a.checking.Set(false)
			// A check started in Preferences can finish after the user has
			// opened the installer or a sync dialog. Leave that operation alone.
			if a.closing || a.flow.Peek() != desktop || a.dialog.Peek() != nil || a.writing || a.importing.Peek() {
				return
			}
			t := lang(a.english.Peek()).t
			if err != nil {
				if manual {
					a.notice(t("检查更新失败", "Update check failed"), err.Error())
				}
				return
			}
			if u == (release.Updates{}) {
				if manual {
					c.Toast(t("Studio 和固件均为最新版本", "Studio and firmware are up to date"))
				}
				return
			}
			actions := []action{a.cancel()}
			if u.Firmware.Version != "" {
				actions = append(actions, action{"Prismanta " + u.Firmware.Version, func() { a.installUpdate(u.Firmware, false) }})
			}
			if u.App.Version != "" {
				actions = append(actions, action{"Studio " + u.App.Version, func() { a.installUpdate(u.App, true) }})
			}
			a.ask(t("有可用更新", "Updates available"), t("选择要更新的项目。Studio 更新后将重启，固件下载后将在安装向导中确认写入。", "Studio restarts after updating. Firmware downloads open the installer for confirmation."), actions...)
		})
	}()
}
func (a *studio) installUpdate(u release.Update, app bool) {
	t := lang(a.english.Peek()).t
	if app && a.simOpen() {
		a.notice(t("暂时无法重启", "Cannot restart yet"), t("请先关闭模拟器。", "Close the simulator first."))
		return
	}
	if app && (a.importing.Peek() || a.unsaved()) {
		a.notice(t("暂时无法重启", "Cannot restart yet"), t("请完成导入并保存或同步更改。", "Finish importing and save or sync changes first."))
		return
	}
	a.busy(t("正在下载并安装更新", "Downloading and installing update"), "", func() func() {
		exe, err := os.Executable()
		if err == nil {
			err = u.Install(exe)
		}
		return func() {
			if err != nil {
				a.notice(t("更新失败", "Update failed"), err.Error())
				return
			}
			if app {
				a.finishClose()
				return
			}
			a.firmware.Set(u.Version)
			a.openInstaller()
		}
	})
}
