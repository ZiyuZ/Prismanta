package main

import (
	"time"

	"github.com/ZiyuZ/Prismanta/studio/film"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	lcdYellow   = s.Hex("#ffde00")
	warningIcon = glyph("M8 1.5L15 14H1Z M8 5.8V9.3 M8 11.5V11.8")
	batteryIcon = glyph("M1 5H13V11H1Z M15 7V9 M3 7V9 M5 7V9 M7 7V9 M9 7V9 M11 7V9")
)

const (
	bodyStageW  float32 = 404
	bodyStageH  float32 = 292
	bodyFooterH float32 = 38
	bodyCanvasH float32 = bodyStageH - bodyFooterH // 254
	bodyScale   float32 = bodyCanvasH / bodyStageH // 0.869863
	bodyCanvasW float32 = bodyStageW * bodyScale   // 351.4
	bodyOffsetX float32 = (bodyStageW - bodyCanvasW) / 2
)

func bx(x float32) float32 { return bodyOffsetX + x*bodyScale }
func by(y float32) float32 { return y * bodyScale }
func bs(v float32) float32 { return v * bodyScale }

// Unified fixed-size (404x292) frame for all animated wizard diagrams:
// top 254px hosts the canvas; bottom 38px is a physically separate progress footer.
func animatedStageFrame(steps []string, stage func() int, segProgress func(int) float32, canvas func()) {
	segW := (380 - 6*float32(len(steps)-1)) / float32(len(steps))
	ui.Column().Style(s.Width(bodyStageW), s.Height(bodyStageH), s.Background(s.Hex("#151618")), s.Radius(8)).Children(func() {
		ui.Box().Style(s.Width(bodyStageW), s.Height(bodyCanvasH)).Children(canvas)
		ui.Box().Style(s.Width(bodyStageW), s.Height(1), s.Background(s.Hex("#262830")))
		ui.Row().Style(s.Width(bodyStageW), s.Height(bodyFooterH-1), s.Background(s.Hex("#101114")),
			s.Padding(0, 12), s.Align(s.Center), s.Gap(6)).Children(func() {
			for i, label := range steps {
				idx := i
				ui.Column().Style(grow, s.Gap(4)).Children(func() {
					ui.Box().Style(s.Width(s.Fill), s.Height(3), s.Radius(2), s.Background(s.RGBA(255, 255, 255, .18))).Children(func() {
						ui.Box().Style(s.Height(3), s.Radius(2), s.Background(lcdYellow),
							s.Dynamic(func() s.Attr {
								cur := stage()
								var frac float32
								switch {
								case idx < cur:
									frac = 1
								case idx == cur:
									frac = segProgress(idx)
								default:
									frac = 0
								}
								return s.Width(segW * frac)
							}))
					})
					ui.Text(label).Style(s.FontSize(10), s.TextColor(s.RGBA(255, 255, 255, .48)),
						s.Dynamic(func() s.Attr {
							if stage() == idx {
								return s.Of(s.TextColor(lcdYellow), s.FontWeight(s.Bold))
							}
							if stage() > idx {
								return s.TextColor(s.RGBA(255, 255, 255, .82))
							}
							return s.Of()
						}))
				})
			}
		})
	})
}

func animatedBodyFrame(steps []string, stage func() int, segProgress func(int) float32, overlay func()) {
	diagram := ui.MustParseSVG(embedded("studio/assets/g100d-fn4.svg"))
	animatedStageFrame(steps, stage, segProgress, func() {
		ui.Image(diagram).Style(s.Position(s.Absolute), s.Left(bodyOffsetX), s.Top(0), s.Width(bodyCanvasW), s.Height(bodyCanvasH))
		overlay()
	})
}

// Reusable manual-p.32-style side port bay (HDMI top, USB/CHARGE bottom) <-> PC USB port.
// When unplug is false, the Type-C plug slides IN (◀); when true, it slides OUT (▶).
func usbCableStage(l lang, progress func() float32, unplug bool) {
	t := l.t
	white, dark := s.Hex("#ffffff"), s.Hex("#181818")
	ui.Row().Style(row, s.Width(bodyStageW), s.Height(bodyCanvasH), s.Padding(0, 26), s.Justify(s.Center), s.Gap(0)).Children(func() {
		// Camera side port bay (HDMI top, USB/CHARGE Type-C bottom).
		ui.Column().Style(s.Width(122), s.Height(148), s.Radius(10), s.Background(s.Hex("#1d2026")),
			s.BorderWidth(2), s.BorderColor(s.Hex("#aeb4be")), s.Padding(12, 10), s.Gap(10)).Children(func() {
			ui.Text(t("相机右侧接口", "Camera side ports")).Style(s.FontSize(10), s.TextColor(s.Hex("#9ba2ae")), s.AlignSelf(s.Center))
			// Top: HDMI (muted so user avoids it)
			ui.Row().Style(row, s.Height(40), s.Padding(0, 8), s.Radius(5), s.Background(s.Hex("#14161a")),
				s.BorderWidth(1), s.BorderColor(s.Hex("#343842")), s.Gap(8)).Children(func() {
				ui.Box().Style(s.Width(10), s.Height(22), s.Radius(2), s.BorderWidth(1), s.BorderColor(s.Hex("#6d7380")), s.Background(s.Hex("#0d0f12")))
				ui.Text("HDMI").Style(s.FontSize(10), s.TextColor(s.Hex("#7c8391")))
			})
			// Bottom: USB/CHARGE (highlighted Type-C target)
			ui.Row().Style(row, s.Height(46), s.Padding(0, 8), s.Radius(5), s.Background(s.Hex("#14161a")),
				s.BorderWidth(2), s.BorderColor(lcdYellow), s.Gap(8)).Children(func() {
				ui.Box().Style(s.Width(10), s.Height(24), s.Radius(5), s.BorderWidth(2), s.BorderColor(lcdYellow),
					s.Dynamic(func() s.Attr {
						p := progress()
						if unplug {
							p = 1 - p
						}
						return s.Background(s.RGBA(255, 222, 0, .15+.45*p))
					}))
				ui.Column().Style(s.Gap(1)).Children(func() {
					ui.Text("USB").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(lcdYellow))
					ui.Text("CHARGE").Style(s.FontSize(8), s.TextColor(s.Hex("#d5d7dc")))
				})
			})
		})

		// Cable + sliding Type-C connector aligned with the bottom USB/CHARGE port.
		ui.Column().Style(grow, s.Height(148), s.Justify(s.End), s.Padding(0, 0, 26, 0)).Children(func() {
			ui.Row().Style(row, s.Gap(0), s.Dynamic(func() s.Attr {
				p := progress()
				if unplug {
					return s.X(20 * p)
				}
				return s.X(18 * (1 - p))
			})).Children(func() {
				if unplug {
					ui.Box().Style(s.Width(10), s.Height(9), s.Radius(2), s.Background(s.Hex("#d0d5dd")))
					ui.Box().Style(s.Width(28), s.Height(16), s.Radius(3), s.Background(lcdYellow),
						s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text("USB-C").Style(s.FontSize(7), s.FontWeight(s.Bold), s.TextColor(dark))
					})
					ui.Text("▶").Style(s.FontSize(12), s.TextColor(lcdYellow), s.MarginLeft(4), s.MarginRight(2))
					ui.Box().Style(grow, s.Height(4), s.Background(s.Hex("#9ba2ae")))
				} else {
					ui.Text("◀").Style(s.FontSize(12), s.TextColor(lcdYellow), s.MarginRight(4))
					ui.Box().Style(s.Width(10), s.Height(9), s.Radius(2), s.Background(s.Hex("#d0d5dd")))
					ui.Box().Style(s.Width(28), s.Height(16), s.Radius(3), s.Background(lcdYellow),
						s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text("USB-C").Style(s.FontSize(7), s.FontWeight(s.Bold), s.TextColor(dark))
					})
					ui.Box().Style(grow, s.Height(4), s.Background(s.Hex("#9ba2ae")))
				}
			})
		})

		// Computer USB port card.
		ui.Column().Style(s.Width(104), s.Height(112), s.Radius(10), s.Background(s.Hex("#1d2026")),
			s.BorderWidth(2), s.BorderColor(s.Hex("#6d7380")), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
			ui.Text(t("电脑 USB 口", "PC USB port")).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(white))
			ui.Box().Style(s.Width(54), s.Height(20), s.Radius(3), s.BorderWidth(2), s.BorderColor(s.Hex("#cfd4dc")),
				s.Background(s.Hex("#0f1115")), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Box().Style(s.Width(42), s.Height(5), s.Background(s.Hex("#409dff")))
			})
			ui.Text("USB").Style(s.FontSize(9), s.TextColor(s.Hex("#9ba2ae")))
		})
	})
}

