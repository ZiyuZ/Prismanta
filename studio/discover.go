package main

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/ZiyuZ/Prismanta/studio/film"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func styleBadge(l lang, v film.LUT) string {
	switch {
	case v.ApproximateStyle():
		tag := v.Base
		if tag == "LEICAMONO" {
			tag = "LEICA"
		}
		return tag + l.t(" · 近似", " · Approx.")
	case v.DefaultStyle() == film.StyleKeep:
		return v.Base + l.t(" · 待指定", " · Unassigned")
	case v.DefaultStyle().Manual():
		return v.Base + l.t(" · 手动", " · Manual")
	default:
		return v.Base
	}
}

func (a *studio) refreshDownloads() {
	if a.refreshing.Peek() {
		return
	}
	c := ui.Current()
	a.refreshing.Set(true)
	go func() {
		counts, err := film.RefreshDownloads(context.Background())
		c.Post(func() {
			a.refreshing.Set(false)
			if a.closing {
				return
			}
			t := lang(a.english.Peek()).t
			if err != nil {
				c.Toast(t("无法刷新下载量，已保留原有数据", "Could not refresh download counts. Previous counts kept."))
				return
			}
			a.downloads.Set(counts)
			a.settings.Downloads = counts
			a.storeSettings()
			c.Toast(t("下载量已刷新", "Download counts updated"))
		})
	}()
}

type galleryState struct {
	query           *ui.Signal[string]
	adapted         *ui.Signal[bool]
	category, order *ui.Signal[int]
	scroll          *ui.ScrollState
}

func lutCategories(l lang) []string {
	t := l.t
	return []string{t("全部分类", "All categories"), t("日常", "Everyday"), t("人像", "Portrait"), t("风景", "Landscape"), t("夜景", "Night"), t("电影感", "Cinematic"), t("创意", "Creative"), t("黑白", "Monochrome")}
}

func (a *studio) lutWorkspace(l lang, enter s.Attr) {
	t := l.t
	if a.gallery == nil {
		a.gallery = &galleryState{
			query: ui.NewSignal(""), adapted: ui.NewSignal(true),
			category: ui.NewSignal(0), order: ui.NewSignal(0),
			scroll: ui.NewScrollState(),
		}
	}
	g := a.gallery
	sort := []string{t("下载量", "Downloads"), t("名称", "Name")}
	detail := a.look
	shown := ui.NewMemoFunc(func() []*film.CreatorLook {
		return film.Browse(a.community, film.BrowseOptions{
			Query: g.query.Get(), Compatible: g.adapted.Get(), Category: lutGroups[g.category.Get()],
			ByName: g.order.Get() == 1, Downloads: a.downloads.Get(),
		})
	}, slices.Equal)
	ui.WatchFunc(shown.Get, func(_, prev []*film.CreatorLook) {
		if prev != nil {
			g.scroll.ScrollTo(0, 0)
		}
	}, slices.Equal)
	ui.Column().Style(grow, enter, s.Background(s.Palette.Background)).Children(func() {
		ui.Row().Style(row, s.Height(50), s.Padding(0, 16), s.NoShrink(true)).Children(func() {
			ui.Segmented(a.lutTab, t("发现", "Discover"), t("我的 LUT", "My LUTs")).FillEqually().Label(t("LUT 视图", "LUT view")).Style(s.Width(196))
			ui.DynamicOn(a.lutTab.Get, func(tab int) {
				if tab == 1 {
					ui.Box().Style(grow)
					command(installIcon, t("导出快捷 LUT", "Export quick LUTs"), func() { a.exportLUTs(l) }).Disabled(func() bool { return len(a.quickIDs()) == 0 })
					return
				}
				ui.DynamicOn(detail.Get, func(item *film.CreatorLook) {
					if item != nil {
						back := func() { detail.Set(nil) }
						ui.Shortcut(0, ui.KeyEscape, back)
						command(backIcon, t("返回列表", "Back to gallery"), back).Tooltip("Esc")
						return
					}
					ui.SearchField(g.query).Label(t("搜索 LUT", "Search LUTs")).Placeholder(t("搜索名称或作者", "LUT or creator")).Style(s.Grow(1), s.Basis(168), s.MinWidth(168), s.MaxWidth(320))
					ui.Box().Style(grow)
					ui.Checkbox(g.adapted, t("仅显示可自动切换格调的 LUT", "Auto-switch only")).Tooltip(t("只显示能在 G100D 上自动切换照片格调的 LUT", "Only show LUTs with automatic Photo Style switching"))
					indexSelect(g.category, lutCategories(l), t("分类", "Category")).Style(s.MinWidth(0), s.Width(132), s.Padding(6, 10))
					indexSelect(g.order, sort, t("排序", "Sort by")).Style(s.MinWidth(0), s.Width(116), s.Padding(6, 10))
					ui.ButtonBase().Label(t("刷新下载量", "Refresh download counts")).Tooltip(t("刷新下载量", "Refresh download counts")).Style(tool).Disabled(a.refreshing.Get).OnClick(a.refreshDownloads).Children(func() {
						ui.DynamicOn(a.refreshing.Get, func(busy bool) {
							if busy {
								ui.Spinner()
							} else {
								ui.Icon(syncIcon)
							}
						})
					})
				})
			})
		})
		rule()
		ui.DynamicOn(a.lutTab.Get, func(tab int) {
			if tab == 1 {
				a.editor(l, s.Attr{})
				return
			}
			ui.DynamicOn(detail.Get, func(item *film.CreatorLook) {
				if item != nil {
					a.creatorDetail(l, item, func() { g.query.Set(item.Creator); detail.Set(nil) })
					return
				}
				ui.Row().Style(row, s.Padding(12, 22, 2)).Children(func() {
					ui.Text("LUMIX Lab").Style(headline)
					ui.Text(func() string { return fmt.Sprintf("%d / %d", len(shown.Get()), len(a.community)) }).Style(small)
					divider()
					a.photoPicker(l, true)
					ui.Box().Style(grow)
					a.addGalleryButton(l, shown)
				})
				ui.DynamicOn(func() bool { return len(shown.Get()) == 0 }, func(empty bool) {
					if !empty {
						grid := ui.GridView(shown, func(c *film.CreatorLook) string { return c.Code }, func(c *film.CreatorLook, _ ui.ListRow) {
							a.creatorTile(l, c, func() { detail.Set(c) }, func() { g.query.Set(c.Creator) })
						}).CellSize(218, 198).OnActivate(detail.Set).ItemLabel(func(c *film.CreatorLook) string { return c.Title })
						grid.Label(t("创作者 LUT", "Creator LUTs")).TrackScroll(g.scroll).Style(grow, s.Gap(6), s.Padding(8, 16, 14))
						return
					}
					ui.Column().Style(grow, s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).Children(func() {
						ui.Text(t("没有匹配的 LUT", "No matching LUTs")).Style(title)
						ui.Button(t("清除搜索和分类", "Clear search and category")).OnClick(func() {
							g.query.Set("")
							g.category.Set(0)
						})
					})
				})
			})
		})
	})
}

