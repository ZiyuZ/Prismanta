package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *studio) editor(l lang, enter s.Attr) {
	t := l.t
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
				ui.Column().Style(grow).Children(func() {
					a.photoToolbar(l)
					ui.Column().Style(s.Background(s.Palette.Background), s.Gap(10), grow, s.Justify(s.Center), s.Align(s.Center)).Children(func() {
						ui.Text(t("没有匹配的项目", "No matching items")).Style(title)
						if isLUT {
							ui.Text(t("切换到“全部”或导入 LUT", "Switch to All or import a LUT")).Style(muted)
						}
					})
				})
				return
			}
			a.previewPanel(l, isLUT)
		})
	})
}

func (a *studio) photoStage(l lang, isLUT bool) {
	t := l.t
	effect := t("胶片模拟", "Film simulation")
	if isLUT {
		effect = "LUT"
	}
	a.photoToolbar(l)
	ui.Column().Style(grow, s.Background(s.Hex("#1b1c1e")), s.Padding(14)).Children(func() {
		src := a.currentPhoto
		panes := ui.Row().Style(grow, s.Gap(14), s.Align(s.Stretch))
		room := panes.Size()
		panes.Children(func() {
			ui.Show(a.compare.Get, func() {
				original := ui.Box().Style(s.Width(func() float32 { return max(0, (room.Get().Width-14)/2) }), s.Overflow(s.Clip),
					ui.Animate(&ui.Transition{Animation: glide, Opacity: true}),
					s.Enter(s.Collapse(true), s.Opacity(0)), s.Exit(s.Collapse(true), s.Opacity(0)))
				original.Children(func() {
					ui.Image(func() ui.ImageSource { return src().original }).Style(s.Width(s.Fill), s.Height(s.Fill))
					photoLabel(original, src, t("原图", "Original"))
				})
			})
			graded := ui.Box().Style(grow)
			graded.Children(func() {
				preview(func() request {
					if isLUT {
						v := a.luts[a.lutIndex.Get()]
						return request{src().pixels, &v.record, v.entry().Tune()}
					}
					return a.filmRequest(src().pixels)
				}, ui.Contain)
				ui.DynamicOn(a.compare.Get, func(sideBySide bool) {
					if sideBySide {
						photoLabel(graded, src, effect)
					} else {
						a.photoWipe(graded, l, effect)
					}
				})
			})
		})
	})
}

