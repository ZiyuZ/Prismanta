package main

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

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

func (g *galleryState) key() string { return film.RankingKey(g.region.Get()) }

func (a *studio) refreshGallery() {
	g := a.gallery
	if a.closing || a.dryRun || a.refreshing.Peek() || g == nil {
		return
	}
	official := a.lutTab.Peek() == discoverTab
	key := film.RankingKey(g.region.Peek())
	c := ui.Current()
	a.refreshing.Set(true)
	go func() {
		ctx := context.Background()
		var top film.Rankings
		var topErr error
		if official {
			top, topErr = film.RefreshRankings(ctx, key)
			time.Sleep(time.Second)
		}
		counts, countErr := film.RefreshDownloads(ctx)
		c.Post(func() {
			a.refreshing.Set(false)
			if a.closing || a.gallery != g {
				return
			}
			selected := film.RankingKey(g.region.Peek())
			if official && topErr == nil {
				if a.settings.Rankings == nil {
					a.settings.Rankings = make(map[string]film.Rankings)
				}
				a.settings.Rankings[key] = top
				if key == selected {
					g.tops.Set(&top)
				}
			}
			if counts != nil {
				a.downloads.Set(counts)
				a.settings.Downloads, a.settings.DownloadsUpdated = counts, time.Now().Unix()
			}
			if counts != nil || official && topErr == nil {
				a.storeSettings()
			}
			t := lang(a.english.Peek()).t
			switch {
			case topErr != nil && countErr != nil:
				c.Toast(t("刷新失败，已保留上次数据", "Refresh failed. Previous data kept."))
			case topErr != nil:
				c.Toast(t("下载量已更新，热榜仍使用上次数据", "Downloads updated. Previous charts kept."))
			case countErr != nil && official:
				c.Toast(t("热榜已更新，下载量仍使用上次数据", "Charts updated. Previous download counts kept."))
			case countErr != nil:
				c.Toast(t("下载量刷新失败，已保留上次数据", "Refresh failed. Previous download counts kept."))
			case official:
				c.Toast(t("热榜和下载量已刷新", "Charts and downloads updated"))
			default:
				c.Toast(t("下载量已刷新", "Download counts updated"))
			}
		})
	}()
}

const (
	discoverTab = iota
	allLUTsTab
	cinemaTab
	myLUTsTab
)

const chartHome = -1

type galleryState struct {
	query, search                     *ui.Signal[string]
	adapted                           *ui.Signal[bool]
	category, order, chart, maker     *ui.Signal[int]
	region                            *ui.Signal[int]
	tops                              *ui.Signal[*film.Rankings]
	scroll, overview, listing, cinema *ui.ScrollState
}

func lutCategories(l lang) []string {
	t := l.t
	return []string{t("全部分类", "All categories"), t("日常", "Everyday"), t("人像", "Portrait"), t("风景", "Landscape"), t("夜景", "Night"), t("电影感", "Cinematic"), t("创意", "Creative"), t("黑白", "Monochrome")}
}

