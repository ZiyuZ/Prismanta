package main

import (
	_ "embed"
	"fmt"
	"image"
	"path/filepath"
	"slices"
	"time"

	"github.com/ZiyuZ/Prismanta/studio/camera"
	"github.com/ZiyuZ/Prismanta/studio/film"
	"github.com/ZiyuZ/Prismanta/studio/simulator"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed simulator.png
var simulatorIcon []byte

type simWindow struct {
	engine            *simulator.Engine
	window            *mygo.Window
	frame             *ui.Signal[*ui.Bitmap]
	image, background *image.RGBA
	language          int
	slow, linked      *ui.Signal[bool]
	generation        int
	closed            bool
}

func (a *studio) currentPhoto() *photo {
	i := a.sample.Get()
	if i >= 0 && i < len(a.photos) {
		return a.photos[i]
	}
	return a.local.Get()
}

type simPreview struct {
	shelf film.Shelf
	photo *image.RGBA
	stock string
	lut   int
}

func (a *studio) simPreview(linked bool) simPreview {
	p := simPreview{shelf: a.entries(), photo: a.currentPhoto().pixels, lut: -1}
	if linked {
		if page := a.page.Get(); page == 2 || page == 0 && a.lastLUT {
			p.lut = slices.Index(a.lutOrder.Get(), a.lutIndex.Get())
		} else {
			p.stock = a.selected.Get()
		}
	}
	return p
}

func (a *studio) mountPreview(v *simWindow, linked bool) error {
	return v.mount(a.simPreview(linked))
}

func (v *simWindow) mount(p simPreview) error {
	card, index, err := camera.Preview(p.shelf, p.stock, p.lut)
	if err != nil {
		return err
	}
	if err = v.engine.Mount(card, index, option(p.lut >= 0)); err != nil {
		return err
	}
	// The DLL keeps its background across in-memory card mounts.
	if p.photo != v.background {
		v.engine.Background(p.photo)
		v.background = p.photo
	}
	v.language = option(p.shelf.Preferences.English)
	v.engine.Language(v.language)
	v.paint(false, false)
	return nil
}

// Subscribe only while the simulator follows Studio. Replacing the shelf
// also replaces the preference and LUT signals, so follow reload as well.
func (a *studio) observePreview(v *simWindow) {
	first := true
	ui.WatchFunc(func() simPreview {
		if !v.linked.Get() {
			return simPreview{}
		}
		a.reload.Get()
		return a.simPreview(true)
	}, func(next, _ simPreview) {
		if first || v.closed || next.photo == nil {
			first = false // loadSimulator already mounted the initial preview.
			return
		}
		if err := v.mount(next); err != nil {
			ui.Current().Toast(err.Error())
		}
	}, nil)
}
func (a *studio) loadSimulator() (*simWindow, error) {
	path := a.options.dll
	if path == "" {
		path = filepath.Join(a.folder, "prismanta_sim.dll")
	}
	e, err := simulator.LoadDLL(path)
	if err != nil {
		return nil, err
	}
	v := &simWindow{engine: e, frame: ui.NewSignal[*ui.Bitmap](nil), slow: ui.NewSignal(false), linked: ui.NewSignal(a.window != nil)}
	if a.options.source != "" {
		err = e.Open(a.options.source)
		if err == nil {
			e.Background(a.currentPhoto().pixels)
			v.paint(false, false)
		}
	} else {
		err = a.mountPreview(v, v.linked.Peek())
	}
	if err != nil {
		e.Close()
		return nil, err
	}
	return v, nil
}
func (a *studio) checkSim() error {
	v, err := a.loadSimulator()
	if err != nil {
		return err
	}
	defer v.engine.Close()
	tt := ui.NewTester(func() { a.simView(v, lang(a.english.Peek())) }, 1190, 680)
	defer tt.Close()
	tt.Advance(time.Second)
	if a.options.capture {
		return simulator.SavePNG(filepath.Join(a.folder, "screenshots", "simulator.png"), tt.Image())
	}
	return nil
}
func (a *studio) openSim() {
	if a.sim != nil {
		a.sim.window.Focus()
		return
	}
	v, err := a.loadSimulator()
	if err != nil {
		mygo.Dialog.Error("Prismanta Simulator", err.Error())
		if a.window == nil {
			mygo.App.Quit()
		}
		return
	}
	a.sim = v
	v.window = mygo.NewWindow(mygo.WindowOptions{Title: "Prismanta Simulator", Width: 1190, Height: 680, MinWidth: 880, MinHeight: 660, Content: ui.View(func() { a.simView(v, lang(a.english.Peek())) })})
	_ = v.window.SetIcon(simulatorIcon)
	v.window.OnClosed(func() { v.closed = true; v.engine.Close(); a.sim = nil })
}
func (v *simWindow) paint(timed, ready bool) {
	v.generation++
	gen := v.generation
	start := time.Now()
	budget := 0
	if timed && v.slow.Peek() {
		budget = 400
	}
	var render func(int)
	render = func(elapsed int) {
		if v.closed || v.generation != gen {
			return
		}
		im, more := v.engine.Frame(budget, elapsed, ready)
		v.image = im
		v.frame.Set(ui.NewBitmap(im))
		if more || ready {
			c := ui.Current()
			delay := 16 * time.Millisecond
			if ready {
				delay = time.Second
			}
			time.AfterFunc(delay, func() {
				c.Post(func() {
					if v.closed || v.generation != gen {
						return
					}
					if ready {
						v.paint(false, false)
					} else {
						render(max(1, int(time.Since(start).Milliseconds())))
					}
				})
			})
		}
	}
	render(0)
}
func (a *studio) simView(v *simWindow, l lang) {
	t := l.t
	ui.Current().SetTheme(studioTheme(true))
	key := func(k int) { v.engine.Key(k); v.paint(true, false) }
	for k, id := range map[ui.Key]int{ui.KeyUp: 1, ui.KeyDown: 2, ui.KeyLeft: 3, ui.KeyRight: 4, ui.KeyEnter: 5, ui.KeyD: 6, ui.KeyEscape: 7, ui.KeyP: 8, ui.Key1: 9, ui.Key2: 10, ui.KeyQ: 11, ui.KeyE: 12, ui.KeyA: 13, ui.KeyS: 14, ui.Key3: 18, ui.KeySpace: 20, ui.Key4: 0} {
		ui.Shortcut(0, k, func() { key(id) })
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch), s.Background(s.Hex("#111214"))).Children(func() {
		screen := ui.Box().Style(grow)
		size := screen.Size()
		screen.OnPointer(func(p ui.PointerEvent) {
			if p.Kind != ui.PointerPress || p.Button != 0 {
				return
			}
			r := size.Peek()
			scale := min(r.Width/simulator.Width, r.Height/simulator.Height)
			if scale <= 0 {
				return
			}
			x := (p.X-r.Width/2)/scale + simulator.Width/2
			y := (p.Y-r.Height/2)/scale + simulator.Height/2
			if x < 0 || y < 0 || x >= simulator.Width || y >= simulator.Height {
				return
			}
			// The camera acts on touch-down. Finish one tap and repaint once.
			v.engine.Touch(int(x), int(y), 1)
			v.engine.Touch(int(x), int(y), 2)
			v.paint(true, false)
		}).Children(func() {
			ui.Image(func() ui.ImageSource { return v.frame.Get() }).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill))
		})
		ui.Column().Style(s.Width(213), s.Background(s.Palette.Surface), s.Padding(14), s.Gap(7)).Children(func() {
			ui.Row().Style(row).Children(func() {
				ui.Text("G100D").Style(title, grow)
				ui.Button("中 / EN").OnClick(func() {
					v.language = 1 - v.language
					v.engine.Language(v.language)
					v.paint(false, false)
				})
			})
			if a.window != nil {
				ui.Switch(v.linked, t("跟随 Studio", "Follow Studio"))
				a.observePreview(v)
			}
			ui.Switch(v.slow, t("模拟 LCD 刷新", "Simulate LCD timing"))
			rule()
			pair := func(left, right string, i, j int) {
				ui.Row().Style(row).Children(func() {
					ui.Button(left).Style(grow).OnClick(func() { key(i) })
					ui.Button(right).Style(grow).OnClick(func() { key(j) })
				})
			}
			pair("Fn1", "Fn2", 9, 10)
			pair("Fn3", "Fn4", 18, 0)
			pair("DISP", t("回放", "Play"), 6, 8)
			pair(t("前拨轮 −", "Front −"), t("前拨轮 +", "Front +"), 11, 12)
			pair(t("后拨轮 −", "Rear −"), t("后拨轮 +", "Rear +"), 13, 14)
			pair("↑", "↓", 1, 2)
			pair("←", "→", 3, 4)
			pair(t("返回", "Back"), "SET", 7, 5)
			ui.Button(t("半按快门", "Half press")).OnClick(func() { key(20) })
			rule()
			ui.Button(t("启动提示", "Startup notice")).OnClick(func() { v.paint(false, true) })
			ui.Button(t("保存截图", "Save screenshot")).OnClick(func() {
				path := filepath.Join(a.folder, "screenshots", fmt.Sprintf("camera-%d.png", time.Now().UnixMilli()))
				if err := simulator.SavePNG(path, v.image); err != nil {
					ui.Current().Toast(err.Error())
				} else {
					ui.Current().Toast(path)
				}
			})
			ui.Box().Style(grow)
			ui.Text(t("前拨轮 Q / E  ·  后拨轮 A / S", "Front Q / E  ·  Rear A / S")).Style(muted, s.FontSize(12))
		})
	})
}
