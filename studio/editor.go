package main

import (
	"fmt"
	"slices"

	"github.com/ZiyuZ/Prismanta/studio/film"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var lutGroups = []film.LUTCategory{0, film.Everyday, film.Portrait, film.Landscape, film.Night, film.Cinematic, film.Creative, film.Mono}

// Filters belong to the workspace, not the lifetime of a translated page.
type libraryFilter struct {
	query           *ui.Signal[string]
	scope, category *ui.Signal[int]
	scroll          *ui.ScrollState
}

func newLibraryFilter() *libraryFilter {
	return &libraryFilter{query: ui.NewSignal(""), scope: ui.NewSignal(0), category: ui.NewSignal(0)}
}

func (f *libraryFilter) clear() {
	f.query.Set("")
	f.scope.Set(0)
	f.category.Set(0)
	f.scroll = nil
}

func (a *studio) clearLibraryFilters() {
	a.filmFilter.clear()
	a.browseFilter.clear()
	a.lutFilter.clear()
}

func (a *studio) openMyLUT(id int) {
	a.lutFilter.clear()
	if id >= 0 {
		a.lutIndex.Set(id)
	}
	a.paneHidden.Set(false)
	a.look.Set(nil)
	a.lutTab.Set(myLUTsTab)
	a.page.Set(2)
}

func indexSelect(value *ui.Signal[int], options []string, label string) ui.Element {
	selected := ui.NewSignal(options[value.Peek()])
	ui.Watch(value.Get, func(n, _ int) { selected.Set(options[n]) })
	return ui.Select(selected, options).Label(label).OnChange(func() {
		value.Set(slices.Index(options, selected.Peek()))
	})
}

func followSelection[K comparable](f *libraryFilter, list *ui.ListElement[K, K], items *ui.Memo[[]K], selected *ui.Signal[K]) {
	restore := f.scroll != nil
	scroll := f.scroll
	if scroll == nil {
		scroll = ui.NewScrollState()
	}
	list.TrackScroll(scroll)
	ui.OnCleanup(func() { f.scroll = scroll })
	ui.WatchFunc(items.Get, func(rows, prev []K) {
		if len(rows) == 0 {
			return
		}
		i := slices.Index(rows, selected.Peek())
		switch {
		case i < 0:
			selected.Set(rows[0])
			list.ScrollTo(0, s.Start)
		case !restore || prev != nil:
			list.ScrollTo(i, 0)
		}
	}, slices.Equal)
}

func (a *studio) editor(l lang, enter s.Attr) {
	isLUT := a.page.Peek() == 2
	var hasRows func() bool
	a.workspace(l, enter, func() {
		if isLUT {
			hasRows = a.lutList(l)
		} else {
			hasRows = a.filmList(l)
		}
	}, func() {
		ui.DynamicOn(hasRows, func(available bool) {
			if !available {
				ui.Column().Style(grow, s.Background(s.Palette.Background)).Children(func() {
					ui.Row().Style(row, s.Padding(0, 12), s.Height(46)).Children(func() { a.sidebarButton(l) })
					a.emptyLibrary(l, isLUT)
				})
				return
			}
			a.lastLUT.Set(isLUT)
			a.previewPanel(l, isLUT)
		})
	})
}

func (a *studio) emptyLibrary(l lang, isLUT bool) {
	t, f := l.t, a.filmFilter
	if isLUT {
		f = a.lutFilter
	}
	ui.Column().Style(s.Background(s.Palette.Background), s.Gap(12), grow, s.Justify(s.Center), s.Align(s.Center)).Children(func() {
		clearFilters := func() {
			ui.Text(t("没有匹配的项目", "No matching items")).Style(title)
			ui.Button(t("清除筛选", "Clear filters")).OnClick(func() { f.clear(); a.paneHidden.Set(false) })
		}
		ui.Dynamic(func() {
			if !isLUT {
				if f.scope.Get() == 1 && len(a.favoriteFilms()) == 0 {
					ui.Text(t("还没有收藏的胶片", "No favorite films yet")).Style(title)
					ui.Button(t("查看全部胶片", "View all films")).OnClick(func() { f.clear(); a.paneHidden.Set(false) })
				} else {
					clearFilters()
				}
				return
			}
			if f.query.Get() == "" && f.scope.Get() == 2 {
				ui.Text(t("还没有自定义 LUT", "No custom LUTs yet")).Style(title)
				ui.Button(t("导入本地 LUT", "Import LUTs")).Disabled(a.importing.Get).OnClick(func() { a.chooseLUTs(l) })
			} else if len(a.lutOrder.Get()) == 0 {
				ui.Text(t("还没有添加 LUT", "No LUTs yet")).Style(title)
				ui.Button(t("查看排行", "View rankings")).OnClick(func() { a.look.Set(nil); a.lutTab.Set(discoverTab) })
			} else if f.scope.Get() == 1 && len(a.quickIDs()) == 0 {
				ui.Text(t("还没有收藏的 LUT", "No favorite LUTs yet")).Style(title)
				ui.Button(t("查看全部 LUT", "View all LUTs")).OnClick(func() { f.clear(); a.paneHidden.Set(false) })
			} else {
				clearFilters()
			}
		})
	})
}

func (a *studio) photoStage(l lang, isLUT bool) {
	t := l.t
	effect := t("胶片模拟", "Film simulation")
	if isLUT {
		effect = "LUT"
	}
	a.photoToolbar(l, isLUT)
	a.comparison(l, effect, a.currentPhoto, func() {
		a.photoPreview(func() request {
			src := a.currentPhoto().pixels
			if isLUT {
				if v := a.luts[a.lutIndex.Get()]; v != nil {
					return request{src, &v.record, v.entry().Tune()}
				}
			}
			return a.filmRequest(src)
		})
	})
}

func (a *studio) comparison(l lang, effect string, src func() *photo, draw func()) {
	ui.Column().Style(grow, s.Background(s.Hex("#1b1c1e")), s.Padding(14)).Children(func() {
		panes := ui.Row().Style(grow, s.Gap(14), s.Align(s.Stretch))
		room := panes.Size()
		panes.Children(func() {
			ui.Show(a.compare.Get, func() {
				original := ui.Box().Style(s.Width(func() float32 { return max(0, (room.Get().Width-14)/2) }), s.Overflow(s.Clip),
					ui.Animate(&ui.Transition{Animation: glide, Opacity: true}),
					s.Enter(s.Collapse(true), s.Opacity(0)), s.Exit(s.Collapse(true), s.Opacity(0)))
				original.Children(func() {
					ui.Image(func() ui.ImageSource { return src().original }).Style(s.Width(s.Fill), s.Height(s.Fill))
					photoLabel(original, src, l.t("原图", "Original"))
				})
			})
			graded := ui.Box().Style(grow)
			graded.Children(func() {
				draw()
				ui.DynamicOn(a.compare.Get, func(sideBySide bool) {
					if sideBySide {
						photoLabel(graded, src, effect)
					} else {
						a.photoWipe(graded, l, effect, src)
					}
				})
			})
		})
	})
}

func (a *studio) sidebarButton(l lang) {
	toggle := func() string {
		if a.paneHidden.Get() {
			return l.t("展开侧栏", "Show sidebar")
		}
		return l.t("收起侧栏", "Hide sidebar")
	}
	ui.ButtonBase().Label(toggle).Tooltip(func() string { return toggle() + "  ·  Ctrl+B" }).Style(tool).OnClick(a.togglePane).Children(func() { ui.Icon(panelIcon) })
}

func (a *studio) photoToolbar(l lang, isLUT bool) {
	ui.Row().Style(row, s.Gap(7), s.Padding(0, 12), s.Height(46), s.NoShrink(true), s.Background(s.Palette.Background)).Children(func() {
		a.sidebarButton(l)
		divider()
		a.photoPicker(l, isLUT)
		if a.page.Peek() == 0 {
			ui.Text(func() string {
				if isLUT {
					if v := a.luts[a.lutIndex.Get()]; v != nil {
						return v.source.Name
					}
				}
				return a.selected.Get()
			}).Style(grow, small, s.TextAlign(s.End), s.MaxLines(1), s.Padding(0, 5))
			divider()
		} else {
			ui.Box().Style(grow)
		}
		a.simButton(l)
		a.compareButton(l)
	})
}

var sampleIcon = glyph("M1.5 2.5H14.5V13.5H1.5Z M1.5 11.5L6 7L9 10L11 8L14.5 11.5 M11.5 5.5A1 1 0 1 1 9.5 5.5A1 1 0 1 1 11.5 5.5")
var shuffleIcon = glyph("M2 4H4C7 4 9 12 12 12H14 M12 10L14 12L12 14 M2 12H4C5 12 6 11 7 9.5 M9 6.5C10 5 11 4 12 4H14 M12 2L14 4L12 6")
var photoArrow = glyph("M3 6L8 11L13 6")

func (a *studio) photoPicker(l lang, byScene bool) {
	t := l.t
	command(folderIcon, t("打开照片", "Open photo"), a.choosePhoto).Tooltip("Ctrl+O")
	divider()
	open := ui.NewSignal(false)
	author := t("作者样片", "Creator sample")
	cinema := func() bool {
		return byScene && (a.currentLUT().StudioBuiltin() || a.page.Get() == 2 && a.lutTab.Get() == cinemaTab)
	}
	selected := func(i int) int {
		if i == autoSample && cinema() {
			return randomSample
		}
		return i
	}
	label := func(i int) string {
		switch i {
		case randomSample:
			return t("随机照片", "Random photos")
		case autoSample:
			return t("自动选图", "Auto photo")
		case localSample:
			return t("我的照片", "My photo")
		}
		p := samplePhotos[i]
		return t(p.zh, p.en)
	}
	choose := func(i int) {
		a.loadingSample.Set(false)
		a.sample.Set(i)
		open.Set(false)
	}
	button := ui.ButtonBase().Label(t("选择照片", "Choose photo")).Style(tool).OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
		ui.Show(a.loadingSample.Get, func() {
			ui.Spinner().Style(s.Width(16), s.Height(16))
			ui.Text(t("正在下载", "Downloading"))
		}, func() {
			ui.DynamicOn(func() int { return selected(a.sample.Get()) }, func(mode int) {
				if mode == autoSample && !byScene {
					ui.Icon(cubeIcon)
					return
				}
				if mode == randomSample {
					ui.Icon(shuffleIcon)
					return
				}
				ui.Image(func() ui.ImageSource { return a.currentPhoto().preview }).Fit(ui.Cover).Style(s.Width(30), s.Height(20), s.Radius(3))
			})
			ui.Text(func() string {
				i := selected(a.sample.Get())
				if byScene && i == autoSample && a.samples.Get().before != nil {
					return author
				}
				return label(i)
			})
		})
		ui.Icon(photoArrow).Style(s.Width(13))
	})
	ui.Popover(button, open, func(panel ui.Element) {
		panel.Style(s.Padding(6), s.Gap(3))
		active := selected(a.sample.Peek())
		filmGrid := a.page.Peek() == 1 && a.filmTab.Peek() == filmLibraryTab && a.filmDetail.Peek() == ""
		ui.Row().Style(row, s.Gap(4)).Children(func() {
			command(shuffleIcon, label(randomSample), func() {
				a.reshufflePhotos()
				choose(randomSample)
			}).Tooltip(t("为每款效果随机选图，再点一次换一组", "Shuffle the sample photos for each look")).Style(s.When(active == randomSample, s.TextColor(s.Palette.Accent)))
			lutGrid := a.page.Peek() == 2 && a.lutTab.Peek() != myLUTsTab && a.look.Peek() == nil
			if active == randomSample && !filmGrid && !lutGrid {
				command(sampleIcon, t("固定这张", "Use this photo"), func() {
					choose(a.randomPhotoIndex(a.currentLUT()))
				})
			}
		})
		if !byScene {
			ui.Row().Style(row, s.Gap(4)).Children(func() {
				command(cubeIcon, label(autoSample), func() { choose(autoSample) }).Tooltip(t("为每款胶片固定分配一张内置照片", "Use a consistent sample photo for each film")).Style(s.When(active == autoSample, s.TextColor(s.Palette.Accent)))
				if active == autoSample && !filmGrid {
					command(sampleIcon, t("固定这张", "Use this photo"), func() { choose(a.filmSampleIndex(a.currentFilmName())) })
				}
			})
		} else if !cinema() {
			ui.Row().Style(row, s.Gap(4)).Children(func() {
				ui.Dynamic(func() {
					p, item := a.samples.Get(), a.currentLUT().CreatorLook()
					auto := a.sample.Get() == autoSample
					command(cubeIcon, label(autoSample), func() { choose(autoSample) }).
						Tooltip(t("优先使用已缓存的作者原图，否则按 LUT 匹配内置照片", "Use the cached creator original when available, otherwise match a built-in photo to the LUT")).
						Style(s.When(auto && p.before == nil, s.TextColor(s.Palette.Accent)))
					if item != nil {
						icon, tip := installIcon, t("下载并缓存作者原图和成片", "Download and cache the original and graded photos")
						if p.after != nil {
							icon, tip = sampleIcon, t("使用已缓存的作者原图", "Use the cached creator original")
						}
						command(icon, author, func() {
							if p.after != nil {
								choose(autoSample)
								return
							}
							open.Set(false)
							a.loadingSample.Set(true)
						}).Tooltip(tip).Disabled(a.loadingSample.Get).
							Style(s.When(auto && p.before != nil, s.TextColor(s.Palette.Accent)))
					}
				})
			})
		}
		if !byScene {
			ui.Text(t("同图对比", "Same photo for all films")).Style(small, s.Padding(4, 6))
		}
		const columns = 5
		for start := 0; start < len(samplePhotos); start += columns {
			ui.Row().Style(s.Gap(3)).Children(func() {
				for i := start; i < min(start+columns, len(samplePhotos)); i++ {
					ui.ButtonBase().Label(label(i)).Tooltip(label(i)).Style(flatButton, s.Width(64), s.Height(44), s.Radius(5), s.Padding(3),
						s.When(active == i, s.Background(s.Palette.Accent))).OnClick(func() { choose(i) }).Children(func() {
						ui.Image(a.samplePhoto(i).preview).Fit(ui.Cover).Style(s.Width(58), s.Height(38), s.Radius(3))
					})
				}
			})
		}

		if a.local.Peek() != nil {
			command(folderIcon, label(localSample), func() { choose(localSample) }).Style(s.AlignSelf(s.Start))
		}
	})
}

