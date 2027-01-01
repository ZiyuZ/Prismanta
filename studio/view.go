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
	if developmentBuild && a.folder != "" {
		a.watchFirmware()
	}
	ui.Current().SetThemes(studioTheme(false), studioTheme(true))
	if a.settings.Dark != nil {
		ui.Current().SetTheme(studioTheme(*a.settings.Dark))
	}
	if !a.dryRun {
		ui.Watch(func() bool {
			return a.flow.Get() == desktop && a.dialog.Get() == nil && !a.importing.Get()
		}, func(idle, _ bool) {
			if idle && a.deferredRead && !a.writing {
				a.checkConnection()
			}
		})
		a.workspaceKeys()
		a.watchSamples()
	}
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
						if page == 0 {
							a.home(lang(en), enter)
						} else if page == 2 {
							a.lutWorkspace(lang(en), enter)
						} else if page == 3 {
							a.preferences(lang(en), enter)
						} else {
							a.filmWorkspace(lang(en), enter)
						}
					})
				})
			})
		})
		a.dialogHost()
	})
}

type request struct {
	src    *image.RGBA
	record *film.Record
	tune   film.Tune
}

func (a *studio) filmRequest(src *image.RGBA) request {
	return a.slots[a.selected.Get()].previewRequest(src)
}

func (f *slot) previewRequest(src *image.RGBA) request {
	entry := f.entry()
	return request{src, &f.Versions[entry.Version], entry.Tune}
}

func preview(source func() request, fit ui.Fit) {
	ui.Loading(func() { ui.Spinner().Style(s.AlignSelf(s.Center)) }, func() { renderPreview(source, fit) })
}

// A new photo starts with its own original. Tuning the same image keeps the last render.
func (a *studio) photoPreview(source func() request) {
	ui.DynamicOn(a.currentPhoto, func(p *photo) {
		ui.Loading(func() {
			ui.Image(p.original).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill))
			ui.Spinner().Style(s.Position(s.Absolute), s.Top(12), s.Left(12), s.Width(18), s.Height(18))
		}, func() { renderPreview(source, ui.Contain) })
	})
}

func renderPreview(source func() request, fit ui.Fit) {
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
}
