package main

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/ZiyuZ/Prismanta/studio/camera"
	"github.com/ZiyuZ/Prismanta/studio/film"
	"github.com/ZiyuZ/Prismanta/studio/release"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *studio) unsaved() bool {
	return a.localSaveFailed || !a.saved.Get().Equal(a.entries())
}

func (a *studio) pending() bool {
	saved := a.saved.Get()
	return saved.Pending || !saved.Equal(a.entries())
}

func (a *studio) cameraChanged() bool {
	stamp := a.connection.Get().Stamp
	saved := a.saved.Get().CameraStamp
	return stamp != "" && saved != "" && stamp != saved
}

// The desktop only reads on entry and mount changes. A late result must
// not undo a disconnect or a completed sync.
func (a *studio) checkConnection() {
	if a.closing || a.flow.Peek() != desktop || a.detect == nil {
		return
	}
	a.probeID++
	id, c, detect, folder := a.probeID, ui.Current(), a.detect, a.folder
	go func() {
		next := camera.Probe(detect)
		var localVer string
		if img, err := release.BundledFirmware(folder); err == nil {
			localVer = release.Firmware(img)
		}
		c.Post(func() {
			if a.closing || id != a.probeID || a.flow.Peek() != desktop {
				return
			}
			if developmentBuild {
				localVer = a.firmware.Peek()
			} else if localVer != "" && localVer != a.firmware.Peek() {
				a.firmware.Set(localVer)
			}
			prev := a.connection.Peek()
			a.connection.Set(next)
			if next.Drive == "" {
				a.deferredRead = false
				return
			}
			if prev == next && !a.deferredRead {
				return
			}
			a.deferredRead = a.cameraChanged()
			if a.dialog.Peek() != nil || a.importing.Peek() || a.writing {
				return
			}
			t := lang(a.english.Peek()).t
			if prev.Drive != next.Drive && next.Installed != "" && localVer != "" && release.Newer(localVer, next.Installed) {
				a.ask(
					t("发现新版固件", "Firmware update available"),
					fmt.Sprintf(t("存储卡当前为 Prismanta v%s，本机已有 v%s。是否现在更新存储卡固件？",
						"The SD card has Prismanta v%s, and v%s is available locally. Update the SD card now?"), next.Installed, localVer),
					a.cancel(),
					action{t("立即更新", "Update now"), func() { a.beginIntent(intentManageCard) }},
				)
				return
			}
			if a.cameraChanged() {
				a.deferredRead = false
				saved := a.saved.Peek()
				if next.SameCard(saved.CameraStamp) && a.pending() {
					c.Toast(t("相机和 Studio 都有修改，点击同步查看差异。", "Changes on both sides. Select Sync to compare."))
					return
				}
				if next.SameCard(saved.CameraStamp) && !a.writing && !a.importing.Peek() {
					a.deferredRead = true
					a.readOnConnect(id, next, saved)
					return
				}
				c.Toast(t("已连接 G100D，机身设置有变化。点击同步图标查看差异。", "G100D connected. Camera settings changed. Select Sync to review."))
			} else if prev.Drive != next.Drive {
				c.Toast(t("已连接 LUMIX G100D", "LUMIX G100D connected"))
			}
		})
	}()
}