var backIcon = glyph("M9.5 3L4.5 8L9.5 13 M4.5 8H14")

func (a *studio) addGalleryButton(l lang, shown *ui.Memo[[]*film.CreatorLook]) {
	t := l.t
	batch := func() []film.LUT {
		items := shown.Get()
		out := make([]film.LUT, len(items))
		for i, item := range items {
			out[i] = item.LUT()
		}
		return out
	}
	count := func() int {
		added, err := film.NewLUTs(a.lutEntries(), batch())
		if err != nil {
			return -1
		}
		return len(added)
	}
	ui.DynamicOn(count, func(n int) {
		label := fmt.Sprintf(t("加入 %d 项", "Add %d LUTs"), n)
		if n < 0 {
			label = t("超出数量限制", "Too many LUTs")
		} else if n == 0 {
			ui.Show(func() bool { return len(shown.Get()) > 0 }, func() {
				ui.Icon(checkIcon).Style(muted)
				ui.Text(t("已全部加入", "All added")).Style(small)
			})
			return
		} else if l && n == 1 {
			label = "Add 1 LUT"
		}
		command(plusIcon, label, func() { a.addGalleryLUTs(l, batch()) }).
			Tooltip(t("将筛选结果加入我的 LUT", "Add filtered results to My LUTs")).Disabled(n <= 0)
	})
}

func (a *studio) addGalleryLUTs(l lang, batch []film.LUT) {
	previous, wasLUT, first := a.lutIndex.Peek(), a.lastLUT, a.nextID
	n := a.addLUTs(l, batch)
	if n == 0 {
		return
	}
	added := make(map[int]*lutSlot, n)
	for id := first; id < first+n; id++ {
		added[id] = a.luts[id]
	}
	message := fmt.Sprintf(l.t("已添加 %d 个 LUT", "Added %d LUTs"), n)
	if l && n == 1 {
		message = "Added 1 LUT"
	}
	ui.Current().ToastAction(message, l.t("撤销", "Undo"), func() {
		// Keep replacements, edits and pins made while the toast was visible.
		for id, v := range added {
			if v != a.luts[id] || v.entry() != v.source {
				delete(added, id)
			}
		}
		order := slices.DeleteFunc(slices.Clone(a.lutOrder.Peek()), func(id int) bool { return added[id] != nil })
		if added[a.lutIndex.Peek()] != nil {
			switch {
			case len(order) == 0:
				a.lastLUT = false
				a.lutIndex.Set(-1)
			case slices.Contains(order, previous):
				a.lastLUT = a.lastLUT && wasLUT
				a.lutIndex.Set(previous)
			default:
				a.lutIndex.Set(order[0])
			}
		}
		a.lutOrder.Set(order)
		for id := range added {
			delete(a.luts, id)
		}
	})
}

