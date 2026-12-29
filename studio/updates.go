package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/ZiyuZ/Prismanta/studio/release"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *studio) downloadPreference(l lang) {
	t := l.t
	label := t("下载线路", "Download source")
	options := []string{t("自动", "Auto"), t("仅 GitHub", "GitHub only"), t("镜像优先", "Mirror first"), t("自定义", "Custom")}
	selected := ui.NewSignal(int(a.settings.UpdateSource.Route))
	ui.Row().Style(row).Children(func() {
		ui.Text(label).Style(grow)
		ui.Button(func() string { return options[selected.Get()] + "…" }).Label(label).OnClick(func() {
			choice := ui.NewSignal(selected.Peek())
			url := ui.NewSignal(a.settings.UpdateSource.Prefix)
			valid := func() bool {
				if release.Route(choice.Get()) != release.Custom {
					return true
				}
				_, err := release.MirrorPrefix(url.Get())
				return err == nil
			}
			a.dialog.Set(&dialog{title: label, body: func() {
				ui.Segmented(choice, options...).FillEqually().Label(label)
				ui.DynamicOn(choice.Get, func(index int) {
					switch release.Route(index) {
					case release.Auto:
						ui.Text(t("先尝试 GitHub，连接不畅时切换到 gh-proxy.org。24 小时内优先使用上次成功的线路。",
							"Start with GitHub and fall back to gh-proxy.org if needed. Prefer the last successful source for 24 hours."))
					case release.Direct:
						ui.Text(t("仅从 GitHub 下载更新包。", "Download updates from GitHub only."))
					case release.Mirror:
						ui.Text(t("优先通过 gh-proxy.org 下载，失败时回到 GitHub。", "Try gh-proxy.org first, then GitHub."))
					case release.Custom:
						ui.Text(t("输入 HTTPS 镜像前缀，后面会拼接完整的 GitHub 下载链接。失败时回到 GitHub。", "Enter an HTTPS prefix for the full GitHub download URL. Falls back to GitHub."))
						ui.TextInput(url).Placeholder("https://example.org/").Label(t("镜像前缀", "Mirror prefix")).Style(s.Width(s.Fill))
						ui.Show(func() bool { return url.Get() != "" && !valid() }, func() {
							ui.Text(t("请输入有效的 HTTPS 地址，不含账号、参数或片段。", "Use an HTTPS URL without credentials, query or fragment.")).Style(s.TextColor(dangerText))
						})
					}
				})
				ui.Text(t("仅用于 Studio 和 Prismanta 更新包。版本和 SHA-256 校验值始终从 GitHub 获取。", "For Studio and Prismanta updates only. Versions and SHA-256 digests always come from GitHub.")).Style(muted)
				ui.Row().Style(row, s.Justify(s.End)).Children(func() {
					ui.Button(t("取消", "Cancel")).OnClick(func() { a.dialog.Set(nil) })
					ui.PrimaryButton(t("保存线路", "Save source")).Disabled(func() bool { return !valid() }).OnClick(func() {
						a.settings.UpdateSource.Route = release.Route(choice.Peek())
						if a.settings.UpdateSource.Route == release.Custom {
							a.settings.UpdateSource.Prefix, _ = release.MirrorPrefix(url.Peek())
						}
						selected.Set(choice.Peek())
						a.dialog.Set(nil)
						a.storeSettings()
					})
				})
			}})
		})
	})
}

func (a *studio) checkUpdates(manual bool) {
	if a.checking.Peek() {
		return
	}
	a.checking.Set(true)
	fw, c := a.firmware.Peek(), ui.Current()
	go func() {
		u, err := a.checker.Check(fw)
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
	if a.writing {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	c, opts := ui.Current(), a.settings.UpdateSource
	progress := ui.NewSignal(release.Progress{})
	cancelled := ui.NewSignal(false)
	a.writing = true
	a.dialog.Set(&dialog{title: t("正在更新", "Updating") + " v" + u.Version, busy: true, body: func() {
		ui.ProgressBar(func() float64 {
			p := progress.Get()
			if p.Total == 0 {
				return -1
			}
			return float64(p.Done) / float64(p.Total)
		}).Style(s.Width(s.Fill))
		ui.Row().Style(row).Children(func() {
			ui.Text(func() string {
				p := progress.Get()
				if cancelled.Get() {
					return t("正在取消…", "Cancelling…")
				}
				if p.Total == 0 {
					return t("正在连接…", "Connecting…")
				}
				if p.Done == p.Total {
					return t("正在校验并安装…", "Verifying and installing…")
				}
				return fmt.Sprintf("%s   %.2f / %.2f MiB   %.1f KiB/s", p.Host, float64(p.Done)/(1<<20), float64(p.Total)/(1<<20), p.BytesPerSecond/1024)
			}).Style(grow, muted)
			ui.Button(t("取消下载", "Cancel download")).Disabled(func() bool {
				p := progress.Get()
				return cancelled.Get() || p.Total > 0 && p.Done == p.Total
			}).OnClick(func() { cancelled.Set(true); cancel() })
		})
	}})
	go func() {
		defer cancel()
		exe, err := os.Executable()
		if err == nil {
			err = u.Install(ctx, exe, opts, func(p release.Progress) { c.Post(func() { progress.Set(p) }) })
		}
		c.Post(func() {
			a.writing = false
			a.dialog.Set(nil)
			if errors.Is(err, context.Canceled) {
				return
			}
			if err != nil {
				detail := err.Error()
				if errors.Is(err, release.ErrDigest) {
					detail = t("更新包与 GitHub 的 SHA-256 校验值不符，已丢弃。请切换线路后重试。", "SHA-256 differs from GitHub. The download was discarded. Change sources and retry.")
				}
				a.ask(t("更新失败", "Update failed"), detail, a.cancel(), action{t("重试", "Retry"), func() { a.installUpdate(u, app) }})
				return
			}
			if app {
				a.finishClose()
				return
			}
			a.firmware.Set(u.Version)
			a.beginIntent(intentManageCard)
		})
	}()
}
