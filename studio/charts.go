package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ZiyuZ/Prismanta/studio/film"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func chartTitle(l lang, group int) string {
	t := l.t
	return [...]string{
		t("综合周榜", "Weekly overall"), t("照片周榜", "Weekly photos"), t("视频周榜", "Weekly video"),
		t("综合月榜", "Monthly overall"), t("照片月榜", "Monthly photos"), t("视频月榜", "Monthly video"),
	}[group]
}

func chartRegions(l lang) []string {
	return []string{l.t("全球", "Global"), l.t("亚洲", "Asia"), l.t("美洲", "Americas"), l.t("欧洲", "Europe")}
}

func (a *studio) downloadCharts(l lang, shown *ui.Memo[[]*film.CreatorLook]) {
	g := a.gallery
	ui.DynamicOn(func() bool {
		return g.chart.Get() == chartHome && strings.TrimSpace(g.search.Get()) == ""
	}, func(home bool) {
		if !home {
			rule()
			a.chartList(l, shown)
			return
		}
		scrollRule(g.overview)
		panel := ui.Column().Style(grow, s.Overflow(s.Scroll), s.Padding(18, 24, 26), s.Gap(14)).TrackScroll(g.overview)
		size := panel.Size()
		panel.Children(func() {
			ui.Row().Style(row, s.NoShrink(true)).Children(func() {
				ui.Text(l.t("LUMIX Lab 官方热榜", "LUMIX Lab charts")).Style(title)
				ui.Text(func() string {
					updated := g.tops.Get().Updated
					if updated == 0 {
						return l.t("内置榜单 · 2026-12-30", "Built-in · 2026-12-30")
					}
					return l.t("更新于 ", "Updated ") + time.Unix(updated, 0).Format("01/02 15:04")
				}).Style(small)
				ui.Box().Style(grow)
				indexSelect(g.region, chartRegions(l), l.t("地区", "Region")).Style(s.MinWidth(0), s.Width(128), s.Padding(6, 10))
			})
			ui.DynamicOn(func() bool { return size.Get().Width >= 1100 }, func(wide bool) {
				cols := 2
				if wide {
					cols = 3
				}
				ui.Dynamic(func() {
					top, visible := g.tops.Get(), shown.Get()
					for start := 0; start < len(top.Codes); start += cols {
						ui.Row().Style(s.Gap(30), s.NoShrink(true), s.Align(s.Start)).Children(func() {
							for i := range cols {
								group := start + i
								items := top.Select(group, visible)
								a.chartPanel(l, group, items[:min(5, len(items))])
							}
						})
					}
				})
			})
		})
	})
}

func (a *studio) chartPanel(l lang, group int, items []*film.CreatorLook) {
	name := chartTitle(l, group)
	ui.Column().Style(grow).Children(func() {
		ui.ButtonBase().Label(name).Style(tool, s.Height(38), s.Padding(0, 4)).OnClick(func() {
			a.gallery.chart.Set(group)
			a.gallery.listing.ScrollTo(0, 0)
		}).Children(func() {
			ui.Text(name).Style(headline, grow)
			ui.Text(l.t("查看全部", "View all")).Style(small)
			ui.Icon(arrowIcon).Style(muted, s.Width(13), s.Height(13))
		})
		rule()
		for _, item := range items {
			a.chartRow(l, item, func() int { return slices.Index(a.gallery.tops.Get().Codes[group], item.Code) }, true)
		}
	})
}

const chartRowHeight = 64

