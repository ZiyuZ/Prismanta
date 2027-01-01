package main

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const paneWidth float32 = 276

var (
	marker       = s.LightDark(s.Hex("#984e08"), s.Hex("#ffb555"))
	pane         = s.Of(grow, s.Background(s.Palette.Background), s.Padding(10, 10, 8), s.Gap(8))
	dock         = s.Of(s.Background(s.Palette.Background), s.Gap(8), s.Padding(10, 18, 12), s.NoShrink(true))
	headline     = s.Of(s.FontSize(16), s.FontWeight(s.Bold))
	small        = s.Of(s.FontSize(13), muted)
	tool         = s.Of(flatButton, s.Direction(s.Horizontal), s.Height(30), s.Padding(0, 9), s.Gap(6), s.Radius(4))
	cameraIcon   = glyph("M1 5Q1 4 2 4H5L6 2.4H10L11 4H14Q15 4 15 5V12.5Q15 13.5 14 13.5H2Q1 13.5 1 12.5Z M11 8.7A3 3 0 1 1 5 8.7A3 3 0 1 1 11 8.7 M12.6 6H13")
	filmIcon     = glyph("M3 1.6H13Q14 1.6 14 2.6V13.4Q14 14.4 13 14.4H3Q2 14.4 2 13.4V2.6Q2 1.6 3 1.6Z M4.8 2V14 M11.2 2V14 M2 5.8H4.8 M2 10.2H4.8 M11.2 5.8H14 M11.2 10.2H14 M4.8 8H11.2")
	cubeIcon     = glyph("M8 1L14.2 4.5V11.5L8 15L1.8 11.5V4.5Z M2 4.6L8 8L14 4.6 M8 8V15 M5 2.8L11.1 6.3")
	settingsIcon = glyph("M1.5 4.5H4 M8 4.5H14.5 M1.5 11.5H8 M12 11.5H14.5 M8 4.5A2 2 0 1 1 4 4.5A2 2 0 1 1 8 4.5 M12 11.5A2 2 0 1 1 8 11.5A2 2 0 1 1 12 11.5")
	panelIcon    = glyph("M2 2.5H14Q15 2.5 15 3.5V12.5Q15 13.5 14 13.5H2Q1 13.5 1 12.5V3.5Q1 2.5 2 2.5Z M6 2.5V13.5")
	folderIcon   = glyph("M1.4 12V3Q1.4 2 2.4 2H6L8 4H13Q14 4 14 5V6.5 M1.4 12L3.7 6.5H15L12.7 13.5H2.5Q1 13.5 1.4 12")
	compareIcon  = glyph("M8 1V15 M6 3H1.5V13H6 M10 3H14.5V13H10 M11 8H13 M3 8H5")
	installIcon  = glyph("M8 1.5V10 M4.5 6.5L8 10L11.5 6.5 M1.8 10.5V13Q1.8 14 3 14H13Q14.2 14 14.2 13V10.5")
	resetIcon    = glyph("M2 2.5V6.5H6 M2 6.5A6 6 0 1 1 2.5 10.5")
	gripIcon     = glyph("M5 3H5.5 M10.5 3H11 M5 8H5.5 M10.5 8H11 M5 13H5.5 M10.5 13H11")
)

func studioTheme(dark bool) *ui.Theme {
	t := ui.LightTheme().WithAccent(s.Hex("#326998"))
	if dark {
		t = ui.DarkTheme().WithAccent(s.Hex("#82b3df"))
		t.Background = s.Hex("#232427")
		t.Surface = s.Hex("#2b2c30")
		t.SurfaceHover = s.Hex("#37393e")
		t.Border = s.Hex("#414348")
		t.Text = s.Hex("#f0f1f2")
		t.TextMuted = s.Hex("#b3b6bf")
	} else {
		t.Background = s.Hex("#fafafa")
		t.Surface = s.Hex("#eff0f2")
		t.SurfaceHover = s.Hex("#e4e6ea")
		t.Border = s.Hex("#d7d9dd")
		t.Text = s.Hex("#202226")
		t.TextMuted = s.Hex("#616771")
	}
	t.Radius = 4
	return t
}

