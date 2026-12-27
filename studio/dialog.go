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
	body          func()
	actions       []action
}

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
		panel.Style(s.Width(width), s.Padding(22), s.Gap(16))
		ui.Text(d.title).Style(title)
		if d.busy {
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
					ui.PrimaryButton(item.label).OnClick(click)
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
func (a *studio) notice(title, detail string) {
	a.ask(title, detail, action{lang(a.english.Peek()).t("知道了", "OK"), nil})
}
func (a *studio) cancel() action { return action{lang(a.english.Peek()).t("取消", "Cancel"), nil} }
