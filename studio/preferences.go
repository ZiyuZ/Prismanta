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
	language, key, half, press, transparency, update *ui.Signal[int]
	restore, temporary                               *ui.Signal[bool]
	hide, info, open, boot, large                    *ui.Signal[int]
	separate, extended, gate, scan                   *ui.Signal[bool]
	hz                                               *ui.Signal[int]
}

// Keep presentation order independent of PMS2's numeric values.
var modeValues = []int{film.Auto, film.OnMenu, film.Prompt, film.Off}

func (l lang) updateMode(mode int) string {
	switch mode {
	case film.Auto:
		return l.t("回到取景时", "On live view")
	case film.OnMenu:
		return l.t("打开菜单时", "On menu open")
	case film.Prompt:
		return l.t("仅提示", "Notify only")
	default:
		return l.t("关", "Off")
	}
}

var transparencyValues = []int{film.TransparencyLow, film.TransparencyMedium, film.TransparencyHigh}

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
	return preferences{
		language: ui.NewSignal(option(p.English)), key: ui.NewSignal(slices.Index(film.Keys, p.Key)),
		press: ui.NewSignal(option(p.Hold)), transparency: ui.NewSignal(slices.Index(transparencyValues, p.Transparency)),
		update:  ui.NewSignal(slices.Index(modeValues, p.UpdateMode)),
		restore: ui.NewSignal(p.RestoreLast), half: ui.NewSignal(p.HalfMode()),
		temporary: ui.NewSignal(p.TemporaryTune),
		hide:      ui.NewSignal(p.HideAfter), info: ui.NewSignal(p.EffectInfo), open: ui.NewSignal(p.OpenPage),
		boot: ui.NewSignal(p.BootNotice), large: ui.NewSignal(option(p.LargeText)),
		separate: ui.NewSignal(p.SeparateVideo), extended: ui.NewSignal(p.ExtendedRecording),
		gate: ui.NewSignal(p.OpenGate), scan: ui.NewSignal(p.SynchroScan), hz: ui.NewSignal(p.ShutterHz10),
	}
}
func (p preferences) value() film.Preferences {
	return film.Preferences{
		English: p.language.Get() == 1, Key: film.Keys[p.key.Get()], Hold: p.press.Get() == 1,
		Transparency: transparencyValues[p.transparency.Get()], UpdateMode: modeValues[p.update.Get()],
		RestoreLast: p.restore.Get(), HalfExit: p.half.Get() == 1, HalfHide: p.half.Get() == 2,
		TemporaryTune: p.temporary.Get(), LargeText: p.large.Get() == 1,
		SeparateVideo: p.separate.Get(), ExtendedRecording: p.extended.Get(), OpenGate: p.gate.Get(),
		SynchroScan: p.scan.Get(), ShutterHz10: p.hz.Get(),
		HideAfter: p.hide.Get(), EffectInfo: p.info.Get(), OpenPage: p.open.Get(), BootNotice: p.boot.Get(),
	}
}
func (l lang) transparencyOptions() []string {
	return []string{l.t("低", "Low"), l.t("中", "Medium"), l.t("高", "High")}
}
func (l lang) halfOptions() []string {
	return []string{l.t("保持菜单", "Keep open"), l.t("退出菜单", "Close menu"), l.t("临时隐藏", "Hide temporarily")}
}
func (l lang) hideOptions() []string { return []string{l.t("关", "Off"), "1 s", "2 s", "3 s"} }
func (l lang) infoOptions() []string {
	return []string{l.t("短暂", "Brief"), l.t("常驻", "Always"), l.t("关", "Off")}
}
func (l lang) openOptions() []string {
	return []string{l.t("上次位置", "Last position"), l.t("主菜单", "Main menu"), l.t("胶片模拟", "Film"), "LUT"}
}
func (l lang) bootOptions() []string {
	return []string{l.t("完整", "Full"), l.t("短暂", "Brief"), l.t("关", "Off")}
}
func (p preferences) reset(english bool) {
	defaults := film.DefaultPreferences(english)
	p.language.Set(option(english))
	p.key.Set(slices.Index(film.Keys, defaults.Key))
	p.press.Set(option(defaults.Hold))
	p.transparency.Set(slices.Index(transparencyValues, defaults.Transparency))
	p.update.Set(slices.Index(modeValues, defaults.UpdateMode))
	p.restore.Set(defaults.RestoreLast)
	p.half.Set(defaults.HalfMode())
	p.temporary.Set(defaults.TemporaryTune)
	p.large.Set(option(defaults.LargeText))
	p.hide.Set(defaults.HideAfter)
	p.info.Set(defaults.EffectInfo)
	p.open.Set(defaults.OpenPage)
	p.boot.Set(defaults.BootNotice)
	p.separate.Set(defaults.SeparateVideo)
	p.extended.Set(defaults.ExtendedRecording)
	p.gate.Set(defaults.OpenGate)
	p.scan.Set(defaults.SynchroScan)
	p.hz.Set(defaults.ShutterHz10)
}