func (a *studio) compareButton(l lang) {
	command(compareIcon, l.t("左右对比", "Compare"), func() { a.compare.Set(!a.compare.Peek()) }).Style(s.Dynamic(func() s.Attr {
		if a.compare.Get() {
			return s.Of(s.Background(s.Palette.SurfacePressed), s.TextColor(s.Palette.Accent))
		}
		return s.Attr{}
	}))
}
func (a *studio) previewPanel(l lang, isLUT bool) {
	ui.Column().Style(grow).Children(func() {
		a.photoStage(l, isLUT)
		if isLUT {
			ui.DynamicOn(a.lutIndex.Get, func(i int) { a.lutControls(l, i) })
		} else {
			ui.DynamicOn(a.selected.Get, func(name string) { a.slots[name].controls(l) })
		}
	})
}

func photoBounds(room ui.Size, src *photo) ui.Rect {
	w, h := src.original.Size()
	scale := min(room.Width/float32(w), room.Height/float32(h))
	width, height := float32(w)*scale, float32(h)*scale
	return ui.Rect{X: (room.Width - width) / 2, Y: (room.Height - height) / 2, W: width, H: height}
}

func photoBadge(name string, pos s.Attr) {
	ui.Badge(name).Style(reveal, s.Position(s.Absolute), s.Padding(4, 10),
		s.Background(s.RGBA(0, 0, 0, 0.62)), s.TextColor(s.RGB(255, 255, 255)), pos)
}

