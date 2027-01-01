package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ZiyuZ/Prismanta/studio/film"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type lutSlot struct {
	diffusion, halation *ui.Signal[int]
	shadows, highlights *ui.Signal[float64]
	grain               *ui.Signal[int]
	source              film.LUT
	record              film.Record
	quick, included     *ui.Signal[bool]
	input, style        *ui.Signal[int]
	strength            *ui.Signal[float64]
}

func (v *lutSlot) pin(on bool) {
	if on {
		v.included.Set(true)
	}
	v.quick.Set(on)
}

func (v *lutSlot) entry() film.LUT {
	e := v.source
	e.Grain = v.grain.Get()
	e.Diffusion = v.diffusion.Get()
	e.Halation = v.halation.Get()
	e.Shadows = int(v.shadows.Get())
	e.Highlights = int(v.highlights.Get())
	e.Excluded = !v.included.Get()
	e.Quick = !e.Excluded && v.quick.Get()
	e.VLog = v.input.Get() == 1
	e.BodyStyle = film.BodyStyle(v.style.Get())
	e.Strength = int(v.strength.Get())
	return e
}

func (a *studio) appendLUTs(entries []film.LUT) {
	order := slices.Clone(a.lutOrder.Peek())
	for _, e := range entries {
		id := a.nextID
		a.nextID++
		a.luts[id] = &lutSlot{diffusion: ui.NewSignal(e.Diffusion), halation: ui.NewSignal(e.Halation), shadows: ui.NewSignal(float64(e.Shadows)), highlights: ui.NewSignal(float64(e.Highlights)), grain: ui.NewSignal(e.Grain), source: e, record: e.Record(), included: ui.NewSignal(!e.Excluded), quick: ui.NewSignal(e.Quick), input: ui.NewSignal(option(e.VLog)), style: ui.NewSignal(int(e.BodyStyle)), strength: ui.NewSignal(float64(e.Strength))}
		order = append(order, id)
	}
	a.lutOrder.Set(order)
}

func (a *studio) lutEntries() []film.LUT {
	order := a.lutOrder.Get()
	list := make([]film.LUT, 0, len(order))
	for _, id := range order {
		list = append(list, a.luts[id].entry())
	}
	return list
}

func (a *studio) quickIDs() []int {
	var quick []int
	for _, id := range a.lutOrder.Get() {
		if a.luts[id].included.Get() && a.luts[id].quick.Get() {
			quick = append(quick, id)
		}
	}
	return quick
}

func (a *studio) includedLUTs() int {
	count := 0
	for _, id := range a.lutOrder.Get() {
		if a.luts[id].included.Get() {
			count++
		}
	}
	return count
}

func (a *studio) lutThumbnail(i int) {
	v := a.luts[i]
	item := v.source.CreatorLook()
	a.sampleCover(item, func(pair samplePair) {
		ui.DynamicOn(func() bool { return pair.after != nil && v.entry().Tune() == item.LUT().Tune() }, func(originalGrade bool) {
			if originalGrade {
				ui.Image(pair.after).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
				return
			}
			preview(func() request { return request{a.lutPhoto(v.source, pair).thumb, &v.record, v.entry().Tune()} }, ui.Cover)
		})
	})
}

var trashIcon = glyph("M2 4H14 M6 4V2H10V4 M4 4L4.6 14H11.4L12 4 M6.8 7V11 M9.2 7V11")
var favoriteIcon = glyph("M3 2H13V14L8 11L3 14Z")

var savedIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" width="16" height="16"><path fill="currentColor" d="M3 2H13V14L8 11L3 14Z"/></svg>`))

func favoriteButton(l lang, name string, favorite, included *ui.Signal[bool]) {
	t := l.t
	ui.ButtonBase().Label(t("切换收藏", "Toggle favorite")+" · "+name).Style(flatButton, s.Width(26), s.Height(28), s.Radius(5), s.Dynamic(func() s.Attr {
		if favorite.Get() {
			return s.TextColor(marker)
		}
		return muted
	})).Tooltip(func() string {
		if favorite.Get() {
			return t("取消收藏", "Remove from favorites")
		}
		if !included.Get() {
			return t("收藏并勾选同步", "Favorite and select for sync")
		}
		return t("收藏", "Favorite")
	}).OnClick(func() {
		if !favorite.Peek() {
			included.Set(true)
		}
		favorite.Set(!favorite.Peek())
	}).Children(func() {
		ui.Icon(func() *ui.SVG {
			if favorite.Get() {
				return savedIcon
			}
			return favoriteIcon
		})
	})
}