func (a *studio) photoToolbar(l lang) {
	t := l.t
	ui.Row().Style(row, s.Gap(7), s.Padding(0, 12), s.Height(46), s.NoShrink(true), s.Background(s.Palette.Background)).Children(func() {
		toggle := func() string {
			if a.paneHidden.Get() {
				return t("展开侧栏", "Show sidebar")
			}
			return t("收起侧栏", "Hide sidebar")
		}
		ui.ButtonBase().Label(toggle).Tooltip(func() string { return toggle() + "  ·  Ctrl+B" }).Style(tool).OnClick(a.togglePane).Children(func() { ui.Icon(panelIcon) })
		divider()
		command(folderIcon, t("打开照片", "Open photo"), a.choosePhoto).Tooltip("Ctrl+O")
		divider()
		for i, name := range l.samples() {
			ui.ButtonBase().Label(name).Style(tool, s.Padding(0, 8), s.Dynamic(func() s.Attr {
				if a.sample.Get() == i {
					return s.Background(s.Palette.SurfacePressed)
				}
				return muted
			})).OnClick(func() { a.sample.Set(i) }).Children(func() {
				ui.Text(name)
			})
		}
		if a.page.Peek() == 0 {
			name := a.selected.Peek()
			if a.lastLUT {
				name = a.luts[a.lutIndex.Peek()].source.Name
			}
			ui.Text(name).Style(grow, small, s.TextAlign(s.End), s.MaxLines(1), s.Padding(0, 5))
			divider()
		} else {
			ui.Box().Style(grow)
		}
		ui.ButtonBase().Style(tool).Label(t("模拟器", "Simulator")).Tooltip(t("在模拟器中预览", "Preview in simulator")).OnClick(a.openSim).Children(func() { ui.Icon(cameraIcon) })
		command(compareIcon, t("左右对比", "Compare"), func() { a.compare.Set(!a.compare.Peek()) }).Style(s.Dynamic(func() s.Attr {
			if a.compare.Get() {
				return s.Of(s.Background(s.Palette.SurfacePressed), s.TextColor(s.Palette.Accent))
			}
			return s.Attr{}
		}))
	})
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

func (a *studio) photoWipe(box ui.Element, l lang, effect string) {
	size := box.Size()
	bounds := ui.NewMemo(func() ui.Rect { return photoBounds(size.Get(), a.currentPhoto()) })
	cut := func() float32 { return bounds.Get().W * float32(a.wipe.Get()/100) }
	ui.Box().Style(s.Position(s.Absolute), s.Dynamic(func() s.Attr {
		r := bounds.Get()
		return s.Of(s.Left(r.X), s.Top(r.Y), s.Width(r.W), s.Height(r.H))
	})).Children(func() {
		// Clip the original at full size. Moving the slider never rerenders the LUT.
		ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0), s.Width(cut), s.Overflow(s.Clip)).Children(func() {
			ui.Image(func() ui.ImageSource { return a.currentPhoto().original }).Style(s.Position(s.Absolute), s.Left(0), s.Top(0),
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
			a.sample.Set(-1)
		})
	}()
}

var checkIcon = glyph("M2.5 8.5L6 12L13.5 4")
var plusIcon = glyph("M2 8H14 M8 2V14")

func (a *studio) filmList(l lang) func() bool {
	t := l.t
	filter := ui.NewSignal(0)
	c := ui.Current()
	cats := []string{t("全部分类", "All categories"), t("负片", "Negative"), t("反转片", "Slide"), t("电影", "Cinema"), t("黑白", "Monochrome"), t("即时成像", "Instant"), 7: t("特殊胶片", "Special")}
	// The card format reserves 6 for Digital. Only offer populated categories.
	var options []string
	for _, label := range cats {
		if label != "" {
			options = append(options, label)
		}
	}
	cat := ui.NewSignal(cats[0])
	query := ui.NewSignal("")
	shown := ui.NewMemoFunc(func() []string {
		group := slices.Index(cats, cat.Get())
		set := filter.Get()
		q := strings.ToLower(strings.TrimSpace(query.Get()))
		var out []string
		for _, name := range a.order.Get() {
			f := a.slots[name]
			if set == 1 && !f.included.Get() || set == 2 && f.included.Get() {
				continue
			}
			if (group == 0 || group == f.Category) && strings.Contains(strings.ToLower(f.Brand+" "+name), q) {
				out = append(out, name)
			}
		}
		return out
	}, slices.Equal)
	ui.Column().Style(pane).Children(func() {
		ui.Row().Style(row, s.Padding(0, 4), s.Height(28)).Children(func() {
			ui.Text(t("胶片库", "Films")).Style(headline)
			ui.Text(func() string { return fmt.Sprint(len(shown.Get())) }).Style(small)
		})
		ui.SearchField(query).Placeholder(t("搜索胶片或品牌", "Search film or brand")).Label(t("搜索", "Search"))
		ui.Select(cat, options).Label(t("分类", "Category"))
		ui.Segmented(filter, t("全部", "All"), t("已选", "Selected"), t("未选", "Unused")).FillEqually().Label(t("胶片筛选", "Film filter"))
		identity := func(name string) string { return name }
		list := ui.List(shown, identity, func(name string, r ui.ListRow) {
			f := a.slots[name]
			ui.Row().Group().Style(row, s.Gap(8), s.Padding(4, 6), s.Height(54)).Children(func() {
				ui.Icon(gripIcon).Style(muted, s.Width(12), s.Opacity(0.6))
				ui.Image(f.icon).Style(selectionMotion(r), s.Width(39), s.Height(44))
				ui.Column().Style(grow, s.Gap(2)).Children(func() {
					ui.Text(name).Style(s.FontSize(14), s.FontWeight(s.Bold), s.MaxLines(1))
					ui.Text(cats[f.Category]).Style(s.FontSize(12), s.Opacity(0.72))
				})
				ui.ButtonBase().Label(t("切换胶片选择", "Toggle film")+" · "+name).Style(flatButton, s.Width(26), s.Height(28), s.Radius(5), s.Dynamic(func() s.Attr {
					if f.included.Get() {
						return s.TextColor(s.Hex("#d8811c"))
					}
					return muted
				})).OnClick(func() {
					if f.included.Peek() && len(a.selectedFilms()) == 1 {
						c.Toast(t("请至少保留一种胶片", "Keep at least one film"))
						return
					}
					f.included.Set(!f.included.Peek())
				}).Children(func() {
					ui.Icon(func() *ui.SVG {
						if f.included.Get() {
							return checkIcon
						}
						return plusIcon
					})
				})
			})
		}).Select(a.selected).RowHeight(54).RowLabel(identity).MoveAnimation(ui.Snappy).Reorder(func(rows []int, to int) {
			visible := shown.Peek()
			moved := ui.MoveItems(visible, rows, to)
			a.order.Set(replaceVisible(a.order.Peek(), visible, moved))
		})
		list.Label(t("胶片顺序", "Film order")).Style(grow)
		list.Children(func() { ui.Text(t("没有匹配的胶片", "No matches")).Style(muted, s.Padding(12)) })
		ui.WatchFunc(shown.Get, func(names, _ []string) {
			if len(names) > 0 && !slices.Contains(names, a.selected.Peek()) {
				a.selected.Set(names[0])
				list.ScrollTo(0, s.Start)
			}
		}, slices.Equal)
	})
	return func() bool { return len(shown.Get()) > 0 }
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
			command(resetIcon, t("重置", "Reset"), f.reset).Disabled(func() bool { e := f.entry(); return e.Grain == 0 && e.Version == 0 && e.Tune == f.Default })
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
func jpegControls(l lang, grain, diffusion, halation *ui.Signal[int]) {
	t := l.t
	levels := []string{t("保留", "Keep"), t("关", "Off"), t("弱", "Low"), t("标准", "Normal"), t("强", "High")}
	ui.Row().Style(row, s.Gap(12)).Children(func() {
		for i, v := range []*ui.Signal[int]{grain, diffusion, halation} {
			label := []string{t("JPEG 颗粒", "JPEG grain"), t("黑柔", "Diffusion"), t("光晕", "Halation")}[i]
			ui.Row().Style(grow, s.Align(s.Center), s.Gap(4)).Children(func() {
				hint := t("保留机身设置", "Keep existing camera setting")
				if i == 0 {
					hint = t("仅影响机内 JPEG，预览不显示颗粒。", "Only affects in-camera JPEGs, not live preview.")
				}
				ui.Text(label).Style(muted, grow).Tooltip(hint)
				value := ui.NewSignal(levels[v.Peek()])
				ui.Watch(value.Get, func(choice, _ string) { v.Set(slices.Index(levels, choice)) })
				ui.Watch(v.Get, func(n, _ int) { value.Set(levels[n]) })
				ui.Select(value, levels).Label(label).Style(s.Width(88))
			})
		}
	})
}
