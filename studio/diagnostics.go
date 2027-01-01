package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/ZiyuZ/Prismanta/studio/release"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/windows"
)

var stepNames = [...]string{
	desktop: "desktop", welcome: "welcome", chooseAction: "choose",
	connect: "connect", review: "review", manageCard: "manage",
	restoreReview: "restore-review", officialVersion: "official-version", officialReview: "official-review",
	prepareResources: "resources", eject: "eject", shortcut: "shortcut",
	service: "service", driver: "driver", cameraUpdate: "camera-update",
	cleanupCard: "cleanup", cardWritten: "card-written", complete: "complete",
}

var operationNames = [...]string{
	idle: "idle", deploying: "write-card", stagingLoader: "stage-loader", stagingRestore: "stage-restore",
	stagingOfficial: "stage-official", cleaning: "cleanup", removing: "remove", toggling: "toggle",
	rollingBack: "rollback", ejecting: "eject", binding: "install-winusb", activating: "activate-ram", preparingBody: "prepare-body",
}

// Keep only this wizard's recent events. The EXE directory may be read-only.
func (w *installation) record(event string) {
	if len(w.trace) >= 16 {
		w.trace = w.trace[1:]
	}
	w.trace = append(w.trace, time.Now().Format("15:04:05")+" "+event)
}

func (a *studio) installReport(err error) string {
	var b strings.Builder
	win := windows.RtlGetVersion()
	fmt.Fprintf(&b, "Prismanta Studio %s | Windows %d.%d.%d | %s\n", release.Version, win.MajorVersion, win.MinorVersion, win.BuildNumber, time.Now().Format(time.RFC3339))
	if w := a.setup; w != nil {
		routes := [...]string{
			hubRoute: "hub", installPersistentRoute: "persistent", installRAMRoute: "ram",
			reactivateRoute: "reactivate", updateRoute: "update", manageRoute: "manage",
			repairRoute: "repair", removeRoute: "remove", restoreStockRoute: "restore",
			officialRoute: "official",
		}

		page := w.page(a.flow.Peek())
		if w.finishing != idle {
			fmt.Fprintf(&b, "operation=%s\n", operationNames[w.finishing])
		}
		fmt.Fprintf(&b, "route=%s step=%s reader=%t\n", routes[page.route], stepNames[page.step], w.reader)
		if d := w.plan; d != nil {
			fmt.Fprintf(&b, "firmware=%s installed=%s\n", d.Version, d.Installed)
		}
		if w.lastService != "" {
			fmt.Fprintf(&b, "last-usb=%s\n", w.lastService)
		}
		for _, line := range w.trace {
			fmt.Fprintln(&b, line)
		}
	}
	// Preserve native codes even when the human-readable message is localized.
	var code syscall.Errno
	if errors.As(err, &code) {
		fmt.Fprintf(&b, "win32=%d (0x%08X)\n", uint32(code), uint32(code))
	}
	var path *os.PathError
	var link *os.LinkError
	switch {
	case errors.As(err, &path):
		fmt.Fprintf(&b, "error=%s: %v", path.Op, path.Err)
	case errors.As(err, &link):
		fmt.Fprintf(&b, "error=%s: %v", link.Op, link.Err)
	default:
		fmt.Fprintf(&b, "error=%v", err)
	}
	return b.String()
}

func (a *studio) paused(msg, report string, actions ...action) {
	t := lang(a.english.Peek()).t
	title := t("安装暂停", "Installation paused")
	if w := a.setup; w != nil {
		switch w.finishing {
		case activating:
			title = t("临时激活失败", "Temporary activation failed")
		case binding:
			title = t("WinUSB 驱动安装失败", "WinUSB installation failed")
		case preparingBody:
			title = t("机身准备失败", "Camera preparation failed")
		case deploying, stagingLoader, stagingOfficial, stagingRestore:
			title = t("写入存储卡失败", "SD card write failed")
		case cleaning:
			title = t("清理存储卡失败", "Card cleanup failed")
		case rollingBack:
			title = t("回退失败", "Rollback failed")
		case toggling:
			title = t("切换固件状态失败", "Could not change firmware status")
		case removing:
			title = t("移除固件失败", "Firmware removal failed")
		}
	}
	a.dialog.Set(&dialog{title: title, detail: msg, actions: actions, body: func() {
		ui.Button(t("复制诊断信息", "Copy diagnostics")).OnClick(func() {
			if err := mygo.Clipboard.Write(transfer.TextData(report)); err != nil {
				ui.Current().Toast(t("无法写入剪贴板，请重试", "Clipboard unavailable. Try again."))
				return
			}
			ui.Current().Toast(t("诊断信息已复制", "Diagnostics copied"))
		})
	}})
}