// Inspect off the UI thread. Only accept the same card revision if Studio
// is still idle and unchanged. Never show a modal for automatic reads.
func (a *studio) readOnConnect(id int, conn camera.Connection, saved film.Shelf) {
	c, detect := ui.Current(), a.detect
	go func() {
		plan, err := camera.Inspect(detect, saved)
		var incoming film.Shelf
		if err == nil && plan.Target == conn.Volume && plan.Camera.CameraStamp == conn.Stamp {
			incoming, err = plan.Read()
		}
		c.Post(func() {
			if id != a.probeID || a.closing || a.flow.Peek() != desktop ||
				a.writing || a.importing.Peek() || a.dialog.Peek() != nil {
				return
			}
			a.deferredRead = false
			if a.saved.Peek().CameraStamp != saved.CameraStamp || !a.cameraChanged() {
				return
			}
			t := lang(a.english.Peek()).t
			if a.pending() || !saved.Equal(a.entries()) {
				c.Toast(t("相机和 Studio 都有修改，点击同步查看差异。", "Changes on both sides. Select Sync to compare."))
				return
			}
			if errors.Is(err, camera.ErrFavorites) {
				c.Toast(t("请先更新存储卡固件，再同步胶片收藏。", "Update the card firmware before syncing film favorites."))
				return
			}
			if err != nil || incoming.CameraStamp != conn.Stamp || a.saveLocal(incoming) != nil {
				c.Toast(t("未能自动读取相机设置，点击同步重试。", "Could not load camera settings. Select Sync to retry."))
				return
			}
			a.useCamera(incoming)
			a.localSaveFailed = false
			a.saved.Set(incoming)
			c.Toast(t("已自动读取相机设置", "Camera settings loaded automatically"))
		})
	}()
}

func (a *studio) requestEject() {
	conn := a.connection.Peek()
	if conn.Root == "" || a.device == nil || a.detect == nil || a.writing || a.importing.Peek() {
		return
	}
	direct := func() { a.ejectStorage(conn.Volume, false) }
	if !a.pending() && !a.cameraChanged() {
		direct()
		return
	}
	t := lang(a.english.Peek()).t
	a.ask(t("弹出相机前同步吗？", "Sync before ejecting the camera?"),
		t("直接弹出会保留两边各自的修改。", "Ejecting without syncing keeps changes on each side."),
		a.cancel(), action{t("直接弹出", "Eject without syncing"), direct},
		action{t("同步并弹出", "Sync and eject"), func() {
			a.beginSync(syncRequest{eject: conn.Volume})
		}})
}

func (a *studio) ejectStorage(target camera.Volume, synced bool) {
	t := lang(a.english.Peek()).t
	c, detect, device := ui.Current(), a.detect, a.device
	a.probeID++
	a.busy(t("正在安全弹出相机", "Ejecting camera"), t("请保持 USB 连接。", "Keep the USB cable connected."), func() func() {
		current, err := detect()
		if err != nil || current != target {
			err = camera.ErrTarget
		} else {
			err = device.Eject(target.Root, nil)
		}
		return func() {
			if err != nil {
				a.checkConnection()
				if errors.Is(err, camera.ErrTarget) {
					c.Toast(t("相机连接已变化，已停止弹出。", "Connection changed. Eject canceled."))
					return
				}
				a.ask(t("未能弹出相机", "Could not eject camera"),
					t("请关闭正在访问相机的窗口或程序后重试。", "Close any windows or apps using the camera and retry."),
					a.cancel(), action{t("重试弹出", "Retry eject"), func() { a.ejectStorage(target, synced) }})
				return
			}
			a.probeID++
			if a.connection.Peek().Volume == target {
				a.connection.Set(camera.Connection{})
			}
			if synced {
				c.Toast(t("已同步并安全弹出相机，可以拔线了。", "Synced and ejected. You can disconnect USB."))
			} else {
				c.Toast(t("相机已安全弹出，可以拔线了。", "Camera ejected. You can disconnect USB."))
			}
		}
	})
}

func (a *studio) finishClose() {
	a.closing = true
	if a.window != nil {
		a.window.Close()
	}
}