func (a *studio) lutWorkspace(l lang, enter s.Attr) {
	t := l.t
	if a.gallery == nil {
		initial := film.CachedRankings(film.RankingKey(0), a.settings.Rankings)
		a.gallery = &galleryState{
			region: ui.NewSignal(0), tops: ui.NewSignal(&initial),
			query: ui.NewSignal(""), search: ui.NewSignal(""), adapted: ui.NewSignal(false),
			maker: ui.NewSignal(0), category: ui.NewSignal(0), order: ui.NewSignal(0), chart: ui.NewSignal(chartHome),
			cinema: ui.NewScrollState(), scroll: ui.NewScrollState(), overview: ui.NewScrollState(), listing: ui.NewScrollState(),
		}
	}
	g := a.gallery
	cinema, _ := film.Cinema() // Validated when opening the shelf.
	makers := []string{t("全部", "All")}
	for _, c := range cinema {
		if !slices.Contains(makers, c.Manufacturer) {
			makers = append(makers, c.Manufacturer)
		}
	}
	byAuthor := func(item *film.CreatorLook) {
		g.category.Set(0)
		g.query.Set(item.Creator)
		a.look.Set(nil)
		a.lutTab.Set(allLUTsTab)
	}
	ui.Column().Style(grow, enter, s.Background(s.Palette.Background)).Children(func() {
		ui.Row().Style(row, s.Height(50), s.Padding(0, 16), s.NoShrink(true)).Children(func() {
			ui.Segmented(a.lutTab, t("排行", "Rankings"), "LUMIX Lab", t("风格模拟", "Looks"), t("我的 LUT", "My LUTs")).
				FillEqually().Label(t("LUT 视图", "LUT view")).Style(s.Width(384)).OnChange(func() { a.look.Set(nil) })
			ui.DynamicOn(a.lutTab.Get, func(tab int) {
				if tab == myLUTsTab {
					ui.Box().Style(grow)
					command(installIcon, t("导出收藏的 LUT", "Export favorite LUTs"), func() { a.exportLUTs(l) }).Disabled(func() bool { return len(a.quickIDs()) == 0 })
					return
				}
				ui.DynamicOn(a.look.Get, func(item *film.CreatorLook) {
					if item != nil {
						back := func() { a.look.Set(nil) }
						ui.Shortcut(0, ui.KeyEscape, back)
						command(backIcon, t("返回列表", "Back to list"), back).Tooltip("Esc")
						return
					}
					if tab == cinemaTab {
						ui.Box().Style(grow)
						a.photoPicker(l, true)
						return
					}
					query := g.search
					if tab == allLUTsTab {
						query = g.query
					}
					ui.SearchField(query).Label(t("搜索 LUT", "Search LUTs")).Placeholder(t("搜索名称或作者", "LUT or creator")).Style(s.Grow(1), s.Basis(175), s.MinWidth(150), s.MaxWidth(320))
					ui.Box().Style(grow)
					ui.Checkbox(g.adapted, t("仅显示可自动切换格调的 LUT", "Auto-switch only")).Tooltip(t("只显示能在 G100D 上自动切换照片格调的 LUT", "Only show LUTs with automatic Photo Style switching"))
					label := t("刷新下载量", "Refresh download counts")
					if tab == discoverTab {
						label = t("刷新热榜和下载量", "Refresh charts and downloads")
					}
					ui.ButtonBase().Label(label).Tooltip(func() string {
						if a.refreshing.Get() {
							return t("正在刷新…", "Refreshing…")
						}
						if updated := a.settings.DownloadsUpdated; updated != 0 {
							return label + t(" · 下载量更新于 ", " · Counts updated ") + time.Unix(updated, 0).Format("01/02 15:04")
						}
						return label
					}).Style(tool).Disabled(func() bool { return a.dryRun || a.refreshing.Get() }).OnClick(a.refreshGallery).Children(func() {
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
		ui.DynamicOn(a.lutTab.Get, func(tab int) {
			if tab == myLUTsTab {
				rule()
				a.editor(l, s.Attr{})
				return
			}
			if tab == discoverTab {
				ui.Watch(g.key, func(key, _ string) {
					current := film.CachedRankings(key, a.settings.Rankings)
					g.tops.Set(&current)
				})
			}
			shown := ui.NewMemoFunc(func() []*film.CreatorLook {
				if tab == cinemaTab {
					maker := g.maker.Get()
					out := make([]*film.CreatorLook, 0, len(cinema))
					for i := range cinema {
						if maker == 0 || cinema[i].Manufacturer == makers[maker] {
							out = append(out, &cinema[i])
						}
					}
					return out
				}
				opts := film.BrowseOptions{Compatible: g.adapted.Get(), Downloads: a.downloads.Get()}
				if tab == allLUTsTab {
					opts.Query, opts.Category, opts.ByName = g.query.Get(), lutGroups[g.category.Get()], g.order.Get() == 1
				} else {
					opts.Query = g.search.Get()
					if group := g.chart.Get(); group != chartHome {
						return g.tops.Get().Select(group, film.Browse(a.community, opts))
					}
				}
				return film.Browse(a.community, opts)
			}, slices.Equal)
			ui.WatchFunc(shown.Get, func(_, prev []*film.CreatorLook) {
				if prev != nil {
					if tab == cinemaTab {
						g.cinema.ScrollTo(0, 0)
					} else if tab == allLUTsTab {
						g.scroll.ScrollTo(0, 0)
					} else {
						g.listing.ScrollTo(0, 0)
					}
				}
			}, slices.Equal)
			ui.DynamicOn(a.look.Get, func(item *film.CreatorLook) {
				switch {
				case item != nil:
					rule()
					a.creatorDetail(l, item, func() { byAuthor(item) })
				case tab == discoverTab:
					a.downloadCharts(l, shown)
				default:
					a.lookGrid(l, shown, byAuthor, tab == cinemaTab, makers)
				}
			})
		})
	})
}

func (a *studio) lookGrid(l lang, shown *ui.Memo[[]*film.CreatorLook], byAuthor func(*film.CreatorLook), cinema bool, makers []string) {
	t := l.t
	g := a.gallery
	scroll, label := g.scroll, t("创作者 LUT", "Creator LUTs")
	if cinema {
		scroll, label = g.cinema, t("风格模拟", "Looks")
	}
	rule()
	ui.Row().Style(row, s.Padding(9, 22)).Children(func() {
		if cinema {
			libraryHeading(label, func() string { return strconv.Itoa(len(shown.Get())) })
			divider()
			ui.Segmented(g.maker, makers...).Label(t("厂商", "Manufacturer"))
			ui.Box().Style(grow)
		} else {
			libraryHeading("LUMIX Lab", func() string { return fmt.Sprintf("%d / %d", len(shown.Get()), len(a.community)) })
			divider()
			a.photoPicker(l, true)
			ui.Box().Style(grow)
			indexSelect(g.category, lutCategories(l), t("分类", "Category")).Style(s.MinWidth(0), s.Width(132), s.Padding(6, 10))
			indexSelect(g.order, []string{t("下载量", "Downloads"), t("名称", "Name")}, t("排序", "Sort by")).Style(s.MinWidth(0), s.Width(116), s.Padding(6, 10))
		}
		a.addGalleryButton(l, shown)
	})
	scrollRule(scroll)
	ui.DynamicOn(func() bool { return len(shown.Get()) == 0 }, func(empty bool) {
		if empty {
			emptyLooks(l, func() { g.query.Set(""); g.category.Set(0) })
			return
		}
		grid := ui.GridView(shown, func(c *film.CreatorLook) string { return c.Code }, func(c *film.CreatorLook, _ ui.ListRow) {
			a.creatorTile(l, c, func() { a.look.Set(c) }, func() { byAuthor(c) })
		}).OnActivate(a.look.Set).ItemLabel(func(c *film.CreatorLook) string { return c.Title })
		if cinema {
			grid.CellSize(264, 204)
		} else {
			grid.CellSize(218, 198)
		}
		grid.Label(label).TrackScroll(scroll).Style(grow, s.Gap(6), s.Padding(8, 16, 14))
	})
}

func emptyLooks(l lang, clear func()) {
	ui.Column().Style(grow, s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).Children(func() {
		ui.Text(l.t("没有匹配的 LUT", "No matching LUTs")).Style(title)
		ui.Button(l.t("清除筛选", "Clear filters")).OnClick(clear)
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
	previous, wasLUT, first := a.lutIndex.Peek(), a.lastLUT.Peek(), a.nextID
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
				a.lastLUT.Set(false)
				a.lutIndex.Set(-1)
			case slices.Contains(order, previous):
				a.lastLUT.Set(a.lastLUT.Peek() && wasLUT)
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

func (a *studio) lookImage(item *film.CreatorLook, pair samplePair) {
	if pair.after != nil {
		ui.Image(pair.after).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
		return
	}
	v := item.LUT()
	record := v.Record()
	preview(func() request { return request{a.lutPhoto(v, pair).thumb, &record, v.Tune()} }, ui.Cover)
}

type originalOverlay func(func() ui.ImageSource)

func galleryPreview(l lang, name, tag string, open func(), draw func(original originalOverlay)) {
	t := l.t
	ui.ButtonBase().Group().Label(t("预览", "Preview")+" · "+name).Style(grow, s.Width(s.Fill), s.Radius(5), s.Overflow(s.Clip), s.Background(s.Palette.Surface)).OnClick(open).Children(func() {
		hover := s.Of(s.Opacity(0), s.GroupHover(s.Opacity(1)), ui.Animate(&ui.Transition{Animation: feedback, Opacity: true}))
		draw(func(source func() ui.ImageSource) {
			ui.Image(source).Fit(ui.Cover).Style(s.Position(s.Absolute), s.Insets(0), s.Width(s.Fill), s.Height(s.Fill), hover)
		})
		badge := s.Of(s.Position(s.Absolute), s.Top(7), s.Padding(2, 6), s.FontSize(12), s.Background(s.RGBA(0, 0, 0, .68)), s.TextColor(s.Hex("#ffffff")), s.Radius(3))
		if tag != "" {
			ui.Text(tag).Style(badge, s.Left(7))
		}
		ui.Text(t("原图", "Original")).Style(badge, s.Right(7), hover)
	})
}

func (a *studio) creatorTile(l lang, item *film.CreatorLook, open, byAuthor func()) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(6)).Children(func() {
		v := item.LUT()
		tag := ""
		if !v.StudioBuiltin() {
			tag = styleBadge(l, v)
		}
		galleryPreview(l, item.Title, tag, open, func(original originalOverlay) {
			a.sampleCover(v.CreatorLook(), func(pair samplePair) {
				a.lookImage(item, pair)
				original(func() ui.ImageSource { return a.lutPhoto(v, pair).preview })
			})
		})
		ui.Row().Style(row, s.Gap(6)).Children(func() {
			ui.Column().Style(grow, s.Gap(2)).Children(func() {
				ui.Text(item.Title).Tooltip(item.Title).Style(s.MaxLines(1), s.FontSize(14), s.FontWeight(s.Bold))
				ui.Row().Style(row, s.Gap(6)).Children(func() {
					if item.LUT().StudioBuiltin() {
						ui.Text(item.Creator).Style(small, s.MaxLines(1))
						return
					}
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
		ui.ButtonBase().Label(label+" · "+item.Title).Tooltip(label).Style(tool, s.Width(30), s.Padding(0),
			s.TextColor(s.Palette.Accent), s.When(id < 0, s.Background(s.Palette.Surface))).OnClick(fn).Children(func() { ui.Icon(ic) })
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
					a.photoPreview(func() request { return request{a.currentPhoto().pixels, &record, v.Tune()} })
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
				if v.StudioBuiltin() {
					ui.Text(item.Creator).Style(small)
					return
				}
				ui.ButtonBase().Style(grow, s.Justify(s.Start), s.TextColor(s.Palette.Accent)).Label(item.Creator).OnClick(byAuthor).Children(func() { ui.Text(item.Creator).Style(s.MaxLines(1)) })
				ui.Text(func() string {
					return fmt.Sprintf(t("%s 次下载", "%s downloads"), downloadLabel(item.Count(a.downloads.Get())))
				}).Style(small)
			})
			rule()
			styleInfo(l, v)
			rule()
			if v.StudioBuiltin() {
				ui.Column().Style(grow).Children(func() { ui.Text(t(item.OverviewZH, item.Overview)).Style(s.Width(s.Fill), s.LineHeight(1.55)) })
			} else {
				creatorOverview(l, item)
			}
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
		note = t("V-Log L 自动切换为实验功能。请在录制前确认机身格调和 ISO（最低 400）。", "V-Log L auto-switching is experimental. Check the camera style and ISO (minimum 400) before recording.")
		if v.VLog {
			note += t("未切换时使用近似转换。", " Other styles use an approximate log conversion.")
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
		note = fmt.Sprintf(t("拍照时自动切换到%s。", "Automatically switches to %s for photos."), name)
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
