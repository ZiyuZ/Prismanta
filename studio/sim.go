package main

import (
	_ "embed"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/ZiyuZ/Prismanta/studio/camera"
	"github.com/ZiyuZ/Prismanta/studio/simulator"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed simulator.png
var simulatorIcon []byte

type simWindow struct {
	engine       *simulator.Engine
	window       *mygo.Window
	frame        *ui.Signal[*ui.Bitmap]
	image        *image.RGBA
	slow, linked *ui.Signal[bool]
	generation   int
	closed       bool
}

func (a *studio) currentPhoto() *photo {
	i := a.sample.Get()
	if i >= 0 && i < len(a.photos) {
		return a.photos[i]
	}
	return a.local.Get()
}
func (a *studio) mountPreview(v *simWindow, linked bool) error {
	stock, lut := "", -1
	if linked {
		if a.page.Peek() == 2 || a.page.Peek() == 0 && a.lastLUT {
			lut = slices.Index(a.lutOrder.Peek(), a.lutIndex.Peek())
		} else {
			stock = a.selected.Peek()
		}
	}
	card, index, err := camera.Preview(a.entries(), stock, lut)
	if err != nil {
		return err
	}
	if err = v.engine.Mount(card, index, option(lut >= 0)); err != nil {
		return err
	}
	v.engine.Background(a.currentPhoto().pixels)
	v.engine.Language(a.prefs.language.Peek())
	v.paint(false, false)
	return nil
}
func (a *studio) observePreview() {
	type link struct {
		request
		page, revision, language, grain int
		quick                           bool
	}
	ui.Watch(func() link {
		page := a.page.Get()
		grain := a.slots[a.selected.Get()].grain.Get()
		quick := false
		src := a.currentPhoto().pixels
		r := a.filmRequest(src)
		if page == 2 || page == 0 && a.lastLUT {
			if v := a.luts[a.lutIndex.Get()]; v != nil {
				r = request{src, &v.record, v.entry().Tune()}
				grain = v.grain.Get()
				quick = v.quick.Get()
			}
		}
		return link{r, page, a.reload.Get(), a.prefs.language.Get(), grain, quick}
	}, func(next, prev link) {
		v := a.sim
		if v == nil || v.closed || !v.linked.Peek() {
			return
		}
		if err := a.mountPreview(v, true); err != nil {
			a.notice("Prismanta Simulator", err.Error())
		}
	})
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
	tt.Advance(time.Second)
	if a.options.capture {
		return savePNG(filepath.Join(a.folder, "screenshots", "simulator.png"), tt.Image())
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
			r := size.Peek()
			scale := min(r.Width/960, r.Height/640)
			if scale <= 0 {
				return
			}
			x, y := int((p.X-r.Width/2)/scale+480), int((p.Y-r.Height/2)/scale+320)
			if p.Kind == ui.PointerPress && (x < 0 || y < 0 || x >= 960 || y >= 640) {
				return
			}
			phase := 2
			if p.Kind == ui.PointerPress {
				phase = 1
			} else if p.Kind == ui.PointerMove {
				phase = 3
			}
			v.engine.Touch(x, y, phase)
			v.paint(true, false)
		}).Children(func() {
			ui.Image(func() ui.ImageSource { return v.frame.Get() }).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill))
		})
		ui.Column().Style(s.Width(213), s.Background(s.Palette.Surface), s.Padding(14), s.Gap(7)).Children(func() {
			ui.Row().Style(row).Children(func() {
				ui.Text("G100D").Style(title, grow)
				en := a.prefs.language.Peek()
				ui.Button("中 / EN").OnClick(func() { en = 1 - en; v.engine.Language(en); v.paint(false, false) })
			})
			if a.window != nil {
				ui.Switch(v.linked, t("跟随 Studio", "Follow Studio"))
				ui.Watch(v.linked.Get, func(on, prev bool) {
					if on {
						_ = a.mountPreview(v, true)
					}
				})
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
				if err := savePNG(path, v.image); err != nil {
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
func savePNG(path string, img image.Image) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	err = png.Encode(f, img)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	return closeErr
}
