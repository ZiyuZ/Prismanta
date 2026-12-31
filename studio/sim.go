//go:build !studio_release

package main

import (
	_ "embed"
	"fmt"
	"image"
	"os"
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
	mode              *ui.Signal[int]
	generation        int
	closed            bool
}

const developmentBuild = true
const simulatorHelp = "  --sim             模拟器 / Simulator [--dll FILE] [--card DIR | --lut FILE] [--snap | --check-ui]\n"

type simulatorSupport struct {
	options launch
	sim     *simWindow
}

func (a *studio) startSim(options launch) bool {
	a.options = options
	if !options.sim {
		return false
	}
	if options.check {
		if err := a.checkSim(); err != nil {
			fmt.Fprintln(consoleOutput(os.Stderr), err)
			os.Exit(1)
		}
		mygo.App.Quit()
	} else {
		a.openSim()
	}
	return true
}

func (a *studio) simButton(l lang) {
	ui.ButtonBase().Style(tool).Label(l.t("模拟器", "Simulator")).Tooltip(l.t("在模拟器中预览", "Preview in simulator")).OnClick(a.openSim).Children(func() { ui.Icon(cameraIcon) })
}

func (a *studio) simOpen() bool { return a.sim != nil }
func (a *studio) closeSim() {
	if a.simOpen() {
		a.sim.window.Close()
	}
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
		page := a.page.Get()
		discover := page == 2 && a.lutTab.Get() != myLUTsTab
		showLUT := page == 2
		if page == 0 || page == 3 || discover && a.look.Get() == nil {
			showLUT = a.lastLUT.Peek()
		}
		if showLUT {
			p.lut = slices.Index(a.lutOrder.Get(), a.lutIndex.Get())
			// Preview a gallery item without changing the draft or its tuning.
			if discover && a.look.Get() != nil {
				look := a.look.Get().LUT()
				p.lut = slices.IndexFunc(p.shelf.LUTs, look.SameLook)
				if p.lut < 0 {
					p.lut = len(p.shelf.LUTs)
					p.shelf.LUTs = append(p.shelf.LUTs, look)
				} else {
					look.Quick = p.shelf.LUTs[p.lut].Quick
					look.BodyStyle = p.shelf.LUTs[p.lut].BodyStyle
					p.shelf.LUTs[p.lut] = look
				}
			}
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
	if v.mode.Peek() == 1 {
		v.engine.Movie(1)
	}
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
func newSimWindow(e *simulator.Engine, linked bool) *simWindow {
	return &simWindow{engine: e, frame: ui.NewSignal[*ui.Bitmap](nil), slow: ui.NewSignal(false),
		linked: ui.NewSignal(linked), mode: ui.NewSignal(0)}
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
	v := newSimWindow(e, a.window != nil)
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
				delay = v.engine.ReadyDuration()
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
	// Schedule the next notice, live-view label or picker timeout without polling.
	ui.Watch(v.frame.Get, func(_, _ *ui.Bitmap) {
		if left := v.engine.NoticeDuration(); left > 0 {
			ui.OnCleanup(ui.Current().After(left, func() {
				if !v.closed {
					v.paint(false, false)
				}
			}))
		}
	})
	key := func(k int) { v.engine.Key(k); v.paint(true, false) }
	held := false
	compare := func(down bool) {
		if held == down || v.closed {
			return
		}
		held = down
		if down {
			key(18)
		} else {
			key(23)
		}
	}
	root := ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch), s.Background(s.Hex("#111214")))
	root.OnKeyUp(func(e ui.KeyEvent) bool {
		if e.Key != ui.Key3 {
			return false
		}
		compare(false)
		return true
	})
	root.Children(func() {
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
			ui.Segmented(v.mode, t("照片", "Photo"), t("视频", "Video")).FillEqually()
			ui.Watch(v.mode.Get, func(mode, old int) {
				if old != mode {
					v.engine.Movie(mode)
					v.paint(false, false)
				}
			})
			rule()
			type control struct {
				label, shortcut string
				k               ui.Key
				id              int
			}
			for _, pair := range [][2]control{
				{{"Fn1", "1", ui.Key1, 9}, {"Fn2", "2", ui.Key2, 10}},
				{{"Fn3", "3", ui.Key3, 18}, {"Fn4", "4", ui.Key4, 0}},
				{{"DISP", "D", ui.KeyD, 6}, {t("回放", "Play"), "P", ui.KeyP, 8}},
				{{t("前拨轮 −", "Front −"), "Q", ui.KeyQ, 11}, {t("前拨轮 +", "Front +"), "E", ui.KeyE, 12}},
				{{t("后拨轮 −", "Rear −"), "A", ui.KeyA, 13}, {t("后拨轮 +", "Rear +"), "S", ui.KeyS, 14}},
				{{"↑", "↑", ui.KeyUp, 1}, {"↓", "↓", ui.KeyDown, 2}},
				{{"←", "←", ui.KeyLeft, 3}, {"→", "→", ui.KeyRight, 4}},
				{{t("返回", "Back"), "Esc", ui.KeyEscape, 7}, {"SET", "Enter", ui.KeyEnter, 5}},
				{{t("长按 SET", "Hold SET"), "M", ui.KeyM, 17}, {t("半按快门", "Half press"), "Space", ui.KeySpace, 20}},
			} {
				ui.Row().Style(row).Children(func() {
					for _, b := range pair {
						if b.id == 18 {
							btn := ui.Button("Fn3").Style(grow, s.Height(30), s.Padding(0, 4)).Tooltip(t("按住 3 暂时关闭效果", "Hold 3 to preview without the effect"))
							btn.OnPress(compare)
							ui.Shortcut(0, b.k, func() {
								if !held {
									btn.Focus()
									compare(true)
								}
							})
							continue
						}
						press := func() { key(b.id) }
						ui.Shortcut(0, b.k, press)
						ui.Button(b.label).Style(grow, s.Height(30), s.Padding(0, 4)).Tooltip(b.shortcut).OnClick(press)
					}
				})
			}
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
			ui.Text(t("上下换行  ·  左右调整", "↑ ↓ Row  ·  ← → Change")).Style(muted, s.FontSize(12))
		})
	})
}