func downloadLabel(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func (a *studio) creatorTile(l lang, item *film.CreatorLook, open, byAuthor func()) {
	t := l.t
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(6)).Children(func() {
		ui.ButtonBase().Group().Label(t("预览", "Preview")+" · "+item.Title).Style(grow, s.Width(s.Fill), s.Radius(5), s.Overflow(s.Clip), s.Background(s.Palette.Surface)).OnClick(open).Children(func() {
			v := item.LUT()
			hover := s.Of(s.Opacity(0), s.GroupHover(s.Opacity(1)), ui.Animate(&ui.Transition{Animation: feedback, Opacity: true}))
			a.sampleCover(item, func(pair samplePair) {
				if pair.after != nil {
					ui.Image(pair.after).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
				} else {
					record := v.Record()
					preview(func() request { return request{a.lutPhoto(v, pair).thumb, &record, v.Tune()} }, ui.Cover)
				}
				ui.Image(func() ui.ImageSource {
					return a.lutPhoto(v, pair).preview
				}).Fit(ui.Cover).Style(s.Position(s.Absolute), s.Insets(0), s.Width(s.Fill), s.Height(s.Fill), hover)
			})

			badge := s.Of(s.Position(s.Absolute), s.Top(7), s.Padding(2, 6), s.FontSize(12), s.Background(s.RGBA(0, 0, 0, .68)), s.TextColor(s.Hex("#ffffff")), s.Radius(3))
			ui.Text(styleBadge(l, v)).Style(badge, s.Left(7))
			ui.Text(t("原图", "Original")).Style(badge, s.Right(7), hover)
		})
		ui.Row().Style(row, s.Gap(6)).Children(func() {
			ui.Column().Style(grow, s.Gap(2)).Children(func() {
				ui.Text(item.Title).Tooltip(item.Title).Style(s.MaxLines(1), s.FontSize(14), s.FontWeight(s.Bold))
				ui.Row().Style(row, s.Gap(6)).Children(func() {
					ui.ButtonBase().Label(item.Creator).Tooltip(item.Creator).Style(grow, muted, s.Align(s.Start), s.Justify(s.Start), s.Hover(s.TextColor(s.Palette.Accent))).OnClick(byAuthor).Children(func() {
						ui.Text(item.Creator).Style(s.MaxLines(1), s.FontSize(12), s.Width(s.Fill), s.TextAlign(s.Start))
					})
					ui.Icon(installIcon).Style(muted, s.Width(12), s.Height(12))
					ui.Text(func() string { return downloadLabel(item.Count(a.downloads.Get())) }).Style(s.FontSize(12), muted)
				})
			})
			a.addLookButton(l, item, false)
		})
	})
}

// Adding a look changes the draft. Only the title-bar sync command writes it.
func (a *studio) addLookButton(l lang, item *film.CreatorLook, full bool) {
	t := l.t
	found := func() int {
		for _, id := range a.lutOrder.Get() {
			v := a.luts[id].source
			if v.Code == item.Code || (v.Custom != nil && v.SameLook(item.LUT())) {
				return id
			}
		}
		return -1
	}
	ui.DynamicOn(found, func(id int) {
		label, ic := t("加入我的 LUT", "Add to My LUTs"), plusIcon
		if id >= 0 {
			label, ic = t("在我的 LUT 中打开", "Open in My LUTs"), checkIcon
		}
		fn := func() {
			if id >= 0 {
				a.openMyLUT(id)
				return
			}
			a.addLUTs(l, []film.LUT{item.LUT()})
		}
		if full {
			ui.PrimaryButton(label).Style(s.Width(s.Fill)).OnClick(fn)
			return
		}
		ui.ButtonBase().Label(label+" · "+item.Title).Tooltip(label).Style(tool, s.Width(30), s.Padding(0), s.TextColor(s.Palette.Accent), s.Background(s.Palette.Surface)).OnClick(fn).Children(func() { ui.Icon(ic) })
	})
}