func libraryHeading(label string, count func() string) ui.Element {
	return ui.Row().Style(s.Align(s.Baseline), s.Gap(8)).Children(func() {
		ui.Text(label).Style(headline, s.SingleLine(true))
		ui.Text(count).Style(small, s.SingleLine(true))
	})
}

func divider() {
	ui.Box().Style(s.Width(1), s.Height(18), s.Background(s.Palette.Border), s.AlignSelf(s.Center))
}

func rule() {
	ui.Box().Style(s.Height(1), s.NoShrink(true), s.Background(s.Palette.Border))
}

// The divider stays in the layout. Only its shadow changes as content
// passes underneath, so the first row never moves when the shadow appears.
var raisedEdge = s.Shadow(
	s.BoxShadow{Y: 1, Blur: 3, Color: s.LightDark(s.RGBA(22, 34, 48, .13), s.RGBA(0, 0, 0, .42))},
	s.BoxShadow{Y: 3, Blur: 8, Spread: 1, Color: s.LightDark(s.RGBA(22, 34, 48, .10), s.RGBA(0, 0, 0, .28))},
)

func scrollRule(scroll *ui.ScrollState) {
	ui.Box().Style(s.Height(1), s.NoShrink(true), s.ZIndex(1), s.Background(s.Palette.Border),
		ui.Animate(&ui.Transition{Animation: feedback, Shadow: true}),
		s.Dynamic(func() s.Attr {
			if scroll.Y() > 0 {
				return raisedEdge
			}
			return s.Attr{}
		}))
}

func command(icon *ui.SVG, name string, fn func()) ui.Element {
	return ui.ButtonBase().Label(name).Style(tool).OnClick(fn).Children(func() {
		if icon != nil {
			ui.Icon(icon)
		}
		ui.Text(name).Style(s.FontSize(14))
	})
}

func (a *studio) workspace(l lang, enter s.Attr, left, right func()) {
	ui.Split(a.paneWidth, left, right).
		Limits(ui.SplitLimits{FirstMin: 248, FirstMax: 400, SecondMin: 610}).
		Reset(paneWidth).Collapsed(a.paneHidden).
		Label(l.t("侧栏宽度", "Sidebar width")).Style(grow, enter)
}

func (a *studio) workspaceKeys() {
	for page, key := range []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4} {
		ui.Shortcut(ui.Cmd, key, func() {
			if a.flow.Peek() == desktop {
				a.page.Set(page)
			}
		})
	}
	ui.Shortcut(ui.Cmd, ui.KeyB, func() {
		if a.flow.Peek() == desktop && a.page.Peek() != 3 && !(a.page.Peek() == 1 && a.filmTab.Peek() == filmLibraryTab) && !(a.page.Peek() == 2 && a.lutTab.Peek() != myLUTsTab) {
			a.togglePane()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyO, func() {
		if a.flow.Peek() == desktop && a.page.Peek() != 3 {
			a.choosePhoto()
		}
	})
}

func (a *studio) togglePane() { a.paneHidden.Set(!a.paneHidden.Peek()) }

func (a *studio) tabs(l lang) {
	t := l.t
	icons := []*ui.SVG{cameraIcon, filmIcon, cubeIcon, settingsIcon}
	for page, name := range []string{t("设备主页", "Device"), t("胶片模拟", "Films"), t("LUT 库", "LUTs"), t("偏好", "Preferences")} {
		ui.ButtonBase().Label(name).Tooltip(fmt.Sprintf("%s  ·  Ctrl+%d", name, page+1)).
			Style(flatButton, s.Direction(s.Horizontal), s.Gap(7), s.Padding(0, 12), s.Dynamic(func() s.Attr {
				if a.page.Get() != page {
					return muted
				}
				return s.Background(s.Palette.Background)
			})).OnClick(func() { a.page.Set(page) }).Children(func() {
			ui.Icon(icons[page])
			ui.Text(name).Style(s.FontSize(14))
			ui.Show(func() bool { return a.page.Get() == page }, func() {
				ui.Box().Style(navGlide, s.Position(s.Absolute), s.Left(10), s.Right(10), s.Bottom(0), s.Height(2), s.Background(marker))
			})
		})
	}
}
