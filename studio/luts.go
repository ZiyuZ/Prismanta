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
	quick               *ui.Signal[bool]
	input               *ui.Signal[int]
	strength            *ui.Signal[float64]
}

func (v *lutSlot) entry() film.LUT {
	e := v.source
	e.Grain = v.grain.Get()
	e.Diffusion = v.diffusion.Get()
	e.Halation = v.halation.Get()
	e.Shadows = int(v.shadows.Get())
	e.Highlights = int(v.highlights.Get())
	e.Quick = v.quick.Get()
	e.VLog = v.input.Get() == 1
	e.Strength = int(v.strength.Get())
	return e
}

func (a *studio) appendLUTs(entries []film.LUT) {
	order := slices.Clone(a.lutOrder.Peek())
	for _, e := range entries {
		id := a.nextID
		a.nextID++
		a.luts[id] = &lutSlot{diffusion: ui.NewSignal(e.Diffusion), halation: ui.NewSignal(e.Halation), shadows: ui.NewSignal(float64(e.Shadows)), highlights: ui.NewSignal(float64(e.Highlights)), grain: ui.NewSignal(e.Grain), source: e, record: e.Record(), quick: ui.NewSignal(e.Quick), input: ui.NewSignal(option(e.VLog)), strength: ui.NewSignal(float64(e.Strength))}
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
		if a.luts[id].quick.Get() {
			quick = append(quick, id)
		}
	}
	return quick
}

func (a *studio) lutThumbnail(i int) {
	v := a.luts[i]
	preview(func() request { return request{a.photos[1].thumb, &v.record, v.entry().Tune()} }, ui.Cover)
}

var trashIcon = glyph("M2 4H14 M6 4V2H10V4 M4 4L4.6 14H11.4L12 4 M6.8 7V11 M9.2 7V11")
var pinIcon = glyph("M5 2H11 M6 2L5.5 7L3 9V10H13V9L10.5 7L10 2 M8 10V14")