func (a *studio) askToClose() {
	t := lang(a.english.Peek()).t
	if a.writing || !a.unsaved() {
		return
	}
	sync := action{t("同步并退出", "Sync and exit"), func() { a.beginSync(syncRequest{exit: true}) }}
	if a.path == "" {
		a.ask(t("有更改尚未同步到相机", "Unsynced changes"), t("临时模式不会保存本次更改。", "Temporary mode does not save changes."),
			a.cancel(), action{t("放弃更改", "Discard"), a.finishClose}, sync)
		return
	}
	a.ask(t("退出前保存更改？", "Save changes before exiting?"),
		t("可以先保存到本机，稍后再同步。放弃本次修改会保留上次保存的设置。", "Save locally to sync later. Discarding edits keeps your last saved settings."),
		a.cancel(), action{t("放弃本次修改", "Discard edits"), a.finishClose},
		action{t("保存并退出", "Save and exit"), func() { a.saveDraft(true) }}, sync)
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
	a.localSaveFailed = false
	a.saved.Set(shelf)
	if exit {
		a.finishClose()
		return
	}
	if shelf.Pending {
		ui.Current().Toast(t("已保存在本机，尚未同步", "Saved locally. Sync pending."))
	} else {
		ui.Current().Toast(t("已保存到电脑", "Saved locally"))
	}
}

type syncRequest struct {
	exit  bool
	eject camera.Volume
}

func (a *studio) beginSync(req syncRequest) {
	t := lang(a.english.Peek()).t
	if a.writing || a.importing.Peek() {
		return
	}
	local := a.entries()
	local.CameraStamp = a.saved.Peek().CameraStamp
	scan := &dialog{title: t("正在读取相机设置", "Reading camera settings"), busy: true, actions: []action{a.cancel()}}
	a.dialog.Set(scan)
	a.inspect(scan, local, req, false)
}

// Recheck only while this exact connection prompt is visible. A cancelled
// request must never replace another dialog or schedule a write on reconnect.
func (a *studio) inspect(scan *dialog, local film.Shelf, req syncRequest, waiting bool) {
	c := ui.Current()
	detect := a.detect
	if detect == nil {
		a.syncError(camera.ErrMissing, req)
		return
	}
	go func() {
		plan, err := camera.Inspect(detect, local)
		c.Post(func() {
			if a.dialog.Peek() != scan {
				return
			}
			if req.eject.Root != "" && (errors.Is(err, camera.ErrMissing) || err == nil && plan.Target != req.eject) {
				a.checkConnection()
				a.syncError(camera.ErrTarget, req)
				return
			}
			if errors.Is(err, camera.ErrMissing) {
				if !waiting {
					a.syncError(err, req)
					scan = a.dialog.Peek()
				}
				time.AfterFunc(time.Second, func() {
					c.Post(func() {
						if a.dialog.Peek() == scan && !a.closing {
							a.inspect(scan, local, req, true)
						}
					})
				})
				return
			}
			if err != nil {
				a.syncError(err, req)
				return
			}
			if req.eject.Root != "" && !plan.Conflict && !plan.Target.ReadOnly {
				a.applyPlan(plan, true, req)
				return
			}
			a.review(plan, req)
		})
	}()
}

func (l lang) libraryLimitMessage() string {
	return fmt.Sprintf(l.t("相机资源库最多容纳 %d 项，胶片的每个扫描版本和每款 LUT 各占一项。请先减少勾选并同步，再添加新内容。如果卡上已有的资源超出上限，请用上一版 Studio 精简后再更新。",
		"The camera library holds up to %d entries, one per film scan or LUT. Remove items and sync before adding more. If the card already exceeds the limit, reduce the library with the previous Studio version first."), film.MaxLibraryItems)
}

