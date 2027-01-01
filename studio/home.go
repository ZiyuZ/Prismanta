package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/ZiyuZ/Prismanta/studio/camera"
	"github.com/ZiyuZ/Prismanta/studio/release"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var arrowIcon = glyph("M6 3.5L10.5 8L6 12.5")

// Local builds replace the file beside Studio without a volume change.
// Only stat the local file while idle. Never poll the camera here.
func (a *studio) watchFirmware() {
	c, folder := ui.Current(), a.folder
	stop := make(chan struct{})
	ui.OnCleanup(func() { close(stop) })
	go func() {
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		var last time.Time
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				info, err := os.Stat(filepath.Join(folder, release.File))
				if err != nil || info.ModTime().Equal(last) {
					continue
				}
				image, err := release.BundledFirmware(folder)
				if err != nil {
					continue // A copy may still be in progress.
				}
				last = info.ModTime()
				version := release.Firmware(image)
				c.Post(func() {
					if !a.closing && version != a.firmware.Peek() {
						a.firmware.Set(version)
						if a.flow.Peek() == connect && a.setup != nil && a.setup.image.Peek() == nil && !a.dryRun && !a.writing {
							a.setup.status.Set("")
							a.monitor(connect)
						}
					}
				})
			}
		}
	}()
}

func (a *studio) home(l lang, enter s.Attr) {
	a.workspace(l, enter, func() { a.devicePane(l) }, func() {
		ui.Column().Style(grow).Children(func() {
			ui.DynamicOn(func() bool { return a.lastLUT.Get() && a.luts[a.lutIndex.Get()] != nil }, func(isLUT bool) { a.photoStage(l, isLUT) })
			ui.Dynamic(func() { a.shortcuts(l) })
		})
	})
}

func (a *studio) devicePane(l lang) {
	t := l.t
	ui.Column().Style(grow, s.Background(s.Palette.Background), s.Padding(18, 18, 14), s.Gap(13)).Children(func() {
		ui.Row().Style(row).Children(func() {
			ui.Text(t("设备信息", "Camera details")).Style(headline, grow)
			ui.Text(func() string {
				c := a.connection.Get()
				if c.Multiple {
					return t("多台相机", "Multiple")
				}
				if c.Drive != "" {
					return t("已连接", "Connected")
				}
				return t("未连接", "Offline")
			}).Style(small)
		})
		ui.Column().Style(s.Gap(9), s.Padding(5, 0, 6), s.Align(s.Center)).Children(func() {
			ui.Image(a.camera).Style(s.Width(s.Fill), s.Height(178))
			ui.Text("LUMIX DC-G100D").Style(title)
		})
		rule()
		info := func(name, value string) {
			ui.Row().Style(row).Children(func() { ui.Text(name).Style(muted, grow); ui.Text(value) })
		}
		firmware := func(label, v string) {
			if release.FirmwareBase(v) == v {
				info(label, "Prismanta "+v)
				return
			}
			info(label, "v"+v)
		}
		info(t("适用原厂版本", "Supported firmware"), "V1.5")
		ui.DynamicOn(a.firmware.Get, func(fw string) {
			if fw != "" {
				firmware(t("Studio 自带固件", "Studio firmware"), fw)
			}
		})
		ui.DynamicOn(a.connection.Get, func(c camera.Connection) {
			if c.Drive != "" {
				info(t("存储卡", "SD card"), c.Drive)
			}
			if c.Installed != "" {
				firmware(t("卡上固件", "Card firmware"), c.Installed)
			}
		})
		ui.Dynamic(func() {
			c, fw := a.connection.Get(), a.firmware.Get()
			if c.Drive == "" || c.Installed == "" || fw == "" || fw == c.Installed {
				return
			}
			label := t("更新固件至 v", "Update to v") + fw
			if developmentBuild && release.FirmwareBase(fw) != fw && release.FirmwareBase(fw) == release.FirmwareBase(c.Installed) {
				label = t("写入开发版固件", "Install dev build")
			} else if !release.Newer(fw, c.Installed) {
				return
			}
			ui.PrimaryButton(label).Style(s.Width(s.Fill), s.Height(34)).OnClick(func() {
				a.beginIntent(intentManageCard)
			})
		})
		rule()
		ui.Dynamic(func() {
			p := a.prefs.value()
			info(t("菜单快捷键", "Shortcut"), l.shortcut(p))
			info(t("菜单语言", "Menu language"), lang(p.English).t("简体中文", "English"))
		})
		ui.Box().Style(grow)
		rule()
		ui.ButtonBase().Style(tool, s.Justify(s.Start)).Label(t("机身偏好", "Camera preferences")).OnClick(func() { a.page.Set(3) }).Children(func() {
			ui.Icon(settingsIcon).Style(muted)
			ui.Text(t("机身偏好", "Camera preferences")).Style(grow)
			ui.Icon(arrowIcon).Style(muted)
		})
	})
}