func photoLabel(box ui.Element, src func() *photo, name string) {
	size := box.Size()
	photoBadge(name, s.Dynamic(func() s.Attr {
		r := photoBounds(size.Get(), src())
		return s.Of(s.Left(8+r.X), s.Top(8+r.Y))
	}))
}

var wipeIcon = glyph("M5.5 4L1.5 8L5.5 12 M10.5 4L14.5 8L10.5 12")

func (a *studio) photoWipe(box ui.Element, l lang, effect string, src func() *photo) {
	size := box.Size()
	bounds := ui.NewMemo(func() ui.Rect { return photoBounds(size.Get(), src()) })
	cut := func() float32 { return bounds.Get().W * float32(a.wipe.Get()/100) }
	ui.Box().Style(s.Position(s.Absolute), s.Dynamic(func() s.Attr {
		r := bounds.Get()
		return s.Of(s.Left(r.X), s.Top(r.Y), s.Width(r.W), s.Height(r.H))
	})).Children(func() {
		// Clip the original at full size. Moving the slider never rerenders the LUT.
		ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0), s.Width(cut), s.Overflow(s.Clip)).Children(func() {
			ui.Image(func() ui.ImageSource { return src().original }).Style(s.Position(s.Absolute), s.Left(0), s.Top(0),
				s.Width(func() float32 { return bounds.Get().W }), s.Height(func() float32 { return bounds.Get().H }))
		})
		ui.Show(func() bool { return cut() > 92 }, func() { photoBadge(l.t("原图", "Original"), s.Of(s.Top(8), s.Left(8))) })
		ui.Show(func() bool { return bounds.Get().W-cut() > 138 }, func() { photoBadge(effect, s.Of(s.Top(8), s.Right(8))) })
		ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(func() float32 { return cut() - 1 }),
			s.Width(2), s.Background(s.Hex("#ffffff")), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Box().Style(s.Width(32), s.Height(32), s.Radius(16), s.Background(s.RGBA(0, 0, 0, .76)),
				s.BorderWidth(2), s.BorderColor(s.Hex("#ffffff")), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(wipeIcon).Style(s.TextColor(s.Hex("#ffffff")))
			})
		})
		ui.SliderBase(a.wipe, 0, 100).Label(l.t("对比分界线", "Comparison divider")).Style(
			s.Position(s.Absolute), s.Insets(0), s.Cursor(s.CursorResizeEW), s.FocusVisible(s.BorderWidth(1), s.BorderColor(s.Palette.Accent)))
	})
}

