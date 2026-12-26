package main

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/ZiyuZ/Prismanta/studio/camera"
	"github.com/ZiyuZ/Prismanta/studio/film"
	"github.com/egoist/mygo/ui"
)

func (a *studio) pending() bool {
	saved := a.saved.Get()
	return saved.Pending || !saved.Equal(a.entries())
}

func (a *studio) finishClose() {
	a.closing = true
	if a.window != nil {
		a.window.Close()
	}
}

func (a *studio) askToClose() {
	t := lang(a.english.Peek()).t
	if a.writing || !a.pending() {
		return
	}
	detail := t("可将更改保存在本机，下次连接相机时再同步。", "Keep changes on this computer and sync the next time you connect.")
	later := action{t("稍后同步", "Sync later"), func() { a.saveDraft(true) }}
	if a.path == "" {
		detail = t("临时模式不会保存本次更改。", "Temporary mode does not save changes.")
		later = action{t("放弃更改", "Discard"), a.finishClose}
	}
	a.ask(t("有更改尚未同步到相机", "Unsynced changes"), detail, a.cancel(), later, action{t("同步并退出", "Sync and exit"), func() { a.beginSync(true) }})
}
func (a *studio) saveDraft(exit bool) {
	t := lang(a.english.Peek()).t
	shelf := a.entries()
	shelf.Pending = a.pending()
	shelf.CameraStamp = a.saved.Peek().CameraStamp
	if err := film.Save(a.path, shelf); err != nil {
		a.notice(t("无法保存更改", "Could not save changes"), err.Error())
		return
	}
	a.saved.Set(shelf)
	if exit {
		a.finishClose()
		return
	}
	ui.Current().Toast(t("已保存在本机，尚未同步", "Saved locally. Sync pending."))
}

func (a *studio) beginSync(exit bool) {
	t := lang(a.english.Peek()).t
	if a.writing || a.importing.Peek() {
		return
	}
	local := a.entries()
	local.CameraStamp = a.saved.Peek().CameraStamp
	scan := &dialog{title: t("正在读取相机设置", "Reading camera settings"), busy: true, actions: []action{a.cancel()}}
	a.dialog.Set(scan)
	a.inspect(scan, local, exit, false)
}

// Recheck only while this exact connection prompt is visible. A cancelled
// request must never replace another dialog or schedule a write on reconnect.
func (a *studio) inspect(scan *dialog, local film.Shelf, exit, waiting bool) {
	c := ui.Current()
	detect := a.detect
	if detect == nil {
		a.syncError(camera.ErrMissing, exit)
		return
	}
	go func() {
		plan, err := camera.Inspect(detect, local)
		c.Post(func() {
			if a.dialog.Peek() != scan {
				return
			}
			if errors.Is(err, camera.ErrMissing) {
				if !waiting {
					a.syncError(err, exit)
					scan = a.dialog.Peek()
				}
				time.AfterFunc(time.Second, func() {
					c.Post(func() {
						if a.dialog.Peek() == scan && !a.closing {
							a.inspect(scan, local, exit, true)
						}
					})
				})
				return
			}
			if err != nil {
				a.syncError(err, exit)
				return
			}
			a.review(plan, exit)
		})
	}()
}

func (a *studio) syncError(err error, exit bool) {
	t := lang(a.english.Peek()).t
	detail := t("请检查相机连接和存储卡后重试。", "Check the camera connection and SD card, then retry.")
	title := t("未能同步", "Could not sync")
	next := action{t("重试", "Retry"), func() { a.beginSync(exit) }}
	switch {
	case errors.Is(err, camera.ErrMissing):
		title = t("连接相机", "Connect your camera")
		detail = t("使用 USB 数据线连接 G100D，在相机上选择 PC (Storage)。", "Connect the G100D via USB and select PC (Storage) on the camera.")
	case errors.Is(err, camera.ErrMultiple):
		detail = t("检测到多台相机。请仅连接需要同步的 G100D。", "Connect only the G100D you want to sync.")
	case errors.Is(err, camera.ErrReadOnly):
		detail = t("存储卡处于只读状态。请解除写保护后重试。", "Unlock the SD card and retry.")
	case errors.Is(err, camera.ErrTarget), errors.Is(err, camera.ErrChanged):
		detail = t("连接或相机设置已变化。请重新读取后确认。", "The connection or settings changed. Read the camera again before confirming.")
	case errors.Is(err, camera.ErrInstall):
		detail = t("请先安装支持当前资源库的 Prismanta 固件。", "Install compatible Prismanta firmware first.")
		next = action{t("安装向导", "Install"), a.openInstaller}
	case errors.Is(err, camera.ErrInvalid):
		detail = t("相机资源库格式无效或不兼容。请检查存储卡。", "Invalid or incompatible camera library. Check the SD card.")
	}
	actions := []action{a.cancel()}
	if a.pending() && a.path != "" {
		label := t("保留在本机", "Keep locally")
		if exit {
			label = t("稍后同步", "Sync later")
		}
		actions = append(actions, action{label, func() { a.saveDraft(exit) }})
	}
	if errors.Is(err, camera.ErrMissing) && a.detect != nil {
		a.dialog.Set(&dialog{title: title, detail: detail, busy: true, actions: actions})
		return
	}
	a.ask(title, detail, append(actions, next)...)
}