func (a *studio) lutList(l lang) func() bool {
	t := l.t
	filter := a.lutFilter
	shown := ui.NewMemoFunc(func() []int {
		q := strings.ToLower(strings.TrimSpace(filter.query.Get()))
		scope := filter.scope.Get()
		group := lutGroups[filter.category.Get()]

		var ids []int
		for _, id := range a.lutOrder.Get() {
			v := a.luts[id]
			if scope == 1 && !v.quick.Get() || scope == 2 && v.source.Custom == nil {
				continue
			}
			if group != 0 && v.source.Category() != group {
				continue
			}
			if v.source.Matches(q) {
				ids = append(ids, id)
			}
		}
		return ids
	}, slices.Equal)
	ui.Column().Style(pane).Children(func() {
		ui.Row().Style(row, s.Padding(0, 4), s.Height(28)).Children(func() {
			libraryHeading(t("同步到相机", "To sync"), func() string {
				return fmt.Sprintf("%d / %d", a.includedLUTs(), len(a.lutOrder.Get()))
			})
			ui.Box().Style(grow)
			ui.Button(t("导入", "Import")).Disabled(a.importing.Get).OnClick(func() {
				a.chooseLUTs(l)
			})
		})
		ui.SearchField(filter.query).Placeholder(t("搜索 LUT 或作者", "Search LUTs or creators")).Label(t("搜索", "Search"))
		indexSelect(filter.category, lutCategories(l), t("分类", "Category")).Disabled(func() bool { return filter.scope.Get() == 2 })
		ui.Segmented(filter.scope, t("全部", "All"), t("收藏", "Favorites"), t("自定义", "Custom")).FillEqually().Label(t("筛选", "Filter")).OnChange(func() {
			if filter.scope.Peek() == 2 {
				filter.category.Set(0)
			}
		})
		move := moveVisible(a.lutOrder, shown)
		list := ui.List(shown, func(i int) int { return i }, func(i int, r ui.ListRow) {
			v := a.luts[i]
			orderMenu(l, r, shown, move)
			ui.Row().Group().Style(row, s.Gap(8), s.Height(58), s.Padding(5, 6)).Children(func() {
				orderGrip(l)
				ui.Box().Style(selectionMotion(r), s.Width(54), s.Height(43), s.Radius(5), s.Overflow(s.Clip)).Children(func() { a.lutThumbnail(i) })
				ui.Column().Style(grow, s.Gap(2)).Children(func() {
					ui.Text(v.source.Name).Tooltip(v.source.Name).Style(s.FontSize(14), s.FontWeight(s.Bold), s.MaxLines(1))
					by := v.source.Creator()
					if by == "" {
						by = t("自定义", "Custom")
					}
					ui.Text(func() string {
						if v.style.Get() == int(film.StyleAuto) && v.source.DefaultStyle() == film.StyleKeep {
							return t("待指定格调", "Unassigned style")
						}
						return by
					}).Tooltip(by).Style(s.FontSize(12), s.Opacity(.72), s.MaxLines(1))
				})
				favoriteButton(l, v.source.Name, v.quick, v.included)
				ui.Checkbox(v.included, "").Label(t("同步", "Sync") + " · " + v.source.Name).Tooltip(t("同步到相机", "Sync to camera")).OnChange(func() {
					if !v.included.Peek() {
						v.pin(false)
					}
				})
			})
		}).Select(a.lutIndex).RowHeight(58).RowLabel(func(i int) string { return a.luts[i].source.Name }).MoveAnimation(ui.Snappy).Reorder(move)
		list.Label(t("LUT 顺序", "LUT order")).Style(grow)
		followSelection(filter, list, shown, a.lutIndex)
	})
	return func() bool { return len(shown.Get()) > 0 }
}

func bodyStyleNames(l lang) [film.StyleCount]string {
	t := l.t
	return [film.StyleCount]string{
		film.StyleAuto:     t("默认", "Default"),
		film.StyleKeep:     t("保持机身当前格调", "Keep current style"),
		film.StyleStandard: t("标准", "Standard"),
		film.StyleVivid:    t("鲜明", "Vivid"),
		film.StyleNatural:  t("自然", "Natural"),
		film.StyleMono:     t("单色", "Monochrome"),
		film.StyleLMono:    "L.Monochrome",
		film.StyleLMonoD:   "L.Monochrome D",
		film.StyleScenery:  t("风景", "Scenery"),
		film.StylePortrait: t("人像", "Portrait"),
		film.StyleCustom:   t("自定义（机身设置）", "Custom (manual)"),
		film.StyleCineD:    "Cinelike D",
		film.StyleCineV:    "Cinelike V",
		film.StyleVLog:     "V-Log L",
	}
}

func defaultStyleLabel(l lang, v film.LUT) string {
	style := v.DefaultStyle()
	name := bodyStyleNames(l)[style]
	switch {
	case style == film.StyleKeep:
		return l.t("待指定", "Unassigned")
	case style.Manual():
		return l.t("默认 · ", "Default · ") + name
	case v.ApproximateStyle():
		return l.t("近似 · ", "Approx. · ") + name
	default:
		return l.t("自动 · ", "Auto · ") + name
	}
}