func (a *studio) choosePhoto() {
	c := ui.Current()
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.window, Filters: []mygo.FileFilter{{Name: "JPEG, PNG, WebP", Extensions: []string{"jpg", "jpeg", "png", "webp"}}}})
		if err != nil {
			c.Post(func() { c.Toast(err.Error()) })
			return
		}
		if len(paths) == 0 {
			return
		}
		photo, err := openPhoto(paths[0])
		c.Post(func() {
			if err != nil {
				c.Toast(err.Error())
				return
			}
			a.local.Set(photo)
			a.sample.Set(localSample)
		})
	}()
}

var checkIcon = glyph("M2.5 8.5L6 12L13.5 4")
var plusIcon = glyph("M2 8H14 M8 2V14")

func (a *studio) filmRows(l lang, mine bool) ([]string, []string, *ui.Memo[[]string]) {
	t := l.t
	filter := a.browseFilter
	if mine {
		filter = a.filmFilter
	}
	cats := []string{t("全部分类", "All categories"), t("负片", "Negative"), t("反转片", "Slide"), t("电影", "Cinema"), t("黑白", "Monochrome"), t("即时成像", "Instant"), 7: t("特殊胶片", "Special")}
	// The card format reserves 6 for Digital. Only offer populated categories.
	var options []string
	var groups []int
	for id, label := range cats {
		if label != "" {
			options = append(options, label)
			groups = append(groups, id)
		}
	}
	shown := ui.NewMemoFunc(func() []string {
		group := groups[filter.category.Get()]
		set := filter.scope.Get()
		q := filter.query.Get()
		var out []string
		for _, name := range a.order.Get() {
			f := a.slots[name]
			if mine {
				if !f.included.Get() || set == 1 && !f.favorite.Get() {
					continue
				}
			} else if set == 1 && !f.included.Get() || set == 2 && f.included.Get() || set == 3 && !f.favorite.Get() {
				continue
			}
			if (group == 0 || group == f.Category) && f.Matches(q) {
				out = append(out, name)
			}
		}
		return out
	}, slices.Equal)
	return cats, options, shown
}