// Service-mode animated diagram: Hold Fn4 + WB + DISP -> Switch ON -> Release keys.
func serviceModeDiagram(l lang) {
	t := l.t
	timeline := ui.NewTimeline(ui.TimelineOptions{Repeat: ui.RepeatForever, RepeatDelay: 1400 * time.Millisecond})
	s0 := timeline.Tween(ui.Tween{To: 1, Duration: 2500 * time.Millisecond})                                             // Step 1: Hold Fn4 + WB + DISP (0.0s..2.5s)
	press := timeline.Tween(ui.Tween{To: 1, Duration: 220 * time.Millisecond}, ui.AfterPrevious(-2250*time.Millisecond)) // t=0.25s
	s1 := timeline.Tween(ui.Tween{To: 1, Duration: 2500 * time.Millisecond}, ui.AfterPrevious(2030*time.Millisecond))    // Step 2: Switch power ON (2.5s..5.0s)
	lever := timeline.Tween(ui.Tween{To: 1, Duration: 380 * time.Millisecond}, ui.AfterPrevious(-2250*time.Millisecond)) // t=2.75s
	s2 := timeline.Tween(ui.Tween{To: 1, Duration: 2500 * time.Millisecond}, ui.AfterPrevious(1870*time.Millisecond))    // Step 3: Release keys (5.0s..7.5s)
	releaseKeys := timeline.Tween(ui.Tween{To: 1, Duration: 240 * time.Millisecond}, ui.AfterPrevious(-2250*time.Millisecond))

	keyMotion := s.Dynamic(func() s.Attr {
		held := press.Get() - releaseKeys.Get()
		return s.Of(s.Scale(1+.26*held), s.Background(s.RGBA(255, 222, 0, .18+.74*held)))
	})

	animatedBodyFrame(
		[]string{t("1. 按住三键", "1. Hold keys"), t("2. 拨至 ON", "2. Switch ON"), t("3. 松开按键", "3. Release")},
		func() int {
			switch {
			case s2.Get() > 0:
				return 2
			case s1.Get() > 0:
				return 1
			default:
				return 0
			}
		},
		func(idx int) float32 {
			switch idx {
			case 0:
				return s0.Get()
			case 1:
				return s1.Get()
			default:
				return s2.Get()
			}
		},
		func() {
			// Power lever callout at top-right.
			ui.Row().Style(row, s.Position(s.Absolute), s.Left(bx(235)), s.Top(6), s.Width(130), s.Height(24),
				s.Justify(s.Center), s.Gap(6), s.FontSize(12), s.FontWeight(s.Bold)).Children(func() {
				ui.Text("OFF").Style(s.TextColor(s.Hex("#d5d7dc")), s.Dynamic(func() s.Attr {
					return s.When(lever.Get() < .5, s.TextColor(lcdYellow))
				}))
				ui.Box().Style(s.Width(46), s.Height(20), s.Radius(10), s.Background(s.Hex("#464850"))).Children(func() {
					ui.Box().Style(s.Position(s.Absolute), s.Left(3), s.Top(2), s.Width(16), s.Height(16), s.Radius(8),
						s.Background(lcdYellow), s.Dynamic(func() s.Attr { return s.X(24 * lever.Get()) }))
				})
				ui.Text("ON").Style(s.TextColor(s.Hex("#d5d7dc")), s.Dynamic(func() s.Attr {
					return s.When(lever.Get() >= .5, s.TextColor(lcdYellow))
				}))
			})
			ui.Box().Style(s.Position(s.Absolute), s.Left(bx(299)), s.Top(30), s.Width(2), s.Height(by(106)-30), s.Background(lcdYellow))
			ui.Box().Style(s.Position(s.Absolute), s.Left(bx(283)), s.Top(by(106)), s.Width(bs(23)), s.Height(bs(24)),
				s.Radius(6), s.BorderWidth(2), s.BorderColor(lcdYellow),
				s.Dynamic(func() s.Attr { return s.Background(s.RGBA(255, 222, 0, .12+.55*lever.Get())) }))

			// Fn4, WB, DISP key rings and callout pills.
			for i, p := range []struct {
				key        string
				x, y, from float32
			}{
				{"Fn4", bx(71), by(100), bx(82)}, {"WB", bx(344), by(222), bx(264)}, {"DISP", bx(346), by(252), bx(264)},
			} {
				r := float32(8)
				ui.Box().Style(s.Position(s.Absolute), s.Left(p.x-r), s.Top(p.y-r), s.Width(r*2), s.Height(r*2),
					s.Radius(r), s.BorderWidth(2), s.BorderColor(lcdYellow), s.Background(s.RGBA(255, 205, 20, .36)), keyMotion)
				x, start, width := p.from-54, p.from, p.x-p.from-r
				if i == 0 {
					x = p.x - 27
					ui.Box().Style(s.Position(s.Absolute), s.Left(p.x-1), s.Top(28), s.Width(2), s.Height(p.y-r-28), s.Background(lcdYellow))
					width = 0
					p.y = 18
				}
				if width > 0 {
					ui.Box().Style(s.Position(s.Absolute), s.Left(start), s.Top(p.y-1), s.Width(width), s.Height(2), s.Background(lcdYellow))
				}
				ui.Box().Style(s.Position(s.Absolute), s.Left(x), s.Top(p.y-11), s.Width(54), s.Height(22),
					s.Align(s.Center), s.Justify(s.Center), s.Background(lcdYellow), s.Radius(3)).Children(func() {
					ui.Text(p.key).Style(s.TextColor(s.Hex("#181818")), s.FontSize(13), s.FontWeight(s.Bold))
				})
			}
		},
	)
}