func (a *studio) favoriteFilms() []string {
	var films []string
	for _, name := range a.selectedFilms() {
		if a.slots[name].favorite.Get() {
			films = append(films, name)
		}
	}
	return films
}

func (a *studio) shortcuts(l lang) {
	t := l.t
	films, quick := a.favoriteFilms(), a.quickIDs()
	filmFav, lutFav := len(films) > 0, len(quick) > 0
	filmTitle, lutTitle := t("收藏的胶片", "Favorite films"), t("收藏的 LUT", "Favorite LUTs")
	if !filmFav {
		films, filmTitle = a.selectedFilms(), t("已选胶片", "Selected films")
	}
	if !lutFav {
		lutTitle = t("已选 LUT", "Selected LUTs")
		for _, id := range a.lutOrder.Get() {
			if a.luts[id].included.Get() {
				quick = append(quick, id)
			}
		}
	}
	strip := ui.Row().Style(s.Height(150), s.NoShrink(true), s.Align(s.Stretch), s.Background(s.Palette.Background))
	room := strip.Size()
	strip.Children(func() {
		shelf := func(icon *ui.SVG, label string, page, n int, item func(int)) {
			ui.Column().Style(grow, s.Padding(10, 15, 12), s.Gap(6)).Children(func() {
				ui.ButtonBase().Style(tool, s.Justify(s.Start), s.Padding(0, 4)).Label(label).OnClick(func() {
					if page == 2 {
						a.openMyLUT(-1)
						if lutFav {
							a.lutFilter.scope.Set(1)
						}
						return
					}
					a.filmTab.Set(myFilmsTab)
					a.filmFilter.clear()
					if filmFav {
						a.filmFilter.scope.Set(1)
					}
					a.paneHidden.Set(false)
					a.page.Set(page)
				}).Children(func() {
					ui.Icon(icon).Style(muted)
					ui.Text(label).Style(s.FontWeight(s.Bold))
					ui.Text(fmt.Sprint(n)).Style(small, grow)
					ui.Icon(arrowIcon).Style(muted)
				})
				ui.Row().Style(grow, s.Align(s.Stretch), s.Gap(5)).Children(func() {
					if n == 0 {
						if page == 1 {
							ui.Button(t("选择胶片", "Choose films")).OnClick(func() { a.filmTab.Set(filmLibraryTab); a.browseFilter.clear(); a.paneHidden.Set(false); a.page.Set(1) })
						} else {
							ui.Button(t("选择 LUT", "Choose LUTs")).OnClick(func() { a.openMyLUT(-1) })
						}
						return
					}
					ui.DynamicOn(func() int { return min(4, max(2, int((room.Get().Width-60)/196))) }, func(count int) {
						for i := range count {
							if i < n {
								item(i)
							} else {
								ui.Box().Style(grow)
							}
						}
					})
				})
			})
		}
		shelf(filmIcon, filmTitle, 1, len(films), func(i int) {
			name := films[i]
			homeTile(name, func() bool { return !a.lastLUT.Get() && a.selected.Get() == name }, func() {
				a.lastLUT.Set(false)
				a.selected.Set(name)
			}, func() {
				ui.Image(a.slots[name].icon).Style(grow, tileLift, s.Width(s.Fill))
			})
		})
		ui.Box().Style(s.Width(1), s.Background(s.Palette.Border))
		shelf(cubeIcon, lutTitle, 2, len(quick), func(pos int) {
			id := quick[pos]
			homeTile(a.luts[id].source.Name, func() bool { return a.lastLUT.Get() && a.lutIndex.Get() == id }, func() { a.lastLUT.Set(true); a.lutIndex.Set(id) }, func() {
				ui.Box().Style(grow, tileLift, s.Width(s.Fill), s.Radius(3), s.Overflow(s.Clip)).Children(func() {
					a.lutThumbnail(id)
				})
			})
		})
	})
}

func homeTile(name string, active func() bool, open, content func()) {
	ui.ButtonBase().Group().Style(flatButton, grow, s.Padding(5, 3), s.Gap(5), s.Radius(4), s.Direction(s.Vertical), s.Dynamic(func() s.Attr {
		if active() {
			return s.Of(s.Background(s.RGBA(242, 152, 28, .15)), s.TextColor(marker))
		}
		return s.Of()
	})).Label(name).Tooltip(name).OnClick(open).Children(func() {
		content()
		ui.Text(name).Style(s.MaxLines(1), s.FontSize(13))
	})
}