func (a *studio) filmActions(l lang, name string) {
	t, f, c := l.t, a.slots[name], ui.Current()
	favoriteButton(l, name, f.favorite, f.included)
	ui.ButtonBase().Label(t("切换胶片选择", "Toggle film")+" · "+name).Style(flatButton, s.Width(26), s.Height(28), s.Radius(5), s.Dynamic(func() s.Attr {
		if f.included.Get() {
			return s.TextColor(marker)
		}
		return muted
	})).Tooltip(func() string {
		if f.included.Get() {
			return t("从我的胶片移除", "Remove from My films")
		}
		return t("添加到我的胶片", "Add to My films")
	}).OnClick(func() {
		if f.included.Peek() && len(a.selectedFilms()) == 1 {
			c.Toast(t("请至少保留一种胶片", "Keep at least one film"))
			return
		}
		f.included.Set(!f.included.Peek())
		if !f.included.Peek() {
			f.favorite.Set(false)
		}
	}).Children(func() {
		ui.Icon(func() *ui.SVG {
			if f.included.Get() {
				return checkIcon
			}
			return plusIcon
		})
	})
}

func (a *studio) filmList(l lang) func() bool {
	t := l.t
	filter := a.filmFilter
	cats, options, shown := a.filmRows(l, true)
	ui.Column().Style(pane).Children(func() {
		ui.Row().Style(row, s.Padding(0, 4), s.Height(28)).Children(func() {
			libraryHeading(t("我的胶片", "My films"), func() string {
				return fmt.Sprint(len(a.selectedFilms()))
			})
		})
		ui.SearchField(filter.query).Placeholder(t("搜索胶片、缩写或品牌", "Film, initials or brand")).Label(t("搜索", "Search"))
		indexSelect(filter.category, options, t("分类", "Category"))
		ui.Segmented(filter.scope, t("全部", "All"), t("收藏", "Favorites")).FillEqually().Label(t("胶片筛选", "Film filter"))
		identity := func(name string) string { return name }
		move := moveVisible(a.order, shown)
		list := ui.List(shown, identity, func(name string, r ui.ListRow) {
			f := a.slots[name]
			orderMenu(l, r, shown, move)
			ui.Row().Group().Style(row, s.Gap(8), s.Padding(4, 6), s.Height(54)).Children(func() {
				orderGrip(l)
				ui.Image(f.icon).Style(selectionMotion(r), s.Width(39), s.Height(44))
				ui.Column().Style(grow, s.Gap(2)).Children(func() {
					ui.Text(name).Tooltip(name).Style(s.FontSize(14), s.FontWeight(s.Bold), s.MaxLines(1))
					ui.Text(cats[f.Category]).Style(s.FontSize(12), s.Opacity(0.72))
				})
				a.filmActions(l, name)
			})
		}).Select(a.selected).RowHeight(54).RowLabel(identity).MoveAnimation(ui.Snappy).Reorder(move)
		list.Label(t("胶片顺序", "Film order")).Style(grow)
		followSelection(filter, list, shown, a.selected)
	})
	return func() bool { return len(shown.Get()) > 0 }
}