// Illustrations use the current wizard snapshot, never a live camera feed.
func cameraScreen(title string, content func()) {
	ui.Column().Style(s.Width(404), s.Height(270), s.Padding(14), s.Radius(6),
		s.Background(s.Hex("#09090a")), s.TextColor(s.Hex("#ffffff")), s.FontSize(17)).Children(func() {
		ui.Row().Style(row).Children(func() {
			ui.Text(title).Style(grow, s.TextColor(s.Hex("#409dff")), s.FontSize(18))
			ui.Icon(batteryIcon).Style(s.Width(30), s.Height(30))
		})
		ui.Box().Style(grow)
		content()
		ui.Box().Style(grow)
		ui.Box().Style(s.Height(20))
	})
}

func versionDisplayDiagram(l lang) {
	t := l.t
	key := s.Of(row, s.Height(34), s.Padding(0, 12), s.Gap(5), s.BorderWidth(1, 1, 0, 1),
		s.BorderColor(s.Hex("#bcbcbc")), s.Radius(7, 7, 0, 0))
	ui.Column().Style(s.Width(404), s.Height(270), s.Padding(10, 16, 0, 16), s.Radius(6),
		s.Background(s.Hex("#000000")), s.TextColor(s.Hex("#ffffff")), s.FontSize(18)).Children(func() {
		ui.Text(t("版本显示", "Version Disp.")).Style(s.TextColor(s.Hex("#409dff")))
		ui.Box().Style(grow)
		ui.Row().Style(row, s.Width(s.Fill), s.FontSize(20)).Children(func() {
			ui.Text(t("机身固件", "Firmware")).Style(grow)
			ui.Text("Ver. *.*").Style(s.BorderWidth(2), s.BorderColor(lcdYellow), s.Padding(1, 6))
		})
		ui.Box().Style(grow)
		ui.Row().Style(row, s.Width(s.Fill)).Children(func() {
			ui.Row().Style(key).Children(func() {
				ui.Icon(glyph("M6 2L2 6L6 10 M2 6H10A3.5 3.5 0 0 1 10 13H6")).Style(s.Width(21), s.Height(21))
			})
			ui.Box().Style(grow)
			ui.Row().Style(key).Children(func() {
				ui.Icon(glyph("M12.5 12A6 6 0 1 1 13 5 M8 10A2 2 0 1 1 8 6A2 2 0 1 1 8 10 M12 7L15 8L12 9Z")).Style(s.Width(23), s.Height(23))
				ui.Text(t("软件信息", "Software info"))
			})
		})
	})
}

func screenDialog(width float32, content func()) {
	ui.Column().Style(s.Width(width), s.AlignSelf(s.Center), s.Background(s.Hex("#28282a")),
		s.BorderWidth(1), s.BorderColor(s.Hex("#87878a"))).Children(content)
}