func (a *studio) chartList(l lang, shown *ui.Memo[[]*film.CreatorLook]) {
	t := l.t
	g := a.gallery
	back := func() {
		g.search.Set("")
		g.chart.Set(chartHome)
	}
	ui.Shortcut(0, ui.KeyEscape, back)
	ui.Row().Style(row, s.Height(54), s.Padding(0, 16), s.NoShrink(true)).Children(func() {
		command(backIcon, t("返回发现", "Back to Discover"), back)
		divider()
		ui.DynamicOn(g.chart.Get, func(group int) {
			name := t("搜索结果", "Search results")
			if group != chartHome {
				name = chartTitle(l, group) + " · " + chartRegions(l)[g.region.Get()]
			}
			libraryHeading(name, func() string {
				n := len(shown.Get())
				if l && n == 1 {
					return "1 LUT"
				}
				return fmt.Sprintf(t("%d 项", "%d LUTs"), n)
			})
		})
		ui.Box().Style(grow)
		a.addGalleryButton(l, shown)
	})
	ui.DynamicOn(func() bool { return len(shown.Get()) == 0 }, func(empty bool) {
		if empty {
			emptyLooks(l, func() { g.search.Set(""); g.adapted.Set(false) })
			return
		}
		ui.Row().Style(row, small, s.Height(32), s.Padding(0, 58, 0, 22), s.Background(s.Palette.Surface)).Children(func() {
			ui.Text(func() string {
				if g.chart.Get() == chartHome {
					return t("序号", "#")
				}
				return t("排名", "Rank")
			}).Style(s.Width(38), s.TextAlign(s.Center))
			ui.Text("LUT").Style(grow)
			ui.Text(t("作者", "Creator")).Style(s.Width(238))
			ui.Text(t("累计下载量", "Downloads")).Style(s.Width(106), s.TextAlign(s.End))
		})
		scrollRule(g.listing)
		ui.List(shown, func(c *film.CreatorLook) string { return c.Code }, func(c *film.CreatorLook, r ui.ListRow) {
			a.chartRow(l, c, func() int {
				if group := g.chart.Get(); group != chartHome {
					return slices.Index(g.tops.Get().Codes[group], c.Code)
				}
				return r.Index()
			}, false)
		}).RowHeight(chartRowHeight).RowLabel(func(c *film.CreatorLook) string { return c.Title }).OnActivate(a.look.Set).
			Label(t("LUT 列表", "LUT list")).TrackScroll(g.listing).Style(grow, s.Padding(0, 16))
	})
}

func rankColor(index int) s.Attr {
	switch index {
	case 0:
		return s.TextColor(s.LightDark(s.Hex("#a26000"), s.Hex("#ffd26c")))
	case 1:
		return s.TextColor(s.LightDark(s.Hex("#516781"), s.Hex("#b9d1e9")))
	case 2:
		return s.TextColor(s.LightDark(s.Hex("#a74f2d"), s.Hex("#f0ac89")))
	default:
		return muted
	}
}

func (a *studio) chartRow(l lang, item *film.CreatorLook, index func() int, compact bool) {
	rankWidth, thumbWidth := 38, 82
	if compact {
		rankWidth, thumbWidth = 22, 70
	}
	count := func() string { return downloadLabel(item.Count(a.downloads.Get())) }
	ui.Row().Style(row, s.Height(chartRowHeight), s.Gap(6), s.NoShrink(true)).Children(func() {
		ui.ButtonBase().Label(l.t("预览", "Preview")+" · "+item.Title).
			Style(tool, grow, s.Height(60), s.Gap(10), s.Padding(0, 6)).
			OnClick(func() { a.look.Set(item) }).Children(func() {
			ui.Text(func() string { return fmt.Sprintf("%02d", index()+1) }).Style(s.FontSize(15), s.FontWeight(s.Bold), s.Width(rankWidth), s.TextAlign(s.Center), s.Dynamic(func() s.Attr { return rankColor(index()) }))
			ui.Box().Style(s.Width(thumbWidth), s.Height(46), s.Radius(4), s.Overflow(s.Clip), s.Background(s.Palette.Surface)).Children(func() {
				a.sampleCover(item, func(pair samplePair) { a.lookImage(item, pair) })
			})
			if compact {
				ui.Column().Style(grow, s.Gap(4)).Children(func() {
					ui.Text(item.Title).Style(s.FontSize(14), s.FontWeight(s.Bold), s.MaxLines(1)).Tooltip(item.Title)
					ui.Row().Style(row, small, s.Gap(4)).Children(func() {
						ui.Text(item.Creator).Style(grow, s.MaxLines(1)).Tooltip(item.Creator)
						ui.Icon(installIcon).Style(s.Width(12), s.Height(12))
						ui.Text(count).Style(s.SingleLine(true)).Tooltip(l.t("累计下载量", "All-time downloads"))
					})
				})
			} else {
				ui.Text(item.Title).Style(grow, s.FontWeight(s.Bold), s.MaxLines(1)).Tooltip(item.Title)
				ui.Text(item.Creator).Style(muted, s.Width(238), s.MaxLines(1)).Tooltip(item.Creator)
				ui.Text(count).Style(s.Width(106), s.TextAlign(s.End))
			}
		})
		a.addLookButton(l, item, false)
	})
}