func summary(s film.Shelf, totalLUTs int, l lang) string {
	films, quick := 0, 0
	for _, e := range s.Films {
		if !e.Excluded {
			films++
		}
	}
	for _, v := range s.LUTs {
		if v.Quick {
			quick++
		}
	}
	return fmt.Sprintf(l.t("%d 款胶片  ·  %d 个 LUT（%d 个快捷）", "%d films  ·  %d LUTs (%d pinned)"), films, totalLUTs, quick)
}

func (a *studio) review(p *camera.Plan, exit bool) {
	l := lang(a.english.Peek())
	t := l.t
	title := t("与相机同步", "Sync with camera")
	detail := "LUMIX DC-G100D  ·  " + p.Target.Drive + "\n" + t("相机  ", "Camera  ") + summary(p.Camera, p.CameraLUTCount(), l) + "\n" + t("本机  ", "Studio  ") + summary(p.Local, len(p.Local.LUTs), l)
	if p.Conflict {
		detail += t("\n\n尚未与此配置同步。写入将替换相机上的胶片、LUT 和机身偏好。", "\n\nThis configuration has not been synced. Writing replaces the camera’s films, LUTs and preferences.")
	}
	actions := []action{a.cancel(), {t("采用相机设置", "Use camera settings"), func() {
		read := func() { a.applyPlan(p, false, exit) }
		if !a.pending() {
			read()
			return
		}
		a.ask(t("替换本机更改？", "Replace local changes?"), t("使用相机上的设置替换尚未同步的本机更改。", "Replace pending local changes with the camera settings."), a.cancel(), action{t("采用相机设置", "Use camera settings"), read})
	}}}
	if p.Target.ReadOnly {
		detail += t("\n存储卡只读。", "\nThe SD card is read-only.")
	} else {
		actions = append(actions, action{t("写入相机", "Write to camera"), func() {
			write := func() { a.applyPlan(p, true, exit) }
			if !p.Conflict {
				write()
				return
			}
			a.ask(t("替换相机设置？", "Replace camera settings?"), t("相机中独有的设置和资源将从菜单中移除。照片和固件不受影响。", "Camera-only settings and resources will be removed from the menu. Photos and firmware are unaffected."), a.cancel(), action{t("确认替换", "Replace"), write})
		}})
	}
	a.ask(title, detail, actions...)
}

func (a *studio) applyPlan(p *camera.Plan, write, exit bool) {
	t := lang(a.english.Peek()).t
	if !p.Local.Equal(a.entries()) {
		a.syncError(camera.ErrChanged, exit)
		return
	}
	c := ui.Current()
	a.writing = true
	progress := &dialog{title: t("正在同步", "Syncing"), detail: t("请保持 USB 连接。", "Keep the USB cable connected."), busy: true}
	a.dialog.Set(progress)
	op := p.Read
	if write {
		op = p.Commit
	}
	go func() {
		result, err := op()
		if err == nil && a.path != "" {
			err = film.Save(a.path, result)
		}
		c.Post(func() {
			a.writing = false
			a.dialog.Set(nil)
			if err != nil {
				if result.CameraStamp != "" {
					title := t("无法保存本机配置", "Could not save local settings")
					if write {
						title = t("相机已更新，本机保存失败", "Camera updated, local save failed")
					}
					a.notice(title, err.Error())
				} else {
					if errors.Is(err, camera.ErrMissing) {
						err = camera.ErrTarget
					}
					a.syncError(err, exit)
				}
				return
			}
			if !write {
				a.useCamera(result)
			}
			a.saved.Set(result)
			if exit {
				a.finishClose()
				return
			}
			if write {
				c.Toast(t("已同步到相机", "Synced to camera"))
			} else {
				c.Toast(t("已采用相机设置", "Camera settings applied"))
			}
		})
	}()
}

func (a *studio) useCamera(s film.Shelf) {
	names := make([]string, 0, len(s.Films))
	for _, e := range s.Films {
		f := a.slots[e.Name]
		f.included.Set(!e.Excluded)
		f.version.Set(f.scans[e.Version])
		f.grain.Set(e.Grain)
		f.diffusion.Set(e.Tune.Diffusion)
		f.halation.Set(e.Tune.Halation)
		f.strength.Set(float64(e.Tune.Strength))
		f.contrast.Set(float64(e.Tune.Contrast))
		f.warm.Set(float64(e.Tune.Warm))
		f.tint.Set(float64(e.Tune.Tint))
		f.shadows.Set(float64(e.Tune.Shadows))
		f.highlights.Set(float64(e.Tune.Highlights))
		names = append(names, e.Name)
	}
	a.order.Set(names)
	a.selected.Set(names[0])
	a.prefs = makePrefs(s.Preferences)
	a.luts = map[int]*lutSlot{}
	a.lutOrder = ui.NewSignalFunc([]int{}, slices.Equal)
	a.lutIndex = ui.NewSignal(a.nextID)
	a.appendLUTs(s.LUTs)
	a.reload.Set(a.reload.Peek() + 1)
}