func (a *studio) syncError(err error, req syncRequest) {
	t := lang(a.english.Peek()).t
	detail := t("请检查相机连接和存储卡后重试。", "Check the camera connection and SD card, then retry.")
	title := t("未能同步", "Could not sync")
	next := action{t("重试", "Retry"), func() { a.beginSync(req) }}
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
	case errors.Is(err, camera.ErrFavorites):
		detail = t("请先更新存储卡固件，再同步胶片收藏。", "Update the card firmware before syncing film favorites.")
		next = action{t("更新固件", "Update firmware"), func() { a.beginIntent(intentManageCard) }}
	case errors.Is(err, camera.ErrInstall):
		detail = t("请先安装支持当前资源库的 Prismanta 固件。", "Install compatible Prismanta firmware first.")
		next = action{t("安装向导", "Install"), a.openInstaller}
	case errors.Is(err, camera.ErrLibraryFull):
		detail = lang(a.english.Peek()).libraryLimitMessage()
	case errors.Is(err, camera.ErrInvalid):
		detail = t("相机资源库格式无效或不兼容。请检查存储卡。", "Invalid or incompatible camera library. Check the SD card.")
	}
	actions := []action{a.cancel()}
	if a.unsaved() && a.path != "" {
		label := t("保留在本机", "Keep locally")
		if req.exit {
			label = t("保存并退出", "Save and exit")
		}
		actions = append(actions, action{label, func() { a.saveDraft(req.exit) }})
	}
	if errors.Is(err, camera.ErrMissing) && a.detect != nil {
		a.dialog.Set(&dialog{title: title, detail: detail, busy: true, actions: actions})
		return
	}
	a.ask(title, detail, append(actions, next)...)
}

func selectionCounts(s film.Shelf) (films, quick int) {
	for _, e := range s.Films {
		if !e.Excluded {
			if e.Favorite {
				quick++
			}
			films++
		}
	}
	for _, v := range s.LUTs {
		if !v.Excluded && v.Quick {
			quick++
		}
	}
	return films, quick
}

func summary(s film.Shelf, totalLUTs int, l lang) string {
	films, quick := selectionCounts(s)
	return fmt.Sprintf(l.t("%d 款胶片  ·  %d 个 LUT  ·  收藏 %d 项", "%d films  ·  %d LUTs  ·  %d favorites"), films, totalLUTs, quick)
}

type syncRow struct{ field, camera, local string }

