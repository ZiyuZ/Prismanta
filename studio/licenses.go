package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/windows"
)

func licensePanel(l lang) {
	selected := ui.NewSignal(0)
	// The order matches RCDATA resources 20–23 in app.rc.
	ui.Segmented(selected, "NOVA", "t3mujinpack", "Barlow", "Noto Sans SC").Label(l.t("第三方许可", "Third-party licenses"))
	ui.DynamicOn(selected.Get, func(i int) {
		text := l.t("无法读取许可文本。", "License text unavailable.")
		if id, err := windows.FindResource(0, windows.ResourceID(20+i), windows.RT_RCDATA); err == nil {
			if data, err := windows.LoadResourceData(0, id); err == nil {
				text = string(data)
			}
		}
		ui.Column().Style(s.Height(300), s.Overflow(s.Scroll), s.Padding(8)).Children(func() {
			ui.Text(text).Style(s.Width(s.Fill), s.LineHeight(1.5), s.NoShrink(true))
		})
	})
}