// Full 6-step animation for the stock PLAYBACK firmware update sequence:
// 1. Unplug USB or insert the card from the reader.
// 2. Shooting screen -> press Playback (▶)
// 3. Firmware Update prompt appears ("No" highlighted)
// 4. Press Left (←) to highlight "Yes"
// 5. Press MENU/SET to confirm
// 6. Stock updating progress bar -> wait for automatic restart
func cameraUpdateDiagram(l lang, restart, reader bool) {
	t := l.t
	diagram := ui.MustParseSVG(embedded("studio/assets/g100d-fn4.svg"))
	arrows := ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 30 16" width="18" height="10"><path fill="#ffde00" d="M0 0L9 8L0 16Z M10 0L19 8L10 16Z M20 0L29 8L20 16Z"/></svg>`))

	// 2.5s per step with each action occurring early so the resulting screen rests clearly before the next step.
	tl := ui.NewTimeline(ui.TimelineOptions{Repeat: ui.RepeatForever, RepeatDelay: 1400 * time.Millisecond})
	sUnplug := tl.Tween(ui.Tween{To: 1, Duration: 2500 * time.Millisecond})                                             // Step 1: Unplug USB (0.0s .. 2.5s)
	unplugAnim := tl.Tween(ui.Tween{To: 1, Duration: 600 * time.Millisecond}, ui.AfterPrevious(-2150*time.Millisecond)) // t=0.35s..0.95s
	s0 := tl.Tween(ui.Tween{To: 1, Duration: 2500 * time.Millisecond}, ui.AfterPrevious(1550*time.Millisecond))         // Step 2: press ▶ on shooting screen (2.5s .. 5.0s)
	stageBody := tl.Tween(ui.Tween{To: 1, Duration: time.Millisecond}, ui.AfterPrevious(-2450*time.Millisecond))        // t=2.55s
	playDown := tl.Tween(ui.Tween{To: 1, Duration: 220 * time.Millisecond}, ui.AfterPrevious(399*time.Millisecond))     // t=2.95s
	playUp := tl.Tween(ui.Tween{To: 1, Duration: 220 * time.Millisecond}, ui.AfterPrevious(530*time.Millisecond))       // t=3.70s..3.92s
	s1 := tl.Tween(ui.Tween{To: 1, Duration: 2500 * time.Millisecond}, ui.AfterPrevious(1080*time.Millisecond))         // Step 3: Firmware Update prompt "No" (5.0s .. 7.5s)
	stageConfirm := tl.Tween(ui.Tween{To: 1, Duration: time.Millisecond}, ui.AfterPrevious(-2450*time.Millisecond))     // t=5.05s
	s2 := tl.Tween(ui.Tween{To: 1, Duration: 2500 * time.Millisecond}, ui.AfterPrevious(2449*time.Millisecond))         // Step 4: ← to Yes (7.5s .. 10.0s)
	leftDown := tl.Tween(ui.Tween{To: 1, Duration: 220 * time.Millisecond}, ui.AfterPrevious(-2250*time.Millisecond))   // t=7.75s
	yesSelected := tl.Tween(ui.Tween{To: 1, Duration: time.Millisecond}, ui.AfterPrevious(80*time.Millisecond))         // t=8.05s
	leftUp := tl.Tween(ui.Tween{To: 1, Duration: 220 * time.Millisecond}, ui.AfterPrevious(200*time.Millisecond))       // t=8.25s..8.47s
	s3 := tl.Tween(ui.Tween{To: 1, Duration: 2500 * time.Millisecond}, ui.AfterPrevious(1530*time.Millisecond))         // Step 5: MENU/SET (10.0s .. 12.5s)
	okDown := tl.Tween(ui.Tween{To: 1, Duration: 220 * time.Millisecond}, ui.AfterPrevious(-2250*time.Millisecond))     // t=10.25s
	stageUpdating := tl.Tween(ui.Tween{To: 1, Duration: time.Millisecond}, ui.AfterPrevious(180*time.Millisecond))      // t=10.65s
	okUp := tl.Tween(ui.Tween{To: 1, Duration: 220 * time.Millisecond}, ui.AfterPrevious(200*time.Millisecond))         // t=10.85s..11.07s
	s4 := tl.Tween(ui.Tween{To: 1, Duration: 2800 * time.Millisecond}, ui.AfterPrevious(1430*time.Millisecond))         // Step 6: updating (12.5s .. 15.3s)
	bar := tl.Tween(ui.Tween{To: 1, Duration: 2200 * time.Millisecond}, ui.AfterPrevious(-2800*time.Millisecond))       // 0->100% by 14.7s, rests 0.6s

	white, dark := s.Hex("#ffffff"), s.Hex("#181818")
	const lcdW, lcdH = float32(174), float32(102)
	step1 := t("1. 拔线", "1. Unplug")
	if reader {
		step1 = t("1. 装卡", "1. Insert SD")
	} else if restart {
		step1 = t("1. 拔线重启", "1. Unplug")
	}
	animatedStageFrame(
		[]string{step1, t("2. 回放▶", "2. Play▶"), t("3. 升级页", "3. Prompt"), t("4. 选「是」", "4. Yes"), t("5. 确认", "5. Confirm"), t("6. 等待", "6. Wait")},
		func() int {
			switch {
			case s4.Get() > 0:
				return 5
			case s3.Get() > 0:
				return 4
			case s2.Get() > 0:
				return 3
			case s1.Get() > 0:
				return 2
			case s0.Get() > 0:
				return 1
			default:
				return 0
			}
		},
		func(idx int) float32 {
			switch idx {
			case 0:
				return sUnplug.Get()
			case 1:
				return s0.Get()
			case 2:
				return s1.Get()
			case 3:
				return s2.Get()
			case 4:
				return s3.Get()
			default:
				return s4.Get()
			}
		},
		func() {
			ui.Dynamic(func() {
				if stageBody.Get() < 0.5 {
					if reader {
						ui.Image(diagram).Style(s.Position(s.Absolute), s.Left(bodyOffsetX), s.Top(0), s.Width(bodyCanvasW), s.Height(bodyCanvasH))
						ui.Text(t("关机装卡，再开机", "Insert card with power off, then turn on")).Style(s.Position(s.Absolute), s.Top(12), s.Left(70), s.Padding(5, 12), s.Background(lcdYellow), s.TextColor(dark))
						return
					}
					usbCableStage(l, unplugAnim.Get, true)
					if restart {
						ui.Box().Style(s.Position(s.Absolute), s.Left(102), s.Top(12), s.Width(200), s.Height(24),
							s.Radius(4), s.Align(s.Center), s.Justify(s.Center), s.Background(lcdYellow)).Children(func() {
							ui.Text(t("拔下 USB 后关机再开机", "Unplug USB, then restart")).Style(s.TextColor(dark), s.FontSize(11), s.FontWeight(s.Bold))
						})
					}
					return
				}
				ui.Image(diagram).Style(s.Position(s.Absolute), s.Left(bodyOffsetX), s.Top(0), s.Width(bodyCanvasW), s.Height(bodyCanvasH))
				// Full LCD screen overlay inside the scaled rear body.
				ui.Box().Style(s.Position(s.Absolute), s.Left(bx(85)), s.Top(by(155)), s.Width(lcdW), s.Height(lcdH),
					s.Background(s.Hex("#0c0c0e")), s.BorderWidth(1), s.BorderColor(s.Hex("#3a3d45")), s.Radius(3)).Children(func() {
					ui.Dynamic(func() {
						updating := stageUpdating.Get() >= 0.5
						confirming := stageConfirm.Get() >= 0.5
						switch {
						case updating:
							ui.Column().Style(s.Width(lcdW-2), s.Height(lcdH-2), s.Padding(11, 6, 11), s.Align(s.Center),
								s.TextColor(white)).Children(func() {
								redBar := func() { ui.Box().Style(s.Width(s.Fill), s.Height(3), s.Background(s.Hex("#ff554e"))) }
								redBar()
								ui.Box().Style(grow)
								ui.Text(t("正在升级版本", "Updating firmware")).Style(s.FontSize(12), s.FontWeight(s.Bold))
								ui.Text(t("请勿操作相机上的任何按钮", "Do not press any buttons")).Style(s.FontSize(9), s.MarginTop(3))
								ui.Row().Style(s.Width(136), s.Height(9), s.MarginTop(6), s.Padding(2), s.Background(s.Hex("#777a7d"))).Children(func() {
									ui.Box().Style(s.Dynamic(func() s.Attr { return s.Width(132 * bar.Get()) }), s.Height(5), s.Background(s.Hex("#51f57c")))
								})
								ui.Box().Style(grow)
								redBar()
							})
						case confirming:
							yes := yesSelected.Get() >= 0.5
							ui.Column().Style(s.Width(lcdW-2), s.Height(lcdH-2), s.Padding(6, 0, 0), s.Align(s.Center),
								s.TextColor(white)).Children(func() {
								ui.Text(t("版本升级", "Firmware Update")).Style(s.FontSize(11), s.FontWeight(s.Bold))
								ui.Row().Style(s.Align(s.Center), s.MarginTop(3), s.Gap(4), s.FontSize(9)).Children(func() {
									ui.Text(t("机身", "Body")).Style(s.Background(white), s.TextColor(dark), s.Padding(0, 2))
									ui.Text(t("版本：", "Ver:")).Style(s.MarginLeft(2))
									ui.Image(arrows).Style(s.Width(16), s.Height(9))
									ui.Text("1.5").Style(s.Background(white), s.TextColor(dark), s.Padding(0, 2))
								})
								ui.Column().Style(s.Width(148), s.Height(48), s.MarginTop(6), s.BorderWidth(1), s.BorderColor(white),
									s.Align(s.Center), s.Padding(4, 0, 0)).Children(func() {
									ui.Text(t("开始版本升级？", "Start version update?")).Style(s.FontSize(10))
									ui.Row().Style(s.MarginTop(6), s.Gap(12)).Children(func() {
										for i, label := range []string{t("是", "Yes"), t("否", "No")} {
											active := (i == 0 && yes) || (i == 1 && !yes)
											ui.Box().Style(s.Width(52), s.Height(17),
												s.Align(s.Center), s.Justify(s.Center), s.Background(s.Hex("#383838")), s.TextColor(white), s.FontSize(10),
												s.When(active, s.Background(lcdYellow), s.TextColor(dark), s.FontWeight(s.Bold))).Children(func() { ui.Text(label) })
										}
									})
								})
							})
						default:
							ui.Column().Style(s.Width(lcdW-2), s.Height(lcdH-2), s.Padding(6, 8), s.Background(s.Hex("#14171c")),
								s.TextColor(s.Hex("#d8dde6")), s.FontSize(9)).Children(func() {
								ui.Row().Style(row).Children(func() {
									ui.Text("P").Style(s.FontWeight(s.Bold), s.TextColor(lcdYellow))
									ui.Box().Style(grow)
									ui.Icon(batteryIcon).Style(s.Width(16), s.Height(16), s.TextColor(s.Hex("#51f57c")))
								})
								ui.Box().Style(grow)
								ui.Box().Style(s.Width(32), s.Height(22), s.AlignSelf(s.Center), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, .45)))
								ui.Box().Style(grow)
								ui.Row().Style(row, s.Justify(s.Center), s.Gap(10)).Children(func() {
									ui.Text("1/125")
									ui.Text("F3.5")
									ui.Text("ISO 200")
								})
							})
						}
					})
				})

				keyRing := func(cx, cy float32, down, up *ui.Memo[float32]) {
					r := float32(8)
					ui.Box().Style(s.Position(s.Absolute), s.Left(bx(cx)-r), s.Top(by(cy)-r), s.Width(r*2), s.Height(r*2),
						s.Radius(r), s.BorderWidth(2), s.BorderColor(lcdYellow),
						s.Dynamic(func() s.Attr {
							held := down.Get() - up.Get()
							if held <= 0.02 {
								return s.Of(s.Opacity(0))
							}
							return s.Of(s.Opacity(1), s.Scale(1+0.32*held), s.Background(s.RGBA(255, 222, 0, .25+.65*held)))
						}))
				}
				keyRing(347, 193, playDown, playUp)
				keyRing(318, 222, leftDown, leftUp)
				keyRing(331, 222, okDown, okUp)

				ui.Box().Style(s.Position(s.Absolute), s.Left(252), s.Top(8), s.Width(138), s.Height(24),
					s.Radius(4), s.Align(s.Center), s.Justify(s.Center),
					s.Dynamic(func() s.Attr {
						active := (playDown.Get()-playUp.Get()) > 0.05 || (leftDown.Get()-leftUp.Get()) > 0.05 || (okDown.Get()-okUp.Get()) > 0.05
						if !active {
							return s.Of(s.Opacity(0))
						}
						return s.Of(s.Opacity(1), s.Background(lcdYellow))
					})).Children(func() {
					ui.Text(func() string {
						switch {
						case playDown.Get()-playUp.Get() > 0.05:
							return t("按回放键 ▶", "Press ▶")
						case leftDown.Get()-leftUp.Get() > 0.05:
							return t("按左键 ← 选「是」", "Press ← for Yes")
						case okDown.Get()-okUp.Get() > 0.05:
							return t("按 MENU/SET", "Press MENU/SET")
						default:
							return ""
						}
					}).Style(s.TextColor(dark), s.FontSize(12), s.FontWeight(s.Bold))
				})
			})
		},
	)
}