func (a *studio) syncRows(p *camera.Plan, l lang) []*syncRow {
	t := l.t
	var rows []*syncRow
	add := func(field, left, right string) {
		if left != right {
			rows = append(rows, &syncRow{field, left, right})
		}
	}
	number := func(field string, left, right int) {
		add(field, fmt.Sprint(left), fmt.Sprint(right))
	}
	toggle := func(on bool) string { return []string{t("关", "Off"), t("开", "On")}[option(on)] }
	language := func(en bool) string { return lang(en).t("简体中文", "English") }
	c, d := p.Camera.Preferences, p.Local.Preferences
	transparency := l.transparencyOptions()
	add(t("菜单背景透明度", "Menu background transparency"), transparency[slices.Index(transparencyValues, c.Transparency)], transparency[slices.Index(transparencyValues, d.Transparency)])
	add(t("切换效果时还原微调", "Reset on switch"), toggle(c.TemporaryTune), toggle(d.TemporaryTune))
	choice := func(name string, labels []string, left, right int) { add(name, labels[left], labels[right]) }
	choice(t("菜单文字大小", "Menu text size"), []string{t("标准", "Standard"), t("大", "Large")}, option(c.LargeText), option(d.LargeText))
	choice(t("自动收起效果列表", "Auto-hide effect list"), l.hideOptions(), c.HideAfter, d.HideAfter)
	choice(t("取景时显示当前效果", "Effect in live view"), l.infoOptions(), c.EffectInfo, d.EffectInfo)
	choice(t("菜单入口", "Open menu to"), l.openOptions(), c.OpenPage, d.OpenPage)
	choice(t("启动提示", "Startup notice"), l.bootOptions(), c.BootNotice, d.BootNotice)
	add(t("照片和视频分别保存效果和微调", "Separate video looks"), toggle(c.SeparateVideo), toggle(d.SeparateVideo))
	add(t("延长录像时长", "Extended recording"), toggle(c.ExtendedRecording), toggle(d.ExtendedRecording))
	add("Open Gate", toggle(c.OpenGate), toggle(d.OpenGate))
	add(t("同步扫描", "Synchro Scan"), toggle(c.SynchroScan), toggle(d.SynchroScan))
	add(t("快门频率", "Shutter frequency"), frequencyLabel(c.ShutterHz10), frequencyLabel(d.ShutterHz10))
	add(t("菜单快捷键", "Shortcut"), l.shortcut(c), l.shortcut(d))
	add(t("菜单语言", "Menu language"), language(c.English), language(d.English))
	add(t("加载新固件", "Load new firmware"), l.updateMode(c.UpdateMode), l.updateMode(d.UpdateMode))
	add(t("开机恢复上次效果", "Restore on startup"), toggle(c.RestoreLast), toggle(d.RestoreLast))
	add(t("半按快门", "Half-press"), l.halfOptions()[c.HalfMode()], l.halfOptions()[d.HalfMode()])
	cFilms, cQuick := selectionCounts(p.Camera)
	lFilms, lQuick := selectionCounts(p.Local)
	number(t("胶片数量", "Films"), cFilms, lFilms)
	number(t("LUT 数量", "LUTs"), film.Included(p.Camera.LUTs), film.Included(p.Local.LUTs))
	number(t("收藏总数", "Favorites"), cQuick, lQuick)
	if p.CompactScans {
		add(t("胶片库", "Film library"), t("旧版", "Previous"), t("合并重复色表", "Merge duplicate tables"))
	}
	if n := p.LUTUpdates(); n > 0 {
		add(t("LUT 色表", "LUT tables"), fmt.Sprintf(t("%d 款旧版", "%d previous"), n), t("更新色表", "Update tables"))
	}
	for _, e := range p.Local.Films {
		if !e.Excluded && p.HasFilmUpdate(e.Name) {
			add(t("胶片色表", "Film table")+" · "+e.Name, t("旧版", "Previous"), t("新版", "Updated"))
		}
	}

	position := func(v film.SyncItem) string {
		if v.Position == 0 {
			return "—"
		}
		if v.Quick {
			return fmt.Sprintf(t("#%d · 收藏", "#%d · Favorite"), v.Position)
		}
		return fmt.Sprintf("#%d", v.Position)
	}
	levels := l.jpegLevels()
	levels[0] = t("保留机身值", "Keep camera value")
	input := func(log bool) string { return []string{t("标准", "Standard"), "V-Log L"}[option(log)] }
	styles := bodyStyleNames(l)
	for _, change := range film.ResourceChanges(p.Camera, p.Local) {
		x, y := change.Camera, change.Local
		kind, order := t("胶片", "Film"), t("胶片顺序", "Film order")
		if change.LUT {
			kind, order = "LUT", t("LUT 顺序", "LUT order")
		}
		name := " · " + cmp.Or(x.Name, y.Name)
		if x.Position == 0 || y.Position == 0 {
			add(kind+name, position(x), position(y))
			continue
		}
		if x.Name != y.Name {
			add(t("LUT 名称", "LUT name"), x.Name, y.Name)
		}
		if change.Reordered {
			number(order+name, x.Position, y.Position)
		}
		if x.Version != y.Version {
			scans := a.slots[x.Name].scans
			if x.Version >= len(scans) {
				scans = append(scans, a.catalog[x.Name].Versions[x.Version].Name)
			}
			add(t("扫描版本", "Scan")+name, scans[x.Version], scans[y.Version])
		}
		add(t("收藏", "Favorite")+name, toggle(x.Quick), toggle(y.Quick))
		add(t("输入色彩", "Input")+name, input(x.Tune.VLog), input(y.Tune.VLog))
		add(t("机身格调", "Photo Style")+name, styles[x.BodyStyle], styles[y.BodyStyle])
		add(t("强度", "Strength")+name, fmt.Sprint(x.Tune.Strength)+"%", fmt.Sprint(y.Tune.Strength)+"%")
		number(t("对比度", "Contrast")+name, x.Tune.Contrast, y.Tune.Contrast)
		number(t("色温", "Warmth")+name, x.Tune.Warm, y.Tune.Warm)
		number(t("色调", "Tint")+name, x.Tune.Tint, y.Tune.Tint)
		number(t("阴影", "Shadows")+name, x.Tune.Shadows, y.Tune.Shadows)
		number(t("高光", "Highlights")+name, x.Tune.Highlights, y.Tune.Highlights)
		add(t("JPEG 颗粒", "JPEG grain")+name, levels[x.Grain], levels[y.Grain])
		dLevels, hLevels := l.diffusionLevels(), l.halationLevels()
		add(t("黑柔", "Diffusion")+name, dLevels[x.Tune.Diffusion], dLevels[y.Tune.Diffusion])
		add(t("光晕", "Halation")+name, hLevels[x.Tune.Halation], hLevels[y.Tune.Halation])
	}
	return rows
}