func orderGrip(l lang) {
	ui.Icon(gripIcon).Style(muted, s.Width(12)).Tooltip(l.t("拖动或右键调整顺序", "Drag or right-click to reorder"))
}

func moveVisible[K comparable](order *ui.Signal[[]K], shown *ui.Memo[[]K]) func([]int, int) {
	return func(rows []int, to int) {
		visible := shown.Peek()
		order.Set(replaceVisible(order.Peek(), visible, ui.MoveItems(visible, rows, to)))
	}
}

func orderMenu[K comparable](l lang, r ui.ListRow, shown *ui.Memo[[]K], move func([]int, int)) {
	r.Element().ContextMenu(func(m *ui.Menu) {
		i, n := r.Index(), len(shown.Peek())
		item := func(label string, to int, disabled bool) {
			m.Item(label).Disabled(disabled).OnClick(func() { move([]int{i}, to) })
		}
		item(l.t("移到顶部", "Move to top"), 0, i == 0)
		item(l.t("上移", "Move up"), i-1, i == 0)
		// MoveItems inserts before the target in the original list.
		item(l.t("下移", "Move down"), i+2, i == n-1)
		item(l.t("移到底部", "Move to bottom"), n, i == n-1)
	})
}

// Only change positions occupied by the filtered rows.
func replaceVisible[T comparable](order, visible, moved []T) []T {
	out := slices.Clone(order)
	j := 0
	for i, name := range order {
		if j < len(visible) && name == visible[j] {
			out[i] = moved[j]
			j++
		}
	}
	return out
}

