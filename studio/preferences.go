package main

import (
	"fmt"
	"slices"

	"github.com/ZiyuZ/Prismanta/studio/film"
	"github.com/ZiyuZ/Prismanta/studio/release"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type preferences struct {
	language, key, press, update *ui.Signal[int]
	restore, half                *ui.Signal[bool]
}

// Keep presentation order independent of PMS2's numeric update modes.
var modeValues = []int{film.Prompt, film.Auto, film.Off}

func (l lang) shortcut(p film.Preferences) string {
	if p.Hold {
		return l.t("长按 ", "Hold ") + p.Key
	}
	return l.t("短按 ", "Press ") + p.Key
}

func option(b bool) int {
	if b {
		return 1
	}
	return 0
}
func makePrefs(p film.Preferences) preferences {
	return preferences{ui.NewSignal(option(p.English)), ui.NewSignal(slices.Index(film.Keys, p.Key)), ui.NewSignal(option(p.Hold)), ui.NewSignal(slices.Index(modeValues, p.UpdateMode)), ui.NewSignal(p.RestoreLast), ui.NewSignal(p.HalfExit)}
}
func (p preferences) value() film.Preferences {
	return film.Preferences{English: p.language.Get() == 1, Key: film.Keys[p.key.Get()], Hold: p.press.Get() == 1, UpdateMode: modeValues[p.update.Get()], RestoreLast: p.restore.Get(), HalfExit: p.half.Get()}
}
func (p preferences) reset(english bool) {
	defaults := film.DefaultPreferences(english)
	p.language.Set(option(english))
	p.key.Set(slices.Index(film.Keys, defaults.Key))
	p.press.Set(option(defaults.Hold))
	p.update.Set(slices.Index(modeValues, defaults.UpdateMode))
	p.restore.Set(defaults.RestoreLast)
	p.half.Set(defaults.HalfExit)
}

func (a *studio) preferences(l lang, enter s.Attr) {
	t := l.t
	p := a.prefs
	group := func(icon *ui.SVG, name string, contents func()) {
		rule()
		ui.Row().Style(s.Gap(24), s.Padding(4, 0)).Children(func() {
			ui.Row().Style(row, s.Width(156), s.Height(38)).Children(func() { ui.Icon(icon).Style(muted); ui.Text(name).Style(s.FontWeight(s.Bold)) })
			ui.Column().Style(grow, s.Gap(8)).Children(contents)
		})
	}
	choice := func(label string, value *ui.Signal[int], options ...string) {
		ui.Row().Style(row, s.Height(38)).Children(func() {
			ui.Text(label).Style(grow)
			ui.Segmented(value, options...).Label(label)
		})
	}
	ui.Column().Style(grow, enter, s.Background(s.Palette.Background)).Children(func() {
		ui.Column().Style(grow, s.Padding(19, 34), s.Gap(12), s.MaxWidth(1000), s.Width(s.Fill), s.AlignSelf(s.Center)).Children(func() {
			ui.Row().Style(row).Children(func() {
				ui.Text(t("偏好", "Preferences")).Style(title)
				ui.Box().Style(grow)
				ui.Button(t("恢复默认资源与偏好", "Restore library and preferences")).OnClick(a.resetShelf).Disabled(a.importing.Get)
				command(resetIcon, t("重置机身偏好", "Reset camera preferences"), func() { p.reset(bool(l)) }).Disabled(func() bool { return p.value() == film.DefaultPreferences(bool(l)) })
			})
			group(settingsIcon, t("菜单", "Menu"), func() {
				choice(t("机身菜单语言", "Menu language"), p.language, "简体中文", "English")
				choice(t("唤起按键", "Trigger key"), p.key, film.Keys...)
				choice(t("按键方式", "Press type"), p.press, t("短按", "Short press"), t("长按", "Long press"))
				choice(t("打开菜单时检查固件更新", "Check for firmware updates on menu open"), p.update, t("提示", "Prompt"), t("自动", "Auto"), t("关", "Off"))
			})
			group(cameraIcon, t("拍摄", "Shooting"), func() {
				ui.Switch(p.restore, t("开机时恢复上次使用的胶片或 LUT", "Restore the last film or LUT on startup"))
				ui.Switch(p.half, t("半按快门退出菜单", "Half-press shutter to close the menu"))
			})
			group(filmIcon, t("资源选择", "Library"), func() {
				set := func(label string, counts func() (int, int), selectItems func(bool), presets bool) {
					ui.Row().Style(row).Children(func() {
						ui.Text(label).Style(s.Width(144))
						ui.Text(func() string {
							selected, total := counts()
							return fmt.Sprintf("%d / %d", selected, total)
						}).Style(muted, grow)
						empty := ui.NewMemo(func() bool { _, total := counts(); return total == 0 })
						if presets && developmentBuild {
							ui.Button(t("格调测试", "Style test")).OnClick(func() { a.selectLUTPreset(film.StyleTestLUTs) })
						}
						ui.Button(t("精选", "Featured")).Label(label + " · " + t("精选", "Featured")).Disabled(func() bool { return !presets && empty.Get() }).OnClick(func() { selectItems(false) })
						ui.Button(t("全选", "Select all")).Label(label + " · " + t("全部", "All")).Disabled(empty.Get).OnClick(func() { selectItems(true) })
					})
				}
				set(t("胶片模拟", "Film simulations"), func() (int, int) { return len(a.selectedFilms()), len(a.slots) }, func(all bool) {
					for _, f := range a.slots {
						f.included.Set(all || f.Featured)
					}
				}, false)
				set(t("同步到相机的 LUT", "LUTs to sync"), func() (int, int) { return a.includedLUTs(), len(a.lutOrder.Get()) }, func(all bool) {
					if !all {
						a.selectLUTPreset(film.FeaturedLUTs)
						return
					}
					for _, v := range a.luts {
						v.included.Set(true)
					}
				}, true)
				set(t("快捷 LUT", "Quick LUTs"), func() (int, int) { return len(a.quickIDs()), a.includedLUTs() }, func(all bool) {
					for _, v := range a.luts {
						v.quick.Set(v.included.Peek() && (all || v.source.DefaultQuick()))
					}
				}, false)
			})
			group(syncIcon, "Studio "+release.Studio, func() {
				ui.Row().Style(row).Children(func() {
					a.invertedSetting(t("启动时检查更新", "Check for updates on startup"), &a.settings.ManualUpdates)
					ui.Box().Style(grow)
					if a.path != "" {
						ui.Button(t("清空本地配置…", "Clear local settings…")).OnClick(a.resetStudio).Disabled(a.importing.Get)
					}
					ui.Button(t("检查更新", "Check for updates")).Disabled(a.checking.Get).OnClick(func() { a.checkUpdates(true) })
				})
			})
		})
	})
}

func (a *studio) selectLUTPreset(p film.LUTPreset) {
	a.lutFilter.clear()
	a.replaceLUTs(p.Select(a.lutEntries()))
}