func syncTable(rows []*syncRow, l lang, scroll *ui.ScrollState) {
	if len(rows) == 0 {
		ui.Text(l.t("所选资源和机身偏好一致。", "Selected resources and camera preferences match."))
		return
	}
	const height = 34
	line := func(r *syncRow, style s.Attr) {
		ui.Row().Style(row, s.Height(height), s.Padding(0, 14, 0, 8), style).Children(func() {
			ui.Text(r.field).Style(grow, s.MaxLines(1)).Tooltip(r.field)
			for _, v := range []string{r.camera, r.local} {
				ui.Text(v).Style(s.Width(135), s.MaxLines(1)).Tooltip(v)
			}
		})
	}
	ui.Column().Children(func() {
		line(&syncRow{fmt.Sprintf(l.t("差异项 · %d", "Differences · %d"), len(rows)), l.t("相机", "Camera"), "Studio"},
			s.Of(s.Background(s.Palette.Surface), s.FontWeight(s.Bold)))
		ui.List(rows, func(r *syncRow) *syncRow { return r }, func(r *syncRow, _ ui.ListRow) {
			line(r, s.Attr{})
		}).RowHeight(height).TrackScroll(scroll).Style(s.Height(float32(min(len(rows), 8) * height)))
	})
}

func (a *studio) review(p *camera.Plan, req syncRequest) {
	l := lang(a.english.Peek())
	t := l.t
	title := t("与相机同步", "Sync with camera")
	if req.eject.Root != "" {
		title = t("同步并弹出", "Sync and eject")
	}
	detail := "LUMIX DC-G100D  ·  " + p.Target.Drive
	if p.Conflict && !p.Target.ReadOnly {
		detail += t("\n尚未与此配置同步。写入将替换相机上的胶片、LUT 和机身偏好。", "\nThis setup hasn’t been synced. Writing replaces camera films, LUTs and preferences.")
	}
	rows, scroll := a.syncRows(p, l), ui.NewScrollState()
	comparison := &dialog{title: title, body: func() { syncTable(rows, l, scroll) }}
	back := action{t("返回差异列表", "Back to comparison"), func() { a.dialog.Set(comparison) }}
	actions := []action{a.cancel(), {t("采用相机设置", "Use camera settings"), func() {
		read := func() { a.applyPlan(p, false, req) }
		if !a.pending() {
			read()
			return
		}
		a.ask(t("替换 Studio 中的更改？", "Replace changes in Studio?"), t("相机设置将覆盖 Studio 中尚未同步的更改。", "Camera settings will replace unsynced changes in Studio."), back, action{t("采用相机设置", "Use camera settings"), read})
	}}}
	if p.Target.ReadOnly {
		detail += t("\n存储卡只读。", "\nThe SD card is read-only.")
	} else {
		actions = append(actions, action{t("写入相机", "Write to camera"), func() {
			write := func() { a.applyPlan(p, true, req) }
			if !p.Conflict {
				write()
				return
			}
			a.ask(t("替换相机设置？", "Replace camera settings?"), t("相机独有的资源将从菜单中移除。标为“保留”的参数沿用机身值，照片和固件不受影响。", "Camera-only resources will leave the menu. Values marked Keep stay unchanged. Photos and firmware are unaffected."), back, action{t("确认替换", "Replace"), write})
		}})
	}
	comparison.detail, comparison.actions = detail, actions
	a.dialog.Set(comparison)
}