// Animated demonstration on the completion page showing Prismanta booting on
// the camera, pressing Fn4, and opening the on-camera film simulation menu.
func prismantaOpenDiagram(l lang) {
	t := l.t

	tl := ui.NewTimeline(ui.TimelineOptions{Repeat: ui.RepeatForever, RepeatDelay: 1400 * time.Millisecond})
	s0 := tl.Tween(ui.Tween{To: 1, Duration: 2500 * time.Millisecond})                                                 // Step 1: Boot & loaded toast (0.0s .. 2.5s)
	toastShow := tl.Tween(ui.Tween{To: 1, Duration: 220 * time.Millisecond}, ui.AfterPrevious(-2150*time.Millisecond)) // t=0.35s
	s1 := tl.Tween(ui.Tween{To: 1, Duration: 2500 * time.Millisecond}, ui.AfterPrevious(1930*time.Millisecond))        // Step 2: Press Fn4 (2.5s .. 5.0s)
	fn4Down := tl.Tween(ui.Tween{To: 1, Duration: 220 * time.Millisecond}, ui.AfterPrevious(-2250*time.Millisecond))   // t=2.75s
	menuOpen := tl.Tween(ui.Tween{To: 1, Duration: 220 * time.Millisecond}, ui.AfterPrevious(180*time.Millisecond))    // t=3.15s
	fn4Up := tl.Tween(ui.Tween{To: 1, Duration: 220 * time.Millisecond}, ui.AfterPrevious(180*time.Millisecond))       // t=3.55s
	s2 := tl.Tween(ui.Tween{To: 1, Duration: 2500 * time.Millisecond}, ui.AfterPrevious(1230*time.Millisecond))        // Step 3: Browse films (5.0s .. 7.5s)
	nextFilm := tl.Tween(ui.Tween{To: 1, Duration: time.Millisecond}, ui.AfterPrevious(-2050*time.Millisecond))        // t=5.45s

	white, dark := s.Hex("#ffffff"), s.Hex("#181818")
	const lcdW, lcdH = float32(174), float32(102)
	animatedBodyFrame(
		[]string{t("1. 自动加载", "1. Auto load"), t("2. 按 Fn4", "2. Press Fn4"), t("3. 选择胶片", "3. Pick film")},
		func() int {
			switch {
			case s2.Get() > 0 || menuOpen.Get() >= 0.5:
				return 2
			case s1.Get() > 0:
				return 1
			default:
				return 0
			}
		},
		func(idx int) float32 {
			switch idx {
			case 0:
				return s0.Get()
			case 1:
				return s1.Get()
			default:
				return s2.Get()
			}
		},
		func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(bx(85)), s.Top(by(155)), s.Width(lcdW), s.Height(lcdH),
				s.Background(s.Hex("#14171c")), s.BorderWidth(1), s.BorderColor(s.Hex("#3a3d45")), s.Radius(3)).Children(func() {
				ui.Dynamic(func() {
					open := menuOpen.Get() >= 0.5
					if !open {
						loaded := toastShow.Get() >= 0.5
						ui.Column().Style(s.Width(lcdW-2), s.Height(lcdH-2), s.Padding(6, 8), s.TextColor(s.Hex("#d8dde6")), s.FontSize(9)).Children(func() {
							ui.Row().Style(row).Children(func() {
								ui.Text("P").Style(s.FontWeight(s.Bold), s.TextColor(lcdYellow))
								ui.Box().Style(grow)
								ui.Icon(batteryIcon).Style(s.Width(16), s.Height(16), s.TextColor(s.Hex("#51f57c")))
							})
							ui.Box().Style(grow)
							if loaded {
								ui.Row().Style(row, s.AlignSelf(s.Center), s.Gap(4), s.Background(s.Hex("#101010")),
									s.BorderWidth(1), s.BorderColor(s.Hex("#868686")), s.Padding(3, 7)).Children(func() {
									ui.Icon(glyph("M2 8L6 12L14 4")).Style(s.Width(11), s.Height(11), s.TextColor(lcdYellow))
									ui.Text(t("Prismanta 已加载", "Prismanta loaded")).Style(s.FontSize(9), s.TextColor(white))
								})
							} else {
								ui.Box().Style(s.Width(32), s.Height(22), s.AlignSelf(s.Center), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, .45)))
							}
							ui.Box().Style(grow)
							ui.Row().Style(row, s.Justify(s.Center), s.Gap(10)).Children(func() {
								ui.Text("1/125")
								ui.Text("F3.5")
								ui.Text("ISO 200")
							})
						})
						return
					}
					selected := 1
					if nextFilm.Get() >= 0.5 {
						selected = 2
					}
					films := []struct {
						name  string
						color string
					}{
						{"Classic", "#5a6f82"},
						{"Portra", "#c89b6d"},
						{"Kodachr", "#b85c48"},
					}
					ui.Column().Style(s.Width(lcdW-2), s.Height(lcdH-2), s.Background(s.Hex("#111317")), s.TextColor(white)).Children(func() {
						ui.Row().Style(row, s.Height(20), s.Padding(0, 7), s.Background(s.Hex("#0a0b0e")), s.FontSize(9)).Children(func() {
							ui.Text("PRISMANTA").Style(s.FontWeight(s.Bold), s.TextColor(lcdYellow))
							ui.Box().Style(grow)
							ui.Text(t("胶片", "FILMS")).Style(s.TextColor(s.Hex("#c4cad4")))
						})
						ui.Box().Style(grow)
						ui.Row().Style(row, s.Padding(0, 5, 6), s.Gap(4)).Children(func() {
							for i, f := range films {
								active := i == selected
								ui.Column().Style(grow, s.Height(58), s.Radius(3), s.Padding(3), s.Background(s.Hex("#20242c")),
									s.BorderWidth(1), s.BorderColor(s.Hex("#3a404d")),
									s.When(active, s.BorderWidth(2), s.BorderColor(lcdYellow), s.Background(s.Hex("#2a2f3a")))).Children(func() {
									ui.Box().Style(s.Width(s.Fill), grow, s.Radius(2), s.Background(s.Hex(f.color)))
									ui.Text(f.name).Style(s.FontSize(8), s.AlignSelf(s.Center), s.MarginTop(2),
										s.When(active, s.TextColor(lcdYellow), s.FontWeight(s.Bold)))
								})
							}
						})
					})
				})
			})

			r := float32(8)
			ui.Box().Style(s.Position(s.Absolute), s.Left(bx(71)-r), s.Top(by(100)-r), s.Width(r*2), s.Height(r*2),
				s.Radius(r), s.BorderWidth(2), s.BorderColor(lcdYellow),
				s.Dynamic(func() s.Attr {
					held := fn4Down.Get() - fn4Up.Get()
					if held <= 0.02 {
						return s.Of(s.Opacity(0))
					}
					return s.Of(s.Opacity(1), s.Scale(1+0.32*held), s.Background(s.RGBA(255, 222, 0, .25+.65*held)))
				}))
			ui.Box().Style(s.Position(s.Absolute), s.Left(bx(71)-32), s.Top(8), s.Width(64), s.Height(22),
				s.Radius(4), s.Align(s.Center), s.Justify(s.Center),
				s.Dynamic(func() s.Attr {
					if fn4Down.Get()-fn4Up.Get() <= 0.05 {
						return s.Of(s.Opacity(0))
					}
					return s.Of(s.Opacity(1), s.Background(lcdYellow))
				})).Children(func() {
				ui.Text(t("按 Fn4", "Press Fn4")).Style(s.TextColor(dark), s.FontSize(12), s.FontWeight(s.Bold))
			})
		},
	)
}