var infoIcon = glyph("M14.5 8A6.5 6.5 0 1 1 1.5 8A6.5 6.5 0 1 1 14.5 8 M8 7.5V11.5 M8 4.5V5")

func (a *studio) lutControls(l lang, i int) {
	t := l.t
	v := a.luts[i]
	if v == nil {
		return
	}
	ui.Column().Style(dock).Children(func() {
		ui.Row().Style(row).Children(func() {
			ui.Text(v.source.Name).Style(headline, grow, s.MaxLines(1))
			if item := v.source.CreatorLook(); item != nil {
				open := ui.NewSignal(false)
				label := t("作者介绍", "Creator notes")
				button := ui.ButtonBase().Label(label).Tooltip(label).Style(tool).OnClick(func() { open.Set(!open.Peek()) }).Children(func() { ui.Icon(infoIcon) })
				ui.Popover(button, open, func(panel ui.Element) {
					panel.Style(s.Width(320), s.Height(330), s.Padding(16), s.Gap(10))
					current := v.source
					current.BodyStyle = film.BodyStyle(v.style.Peek())
					styleInfo(l, current)
					rule()
					creatorOverview(l, item)
				})
			}
			ui.Switch(v.quick, t("收藏", "Favorite")).OnChange(func() { v.pin(v.quick.Peek()) })
			if !v.source.StudioBuiltin() {
				remove := t("从库中移除", "Remove from library")
				ui.ButtonBase().Label(remove).Tooltip(remove).Style(flatButton, s.Width(30), s.Height(30), s.Radius(6)).OnClick(func() { a.removeLUT(i, l) }).Children(func() { ui.Icon(trashIcon) })
			}
			command(resetIcon, t("重置", "Reset"), func() {
				v.diffusion.Set(0)
				v.halation.Set(0)
				v.shadows.Set(0)
				v.highlights.Set(0)
				v.grain.Set(0)
				v.strength.Set(100)
				v.style.Set(int(film.StyleAuto))
				if v.source.Base == "" {
					v.input.Set(0)
				}
			}).Disabled(func() bool {
				return v.style.Get() == int(film.StyleAuto) && v.grain.Get() == 0 && v.entry().Tune() == (film.Tune{Strength: 100, VLog: v.source.Base == "VLOG"})
			})
		})
		ui.Row().Style(s.Gap(28), s.Align(s.Center)).Children(func() {
			ui.Column().Style(grow).Children(func() { slider(t("强度", "Strength"), v.strength, 0, 100, 5, nil) })
			if v.source.Base == "" {
				ui.Segmented(v.input, t("标准", "Standard"), "V-Log L").Label(t("输入色彩", "Input"))
			}
			names := bodyStyleNames(l)
			names[film.StyleAuto] = defaultStyleLabel(l, v.source)
			ui.Row().Style(row, s.Gap(8)).Children(func() {
				ui.Text(t("机身格调", "Photo Style")).Style(small)
				indexSelect(v.style, names[:], t("选择机身格调", "Select Photo Style")).Style(s.MinWidth(0), s.Width(198), s.Padding(5, 9))
			})
		})
		ui.Row().Style(s.Gap(26)).Children(func() {
			ui.Column().Style(grow).Children(func() { slider(t("阴影", "Shadows"), v.shadows, -3, 3, 1, nil) })
			ui.Column().Style(grow).Children(func() { slider(t("高光", "Highlights"), v.highlights, -3, 3, 1, nil) })
		})
		jpegControls(l, v.grain, v.diffusion, v.halation)
	})
}

func (a *studio) removeLUT(i int, l lang) {
	order := slices.Clone(a.lutOrder.Peek())
	pos := slices.Index(order, i)
	if pos < 0 {
		return
	}
	v := a.luts[i]
	order = slices.Delete(order, pos, pos+1)
	if len(order) > 0 {
		a.lutIndex.Set(order[min(pos, len(order)-1)])
	} else {
		a.lutIndex.Set(-1)
		a.lastLUT.Set(false)
	}
	a.lutOrder.Set(order)
	delete(a.luts, i)
	ui.Current().ToastAction(fmt.Sprintf(l.t("已移除 %s", "Removed %s"), v.source.Name), l.t("撤销", "Undo"), func() {
		added, err := film.NewLUTs(a.lutEntries(), []film.LUT{v.entry()})
		if err != nil || len(added) == 0 {
			return
		}
		now := slices.Clone(a.lutOrder.Peek())
		a.luts[i] = v
		a.lutOrder.Set(slices.Insert(now, min(pos, len(now)), i))
		a.lutIndex.Set(i)
	})
}