func (a *studio) applyPlan(p *camera.Plan, write bool, req syncRequest) {
	t := lang(a.english.Peek()).t
	if !p.Local.Equal(a.entries()) {
		a.syncError(camera.ErrChanged, req)
		return
	}
	c := ui.Current()
	probe := a.probeID
	op := p.Read
	if write {
		op = p.Commit
	}
	a.busy(t("正在同步", "Syncing"), t("请保持 USB 连接。", "Keep the USB cable connected."), func() func() {
		result, err := op()
		if err != nil {
			if errors.Is(err, camera.ErrMissing) {
				err = camera.ErrTarget
			}
			return func() { a.syncError(err, req) }
		}
		saveErr := a.saveLocal(result)
		return func() {
			if probe == a.probeID {
				a.probeID++
				a.connection.Set(camera.Connection{Volume: p.Target, Stamp: result.CameraStamp, Installed: a.connection.Peek().Installed})
			} else {
				a.checkConnection()
			}
			if !write {
				a.useCamera(result)
			}
			a.saved.Set(result)
			a.localSaveFailed = saveErr != nil
			if saveErr != nil {
				a.ask(t("同步成功，电脑上的配置未保存", "Synced, but local settings were not saved"),
					t("更改已保留在 Studio 中。重试只会保存到电脑。", "Changes remain in Studio. Retrying only saves to this computer.")+"\n"+saveErr.Error(),
					a.cancel(), action{t("重试保存", "Retry save"), func() {
						a.saveDraft(req.exit)
						if !a.localSaveFailed && req.eject.Root != "" {
							a.ejectStorage(p.Target, true)
						}
					}})
				return
			}
			if req.exit {
				a.finishClose()
				return
			}
			if req.eject.Root != "" {
				a.ejectStorage(p.Target, true)
				return
			}
			if write {
				c.Toast(t("已同步到相机", "Synced to camera"))
			} else {
				c.Toast(t("已采用相机设置", "Camera settings applied"))
			}
		}
	})
}

// Temporary sessions keep the synchronized shelf in memory only.
func (a *studio) saveLocal(s film.Shelf) error {
	if a.path == "" {
		return nil
	}
	return film.Save(a.path, s)
}

func (a *studio) useCamera(s film.Shelf) {
	a.clearLibraryFilters()
	names := make([]string, 0, len(s.Films))
	delete(a.slots, film.PreviousHPS)
	for _, e := range s.Films {
		f := a.slots[e.Name]
		stock := a.catalog[e.Name].ForScans(e.Version, 0)
		if f == nil || len(stock.Versions) != len(f.scans) {
			f = makeSlot(stock, e)
			a.slots[e.Name] = f
		}
		f.included.Set(!e.Excluded)
		f.favorite.Set(e.Favorite && !e.Excluded)
		f.apply(e)
		names = append(names, e.Name)
	}
	a.order.Set(names)
	a.selected.Set(names[0])
	a.prefs = makePrefs(s.Preferences)
	a.replaceLUTs(s.LUTs)
}

func (a *studio) replaceLUTs(entries []film.LUT) {
	a.luts = map[int]*lutSlot{}
	a.lutOrder = ui.NewSignalFunc([]int{}, slices.Equal)
	a.lutIndex = ui.NewSignal(a.nextID)
	a.appendLUTs(entries)
	a.reload.Set(a.reload.Peek() + 1)
}
