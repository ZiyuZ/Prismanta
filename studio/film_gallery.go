package main

import (
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	filmLibraryTab = iota
	myFilmsTab
)

func (a *studio) filmWorkspace(l lang, enter s.Attr) {
	t, filter := l.t, a.browseFilter
	detail := a.filmDetail
	ui.OnCleanup(func() { detail.Set("") })
	ui.Column().Style(grow, enter, s.Background(s.Palette.Background)).Children(func() {
		ui.Row().Style(row, s.Height(50), s.Padding(0, 16), s.NoShrink(true)).Children(func() {
			ui.Segmented(a.filmTab, t("胶片库", "Film library"), t("我的胶片", "My films")).FillEqually().Label(t("胶片视图", "Film view")).Style(s.Width(222)).OnChange(func() { detail.Set("") })
			ui.DynamicOn(a.filmTab.Get, func(tab int) {
				if tab == filmLibraryTab {
					divider()
					a.photoPicker(l, false)
					ui.Box().Style(grow)
					ui.DynamicOn(detail.Get, func(name string) {
						if name != "" {
							a.compareButton(l)
							return
						}
						ui.SearchField(filter.query).Placeholder(t("搜索胶片、缩写或品牌", "Film, initials or brand")).Label(t("搜索", "Search")).Style(s.Width(234))
					})
				}
			})
		})
		rule()
		ui.DynamicOn(a.filmTab.Get, func(tab int) {
			if tab == myFilmsTab {
				a.editor(l, s.Attr{})
				return
			}

			ui.DynamicOn(detail.Get, func(name string) {
				if name == "" {
					a.filmGrid(l, detail)
					return
				}
				a.tryFilm(l, name, func() { detail.Set("") })
			})
		})
	})
}

func (a *studio) filmGrid(l lang, detail *ui.Signal[string]) {
	t, filter := l.t, a.browseFilter
	_, options, shown := a.filmRows(l, false)
	ui.Row().Style(row, s.Padding(9, 16)).Children(func() {
		libraryHeading(t("胶片", "Films"), func() string { return fmt.Sprintf("%d / %d", len(a.selectedFilms()), len(a.slots)) }).Style(s.NoShrink(true)).Tooltip(t("已选 / 全部", "Selected / Total"))
		ui.Box().Style(grow)
		indexSelect(filter.category, options, t("分类", "Category")).Style(s.Width(148))
		ui.Segmented(filter.scope, t("全部", "All"), t("已选", "Selected"), t("未选", "Unused"), t("收藏", "Favorites")).FillEqually().Label(t("胶片筛选", "Film filter")).Style(s.Width(368), s.NoShrink(true))
	})
	scrollRule(a.filmScroll)
	open := func(name string) {
		if a.slots[name].included.Peek() {
			a.editFilm(name)
			return
		}
		detail.Set(name)
	}
	ui.DynamicOn(func() bool { return len(shown.Get()) == 0 }, func(empty bool) {
		if empty {
			ui.Column().Style(grow, s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).Children(func() {
				ui.Text(t("没有匹配的胶片", "No matching films")).Style(title)
				ui.Button(t("清除筛选", "Clear filters")).OnClick(filter.clear)
			})
			return
		}
		identity := func(name string) string { return name }
		ui.GridView(shown, identity, func(name string, _ ui.ListRow) {
			f := a.slots[name]
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(6)).Children(func() {
				galleryPreview(l, name, "", func() { open(name) }, func(original originalOverlay) {
					preview(func() request { return f.previewRequest(a.filmPhoto(name).thumb) }, ui.Cover)
					original(func() ui.ImageSource { return a.filmPhoto(name).preview })
				})
				ui.Row().Style(row, s.Gap(6)).Children(func() {
					ui.Text(name).Tooltip(name).Style(grow, s.MaxLines(1), s.FontSize(14), s.FontWeight(s.Bold))
					a.filmActions(l, name)
				})
			})
		}).OnActivate(open).ItemLabel(identity).CellSize(240, 202).Label(t("浏览胶片", "Browse films")).TrackScroll(a.filmScroll).Style(grow, s.Gap(6), s.Padding(8, 16, 14))
	})
}

func (a *studio) editFilm(name string) {
	a.filmFilter.clear()
	a.filmDetail.Set("")
	a.selected.Set(name)
	a.paneHidden.Set(false)
	a.filmTab.Set(myFilmsTab)
}

func (a *studio) tryFilm(l lang, name string, back func()) {
	t, f := l.t, a.slots[name]
	scan := ui.NewSignal(f.version.Peek())
	ui.Row().Style(row, s.Padding(9, 22)).Children(func() {
		command(backIcon, t("返回胶片库", "Back to film library"), back)
		ui.Text(name).Style(grow, s.FontWeight(s.Bold), s.MaxLines(1))
		if len(f.scans) > 1 {
			ui.Select(scan, f.scans).Label(t("扫描版本", "Scan")).Style(s.Width(175))
		}
		ui.Button(t("添加到我的胶片", "Add to My films")).OnClick(func() {
			f.version.Set(scan.Peek())
			f.included.Set(true)
			a.editFilm(name)
		})
	})
	a.comparison(l, name, a.currentPhoto, func() {
		a.photoPreview(func() request {
			return request{a.currentPhoto().pixels, &f.Versions[slices.Index(f.scans, scan.Get())], f.entry().Tune}
		})
	})
}