func frequencyLabel(n int) string { return fmt.Sprintf("%d.%d Hz", n/10, n%10) }

func (p preferences) enhancements(l lang) {
	t := l.t
	ui.Switch(p.extended, t("延长录像时长", "Extend recording time"))
	ui.Switch(p.gate, t("Open Gate（4K 4:3）", "Open Gate (4K 4:3)"))
	ui.Switch(p.scan, t("同步扫描（视频 M / S 模式）", "Synchro Scan (video M / S)"))
	ui.DynamicOn(p.scan.Get, func(on bool) {
		if !on {
			return
		}
		ui.Row().Style(row, s.Gap(6)).Children(func() {
			ui.Text(t("快门频率", "Shutter frequency")).Style(grow)
			step := func(label string, delta int) {
				ui.Button(label).OnClick(func() { p.hz.Set(max(240, min(10000, p.hz.Peek()+delta))) })
			}
			step("−10", -100)
			step("−0.1", -1)
			ui.Text(func() string { return frequencyLabel(p.hz.Get()) }).Style(s.Width(98), s.TextAlign(s.Center))
			step("+0.1", 1)
			step("+10", 100)
			ui.Button(t("重置", "Reset")).OnClick(func() { p.hz.Set(film.DefaultHz10) })
		})
	})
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
		ui.Column().Style(grow, s.Overflow(s.Scroll), s.Padding(16, 34), s.Gap(8), s.MaxWidth(1000), s.Width(s.Fill), s.AlignSelf(s.Center)).Children(func() {
			ui.Row().Style(row).Children(func() {
				ui.Text(t("偏好", "Preferences")).Style(title)
				ui.Box().Style(grow)
				ui.Button(t("重置资源库与机身偏好…", "Reset library and camera settings…")).OnClick(a.resetShelf).Disabled(a.importing.Get)
				command(resetIcon, t("重置机身偏好", "Reset camera preferences"), func() { p.reset(bool(l)) }).Disabled(func() bool { return p.value() == film.DefaultPreferences(bool(l)) })
			})
			section := ui.NewSignal("controls")
			rule()
			ui.Row().Style(s.Gap(24), s.Height(222)).Children(func() {
				ui.Sidebar(section, func() {
					ui.SidebarItem("controls", settingsIcon, t("操作", "Controls"))
					ui.SidebarItem("display", panelIcon, t("显示", "Display"))
					ui.SidebarItem("color", cubeIcon, t("色彩", "Color"))
					ui.SidebarItem("enhance", cameraIcon, t("增强", "Enhance"))
					ui.SidebarItem("system", syncIcon, t("系统", "System"))
				}).Style(s.Width(156), s.Height(s.Fill))
				ui.Column().Style(grow, s.Gap(8)).Children(func() {
					ui.DynamicOn(section.Get, func(group string) {
						switch group {
						case "controls":
							choice(t("菜单快捷键", "Menu key"), p.key, film.Keys...)
							choice(t("按键方式", "Press type"), p.press, t("短按", "Short press"), t("长按", "Long press"))
							choice(t("半按快门", "Half-press"), p.half, l.halfOptions()...)
							choice(t("菜单入口", "Open menu to"), p.open, l.openOptions()...)
						case "display":
							choice(t("菜单背景透明度", "Menu background transparency"), p.transparency, l.transparencyOptions()...)
							choice(t("自动收起效果列表", "Auto-hide effect list"), p.hide, l.hideOptions()...)
							choice(t("取景时显示当前效果", "Effect in live view"), p.info, l.infoOptions()...)
							choice(t("菜单文字大小", "Menu text size"), p.large, t("标准", "Standard"), t("大", "Large"))
						case "color":
							ui.Switch(p.separate, t("照片和视频分别保存效果和微调", "Keep separate looks and adjustments for photos and video"))
							ui.Switch(p.temporary, t("切换效果时还原微调", "Reset adjustments when switching effects"))
							ui.Switch(p.restore, t("开机时恢复上次使用的胶片或 LUT", "Restore the last film or LUT on startup"))
						case "enhance":
							p.enhancements(l)
						case "system":
							choice(t("机身菜单语言", "Menu language"), p.language, "简体中文", "English")
							choice(t("启动提示", "Startup notice"), p.boot, l.bootOptions()...)
							options := make([]string, len(modeValues))
							for i, mode := range modeValues {
								options[i] = l.updateMode(mode)
							}
							choice(t("加载新固件", "Load new firmware"), p.update, options...)
						}
					})
				})
			})
			group(filmIcon, t("资源选择", "Library"), func() {
				featured, restore := t("精选和收藏", "Featured + favorites"), t("恢复推荐", "Restore picks")
				apply := func(label string, removes bool, change func()) {
					if !removes {
						change()
						return
					}
					a.ask(t("替换当前选择？", "Replace selection?"), t("部分收藏将被取消。同步后才会更新相机。", "Some favorites will be removed. The camera changes only after you sync."), a.cancel(), action{label, change})
				}
				set := func(label, preset string, counts func() (int, int), selectItems func(bool), presets bool) {
					ui.Row().Style(row).Children(func() {
						ui.Text(label).Style(s.Width(144))
						ui.Text(func() string {
							selected, total := counts()
							return fmt.Sprintf("%d / %d", selected, total)
						}).Style(muted, grow)
						empty := ui.NewMemo(func() bool { _, total := counts(); return total == 0 })
						ui.Button(preset).Label(label + " · " + preset).Disabled(func() bool { return !presets && empty.Get() }).OnClick(func() { selectItems(false) })
						ui.Button(t("全选", "Select all")).Label(label + " · " + t("全部", "All")).Disabled(empty.Get).OnClick(func() { selectItems(true) })
					})
				}
				set(t("同步到相机的胶片", "Films to sync"), featured, func() (int, int) { return len(a.selectedFilms()), len(a.slots) }, func(all bool) {
					for _, f := range a.slots {
						f.included.Set(all || f.Featured || f.favorite.Peek())
					}
				}, false)
				set(t("同步到相机的 LUT", "LUTs to sync"), featured, func() (int, int) { return a.includedLUTs(), len(a.lutOrder.Get()) }, func(all bool) {
					if !all {
						a.lutFilter.clear()
						a.replaceLUTs(film.FeaturedLUTs.Select(a.lutEntries()))
						return
					}
					for _, v := range a.luts {
						v.included.Set(true)
					}
				}, true)
				set(t("收藏的胶片", "Favorite films"), restore, func() (int, int) { return len(a.favoriteFilms()), len(a.selectedFilms()) }, func(all bool) {
					removes := !all && slices.ContainsFunc(a.favoriteFilms(), func(name string) bool { return !a.slots[name].DefaultFavorite })
					apply(restore, removes, func() {
						for _, f := range a.slots {
							f.favorite.Set(f.included.Peek() && (all || f.DefaultFavorite))
						}
					})
				}, false)
				set(t("收藏的 LUT", "Favorite LUTs"), restore, func() (int, int) { return len(a.quickIDs()), a.includedLUTs() }, func(all bool) {
					removes := !all && slices.ContainsFunc(a.quickIDs(), func(id int) bool { return !a.luts[id].source.DefaultQuick() })
					apply(restore, removes, func() {
						for _, v := range a.luts {
							v.quick.Set(v.included.Peek() && (all || v.source.DefaultQuick()))
						}
					})
				}, false)
			})
			group(syncIcon, "Studio", func() {
				a.downloadPreference(l)
				ui.Row().Style(row).Children(func() {
					a.invertedSetting(t("启动时检查更新", "Check for updates on startup"), &a.settings.ManualUpdates)
					ui.Box().Style(grow)
					if a.path != "" {
						ui.Button(t("清空 Studio 数据…", "Clear Studio data…")).OnClick(a.resetStudio).Disabled(a.importing.Get)
					}
					ui.Button(t("检查更新", "Check for updates")).Disabled(a.checking.Get).OnClick(func() { a.checkUpdates(true) })
				})
			})
			group(infoIcon, t("关于", "About"), func() {
				open := ui.NewSignal(false)
				ui.Row().Style(row).Children(func() {
					ui.Text("Prismanta Studio v" + release.Version).Style(grow)
					ui.Button(t("第三方许可", "Third-party licenses")).OnClick(func() { open.Set(!open.Peek()) })
				})
				ui.DynamicOn(open.Get, func(show bool) {
					if show {
						licensePanel(l)
					}
				})
			})
		})
	})
}