func (f *slot) controls(l lang) {
	t := l.t
	ui.Column().Style(dock).Children(func() {
		ui.Row().Style(row).Children(func() {
			ui.Text(f.Name).Style(headline, s.MaxLines(1))
			if f.ISO != "" {
				ui.Text("ISO " + f.ISO).Style(muted)
			}
			ui.Box().Style(grow)
			if len(f.scans) > 1 {
				ui.Select(f.version, f.scans).Label(t("扫描版本", "Scan")).Style(s.Width(175))
			}
			command(resetIcon, t("重置", "Reset"), f.reset).Disabled(func() bool {
				e := f.entry()
				return e.Grain == 1 && e.Version == 0 && e.Tune == (film.Tune{Strength: 100, Diffusion: 1, Halation: 1})
			})
		})
		ui.Row().Style(s.Gap(26)).Children(func() {
			ui.Column().Style(grow, s.Gap(4)).Children(func() {
				slider(t("强度", "Strength"), f.strength, 0, 100, 5, nil)
				slider(t("对比度", "Contrast"), f.contrast, -20, 20, 1, nil)
			})
			ui.Column().Style(grow, s.Gap(4)).Children(func() {
				slider(t("色温", "Warmth"), f.warm, -12, 12, 1, &warmthTrack)
				slider(t("色调", "Tint"), f.tint, -12, 12, 1, &tintTrack)
			})
			ui.Column().Style(grow, s.Gap(4)).Children(func() {
				slider(t("阴影", "Shadows"), f.shadows, -3, 3, 1, nil)
				slider(t("高光", "Highlights"), f.highlights, -3, 3, 1, nil)
			})
		})
		jpegControls(l, f.grain, f.diffusion, f.halation)
	})
}

