package main

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	filmBrowse = iota
	filmLibrary
)

func (a *studio) filmWorkspace(l lang, enter s.Attr) {
	t, filter := l.t, a.filmFilter
	ui.Column().Style(grow, enter, s.Background(s.Palette.Background)).Children(func() {
		ui.Row().Style(row, s.Height(50), s.Padding(0, 16), s.NoShrink(true)).Children(func() {
			ui.Segmented(a.filmTab, t("浏览", "Browse"), t("胶片库", "Library")).FillEqually().Label(t("胶片视图", "Film view")).Style(s.Width(192))
			ui.DynamicOn(a.filmTab.Get, func(tab int) {
				if tab == filmBrowse {
					divider()
					a.photoPicker(l, false)
					ui.Box().Style(grow)
					ui.SearchField(filter.query).Placeholder(t("搜索胶片、缩写或品牌", "Film, initials or brand")).Label(t("搜索", "Search")).Style(s.Width(234))
				}
			})
		})
		rule()
		ui.DynamicOn(a.filmTab.Get, func(tab int) {
			if tab == filmLibrary {
				a.editor(l, s.Attr{})
				return
			}
			a.filmGrid(l)
		})
	})
}

func (a *studio) filmGrid(l lang) {
	t, filter := l.t, a.filmFilter
	_, options, shown := a.filmRows(l)
	ui.Row().Style(row, s.Padding(9, 22)).Children(func() {
		libraryHeading(t("胶片", "Films"), func() string { return fmt.Sprintf("%d / %d", len(a.selectedFilms()), len(a.slots)) }).Tooltip(t("已选 / 全部", "Selected / Total"))
		ui.Box().Style(grow)
		indexSelect(filter.category, options, t("分类", "Category")).Style(s.Width(148))
		ui.Segmented(filter.scope, t("全部", "All"), t("已选", "Selected"), t("未选", "Unused"), t("收藏", "Favorites")).FillEqually().Label(t("胶片筛选", "Film filter"))
	})
	scrollRule(a.filmScroll)
	open := func(name string) {
		if a.sample.Peek() == randomSample {
			a.sample.Set(a.randomPhotoIndex(a.currentLUT()))
		}
		filter.scroll = nil
		a.selected.Set(name)
		a.filmTab.Set(filmLibrary)
	}
	ui.DynamicOn(func() bool { return len(shown.Get()) == 0 }, func(empty bool) {
		if empty {
			a.emptyLibrary(l, false)
			return
		}
		identity := func(name string) string { return name }
		ui.GridView(shown, identity, func(name string, _ ui.ListRow) {
			f := a.slots[name]
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(6)).Children(func() {
				galleryPreview(l, name, "", func() { open(name) }, func(original originalOverlay) {
					preview(func() request { return f.previewRequest(a.currentPhoto().thumb) }, ui.Cover)
					original(func() ui.ImageSource { return a.currentPhoto().preview })
				})
				ui.Row().Style(row, s.Gap(6)).Children(func() {
					ui.Text(name).Tooltip(name).Style(grow, s.MaxLines(1), s.FontSize(14), s.FontWeight(s.Bold))
					a.filmActions(l, name)
				})
			})
		}).OnActivate(open).ItemLabel(identity).CellSize(240, 202).Label(t("浏览胶片", "Browse films")).TrackScroll(a.filmScroll).Style(grow, s.Gap(6), s.Padding(8, 16, 14))
	})
}
