package main

import (
	"context"
	"image"

	"github.com/ZiyuZ/Prismanta/studio/film"
	"github.com/ZiyuZ/Prismanta/studio/native"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	grow  = s.Of(s.Grow(1), s.Basis(0), s.MinHeight(0), s.MinWidth(0))
	row   = s.Of(s.Align(s.Center), s.Gap(10))
	title = s.Of(s.FontWeight(s.Bold), s.FontSize(19))
	muted = s.TextColor(s.Palette.TextMuted)
)

type lang bool

func (l lang) t(zh, en string) string {
	if l {
		return en
	}
	return zh
}

func (a *studio) view() {
	ui.Current().SetThemes(studioTheme(false), studioTheme(true))
	if a.settings.Dark != nil {
		ui.Current().SetTheme(studioTheme(*a.settings.Dark))
	}
	a.workspaceKeys()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Surface), s.FontSize(14)).Children(func() {
		ui.DynamicOn(a.reload.Get, func(_ int) {
			ui.DynamicOn(a.english.Get, func(en bool) {
				ui.DynamicOn(a.flow.Get, func(st step) {
					if st != desktop {
						a.wizard(lang(en), st)
						return
					}
					a.titleBar(lang(en))
					previous := a.page.Peek()
					ui.DynamicOn(a.page.Get, func(page int) {
						enter := pageEnter(previous, page)
						previous = page
						if page == 1 || page == 2 {
							a.lastLUT = page == 2
						}
						if page == 0 {
							a.home(lang(en), enter)
						} else if page == 3 {
							a.preferences(lang(en), enter)
						} else {
							a.editor(lang(en), enter)
						}
					})
				})
			})
		})
		a.dialogHost()
	})
}

func (l lang) samples() []string {
	return []string{l.t("建筑", "Street"), l.t("人像", "Portrait"), l.t("风光", "Landscape")}
}

type request struct {
	src    *image.RGBA
	record *film.Record
	tune   film.Tune
}

func (a *studio) filmRequest(src *image.RGBA) request {
	f := a.slots[a.selected.Get()]
	entry := f.entry()
	return request{src, &f.Versions[entry.Version], entry.Tune}
}

func preview(source func() request, fit ui.Fit) {
	ui.Loading(func() { ui.Spinner().Style(s.AlignSelf(s.Center)) }, func() {
		result := ui.NewAsync(source, func(ctx context.Context, r request) (ui.ImageSource, error) {
			img, err := r.record.Render(ctx, r.src, r.tune)
			if err != nil {
				return nil, err
			}
			if r.tune.Strength != 0 {
				img = native.Texture(img, max(0, r.tune.Diffusion-1), max(0, r.tune.Halation-1))
			}
			return ui.NewBitmap(img), nil
		})
		ui.Image(result).Fit(fit).Style(s.Width(s.Fill), s.Height(s.Fill))
	})
}