var (
	warmthTrack = ui.LinearGradient{From: s.Hex("#6298dc"), To: s.Hex("#e7ad51"), Angle: 90}
	tintTrack   = ui.LinearGradient{From: s.Hex("#56b18f"), To: s.Hex("#cf78b0"), Angle: 90}
)

// SliderBase owns keyboard, pointer, stepping and accessibility. The track
// shows deviations from neutral, including a zero reference for color axes.
func slider(name string, v *ui.Signal[float64], low, high, step float64, gradient *ui.LinearGradient) {
	ui.Row().Style(row).Children(func() {
		ui.Text(name).Style(grow)
		ui.Text(func() string {
			if low == 0 {
				return fmt.Sprintf("%.0f%%", v.Get())
			}
			if v.Get() == 0 {
				return "0"
			}
			return fmt.Sprintf("%+.0f", v.Get())
		}).Style(small)
	})
	ui.SliderBase(v, low, high, ui.SliderOptions{Step: step}).Label(name).
		Style(s.Width(s.Fill), s.Height(21), s.Padding(0, 7), s.Radius(4)).
		Draw(func(p *ui.Painter, r ui.Rect) {
			y := r.Y + r.H/2
			left, w := r.X+7, max(0, r.W-14)
			zero := left - w*float32(low/(high-low))
			x := left + w*float32((v.Peek()-low)/(high-low))
			track := ui.Rect{X: left, Y: y - 1.5, W: w, H: 3}
			if gradient != nil {
				p.FillGradient(track, *gradient, 1.5)
			} else {
				p.Fill(track, s.Palette.Border, 1.5)
				p.Line(zero, y, x, y, 3, s.Palette.Accent)
			}
			if low < 0 {
				p.Line(zero, y-3.5, zero, y+3.5, 1, s.Palette.TextMuted)
			}
			edge := s.Palette.TextMuted
			if p.Hovered() || p.Pressed() {
				edge = s.Palette.Accent
			}
			p.Fill(ui.Rect{X: x - 6, Y: y - 6, W: 12, H: 12}, edge, 6)
			p.Fill(ui.Rect{X: x - 4.5, Y: y - 4.5, W: 9, H: 9}, s.Hex("#fafafa"), 4.5)
		})
}
func (l lang) jpegLevels() []string {
	t := l.t
	return []string{t("保留", "Keep"), t("关", "Off"), t("弱", "Low"), t("标准", "Normal"), t("强", "High")}
}

func (l lang) diffusionLevels() []string {
	t := l.t
	return []string{t("保留", "Keep"), t("关", "Off"), "1/8", "1/4", "1/2"}
}

func (l lang) halationLevels() []string {
	t := l.t
	return []string{t("保留", "Keep"), t("关", "Off"), "30%", "60%", "100%"}
}

func jpegControls(l lang, grain, diffusion, halation *ui.Signal[int]) {
	t := l.t
	choices := [][]string{l.jpegLevels(), l.diffusionLevels(), l.halationLevels()}
	ui.Row().Style(row, s.Gap(26)).Children(func() {
		for i, v := range []*ui.Signal[int]{grain, diffusion, halation} {
			label := []string{t("JPEG 颗粒", "JPEG grain"), t("黑柔", "Diffusion"), t("光晕", "Halation")}[i]
			ui.Row().Style(grow, s.Align(s.Center), s.Gap(4)).Children(func() {
				hint := t("保留机身设置", "Keep existing camera setting")
				if i == 0 {
					hint = t("仅影响机内 JPEG，预览不显示颗粒。", "Only affects in-camera JPEGs, not live preview.")
				}
				ui.Text(label).Style(muted, grow, s.SingleLine(true)).Tooltip(hint)
				indexSelect(v, choices[i], label).Style(s.MinWidth(0), s.Width(96))
			})
		}
	})
}
