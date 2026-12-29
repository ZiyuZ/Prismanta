package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type action struct {
	label string
	run   func()
}

type dialog struct {
	title, detail string
	busy          bool
	destructive   bool
	body          func()
	actions       []action
}

var dangerText = s.LightDark(s.Hex("#b4232a"), s.Hex("#ff9994"))
var dangerFrame = s.Of(
	s.BorderWidth(1), s.BorderColor(s.LightDark(s.Hex("#ce4646"), s.Hex("#ff736d"))),
	s.Shadow(s.BoxShadow{Blur: 18, Spread: 2, Color: s.RGBA(222, 52, 52, .21)},
		s.BoxShadow{Blur: 5, Color: s.RGBA(240, 56, 48, .22)}),
)

// The last action is primary. Keep cancel first for safe keyboard focus.
// Escape and outside clicks may dismiss a prompt, never an active write.
func (a *studio) dialogHost() {
	ui.Watch(a.dialog.Get, func(next, prev *dialog) {
		if next == nil && prev != nil && prev.busy && a.writing {
			a.dialog.Set(prev)
		}
	})
	ui.DialogFor(a.dialog, func(d *dialog, panel ui.Element) {
		width := float32(460)
		if d.body != nil || len(d.actions) > 3 {
			width = 600
		}
		panel.Style(s.Width(width), s.Padding(22), s.Gap(16), s.When(d.destructive, dangerFrame))
		ui.Text(d.title).Style(title)
		if d.busy && d.body == nil {
			ui.ProgressBar(-1).Style(s.Width(s.Fill))
		}
		if d.detail != "" {
			ui.Text(d.detail).Style(muted, s.MaxWidth(width-46))
		}
		if d.body != nil {
			d.body()
		}
		if len(d.actions) == 0 {
			return
		}
		ui.Row().Style(row, s.Justify(s.End)).Children(func() {
			for i, item := range d.actions {
				click := func() {
					if a.dialog.Peek() != d {
						return
					}
					a.dialog.Set(nil)
					if item.run != nil {
						item.run()
					}
				}
				if i == len(d.actions)-1 {
					button := ui.PrimaryButton(item.label).OnClick(click)
					if d.destructive {
						button.Style(s.TextColor(s.Hex("#ffffff")), s.Background(s.Hex("#b4232a")),
							s.Hover(s.Background(s.Hex("#991d24"))), s.Pressed(s.Background(s.Hex("#81171e"))))
					}
				} else {
					ui.Button(item.label).OnClick(click)
				}
			}
		})
	})
}
func (a *studio) ask(title, detail string, actions ...action) {
	a.dialog.Set(&dialog{title: title, detail: detail, actions: actions})
}

func (a *studio) confirmDestructive(title, detail string, confirm action) {
	a.dialog.Set(&dialog{title: title, detail: detail, destructive: true, actions: []action{a.cancel(), confirm}})
}

func (a *studio) notice(title, detail string) {
	a.ask(title, detail, action{lang(a.english.Peek()).t("知道了", "OK"), nil})
}
func (a *studio) cancel() action { return action{lang(a.english.Peek()).t("取消", "Cancel"), nil} }