func (a *studio) creatorDetail(l lang, item *film.CreatorLook, byAuthor func()) {
	t := l.t
	graded := func() *ui.Bitmap {
		if pair := a.samples.Get(); pair.item == item && a.sample.Get() == autoSample {
			return pair.after
		}
		return nil
	}
	v := item.LUT()
	record := v.Record()
	footer := s.Of(row, s.Height(52), s.NoShrink(true))
	ui.Row().Style(grow, s.Align(s.Stretch)).Children(func() {
		ui.Column().Style(grow).Children(func() {
			a.comparison(l, "LUT", a.currentPhoto, func() {
				ui.DynamicOn(graded, func(after *ui.Bitmap) {
					if after != nil {
						ui.Image(after).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill))
						return
					}
					preview(func() request { return request{a.currentPhoto().pixels, &record, v.Tune()} }, ui.Contain)
				})
			})
			ui.Row().Style(footer, s.Padding(0, 12), s.Gap(7)).Children(func() {
				a.photoPicker(l, true)
				ui.Box().Style(grow)
				a.simButton(l)
				a.compareButton(l)
			})
		})
		ui.Column().Style(s.Width(316), s.Padding(18, 18, 0), s.Gap(12)).Children(func() {
			ui.Text(item.Title).Style(title)
			ui.Row().Style(row).Children(func() {
				ui.ButtonBase().Style(grow, s.Justify(s.Start), s.TextColor(s.Palette.Accent)).Label(item.Creator).OnClick(byAuthor).Children(func() { ui.Text(item.Creator).Style(s.MaxLines(1)) })
				ui.Text(func() string {
					return fmt.Sprintf(t("%s 次下载", "%s downloads"), downloadLabel(item.Count(a.downloads.Get())))
				}).Style(small)
			})
			rule()
			styleInfo(l, v)
			rule()
			creatorOverview(l, item)
			ui.Row().Style(footer).Children(func() { a.addLookButton(l, item, true) })
		})
	})
}

func styleInfo(l lang, v film.LUT) {
	t := l.t
	ui.Row().Style(row).Children(func() {
		ui.Text(t("基础格调", "Photo Style")).Style(small)
		ui.Text(v.StyleName()).Style(grow, s.FontWeight(s.Bold), s.TextAlign(s.End))
	})
	style := v.BodyStyle
	if style == film.StyleAuto {
		style = v.DefaultStyle()
	}
	name := bodyStyleNames(l)[style]
	var note string
	switch {
	case style == film.StyleVLog:
		note = t("请在机身选择 V-Log L（最低 ISO 400）。", "Select V-Log L on the camera (minimum ISO 400).")
		if v.VLog {
			note += t("使用其他格调时，固件会近似转换输入。", " Other styles use an approximate log conversion.")
		}
	case style == film.StyleCustom:
		note = t("请在机身选择已保存的自定义格调。", "Select your saved Custom style on the camera.")
	case v.BodyStyle == film.StyleKeep:
		note = t("保持机身当前格调。", "Keeps the current Photo Style.")
	case style == film.StyleKeep:
		note = t("待指定。可在「我的 LUT」中选择机身格调，未指定时保持当前格调。", "Unassigned. Choose a Photo Style in My LUTs or keep the current camera style.")
	case v.BodyStyle == film.StyleAuto && v.ApproximateStyle():
		note = fmt.Sprintf(t("近似适配。机身将切换到 %s，影调可能与作者样片不同。", "The camera uses %s as an approximation. Tones may differ from the creator sample."), name)
	default:
		note = fmt.Sprintf(t("拍照时自动切换到%s。半按快门可刷新取景画面。", "Switches to %s for photos. Half-press the shutter to refresh the preview."), name)
	}
	ui.Text(note).Style(small, s.LineHeight(1.45))
}

func creatorOverview(l lang, item *film.CreatorLook) {
	t := l.t
	english := ui.NewSignal(bool(l))
	ui.Row().Style(row).Children(func() {
		ui.Text(t("作者介绍", "Creator notes")).Style(grow, s.FontWeight(s.Bold))
		ui.ButtonBase().Label(t("切换介绍语言", "Switch notes language")).Style(tool, s.TextColor(s.Palette.Accent)).OnClick(func() { english.Set(!english.Peek()) }).Children(func() {
			ui.Text(func() string { return lang(english.Get()).t("English", "中文") })
		})
	})
	ui.DynamicOn(english.Get, func(en bool) {
		ui.Column().Style(grow, s.Overflow(s.Scroll), s.Padding(0, 6, 0, 0)).Children(func() {
			text := item.Overview
			if !en {
				text = item.OverviewZH
			}
			ui.Text(text).Style(s.Width(s.Fill), s.LineHeight(1.55), s.NoShrink(true))
		})
	})
}