func (a *studio) lutList(l lang) func() bool {
	t := l.t
	filter := ui.NewSignal(0)
	labels := map[film.LUTCategory]string{
		film.Everyday: t("日常", "Everyday"), film.Cinematic: t("电影感", "Cinematic"),
		film.Night: t("夜景", "Night"), film.Creative: t("创意", "Creative"),
		film.Conversion: t("色彩转换", "Conversion"), film.Custom: t("自定义", "Custom"),
	}
	cats := []string{t("全部分类", "All categories"), labels[film.Everyday], labels[film.Cinematic], labels[film.Night], labels[film.Creative], labels[film.Conversion]}
	cat := ui.NewSignal(cats[0])
	ui.Watch(filter.Get, func(group, _ int) {
		if group == 2 {
			cat.Set(cats[0])
		}
	})
	ui.Watch(cat.Get, func(value, _ string) {
		if value != cats[0] && filter.Peek() == 2 {
			filter.Set(0)
		}
	})
	query := ui.NewSignal("")
	shown := ui.NewMemoFunc(func() []int {
		q := strings.ToLower(strings.TrimSpace(query.Get()))
		group := filter.Get()
		category := cat.Get()
		var ids []int
		for _, id := range a.lutOrder.Get() {
			v := a.luts[id]
			if group == 1 && !v.quick.Get() || group == 2 && v.source.Custom == nil {
				continue
			}
			if (category == cats[0] || category == labels[v.source.Category()]) && strings.Contains(strings.ToLower(v.source.Name), q) {
				ids = append(ids, id)
			}
		}
		return ids
	}, slices.Equal)
	ui.Column().Style(pane).Children(func() {
		ui.Row().Style(row, s.Padding(0, 4), s.Height(28)).Children(func() {
			ui.Text(t("LUT 库", "LUTs")).Style(headline)
			ui.Text(func() string { return fmt.Sprint(len(shown.Get())) }).Style(small)
			ui.Box().Style(grow)
			ui.Button(t("导入", "Import")).Disabled(a.importing.Get).OnClick(func() {
				a.chooseLUTs(l, func() { query.Set(""); cat.Set(cats[0]); filter.Set(0) })
			})
		})
		ui.SearchField(query).Placeholder(t("搜索 LUT", "Search LUTs")).Label(t("搜索", "Search"))
		ui.Select(cat, cats).Label(t("分类", "Category"))
		ui.Segmented(filter, t("全部", "All"), t("快捷", "Quick"), t("自定义", "Custom")).FillEqually().Label(t("筛选", "Filter"))
		list := ui.List(shown, func(i int) int { return i }, func(i int, r ui.ListRow) {
			v := a.luts[i]
			ui.Row().Group().Style(row, s.Gap(8), s.Height(58), s.Padding(5, 6)).Children(func() {
				ui.Icon(gripIcon).Style(muted, s.Width(12), s.Opacity(.6))
				ui.Box().Style(selectionMotion(r), s.Width(54), s.Height(43), s.Radius(5), s.Overflow(s.Clip)).Children(func() { a.lutThumbnail(i) })
				ui.Column().Style(grow, s.Gap(2)).Children(func() {
					ui.Text(v.source.Name).Style(s.FontSize(14), s.FontWeight(s.Bold), s.MaxLines(1))
					ui.Text(labels[v.source.Category()]).Style(s.FontSize(12), s.Opacity(.72))
				})
				ui.ButtonBase().Label(t("切换快捷列表", "Toggle quick access")+" · "+v.source.Name).Style(flatButton, s.Width(26), s.Height(28), s.Radius(5), s.Dynamic(func() s.Attr {
					if v.quick.Get() {
						return s.TextColor(s.Hex("#d8811c"))
					}
					return s.Of(muted, s.Opacity(0), s.GroupHover(s.Opacity(1)), s.FocusVisible(s.Opacity(1)))
				})).OnClick(func() { v.quick.Set(!v.quick.Peek()) }).Children(func() { ui.Icon(pinIcon) })
			})
		}).Select(a.lutIndex).RowHeight(58).RowLabel(func(i int) string { return a.luts[i].source.Name }).MoveAnimation(ui.Snappy).Reorder(func(rows []int, to int) {
			visible := shown.Peek()
			a.lutOrder.Set(replaceVisible(a.lutOrder.Peek(), visible, ui.MoveItems(visible, rows, to)))
		})
		list.Label(t("LUT 顺序", "LUT order")).Style(grow)
		list.Children(func() { ui.Text(t("没有匹配的 LUT", "No matching LUTs")).Style(muted, s.Padding(12)) })
		ui.WatchFunc(shown.Get, func(ids, _ []int) {
			if len(ids) == 0 {
				return
			}
			pos := slices.Index(ids, a.lutIndex.Peek())
			if pos < 0 {
				pos = 0
				a.lutIndex.Set(ids[0])
			}
			list.ScrollTo(pos, s.Center)
		}, slices.Equal)
		ui.Button(t("导出快捷 LUT", "Export quick LUTs")).Disabled(func() bool { return len(a.quickIDs()) == 0 }).OnClick(func() { a.exportLUTs(l) })
	})
	return func() bool { return len(shown.Get()) > 0 }
}

func (a *studio) lutControls(l lang, i int) {
	t := l.t
	v := a.luts[i]
	ui.Column().Style(dock).Children(func() {
		ui.Row().Style(row).Children(func() {
			ui.Text(v.source.Name).Style(headline, grow, s.MaxLines(1))
			ui.Switch(v.quick, t("加入快捷列表", "Pin to Quick"))
			if v.source.Custom != nil {
				ui.ButtonBase().Label(t("从库中移除", "Remove from library")).Style(flatButton, s.Width(30), s.Height(30), s.Radius(6)).OnClick(func() { a.removeLUT(i, l) }).Children(func() { ui.Icon(trashIcon) })
			}
			command(resetIcon, t("重置", "Reset"), func() {
				v.diffusion.Set(0)
				v.halation.Set(0)
				v.shadows.Set(0)
				v.highlights.Set(0)
				v.grain.Set(0)
				v.strength.Set(100)
				v.input.Set(0)
			}).Disabled(func() bool { return v.grain.Get() == 0 && v.entry().Tune() == (film.Tune{Strength: 100}) })
		})
		ui.Row().Style(s.Gap(28), s.Align(s.Center)).Children(func() {
			ui.Column().Style(grow).Children(func() { slider(t("强度", "Strength"), v.strength, 0, 100, 5, nil) })
			ui.Segmented(v.input, t("标准", "Standard"), "V-Log L").Label(t("输入色彩", "Input"))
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
	if pos < 0 || a.luts[i].source.Custom == nil {
		return
	}
	v := a.luts[i]
	order = slices.Delete(order, pos, pos+1)
	a.lutIndex.Set(order[min(pos, len(order)-1)])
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