// Animated demonstration for the Fn4 shortcut setup step:
// 1. Hold Fn4 on the shooting screen to open "Fn4 Button Set"
// 2. Select "AF/AE LOCK" (1:1 matching the real G100D menu screen)
func fn4SetupDiagram(l lang) {
	t := l.t
	tl := ui.NewTimeline(ui.TimelineOptions{Repeat: ui.RepeatForever, RepeatDelay: 1400 * time.Millisecond})
	s0 := tl.Tween(ui.Tween{To: 1, Duration: 2500 * time.Millisecond})                                               // Step 1: Hold Fn4 (0.0s .. 2.5s)
	fn4Down := tl.Tween(ui.Tween{To: 1, Duration: 220 * time.Millisecond}, ui.AfterPrevious(-2200*time.Millisecond)) // t=0.30s
	menuOpen := tl.Tween(ui.Tween{To: 1, Duration: time.Millisecond}, ui.AfterPrevious(880*time.Millisecond))        // t=1.40s (after holding ~1s)
	fn4Up := tl.Tween(ui.Tween{To: 1, Duration: 220 * time.Millisecond}, ui.AfterPrevious(180*time.Millisecond))     // t=1.58s..1.80s
	s1 := tl.Tween(ui.Tween{To: 1, Duration: 2500 * time.Millisecond}, ui.AfterPrevious(700*time.Millisecond))       // Step 2: Select AF/AE LOCK (2.5s .. 5.0s)
	selectLock := tl.Tween(ui.Tween{To: 1, Duration: time.Millisecond}, ui.AfterPrevious(-2200*time.Millisecond))    // t=2.80s

	white, dark := s.Hex("#ffffff"), s.Hex("#181818")
	const lcdW, lcdH = float32(174), float32(102)
	animatedBodyFrame(
		[]string{t("1. 长按 Fn4", "1. Hold Fn4"), t("2. 选 AF/AE LOCK", "2. Select AF/AE LOCK")},
		func() int {
			if s1.Get() > 0 {
				return 1
			}
			return 0
		},
		func(idx int) float32 {
			if idx == 0 {
				return s0.Get()
			}
			return s1.Get()
		},
		func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(bx(85)), s.Top(by(155)), s.Width(lcdW), s.Height(lcdH),
				s.Background(s.Hex("#121418")), s.BorderWidth(1), s.BorderColor(s.Hex("#3a3d45")), s.Radius(3)).Children(func() {
				ui.Dynamic(func() {
					if menuOpen.Get() < 0.5 {
						ui.Column().Style(s.Width(lcdW-2), s.Height(lcdH-2), s.Padding(6, 8), s.Background(s.Hex("#14171c")),
							s.TextColor(s.Hex("#d8dde6")), s.FontSize(9)).Children(func() {
							ui.Row().Style(row).Children(func() {
								ui.Text("P").Style(s.FontWeight(s.Bold), s.TextColor(lcdYellow))
								ui.Box().Style(grow)
								ui.Icon(batteryIcon).Style(s.Width(16), s.Height(16), s.TextColor(s.Hex("#51f57c")))
							})
							ui.Box().Style(grow)
							ui.Box().Style(s.Width(32), s.Height(22), s.AlignSelf(s.Center), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, .45)))
							ui.Box().Style(grow)
							ui.Row().Style(row, s.Justify(s.Center), s.Gap(10)).Children(func() {
								ui.Text("1/125")
								ui.Text("F3.5")
								ui.Text("ISO 200")
							})
						})
						return
					}
					locked := selectLock.Get() >= 0.5
					items := []struct {
						tag, label string
					}{
						{"LVF", t("LVF/监视器显示类型", "LVF/Monitor Disp.")},
						{"AEL", "AF/AE LOCK"},
						{"AF-ON", t("AF开启", "AF-ON")},
					}
					ui.Column().Style(s.Width(lcdW-2), s.Height(lcdH-2), s.Padding(5, 6), s.Background(s.Hex("#14161a")), s.TextColor(white)).Children(func() {
						ui.Row().Style(row, s.Height(16), s.Padding(0, 2)).Children(func() {
							ui.Text(t("Fn4按钮设置", "Fn4 Button Set")).Style(s.FontSize(9), s.FontWeight(s.Bold), s.TextColor(s.Hex("#409dff")))
							ui.Box().Style(grow)
							ui.Text("2/12").Style(s.FontSize(8), s.TextColor(s.Hex("#aeb4be")))
						})
						ui.Row().Style(grow, s.MarginTop(4), s.Gap(4)).Children(func() {
							ui.Column().Style(grow, s.Gap(2)).Children(func() {
								for i, it := range items {
									active := (i == 0 && !locked) || (i == 1 && locked)
									ui.Row().Style(row, s.Height(21), s.Padding(0, 4), s.Gap(5), s.FontSize(9),
										s.When(active, s.Background(lcdYellow), s.TextColor(dark), s.FontWeight(s.Bold))).Children(func() {
										ui.Text(it.tag).Style(s.Width(25), s.FontSize(7), s.FontWeight(s.Bold),
											s.TextColor(s.Hex("#cfd4dc")), s.When(active, s.TextColor(dark)))
										ui.Text(it.label).Style(grow)
									})
								}
							})
							// Right scrollbar rail matching G100D menu UI.
							ui.Box().Style(s.Width(3), s.Height(67), s.Radius(2), s.Background(s.Hex("#2c3038"))).Children(func() {
								ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(6), s.Width(3), s.Height(10), s.Radius(2), s.Background(white))
							})
						})
					})
				})
			})

			r := float32(8)
			ui.Box().Style(s.Position(s.Absolute), s.Left(bx(71)-r), s.Top(by(100)-r), s.Width(r*2), s.Height(r*2),
				s.Radius(r), s.BorderWidth(2), s.BorderColor(lcdYellow),
				s.Dynamic(func() s.Attr {
					held := fn4Down.Get() - fn4Up.Get()
					return s.Of(s.Scale(1+0.30*held), s.Background(s.RGBA(255, 222, 0, .24+.66*held)))
				}))
			ui.Box().Style(s.Position(s.Absolute), s.Left(bx(71)-1), s.Top(28), s.Width(2), s.Height(by(100)-r-28), s.Background(lcdYellow))
			ui.Box().Style(s.Position(s.Absolute), s.Left(bx(71)-34), s.Top(6), s.Width(68), s.Height(22),
				s.Radius(3), s.Align(s.Center), s.Justify(s.Center), s.Background(lcdYellow)).Children(func() {
				ui.Text(t("长按 Fn4", "Hold Fn4")).Style(s.TextColor(dark), s.FontSize(11), s.FontWeight(s.Bold))
			})
		},
	)
}

