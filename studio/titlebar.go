package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func glyph(path string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" width="16" height="16"><path fill="none" stroke="currentColor" stroke-width="1.2" stroke-linejoin="round" stroke-linecap="round" d="` + path + `"/></svg>`))
}

var (
	syncIcon     = glyph("M2.2 7A5.9 5.9 0 0 1 12.6 4.3L14 6 M14 2V6H10 M13.8 9A5.9 5.9 0 0 1 3.4 11.7L2 10 M2 14V10H6")
	ejectIcon    = glyph("M2 10L8 3L14 10Z M2 13H14")
	minimizeIcon = glyph("M3 8.5H13")
	maximizeIcon = glyph("M3 3H13V13H3Z")
	restoreIcon  = glyph("M5 5V2.5H13.5V11H11 M2.5 5H11V13.5H2.5Z")
	closeIcon    = glyph("M3 3L13 13 M13 3L3 13")
	moonIcon     = glyph("M14 9.6A6.1 6.1 0 0 1 6.4 2A6.1 6.1 0 1 0 14 9.6Z")
	sunIcon      = glyph("M11 8A3 3 0 1 1 5 8A3 3 0 1 1 11 8 M8 1V2 M8 14V15 M1 8H2 M14 8H15 M3 3L3.8 3.8 M12.2 12.2L13 13 M3 13L3.8 12.2 M12.2 3.8L13 3")
	flatButton   = s.Of(colorChange, s.Align(s.Center), s.Justify(s.Center), s.Height(s.Fill), s.NoShrink(true), s.Hover(s.Background(s.Palette.SurfaceHover)), s.FocusVisible(s.Background(s.Palette.SurfaceHover)))
)

func (a *studio) titleBar(l lang) {
	t := l.t
	busy := func() bool { d := a.dialog.Get(); return a.importing.Get() || d != nil && d.busy }
	pending := ui.NewMemo(func() bool { return a.cameraChanged() || a.pending() })
	ui.Row().DragWindow().Style(s.Height(44), s.NoShrink(true), s.Align(s.Center), s.Padding(0, 0, 0, 12),
		s.Background(s.Palette.Surface), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border)).Children(func() {
		ui.Image(a.logo).Style(s.Width(24), s.Height(24))
		ui.Box().Style(s.Width(8))
		ui.Text("Prismanta").Style(s.FontSize(16), s.FontWeight(s.Bold))
		ui.Box().Style(s.Width(16))
		a.tabs(l)
		ui.Box().Style(grow)
		if a.path == "" {
			ui.Badge(t("临时模式", "Temporary"))
			ui.Box().Style(s.Width(12), s.NoShrink(true))
		}
		command(installIcon, t("安装向导", "Install"), a.openInstaller)
		ui.Box().Style(s.Width(3))
		ui.ButtonBase().Label(t("同步到相机", "Sync with camera")).Tooltip(func() string {
			if a.cameraChanged() && a.pending() {
				return t("相机和 Studio 都有修改，查看差异", "Changes on both sides. Compare settings")
			}
			if a.cameraChanged() {
				return t("相机设置已变化，查看同步差异", "Camera settings changed. Review differences")
			}
			if pending.Get() {
				return t("有更改尚未同步到相机", "Changes waiting to sync")
			}
			return t("与相机同步", "Sync with camera")
		}).Disabled(busy).Style(flatButton, s.Width(34), s.Height(30), s.Radius(7), s.Dynamic(func() s.Attr {
			if pending.Get() {
				return s.Of(s.Background(s.RGBA(242, 152, 28, .16)), s.TextColor(marker), s.Hover(s.Background(s.RGBA(242, 152, 28, .26))))
			}
			return muted
		})).OnClick(func() { a.beginSync(syncRequest{}) }).Children(func() {
			ui.Icon(syncIcon).Style(s.Width(18), s.Height(18))
			ui.Show(pending.Get, func() {
				ui.Box().Style(reveal, s.Position(s.Absolute), s.Right(3), s.Top(3), s.Width(6), s.Height(6), s.Radius(3), s.Background(marker))
			})
		})
		ui.Show(func() bool { return a.connection.Get().Root != "" }, func() {
			ui.ButtonBase().Label(t("安全弹出相机", "Eject camera")).Tooltip(t("安全弹出相机", "Eject camera")).
				Disabled(busy).Style(flatButton, muted, s.Width(34), s.Height(30), s.Radius(7)).
				OnClick(a.requestEject).Children(func() {
				ui.Icon(ejectIcon).Style(s.Width(18), s.Height(18))
			})
		})
		ui.Box().Style(s.Width(6))
		divider()
		a.windowPreferences(l)
		a.captionButtons(l)
	})
}

// Keep the native resize frame. MaximizeButton also registers the Windows 11 snap region.
func (a *studio) captionButtons(l lang) {
	t := l.t
	control := s.Of(flatButton, s.Width(46), s.FontSize(15))
	ui.ButtonBase().Label(t("最小化", "Minimize")).Style(control).OnClick(func() { a.window.Minimize() }).Children(func() { ui.Icon(minimizeIcon) })
	ui.ButtonBase().MaximizeButton().Label(func() string {
		if a.maximized.Get() {
			return t("还原", "Restore")
		}
		return t("最大化", "Maximize")
	}).Style(control).OnClick(func() { a.window.ToggleMaximize() }).Children(func() {
		ui.Show(a.maximized.Get, func() { ui.Icon(restoreIcon) }, func() { ui.Icon(maximizeIcon) })
	})
	ui.ButtonBase().Label(t("关闭", "Close")).Style(control, s.Hover(s.Background(s.Hex("#c42b1c")), s.TextColor(s.RGB(255, 255, 255)))).OnClick(func() { a.window.Close() }).Children(func() { ui.Icon(closeIcon) })
}

func (a *studio) windowPreferences(l lang) {
	t, c := l.t, ui.Current()
	ui.ButtonBase().Style(flatButton, s.Width(42)).Label(t("EN", "中文")).OnClick(func() { a.toggleLanguage() }).Children(func() { ui.Text(t("EN", "中文")).Style(s.FontSize(13)) })
	ui.ButtonBase().Style(flatButton, s.Width(34)).Label(t("切换主题", "Toggle theme")).OnClick(func() {
		dark := !c.Theme().Dark
		a.settings.Dark = &dark
		a.storeSettings()
		c.SetTheme(studioTheme(dark))
	}).Children(func() {
		ui.Icon(func() *ui.SVG {
			if c.Theme().Dark {
				return sunIcon
			}
			return moonIcon
		}).ContentTransition(ui.ContentTransition{Animation: glide})
	})
	ui.Box().Style(s.Width(6))
}