// Animated demonstration for connecting the camera over USB:
// 1. Side port bay (HDMI top, USB/CHARGE bottom) -> PC USB port (plug in)
// 2. Camera rear view with the stock "USB Mode -> PC (Storage)" dialog and MENU/SET press
func connectCameraDiagram(l lang) {
	t := l.t
	diagram := ui.MustParseSVG(embedded("studio/assets/g100d-fn4.svg"))
	tl := ui.NewTimeline(ui.TimelineOptions{Repeat: ui.RepeatForever, RepeatDelay: 1400 * time.Millisecond})
	s0 := tl.Tween(ui.Tween{To: 1, Duration: 2500 * time.Millisecond})                                              // Step 1: Plug USB cable (0.0s .. 2.5s)
	plugIn := tl.Tween(ui.Tween{To: 1, Duration: 600 * time.Millisecond}, ui.AfterPrevious(-2150*time.Millisecond)) // t=0.35s..0.95s
	s1 := tl.Tween(ui.Tween{To: 1, Duration: 2500 * time.Millisecond}, ui.AfterPrevious(1550*time.Millisecond))     // Step 2: Select PC (Storage) (2.5s .. 5.0s)
	usbMenu := tl.Tween(ui.Tween{To: 1, Duration: time.Millisecond}, ui.AfterPrevious(-2450*time.Millisecond))      // t=2.55s
	okDown := tl.Tween(ui.Tween{To: 1, Duration: 220 * time.Millisecond}, ui.AfterPrevious(450*time.Millisecond))   // t=3.00s
	okUp := tl.Tween(ui.Tween{To: 1, Duration: 220 * time.Millisecond}, ui.AfterPrevious(260*time.Millisecond))     // t=3.48s..3.70s

	white, dark := s.Hex("#ffffff"), s.Hex("#181818")
	const lcdW, lcdH = float32(174), float32(102)
	animatedStageFrame(
		[]string{t("1. 连接 USB", "1. Connect USB"), t("2. 选 PC (Storage)", "2. PC (Storage)")},
		func() int {
			if s1.Get() > 0 {
				return 1
			}
			return 0
		},
		func(idx int) float32 {
			if idx == 0 {
				return s0.Get()
			}
			return s1.Get()
		},
		func() {
			ui.Dynamic(func() {
				if usbMenu.Get() < 0.5 {
					usbCableStage(l, plugIn.Get, false)
					return
				}
				// Step 2: Camera rear view showing USB Mode -> PC (Storage) + MENU/SET press.
				ui.Image(diagram).Style(s.Position(s.Absolute), s.Left(bodyOffsetX), s.Top(0), s.Width(bodyCanvasW), s.Height(bodyCanvasH))
				ui.Box().Style(s.Position(s.Absolute), s.Left(bx(85)), s.Top(by(155)), s.Width(lcdW), s.Height(lcdH),
					s.Background(s.Hex("#09090a")), s.BorderWidth(1), s.BorderColor(s.Hex("#3a3d45")), s.Radius(3)).Children(func() {
					ui.Column().Style(s.Width(lcdW-2), s.Height(lcdH-2), s.Padding(5, 6), s.Background(s.Hex("#09090a")), s.TextColor(white)).Children(func() {
						ui.Row().Style(row, s.Height(15)).Children(func() {
							ui.Text(t("USB模式", "USB Mode")).Style(s.FontSize(9), s.FontWeight(s.Bold), s.TextColor(s.Hex("#409dff")))
							ui.Box().Style(grow)
							ui.Icon(batteryIcon).Style(s.Width(15), s.Height(15))
						})
						ui.Column().Style(s.Width(148), s.AlignSelf(s.Center), s.MarginTop(6), s.Background(s.Hex("#28282a")),
							s.BorderWidth(1), s.BorderColor(s.Hex("#87878a"))).Children(func() {
							ui.Row().Style(row, s.Height(21), s.Justify(s.Center), s.FontSize(8)).Children(func() {
								ui.Text(t("请选择USB模式", "Select USB mode"))
							})
							ui.Row().Style(row, s.Height(22), s.Justify(s.Center), s.Background(lcdYellow), s.TextColor(dark), s.FontSize(9), s.FontWeight(s.Bold)).Children(func() {
								ui.Text("PC (Storage)")
							})
							ui.Row().Style(row, s.Height(21), s.Justify(s.Center), s.FontSize(8)).Children(func() {
								ui.Text("PC (Webcam)")
							})
						})
					})
				})
				r := float32(8)
				ui.Box().Style(s.Position(s.Absolute), s.Left(bx(331)-r), s.Top(by(222)-r), s.Width(r*2), s.Height(r*2),
					s.Radius(r), s.BorderWidth(2), s.BorderColor(lcdYellow),
					s.Dynamic(func() s.Attr {
						held := okDown.Get() - okUp.Get()
						if held <= 0.02 {
							return s.Of(s.Opacity(0))
						}
						return s.Of(s.Opacity(1), s.Scale(1+0.32*held), s.Background(s.RGBA(255, 222, 0, .25+.65*held)))
					}))
			})
		},
	)
}

// Animated demonstration for unplugging USB after SD-card operations.
func unplugCompleteDiagram(l lang, drive, statusLabel, step2Label string) {
	t := l.t
	tl := ui.NewTimeline(ui.TimelineOptions{Repeat: ui.RepeatForever, RepeatDelay: 1400 * time.Millisecond})
	s0 := tl.Tween(ui.Tween{To: 1, Duration: 2500 * time.Millisecond})
	unplugAnim := tl.Tween(ui.Tween{To: 1, Duration: 600 * time.Millisecond}, ui.AfterPrevious(-2150*time.Millisecond))
	s1 := tl.Tween(ui.Tween{To: 1, Duration: 2500 * time.Millisecond}, ui.AfterPrevious(1550*time.Millisecond))
	doneStage := tl.Tween(ui.Tween{To: 1, Duration: time.Millisecond}, ui.AfterPrevious(-2450*time.Millisecond))

	animatedStageFrame(
		[]string{t("1. 拔下 USB", "1. Unplug USB"), step2Label},
		func() int {
			if s1.Get() > 0 {
				return 1
			}
			return 0
		},
		func(idx int) float32 {
			if idx == 0 {
				return s0.Get()
			}
			return s1.Get()
		},
		func() {
			ui.Dynamic(func() {
				if doneStage.Get() < 0.5 {
					usbCableStage(l, unplugAnim.Get, true)
					return
				}
				ui.Column().Style(s.Width(bodyStageW), s.Height(bodyCanvasH), s.Padding(14),
					s.Background(s.Hex("#09090a")), s.TextColor(s.Hex("#ffffff")), s.FontSize(17)).Children(func() {
					ui.Row().Style(row).Children(func() {
						ui.Text(t("相机", "Camera")+"   "+drive).Style(grow, s.TextColor(s.Hex("#409dff")), s.FontSize(18))
						ui.Icon(batteryIcon).Style(s.Width(30), s.Height(30))
					})
					ui.Box().Style(grow)
					screenDialog(312, func() {
						ui.Row().Style(row, s.Height(58), s.Justify(s.Center)).Children(func() {
							ui.Icon(checkIcon).Style(s.TextColor(lcdYellow), s.Width(23), s.Height(23))
							ui.Text(statusLabel).Style(s.FontSize(20))
						})
					})
					ui.Box().Style(grow)
				})
			})
		},
	)
}

func activationDiagram(l lang, next func()) {
	tl := ui.NewTimeline(ui.TimelineOptions{})
	plug := tl.Tween(ui.Tween{To: 1, Duration: 900 * time.Millisecond})
	hold := tl.Tween(ui.Tween{To: 1, Duration: 2100 * time.Millisecond})
	ui.DynamicOn(func() bool { return hold.Get() >= 1 }, func(done bool) {
		if done {
			next()
			return
		}
		ui.Column().Style(s.Width(bodyStageW), s.Height(bodyStageH), s.Align(s.Center)).Children(func() {
			usbCableStage(l, plug.Get, true)
			ui.Text(l.t("拔下 USB 线，再重启相机", "Unplug USB, then restart the camera")).Style(s.FontWeight(s.Bold))
		})
	})
}

func (a *studio) wizardDiagram(l lang, page wizardPage) {
	t, w := l.t, a.setup
	d := w.plan
	switch {
	case page.step == cameraUpdate:
		cameraUpdateDiagram(l, !page.keepPowerOn(), w.reader)
	case page.step == officialVersion:
		versionDisplayDiagram(l)
	case page.route == officialRoute && page.step != connect && (page.step != cleanupCard || w.reader):
		ui.Image(a.camera).Style(s.Width(404), s.Height(292))
	case page.step == complete && (page.route == installPersistentRoute || w.activated):
		p := a.installedPreferences()
		showMenu := func() {
			if d != nil && p.Key == "Fn4" && !p.Hold {
				prismantaOpenDiagram(l)
			} else {
				ui.Image(a.camera).Style(s.Width(404), s.Height(292))
			}
		}
		if w.activated {
			activationDiagram(l, showMenu)
		} else {
			showMenu()
		}
	case page.step == connect || page.step == cleanupCard:
		connectCameraDiagram(l)
	case page.step == shortcut:
		fn4SetupDiagram(l)
	case page.step == service:
		serviceModeDiagram(l)
	case page.step == driver:
		cameraDiagram(page.step)
	case page.step == complete && !w.activated && page.route != installPersistentRoute && page.route != restoreStockRoute && d != nil:
		label := "Prismanta  v" + d.Version
		switch {
		case page.route == removeRoute:
			label = t("已从卡上移除", "Removed from card")
		case w.cardAction == rollingBack:
			label = "Prismanta  v" + d.Backup
		case w.cardAction == toggling && page.disabled:
			label = t("已停用", "Disabled")
		case w.cardAction == toggling:
			label = t("已启用", "Enabled")
		}
		if !w.reader {
			step2 := t("2. 手动重载固件", "2. Reload firmware")
			switch {
			case w.restartRequired(page):
				step2 = t("2. 关机再开机", "2. Restart camera")
			case d.Preferences.UpdateMode == film.Auto:
				step2 = t("2. 等待自动加载", "2. Wait for auto-load")
			case d.Preferences.UpdateMode == film.OnMenu:
				step2 = t("2. 打开菜单", "2. Open menu")
			}
			unplugCompleteDiagram(l, d.Target.Drive, label, step2)
			return
		}
		cameraScreen(t("存储卡", "SD card")+"   "+d.Target.Drive, func() {
			screenDialog(312, func() {
				ui.Row().Style(row, s.Height(58), s.Justify(s.Center)).Children(func() {
					ui.Icon(checkIcon).Style(s.TextColor(lcdYellow), s.Width(23), s.Height(23))
					ui.Text(label).Style(s.FontSize(20))
				})
			})
		})
	default:
		ui.Image(a.camera).Style(s.Width(404), s.Height(292))
	}
}
